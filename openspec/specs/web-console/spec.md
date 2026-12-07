# web-console Specification

## Purpose
The browser interface served by the same binary: create scenarios and plans, start and follow runs with live charts,
read results and logs, compare runs and download reports, in English or Portuguese.

## Requirements

### Requirement: Pages

The console SHALL provide: Dashboard (recent runs, running and queued), Scenarios, Plans, New run, Run detail, History,
Compare, Probe, the API Client pages (REST, GraphQL, Realtime, Collections, Environments and History), Settings, Users,
API tokens and Audit, all reachable from a sidebar.

#### Scenario: Navigation

- **WHEN** a signed-in user opens the console
- **THEN** the sidebar shows the pages their role may use

#### Scenario: API Client for a viewer

- **WHEN** a viewer opens the console
- **THEN** the API Client menu shows Collections, Environments and History, and not REST, GraphQL or Realtime

### Requirement: New run form

The new-run form SHALL let the user pick a scenario or plan, the mode (load or latency/jitter, with its interval), SLO
thresholds, choose one or more of the presets 10, 20, 30, 40, 50 and
100, 200, 300, 400 or 500 agents or type a value up to 500, and set the duration or request count, ramp-up, think time, timeout, expected
status, abort threshold, log connection, label and notes, with defaults from Settings.

#### Scenario: Stepped selection

- **WHEN** a user ticks 10, 50 and 100 and starts the run
- **THEN** a stepped run with those three levels is queued and the run detail opens

### Requirement: Latency charts

The run detail SHALL draw with Chart.js: p50/p95/p99 latency over time, throughput and errors over time, the latency
histogram, jitter over time, the status code distribution, the timing-breakdown phases, and for stepped runs percentiles and throughput
against the number of agents; charts update live while the run executes.

#### Scenario: Live chart

- **WHEN** a run is executing
- **THEN** each chart gains a new point every second

#### Scenario: Hover

- **WHEN** a user hovers a point
- **THEN** a tooltip shows the time, the series and its value with units

### Requirement: Mixed run form and results

The new-run form SHALL allow selecting several scenarios with a weight each (shown as percentages), and the run
detail SHALL show a type selector and per-type series in the charts and tables.

#### Scenario: Select the four types

- **WHEN** a user selects four scenarios and sets weights 10/40/30/20
- **THEN** the form shows 10 %, 40 %, 30 % and 20 % and the run starts as a mixed run

### Requirement: Verdict display

The run detail, history and dashboard SHALL show each run's SLO verdict (passed, failed, not evaluated) and, for a
failed run, the breached thresholds with measured values.

#### Scenario: Failed run in history

- **WHEN** a run failed its p95 threshold
- **THEN** its history row shows a red "failed" badge and the detail lists the breach

### Requirement: Downloads

The run detail and the comparison SHALL offer CSV and PDF downloads in English or Portuguese.

#### Scenario: PDF download

- **WHEN** a user downloads the PDF in pt-BR
- **THEN** the browser receives the report in Portuguese

### Requirement: JSON editor for plans

The Plans page SHALL edit plans as JSON with validation errors shown at their path, and accept upload or paste of a plan file.

#### Scenario: Paste a plan

- **WHEN** a user pastes a plan JSON with an error
- **THEN** the error is shown next to its path and Save is disabled until it is fixed

### Requirement: Navy theme

The console SHALL use by default the Navy palette (navy text, header and primary actions, teal
accents, tinted page, white cards, WCAG AAA text contrast) with subtly rounded corners (radius 4 px on controls and
cards), and chart colours from the same palette.

#### Scenario: Default look

- **WHEN** the console is opened for the first time
- **THEN** it shows the navy header with the teal bar and slightly rounded cards and buttons

### Requirement: Translations

All interface text SHALL be written in English in the code and translated to Portuguese (pt-BR); the language SHALL be
chosen per user, defaulting to the browser language, and every key used SHALL exist in the pt-BR catalogue.

#### Scenario: Portuguese user

- **WHEN** a user selects Português
- **THEN** every label, message, chart title and date in the console is in Portuguese

### Requirement: Self-contained assets

The console SHALL be served from the binary with no request to a CDN or external font service.

#### Scenario: Offline network

- **WHEN** the console is used on a network without internet access
- **THEN** every page, font, icon and chart renders

### Requirement: Rate mode in the New run form

The New run form SHALL offer the mode "Rate: requests per second", replacing the agent presets with rate presets
(1, 5, 10, 20, 50, 100, 200, 500, 1000) and a custom value up to 5000, and showing the agent cap and the
dropped-requests criterion.

#### Scenario: Choose rate mode

- **WHEN** an operator selects the rate mode
- **THEN** the levels become req/s, the think time and interval fields are hidden, the "Maximum agents" field and the
  "Dropped requests ≤" criterion appear, and the summary reads in req/s

### Requirement: Profile picker

The New run form SHALL offer the five profiles; choosing one fills levels, duration and ramp-up from the API
expansion of the current first level (or 10) and mode, and leaves every field editable.

#### Scenario: Pick stress

- **WHEN** an operator with level 20 selected picks the `stress` profile
- **THEN** the levels become 10, 20, 40, 60, 80, the duration 2 min and the ramp-up 15 s

#### Scenario: Spike keeps its order

- **WHEN** an operator with level 20 picks the `spike` profile
- **THEN** the levels are shown and sent as 20, 100, 20 in that order

### Requirement: Rate runs on the run pages

The run detail and compare pages SHALL label the levels of a rate run in req/s, show the target rate, dropped
requests and peak agents per level, and show dropped requests per second in the live chart when any were dropped.

#### Scenario: Run detail of a rate run

- **WHEN** a finished rate run with drops is opened
- **THEN** the level table shows "50 req/s" with its dropped count and peak agents, and the warning about the target
  rate is visible

#### Scenario: Compare a rate run with an agent run

- **WHEN** a user compares a rate run with a load run
- **THEN** the comparison is refused with a message that only runs of the same kind can be compared

#### Scenario: Compare spike runs

- **WHEN** two spike runs with levels 20, 100, 20 are compared
- **THEN** the comparison has three rows, the two 20 levels apart

### Requirement: JUnit download button

The run detail page SHALL offer the JUnit XML download next to the PDF and CSV exports once the run has ended.

#### Scenario: Download

- **WHEN** a user opens a finished run and chooses JUnit XML
- **THEN** the browser downloads `run-<id>.xml`

### Requirement: Live probe page

The Probe page SHALL show each repetition as it arrives (phase cards, chart and table), the progress as "N of M" with
a bar and the elapsed time, and replace Send with Cancel while the probe runs. After a cancel the finished
repetitions SHALL stay on screen with a note saying how many of how many were sent. The page title SHALL state the
number of requests asked for.

#### Scenario: Slow API

- **WHEN** a user probes a slow API with 10 repetitions
- **THEN** each answer appears as it arrives and the page shows "3 de 10" with the elapsed time

#### Scenario: Cancel

- **WHEN** the user presses Cancel after 6 of 8 answers
- **THEN** the probe stops and the 6 answers stay, with "Cancelado depois de 6 de 8 requisições."

### Requirement: Readable probe chart

The Probe chart SHALL show one horizontal bar per request split by phase, its total at the end, the mean as a line,
each phase's share of the mean request with a plain-language sentence naming the bottleneck, and SHALL open a
request's response when its bar is clicked. The request table and the response SHALL scroll inside their own cards,
and the response SHALL show its TLS connection details.

#### Scenario: Server-bound API

- **WHEN** nearly all of the time is time to first byte
- **THEN** the page says that the bottleneck is the server's processing, not the network

### Requirement: Quick-start API order

The quick-start wizard SHALL list the APIs ordered by endpoint: host, then path, then name.

#### Scenario: Two environments

- **WHEN** the same APIs exist for the sandbox and production hosts
- **THEN** each host's APIs are listed together, ordered by path

### Requirement: Log filter fields

The log filter fields of the connection and scenario forms SHALL show the converted filter ("Searched as:") when the
conversion changes it, and SHALL offer a Check filter button that opens the search dialog with the typed values,
saved or not, and searches at once.

#### Scenario: Plain filter typed

- **WHEN** a user types `provider_display = Fake Provider` in a scenario's log filter
- **THEN** the field shows `Searched as: provider_display:"Fake Provider"`

### Requirement: Log filter search dialog

The console SHALL offer one dialog to search and check log filters, opened from each log connection's row and from the
log filter fields. It SHALL let the user choose the connection and the period, edit the base and API filters or copy
them from a scenario, and show the search as it will be sent while typing. Its results SHALL show the count, errors,
server time, documents over time with errors marked, levels, top messages and a sample.

#### Scenario: From a connection's row

- **WHEN** a user presses Check filters on a log connection and searches with an API filter
- **THEN** the dialog shows how many documents match and the search as sent

#### Scenario: No document

- **WHEN** no document matches
- **THEN** the dialog says so and suggests a longer period, checking the field name and clearing one filter at a time

### Requirement: Sidebar submenus

The sidebar SHALL support a menu entry that expands into child entries: the API Client entry SHALL expand into REST,
GraphQL, Realtime, Collections, Environments and History. A menu SHALL open by click or keyboard, open by itself when
one of its children is the current page, remember its open or closed state in the browser, and be drawn by every theme.

#### Scenario: Open the menu

- **WHEN** a user clicks API Client in the sidebar
- **THEN** its six submenus are shown beneath it, indented

#### Scenario: Direct link

- **WHEN** a user opens `/client/collections` directly
- **THEN** the API Client menu is open with Collections marked as the current page

#### Scenario: Keyboard

- **WHEN** a user focuses API Client and presses Enter
- **THEN** the menu opens and the submenus can be reached with Tab

### Requirement: Pages guarded by role

Opening a console page by its address SHALL show it only when the user's role may use it; otherwise the console SHALL
go to the Dashboard and say the page is not available for the role.

#### Scenario: Viewer types the REST address

- **WHEN** a viewer opens `/client/rest` directly
- **THEN** the Dashboard is shown with a note that the page is not available for their role
