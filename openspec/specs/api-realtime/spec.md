# api-realtime Specification

## Purpose
Lets a user open WebSocket and Server-Sent Events connections to an API by hand, send messages and watch what comes
back, as the realtime counterpart of the API client's REST and GraphQL pages.

## Requirements

### Requirement: WebSocket session

The Realtime page SHALL let the user connect to a `ws://` or `wss://` URL with headers, subprotocols and an
environment, send text or JSON messages, and see a log of every message sent and received with its direction, time and
size, plus the connection's open and close events with the close code and reason. The user SHALL be able to disconnect
at any moment.

#### Scenario: Echo server

- **WHEN** the user connects to an echo WebSocket and sends `{"ping":1}`
- **THEN** the log shows the message sent and the same message received, each with its time

#### Scenario: Server closes

- **WHEN** the server closes the connection with code 1008
- **THEN** the log shows the close with code 1008 and its reason and the page offers to connect again

### Requirement: Server-Sent Events session

The Realtime page SHALL let the user open an SSE stream to an `http://` or `https://` URL with headers and an
environment, and see each event's name, id, data and time as it arrives, until the user stops it or the server ends
the stream.

#### Scenario: Event stream

- **WHEN** the user opens a stream that sends three `update` events
- **THEN** the log shows the three events with their data in order

### Requirement: Realtime through the server

Realtime connections SHALL be opened by the server on behalf of the user, checked against the authorized targets and
the hosts bound to any secret they carry before connecting, and closed when the user disconnects, closes the page,
signs out or the session is revoked, or the server shuts down.

#### Scenario: Page closed

- **WHEN** the user closes the browser tab during a WebSocket session
- **THEN** the server closes the connection to the target

#### Scenario: Sign out

- **WHEN** the user signs out in another tab while a WebSocket session is open
- **THEN** the server closes the session and the connection to the target

### Requirement: Realtime limits

A realtime session SHALL end when it reaches the configured maximum duration or message count, with the log saying
which limit ended it; each user SHALL have at most the configured number of open sessions. A WebSocket message or SSE
event larger than 1 MiB SHALL not be buffered: the session ends with the "message too big" reason (close code 1009).

#### Scenario: Duration limit

- **WHEN** the maximum duration is 10 minutes and a session stays open for 10 minutes
- **THEN** the server closes it and the log says the duration limit was reached

#### Scenario: Too many sessions

- **WHEN** the limit is 3 and a user with three open sessions opens a fourth
- **THEN** the fourth is refused naming the limit

#### Scenario: Oversized message

- **WHEN** the target sends a 3 MiB WebSocket message
- **THEN** the session ends with code 1009 and the log says the message was too big

### Requirement: Realtime history and audit

Opening a realtime session SHALL add an entry to the user's history (kind, URL as typed, duration, messages sent and
received, how it ended), without message contents, and SHALL be audited when it opens and when it closes.

#### Scenario: Session ended

- **WHEN** a WebSocket session with 4 messages sent and 6 received ends
- **THEN** the history shows the URL, the duration and 4/6 messages, and the audit holds an open and a close entry
