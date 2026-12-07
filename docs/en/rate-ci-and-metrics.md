# Rate mode, profiles, reports, CI and metrics

This guide covers **rate** mode (requests per second), the ready-made **test profiles**, the two **PDFs**, **JUnit
XML** for CI pipelines and the console's **Prometheus metrics**.

---

## 1. Rate mode (requests per second)

In load and latency modes each user sends the next request only after the answer. When the server slows down, the
test slows down too and sends **less** load, which hides the server's own degradation.

In **rate** mode each level is a **target rate**, from 1 to 5000 req/s. Requests start at **fixed instants**, however
slow the answers:

- Agents are started on demand, up to the **maximum agents** (`maxAgents`, 1 to 500; the default is the configured
  limit).
- A request whose instant arrives while every agent is busy is **dropped**: it is not sent and not queued. It is
  counted per level and per second, and the run gets a warning. The same goes for a request more than 1 s late
  because the generator stalled.
- Dropped requests are not counted in requests, errors or percentiles.
- The **ramp-up** raises the rate linearly from 0 to the target; what is sent during it is warm-up.
- Each level summary shows the **target rate**, the rate achieved, the **dropped** count and the **peak agents**.

Its own pass criterion: `maxDropped`, the most dropped requests allowed per level (`0` = the target rate must be
reached). It applies only in rate mode and only in the main `slo`, not in `byScenario`.

```bash
# 20, 50 and 100 req/s, 2 min each, at most 200 requests in flight, none dropped
reqfire run --scenario search --rate 20,50,100 --duration 2m --max-agents 200 --slo-max-dropped 0
```

In a plan:

```json
{ "name": "search-rate", "scenario": "search", "mode": "rate", "levels": [20, 50, 100], "maxAgents": 200,
  "duration": "2m", "rampUp": "15s", "slo": { "p95": "50s", "maxDropped": 0 } }
```

> Levels above 500 are accepted only when the entry's effective mode is `rate`.

## 2. Test profiles

Profiles fill in levels, duration and ramp-up from a base value **B** (users or req/s). Everything stays editable.

| Profile | Levels | Duration per level | Ramp-up | For |
|---|---|---|---|---|
| `smoke` | 1 | 30 s | — | Checking that the scenario works |
| `load` | B | 5 min | 30 s | The expected load |
| `stress` | B/2, B, 2B, 3B, 4B | 2 min | 15 s | Finding the limit |
| `spike` | B, 5B, B | 1 min | none | A sudden spike and back |
| `soak` | B | 30 min | 1 min | Degradation and leaks |

```bash
reqfire run --scenario search --profile stress --agents 20     # 10, 20, 40, 60, 80 users
reqfire run --scenario search --profile spike --rate 20        # 20 → 100 → 20 req/s
```

In the console, under **New run → Load**, the profile buttons use the first level chosen as the base (or 10). The
API is `GET /api/profiles?base=20&mode=rate`.

## 3. Warm-up requests and the server logs (Kibana)

The **Requests** KPI, the PDF and the CSV count only the **measured** requests. Those sent during the **ramp-up**
(warm-up) are left out of the statistics, but they **reach the server** and show up in its logs. To compare with
Kibana, use the total **sent**:

> sent = measured + warm-up

A real example: 1,897 measured + 254 warm-up = 2,151 sent; Kibana showed 2,148 to 2,154 depending on the window.
The small differences come from the window edges: the server writes its log after answering (up to 1–2 s after the
end), and the log fetch adds the connection's margin (30 s before and after), which can catch other traffic.

The console shows "N sent, W in warm-up" under the KPI and **Requests sent** in the Server logs tab. The summary CSV
has a `warmup` column.

## 4. PDF reports: summary and full

| | Summary | Full |
|---|---|---|
| For | Management, a quick review, attaching to a ticket | Whoever analyses and investigates |
| Contents | Verdict, target, criteria, key findings, one table per level, percentiles, p95 and throughput over time | Four parts: **1. executive view**; **2. performance analysis** (capacity and saturation point from the scaling between levels and Little's law, second-by-second stability, load generator health); **3. low level** (phases of the time DNS/connect/TLS/TTFB/transfer, full distribution, cumulative distribution, payload, bodies used, status codes, errors, outcomes, server logs); **4. appendix** (full configuration with secrets masked, configured criteria, version and glossary) |
| Size | ~2 pages | 10 to 15 pages |

In the console: **PDF summary** and **Full PDF** buttons on the run page. On the command line:

```bash
reqfire report 7 --kind summary -o run-7-summary.pdf
reqfire report 7 -o run-7.pdf                         # --kind full is the default
reqfire run --scenario search --agents 10 --duration 1m --pdf summary.pdf --pdf-kind summary
```

API: `GET /api/runs/7/report.pdf?kind=summary|full&lang=en`.

## 5. JUnit XML for CI pipelines

Each run becomes a `testsuite`; each criterion of each level becomes a `testcase`, with a "measured X, limit Y"
failure when it does not pass. An interrupted, cancelled or aborted run always fails.

```bash
reqfire run --plan sandbox --junit results.xml
reqfire run --server https://console:8080 --token $REQFIRE_TOKEN --plan sandbox --junit results.xml
```

The exit code is still the source of truth (`0` passed, non-zero failed or errored). On Ctrl-C every accepted run is
cancelled and the file is still written.

In the console: the **JUnit** button on the run page; API `GET /api/runs/:id/report.xml` (409 while it runs).

## 6. Prometheus metrics

`GET /api/metrics` returns the Prometheus text format (0.0.4). It needs a token with read permission and writes no
audit record.

- `reqfire_runs{status="..."}`: runs by status.
- `reqfire_live_*`: each running run, from its latest complete second: `level`, `rps`, `errors_per_second`,
  `dropped_per_second` and `p95_seconds`.
- `reqfire_last_*{plan,entry}`: the last finished result of each plan and entry: `rps`, `error_rate`,
  `p95_seconds`, `passed` (1 passed, 0 failed) and `ended_timestamp_seconds`; at most 200 series.

```yaml
scrape_configs:
  - job_name: reqfire
    metrics_path: /api/metrics
    scheme: http
    authorization:
      credentials_file: /etc/prometheus/reqfire.token   # reqfire token create <user> prometheus
    static_configs:
      - targets: ["console:8080"]
```
