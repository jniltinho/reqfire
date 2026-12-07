# Spec Delta

## MODIFIED Requirements

### Requirement: Commands

The binary SHALL provide the commands `desktop`, `serve`, `run`, `probe`, `http`, `scenario` (list, import,
export), `plan` (list, import, export, validate, run), `collection` (list, run, import, export), `report`, `runs`
(list, show, cancel), `user`, `token`, `healthcheck` and `version`, each with `--help`. With no command the binary
SHALL open the desktop window, or print the help where no window can be opened. There SHALL be no `worker` command:
`serve` executes the runs itself.

#### Scenario: Help

- **WHEN** a user runs `reqfire --help`
- **THEN** every command is listed with a one-line description

#### Scenario: No command on a desktop

- **WHEN** a user runs `reqfire` with no command on a desktop session
- **THEN** the desktop window opens

#### Scenario: No command without a window

- **WHEN** a user runs `reqfire` with no command where no window can be opened
- **THEN** the help is printed and the exit code is 0

#### Scenario: Worker command of an earlier version

- **WHEN** a user runs `reqfire worker`
- **THEN** it exits 1 saying the command is unknown

## ADDED Requirements

### Requirement: Retired Redis settings

The keys `redis_addr` and `redis_password` of the configuration file and the variables `REQFIRE_REDIS_ADDR` and
`REQFIRE_REDIS_PASSWORD` SHALL be accepted and ignored by every command, and `serve` SHALL log one warning naming
those that are set. No command SHALL connect to Redis.

#### Scenario: Configuration file from an earlier version

- **WHEN** `reqfire serve` starts with a configuration file that sets `redis_addr`
- **THEN** it starts, executes runs in-process and logs once that `redis_addr` is no longer used

#### Scenario: Environment of an earlier container

- **WHEN** the container is started with `REQFIRE_REDIS_ADDR=127.0.0.1:6379` and no Redis running
- **THEN** the console starts, the health check passes and a run executes

### Requirement: Data directory by default

Every command SHALL use the same data directory, chosen in this order: the configured one (`data_dir` in the
configuration file or `REQFIRE_DATA_DIR`); else `./data` when that folder exists; else the user's application-data
folder (`$XDG_DATA_HOME/reqfire` or `~/.local/share/reqfire` on Linux, `%LocalAppData%\reqfire` on Windows,
`~/Library/Application Support/reqfire` on macOS). `reqfire version --paths` SHALL print the directory in use.

#### Scenario: Window and command line together

- **WHEN** a user creates a scenario in the desktop window and then runs `reqfire scenario list` in a terminal, with
  nothing configured
- **THEN** the scenario is listed

#### Scenario: Existing installation

- **WHEN** a command runs in a folder that has `./data` from an earlier version
- **THEN** it keeps using `./data`

#### Scenario: Configured directory

- **WHEN** `REQFIRE_DATA_DIR` is set
- **THEN** that directory is used whatever else exists
