# packaging Specification

## Purpose
Delivers the tool as one binary for Linux and Windows and as an all-in-one Docker image with a ready-to-run bundle,
built with nothing but Docker on the build machine.

## Requirements

### Requirement: Single binary

The application SHALL be one statically linked binary (no CGO) that contains the console, the API, the CLI, the
worker, the report generator and the migrations.

#### Scenario: Copy and run

- **WHEN** the Linux binary is copied to a clean machine and `reqfire serve` is run
- **THEN** the console is served with no other file than its data directory

### Requirement: Release archives built in Docker

`make dist` SHALL build, inside Docker only, `reqfire_<version>_linux_amd64.tar.gz`,
`reqfire_<version>_windows_amd64.zip` (with `reqfire.exe`), each with the README and the example
configuration, plus `checksums.txt`, into `dist/`.

#### Scenario: Host without Go or Node

- **WHEN** `make dist` runs on a machine that has only Docker and make
- **THEN** both archives and the checksums appear in `dist/`

#### Scenario: Version embedded

- **WHEN** `reqfire version` runs from an archive built with `VERSION=v0.1.0`
- **THEN** it prints `v0.1.0`

### Requirement: Windows support

The Windows binary SHALL run every CLI command and `serve` with in-process execution, storing data in the configured
data directory, with no Redis required.

#### Scenario: Windows console

- **WHEN** `reqfire.exe serve` runs on Windows
- **THEN** the console works and runs execute in-process

### Requirement: All-in-one image

The Docker image SHALL run the web console, the worker and Redis (bound to loopback, persisted in the data volume)
under a process supervisor, as an unprivileged user, with one volume `/data`, a health check and the CLI usable via
`docker exec`.

#### Scenario: One container

- **WHEN** `docker compose up -d` is run with the provided compose file
- **THEN** one container serves the console on the published port and runs queued tests

#### Scenario: CLI in the container

- **WHEN** a user runs `docker exec reqfire reqfire runs list`
- **THEN** the runs of the container's database are listed

### Requirement: Docker bundle

`make bundle` SHALL produce `dist/reqfire-docker-<version>.tar.gz` containing the saved image, a
`docker-compose.yaml`, an `.env.example`, an `install.sh` that loads the image and starts it, and install instructions
in English and Portuguese, and a `data/` directory with a seeded SQLite database and its key.

#### Scenario: Install on another server

- **WHEN** the bundle is extracted on a host with Docker and `./install.sh` is run
- **THEN** the image is loaded, the container starts and the first administrator password is shown

#### Scenario: Bundle content check

- **WHEN** the bundle is built
- **THEN** a check fails the build if any raw file from `base/` or any cookie export is inside; secrets exist only encrypted in the seeded database

### Requirement: Seeded bundle database

`make bundle` SHALL build the bundle's database from `base/` at bundle time: one scenario per request,
the log connections built from the cookie exports, the endpoint and log hosts as
authorized targets and the `seed` plan, with every secret encrypted by the bundle's own key; the image itself SHALL
contain none of it.

#### Scenario: Install with data

- **WHEN** the bundle is installed and the console opened
- **THEN** the scenarios, the log connection and the `seed` plan are already registered

#### Scenario: No base folder

- **WHEN** `make bundle` runs without `base/`
- **THEN** the bundle is built with an empty database and a warning

### Requirement: Local-only repository

The repository SHALL have no remote and no CI workflow, and `base/`, data, keys, configuration with secrets and build
output SHALL be excluded by `.gitignore` and `.dockerignore`.

#### Scenario: Build context

- **WHEN** an image is built
- **THEN** the Docker build context does not include `base/`

### Requirement: Documentation in the image

The Docker image SHALL contain the user guides and diagrams (pt-BR and en), including the new-API onboarding diagram,
under `/usr/share/doc/reqfire`.

#### Scenario: Read the onboarding diagram

- **WHEN** a user lists `/usr/share/doc/reqfire/diagrams` in the container
- **THEN** `api-onboarding.pt-BR.png` and `api-onboarding.en.png` are there
