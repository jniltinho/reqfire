# Design

## Context

See proposal.md for the motivation. What shapes the approach:

- Today `reqfire serve` builds one `http.Handler` (Echo) that serves the embedded SPA (`web/dist`, built from
  `frontend/`) and the API under `/api`. Without Redis, `serve` already executes runs in-process (`jobs.NewInline`);
  with Redis, `serve` enqueues and a separate `worker` process executes (`jobs.RunWorker`).
- A run is a row in SQLite from the moment it is started (status "queued"). At start, the in-process queue takes
  the queued rows in order (`Service.Recover`), so the queue already survives a restart without Redis. The Redis
  worker opens the same SQLite file, so it can only run on the same host as `serve`: Redis never spread execution
  over machines, it only moved it to a second process.
- The SPA talks to its own server with streamed `fetch` answers and a WebSocket (`/api/client/ws`). Sessions are
  HTTP-only same-site cookies; state-changing requests need a same-origin `Origin` and `X-Requested-With`.
- The project is one static binary built with `CGO_ENABLED=0`; the container image is Debian slim with
  `redis-server` and `supervisor` installed, running Redis, `serve` and `worker` under supervisord.
- The data directory defaults to `./data`, relative to where the program is started.
- The author's other desktop apps (`kvm-gui`, `go-microsip`, `goXterm`) use Wails v3.1 with Cobra, one binary that is
  the GUI by default and the CLI with commands, and build Linux with the `purego` tag (`CGO_ENABLED=0`, GTK 4 and
  WebKitGTK 6.0 loaded at run time), Windows with WebView2 and no CGO. Only one package imports Wails.
- Wails v3.1 has window backends for Linux, Windows and macOS. It has none for FreeBSD.

## Goals / Non-Goals

**Goals:**

- One binary: no command opens the window; `serve`, `run` and the rest work as today.
- One execution path: runs execute in the process that serves the console, in the window, on a server and in the
  container. No Redis, no Asynq, no `worker` command, no supervisor.
- The window and the browser show the same console, from the same build of `frontend/`, with no feature gap.
- No CGO, no new requirement for servers and containers.
- A layout where the desktop is one package and one folder, removable with a build tag.
- Linux amd64 first, then Windows 11 amd64, each proven by an automated window check.

**Non-Goals:**

- A second frontend, or desktop-only pages. No Wails bindings for application features: everything stays HTTP.
- macOS, Linux arm64 desktop, `.deb`/`.rpm`, installers (MSI/NSIS), auto-update, tray icon, remembered window size.
- A FreeBSD desktop window (no backend in Wails); FreeBSD gets the headless build only.
- Executing runs in a process other than the one that serves the console, or spreading one test over machines.
- Renaming the `limits.worker_concurrency` setting, or changing the base image of the container.
- Bundling GTK/WebKitGTK inside the AppImage.

## Decisions

### 1. The window loads the console from an in-process loopback server

`desktop` starts the same server as `serve`, bound to `127.0.0.1:0`, then opens a Wails window whose URL is
`http://127.0.0.1:<port>/`. The SPA, the API, cookies, streaming and the WebSocket work exactly as in a browser,
because for the page it *is* the web console.

- *Alternative: give Wails' asset server the Echo handler (no port).* Rejected: the asset server answers requests
  intercepted from the webview and cannot upgrade a connection, so the WebSocket tab would not work, and streamed
  answers depend on each platform's interception. It would also be a second transport to test on every platform.
- *Alternative: Wails bindings (Go methods called from JS).* Rejected: a second API surface and a second frontend
  code path, the opposite of "same interface".
- Cost: a local port. Mitigated by decision 3.

### 2. One frontend

`frontend/` stays the only SPA and `web/dist` the only build. The server's health answer gains `"desktop": true` in
desktop mode. What a webview lacks (a tab to open a link in, a place to show a saved file) is made up for by a
few lines of script that the window injects into the page (`WebviewWindowOptions.JS`, in `internal/desktop`): the
browser never receives them, and no `frontend/src/desktop/` module is needed.

Checked in the window on Linux (WebKitGTK 6.0, GTK 4.22, Ubuntu 26.04, under Xvfb):

| Check | Result |
|-------|--------|
| Dashboard, sign-in by ticket | renders, signed in as the administrator, no password asked |
| Realtime: WebSocket through the console | connects, a message goes and its echo comes back |
| Realtime: streamed answer (SSE) | events arrive one by one while the stream is open |
| Export by `blob:` + `a[download]` (PDF, CSV, JUnit, scenario JSON) | saved unaided in the user's downloads folder (`XDG_DOWNLOAD_DIR`; the home folder when the desktop defines none), an existing file of the same name is replaced |
| Export by navigation to an attachment (collection, environment) | saved the same way, the window stays on the console; both now go through the `download` helper like the others |
| Link to a console address with `target=_blank` (plan JSON Schema) | nothing happens unaided → the injected script fetches it and saves it as a file |
| Link to another site | would replace the console unaided → the injected script hands it to `POST /api/desktop/open`, which opens the system browser |
| File inputs (Import requests) | the system's file chooser opens (the desktop portal's where there is one, GTK's own otherwise) and the file is imported |

A saved file shows nowhere (a webview has no download bar), so the injected script raises `reqfire:saved` when an
`a[download]` is clicked and the console answers with a toast naming the file ("Saved in your downloads folder").
No native save dialog was needed.

- *Alternative: `frontend-web` and `frontend-desktop`, or `frontend/web` and `frontend/desktop`.* Rejected: two trees
  must be kept identical by hand to meet "same UI/UX"; any shared-code extraction to avoid that is more structure than
  the two or three desktop-only lines justify.

### 3. Loopback only, Host check, one-time sign-in

- Listen on `127.0.0.1` only. In desktop mode a middleware refuses any request whose `Host` is not
  `127.0.0.1:<port>` (DNS rebinding).
- Sign-in: at start the process creates 32 random bytes (the ticket), keeps them in memory, and opens the window at
  `/api/auth/desktop?ticket=<hex>`. The route exists only in desktop mode; it compares in constant time, burns the
  ticket on first use or after 30 s, creates a normal session for the first active administrator, sets the usual
  cookie and redirects to `/`. The ticket is never logged (the access log masks the query of this route) and the
  audit trail records "desktop sign-in" without it. With no active administrator the route redirects to the sign-in
  page.
- The ticket answer carries `Cache-Control: no-store` and `Referrer-Policy: no-referrer`. A webview may still keep
  the URL in its own history; by then the ticket is burnt, so the promise is "single use", not "never on disk".
- Desktop mode overrides three settings a server configuration may carry, whatever the file or environment says:
  `addr` (always `127.0.0.1:0`), `public_url` (empty, so the WebSocket origin is the loopback one: it is read in
  `internal/server/client_realtime.go`) and `secure_cookie` (off: a `Secure` cookie is not stored over plain HTTP
  and the window would never be signed in).
- Cookies are scoped by host, not by port, and webviews of two windows may share one cookie store. The session
  cookie is therefore `reqfire_session_<port>` in desktop mode, so two windows (two data directories) do not
  overwrite each other's session. In `serve` the cookie is renamed from `ovt_session` (a leftover of the old
  project name) to `reqfire_session`; the old name is not read, so browsers sign in once more after the upgrade.
- Everything else of access control is untouched: the origin of the page is `http://127.0.0.1:<port>`, so the
  existing same-origin and WebSocket `Origin` checks apply as they are.

- *Alternative: no authentication in desktop mode.* Rejected: any local process or other user of the machine could
  drive load tests and read stored secrets through the port.
- *Alternative: show the sign-in page.* Rejected: a single-user app that asks for a generated password on every
  start is the friction this change removes. The password still exists (`admin-password.txt`) for the browser.

### 4. Execution is always in-process; `desktop` is `serve` plus a window

Redis is removed from the whole project, not made optional:

- `internal/jobs` keeps only the in-process queue (`NewInline`, `Enqueue`, the hourly prune). `NewRedis`, `RunWorker`,
  the Asynq logger adapter and `config.Queued` go; `go mod tidy` drops `asynq` and `go-redis`.
- `serve` always starts the in-process queue with `limits.worker_concurrency` executors (1 to 8, read at start, as
  today). The `worker` command is deleted, with no stub: Cobra's "unknown command" is the message.
- `Service.Queue` and its interface stay, because the CLI's local `run` leaves it nil and executes the run itself;
  `WorkerAlive` goes. Health is "the database answers"; the causes `redis` and `worker` go. The Dashboard's
  "Test engine" card and its `worker` / `worker_error` fields go, and so does `queue` in the meta answer (the
  frontend does not read it).
- Configuration: the file decoder refuses unknown keys, so deleting `redis_addr` and `redis_password` would stop
  an upgraded installation at start. They stay in the struct, marked retired, with their environment variables;
  nothing reads them except one warning in `serve`.
- Container: the final stage loses `redis-server` and `supervisor`; `docker/supervisord.conf` is deleted;
  `docker/entrypoint.sh` keeps its first half (a command given to `docker run` is executed as is) and ends with
  `exec reqfire serve`, so the program is PID 1 and receives `SIGTERM` directly. `REQFIRE_REDIS_ADDR` leaves the
  image's environment; `redis/` leaves `.gitignore` and `.dockerignore`.

`desktop` and `serve` go through one function that builds the service, the in-process queue and the HTTP server;
`desktop` adds the loopback address, the ticket and the window.

Three defects of today's in-process queue become everyone's once it is the only path, so they are fixed here:

- *Exit before the results are stored.* `serve` returns when the HTTP server has shut down, while the executors are
  goroutines nobody waits for (`jobs.NewInline`), so a stopped run may never be written. The queue gains `Wait`:
  after the context is cancelled, the start-up function waits for the executors (they stop within 5 s) before
  returning. On shutdown the executor skips the server-log read that follows a run.
- *A starting process interrupts someone else's run.* `Service.Recover` marks every "running" row interrupted, also
  the run a `reqfire run` in a terminal is executing at that moment; with a window people open and close, that
  becomes likely. Whoever executes a run holds a file lock `run-<id>.lock` in the data directory for its duration
  (the `flock` library `database.Lock` already uses); `Recover` interrupts only the running rows whose lock it can
  take. No schema change.
- *Start-up blocked by the backlog.* `NewInline` pushes the recovered runs into a 10,000-slot channel before
  returning; a larger backlog would hold the HTTP server back. The recovered runs are pushed from a goroutine.

Closing the window: if any run is queued or running, a native confirmation dialog is shown. On confirmation the
window cancels the queued runs (`CancelRun`), then cancels the same context `serve` cancels on SIGTERM and waits as
above. `serve` leaves queued runs queued (they execute at the next start); the window does not, so opening the app
never starts a load test by itself.

- *Alternative: keep Redis as an option for servers and add `serve --worker` (the first version of this change).*
  Rejected: two execution paths to test and document, and an external service plus a supervisor in the image, for a
  queue SQLite already persists. It bought no scale-out either (see Context).
- *Alternative: remove Redis only from the desktop.* Rejected: same two paths, and the container would stay three
  processes for what one does on Windows today.
- What is given up: a crash or memory exhaustion of the load engine now takes the console down with it in the
  container too (already true wherever Redis is absent). The process restarts under Docker's restart policy and
  marks the run interrupted.

### 5. Default command, and where no window can open

The root command's `RunE` calls the desktop. Before touching Wails it checks, in this order:

1. built without the `desktop` tag or for a platform without a backend → print help, exit 0;
2. Linux with neither `DISPLAY` nor `WAYLAND_DISPLAY` → print help, exit 0;
3. otherwise open the window; a missing library is an error with the package names (Wails' purego loader already
   produces that list), exit 1.

`reqfire desktop` skips the "print help" outcomes and exits 1 with the reason instead.

### 6. Data directory

`config.Load` resolves the data directory once, for every command: explicit setting → `./data` if it exists → the
user's application-data folder (`os.UserConfigDir`-style helpers per platform, see the spec). This is what makes
the window (started from a menu, with an arbitrary working directory) and `reqfire run` in a terminal see the same
data. `reqfire version --paths` prints the result.

- *Alternative: per-user folder only for `desktop`.* Rejected: the window and the CLI would silently use different
  databases.
- *Alternative: always the per-user folder.* Rejected: breaks every installation that has `./data`.

SQLite in WAL mode already allows the CLI beside a running `serve`; nothing changes for the window.

### 7. Build: one binary, no CGO, a tag to compile the window in

- Linux: `CGO_ENABLED=0 go build -tags "desktop production purego"`. Windows: `CGO_ENABLED=0 GOOS=windows go build
  -tags "desktop production"`. Both cross-build in the existing build container.
- `internal/desktop` has `desktop.go` (`//go:build desktop && (linux || windows)`, later `darwin`) and
  `desktop_off.go` (the opposite) with the same `Run` and `Available` functions. `cmd` imports only this package.
  A test (`go list -deps`) fails if any other package imports Wails.
- The tag is opt-in (`desktop`), not opt-out as first planned (`nodesktop`). The spike showed why: without tags Go
  picks Wails' cgo backend wherever a C compiler exists, so a plain `go build ./...`, `go test ./...`, `go vet` or
  `go install` fails on any machine without the GTK development packages. With the tag opt-in, everything that is
  not a release build behaves exactly as before this change.
- *Found in the spike:* purego needs the dynamic loader, so the binary with the window is dynamically linked against
  glibc (`libc`, `libdl`, `libpthread`) although no C is compiled. It runs on every glibc distribution and, without
  GTK installed, runs every command but the window (checked in `debian:bookworm-slim`); it does not start on musl
  (Alpine). The builds without the tag stay static.
- "Loaded at run time" means no link-time dependency, not "loaded on demand": see the next point. What the specs
  promise is that the libraries are *needed* only to open the window; the spike (task 1.3) proves a machine without
  them runs every other command with no warning, before anything is built on it.
- The container image and Linux arm64 build without the tag for now. FreeBSD and other platforms fall into
  `desktop_off.go` by the build constraint.
- Wails' Linux purego backend loads the libraries in a package `init`, so with the window compiled in, every
  command on a machine that *has* GTK pays that load. Measured on Ubuntu 26.04 (GTK 4.22, WebKitGTK 6.0):

  | | without the window | with the window |
  |---|---|---|
  | `reqfire version`, wall time | 30–40 ms | 50 ms |
  | `reqfire version`, peak RSS | 16 MB | 58 MB |
  | 500 agents for 10 s against `reqfire mock`, peak RSS | 96 MB | 135 MB |
  | same run, throughput | 42,985 req/s | 42,901 req/s |

  About 20 ms and 40 MB, paid only where GTK 4 and WebKitGTK are installed (a desktop); on a server without them the
  load fails at once and costs nothing. The time is within the budget, the memory is 10 MB over it.
- With the libraries missing, `application.New` crashes inside Wails before it reports them, so `internal/desktop`
  checks for them itself (it opens the same sonames) before touching Wails.

### 8. Windows: console subsystem, detach when started from Explorer

The Windows executable stays a console program, so `cmd`, PowerShell and CI keep getting output and exit codes
exactly as today. At start, with no command, if the process is the only one attached to its console (it was started
from Explorer, not from a terminal), it frees that console before opening the window.

- *Alternative: `-H windowsgui` (what `go-microsip` does).* Rejected here: PowerShell does not wait for a GUI-subsystem
  program nor take its exit code, which breaks `reqfire run` in scripts and CI (exit code 2 on failed criteria).
- Cost: a console window may flash for a moment on double-click. Measured on Windows 11 Pro 10.0.26200
  (`desktop/qa/windows/`, started by Explorer): the console host existed for about 50 to 100 ms (52 and 99 ms in two
  runs) and the window was up about 0.75 to 0.9 s after the start; no console window was seen in screen captures
  taken every second. Not disturbing, so the zip carries no shortcut.
- WebView2 missing (old Windows 10): a message box with the download address, exit 1.
- Found in the Windows 11 checks and fixed:
  - Cobra refuses a start from Explorer ("This is a command line tool") before any command runs:
    `cobra.MousetrapHelpText` is cleared.
  - Wails runs the window's `JS` option on Windows only for a page given as HTML, and holds `ExecJS` back until its
    own runtime reports ready in the page, which the console never loads. The window reports it
    (`wails:runtime:ready`) and runs the script after each `WebViewNavigationCompleted`. Without it a link to another
    site opened in a WebView2 pop-up instead of the browser.
  - On a screen smaller than the 1280x800 window (the VM's, or a laptop at 150% scaling) the title bar started off
    screen: the window starts maximised there.
- Differences that stay: an export shows WebView2's own Downloads panel (over the console's notice), and a file of
  the same name gets a number instead of being replaced as on Linux.

**The window's icon.** On Windows the window takes the icon of the executable (resource 3 of the `.syso`; without
it Wails falls back to `Options.Icon`, but Explorer then shows none). On Linux Wails 3.1's GTK 4 backend sets no
icon (`Options.Icon` is ignored), and KDE showed its generic Wayland icon. The window hands the PNG to GDK itself
(`gdk_toplevel_set_icon_list`, through purego): `_NET_WM_ICON` on X11, `xdg-toplevel-icon` on Wayland with GTK 4.18
and a compositor that has it (KDE Plasma 6.3). Elsewhere the desktop uses the installed `reqfire.desktop`; for
that the GTK application id is fixed (`io.github.jniltinho.reqfire`, the window's class on Wayland) and is the
entry's `StartupWMClass`, while on X11 the class stays the program name, `reqfire`, which is the entry's file name.

### 9. Layout

```
cmd/desktop.go            the `desktop` command and the root default
internal/desktop/         the only importer of Wails: window, start-up checks, ticket, platform files
desktop/linux/            reqfire.desktop, icon, AppImage recipe
desktop/windows/          icon, manifest, resource (.syso) generator
desktop/qa/               window checks: Linux container (Xvfb), Windows 11 VM (dockur/windows)
frontend/                 the one SPA (the window's few lines of page script live in internal/desktop)
```

### 10. Proving it works

- `desktop --self-test` (spec) is the unit of proof on every platform.
- Linux: a container (Debian 13: GTK 4, WebKitGTK 6.0, Xvfb, a session bus, bubblewrap for WebKit's sandbox) runs
  the self-test and a headless-server check (the release binary in an image with no GTK runs `serve` and `version`).
  This runs in CI.
- Windows 11: `dockur/windows` (Windows 11 in a container over KVM; this machine has `/dev/kvm`) with a shared
  folder holding the executable and a PowerShell script that runs the self-test, the CLI exit-code check and takes
  a screenshot, writing a result file back to the shared folder. This is a local, documented gate before a release,
  not CI.
- The AppImage is checked by running its self-test in the same Linux container.
- The Linux check runs on two distributions: Debian 13 (GTK 4.18) and Ubuntu 24.04 (GTK 4.14, WebKitGTK 2.52), the
  oldest the window is checked on. Both pass.
- The AppImage is made by hand in `desktop/linux/appimage.sh`: the official type 2 runtime (a dated release,
  pinned by its SHA-256 in `Dockerfile.build`) followed by a squashfs of the application folder. No `appimagetool`
  is downloaded or run during the build.

## Risks / Trade-offs

- [The console and the load engine share one process in the container] → Already the behaviour on Windows and on
  any `serve` without Redis; the engine is capped at 500 agents and `limits`; the health check and Docker's restart
  policy cover a crash, and the interrupted run keeps its partial results. Load from another machine is a second
  `reqfire` there, as before.
- [An installation runs `reqfire worker` as a service] → That service fails with "unknown command" after the
  upgrade while `serve` works alone; it is the first line of the release notes' upgrade section.
- [After a run ends, even cancelled, the process reads its server logs for up to 2 minutes when the scenario has a
  log connection, which would hold a closing window or outlive `docker stop`] → On shutdown that read is skipped
  (task 2.8); the run keeps its measured results and the logs can be fetched again from the run page.
- [A stale `redis_addr` suggests Redis is in use] → `serve` warns once at start that the setting is no longer used.
- [`docker stop` kills the container after 10 s by default] → A running run stops within 5 s of the signal; task
  7.5 measures the stop and sets `stop_grace_period` in the compose file only if it does not fit.

- [Wails' purego Linux backend is marked experimental] → It is what three of the author's apps ship; the cgo
  backend remains a fallback behind a make variable (`WINDOW=cgo`), at the cost of a dynamically linked Linux binary.
- [Library load at start-up on machines with GTK slows every CLI command and adds memory to load generation] →
  Measure in 1.3 (`reqfire version`, and peak RSS of a 500-agent run). Budget: under 50 ms and under 30 MB. Over
  budget, the release ships the Linux CLI/server archive from the build without the window and the window only in
  the AppImage; the specs' "single binary" scenario then changes. **Result: 20 ms, 40 MB (over the memory budget by
  10 MB), only on machines with GTK.** The implementation keeps the single binary the request asked for; switching
  to "window only in the AppImage" is a packaging change (task 7.1) that the owner can still choose.
- [The Linux amd64 binary with the window needs glibc and does not run on Alpine] → The container image and the
  arm64 archive stay static; an Alpine user of the amd64 binary uses the image, or builds without the tag. Stated
  in the README and the release notes.
- [Wails sets `WEBKIT_DISABLE_DMABUF_RENDERER` and may set `GDK_BACKEND` in `init`, for every command] → Harmless
  to a server process; covered by the headless-server check.
- [Downloads and file choosers inside WebKitGTK and WebView2 may not work out of the box] → On Linux they do
  (table in decision 2); Windows is checked in group 6.
- [Wails exits without a word when single-instance cannot reach the session bus, and crashes when GTK is missing]
  → `internal/desktop` tries the bus and the libraries itself first: without a bus the window opens and a second
  start is not noticed (one warning); without the libraries the user is told which packages to install.
- [A local port is visible to other processes of the machine] → Loopback only, Host check, one-time ticket, and
  normal authentication for everyone else.
- [The default with no command changes] → Help still appears wherever a window cannot; release notes call it out.
- [New installations store data in the user folder instead of `./data`] → `version --paths` prints it; `serve` logs
  the directory at start; docs updated; existing folders are untouched.
- [Heavy load from a GUI process] → Documented: for large tests use `serve` or the CLI on a server; the window is for
  authoring and moderate load.
- [WebKitGTK 6.0 is absent from older distributions (Ubuntu 22.04, Debian 12)] → Clear message; `serve` plus a browser
  keeps working there.

## Migration Plan

1. The window is additive. The three **BREAKING** items (no command opens the window, the data directory of new
   installations, Redis removed) are in the release notes' upgrade section.
2. Existing `serve` installations without Redis: no action. Scripts that relied on `reqfire` printing help with no
   command use `reqfire --help`.
3. Installations with Redis: stop and remove the `worker` service; Redis itself can be removed. `redis_addr` and
   `REQFIRE_REDIS_ADDR` may stay (ignored, with a warning) or be deleted. Runs queued at upgrade time are rows in
   SQLite and execute when the new `serve` starts; a run that was running is marked interrupted, as on any restart.
4. Container: pull the new image and recreate the container on the same `/data`. `/data/redis` is no longer read
   and can be deleted.
5. Rollback: the previous release on the same data directory (the schema does not change). For the window alone,
   build without the `desktop` tag; the data-directory rule is reverted by setting `REQFIRE_DATA_DIR`.

## Open Questions

- Whether the GitHub-hosted Windows runner has WebView2, which would let the Windows self-test run in CI as well as
  in the local VM. It does not change the plan: the local VM is the gate either way.
