# packaging Specification

## Purpose
Delivers the tool as one binary for Linux and Windows and as an all-in-one Docker image with a ready-to-run bundle,
built with nothing but Docker on the build machine.

## Requirements

### Requirement: Single binary

The application SHALL be one binary built without CGO that contains the console, the API, the CLI, the load engine,
the report generator, the migrations and, on the platforms that have it, the desktop window. The window's system
libraries SHALL be loaded at run time and only be required to open the window. A binary without the window SHALL be
statically linked; the Linux binary with the window SHALL need only the system's C library (glibc) besides. The
binary SHALL need no other service to execute runs.

#### Scenario: Copy and run

- **WHEN** the Linux binary is copied to a clean machine and `reqfire serve` is run
- **THEN** the console is served with no other file than its data directory

#### Scenario: Server without window libraries

- **WHEN** the Linux release binary runs `serve`, `run` or `version` on a machine without GTK or WebKitGTK
- **THEN** each command works and prints no warning about the window

### Requirement: Release archives built in Docker

`make dist` SHALL build, inside Docker only, `reqfire_<version>_linux_amd64.tar.gz`,
`reqfire_<version>_linux_arm64.tar.gz`, `reqfire_<version>_windows_amd64.zip` (with `reqfire.exe`) and
`reqfire-<version>-x86_64.AppImage`, plus `checksums.txt`, into `dist/`. Each archive SHALL carry the README; the
Linux amd64 archive SHALL also carry the desktop entry and the icon, and the Windows executable SHALL carry the icon.
The AppImage SHALL carry the binary, its desktop entry and its icon, and use the system's GTK 4 and WebKitGTK 6.0.

#### Scenario: Host without Go or Node

- **WHEN** `make dist` runs on a machine that has only Docker and make
- **THEN** the archives, the AppImage and the checksums appear in `dist/`

#### Scenario: Version embedded

- **WHEN** `reqfire version` runs from an archive built with `VERSION=v0.1.0`
- **THEN** it prints `v0.1.0`

#### Scenario: AppImage

- **WHEN** the AppImage is made executable and double-clicked on Ubuntu 24.04
- **THEN** the desktop window opens, and running it with `serve` or any other command behaves as the binary does

### Requirement: Windows support

The Windows binary SHALL run every CLI command and `serve` with in-process execution, storing data in the data
directory. Started from Explorer with no command it SHALL open the desktop window without
leaving a console window open; started from a terminal, every command SHALL print to that terminal and return its
exit code to it as before.

#### Scenario: Windows console

- **WHEN** `reqfire.exe serve` runs on Windows
- **THEN** the console works and runs execute in-process

#### Scenario: Double-click

- **WHEN** `reqfire.exe` is double-clicked on Windows 11
- **THEN** the desktop window opens and no console window stays open

#### Scenario: Exit code in PowerShell

- **WHEN** `.\reqfire.exe run --scenario x --slo-p95 1ms` fails its criteria in PowerShell
- **THEN** the results are printed in that terminal and `$LASTEXITCODE` is 2

### Requirement: All-in-one image

The Docker image SHALL run `reqfire serve` as its only process, which serves the web console and executes the runs,
as an unprivileged user, with one volume `/data`, a health check and the CLI usable via `docker exec`. The image SHALL
contain neither Redis nor a process supervisor.

#### Scenario: One container

- **WHEN** `docker compose up -d` is run with the provided compose file
- **THEN** one container serves the console on the published port and runs queued tests

#### Scenario: CLI in the container

- **WHEN** a user runs `docker exec reqfire reqfire runs list`
- **THEN** the runs of the container's database are listed

#### Scenario: One process

- **WHEN** the processes of the running container are listed
- **THEN** `reqfire serve` is the only one

#### Scenario: Container stopped during a run

- **WHEN** `docker stop` is issued while a run is running
- **THEN** the run is stopped and recorded with its partial results before the container exits

#### Scenario: Upgrade from an image with Redis

- **WHEN** the new image starts on a `/data` volume of an earlier version that holds two queued runs
- **THEN** the console starts, both runs execute in order, and nothing reads `/data/redis`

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

`base/`, data, keys, configuration with secrets and build output SHALL be excluded by `.gitignore` and
`.dockerignore`, so they are never committed, pushed or sent to an image build.

#### Scenario: Build context

- **WHEN** an image is built
- **THEN** the Docker build context does not include `base/`

### Requirement: Documentation in the image

The Docker image SHALL contain the user guides and diagrams (pt-BR and en), including the new-API onboarding diagram,
under `/usr/share/doc/reqfire`.

#### Scenario: Read the onboarding diagram

- **WHEN** a user lists `/usr/share/doc/reqfire/diagrams` in the container
- **THEN** `api-onboarding.pt-BR.png` and `api-onboarding.en.png` are there

### Requirement: Build without the desktop window

A build without the `desktop` tag (a plain `go build`, `go install` or `go test`) SHALL produce a statically linked
binary with every command except the window, with no window dependency compiled in and no C toolchain or GTK
development package needed. The release builds for Linux amd64 and Windows SHALL add the tag; the container image
and Linux arm64 SHALL NOT; on a platform the window toolkit does not support the tag SHALL change nothing.

#### Scenario: Container image

- **WHEN** the image runs `reqfire desktop`
- **THEN** it exits 1 saying this build has no desktop window, and `serve` works as before

#### Scenario: Unsupported platform

- **WHEN** the program is built for FreeBSD, with or without the `desktop` tag
- **THEN** the build succeeds and provides `serve` and the CLI

#### Scenario: Plain build

- **WHEN** `go build .` runs on a machine with no GTK development package
- **THEN** it succeeds and the binary is not a dynamic executable
