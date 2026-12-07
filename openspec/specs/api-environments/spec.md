# api-environments Specification

## Purpose
Holds the named sets of variables that the API client's requests use, so one request works against several
environments (local, staging, production) and requests can pass values to each other.

## Requirements

### Requirement: Environments

The system SHALL keep one global environment and any number of named shared environments, each a list of variables
with a name, a value and an optional description. Environments SHALL be able to be created, renamed, duplicated and
deleted by operators and administrators; the global environment SHALL not be deletable.

#### Scenario: Two environments

- **WHEN** the environments `staging` and `production` both define `base_url`
- **THEN** a request to `{{base_url}}/orders` goes to the URL of whichever is active

#### Scenario: Delete the global environment

- **WHEN** an administrator tries to delete the global environment
- **THEN** the deletion is refused

### Requirement: Active environment

Each request tab SHALL have one active environment (or none), chosen from a selector on the page; a variable SHALL be
resolved from the active environment first, then from the global environment.

#### Scenario: Global fallback

- **WHEN** `api_key` exists only in the global environment and `staging` is active
- **THEN** `{{api_key}}` resolves to the global value

### Requirement: Variable resolution

`{{name}}` placeholders in the URL, parameters, headers, authorization fields and body SHALL be replaced by the
variable's value when the request is prepared, the built-in placeholders keeping their meaning and their names being
refused as variable names. An unmatched placeholder SHALL be highlighted and listed before sending; in the URL's scheme
or host it SHALL block the send, elsewhere it is sent as typed.

#### Scenario: Unknown variable in the path

- **WHEN** the URL path holds `{{tenant}}` and no environment defines it
- **THEN** the placeholder is highlighted, the user is told `tenant` is not defined and the request can be sent with `{{tenant}}` as typed

#### Scenario: Unknown variable in the host

- **WHEN** the URL is `https://{{host}}/health` and `host` is not defined
- **THEN** the request is not sent and the user is told `host` is not defined

#### Scenario: Built-in and user variable

- **WHEN** the body holds `{"id":"{{uuid}}","user":"{{user}}"}` and `user` is `ana`
- **THEN** the body sent holds a fresh UUID and `ana`

#### Scenario: Reserved name

- **WHEN** a user saves a variable named `uuid`
- **THEN** it is refused because `uuid` is a built-in placeholder

### Requirement: Secret variables

A variable SHALL be able to be marked secret: its value is stored encrypted, never returned by the API after saving,
never stored in the history or exported, shown as "stored" and always replaced by a placeholder in code snippets and
previews.

#### Scenario: Read back

- **WHEN** a user opens an environment with the secret variable `password`
- **THEN** the value field shows "stored" and requests using `{{password}}` send the real value

### Requirement: Secrets bound to hosts

Every secret variable, and every stored credential of a collection, folder or request, SHALL hold the list of hosts it
may be sent to (by default the host of the URL it was saved with, or of `base_url` for an environment). A request that
would carry a secret to any other host SHALL be refused naming the secret and the host, even when that host is
authorized.

#### Scenario: Secret to another authorized host

- **WHEN** `token` may go to `api.example.org` and an operator sends `{{token}}` in a header to the authorized host `other.example.org`
- **THEN** nothing is sent and the console says `token` may not be sent to `other.example.org`

#### Scenario: Allowed host

- **WHEN** the same request goes to `api.example.org`
- **THEN** it is sent with the token

### Requirement: Captured values

A value written by a capture SHALL be saved into the active environment's variable; a variable created by a capture
SHALL be secret unless the capture is marked not secret, and SHALL be bound to the host of the request that captured
it. An existing variable SHALL keep its secret mark and hosts. Captured values SHALL be visible to the other users of
that shared environment as any other variable.

#### Scenario: New variable from a capture

- **WHEN** a capture writes the login token into `token`, which does not exist yet
- **THEN** `token` is created secret, stored encrypted, bound to the login request's host and shown as "stored"

#### Scenario: Not secret capture

- **WHEN** a capture marked not secret writes `order_id`
- **THEN** `order_id` is created as a plain variable and its value is visible

### Requirement: Environment import and export

An environment SHALL be exportable as JSON and as a Postman environment file without secret values, and the system
SHALL import Postman and Hoppscotch environment files.

#### Scenario: Postman environment

- **WHEN** a Postman environment file with five variables, one of type secret, is imported
- **THEN** an environment with the five variables is created and that one is marked secret
