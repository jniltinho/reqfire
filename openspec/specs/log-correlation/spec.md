# log-correlation Specification

## Purpose
Fetches the target application's logs for the exact time window of a run from Kibana or OpenSearch Dashboards (for
example `https://logs.example.com`) and shows them next to the latency results, so slow or failing periods
can be explained without leaving the tool.

## Requirements

### Requirement: Log connections

An administrator SHALL register log connections with a name, the console base URL, the kind (Kibana or OpenSearch
Dashboards), the authentication (API key, bearer token, basic credentials, username and password sign-in, or session cookie), the index pattern, the
time field, the message, level and service fields, the server duration field and its unit (default
`duration_seconds`, seconds), and an optional base query.

#### Scenario: OpenSearch Dashboards with a session cookie

- **WHEN** an administrator registers `https://logs.example.com` as OpenSearch Dashboards with a session cookie
- **THEN** the connection is saved with the cookie encrypted and can be tested

#### Scenario: Connection test

- **WHEN** an administrator tests a connection
- **THEN** the result states whether authentication succeeded, whether the index pattern matched documents in the last hour, and the error otherwise

### Requirement: Sign-in with username and password

For a console with internal users (`basicauth`), a connection SHALL accept a username and password, sign in through
the console's login route, keep the session cookie encrypted and sign in again by itself when the session expires.

#### Scenario: Session renewed automatically

- **WHEN** the stored session of a username/password connection is rejected with 401
- **THEN** the system signs in again once, retries the query and only reports "authentication expired" if that sign-in fails

#### Scenario: Single sign-on console

- **WHEN** a connection with username and password points to a console that only offers single sign-on
- **THEN** the connection test reports that this console needs a session cookie or token instead

### Requirement: Credentials of log connections

Tokens, passwords and cookies of log connections SHALL be stored encrypted, SHALL never be returned or displayed after
saving, and SHALL only be replaced by entering a new value.

#### Scenario: Token renewed

- **WHEN** the stored session cookie has expired and the log console answers 401
- **THEN** the connection shows "authentication expired" and the run results say the logs could not be fetched for that reason

### Requirement: Logs of a run window

For a run linked to a log connection, the system SHALL fetch, for the run's start to end (plus a configurable margin),
the log count per second split by level, the top error messages with their counts, and up to 500 matching log entries.

#### Scenario: Fetch after the run

- **WHEN** a run linked to a log connection finishes
- **THEN** the log volume, error-level counts and top messages for its window are stored with the run

#### Scenario: Refresh on demand

- **WHEN** a user presses "refresh logs" on a past run
- **THEN** the logs of that window are fetched again with the connection's current settings

### Requirement: Server-side request time

When the connection has a duration field (numeric or a numeric string, as `duration_seconds` is a text field
with a keyword sub-field in `logs-*`), the system SHALL fetch per second and for the whole window the count, mean,
p50, p95 and p99 of that field (converted to milliseconds), and SHALL show it against the client-measured latency with
the difference (client − server) as network and queueing overhead.

#### Scenario: Server runtime

- **WHEN** a run on the `/auth` endpoint finishes and the connection's duration field is `duration_seconds`
- **THEN** the run shows the server p95 from `duration_seconds` next to the client p95, with the overhead in ms

#### Scenario: Field missing in the window

- **WHEN** no document in the window has the duration field
- **THEN** the comparison says "no server timing found" and the rest of the log data is still shown

### Requirement: Query filter per scenario

A scenario or plan entry SHALL be able to add a query to the connection's base query (for example a service name or a
partner code) so that only the logs of the tested endpoint are counted.

#### Scenario: Filter by service

- **WHEN** a scenario adds the filter `service.name:"search"`
- **THEN** only log entries matching the base query and that filter are fetched

### Requirement: Plain log filters

Log filters (a connection's base query, a scenario's or plan entry's, a run's) SHALL accept, besides the search
syntax, a plain form converted before the search: `field = value` or `field:value`, a value with spaces (quoted),
`,` between values of one field (any matches) and `;` between filters (all match). A filter already written in the
search syntax SHALL be kept as written.

#### Scenario: Plain filter

- **WHEN** a scenario's filter is `provider_display = Fake Provider; operation:REFUND,CANCEL`
- **THEN** the search uses `(provider_display:"Fake Provider") AND (operation:(REFUND OR CANCEL))`

#### Scenario: Search syntax kept

- **WHEN** a filter is `operation:(REFUND OR CANCEL)`
- **THEN** it is searched unchanged

### Requirement: Display next to latency

The console SHALL show the log volume and error counts on the same time axis as the run's latency chart, the top
error messages, a searchable list of the fetched entries, and a link that opens the same window in the log console.

#### Scenario: Latency spike

- **WHEN** the p95 rises at 14:03:20 and error logs peak in the same second
- **THEN** both are visible aligned on the shared time axis

#### Scenario: Open in log console

- **WHEN** a user follows the "open in Kibana/OpenSearch" link
- **THEN** the log console opens with the run's time range and query

### Requirement: Logs in reports

When logs were fetched, the PDF SHALL include the log-volume chart and the top error messages, and a CSV export of the
fetched entries SHALL be available.

#### Scenario: Report with logs

- **WHEN** a PDF is generated for a run with fetched logs
- **THEN** it includes an "Application logs" section with the chart, the top 10 messages and the client vs server
  (`duration_seconds`) latency comparison

### Requirement: Read-only access

The system SHALL only read from the log console and SHALL bound every query to the run window (or, for a filter check,
a window of at most 30 days) and a maximum result size, so a fetch cannot load the log cluster with unbounded queries.

#### Scenario: Wide window

- **WHEN** a run lasted 2 hours
- **THEN** aggregations are bucketed to keep at most 1440 points and at most 500 entries are retrieved

### Requirement: Check log filters

The system SHALL search a log connection over the last hours with a base filter and an API filter, saved or as being
edited, and return how many documents match, the levels, the most frequent messages and errors, the server time, the
documents over time and a sample, with a link to the same search in the log console. The check SHALL require the
operator role and SHALL be recorded in the audit log.

#### Scenario: Filter that matches

- **WHEN** an operator checks `operation = CHECKOUT` on a connection over the last 24 hours
- **THEN** the answer gives the number of matching documents, the search as sent and a sample

#### Scenario: Viewer

- **WHEN** a viewer asks for a filter check
- **THEN** the request is refused
