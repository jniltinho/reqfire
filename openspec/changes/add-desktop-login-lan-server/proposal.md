# Proposal

## Why

The desktop window opens signed in as the administrator with no password, while the administrator's real password is
a generated one in a file nobody reads; and the console it serves answers only that window. So a person who uses
Reqfire as an app has no password of their own, and cannot let a colleague on the same network open the console to
run a test: for that they must stop using the window and learn `reqfire serve`. Giving the window the same sign-in
as the web console, with a password the owner chooses on first start, is what makes it safe to offer the second half:
a switch in Settings that serves the console on the local network.

This builds on `add-desktop-app` (not archived yet): it changes requirements that change introduces, so it is
applied after it.

## What Changes

- **Password chosen on first start**: while the administrator's password is still the generated one (a first start,
  or an installation that has only ever used the window), the window shows one page, "Choose the administrator
  password", and nothing else. Saving it removes the generated-password file and opens the console.
- **BREAKING** **The window signs in like the web**: once a password is chosen, the window shows the console's
  sign-in page (user name and password) instead of entering by itself. People who use the window today are asked
  once to choose a password after the upgrade; nothing is lost and no account changes.
- **Keep me signed in on this computer**: the window's sign-in and first-password pages carry this option, ticked by
  default. With it, the window opens signed in for 30 days after it was last opened; without it, the window asks at
  every start. It is not offered by `reqfire serve` nor on the network address. Signing out, a changed password or
  role, or a disabled account forgets it.
- **The start secret stays, with less power**: the window still proves itself to its own console with the one-time
  secret, but the secret now only says "this is the window starting". It signs the window in only while the first
  password is pending or the window is remembered, and it is never accepted on a network address.
- **Serve on the network (Settings, in the window only)**: a new "Network" group where an administrator turns
  network serving on or off and picks the listening address (one of this computer's IPv4 addresses, or all of them)
  and the port. While it is on, people on the same network open the console in their browsers at the address the
  page shows and sign in with their own accounts; tests they start run inside the window's process.
- **Guard rails for the network**: it cannot be turned on while the administrator's password is still the generated
  one; the page warns that traffic, passwords included, is not encrypted and that whoever can reach the port may try
  to sign in; a request must name the very address it arrived on (host names are refused, which stops DNS
  rebinding); window-only routes are refused there; failed sign-ins from the network cannot lock the window's owner
  out, and the attempt limit holds under simultaneous attempts; turning it on and off is audited.
- **Clear state and errors**: the Network group shows whether the console is being served and the addresses to
  copy, or why it is not (port in use, address no longer on this computer, port not allowed), and reminds that the
  system's firewall may have to allow the port. When the window starts with network serving on, the administrator is
  told, served or not. The choice is stored per installation, survives a restart of the
  window, and is not part of the settings export.
- **The window keeps its theme**: the theme and look a user picks are saved on the account (as the language is) and
  applied where the browser chose none. The window's address changes at each start, so its browser storage never
  outlived it and it went back to the default theme every time.
- **`reqfire serve` keeps its behaviour**: same listen address, same sign-in, same first-start password file. It
  never reads the window's network setting. The sign-in attempt limit it shares with the window gets the two
  corrections above.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `desktop-app` (introduced by `add-desktop-app`): the window signs in with a password instead of by itself; first
  password on first start; remembered window; what the start secret may do; serving on the network, its address
  check, its preconditions, its state and errors; what the self-test waits for.
- `platform-settings`: the Settings page gains the Network group in the desktop window; the settings export leaves
  the network serving choice out.

## Impact

- **Code**: `internal/server/desktop.go` (start secret, first password, remembered window, the network listener,
  the address check, window-only routes), `internal/server/server.go` and `routes.go` (sign-in and sign-out learn
  "remember", health and the session answer say what the page must show), `internal/service/auth.go` (pending first
  password, remember record, failed sign-ins counted apart for the machine itself and for the network), a small
  `internal/service` file for the stored network choice, `cmd/serve.go` and `cmd/desktop.go` (pass the window's
  identity, stop the network listener on exit), `internal/desktop` (the self-test only).
- **Frontend**: `frontend/src/pages/Login.vue` (first-password form, the "keep me signed in" option), `App.vue`
  (which page to show, the notice when network serving could not start), `pages/Settings.vue` (Network tab),
  `locales/pt-BR.js`.
- **API** (desktop mode, window only): `POST /api/auth/setup`, `GET` and `PUT /api/desktop/network`; `remember` in
  `POST /api/auth/login`. For every mode: `PUT /api/auth/theme`, and `theme` in the signed-in user's answer.
- **Data**: two rows in the existing `settings` table (`desktop.remember`, `desktop.network`), and one new column, `theme`, on `users` (added by the automatic
  migration, empty for existing accounts). The
  session cookie of the window is named after the data directory instead of the port, so it survives a restart.
- **Dependencies**: none added.
- **Docs**: `docs/en/desktop.md` and `docs/pt-BR/desktop.md` (sign-in, first password, serving on the network,
  firewall notes for Windows and Linux), README (EN, PT-BR) where it says the window needs no password, upgrade note.
- **Not affected**: `reqfire serve`, the container image, the command line, API tokens, roles.
