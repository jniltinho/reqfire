# Tasks

## 1. Spike: prove the approach before building on it

- [x] 1.1 Add Wails v3.1.x to `go.mod` and a throwaway `internal/desktop` that opens a window on a loopback instance of the existing server, built with `CGO_ENABLED=0 -tags "production purego"`; verify on this machine (or the Linux QA container) that the Dashboard renders, a streamed answer arrives and the Realtime WebSocket tab exchanges a message
- [x] 1.2 Build the Linux QA image `desktop/qa/linux.Dockerfile` (Debian 13, GTK 4, WebKitGTK 6.0, Xvfb, session bus, bubblewrap) and verify the spike window starts in it under Xvfb
- [x] 1.3 Measure the cost of compiling the window in: `reqfire version` wall time and peak RSS of a 500-agent run against `reqfire mock`, with and without the `desktop` tag, on a machine with GTK; record the numbers in design.md and verify they are within the budget (50 ms, 30 MB), and that the same binary runs `version`, `serve` and `run` in an image without GTK or WebKitGTK with no warning; otherwise stop and revise the "Single binary" delta with the user before group 2 — measured (design.md, "Single binary"): the time is within the budget, the memory is 10 MB over it and only on machines with GTK; the single binary is kept and released as is, by the owner's decision
- [x] 1.4 In the spike window, check a PDF download, a JSON export, a file input and an external link on Linux; record what works unaided in design.md (decides whether `frontend/src/desktop/` is needed)

## 2. One process: Redis removed, shared start-up, data directory

- [x] 2.1 Remove the Redis path: delete `jobs.NewRedis`, `jobs.RunWorker`, the Asynq logger adapter, the `worker` command and `config.Queued`; `serve` always uses `jobs.NewInline`; drop `WorkerAlive` from `service.Queue`; run `go mod tidy`; verify `go build ./...` and `go test ./...` pass, `grep -E 'asynq|go-redis' go.mod go.sum` prints nothing, and `reqfire worker` exits 1 with "unknown command"
- [x] 2.2 Keep `redis_addr`, `redis_password`, `REQFIRE_REDIS_ADDR` and `REQFIRE_REDIS_PASSWORD` accepted and ignored in `internal/config`, with one warning in `serve` naming those that are set; verify with a test that a configuration file with `redis_addr` loads, and that `serve` started with `REQFIRE_REDIS_ADDR` pointing at a closed port serves, passes `healthcheck` and logs the warning once
- [x] 2.3 Simplify health and status: `/api/health` is unhealthy only when the database is (drop the `redis` and `worker` causes), `healthcheck`'s description follows, the Dashboard loses `worker` / `worker_error` and its "Test engine" card (with the unused locale strings), the meta answer loses `queue`; verify `go test ./internal/server ./internal/service` and `npx vp check` pass and the Dashboard renders without the card
- [x] 2.4 Add a test for the queue across a restart: two runs left "queued" and one left "running" in the database, a new in-process queue is started, the two execute in order and the third is "interrupted" and not executed; push the recovered runs from a goroutine and verify with 10,001 queued rows that `NewInline` returns at once
- [x] 2.8 Wait for the executors on shutdown: add `Wait` to the in-process queue, call it after the HTTP server stops, and skip the server-log read (`FetchRunLogs`) when shutting down; verify with a test that cancels the context in the middle of a run and, after the start-up function returns, finds the run "cancelled" with its partial results and the queued runs still "queued"
- [x] 2.9 Hold `run-<id>.lock` in the data directory while a run executes (`ExecuteRun`, so `serve`, the window and the CLI all do) and make `Recover` interrupt only the running rows whose lock it can take; verify with a test that starts a second service on the same data while a run executes (the run stays "running" and finishes) and one where the lock is free (the run becomes "interrupted"), on Linux and with `GOOS=windows go vet`
- [x] 2.5 Extract from `cmd/serve.go` one function that builds the service, the in-process queue and the HTTP server from options (address, desktop mode); verify `go test ./cmd ./internal/server` still passes with `serve` behaving as before
- [x] 2.6 Resolve the data directory in `internal/config` (explicit → `./data` if present → per-user folder per platform) and add `version --paths`; verify with table tests for the three cases on Linux and Windows path rules, and that `serve` logs the directory at start
- [x] 2.7 Update README (EN, PT-BR), `docs/en/windows.md` and `docs/pt-BR/windows.md`: no `worker` in the command list, no Redis rows in the configuration table (one line saying the old settings are ignored), the Docker heading, the data directory rule; verify every command shown runs as written and `grep -ri redis README*.md docs/en docs/pt-BR` shows only the upgrade note

## 3. Desktop mode on the server side

- [x] 3.1 Add desktop mode to `internal/server`: Host check middleware for `127.0.0.1:<port>`, `"desktop": true` in the health answer, and `addr`, `public_url` and `secure_cookie` overridden (loopback, empty, off); verify with tests that a foreign `Host` gets 403, that a configuration with `addr = "0.0.0.0:8080"`, a `public_url` and `secure_cookie` still gives a loopback listener, a stored session cookie and an accepted WebSocket origin, and that `serve` is unaffected
- [x] 3.4 Rename the session cookie to `reqfire_session`, and to `reqfire_session_<port>` in desktop mode; verify with a test that two desktop-mode servers on different ports keep separate sessions for one cookie jar, and note the one-time sign-in in the upgrade notes
- [x] 3.2 Add the one-time ticket and `GET /api/auth/desktop` (desktop mode only): constant-time compare, single use, 30 s, session for the first active administrator, audit entry (the console writes no access log, so the ticket is logged nowhere), `Cache-Control: no-store` and `Referrer-Policy: no-referrer` on the answer; verify with tests for first use, reuse, expiry, no administrator, and that the route does not exist in `serve`
- [x] 3.3 Verify by test that the existing same-origin, `X-Requested-With` and WebSocket `Origin` protections pass for the origin `http://127.0.0.1:<port>` and still refuse a foreign origin

## 4. The window (Linux amd64)

- [x] 4.1 Implement `internal/desktop` (`desktop.go` with `desktop && (linux || windows)`, `desktop_off.go` otherwise): start-up checks (no display, missing libraries), loopback server, ticket URL, window titled "Reqfire" 1280×800 (minimum 1024×640), single instance keyed by the data directory; verify `go build` with and without the `desktop` tag and for `GOOS=freebsd`
- [x] 4.2 Add `cmd/desktop.go`: the `desktop` command, the root default (help where no window can open), `--self-test`; verify `reqfire` with `DISPLAY` and `WAYLAND_DISPLAY` unset prints help and exits 0, and `reqfire desktop` exits 1 with the reason
- [x] 4.3 Closing: confirmation dialog when a run is queued or running; on confirmation cancel the queued runs, then the same shutdown as `serve` (task 2.8); verify by starting a long run and queueing a second in the window, closing, confirming, and finding both recorded as cancelled and neither started when the window opens again
- [x] 4.4 Add the layering test (only `internal/desktop` imports Wails, via `go list -deps`) to `make check`; verify it fails when another package imports Wails
- [x] 4.5 Add `desktop/qa/linux.sh`: run `reqfire desktop --self-test` in the QA container, and run `serve` and `version` of the same binary in an image without GTK; wire both into `make check-desktop` and the CI workflow; verify both pass

## 5. Files and links in the window

- [x] 5.1 Make exports (PDF, CSV, JSON, JUnit) save from the window on Linux, using what 1.4 found (native behaviour, or the `frontend/src/desktop/` bridge with a native save dialog); verify by saving a run's PDF and a scenario export and opening both files
- [x] 5.2 Make links to other sites open in the system browser and block navigation of the window away from the console; verify with the README link in the console's help and a `target=_blank` link
- [x] 5.3 Verify file inputs (Import requests, plan import, collection import, logo upload) open the system chooser and import; fix through the bridge if any does not
- [x] 5.4 Verify the browser never receives the window's page script (it is injected by the window, not part of `web/dist`) and that `npx vp check` passes

## 6. Windows 11 amd64

- [x] 6.1 Build `reqfire.exe` with the window (`CGO_ENABLED=0 GOOS=windows -tags production`), the icon and manifest from `desktop/windows/`; add the console detach for a start from Explorer and the WebView2-missing message; verify `go vet` for `GOOS=windows` and that the executable carries the icon
- [x] 6.2 Add `desktop/qa/windows/` (compose file for `dockur/windows` with Windows 11, shared folder, `check.ps1`): the script runs `reqfire.exe desktop --self-test`, `reqfire.exe version`, a `run` that fails its criteria and checks `$LASTEXITCODE` is 2, takes a screenshot of the window, and writes `result.json` to the shared folder; verify the result file reports every check passed and attach the screenshot to the change
- [x] 6.3 On the same VM, start `reqfire.exe` from Explorer and verify the window opens and no console window stays; measure the console flash and record it in design.md, adding the minimized shortcut to the zip only if it is disturbing
- [x] 6.4 Repeat the group 5 checks (export, external link, file input) in the Windows window and fix what differs; verify each by hand in the VM and record the result in `desktop/qa/windows/README.md`

## 7. Packaging and release

- [x] 7.1 Update `Makefile` and `Dockerfile.build`: Linux amd64 with `desktop production purego`, Windows with `desktop production`, Linux arm64 and the container image without the tag; add `desktop/linux/reqfire.desktop` and the icon to the Linux amd64 archive; verify `make dist` on a machine with only Docker produces the three archives and `checksums.txt`
- [x] 7.2 Build `reqfire-<version>-x86_64.AppImage` in `make dist` (binary, desktop entry, icon; system GTK and WebKitGTK) and add it to `checksums.txt`; verify its `desktop --self-test` passes in the QA container and that `./reqfire-*.AppImage version` prints the version
- [x] 7.3 Update `.github/workflows/release.yml` to attach the AppImage and run `make check-desktop`; update the `create-release` skill (five assets, the Windows VM gate, the image described without Redis, the upgrade notes for the three breaking changes); verify with a release candidate tag (`vX.Y.Z-rc.1`) that the release has five assets — verified with `v0.5.0-rc.1`: both workflows green, five assets, flagged pre-release, `latest` not moved
- [x] 7.4 Verify the container image, built without the `desktop` tag, has no Wails or purego symbol (`go version -m`), serves the console, and answers `reqfire desktop` with "this build has no desktop window"
- [x] 7.5 Make the image one process: remove `redis-server`, `supervisor` and `REQFIRE_REDIS_ADDR` from `Dockerfile`, delete `docker/supervisord.conf`, end `docker/entrypoint.sh` with `exec reqfire serve`, update the comments of `docker-compose.yaml` and `Makefile`, drop `redis/` from `.gitignore` and `.dockerignore`; verify with `docker compose up -d` that the container turns healthy, a run executes, `docker top` lists only `reqfire serve`, `docker exec reqfire reqfire runs list` works, and `docker stop` during a run exits within the stop timeout with the run recorded (set `stop_grace_period` only if it does not)
- [x] 7.6 Verify the upgrade: start the v0.4.0 image on an empty `./data`, queue two runs behind a long one, stop it, start the new image on the same `./data` with the old `.env`; the console starts, the two queued runs execute in order, the long one is "cancelled" (or "interrupted" if the old container was killed), and `./data/redis` is not touched

## 8. Documentation

- [x] 8.1 Write `docs/en/desktop.md` and `docs/pt-BR/desktop.md` (start, what the window is, data directory, Linux packages to install, AppImage, Windows 11, when to prefer `serve`) with one screenshot per language; verify every command and package name on Ubuntu 24.04 and Windows 11
- [x] 8.2 Update README (EN, PT-BR) quick start: the desktop first, then Docker and `serve`; update `docs/README.md`'s index; verify links resolve
- [x] 8.3 Redraw `docs/diagrams/run-lifecycle.en.svg` and `.pt-BR.svg` without the Redis queue and the worker (console → in-process queue in SQLite → engine) and regenerate both PNGs with `rsvg-convert`; verify neither file contains "Redis" or "worker" and the PNGs render
- [x] 8.4 Update `openspec/config.yaml`'s project context (no Asynq, no Redis, no supervisord; the desktop window) and, when this change is archived, the Purpose lines of `platform-settings` ("Redis" among the bootstrap values) and `test-runs`; verify `grep -ri 'redis\|asynq\|supervisor' openspec/config.yaml openspec/specs` shows only the retired-settings requirement

## 9. Integration

- [x] 9.1 On Ubuntu 24.04 with nothing configured: start the window, import `examples/seed/requests.txt`, run `examples/plan.json`'s `get` entry from the window, then `reqfire runs list` in a terminal shows the same run; verify the data directory printed by `version --paths` is the per-user one
- [x] 9.2 Run `make check`, `make check-desktop`, and `openspec validate add-desktop-app --strict`; verify all pass
