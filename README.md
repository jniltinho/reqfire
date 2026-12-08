<p align="center">
  <img src="docs/img/cover.svg" alt="Reqfire: load tests and an API client for HTTP APIs, in one Go binary" width="100%">
</p>

<p align="center">
  <a href="https://github.com/jniltinho/reqfire/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/jniltinho/reqfire?sort=semver&color=blue&label=release"></a>
  <a href="https://github.com/jniltinho/reqfire/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/jniltinho/reqfire/total?label=downloads&color=blue"></a>
  <a href="https://github.com/jniltinho/reqfire/pkgs/container/reqfire"><img alt="Container image" src="https://img.shields.io/badge/ghcr.io-reqfire-blue?logo=docker&logoColor=white"></a>
  <img alt="Go" src="https://img.shields.io/badge/go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="Vue" src="https://img.shields.io/badge/vue-3-42b883?logo=vuedotjs&logoColor=white">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green"></a>
  <a href="https://github.com/jniltinho/reqfire/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/jniltinho/reqfire?style=social"></a>
</p>

<p align="center">
  <a href="#-quick-start">Quick start</a> ·
  <a href="#-why-reqfire">Why Reqfire</a> ·
  <a href="#-screenshots">Screenshots</a> ·
  <a href="docs/README.md">Documentation</a> ·
  <a href="README.pt-BR.md">Português</a>
</p>

# Reqfire

**Load tests and an API client for HTTP APIs, in one Go binary — a desktop app, a web console and a command
line.** Send a request like Postman or HTTPie, then load it, and get a verdict: **PASSED** or **FAILED** against
the limits you set. Latency, jitter, pass/fail criteria, server-log correlation and PDF/CSV reports.

For the teams who outgrew ad-hoc `curl` loops and don't want another SaaS seat: it runs on a machine you control,
and the console is compiled into the binary — nothing to install, no account, no per-seat bill. Open source
under the MIT license.

<p align="center">
  <img src="docs/img/en/run-detail.png" alt="A run in Reqfire: response time over the test, throughput and errors per second, and the PASSED/FAILED verdict per level" width="900">
</p>

## ✨ Why Reqfire

- 🔥 **From request to load test in one click** — register a request (or import it), choose how many simultaneous
  users and for how long, and press go. The same thing works from the desktop window, the web console or the CLI.
- 🚦 **Every load shape** — load, latency and rate modes: 1–500 simultaneous users or 1–5000 requests per second,
  progressive levels, ramp-up and think time; smoke, load, stress, spike and soak profiles from one base value.
- ✅ **A verdict, not just graphs** — PASS/FAIL against p50, p95, p99, jitter, error rate, minimum throughput and
  dropped requests, checked at every level and per scenario inside a mix.
- 🧭 **A real API client** — manual requests like Postman or HTTPie: REST and GraphQL, WebSocket and SSE,
  collections, environments with `{{variables}}`, secrets bound to their hosts, cookie sessions, history and import
  from cURL, HTTPie, Postman, OpenAPI and Hoppscotch. Turn any request into a load scenario in one click.
- 🔎 **Client time vs server time** — reads the server logs from Kibana / OpenSearch after a run and joins each
  request to its log document by a correlation id, so you see where the time really went.
- 🤖 **Fits CI and monitoring** — JUnit XML per run (`--junit`) and Prometheus metrics at `/api/metrics`.
- 📈 **Live charts and shareable reports** — response time over the test, throughput and errors per second, levels
  side by side, run comparison, and summary or full PDF and CSV exports (English and Portuguese).
- 🔐 **Made for a team** — roles (admin, operator, viewer), API tokens, an audit trail, secrets encrypted at rest
  and never shown again, and load only to hosts you have authorized.

New here? A 4-step wizard on the dashboard sets up your first test; an advanced form has everything else.

## 🚀 Quick start

### Desktop (Linux and Windows)

Download the file for your system from the [latest release](https://github.com/jniltinho/reqfire/releases/latest)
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

The same file is the web console and the command line: download the archive for your system from the
[latest release](https://github.com/jniltinho/reqfire/releases/latest) (`linux_amd64`, `linux_arm64`,
`windows_amd64`) and check it against `checksums.txt`. One process serves the console and runs the tests:

```bash
tar -xzf reqfire_*_linux_amd64.tar.gz
REQFIRE_ADMIN_PASSWORD='choose-one' ./reqfire serve      # → http://127.0.0.1:8080
```

On Windows: [running without Docker](docs/en/windows.md) (PowerShell, startup task, firewall).

### Your first test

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

The same binary is a full CLI — one request, a whole load test, or a collection in CI:

```bash
reqfire run --scenario auth --agents 10,20,50 --duration 2m --slo-p50 500ms --slo-p95 2s --slo-error-rate 0.05
reqfire run --mix auth:30,search:40,extension:20,orders:10 --agents 20,30,40,50,100 --duration 2m --pdf report.pdf
reqfire run --scenario search --rate 20,50,100 --duration 2m --max-agents 200 --slo-max-dropped 0
reqfire http POST api.example.org/users name=ana age:=30 X-Trace:7   # one manual request, HTTPie syntax
reqfire collection run Shop --env staging                            # a collection once, exit 1 on a failed check
```

Every command, the configuration, building from source and the security model are in the
**[documentation](docs/README.md)**.

## 🔒 Security

Only test systems you are allowed to load: hosts must be authorized before any request is sent, and secrets are
encrypted at rest, never logged, returned or exported. The full model is in the
[documentation](docs/README.md#-security).
