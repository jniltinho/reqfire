# api-collections Specification

## Purpose
Organises the manual requests of the API client into shared collections and folders, moves them in and out of other
tools (cURL, Postman, OpenAPI, Hoppscotch) and connects them to the load-test scenarios.

## Requirements

### Requirement: Collections and folders

The system SHALL keep shared collections, each holding nested folders and saved REST and GraphQL requests in a user-set
order. Collections, folders and requests SHALL be able to be created, renamed, described, moved (also between
collections), duplicated and deleted; deleting a collection or folder SHALL ask for confirmation naming how many
requests it holds.

#### Scenario: Save a request

- **WHEN** an operator saves a REST tab into the folder `Orders` of the collection `Shop`
- **THEN** the request appears under `Shop / Orders` for every user

#### Scenario: Delete a folder

- **WHEN** a user deletes a folder holding 4 requests
- **THEN** the console asks to confirm the deletion of the folder and its 4 requests

### Requirement: Inherited authorization and headers

A collection and a folder SHALL hold an authorization and headers that the requests set to inherit receive, the
nearest folder winning over its parents and the collection; a header set on the request SHALL win over an inherited
header of the same name.

#### Scenario: Folder overrides collection

- **WHEN** the collection uses basic auth, its folder `Admin` uses a bearer token and a request in `Admin` inherits
- **THEN** that request is sent with the bearer token

### Requirement: Collection secrets

Secret values held by collections, folders and saved requests (tokens, passwords, API keys, headers marked secret)
SHALL be stored encrypted, SHALL never be returned by the API after saving and SHALL be shown only as "stored".

#### Scenario: Read back

- **WHEN** a saved request with a bearer token is opened again
- **THEN** the token field shows "stored" and sending still uses the token

### Requirement: Run a collection once

The user SHALL be able to run a collection or a folder once: its requests are sent one after another in order, a
single time, applying captures and tests, each result (status, time, checks) shown as it arrives and a total at the
end. A run SHALL never repeat, be scheduled or send two of its requests at the same time; each user SHALL have at most
one run going, and the number of requests SHALL be within the configured maximum.

#### Scenario: Login then call

- **WHEN** a folder with `Login` (capturing `token`) and `Get profile` (using `{{token}}`) is run once
- **THEN** both requests are sent in order and `Get profile` uses the token captured by `Login`

#### Scenario: Second run of the same user

- **WHEN** a user starts a run while their previous run is still going
- **THEN** the new run is refused naming the run in progress

### Requirement: Stop a collection run

A run SHALL be stoppable by its id or by closing its stream: once the stop reaches the server no further request is
started, the request in flight may finish, and the run's summary SHALL count only the requests whose result was
recorded, kept on the server so it can be read after the stream closed.

#### Scenario: Stop midway

- **WHEN** the user stops a run of 10 requests after the 4th result is shown and no request is in flight
- **THEN** no further request is sent and the summary reads 4 of 10

#### Scenario: Stop during a request

- **WHEN** the stop arrives while the 5th request waits for its answer
- **THEN** the 5th request may finish and is counted only if its result was recorded, and the 6th is never sent

### Requirement: Failures during a run

A failed check, a transport error or a capture that found nothing SHALL be recorded on its request and the run SHALL
continue, unless the run was started with "stop on first failure", in which case it SHALL stop after that request.

#### Scenario: Stop on first failure

- **WHEN** a run of 5 requests is started with stop on first failure and the 2nd request fails a check
- **THEN** requests 3 to 5 are not sent and the summary names the failed check

### Requirement: Import from other tools

The system SHALL import into a new or existing collection: one or more cURL or HTTPie commands, a Postman Collection v2.1 file,
an OpenAPI 3.0/3.1 document in JSON or YAML (one request per operation, grouped by tag, with an example body when the
schema gives one) and a Hoppscotch collection export. Items that cannot be converted SHALL be reported by name without
stopping the import.

#### Scenario: Postman collection

- **WHEN** a Postman v2.1 collection with two folders and seven requests is imported
- **THEN** a collection with the same folders, requests, headers, bodies and authorization is created

#### Scenario: Unsupported Postman script

- **WHEN** an imported Postman request has a pre-request script
- **THEN** the request is imported without the script and the import report says the script was skipped

#### Scenario: cURL pasted

- **WHEN** the user pastes `curl -X POST https://api.example.org/a -H 'Content-Type: application/json' -d '{"x":1}'`
- **THEN** a POST request with that URL, header and JSON body is created

#### Scenario: HTTPie command pasted

- **WHEN** the user pastes `http PUT api.example.org/items/7 X-Trace:1 name=box qty:=3`
- **THEN** a PUT request to `http://api.example.org/items/7` with the header `X-Trace: 1` and the JSON body `{"name":"box","qty":3}` is created

### Requirement: Export of collections

A collection SHALL be exportable as a Postman Collection v2.1 file and as a Hoppscotch collection JSON file, keeping
folders, requests, headers, bodies and authorization types, with every secret value left out.

#### Scenario: Export with a token

- **WHEN** a collection whose requests use a stored bearer token is exported
- **THEN** the file holds the authorization type and no token value

### Requirement: Save a request as a scenario

A REST request SHALL be able to be saved as a load-test scenario when it fits a scenario: a valid scenario name and
method, a body that parses when JSON, authorization none, bearer, basic or API key in a header, and only status and
JSON path checks. Anything else SHALL refuse the save with one reason per field. Secrets SHALL move server-side into
the scenario's encrypted fields; environment variables are resolved, built-in placeholders kept.

#### Scenario: Request to scenario

- **WHEN** an operator saves the request `create-order` with a JSON body and a bearer token as a scenario
- **THEN** a scenario `create-order` is created with the same method, URL, headers, body and token and can be chosen for a run

#### Scenario: Unsupported parts

- **WHEN** an operator saves as a scenario a request with an API key in the query and a time check
- **THEN** the save is refused naming the authorization and the time check as not supported by scenarios

### Requirement: Open a scenario as a request

A scenario SHALL be able to be opened in the REST page as a new tab that refers to the scenario on the server: the tab
shows its method, URL, headers and first payload variant, with the scenario's secrets shown as "stored" and used by the
server when the tab is sent. Reading the payload SHALL follow the scenario body permission and audit.

#### Scenario: Scenario to request

- **WHEN** an operator opens the scenario `Authorization` in the REST page
- **THEN** a tab holds its method, URL, headers and first payload variant, its token shown as "stored", and sending it uses the stored token
