# Spec Delta

## Purpose

The native desktop window of Reqfire: the same console the browser shows, opened by starting the program with no
command, served only to the local machine, signed in for its owner, and sharing its data with the command line.

## ADDED Requirements

### Requirement: Window by default

Starting the program with no command, or with the `desktop` command, SHALL open one native window titled "Reqfire"
that shows the console. With no command, where a window cannot be opened because there is no display session or the
build has no desktop window, the program SHALL print the help and exit 0; the `desktop` command in the same situation
SHALL exit 1 with a message saying why.

#### Scenario: Double-click

- **WHEN** a user starts `reqfire` with no command on a Linux or Windows desktop session
- **THEN** a window opens showing the console's Dashboard, with no terminal needed and no URL to type

#### Scenario: Server without a display

- **WHEN** `reqfire` runs with no command over SSH on a machine with no display session
- **THEN** it prints the help, names `serve` and `desktop`, and exits 0 without trying to open a window

#### Scenario: Explicit command without a display

- **WHEN** `reqfire desktop` runs on a machine with no display session
- **THEN** it exits 1 and says that no display session was found

### Requirement: Same console as the web

The window SHALL show the same console as `serve`: the same pages, navigation, themes, languages, dialogs and API
client, built from the same frontend, with the same behaviour for live charts, streamed answers and WebSocket
sessions. A page or action available in the browser SHALL be available in the window, and the other way round,
except the sign-in page, which the window skips.

#### Scenario: Same pages

- **WHEN** a user opens Scenarios, starts a run and follows its live chart in the window
- **THEN** every step looks and behaves as in the browser console of the same version

#### Scenario: Realtime tab

- **WHEN** a user opens a WebSocket session in the API client inside the window
- **THEN** messages are sent and received as in the browser console

### Requirement: Local-only serving

In desktop mode the console SHALL listen only on the loopback interface, on a port chosen at start, and SHALL refuse
any request whose `Host` is not that loopback address and port. Every protection of the web console (sessions,
same-origin checks, authorized targets, audit) SHALL stay in force. The listen address, public URL and secure-cookie
settings of a server configuration SHALL NOT apply to the window.

#### Scenario: Not reachable from the network

- **WHEN** another machine tries to connect to the workstation's address on the window's port
- **THEN** the connection is refused

#### Scenario: Foreign host name

- **WHEN** a request reaches the port with a `Host` header naming another host
- **THEN** it is refused with 403

#### Scenario: Server configuration present

- **WHEN** the window starts with a configuration that sets `addr = "0.0.0.0:8080"`, a `public_url` and
  `secure_cookie`
- **THEN** it still listens on loopback only, is signed in, and its WebSocket sessions work

### Requirement: Automatic sign-in of the window

The window SHALL be signed in as the first active administrator without asking for a password, by means of a secret
created for that start, usable once, valid for at most 30 seconds and accepted only in desktop mode. The program
SHALL NOT write the secret to disk, a log or the audit trail. The sign-in SHALL be audited. Any other client of the
port SHALL have to sign in with a password or an API token.

#### Scenario: First start

- **WHEN** a user starts the window on a machine with no data yet
- **THEN** the `admin` account is created, the window opens on the Dashboard signed in as `admin`, and the generated
  password is in the data directory's `admin-password.txt`

#### Scenario: Browser on the same port

- **WHEN** a browser of the same machine opens the window's address
- **THEN** it gets the sign-in page and no session

#### Scenario: Secret used twice

- **WHEN** the start secret is presented a second time
- **THEN** it is refused and the attempt is audited as denied

#### Scenario: No administrator

- **WHEN** the window starts and no administrator account is active
- **THEN** it shows the sign-in page

#### Scenario: Secret not cached

- **WHEN** the window presents the start secret
- **THEN** the answer forbids caching and sends no referrer

#### Scenario: Sign out

- **WHEN** the user signs out inside the window
- **THEN** the sign-in page is shown, and the next start of the window signs in again

### Requirement: Runs inside the window's process

In desktop mode runs SHALL execute inside the program, as in `serve`, with no other process or service, under the
same limits. Closing the window while a run is queued or running SHALL ask for confirmation; on confirmation the running
runs SHALL be stopped and the queued ones cancelled, all recorded as cancelled with what was measured, before the
program exits, so that no test starts by itself the next time the window opens.

#### Scenario: Run from the window

- **WHEN** a user starts a run in the window
- **THEN** it executes and its results are stored with no other program running

#### Scenario: Close during a run

- **WHEN** the user closes the window while a run is running
- **THEN** a confirmation says a test is running; cancelling keeps the window open, confirming stops the run and
  records it as cancelled

#### Scenario: Close with queued runs

- **WHEN** the user confirms closing the window with one run running and one queued
- **THEN** both are recorded as cancelled and neither starts when the window is opened again

### Requirement: Single instance

A second start of the window for the same data directory SHALL bring the running window to the front and exit,
instead of opening a second one. Windows of different data directories SHALL run side by side without signing each
other out.

#### Scenario: Started twice

- **WHEN** the user starts `reqfire` again while its window is open
- **THEN** the open window is focused and no second window or second server is started

#### Scenario: Two data directories

- **WHEN** a second window is started with `REQFIRE_DATA_DIR` pointing elsewhere while the first is open
- **THEN** both windows stay signed in, each showing its own data

### Requirement: Files and links

Inside the window, every export of the console (PDF, CSV, JSON, JUnit) SHALL be saved to a place the user chooses or
to the user's downloads folder, every file import SHALL open the system's file chooser, and a link to another site
SHALL open in the system's browser, never inside the window.

#### Scenario: Download a report

- **WHEN** the user downloads the PDF of a run in the window
- **THEN** the file is saved where the user chose (or in the downloads folder) and can be opened

#### Scenario: Import a file

- **WHEN** the user chooses a file in Import requests
- **THEN** the system's file chooser opens and the chosen file is imported

#### Scenario: External link

- **WHEN** the user follows a link to another site
- **THEN** it opens in the system's browser and the window stays on the console

### Requirement: Missing window runtime

When the libraries or the runtime the window needs are missing, the program SHALL say which ones and how to install
them, exit 1, and SHALL NOT affect any other command.

#### Scenario: Linux without WebKitGTK

- **WHEN** `reqfire desktop` runs on a Linux desktop without GTK 4 or WebKitGTK 6.0
- **THEN** it exits 1 naming the missing libraries and the packages to install for Debian/Ubuntu and Fedora

#### Scenario: Other commands unaffected

- **WHEN** `reqfire serve` or `reqfire run` runs on a machine without those libraries
- **THEN** it works as before

### Requirement: Window self-test

`reqfire desktop --self-test` SHALL open the window, wait until the console is loaded and signed in, then close it
and exit 0; it SHALL exit 1 with the reason when that does not happen within 60 seconds.

#### Scenario: Healthy

- **WHEN** the self-test runs on a machine where the window works
- **THEN** it exits 0 within 60 seconds and leaves no process behind

#### Scenario: Window cannot load

- **WHEN** the console does not load in the window
- **THEN** the self-test exits 1 and prints what it was waiting for

### Requirement: Supported desktop platforms

The desktop window SHALL be available on Linux amd64 (GTK 4 and WebKitGTK 6.0 present) and on Windows 11 amd64. On
every other platform the program SHALL still provide the web console and the command line.

#### Scenario: Linux amd64

- **WHEN** the release binary runs with no command on Ubuntu 24.04 with a desktop session
- **THEN** the window opens

#### Scenario: Windows 11

- **WHEN** `reqfire.exe` is double-clicked on Windows 11
- **THEN** the window opens

#### Scenario: Platform without the window

- **WHEN** the program is built for a platform with no desktop window
- **THEN** `serve` and the CLI work, and `desktop` exits 1 saying this build has no desktop window
