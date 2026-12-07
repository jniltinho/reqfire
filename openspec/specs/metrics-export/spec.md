# metrics-export Specification

## Purpose
Exposes the load generator's own numbers to Prometheus, so a Grafana dashboard can show the load next to the
application's metrics while a test runs and after it ends.

## Requirements

### Requirement: Prometheus endpoint

The system SHALL serve `GET /api/metrics` in the Prometheus text exposition format (version 0.0.4) to any
signed-in user or API token, never cached (`Cache-Control: no-store`), and refuse it without authentication.

#### Scenario: Scrape with a token

- **WHEN** Prometheus calls `/api/metrics` with `Authorization: Bearer <viewer token>`
- **THEN** it receives 200 with `Content-Type: text/plain; version=0.0.4` and metrics whose names start with
  `reqfire_`

#### Scenario: Anonymous scrape

- **WHEN** `/api/metrics` is called without a session or token
- **THEN** it is refused with 401

#### Scenario: Revoked token

- **WHEN** `/api/metrics` is called with a revoked API token
- **THEN** it is refused with 401

### Requirement: Run counts

The endpoint SHALL expose the number of runs per status as a gauge labelled by status.

#### Scenario: Counts

- **WHEN** there are 3 done runs and 1 running run
- **THEN** the output contains `reqfire_runs{status="done"} 3` and `reqfire_runs{status="running"} 1`

### Requirement: Live gauges

For every running run the endpoint SHALL expose, from its last completed second, the requests per second, errors
per second, p95 latency in seconds, dropped requests per second and the current level value, labelled with the run
id, entry name and mode, taken from its latest complete second.

#### Scenario: Running run

- **WHEN** run 42 is running and its last second had 48 requests, 1 error and p95 220 ms
- **THEN** the output contains `reqfire_live_rps{run="42",…} 48`, `reqfire_live_errors_per_second{…} 1` and
  `reqfire_live_p95_seconds{…} 0.22`

### Requirement: Last results

For the run that ended last of each plan and entry the endpoint SHALL expose its worst-level p95 in seconds and
throughput, error rate and pass state (1 passed, 0 failed, absent if not evaluated), for at most 200 entries.

#### Scenario: Last run passed

- **WHEN** the last finished run of entry `auth` passed with p95 1.2 s
- **THEN** the output contains `reqfire_last_passed{plan="",entry="auth"} 1` and
  `reqfire_last_p95_seconds{plan="",entry="auth"} 1.2`

#### Scenario: A running run does not hide the last result

- **WHEN** entry `auth` has a finished run and a newer run still running
- **THEN** the last-result metrics of `auth` come from the finished run

### Requirement: No secrets in metrics

Metric labels SHALL carry only run ids, plan and entry names, modes and statuses, escaped and cut to 64 characters;
never URLs, headers, bodies or user names.

#### Scenario: Labels

- **WHEN** a scenario's URL holds a token in its query string
- **THEN** the URL appears in no metric

#### Scenario: Hostile entry name

- **WHEN** an entry name contains a quote, a backslash and a line break
- **THEN** the output stays valid exposition text with the characters escaped
