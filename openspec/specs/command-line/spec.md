# command-line Specification

## Purpose
Gives the whole tool to the terminal: run load tests and probes, import scenarios and plans, export reports, and
operate the server — locally on the same database or against a remote installation with an API token.

## Requirements

### Requirement: Commands

The binary SHALL provide the commands `desktop`, `serve`, `run`, `probe`, `http`, `scenario` (list, import,
export), `plan` (list, import, export, validate, run), `collection` (list, run, import, export), `report`, `runs`
(list, show, cancel), `user`, `token`, `healthcheck` and `version`, each with `--help`. With no command the binary
SHALL open the desktop window, or print the help where no window can be opened. There SHALL be no `worker` command:
`serve` executes the runs itself.

#### Scenario: Help

- **WHEN** a user runs `reqfire --help`
- **THEN** every command is listed with a one-line description

#### Scenario: No command on a desktop

- **WHEN** a user runs `reqfire` with no command on a desktop session
- **THEN** the desktop window opens

#### Scenario: No command without a window

- **WHEN** a user runs `reqfire` with no command where no window can be opened
- **THEN** the help is printed and the exit code is 0

#### Scenario: Worker command of an earlier version

- **WHEN** a user runs `reqfire worker`
- **THEN** it exits 1 saying the command is unknown

### Requirement: Ad-hoc run from flags

`run` SHALL accept a scenario name or the request given by flags (`--url`, `--method`, `--header`, `--body @file`,
`--cookies @export.json`, `--token`) and the settings (`--agents 10,20,50`, `--duration`, `--requests`, `--ramp-up`,
`--think`, `--timeout`, `--expect`, `--abort-errors`, `--mode load|latency`, `--interval`) and the SLO thresholds
(`--max-p50`, `--max-p95`, `--max-p99`, `--max-jitter`, `--max-errors`, `--min-rps`).

#### Scenario: Quick run

- **WHEN** a user runs `reqfire run --url https://host/x --agents 10,50 --duration 30s`
- **THEN** two levels run and a summary table per level is printed

### Requirement: Run from a plan file

`run --plan <file.json>` and `plan run <name>` SHALL execute every entry of a JSON test plan in order and print a
summary per entry.

#### Scenario: Plan file

- **WHEN** a user runs `reqfire run --plan sandbox.json`
- **THEN** each entry runs with its own settings and the plan summary is printed at the end

### Requirement: Progress and output

During a run the CLI SHALL show a live progress line per second (level, elapsed, requests, errors, RPS, p95); at the
end it SHALL print the summary as a table, or as JSON with `--output json`, and exit with a non-zero code when the run
fails its thresholds or is aborted.

#### Scenario: Threshold for CI-like use

- **WHEN** a run is executed with `--max-p95 800ms` and the measured p95 is 950 ms
- **THEN** the CLI prints the breach and the verdict "failed" and exits with code 2

#### Scenario: Not a terminal

- **WHEN** output is redirected to a file
- **THEN** progress is printed as plain lines without control characters

### Requirement: Reports from the CLI

`run --report pdf,csv --out <dir>` and `report <run-id> --format pdf|csv --lang en|pt-BR --out <dir>` SHALL write the
same files as the console.

#### Scenario: PDF after a run

- **WHEN** a run is executed with `--report pdf --out ./reports`
- **THEN** the PDF of that run is written to `./reports`

### Requirement: Local and remote modes

The CLI SHALL work against the local data directory by default, and against a running installation with `--server <url>
--token <api-token>` (or the matching environment variables), in which case the run executes on the server.

#### Scenario: Remote run

- **WHEN** a user runs `reqfire run --server https://loadtest.local --token … --scenario search`
- **THEN** the run is queued on the server, its progress is streamed to the terminal and it appears in the console

### Requirement: Single-request probe

`probe` SHALL print the timing breakdown of one request (scenario or flags), with `--count` for repetitions.

#### Scenario: Probe

- **WHEN** a user runs `reqfire probe --url https://host/x --count 5`
- **THEN** five breakdowns and the min/mean/max per phase are printed

### Requirement: Rate flags

`reqfire run` SHALL accept `--rate` (comma list of req/s; implies mode `rate`), `--max-agents` (agent cap of a
rate run) and `--slo-max-dropped` (dropped requests allowed per level), and refuse `--rate` together with `--agents`.

#### Scenario: Rate run from the CLI

- **WHEN** `reqfire run --scenario auth --rate 10,50,100 --duration 1m --max-agents 200` is executed
- **THEN** a rate run with three levels and a cap of 200 agents runs and its table shows the levels as req/s with
  the dropped count

#### Scenario: Both rate and agents

- **WHEN** `--rate 10 --agents 10` are given together
- **THEN** the command fails before starting with a message that they exclude each other

### Requirement: Profile flag

`reqfire run` SHALL accept `--profile smoke|load|stress|spike|soak`, using the single value of `--agents` or
`--rate` as the base (10 when absent; a list is refused) and `--duration`, `--ramp-up`, `--requests` as overrides.

#### Scenario: Spike profile

- **WHEN** `reqfire run --scenario search --profile spike --agents 20` is executed
- **THEN** a run with levels 20, 100, 20 of 1 min each and no ramp-up runs

### Requirement: JUnit file

`reqfire run` SHALL accept `--junit <file>`, write the JUnit report there (one suite per run for a plan) in local
and `--server` mode, and keep the exit code 2 when the test did not pass.

#### Scenario: Pipeline use

- **WHEN** `reqfire run --plan smoke --junit results.xml` ends with one failed entry
- **THEN** `results.xml` holds one test suite per entry, the failed one with a failure, and the exit code is 2

#### Scenario: Interrupted plan

- **WHEN** Ctrl-C is pressed during the first of three plan entries with `--junit results.xml`
- **THEN** every run not yet finished is cancelled, `results.xml` holds three suites whose unfinished entries have
  failed status cases, and the exit code is 2

### Requirement: HTTPie-style request command

`http` SHALL send one request written as `http [METHOD] URL [ITEM...]` with HTTPie's request items: `Name:Value`
header, `name==value` query parameter, `name=value` JSON string field, `name:=json` raw JSON field, `name@path` file
field (multipart with `--form`), and `@path` or stdin as the body. The method SHALL default to GET, or POST when data
is given, and a URL without a scheme SHALL use `http://`.

#### Scenario: JSON from items

- **WHEN** a user runs `reqfire http POST api.example.org/users name=ana age:=30 X-Trace:7`
- **THEN** a POST is sent with `Content-Type: application/json`, the header `X-Trace: 7` and the body `{"name":"ana","age":30}`

#### Scenario: Query parameter

- **WHEN** a user runs `reqfire http api.example.org/items page==2`
- **THEN** a GET is sent to `http://api.example.org/items?page=2`

### Requirement: HTTPie-style output

`http` SHALL print the response status line, headers and body, JSON indented and coloured on a terminal; `--print`
(`H` request headers, `B` request body, `h` response headers, `b` response body) chooses what is printed, `--offline`
prints the prepared request without contacting the target, and `--timing` adds the phase breakdown.

#### Scenario: Offline

- **WHEN** a user runs `reqfire http --offline POST api.example.org/a x=1`
- **THEN** the request that would be sent is printed and nothing is sent

### Requirement: HTTP command exit codes

`http` SHALL exit with 1 on a transport error or refusal and 2 on a timeout. Any HTTP response SHALL exit 0 unless
`--check-status` is given; then a 3xx not followed exits 3, a 4xx exits 4 and a 5xx exits 5, and 1xx, 2xx and
followed redirects exit 0.

#### Scenario: Without check

- **WHEN** a user runs `reqfire http api.example.org/missing` and the answer is 404
- **THEN** the response is printed and the exit code is 0

#### Scenario: Check status

- **WHEN** a user runs `reqfire http --check-status api.example.org/missing` and the answer is 404
- **THEN** the response is printed and the exit code is 4

### Requirement: Environments and authorization in the CLI

`http` SHALL accept `--env <name>` to resolve `{{variables}}` from an API client environment, `--auth user:pass` or
`--auth-type bearer --auth <token>` and `--session <name>` to keep cookies between invocations, and SHALL apply the
authorized targets, the destination rules and the secret host bindings, and be audited, locally or with `--server`.

#### Scenario: Environment variable

- **WHEN** a user runs `reqfire http --env staging GET '{{base_url}}/health'`
- **THEN** the request goes to the staging `base_url`

#### Scenario: Unlisted host

- **WHEN** a user runs `reqfire http` against a host not in the authorized targets
- **THEN** nothing is sent and the CLI names the host and the `target add` command an administrator can use

### Requirement: Collection run from the CLI

`collection run <name>[/<folder>]` SHALL run a collection or folder once with `--env`, print each request's status,
time and checks, and exit with 0 when every check passed and 1 otherwise, so it can be used as a functional smoke
check before a load run.

#### Scenario: Failing check

- **WHEN** a user runs `reqfire collection run Shop --env staging` and one check fails
- **THEN** each request's result is printed, the failed check is named and the exit code is 1

### Requirement: Local and remote HTTP command

With `--server` and `--token`, `http` and `collection` SHALL run on the server as the token's user (that user's history
and sessions), streaming collection results as they arrive. Files SHALL reach the console in the same JSON request the
console page sends (base64 contents); multipart is built only on the console→target hop. Locally they SHALL act as
the local CLI user: audited under the OS user name, sessions kept under that name, and no console history written.

#### Scenario: Remote send

- **WHEN** a user runs `reqfire http --server https://loadtest.local --token … POST api.example.org/a x=1`
- **THEN** the request is sent by the server and appears in that token user's history

#### Scenario: Local send

- **WHEN** a user runs `reqfire http GET api.example.org/health` without `--server`
- **THEN** the request is sent from the local machine, audited under the OS user name and not added to any console history

### Requirement: Retired Redis settings

The keys `redis_addr` and `redis_password` of the configuration file and the variables `REQFIRE_REDIS_ADDR` and
`REQFIRE_REDIS_PASSWORD` SHALL be accepted and ignored by every command, and `serve` SHALL log one warning naming
those that are set. No command SHALL connect to Redis.

#### Scenario: Configuration file from an earlier version

- **WHEN** `reqfire serve` starts with a configuration file that sets `redis_addr`
- **THEN** it starts, executes runs in-process and logs once that `redis_addr` is no longer used

#### Scenario: Environment of an earlier container

- **WHEN** the container is started with `REQFIRE_REDIS_ADDR=127.0.0.1:6379` and no Redis running
- **THEN** the console starts, the health check passes and a run executes

### Requirement: Data directory by default

Every command SHALL use the same data directory, chosen in this order: the configured one (`data_dir` in the
configuration file or `REQFIRE_DATA_DIR`); else `./data` when that folder exists; else the user's application-data
folder (`$XDG_DATA_HOME/reqfire` or `~/.local/share/reqfire` on Linux, `%LocalAppData%\reqfire` on Windows,
`~/Library/Application Support/reqfire` on macOS). `reqfire version --paths` SHALL print the directory in use.

#### Scenario: Window and command line together

- **WHEN** a user creates a scenario in the desktop window and then runs `reqfire scenario list` in a terminal, with
  nothing configured
- **THEN** the scenario is listed

#### Scenario: Existing installation

- **WHEN** a command runs in a folder that has `./data` from an earlier version
- **THEN** it keeps using `./data`

#### Scenario: Configured directory

- **WHEN** `REQFIRE_DATA_DIR` is set
- **THEN** that directory is used whatever else exists
