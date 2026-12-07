# request-timing Specification

## Purpose
Measures a single request on demand and returns where its time went (DNS, connect, TLS, server, transfer), as a
quick check before or between load tests, available through the HTTP API, the CLI and the console.

## Requirements

### Requirement: Timing probe

The system SHALL send one request (a saved scenario or an ad-hoc method, URL, headers and body) and return the DNS,
TCP connect, TLS handshake, time to first byte, content transfer and total times, the status, the response headers,
the response size, the remote address and the negotiated protocol and TLS version.

#### Scenario: Probe a scenario

- **WHEN** a user probes a saved scenario
- **THEN** the result shows each timing phase in milliseconds and the status

#### Scenario: Unreachable host

- **WHEN** the host does not resolve
- **THEN** the result reports the DNS error and the time spent until the failure

### Requirement: Repeated probe

The probe SHALL accept a repetition count up to 50, run the requests one after another, and return each result plus
the minimum, mean and maximum of every phase. Every result SHALL carry its own TLS version, response headers and body
preview, including the results that reused the first connection.

#### Scenario: Ten repetitions

- **WHEN** a probe runs with 10 repetitions
- **THEN** ten results are returned with the per-phase min/mean/max, the first one marked as a cold connection

#### Scenario: Reused connection

- **WHEN** the second repetition of an HTTPS probe reuses the first connection
- **THEN** its result still shows the TLS version, the response headers and the body preview

### Requirement: Response preview

The probe SHALL return the first 64 KiB of the response body and indicate when it was truncated.

#### Scenario: Large response

- **WHEN** the response body is 1 MiB
- **THEN** the preview holds 64 KiB and is flagged as truncated

### Requirement: Probe through the HTTP API

The HTTP API SHALL expose the probe so that external tools can measure an endpoint's times with an API token. With
`stream=1` the answer SHALL be NDJSON: a `start` event with the repetition count, a `result` event as soon as each
repetition ends, then a `done` event with the summary (or an `error` event). A probe that is refused (invalid input,
unauthorized host) SHALL be answered as a normal problem response before the stream opens.

#### Scenario: API call

- **WHEN** a client posts a probe request with a valid API token
- **THEN** it receives the timing breakdown as JSON

#### Scenario: Streamed probe

- **WHEN** a client posts a probe of 3 repetitions with `stream=1`
- **THEN** it reads the events start, result, result, result and done, each on its own line, as they happen

#### Scenario: Refused host while streaming

- **WHEN** a client asks a streamed probe to a host that is not authorized
- **THEN** it receives a 403 problem response and no stream

### Requirement: Cancel a probe

Closing a streamed probe request SHALL stop the probe: the request in flight is cut and left out, no further request
is sent, the finished repetitions form the result marked as cancelled, and the audit entry records "cancelled after N
of M".

#### Scenario: Cancel midway

- **WHEN** the client closes a streamed probe of 8 repetitions after 6 have finished
- **THEN** the target receives no further request and the audit entry says "cancelled after 6 of 8"

### Requirement: TLS connection details

For an HTTPS request the probe SHALL report the negotiated connection (TLS version, cipher suite, key exchange, ALPN
protocol, server name, whether the session was resumed) and the server certificate (subject, issuer, validity dates,
public key type and size, signature algorithm, alternative names, number of certificates in the chain). Session keys
SHALL never be reported.

#### Scenario: HTTPS probe

- **WHEN** a user probes an HTTPS endpoint
- **THEN** each result shows the cipher suite, the key exchange and the certificate's issuer and expiry

#### Scenario: Plain HTTP

- **WHEN** a user probes an HTTP endpoint
- **THEN** the result has no TLS details
