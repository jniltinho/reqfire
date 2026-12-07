# test-runs Specification

## Purpose
Owns the life of a load-test run — start, queue, progress, cancel, store, compare — identically whether it was started
from the web console, the HTTP API or the CLI.

## Requirements

### Requirement: One run model for every entry point

A run started from the console, the HTTP API or the CLI SHALL be stored with the same fields (scenario snapshot,
settings, who started it, from where, status, timestamps and results) and SHALL appear in the console's history.

#### Scenario: Run from the CLI

- **WHEN** a run is executed with the CLI against the local database
- **THEN** it appears in the console history with the origin "cli" and the operating-system user

### Requirement: Scenario snapshot

A run SHALL keep a copy of the scenario and settings it used, so later edits to the scenario do not change past runs.

#### Scenario: Scenario edited afterwards

- **WHEN** a scenario's URL is changed after a run
- **THEN** the run still shows and reports the URL it actually called

### Requirement: Queued execution

Runs SHALL be queued and executed one at a time per worker by default, with a configurable worker concurrency, and
queued runs SHALL survive a restart of the application.

#### Scenario: Second run while one is running

- **WHEN** a run is started while another is running on the only worker slot
- **THEN** it waits with the status "queued" and its position, and starts when the first ends

#### Scenario: Restart with queued runs

- **WHEN** the container restarts with two runs queued
- **THEN** both runs are still queued afterwards and execute in order

### Requirement: Execution without a queue server

When no queue server is configured the system SHALL execute runs inside the running process, so the CLI and the
Windows binary work without Redis.

#### Scenario: Windows standalone

- **WHEN** the console runs on Windows with no Redis address
- **THEN** a run started from the console executes in the same process and reports progress normally

### Requirement: Live progress

While a run executes, the system SHALL expose, at least once per second, the current level, elapsed time, requests,
errors, throughput and the last second's p50/p95/p99, until the run ends.

#### Scenario: Following a run

- **WHEN** a user opens a running run
- **THEN** its counters and charts update every second without reloading the page

### Requirement: Cancel

A user with permission SHALL be able to cancel a queued or running run; a running run SHALL stop within 5 seconds and
keep the results measured until then, with the status "cancelled".

#### Scenario: Cancel during a level

- **WHEN** a run is cancelled in the middle of its second level
- **THEN** it stops, keeps the first level's summary and the partial second level, and shows "cancelled"

### Requirement: Interrupted runs

A run that was running when its worker died SHALL be marked "interrupted" with its partial results on the next start
and SHALL not be re-executed automatically.

#### Scenario: Worker killed

- **WHEN** the worker process is killed during a run
- **THEN** after restart the run shows "interrupted" and is not started again

### Requirement: History and retention

The system SHALL list runs with filters by scenario, plan, status, origin and date, and SHALL delete raw samples older
than the retention setting while keeping summaries and per-second series.

#### Scenario: Retention

- **WHEN** raw-sample retention is 30 days and a run is 31 days old
- **THEN** its raw samples are deleted and its summary, series and charts remain available

### Requirement: Run comparison

The system SHALL compare two to five runs side by side: per-level percentiles, throughput and error rates, and their
differences against the first selected run.

#### Scenario: Before and after a deploy

- **WHEN** a user compares two runs of the same scenario
- **THEN** the comparison shows each level's p95 for both runs and the difference in percent

### Requirement: Labels and notes

A run SHALL accept a label and free-text notes (for example a build version) that appear in the history and reports.

#### Scenario: Label shown in report

- **WHEN** a run is labelled "release 2.3"
- **THEN** the label appears in its history row and on the report cover
