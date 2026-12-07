# access-control Specification

## Purpose
Decides who may use the console and the HTTP API, which hosts may receive generated load, and records every action,
because the tool can put real load on real systems and holds their credentials.

## Requirements

### Requirement: Local accounts and sessions

Every route except sign-in and the health check SHALL require a session (HTTP-only, same-site cookie) or an API token;
passwords SHALL be stored as salted hashes and the first start SHALL create an `admin` account with a generated
password written to a 0600 file in the data directory.

#### Scenario: First start

- **WHEN** the application starts with an empty database
- **THEN** an `admin` account exists and its password is in `<data>/admin-password.txt`, not in the log

#### Scenario: Wrong password

- **WHEN** a sign-in fails five times within a minute from one address
- **THEN** further attempts are refused with 429 for a minute

### Requirement: Roles

The system SHALL have the roles administrator (everything), operator (scenarios, plans, runs, probes, reports, and
sending API client requests, running collections, opening realtime sessions and editing collections and environments)
and viewer (read results and download reports, browse API client collections and environments without secret values,
and their own API client history), enforced on every API route.

#### Scenario: Viewer starts a run

- **WHEN** a viewer calls the start-run route
- **THEN** the request is refused with 403 and audited as denied

#### Scenario: Viewer sends an API client request

- **WHEN** a viewer calls the API client send route
- **THEN** the request is refused with 403 and audited as denied

### Requirement: API tokens

Users SHALL create personal API tokens with a name and an optional expiry, shown once, stored hashed, used as a
bearer token with the creator's role, and revocable.

#### Scenario: Revoked token

- **WHEN** a revoked token is used
- **THEN** the API answers 401

### Requirement: Authorized targets

The system SHALL only send load, probes, API client requests and API client realtime connections to hosts in the
authorized targets list; an administrator adds a host by confirming they are authorized to test it, and that
confirmation is audited.

#### Scenario: Unlisted host

- **WHEN** an operator starts a run against a host not in the list
- **THEN** the run is refused naming the host and asking an administrator to authorize it

#### Scenario: CLI local mode

- **WHEN** the CLI in local mode targets a host not in the list
- **THEN** it refuses unless `--authorize-host` is given, which adds the host and audits the OS user

#### Scenario: API client to an unlisted host

- **WHEN** an operator sends an API client request or opens a WebSocket to a host not in the list
- **THEN** nothing is sent, the console names the host and asks an administrator to authorize it

#### Scenario: Redirect to another host

- **WHEN** an API client request follows a redirect to any other host, listed or not
- **THEN** the redirect is not followed and the response says which host was refused, as for runs and probes

### Requirement: Audit log

The system SHALL record sign-ins, failed sign-ins, every state-changing request, run start/cancel, report downloads,
target authorizations and refused requests, with time, user, role, client address, action, object and result,
viewable and exportable as CSV by administrators.

#### Scenario: Run started from the API

- **WHEN** a run is started with an API token
- **THEN** the audit entry names the user, the token name and the run

### Requirement: Request protection

State-changing requests from the browser SHALL require a same-origin `Origin` and an `X-Requested-With` header, and
the console SHALL send security headers (CSP without external sources, no framing).

#### Scenario: Foreign origin

- **WHEN** a POST arrives with a session cookie and a foreign `Origin`
- **THEN** it is refused with 403

### Requirement: API client destinations

API client requests and realtime connections SHALL use only the schemes `http`, `https`, `ws` and `wss`, SHALL connect
directly (no proxy from the environment), SHALL not let a `Host` header differ from the URL's host, and SHALL check the
address actually dialled: loopback, link-local (cloud metadata included), unspecified and multicast addresses SHALL be
refused unless that exact address is itself an authorized target.

#### Scenario: Name resolving to metadata

- **WHEN** the authorized host `api.example.org` resolves to `169.254.169.254`
- **THEN** nothing is sent and the response says the address is not allowed

#### Scenario: Host header override

- **WHEN** a request to `api.example.org` sets the header `Host: internal.local`
- **THEN** the request is refused naming the header

### Requirement: WebSocket upgrade protection

The console's WebSocket route SHALL accept an upgrade only with a valid browser session and an `Origin` exactly equal
(scheme, host and port) to the console's origin: the configured public URL, or else the scheme and host the server
was reached by. A missing, `null` or different `Origin` SHALL be refused and audited; `X-Requested-With` is not required
on this route because browsers cannot send it on an upgrade.

#### Scenario: Foreign page

- **WHEN** a page on another origin opens a WebSocket to the console's route with the user's cookie
- **THEN** the upgrade is refused with 403 and audited as denied

#### Scenario: Missing Origin

- **WHEN** an upgrade arrives with a session cookie and no `Origin`
- **THEN** it is refused with 403
