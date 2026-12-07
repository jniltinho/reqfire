# test-reports Specification

## Purpose
Turns a finished run into documents that can be shared outside the tool — CSV for analysis and a PDF with the
charts — produced identically from the console, the HTTP API and the CLI.

## Requirements

### Requirement: CSV export

The system SHALL export a run as CSV files: the per-level summary, the per-second series, the status and error
counts, and the raw samples when they are still retained, with a header row, UTF-8, and RFC 3339 timestamps.

#### Scenario: Summary CSV

- **WHEN** a user exports the summary of a stepped run
- **THEN** the file has one row per level with requests, errors, error rate, throughput, min, mean, max, p50, p90, p95, p99, standard deviation, jitter and the SLO result

#### Scenario: Raw samples expired

- **WHEN** the raw samples of a run were removed by retention
- **THEN** the raw-samples export is refused with a message and the other CSV files are still available

#### Scenario: Formula-safe cells

- **WHEN** a value such as an error message begins with `=`, `+`, `-` or `@`
- **THEN** the cell is written so spreadsheets do not evaluate it

### Requirement: Locale of exports

CSV and PDF SHALL be produced in English or Portuguese (pt-BR), chosen per export, with numbers and dates formatted
for that language; CSV column keys SHALL stay in English for machine use.

#### Scenario: Portuguese PDF

- **WHEN** a PDF is requested in pt-BR
- **THEN** every label is in Portuguese and decimals use a comma

### Requirement: PDF report

The system SHALL generate a PDF report with: a cover (title, scenario, target, date, label, who ran it), the settings
used, the SLO verdict with each threshold and measured value, the per-level summary table (with jitter and stability
metrics), a jitter-over-time chart, the latency-over-time, throughput, latency histogram, percentile-by-level and
timing-breakdown charts, status and error tables, the correlated log summary when available, and the notes.

#### Scenario: Stepped run report

- **WHEN** a PDF is generated for a run with levels 10 to 100
- **THEN** it contains a chart of p50/p95/p99 against the number of agents and one summary row per level

### Requirement: Results per request type

For a mixed run, CSV and PDF SHALL include the summary per scenario and request type next to the total, and the PDF
SHALL draw the percentiles of each type in one chart.

#### Scenario: Mixed run export

- **WHEN** the summary CSV of a mixed run with four types is exported
- **THEN** it has one row per level and type plus one total row per level

### Requirement: Report layout

The PDF SHALL use a navy header band with the teal accent bar, the configured logo and company
name, navy headings, teal highlights, the console's fonts, page numbers and the generation date in the footer.

#### Scenario: Branding changed

- **WHEN** an administrator replaces the report logo in Settings
- **THEN** the next generated reports carry the new logo

### Requirement: No secrets in reports

Reports SHALL never contain cookie values, tokens or secret header values; such headers appear by name with a masked value.

#### Scenario: Scenario with a cookie

- **WHEN** a report is generated for a run whose scenario sends a session cookie
- **THEN** the settings section lists the cookie name and "••••"

### Requirement: Comparison report

The system SHALL generate CSV and PDF for a run comparison with the same layout.

#### Scenario: Compare export

- **WHEN** a user exports a comparison of three runs as PDF
- **THEN** the PDF shows the three runs' per-level percentiles side by side with the differences

### Requirement: JUnit XML report

The system SHALL produce a JUnit XML report of a finished run: one test suite per run, one test case per SLO check
(failures carry measured value and limit, names carry the level position) and one status test case, failing for
every terminal status other than done.

#### Scenario: Failed check

- **WHEN** a run's p95 check at 50 agents measured 2300 ms against a limit of 2000 ms
- **THEN** the report has a test case for that check with a `<failure>` naming 2300 ms and the 2000 ms limit

#### Scenario: Run without criteria

- **WHEN** a run with no SLO ends with status done
- **THEN** the report has one passing test case for the run status

#### Scenario: Interrupted run

- **WHEN** a run ended with status `interrupted`
- **THEN** its status test case is a failure carrying the reason

#### Scenario: Repeated levels

- **WHEN** a spike run with levels 20, 100, 20 has p95 checks
- **THEN** the checks of the first and third level have distinct test case names

### Requirement: JUnit download

The API SHALL serve the JUnit report at `GET /api/runs/:id/report.xml` to any user who can read the run, as an
audited report download, and refuse it for a run that is still queued or running.

#### Scenario: Running run

- **WHEN** the JUnit report of a running run is requested
- **THEN** it is refused with a conflict error

### Requirement: Rate columns in reports

The PDF and CSV reports SHALL show, for rate runs, the level as req/s and the target rate, dropped requests and
peak agents of each level.

#### Scenario: CSV of a rate run

- **WHEN** the CSV of a rate run is exported
- **THEN** each level row has the `target_rps`, `dropped` and `peak_agents` columns filled
