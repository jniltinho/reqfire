<p align="center">
  <a href="https://github.com/jniltinho/reqfire/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/jniltinho/reqfire?sort=semver&color=blue&label=release"></a>
  <a href="https://github.com/jniltinho/reqfire/pkgs/container/reqfire"><img alt="Container image" src="https://img.shields.io/badge/ghcr.io-reqfire-blue?logo=docker&logoColor=white"></a>
  <img alt="Go" src="https://img.shields.io/badge/go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="Vue" src="https://img.shields.io/badge/vue-3-42b883?logo=vuedotjs&logoColor=white">
</p>

<p align="center">
  <a href="#-quick-start">Quick start</a> ·
  <a href="#-features">Features</a> ·
  <a href="#-screenshots">Screenshots</a> ·
  <a href="docs/README.md">Documentation</a> ·
  <a href="README.pt-BR.md">Português</a>
</p>

# Reqfire (`reqfire`)

**Load tests and an API client for HTTP APIs, in one Go binary — a desktop app, a web console and a command line.
Send a request like Postman or HTTPie, then load it: latency, jitter, pass/fail criteria, server-log correlation and PDF/CSV
reports.**

One Go binary with the console embedded. Register the requests you want to test, choose how many simultaneous users and for how
long, and get a verdict: **PASSED** or **FAILED** against the limits you set.

## ✨ Features

- 🚦 **Load and latency modes** — 1 to 500 simultaneous users per level (presets 10 → 500), progressive levels,
  ramp-up, think time, or one request per interval to measure jitter.
- 🎯 **Rate mode** — 1 to 5000 requests per second per level at fixed instants, however slow the answers; requests
  that find every agent busy are dropped and counted, never queued.
- 🧪 **Test profiles** — smoke, load, stress, spike and soak from one base value.
- ✅ **Pass criteria** — p50, p95, p99, jitter, error rate, minimum throughput and dropped requests, checked at every
  level, also per scenario inside a mix.
- 🤖 **CI and monitoring** — JUnit XML per run (`--junit`) and Prometheus metrics at `/api/metrics`.
- 🧩 **Scenarios and plans** — saved requests with authentication (bearer, basic, cookies), body variants, response
  rules and outcome counters; JSON plans validated field by field.
- 🔎 **Client vs server time** — reads the server logs from Kibana / OpenSearch after the run and joins each request
  to its log document by a correlation id.
- 📈 **Live charts and reports** — response time over the test, throughput and errors per second, levels side by
  side, run comparison, summary or full PDF and CSV exports (English and Portuguese).
- 🧙 **Simple for newcomers** — a 4-step wizard on the dashboard; an advanced form for everything else.
- 🧭 **API Client** — manual requests like Postman or HTTPie: REST and GraphQL tabs, WebSocket and SSE, collections
  run once in order, environments with `{{variables}}`, secrets bound to their hosts, cookie sessions, history,
  import (cURL, HTTPie, Postman, OpenAPI, Hoppscotch) and snippets. Turn a request into a load scenario in one click:
  [docs/en/api-client.md](docs/en/api-client.md).
- 🔐 **Made for a team** — roles (admin, operator, viewer), API tokens, audit trail, secrets encrypted at rest and
  never shown again, and load only to authorized hosts.

## 🚀 Quick start

### Desktop (Linux and Windows)

Download the file of your system from the [latest release](https://github.com/jniltinho/reqfire/releases/latest)
and start it with no command: the console opens in its own window, serving this machine only. The first start asks
you to choose the administrator password; Settings → Network can serve the console to the local network.

| System | File | Start |
|---|---|---|
| Linux x86-64 | `reqfire-<version>-x86_64.AppImage` | `chmod +x reqfire-*.AppImage && ./reqfire-*.AppImage` |
| Linux x86-64 | `reqfire_<version>_linux_amd64.tar.gz` | `./reqfire` |
| Windows 10/11 | `reqfire_<version>_windows_amd64.zip` | double-click `reqfire.exe` |

On Linux the window uses the system's GTK 4 and WebKitGTK 6.0 (`sudo apt install libgtk-4-1 libwebkitgtk-6.0-4`);
on Windows, the WebView2 that Windows 11 already has. More, and where the data is kept:
[docs/en/desktop.md](docs/en/desktop.md).

### Docker (a console for the team)

```bash
docker run -d --name reqfire -p 127.0.0.1:8080:8080 -v reqfire-data:/data ghcr.io/jniltinho/reqfire:latest
docker exec reqfire cat /data/admin-password.txt     # the generated password of "admin"
```

Open <http://localhost:8080> and sign in as `admin`. Or use [`docker-compose.yaml`](docker-compose.yaml):
`docker compose up -d`.

### Binary as a server (Linux or Windows)

The same file is the web console and the command line: download the archive of your system from the
[latest release](https://github.com/jniltinho/reqfire/releases/latest) (`linux_amd64`, `linux_arm64`,
`windows_amd64`) and check it against `checksums.txt`. One process serves the console and runs the tests:

```bash
tar -xzf reqfire_*_linux_amd64.tar.gz
REQFIRE_ADMIN_PASSWORD='choose-one' ./reqfire serve      # → http://127.0.0.1:8080
```

On Windows: [running without Docker](docs/en/windows.md) (PowerShell, startup task, firewall).

### First test

1. **Settings → Authorized targets**: authorize the host that may receive load.
2. **Scenarios → Import requests**: paste the URL and its JSON body (or create a scenario).
3. **Probe**: send one request and check that it answers.
4. **Dashboard → Test an API in 4 steps**, or **New run**, or **Plans → Execute**.

No API at hand? [examples/](examples/README.md) has request files, a plan and a collection ready to import, over
public test APIs: `reqfire seed examples/seed`.

The step-by-step guide, with screenshots and diagrams, is in [docs/](docs/README.md).

## 📸 Screenshots

| Run detail | Scenario editor |
|---|---|
| ![Run detail](docs/img/en/run-detail.png) | ![Scenario editor](docs/img/en/scenario-tab3.png) |
| **Wizard** | **Plan editor** |
| ![Wizard](docs/img/en/wizard.png) | ![Plan editor](docs/img/en/plan-editor.png) |

## 🖥️ Command line

```bash
reqfire run --scenario auth --agents 10,20,50 --duration 2m --slo-p50 500ms --slo-p95 2s --slo-error-rate 0.05
reqfire run --mix auth:30,search:40,extension:20,orders:10 --agents 20,30,40,50,100 --duration 2m --pdf report.pdf
reqfire run --plan sandbox --junit results.xml
reqfire run --scenario search --rate 20,50,100 --duration 2m --max-agents 200 --slo-max-dropped 0
reqfire run --scenario search --profile spike --rate 20   # 20 → 100 → 20 req/s
reqfire report 7 --kind summary                         # short PDF; --kind full (default) for every section
reqfire probe search                                   # one request, with the time broken down
reqfire run --server https://console:8080 --token $REQFIRE_TOKEN --plan sandbox
reqfire http POST api.example.org/users name=ana age:=30 X-Trace:7   # one manual request, HTTPie syntax
reqfire collection run Shop --env staging                            # a collection once, exit 1 on a failed check
```

`reqfire --help` lists every command: `desktop`, `serve`, `run`, `probe`, `http`, `collection`, `scenario`, `plan`, `runs`, `report`,
`user`, `token`, `target`, `conn`, `seed`, `mock`, `healthcheck`, `version`. Rate mode, profiles, PDFs, JUnit and
Prometheus: [docs/en/rate-ci-and-metrics.md](docs/en/rate-ci-and-metrics.md). `http` and `collection`:
[docs/en/api-client.md](docs/en/api-client.md#9-command-line-http-and-collection).

## ⚙️ Configuration

Bootstrap settings come from a TOML file (`-c config.toml`) or `REQFIRE_*` variables; everything else (targets,
log connections, limits, defaults, report branding) is edited in **Settings**.

| Variable | Default | Meaning |
|---|---|---|
| `REQFIRE_ADDR` | `127.0.0.1:8080` | Listen address of the console. |
| `REQFIRE_DATA_DIR` | `./data` if it exists, else your user's folder | SQLite database, encryption key and generated files. `reqfire version --paths` prints it. |
| `REQFIRE_SECRET_KEY_FILE` | `<data>/reqfire.key` | Key that encrypts the stored secrets. Back it up with the database. |
| `REQFIRE_ADMIN_PASSWORD` | generated | First start only: password of `admin`. |
| `REQFIRE_SESSION_HOURS` | `12` | Session length. |
| `REQFIRE_SECURE_COOKIE` | `0` | `1` when HTTPS is in front of the console. |
| `REQFIRE_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `REQFIRE_TOKEN` | — | API token for the CLI `--server` mode. |

The user's folder is `~/.local/share/reqfire` on Linux (`$XDG_DATA_HOME/reqfire`) and `%LocalAppData%\reqfire` on
Windows. Upgrading from 0.4 or earlier: Redis and the `worker` command are gone (tests run inside `serve`, and the
container has one process); `REQFIRE_REDIS_ADDR` and `REQFIRE_REDIS_PASSWORD` are ignored and can be removed.

## 🛠️ Build from source

Needs Go 1.27 and Node 24 (or only Docker for `make dist`).

```bash
make deps          # Go modules and frontend packages
make build-prod    # frontend + bin/reqfire with the console embedded (no desktop window, static)
make build-desktop # bin/reqfire with the desktop window (Linux amd64)
make check         # gofmt, vet, frontend lint/format, Go tests
make check-desktop # the window opens and signs in, inside Docker (GTK, WebKitGTK, a virtual display)
make dist          # release archives and the AppImage in dist/ (Linux amd64/arm64, Windows amd64), inside Docker
make docker        # the container image
```

Releases are made by pushing a `vX.Y.Z` tag: [`release.yml`](.github/workflows/release.yml) attaches the archives
to the GitHub Release and [`docker.yml`](.github/workflows/docker.yml) publishes the image to GitHub Packages. The
whole process is in [`.claude/skills/create-release`](.claude/skills/create-release/SKILL.md).

## 🔒 Security notes

- Only test systems you are allowed to load; hosts must be authorized before any request is sent. An administrator may
  let the API Client (manual requests only) reach any host; loopback, link-local and cloud metadata addresses stay
  refused unless authorized.
- `base/` (real request payloads and browser cookies), `data/`, `data-local/` and `dist/` are never committed.
- Secrets (tokens, cookies, passwords, secret headers) are encrypted in the database, never logged, returned or
  exported.
