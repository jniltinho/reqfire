# Design

## Context

See proposal.md for the motivation. What the code does today, and what shapes the approach:

- `cmd/desktop.go` listens on `127.0.0.1:0` and hands the listener to `serveConsole` (`cmd/serve.go`), which builds
  the server with `server.NewDesktop`. That function creates a 32-byte ticket valid 30 s, forces `addr`, `public_url`
  and `secure_cookie` off, names the cookie `reqfire_session_<port>` and returns the path the window opens first,
  `/api/auth/desktop?ticket=…`. The route burns the ticket and calls `Service.DesktopLogin`, which opens a session
  for the first enabled administrator, whoever that is, with no password.
- `serveConsole` calls `Service.EnsureAdmin` for `serve` and the window alike: with no user in the database it
  creates `admin` with `admin_password` from the configuration, or a generated password written to
  `<data>/admin-password.txt` (0600). A person who only uses the window never reads that file.
- `desktopMode.onlyHost` refuses every request whose `Host` is not `127.0.0.1:<port>`. The other protections derive
  from the request itself: `guard` compares the `Origin` host with `r.Host`, and the WebSocket route compares the
  `Origin` with `consoleOrigin(r)`, which is `http://` + `r.Host` when `public_url` is empty (it is, in a window).
- `Service.Login` counts failures in memory: 5 a minute per user name, whatever the address, and 20 a minute per
  address (`clientIP` is the peer address; no forwarded header is trusted). Every sign-in and refusal is audited
  with that address.
- Two routes exist only in a window: `GET /api/auth/desktop` and `POST /api/desktop/open`, which makes this
  computer's browser open a link, for any signed-in user.
- Settings live in the `settings` table: one row `settings` holding the `Settings` struct, which every role may read
  (`GET /api/settings` is `permRead`) and which `Service.Export` writes into the export file; and separate rows such
  as `report.logo`. The TOML file is optional, never written by the program, and its `addr` is ignored by a window.
- The SPA shows `Login.vue` whenever `GET /api/auth/me` fails, and reads `GET /api/health` first (name, language,
  and `"desktop": true` in a window, which no page uses yet).
- `desktop --self-test` passes when the page's first signed-in call arrives (`desktopMode.ready`).
- `internal/server/desktop_test.go` calls the handler directly (`httptest.NewRequest` and `ServeHTTP`): its requests
  have no connection, hence no local address.
- The Settings page is readable by every role in the code (`permRead`, the menu entry, the read-only form), while
  the `platform-settings` spec has a scenario that refuses operators and viewers. That mismatch predates this change
  and is left as it is: the scenario is carried unchanged in the delta, and nothing here depends on it.
- The owner of the operating-system account already owns everything: the SQLite file, the key that opens the stored
  secrets and the generated password are all in the data directory. No design here tries to defend the data from
  that account; it defends it from other accounts of the machine and from the network.

## Goals / Non-Goals

**Goals:**

- The window asks for a password the owner chose, with one page on first start to choose it, and may stay signed in
  on the owner's computer.
- Serving on the network is one switch, safe by construction: impossible without a chosen password, and the
  no-password paths of the window can never be reached from the network.
- No new access-control machinery for network clients: the web console's sign-in, limits, origin checks and audit
  apply to them through the same handler.
- `reqfire serve` behaves as today.

**Non-Goals:**

- HTTPS on the network address, certificates, or a proxy: the encrypted way is `reqfire serve` behind HTTPS.
- Opening the system's firewall, or detecting that it blocks the port (a connection from the process to its own
  address does not cross the firewall, so it would prove nothing).
- Host names for the network address (mDNS, the computer's name), IPv6, privileged ports (below 1024), more than
  one network address and port at a time.
- Restricting network clients by their address (same subnet only): it would refuse routed office networks, and a
  router that rewrites the source passes it anyway. The password is the boundary; the firewall is the filter.
- Serving while the window is closed (a tray icon or a background service): that is `reqfire serve`.
- A read-only or guest mode for network visitors: they need an account (Users page) like on the web.
- A header indicator that the console is exposed, and a configurable "remember" period: left out, not asked for.
- Changing how `serve` creates the first administrator, or the generated-password file on servers.

## Decisions

### 1. The start secret stays and only identifies the window

The window keeps opening `/api/auth/desktop?ticket=…` first, on every start. Redeeming the ticket now does three
things, in order:

1. ends the session of whatever session cookie the request carries (a webview may keep the cookie of the last
   start, and its session row lives up to `session_hours`), so that what the window shows never depends on what a
   webview happens to keep;
2. opens a session only if the first password is pending (decision 2: for that administrator) or the window is
   remembered (decision 3: for that user);
3. redirects to `/`, which is the console, the first-password page or the sign-in page accordingly.

`Service.DesktopLogin` loses its "first enabled administrator, no questions" behaviour: it receives the user to sign
in. The route answers only on the window's listener (decision 5); on the network address it is a 404 that does not
burn the ticket, so a machine of the network can neither use the secret nor spend it.

- *Alternative: drop the ticket and always show a page.* Rejected: the first-password page and the remembered
  window both need a proof that the request is the window's and not a browser of another account of the machine on
  the same loopback port. The ticket is that proof and already exists.
- *Alternative: a separate "window cookie" set at redemption, required by the first-password and remember routes.*
  Rejected as a second secret to keep: a session opened by the ticket carries the same proof.

### 2. First password: detected from the generated-password file, no schema change

"The administrator has no password of their own" is defined as: `<data>/admin-password.txt` exists and its content
is still the password of the first enabled administrator (one bcrypt comparison, made when the window's server is
built and again when the password is saved). That covers, with one rule and without touching `EnsureAdmin`:

- a first start (`EnsureAdmin` generates the password and writes the file, as today);
- an installation that has only used the window (the file was written at its first start and never used);
- an installation started with `admin_password`, or whose password was changed in the console or reset with
  `reqfire users reset-password`: the file is absent or stale, so the window shows the sign-in page.

While pending, the ticket signs the window in as that administrator (what it does today, limited to this state) and
`GET /api/auth/me` carries `"setup": true`, for that session on the window's listener only. `App.vue` then shows the
first-password form instead of the console. `POST /api/auth/setup {password, remember}` (window listener, that
session, pending state re-checked) stores the hash with `hashPassword` (its existing rule: 8 to 72 bytes), ends the account's other
sessions as `ChangePassword` does, deletes the file, records the remember choice and audits `auth.setup`. The current
password is not asked: the person never knew it, and the window has just proved itself.

- *Alternative: a `must_change_password` column on users.* Rejected: a migration, and existing installations would
  need the same file comparison to fill it in.
- *Alternative: do not create `admin` until the window is given a password.* Rejected: `EnsureAdmin` is shared with
  `serve` and the CLI, and an installation with no user at all has more states to test than one with a known flag.
- The first-password page is enforced by the page, not by every route: the session behind it is an ordinary
  administrator session, as the window's session is today. What the server enforces is that network serving cannot
  start in that state (decision 6).

### 3. Remembered window: one row, checked at start

A row `desktop.remember` in the `settings` table holds `{user_id, check, expires_at}`, where `check` is the SHA-256
of the user's stored password hash. It is written when a sign-in or the first-password save arrives on the window's
listener with `remember: true`, with `expires_at` 30 days ahead, and deleted when such a sign-in comes with
`remember: false` or the user signs out there.

At redemption (decision 1) the row is honoured when it has not expired, the user is enabled and `check` still matches
the user's password hash; then a session is opened, `expires_at` moves 30 days ahead and `auth.desktop` is audited
with "remembered sign-in". Otherwise the row is deleted and the sign-in page is shown. Comparing `check` at start
covers every place a password can change (the console, the Users page, the CLI) without a hook in each. A disabled
account needs one hook, because it may be enabled again before the window next starts: `SaveUser` already ends the
user's sessions when the role changes, the account is disabled or the password is set, and deletes the row for that
user in the same branch.

The option is ticked by default: remembering protects nothing on a computer whose account already owns the data
directory, and an app that asks for a password at each start is the friction `add-desktop-app` removed. The period is
a constant.

- *Alternative: a long-lived cookie kept by the webview.* Rejected: whether WebKitGTK (through Wails' purego
  backend) and WebView2 keep cookies between starts was not verified and differs per platform; a row in the database
  behaves the same everywhere and is testable without a window.
- *Alternative: ask at every start.* Simpler by a few lines; kept as the behaviour when the option is unticked.
- A browser of the same machine that opens the window's loopback address sees the option too, and ticking it
  remembers that user for the window. It needs that user's password and yields a window signed in as that user:
  nothing is gained that the password did not already give.

### 4. The session cookie is named after the data directory, not the port

`reqfire_session_<id>`, where `<id>` is the identity `cmd/desktop.go` already derives from the data directory for the
single-instance check (16 hex characters). The port changes at every start, so with the port in the name a browser
of the network would be signed out by each restart of the window and would pile up dead cookies, one per restart,
all sent with every request to that host. Two windows of two data directories still have two names, which is what
the port was for. `NewDesktop` receives the identity; `serve` keeps `reqfire_session`.

### 5. One handler, two listeners, told apart by the connection's local address

The network address is a second listener on the same Echo handler. Every request knows which listener it came
through: `http.LocalAddrContextKey` in its context is the local address of its connection, on any `http.Server`.

- **Host rule** (`onlyHost`): the `Host` header must equal that local address, `ip:port`. On the window's listener
  that is `127.0.0.1:<port>`, as today. On the network listener it is the address the browser dialled, also when
  listening on all addresses. A host name (DNS rebinding, or the computer's name) is refused with 403, and so is a
  browser that names a router's address. This is a defence against web pages, which cannot choose the `Host` their
  browser sends; it is not a filter on who connects: a program that reaches the port, through a port forward or a
  public interface, can send the expected `Host`. What keeps such a client out is the sign-in. Because the `Origin`
  checks of `guard` and of the WebSocket route compare with `r.Host`, they need no change: they hold for whichever
  address passed the Host rule.
- **Window-only routes**: `GET /api/auth/desktop`, `POST /api/auth/setup`, `POST /api/desktop/open`, and `GET` and
  `PUT /api/desktop/network` answer 404 unless the local address is the window's. `desktop/open` matters most: it
  would let any signed-in network user open links in the owner's browser.
- **What the page is told**: `"desktop": true` in the health answer, and `"setup"` in the session answer, only on
  the window's listener. A browser of the network gets the plain web console: no Network tab, no remember option.

- *Alternative: a second Echo instance with its own routes for the network.* Rejected: two route tables to keep in
  step, for a distinction one context value gives.
- *Alternative: accept a list of allowed host names.* Rejected for now (Non-Goals): the IP address is what the page
  shows to copy, and each accepted name widens the rebinding check.

### 6. The network listener: a small life cycle in `internal/server/desktop.go`

`desktopMode` gains the network server: `start(host, port)` binds `tcp4` on `host:port` and serves the same handler
with `echo.StartConfig` and its own cancellable context (same timeouts as the main listener, 5 s to finish requests
in flight); `stop()` cancels it. Echo's graceful stop only waits: it cancels no request and, when the wait runs
out, leaves the connections open. So the two realtime routes (`/client/ws`, whose connection is hijacked, and
`/client/sse`, a streamed answer) note the sessions opened through the network listener, `stop()` closes exactly
those first, and `StartConfig.OnShutdownError` closes the server (`http.Server.Close`, kept from `BeforeServeFunc`)
when the 5 s run out, which ends any other answer still being streamed. The window's own sessions survive a
switch-off. `serveConsole` stops the network server when its context ends, before it waits for the runs.

Start is refused, at the API and at window start alike, while the first password is pending (decision 2). The
self-test never starts it.

Applying a change: validate, stop the current listener, store the choice, start the new one. The stored choice is
what the administrator asked for; whether it is being served is run-time state kept beside it (`serving`, or an
error code). A bind failure therefore answers 200 with the state "on, not serving: port in use", shown in the group
with a "Try again" that saves the same values; the window is never affected. At window start the stored choice is
applied the same way, the outcome goes to the system log (`network.start` or `network.error`), and the page tells an
administrator after sign-in: where the console is being served, or why it is not.

### 7. Where the choice is stored: its own row in the database

A row `desktop.network` in the `settings` table: `{enabled, host, port}` (`host` is an IPv4 address or `0.0.0.0`).
Read and written by `GET` / `PUT /api/desktop/network` (administrator, window listener). `GET` also returns the
run-time state, the addresses to open, the IPv4 addresses of the computer to choose from (`net.InterfaceAddrs`,
loopback left out) and whether the first password is pending.

- Not inside the `Settings` struct: that document is readable by every role and is written into the settings export,
  and an imported file must never open a port on another computer.
- Not in the TOML file: it is optional, the program never writes it, and a window deliberately ignores its `addr`.
- `serve` never reads the row. It survives restarts of the window. A specific address narrows where that happens,
  it does not tie the choice to one network: on a network where the computer has another address nothing listens,
  but one that hands out the same address is served again. Hence the notice at start (decision 6), and the form
  preselecting the first private address rather than "all addresses", which follows the computer everywhere.

`PUT` is audited by `guard` like every state-changing administrator route, with the detail "network serving on
192.168.1.10:8080" or "off".

### 8. Validation, errors and the firewall

- Refused before anything is stored (422 with the field): `host` not `0.0.0.0` nor an IPv4 address the computer has
  now; `port` outside 1024 to 65535. Refused with 409: first password pending.
- Bind errors become three codes the page translates: "port in use", "address not on this computer" and "port not
  permitted"; anything else shows the system's message. The error numbers differ per system (POSIX `EADDRINUSE`,
  `EADDRNOTAVAIL`, `EACCES`; Winsock 10048, 10049, 10013, which Go does not map to the POSIX names), so the mapping is
  a small table per platform, in two files as `cmd/umask_unix.go` and `cmd/umask_windows.go` already are.
- The firewall cannot be seen from the process. The group says so in one sentence, and the desktop guide gives the
  specifics: Windows asks once to allow the program on private networks (an administrator account is needed);
  `ufw allow <port>/tcp` or the firewalld equivalent on Linux. "Serving" in the page means "listening", and the text
  says that.

### 9. Cookies and plain HTTP

A window already forces `secure_cookie` off (`NewDesktop`), because a `Secure` cookie is not stored over plain HTTP;
the network address is plain HTTP as well, so the same cookie works there: HTTP-only, `SameSite=Lax`, not `Secure`.
Nothing is added for encryption; the Network group states it before the switch and while it is on: the traffic,
passwords and session cookie included, can be read by anyone on that network.

### 10. Sign-in limit and audit on the network

Both already apply: the network listener serves the same `POST /api/auth/login`, and `clientIP` is the peer's
address. One gap is closed. The per-user limit counts failures from every address together, so a machine of the
network could keep `admin` locked out of its own window by failing five times a minute. `Service.Login` keys that
counter by where the attempt comes from: `u:<name>` for remote addresses, a separate key for loopback ones. The
per-address limit keeps its value.

A second gap is in how the counters are used. `Login` asks "blocked?" first and records the failure only after the
bcrypt comparison, under two separate locks, so attempts that arrive together all pass the check before any of them
is counted: the limit of five holds for attempts in a row, not for a burst. The counters get one operation that
checks and counts the attempt under one lock, before the comparison, and takes the count back when the sign-in
succeeds.

These two corrections are the only code that also runs in `serve`: failed sign-ins made on the server machine itself
no longer count against, nor are blocked by, those from the network, and a burst is limited like a sequence. Behind
a reverse proxy on the same host every client is loopback, so the first changes nothing there.

### 11. Frontend

- `Login.vue` gains a second mode in the same card and styles: the first-password form (the account name, the
  password typed twice, the remember option) besides the sign-in form, which gains the remember option when
  `session.health.desktop`. No new page component.
- `App.vue`: shows that form while `session.user.setup`; after boot, for an administrator in the window, reads
  `/desktop/network` once and raises an error toast when the choice is on and not being served.
- `Settings.vue`: a "Network" tab when `session.health.desktop` and the user is an administrator: the switch, the
  address select ("All addresses of this computer" and each address), the port, the warning, the state with the
  addresses and a copy button, the firewall sentence, and a line saying that other people need an account (Users)
  and reach the console only while the window is open.
- All strings in English in the source, with their `pt-BR` entries.

### 12. Self-test

`ready` closes on the first `GET /api/auth/me` that arrives on the window's listener, answered or refused, instead of
the first signed-in call: the page is loaded and has asked who is signed in. It therefore passes on fresh data (first
password pending, signed in by the ticket), and on data with a chosen password (sign-in page).

### 13. `reqfire serve`

Nothing in `cmd/serve.go`'s behaviour, the configuration or the first-start password changes. The only shared code
that behaves differently is the sign-in counter of decision 10 (both corrections) and `SaveUser` deleting a row that
only a window writes (decision 3).

### 14. The theme is kept on the account, as the language is

The window listens on `127.0.0.1:0`, so its origin changes at each start and the `localStorage` where `themes.js`
keeps the theme and each theme's look is empty every time. The language never had the problem because it is saved on
the account (`PUT /auth/lang`). The theme follows the same path: `users.theme` holds what the page writes
(`<id>:flat` or `<id>:volume`), `PUT /api/auth/theme` (any signed-in user) stores it after checking only its shape
(`[a-z0-9:-]`, up to 64), and the signed-in user's answer carries it. `useDefaultTheme` applies it when this browser
has no stored theme, and shows the default theme for an account with none or with an id that is not in the registry
(so that the theme of the account signed in before does not stay for the next one); the menu saves each pick on the
account when somebody is signed in. Picking a look now also stores the theme in the browser, so that "this browser
chose" has one test; a pick made in the page counts as a choice too, for a browser whose storage is blocked. An edit
of the account in Users leaves the column out of its update, so it cannot write back a theme read before the user
picked another.

- *Alternative: a fixed port for the window, to keep its storage.* Rejected: a second window, or any program on that
  port, would stop the first; and the web console would still forget the theme on another machine.
- *Alternative: validate against the list of themes on the server.* Rejected: the list lives in the frontend, and a
  second copy would have to follow every new theme.
- Before sign-in the window shows the default theme: nobody is known yet. A remembered window never shows that page.

## Risks / Trade-offs

- [Passwords and sessions cross the network unencrypted] → Stated in the group before and while it is on; off by
  default; the encrypted path is documented (`serve` behind HTTPS).
- [A laptop carried to another network serves the console there: always with "all addresses", and with a specific
  address wherever the same address is handed out] → A specific address is preselected; the warning under "All
  addresses" says it follows the computer to every network; at each start the administrator is told that the console
  is being served and where; the sign-in still stands in front of everything.
- [The port is reachable from outside the local network (a port forward, a public interface)] → The Host rule stops
  web pages, not programs; the group says that whoever can reach the port may try to sign in, and the attempt limit
  and the audit apply. Filtering by source is the firewall's job (Non-Goals).
- [The firewall blocks the port and the page still says "serving"] → The wording is "listening on", with the
  firewall sentence beside it and the per-system steps in the guide.
- [A remembered window opens the console to whoever sits at the unlocked computer] → Same as before this change,
  now optional (untick it) and bounded to 30 days without use; the operating-system account was always the boundary.
- [The first-password state is an administrator session with no password, as today] → Only for the window (ticket,
  loopback), only until a password is chosen, and network serving cannot start in it.
- [Network users' tests run in the window's process and stop when it closes] → The existing close confirmation
  already counts every queued or running run; the group says people reach the console only while the window is open.
- [`http.LocalAddrContextKey` missing from a request (a test calling the handler directly)] → Treated as "not the
  window": window-only routes answer 404 and the Host rule refuses, so the failure is closed. The helpers of
  `desktop_test.go` call the handler directly today, so they are changed to put the listener's address in the
  request context; what concerns the network listener is tested through real listeners.

## Migration Plan

1. Applied after `add-desktop-app` is archived (this change modifies and removes requirements of `desktop-app`, which
   becomes a main spec only then; `openspec validate` reports that as information, archive would refuse it).
2. Upgrade of a window installation: at the first start the generated-password file still matches, so the person
   chooses a password once; with the option ticked the window then opens signed in as before. Nothing to do by hand.
3. An installation whose administrator already has a chosen password sees the sign-in page at the first start of
   the window.
4. The session cookie of the window changes name once: a session left from the old version is ignored.
5. `serve`, the container and the CLI: no action.
6. Rollback: the previous version on the same data directory. It ignores the two new rows; if a password was chosen
   the old window still enters by itself, and the generated-password file is gone, which is harmless.

## Assumed defaults

Four product choices were proposed to the owner, who answered "go on" without naming them: they are taken as
accepted. Each is one value in one place, so that changing it later touches one line of code, one spec sentence and
one test:

| Choice | Assumed | Where it lives | To change it |
|--------|---------|----------------|--------------|
| "Keep me signed in on this computer" | offered, ticked by default | the initial value of the checkbox in `Login.vue` | untick the initial value; or remove the option and the `desktop.remember` row (group 3 of the tasks) to ask at every start |
| How long a window stays remembered | 30 days without the window being opened | one constant beside the `desktop.remember` code | change the constant, the "30 days" of the "Remembered window" requirement and of the guides |
| Address the Network form starts with | the first private IPv4 address of the computer, not "all addresses" | the form's initial value in `Settings.vue` | preselect `0.0.0.0` instead; the server accepts both either way |
| Network serving after the window restarts | comes back on if it was on | the start of the window's server applies the stored `desktop.network` row | skip that call at start (the row then only prefills the form) and drop the "Restart" scenario |

## Open Questions

None that change the specs or the tasks.
