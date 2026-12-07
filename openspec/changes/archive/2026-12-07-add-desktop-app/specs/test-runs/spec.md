# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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

## REMOVED Requirements

### Requirement: Execution without a queue server

**Reason**: There is no queue server any more: every installation executes runs in-process, which "Queued execution"
now states for all of them.

**Migration**: None for installations without Redis. Installations with Redis stop the `worker` service and may
remove Redis; runs queued at the time of the upgrade execute after it.
