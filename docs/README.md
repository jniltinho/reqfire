# Documentação / Documentation

Guias passo a passo, por idioma / step-by-step guides, by language:

| | Português | English |
|---|---|---|
| Cadastrar uma nova API: o fluxo completo (imagem 2K) / Adding a new API: the whole flow (2K image) | [diagrams/api-onboarding.pt-BR.png](diagrams/api-onboarding.pt-BR.png) | [diagrams/api-onboarding.en.png](diagrams/api-onboarding.en.png) |
| Cenários e planos (passo a passo, prints e diagramas) / Scenarios and plans (step by step, screenshots and diagrams) | [pt-BR/cenarios-e-planos.md](pt-BR/cenarios-e-planos.md) | [en/scenarios-and-plans.md](en/scenarios-and-plans.md) |
| Filtros de log do Kibana (`=`, `,` e `;`) e a busca para validar os filtros / Kibana log filters (`=`, `,` and `;`) and the filter search | [pt-BR/cenarios-e-planos.md#24-filtros-de-log-kibana](pt-BR/cenarios-e-planos.md#24-filtros-de-log-kibana) | [en/scenarios-and-plans.md#24-log-filters-kibana](en/scenarios-and-plans.md#24-log-filters-kibana) |
| Modo taxa, perfis, PDFs, JUnit e Prometheus / Rate mode, profiles, PDFs, JUnit and Prometheus | [pt-BR/taxa-ci-e-metricas.md](pt-BR/taxa-ci-e-metricas.md) | [en/rate-ci-and-metrics.md](en/rate-ci-and-metrics.md) |
| Cliente de API: requisições manuais, coleções, tempo real e os comandos `http` e `collection` / API Client: manual requests, collections, realtime and the `http` and `collection` commands | [pt-BR/cliente-de-api.md](pt-BR/cliente-de-api.md) | [en/api-client.md](en/api-client.md) |
| Aplicativo desktop (Linux e Windows) / Desktop app (Linux and Windows) | [pt-BR/desktop.md](pt-BR/desktop.md) | [en/desktop.md](en/desktop.md) |
| Rodar no Windows sem Docker / Running on Windows without Docker | [pt-BR/windows.md](pt-BR/windows.md) | [en/windows.md](en/windows.md) |
| Exemplos para importar (requisições, plano, coleção) / Examples to import (requests, plan, collection) | [../examples/](../examples/README.md) | [../examples/](../examples/README.md) |

- `img/pt-BR`, `img/en`: prints de tela / screenshots (1440×860).
- `diagrams/`: diagramas em SVG (fonte) e PNG / diagrams as SVG (source) and PNG.

The reference below is in English; the Portuguese walk-throughs above cover the same ground in depth.

---

## 🖥️ Command line

The same binary is the web console and the command line. A few shapes:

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

`reqfire --help` lists every command: `desktop`, `serve`, `run`, `probe`, `http`, `collection`, `scenario`,
`plan`, `runs`, `report`, `user`, `token`, `target`, `conn`, `seed`, `mock`, `healthcheck`, `version`. Rate mode,
profiles, PDFs, JUnit and Prometheus: [en/rate-ci-and-metrics.md](en/rate-ci-and-metrics.md). `http` and
`collection`: [en/api-client.md](en/api-client.md#9-command-line-http-and-collection).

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

Releases are made by pushing a `vX.Y.Z` tag: [`release.yml`](../.github/workflows/release.yml) attaches the
archives to the GitHub Release and [`docker.yml`](../.github/workflows/docker.yml) publishes the image to GitHub
Packages. The whole process is in [`.claude/skills/create-release`](../.claude/skills/create-release/SKILL.md).

## 🔒 Security

- Only test systems you are allowed to load; hosts must be authorized before any request is sent. An administrator
  may let the API Client (manual requests only) reach any host; loopback, link-local and cloud metadata addresses
  stay refused unless authorized.
- `base/` (real request payloads and browser cookies), `data/`, `data-local/` and `dist/` are never committed.
- Secrets (tokens, cookies, passwords, secret headers) are encrypted in the database, never logged, returned or
  exported.
