# platform-settings Specification

## Purpose
Lets administrators register and change every operational setting from the console's Settings page, stored in the
application database, so nothing but the bootstrap values (listen address, data directory) lives in files.

## Requirements

### Requirement: Settings page

The Settings page SHALL group: Log connections, Authorized targets, Run defaults and limits, Reports and branding,
Retention, and General (application name, default language, time zone). In the desktop window, and only there, it
SHALL also show the Network group to administrators.

#### Scenario: Administrator opens Settings

- **WHEN** an administrator opens Settings
- **THEN** each group is shown with its current values and can be saved independently

#### Scenario: Non-administrator

- **WHEN** an operator or viewer opens Settings
- **THEN** access is refused

#### Scenario: Network group in the window

- **WHEN** an administrator opens Settings in the desktop window
- **THEN** the Network group is shown beside the others

#### Scenario: Network group in a browser

- **WHEN** an administrator opens Settings in a browser, on `reqfire serve` or on the window's network address
- **THEN** there is no Network group

### Requirement: Stored in the database

Settings SHALL be stored in SQLite, take effect without restarting the application, and the configuration file and
environment SHALL only hold bootstrap values and optional first-start defaults.

#### Scenario: Change applied live

- **WHEN** an administrator raises the maximum duration from 10 to 30 minutes
- **THEN** the next run accepts 30 minutes without a restart

### Requirement: Log connections management

Settings SHALL list, create, edit, test, enable/disable and delete log connections, and SHALL refuse deleting a
connection referenced by a scenario or plan.

#### Scenario: Delete in use

- **WHEN** an administrator deletes a connection used by a plan
- **THEN** the deletion is refused naming the plan

### Requirement: Run defaults and limits

Settings SHALL define the default levels, duration, ramp-up, timeout, expected status and abort threshold used to
prefill runs, and the maximum agents (never above 500), duration, request count and worker concurrency that every
run is checked against.

#### Scenario: Limit enforced

- **WHEN** the maximum duration is 15 minutes and a run asks for 20
- **THEN** the run is refused with the limit

### Requirement: Reports and branding

Settings SHALL hold the company name, the report logo (PNG or SVG up to 512 KiB), the report title and footer text,
and the default report language.

#### Scenario: Upload logo

- **WHEN** an administrator uploads a PNG logo
- **THEN** it is shown in the preview and used by the next reports

### Requirement: Retention

Settings SHALL define how long raw samples, run summaries, fetched logs, audit entries and API client history entries
are kept, and the maximum raw samples stored per run.

#### Scenario: Sample cap

- **WHEN** the cap is 500 000 and a run produces 2 000 000 requests
- **THEN** 500 000 evenly sampled raw samples are stored and the summaries still cover every request

#### Scenario: History retention

- **WHEN** the API client history retention is 30 days
- **THEN** history entries older than 30 days are deleted by the periodic cleanup

### Requirement: Settings export and import

An administrator SHALL export all settings, scenarios and plans as one JSON file without secret values, and import it
into another installation, which then lists the secrets to fill in. What belongs to one computer, the desktop
window's network serving choice, SHALL NOT be exported nor changed by an import.

#### Scenario: Move installation

- **WHEN** a settings export is imported on a new installation
- **THEN** connections, targets, defaults, scenarios and plans are recreated and each missing secret is flagged

#### Scenario: Network serving left out

- **WHEN** an installation whose window serves the console on the network is exported and the file imported elsewhere
- **THEN** the file names no listening address and the other installation's network serving is unchanged

### Requirement: Settings changes audited

Every settings change SHALL be audited with the user, the group and the changed keys, never the secret values.

#### Scenario: Token replaced

- **WHEN** an administrator replaces a log connection token
- **THEN** the audit entry says the token was replaced without showing it

### Requirement: API client limits

Settings SHALL define the API client limits, each with a default: response body read (5 MiB, at most 50 MiB), request
body and uploads together (10 MiB), request timeout (at most 5 minutes), requests in flight per user (5), requests per
collection run (200), realtime session duration (10 minutes), messages (1000) and sessions per user (3), and whether the
API client may reach any host (off). Every API client request, run and session SHALL be checked against them.

#### Scenario: Upload above the limit

- **WHEN** the limit is 10 MiB and a user attaches a 25 MiB file
- **THEN** the request is refused naming the limit before anything is sent

#### Scenario: Settings without the new fields

- **WHEN** an installation upgrades with settings saved by an older version
- **THEN** the API client limits take their defaults
