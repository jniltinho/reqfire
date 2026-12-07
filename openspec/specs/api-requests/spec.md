# api-requests Specification

## Purpose
Lets a user build, send and read REST and GraphQL requests by hand from the console, one at a time, as a manual way
of testing an API next to load runs and the probe.

## Requirements

### Requirement: REST request builder

The REST page SHALL let the user set the method (GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS or a custom verb), the
URL, query parameters, headers, a body, authorization, a timeout and whether redirects are followed. Query parameters
and the URL SHALL stay in sync both ways. Each parameter and header row SHALL be able to be disabled without being
deleted.

#### Scenario: Params typed in the table

- **WHEN** the user adds the parameter `page` = `2` to `https://api.example.org/items`
- **THEN** the URL reads `https://api.example.org/items?page=2`

#### Scenario: Disabled header

- **WHEN** a header row is unticked and the request is sent
- **THEN** that header is not sent and stays in the table

### Requirement: Request tabs

The REST and GraphQL pages SHALL hold several requests open in tabs at once, mark a tab whose request differs from its
saved copy, ask before closing a tab with unsaved changes, and restore the open tabs when the same user comes back to
the page in the same browser. Restored tabs SHALL never hold secret values, and SHALL not be shown to another account
signed in on that browser.

#### Scenario: Unsaved change

- **WHEN** the user edits the body of a request opened from a collection
- **THEN** its tab shows the unsaved mark until it is saved or the change is undone

#### Scenario: Back to the page

- **WHEN** the user leaves the REST page with three tabs open and returns
- **THEN** the three tabs are open again with their contents

#### Scenario: Another account

- **WHEN** a user signs out and another user signs in on the same browser
- **THEN** the second user sees none of the first user's tabs

### Requirement: Body types

The request body SHALL be one of: none, JSON, plain text, XML, form URL-encoded, or multipart form with text fields and
files. A JSON body that does not parse SHALL be flagged with the error position before sending, without blocking the
send. A request body (all fields and files together) above the configured upload size SHALL be refused before
anything is sent.

#### Scenario: Multipart with a file

- **WHEN** the user sends a multipart body with a field `name` and a 200 KiB file
- **THEN** the target receives a `multipart/form-data` request with both parts and the matching content type

#### Scenario: Broken JSON

- **WHEN** the JSON body has a trailing comma
- **THEN** the editor marks the line and column of the error and the request can still be sent

### Requirement: Request authorization

A request SHALL support the authorization types none, inherit (from its collection or folder), bearer token, basic
(user and password) and API key (name and value, sent as a header or as a query parameter), applied when the request
is sent.

#### Scenario: Inherited bearer

- **WHEN** a request set to inherit belongs to a collection with a bearer token
- **THEN** the request is sent with `Authorization: Bearer` and that token

#### Scenario: API key in the query

- **WHEN** the authorization is an API key `key` sent in the query
- **THEN** the URL sent carries `key=<value>` and no extra header

### Requirement: Server-side sending

Every request SHALL be sent by the server, not by the browser, so that it is not subject to the browser's
cross-origin rules, uses the platform's authorized targets, and can be cancelled while it is in flight. Each user SHALL
have at most the configured number of requests in flight; a request SHALL end at its timeout, at most the configured
maximum.

#### Scenario: API without CORS headers

- **WHEN** the user sends a request to an authorized API that sends no CORS headers
- **THEN** the response is shown normally

#### Scenario: Cancel a slow request

- **WHEN** the user presses Cancel while a request waits for its answer
- **THEN** the request is cut and the tab says it was cancelled

#### Scenario: Too many in flight

- **WHEN** the limit is 5 and a user sends a sixth request while five are waiting
- **THEN** the sixth is refused naming the limit and nothing is sent

### Requirement: Any host for the API client

An administrator SHALL be able to let the API client reach any host (Settings → API client), off by default and
audited when changed. Then API client requests SHALL skip the authorized-target check; the address rules and the secret
host bindings SHALL still apply, and load runs and probes of a scenario or a URL SHALL still need authorized targets.

#### Scenario: Unlisted host with any host on

- **WHEN** an administrator has turned any host on and an operator sends a request to `https://api.example.org/x`, a host that is not an authorized target
- **THEN** the request is sent and audited

#### Scenario: Metadata address with any host on

- **WHEN** any host is on and an operator sends a request to `http://169.254.169.254/`
- **THEN** nothing is sent and the request is refused as a forbidden address

#### Scenario: Load runs unchanged

- **WHEN** any host is on and a load run targets a host that is not an authorized target
- **THEN** the run is refused as before

### Requirement: Response viewer

The response SHALL show the status and its text, the total time, the size, the body, the response headers and the
cookies set. The body SHALL be shown pretty-printed for JSON and XML, as text for HTML and other text types, as a size
note for binary content, searchable, copyable and downloadable.

#### Scenario: JSON answer

- **WHEN** a request returns `200` with a JSON body
- **THEN** the body is shown indented with collapsible nodes and the status reads `200 OK`

#### Scenario: Binary answer

- **WHEN** the response is a PDF
- **THEN** the body area shows the content type and size with a download button

### Requirement: Response size limit

The server SHALL read at most the configured response size of a body, counted after decompression, then stop reading
and close the connection, and SHALL mark the response as truncated. The size shown SHALL be the declared length when
the server sent one, otherwise "more than" the limit. Checks and captures on a truncated JSON body SHALL fail with the
reason "response truncated".

#### Scenario: Large response

- **WHEN** the limit is 5 MiB and the API returns 12 MiB with `Content-Length`
- **THEN** 5 MiB of the body are shown, the response is marked as truncated, the size reads 12 MiB and no more is read

#### Scenario: Check on a truncated body

- **WHEN** a JSON path check runs on a truncated JSON response
- **THEN** the check fails with "response truncated"

### Requirement: Timing of a request

Each response SHALL show the probe's phase breakdown (DNS, connect, TLS, time to first byte, transfer), the remote
address, the protocol and, for HTTPS, the TLS connection and certificate details, without the session keys.

#### Scenario: HTTPS request

- **WHEN** a request to an HTTPS API returns
- **THEN** a Timing view shows the five phases and the certificate issuer and expiry

### Requirement: Probe from a request

A REST tab SHALL offer to open the Probe page with its prepared request (method, URL, headers and body resolved on the
server), so the same request can be repeated and timed there; secret values SHALL stay on the server and appear masked.

#### Scenario: Open in Probe

- **WHEN** the user chooses Probe on a REST tab with `GET {{base_url}}/health` and a stored bearer token
- **THEN** the Probe page opens with the resolved URL and `Authorization: Bearer ••••`, ready to send

### Requirement: Declarative tests

A request SHALL hold a list of checks evaluated on its response: status equals or is in a range, header exists or
equals, JSON path equals, not equals, exists or contains a value, and total time below a number of milliseconds. The
response SHALL list each check as passed or failed with the reason. No user script SHALL be executed.

#### Scenario: Failing check

- **WHEN** a check expects `data.status` to equal `"approved"` and the response has `"pending"`
- **THEN** the Tests view shows that check failed with "data.status is pending, expected approved"

#### Scenario: Time check

- **WHEN** a check expects the time below 500 ms and the request took 820 ms
- **THEN** the check fails naming both values

### Requirement: Captures into variables

A request SHALL hold captures that, after a response, copy a JSON path of the body or a response header into a
variable of the active environment, so later requests can use it. Missing, null and empty sources SHALL be told apart;
a missing source leaves the variable unchanged and is reported. With no active environment, captures SHALL be skipped
and reported.

#### Scenario: Token captured

- **WHEN** a login request captures `access_token` into `token` and the next request sends `Authorization: Bearer {{token}}`
- **THEN** the next request is sent with the captured token

#### Scenario: Missing path

- **WHEN** the response has no `access_token`
- **THEN** `token` keeps its previous value and the response notes the capture found nothing

#### Scenario: No active environment

- **WHEN** a request with a capture is sent with no environment active
- **THEN** no variable is written and the response says the capture was skipped

### Requirement: GraphQL requests

The GraphQL page SHALL let the user set the endpoint, the query document, variables as JSON, headers and authorization,
send the request as a GraphQL POST, choose the operation when the document has several, and show the response with
the same viewer as REST, the `errors` array highlighted.

#### Scenario: Query with variables

- **WHEN** the user sends `query ($id: ID!) { user(id: $id) { name } }` with variables `{"id":"7"}`
- **THEN** the endpoint receives one JSON body with `query`, `variables` and the response shows `data.user.name`

#### Scenario: GraphQL error

- **WHEN** the response holds an `errors` array
- **THEN** each error message is shown above the body

### Requirement: GraphQL schema

The GraphQL page SHALL fetch the endpoint's schema by introspection on request, list its queries, mutations,
subscriptions and types with their fields and descriptions, and SHALL insert a field into the query when it is picked.
An endpoint that refuses introspection SHALL be reported without blocking manual queries.

#### Scenario: Introspection off

- **WHEN** the endpoint answers the introspection query with an error
- **THEN** the page says the schema is unavailable and queries can still be sent

### Requirement: Code snippets

The user SHALL be able to copy the current request, with variables resolved, as a cURL command, an HTTPie command,
Go `net/http` code, JavaScript `fetch` code or Python `requests` code. Stored secret values SHALL always be replaced by
a placeholder; only values typed in the tab and not saved MAY be included, when the user chooses so.

#### Scenario: cURL with a secret

- **WHEN** the user copies as cURL a request whose bearer token comes from a secret variable
- **THEN** the command shows `Authorization: Bearer <token>` and not the token

#### Scenario: HTTPie command

- **WHEN** the user copies as HTTPie a POST with the JSON body `{"name":"ana","age":30}`
- **THEN** the command reads `http POST <url> name=ana age:=30`

### Requirement: Request preview

The user SHALL be able to prepare a request without sending it and see its first hop: the request line, every header
(inherited and automatic ones), and the body, variables and built-in placeholders resolved, secrets masked. Sending
from the preview SHALL send that prepared request unchanged within 60 seconds. A preview SHALL not be audited as a
send, written to history or run captures.

#### Scenario: Preview before sending

- **WHEN** the user opens the preview of a request that inherits a bearer token and uses `{{base_url}}`
- **THEN** it shows the resolved URL, `Authorization: Bearer ••••` and the `Content-Type` and `Content-Length` to be sent, and nothing is sent

#### Scenario: Send the preview

- **WHEN** the preview shows the body with the UUID `7f…` and the user presses Send in the preview
- **THEN** the request sent carries that same UUID

### Requirement: Cookie sessions

Each request tab SHALL keep a cookie session: cookies set by responses are stored and sent with the following requests
of that tab to matching domains and paths, as a browser would. The user SHALL be able to see, edit, delete and clear the
session's cookies, and to turn the session off for a tab. Session cookies SHALL be kept on the server, encrypted, bound
to the user, and deleted 24 hours after their last use.

#### Scenario: Login cookie reused

- **WHEN** a login request receives `Set-Cookie: sid=abc; Path=/` and the next request of the tab goes to the same host
- **THEN** the next request is sent with `Cookie: sid=abc`

#### Scenario: Session expired

- **WHEN** a tab's session was last used 25 hours ago
- **THEN** its cookies are gone and the next request is sent without them

#### Scenario: Session cleared

- **WHEN** the user clears the tab's cookies
- **THEN** the next request is sent without the `sid` cookie

### Requirement: Request history

The system SHALL keep each user's sent REST and GraphQL requests and realtime connections, visible only to that user,
searchable and deletable one by one or all at once. An entry SHALL hold the time, kind, method, the request as typed
(with `{{variables}}`, not their values) and its body up to 64 KiB, the status, size and duration, and no response body.
A user who may send SHALL be able to reopen an entry into a tab; a viewer SHALL see it read-only.

#### Scenario: Reopen from history

- **WHEN** an operator opens yesterday's `POST /orders` from the history
- **THEN** a new tab holds that method, URL, headers and body as typed, with `{{token}}` and not its value

#### Scenario: Viewer history

- **WHEN** a viewer opens an entry of their history
- **THEN** its details are shown read-only, without an option to send it

#### Scenario: Other user

- **WHEN** a user lists the history
- **THEN** only their own entries are returned

### Requirement: Sensitive values kept out of history

History entries SHALL mask the values of `Authorization`, `Proxy-Authorization`, `Cookie`, `Set-Cookie`, API-key
headers and query parameters of the API key authorization, and of every header or parameter marked secret, and SHALL
never hold a value typed in place of a secret variable.

#### Scenario: API key in the query

- **WHEN** a request with an API key sent as the query parameter `key` is stored in the history
- **THEN** the entry's URL shows `key=••••`

### Requirement: Audit of manual requests

Each outbound attempt of the API client (a send, each step of a collection run, a GraphQL introspection, a realtime
connection opened and closed) and each refused attempt SHALL be audited on its own with the user, the method, the
scheme, host and path without query, and the status or an error class, never headers, bodies, query values or raw
transport errors.

#### Scenario: Request audited

- **WHEN** an operator sends `POST https://api.example.org/orders?key=abc`
- **THEN** the audit holds an entry naming the operator, `POST`, `https://api.example.org/orders` and the status, and not `abc`

#### Scenario: Collection steps

- **WHEN** a collection run sends three requests
- **THEN** three audit entries are written, one per request, as each ends
