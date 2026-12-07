# Proposal

## Why

Reqfire is a console served over HTTP plus a command line: to use it on a workstation a person must start `serve`,
keep a terminal open and find the URL in a browser, which is more than most people who just want to test an API will
do. A desktop window, opened by starting the program with no command, makes the same tool usable as an app, and one
binary that is the app, the server and the CLI keeps a single download and a single code path.

A desktop app cannot ask for a Redis server, and the server does not need one either: runs are already stored in
SQLite and `serve` already executes them in-process wherever Redis is absent (Windows, a laptop). Redis, Asynq, the
`worker` command and the process supervisor in the image exist only to run the same executor in a second process on
the same host. Removing them leaves one execution path for the window, the server and the container.

## What Changes

- **Desktop window**: starting `reqfire` with no command opens a native window (Wails v3, the system's webview) that
  shows the console. A `desktop` command does the same explicitly. Linux amd64 first, then Windows 11 amd64; macOS
  and Linux arm64 later.
- **Same interface, one frontend**: the window loads the very console the browser loads, from the same embedded
  files, through the same API. There is no second frontend: `frontend/` stays the only SPA.
- **Local and signed in**: in desktop mode the console is served only on the loopback interface, on a port chosen
  at start, and the window is signed in as the administrator without a password prompt. Any other client that
  reaches the port still has to sign in.
- **One process, no Redis**: runs always execute inside the process that serves the console (`serve` or the window),
  queued in the application database. There is one service to start and nothing else to install.
- **BREAKING** Redis support is removed: the `worker` command, the Asynq dependency, and Redis and supervisord in the
  Docker image (the container runs `reqfire serve` alone). `redis_addr`, `redis_password` and their environment
  variables are still accepted, ignored, and reported once in the log, so existing configuration keeps starting.
  Runs that were queued when an installation is upgraded are executed after the upgrade.
- **BREAKING** `reqfire` with no command opens the window instead of printing the help (the help is `reqfire --help`).
  Where no window can be opened (no display session, a build without the desktop) it prints the help as before.
- **BREAKING** (new installations only) the data directory, when none is configured and `./data` does not exist, is
  the user's own application-data folder, so the window and the command line find the same data wherever they are
  started. Installations that have `./data`, or that set `data_dir` or `REQFIRE_DATA_DIR`, keep their folder.
- **Still one binary, no CGO**: on Linux the window libraries (GTK 4, WebKitGTK 6.0) are looked up at run
  time and are needed only to open the window; `serve` and the CLI keep running on servers that do not have them.
  The window is compiled in with the `desktop` build tag, which the release builds for Linux amd64 and Windows use;
  a plain `go build` leaves it out (the container image, Linux arm64, and platforms the window toolkit does not
  support, such as FreeBSD). The Linux amd64 release binary, which has the window, is no longer statically linked:
  it needs the system's C library (glibc), so it does not run on Alpine; the container image and the arm64 archive
  stay static.
- **Linux AppImage**: besides the archive, a `reqfire-<version>-x86_64.AppImage` with the binary, its desktop entry
  and icon, for a double-click start with no installation. GTK 4 and WebKitGTK 6.0 come from the system.
- **Repository layout**: `internal/desktop` is the only package that imports Wails; `desktop/` holds the packaging
  and platform resources (icons, the Linux desktop entry, the Windows resources, the window checks); desktop-only
  frontend code, if any is needed, lives in `frontend/src/desktop/` and loads only inside the window.

## Capabilities

### New Capabilities

- `desktop-app`: the native window: how it starts, what it shows, how it is served and signed in, its data, its
  life cycle (single instance, closing during a run), files and links, missing-runtime messages and its self-test.

### Modified Capabilities

- `command-line`: the `desktop` command and the default with no command; the `worker` command removed; the retired
  Redis settings; how the data directory is chosen when none is configured.
- `packaging`: the single binary now contains the desktop window (still without CGO); the build without the window;
  what the Linux and Windows archives carry; the Linux AppImage; double-click on Windows; the image runs one process,
  without Redis or a supervisor.
- `test-runs`: runs are always queued in the database and executed in-process; the requirement for execution
  "without a queue server" is folded into that; stopping waits for the results to be stored; a starting process no
  longer marks as interrupted a run another live process is executing.
- `packaging` also drops the outdated rule that the repository has no remote and no CI workflow (it is public and
  releases from CI since v0.4.0), keeping the rule about what must never be committed or sent to a build.

## Impact

- **Code**: new `internal/desktop` (Wails, window, loopback start, sign-in ticket); `cmd` (root default, `desktop`,
  `worker` removed); `internal/jobs` (only the in-process queue stays); `internal/config` (data directory resolution,
  Redis settings ignored); `internal/server` (desktop sign-in route, Host check in desktop mode, `desktop` in the
  health answer, health without Redis and worker causes, the session cookie renamed `reqfire_session`); the Dashboard's "Test engine" card goes, since the engine
  is the process itself; small `frontend/src/desktop/` bridge only if links or downloads need it.
- **Dependencies**: added `github.com/wailsapp/wails/v3` (v3.1.x) and, through it, `github.com/ebitengine/purego`;
  removed `github.com/hibiken/asynq` and, with it, `github.com/redis/go-redis`. Run-time only on Linux desktops: GTK 4
  and WebKitGTK 6.0 (Ubuntu 24.04+, Debian 13, Fedora 40+). Windows: WebView2 (part of Windows 11).
- **Build and release**: `Makefile`, `Dockerfile.build`, `Dockerfile` (built without the window; no `redis-server`, no
  `supervisor`; `docker/supervisord.conf` deleted), `docker-compose.yaml`, `release.yml`; the Linux amd64 and Windows
  archives gain the window, an icon and (Linux) a desktop entry; a new AppImage artifact.
- **Docs**: README (EN, PT-BR), a desktop guide in `docs/en` and `docs/pt-BR`, `docs/en/windows.md` and its PT-BR
  twin (double-click), the run-lifecycle diagrams (no Redis queue, no worker), the `create-release` skill (new
  artifacts and checks), `openspec/config.yaml`'s project context.
- **Upgrade**: an installation that runs `reqfire worker` as a service must drop that service. The container needs
  no action: the new image starts `serve` alone and `/data/redis` can be deleted.
- **Not affected**: the HTTP API of runs, the database schema, stored settings (`limits.worker_concurrency` keeps its
  name: how many runs execute at the same time).
