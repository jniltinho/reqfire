# test-runs Specification

## Purpose
Owns the life of a load-test run — start, queue, progress, cancel, store, compare — identically whether it was started
from the web console, the desktop window, the HTTP API or the CLI.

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

Runs started from the console or the HTTP API SHALL be queued in the application database and executed inside the
process that serves the console (`serve` or the desktop window), one at a time by default, with a configurable
concurrency, with no queue server and no separate worker process. A run started by the CLI against the local database
SHALL execute in the CLI's own process. Queued runs SHALL survive a restart of the application, and starting the
application SHALL NOT wait for them.

#### Scenario: Second run while one is running

- **WHEN** a run is started while another is running on the only execution slot
- **THEN** it waits with the status "queued" and its position, and starts when the first ends

#### Scenario: Restart with queued runs

- **WHEN** the application restarts with two runs queued
- **THEN** both runs are still queued afterwards and execute in order

#### Scenario: Nothing else to start

- **WHEN** `reqfire serve` is the only program running, on Linux, on Windows or in the container
- **THEN** a run started from the console executes in that process and reports progress normally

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

A run that was running when the process executing it died SHALL be marked "interrupted" with its partial results on
the next start and SHALL not be re-executed automatically. A run that another live process is still executing SHALL
NOT be marked interrupted.

#### Scenario: Worker killed

- **WHEN** the process executing a run (`serve`, the desktop window or the CLI) is killed during it
- **THEN** after restart the run shows "interrupted" and is not started again

#### Scenario: Window opened during a CLI run

- **WHEN** `reqfire run` is executing a run locally and the desktop window or `serve` is started on the same data
- **THEN** the run stays "running" and finishes normally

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

### Requirement: Results stored before the process exits

When `serve` or the desktop window is asked to stop, it SHALL stop taking runs, stop the running ones, and exit only
after their status and partial results are stored, without reading server logs for them.

#### Scenario: Stop during a run

- **WHEN** `serve` receives SIGTERM in the middle of a run's second level
- **THEN** after the process exits the run shows "cancelled" with the first level's summary and the partial second
  level

#### Scenario: Queued runs at stop

- **WHEN** `serve` is stopped with one run running and two queued
- **THEN** the two stay "queued" and execute at the next start
