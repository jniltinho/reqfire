# test-scenarios Specification

## Purpose
Keeps reusable request definitions — what to call and how to authenticate — so that a load test can be repeated with
identical input, and imports them from the existing `base/` files and browser cookie exports.

## Requirements

### Requirement: Scenario definition

A scenario SHALL hold a name, a description, the HTTP method, the URL, headers, an optional body, cookies, an optional
bearer token, the expected status codes, an optional body check, a timeout and whether redirects are followed.

#### Scenario: Create a scenario

- **WHEN** an operator saves a scenario with method POST, a URL and a JSON body
- **THEN** it is listed with its name and can be chosen for a run

#### Scenario: Invalid JSON body

- **WHEN** the body is declared as JSON and does not parse
- **THEN** the scenario is refused with the parse error and its position

### Requirement: Secrets at rest

Cookie values, bearer tokens and any header marked secret SHALL be stored encrypted, SHALL never be returned by the
API or shown in the console after saving, and SHALL never appear in logs, reports or exports.

#### Scenario: Read back

- **WHEN** a scenario with a cookie is opened again
- **THEN** the cookie name is shown and its value appears only as "stored"

#### Scenario: Report of a run with a token

- **WHEN** a report is generated for a run whose scenario has a bearer token
- **THEN** the report shows the header name and a masked value

### Requirement: Import of base request files

The system SHALL import a text file made of blocks, each a URL line followed by a JSON body, as one POST scenario per
block named after the URL path, and SHALL report blocks it cannot parse without importing them.

#### Scenario: Four endpoints in one file

- **WHEN** a file with four URL + JSON blocks is imported
- **THEN** four scenarios are created, each with its URL, method POST, header `Content-Type: application/json` and its body

#### Scenario: Scenarios named after the path

- **WHEN** a file with the `/orders/v1`, `/search/v1`, `/auth/v1` and `/extension/v1` URLs is imported
- **THEN** four scenarios are created, named `orders-v1`, `search-v1`, `auth-v1` and `extension-v1`

#### Scenario: Import again

- **WHEN** the same file is imported a second time
- **THEN** no duplicate scenario is created; each block whose body differs is offered as a new payload variant of the matching scenario

#### Scenario: Body with a trailing comma error

- **WHEN** one block's JSON does not parse
- **THEN** the other blocks are imported and the result names the failing block and the error

### Requirement: Import of browser cookie exports

The system SHALL import a JSON array of cookies as exported by browser extensions (name, value, domain, path, secure,
expiration) into a scenario, keeping only cookies whose domain and path match the scenario URL.

#### Scenario: Matching cookies

- **WHEN** a cookie export for `.example.org` with path `/` is imported into a scenario on `api.example.org`
- **THEN** those cookies are attached to the scenario, encrypted

#### Scenario: Expired cookie

- **WHEN** an imported cookie has an expiration in the past
- **THEN** it is imported with a warning that it has expired

### Requirement: Variables

Headers, URL and body SHALL accept the placeholders `{{uuid}}`, `{{seq}}`, `{{agent}}`, `{{now}}` and `{{randInt a b}}`,
replaced for each request.

#### Scenario: Unique id per request

- **WHEN** the body contains `{{uuid}}`
- **THEN** every request sends a different UUID in that position

### Requirement: Scenario copy and export

An operator SHALL be able to duplicate a scenario and export it as JSON without its secret values.

#### Scenario: Export

- **WHEN** a scenario with cookies is exported
- **THEN** the file holds the cookie names and no values

### Requirement: Test plans in JSON

A test plan SHALL be a named, versioned JSON document listing several scenarios (inline or by name) and test
configurations (mode, levels, interval, limits, SLO thresholds, ramp-up, think time, timeout, abort threshold, expected status, log connection), and
SHALL be validated against a published JSON Schema.

#### Scenario: Plan with several URLs

- **WHEN** a plan lists four endpoints, each with its own levels and duration
- **THEN** it is stored as one plan and starting it queues one run per entry, grouped under the plan execution

#### Scenario: Invalid plan

- **WHEN** a plan has an unknown key, a level above 100 or a scenario name that does not exist
- **THEN** it is refused with every error and its JSON path, and nothing is stored

#### Scenario: Shared defaults

- **WHEN** a plan sets `defaults` and an entry overrides only the duration
- **THEN** that entry uses the plan's defaults for every other setting

### Requirement: Plan import and export

Plans SHALL be created by uploading or pasting JSON in the console, through the HTTP API, or from a file in the CLI,
edited in a JSON editor with validation, and exported as JSON with secret values replaced by references.

#### Scenario: Round trip

- **WHEN** a plan is exported and imported again into another installation
- **THEN** the same scenarios and settings are recreated and the missing secrets are listed to be filled in

#### Scenario: Secrets from the environment

- **WHEN** a plan used by the CLI gives a token as `${env:API_TOKEN}`
- **THEN** the value is read from that environment variable at run time and never written to the database in clear

### Requirement: Request types

Each scenario MAY have a request type, a free label typed by the user, used to filter scenarios, runs and
results.

#### Scenario: Filter history by type

- **WHEN** a user filters the history by the type `search`
- **THEN** only runs that sent `search` requests are listed

### Requirement: Unlimited reuse

A saved scenario SHALL be usable by any number of runs and plans, concurrently and repeatedly, without being consumed
or changed by a run.

#### Scenario: Same scenario in many runs

- **WHEN** the Authorization scenario is used by three runs and two plans
- **THEN** every run sends the same stored request and the scenario is unchanged afterwards

### Requirement: Payload variants

A scenario SHALL hold one or more body variants, each with a name; a run SHALL send them in rotation (default) or at
random, and record which variant each request used.

#### Scenario: Single payload

- **WHEN** a scenario has one variant
- **THEN** every request sends that body

#### Scenario: Rotation

- **WHEN** a scenario has three variants in rotation
- **THEN** consecutive requests of the run cycle through the three bodies and the summary shows the count per variant
