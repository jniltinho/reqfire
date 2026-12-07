# desktop-app Specification

## Purpose
The native desktop window of Reqfire: the same console the browser shows, opened by starting the program with no
command, served only to the local machine unless its administrator serves it to the local network, asking its owner to
sign in, and sharing its data with the command line.

## Requirements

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
except what belongs to the window alone: choosing the first administrator password, staying signed in on this
computer, and the Network group of Settings.

#### Scenario: Same pages

- **WHEN** a user opens Scenarios, starts a run and follows its live chart in the window
- **THEN** every step looks and behaves as in the browser console of the same version

#### Scenario: Realtime tab

- **WHEN** a user opens a WebSocket session in the API client inside the window
- **THEN** messages are sent and received as in the browser console

#### Scenario: Sign-in page

- **WHEN** the window starts with a chosen administrator password and is not remembered
- **THEN** it shows the sign-in page the browser console shows

### Requirement: Local-only serving

In desktop mode the console SHALL listen only on the loopback interface, on a port chosen at start, unless an
administrator has turned network serving on. It SHALL refuse any request whose `Host` is not the address and port
the connection arrived on. Every protection of the web console (sessions, same-origin checks, authorized targets,
audit) SHALL stay in force. The listen address, public URL and secure-cookie settings of a server configuration
SHALL NOT apply to the window.

#### Scenario: Not reachable from the network

- **WHEN** network serving is off and another machine tries to connect to the workstation's address on the window's
  port
- **THEN** the connection is refused

#### Scenario: Foreign host name

- **WHEN** a request reaches the port with a `Host` header naming another host
- **THEN** it is refused with 403

#### Scenario: Server configuration present

- **WHEN** the window starts with a configuration that sets `addr = "0.0.0.0:8080"`, a `public_url` and
  `secure_cookie`
- **THEN** it still listens on loopback only, a sign-in in the window is kept, and its WebSocket sessions work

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

`reqfire desktop --self-test` SHALL open the window, wait until the console page is loaded and has asked the console
who is signed in, whether it then shows the console, the sign-in page or the first-password page, then close it and
exit 0; it SHALL exit 1 with the reason when that does not happen within 60 seconds. The self-test SHALL NOT start
network serving.

#### Scenario: Healthy

- **WHEN** the self-test runs on a machine where the window works
- **THEN** it exits 0 within 60 seconds and leaves no process behind

#### Scenario: Password already chosen

- **WHEN** the self-test runs on data whose administrator password was chosen and whose window is not remembered
- **THEN** it exits 0 once the sign-in page is loaded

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

### Requirement: Window sign-in

The window SHALL require a sign-in with user name and password, checked as in the web console (same accounts, roles,
attempt limit and audit), except while the first administrator password is pending or the window is remembered.
Signing out in the window SHALL show the sign-in page.

#### Scenario: Start with a chosen password

- **WHEN** the window starts, the administrator password was chosen and the window is not remembered
- **THEN** it shows the sign-in page and no session exists

#### Scenario: Wrong password

- **WHEN** a wrong password is entered in the window
- **THEN** the sign-in is refused and audited as in the web console

#### Scenario: Any account

- **WHEN** an operator signs in in the window
- **THEN** the console opens with the operator's permissions

#### Scenario: Sign out

- **WHEN** the user signs out inside the window
- **THEN** the sign-in page is shown, and the next start of the window shows it again

#### Scenario: No administrator

- **WHEN** the window starts and no administrator account is active
- **THEN** it shows the sign-in page

### Requirement: Administrator password on first start

While the first active administrator's password is still the one generated at first start, the window SHALL show only
a page to choose it (at least 8 characters, typed twice), naming the account. Saving SHALL set the password, delete
the generated-password file, end that account's other sessions and open the console. Only the window SHALL be able
to do this; any other client SHALL get the sign-in page.

#### Scenario: First start

- **WHEN** a user starts the window on a machine with no data yet
- **THEN** the `admin` account is created, the window shows the page to choose the password of `admin`, and after
  one is chosen the Dashboard opens and the data directory has no `admin-password.txt`

#### Scenario: Upgrade from the window without a password

- **WHEN** a person who has only used the window, never the generated password, starts the new version
- **THEN** the window shows the page to choose the password once, and the account, its data and its settings are
  unchanged

#### Scenario: Closed without choosing

- **WHEN** the window is closed on that page without a password being chosen
- **THEN** the next start shows the page again and the generated password in the file still signs in on the web

#### Scenario: Password configured

- **WHEN** the first start has `admin_password` set in the configuration file or the environment
- **THEN** the window shows the sign-in page, not the page to choose a password

#### Scenario: Generated password already replaced

- **WHEN** the generated-password file is still in the data directory but the administrator's password was changed
  since
- **THEN** the window shows the sign-in page

#### Scenario: Browser on the same port

- **WHEN** a browser of the same machine opens the window's address while the first password is pending
- **THEN** it gets the sign-in page and cannot choose the password

#### Scenario: Password too short

- **WHEN** a password of fewer than 8 characters is entered on that page
- **THEN** it is refused naming the minimum and nothing changes

### Requirement: Remembered window

The window's sign-in and first-password pages SHALL offer "Keep me signed in on this computer", ticked by default.
When it is accepted, the window SHALL open signed in as that user, without asking, until 30 days pass without the
window being opened. Signing out in the window, a sign-in without the option, a change of that user's password or
role, or the account being disabled SHALL end it. The option SHALL have no effect on a sign-in through the network
address.

#### Scenario: Remembered

- **WHEN** a user signs in in the window with the option ticked, closes the window and starts it the next day
- **THEN** the console opens signed in as that user, and the sign-in is audited as remembered

#### Scenario: Not remembered

- **WHEN** a user signs in in the window with the option unticked and starts the window again
- **THEN** the sign-in page is shown

#### Scenario: Expired

- **WHEN** a remembered window is started 31 days after it was last opened
- **THEN** the sign-in page is shown

#### Scenario: Password changed

- **WHEN** the remembered user's password is changed, in the console or with the command line, and the window is
  started again
- **THEN** the sign-in page is shown

#### Scenario: Disabled and enabled again

- **WHEN** the remembered user's account is disabled, enabled again, and only then the window is started
- **THEN** the sign-in page is shown

#### Scenario: Sign-in from the network asks for it

- **WHEN** a sign-in through the network address carries the option
- **THEN** the session is opened and the window is not remembered for that user

### Requirement: Start secret

At each start the program SHALL create a secret, usable once and for at most 30 seconds, that tells the console the
window is starting. Presenting it SHALL end any session the window still holds and SHALL sign the window in only
when the first administrator password is pending or the window is remembered. It SHALL be accepted only on the
window's loopback address, SHALL NOT be written to disk, a log or the audit trail, and its use SHALL be audited.

#### Scenario: Secret used twice

- **WHEN** the start secret is presented a second time
- **THEN** it is refused and the attempt is audited as denied

#### Scenario: Secret on the network address

- **WHEN** the start secret is presented through the network address within its 30 seconds
- **THEN** it is refused, no session is opened and the secret stays unused

#### Scenario: Secret alone opens nothing

- **WHEN** the start secret is presented, the administrator password was chosen and the window is not remembered
- **THEN** no session is opened and the sign-in page is shown

#### Scenario: Session left from the last start

- **WHEN** the window starts not remembered while it still holds the session cookie of its last start
- **THEN** that session is ended and the sign-in page is shown

#### Scenario: Secret not cached

- **WHEN** the window presents the start secret
- **THEN** the answer forbids caching and sends no referrer

### Requirement: Network serving

In the desktop window, an administrator SHALL be able to turn on, in Settings, serving the console on the network,
choosing the listening address (one IPv4 address of this computer, or all of them) and the port (1024 to 65535).
While it is on, a browser on the same network SHALL get the same console at that address, signing in with its own
account, and tests started there SHALL run inside the window's process. Turning it off or closing the window SHALL
stop it.

#### Scenario: Turned on

- **WHEN** an administrator turns network serving on with the address `192.168.1.10` and the port 8080
- **THEN** a browser on another machine of that network gets the sign-in page at `http://192.168.1.10:8080`, and an
  operator who signs in there can start a run and follow it

#### Scenario: All addresses

- **WHEN** it is turned on for all addresses of a computer that has two network addresses
- **THEN** the console answers on both, each by its own address

#### Scenario: Turned off

- **WHEN** the administrator turns it off while a browser of the network is using the console
- **THEN** that browser's next request is not answered and its realtime sessions (WebSocket and event stream) and
  other answers still being streamed end within 10 seconds, while the window and its own realtime sessions keep
  working

#### Scenario: Window closed

- **WHEN** the window is closed while network serving is on
- **THEN** the console stops answering on the network address

#### Scenario: Not an administrator

- **WHEN** an operator signed in in the window tries to change network serving
- **THEN** it is refused with 403

#### Scenario: Web server has no such setting

- **WHEN** the console is served by `reqfire serve`
- **THEN** Settings has no Network group and the route that changes network serving does not exist

### Requirement: Network serving needs a chosen password

Network serving SHALL NOT be turned on, nor started when the window starts, while the first administrator password
is pending.

#### Scenario: Password pending

- **WHEN** network serving is asked for while the administrator's password is still the generated one
- **THEN** it is refused, saying the administrator password must be chosen first, and nothing listens on the network

#### Scenario: Stored on, password pending at start

- **WHEN** the window starts with network serving stored as on and the first administrator password pending
- **THEN** the console is not served on the network and the Network group says why

### Requirement: Network address check

On the network address the console SHALL answer only requests whose `Host` is the IP address and port the connection
arrived on, and SHALL refuse there what belongs to the window: the start secret, choosing the first password, opening
links in this computer's browser, and reading or changing network serving. Its health answer SHALL NOT present it as
a desktop window.

#### Scenario: Host name

- **WHEN** a browser of the network opens the console by a host name instead of the IP address
- **THEN** the request is refused with 403

#### Scenario: Address of a router

- **WHEN** a browser reaches the port through a router's port forward and so names the router's address
- **THEN** it is refused with 403

#### Scenario: Window route from the network

- **WHEN** an administrator signed in through the network address asks the console to open a link in the computer's
  browser, or to change network serving
- **THEN** the request is refused and nothing is opened or changed

#### Scenario: WebSocket from the network

- **WHEN** a signed-in browser at the network address opens a WebSocket session in the API client
- **THEN** it is accepted, and the same request with another site's `Origin` is refused

### Requirement: Unencrypted network traffic

The Network group SHALL say, before network serving is turned on and while it is on, that the traffic is not
encrypted, passwords included, and that it is meant for a trusted network. Sessions on the network address SHALL
work over plain HTTP, with an HTTP-only, same-site cookie.

#### Scenario: Warning

- **WHEN** an administrator opens the Network group
- **THEN** it says that anyone on the network can read the traffic, passwords included, that whoever can reach the
  port may try to sign in, and names `reqfire serve` behind HTTPS as the way to serve the console encrypted

#### Scenario: Sign-in over HTTP

- **WHEN** a browser signs in at the network address
- **THEN** its session is kept across requests, by a cookie scripts cannot read and other sites do not receive

### Requirement: Sign-in protection on the network

Sign-ins through the network address SHALL be limited and audited like any other, with the client's address: five
failures a minute for one user name, twenty for one address. The limit SHALL hold when attempts arrive at the same
time. Failed sign-ins from the network SHALL NOT stop a sign-in made on this computer itself.

#### Scenario: Attempts for one user

- **WHEN** machines of the network fail a sign-in as the same user five times within a minute
- **THEN** further attempts for that user from the network are refused with 429 for a minute, and each failure is
  audited with its address

#### Scenario: Attempts from one address

- **WHEN** one machine of the network fails twenty sign-ins within a minute, under different user names
- **THEN** its further attempts are refused with 429 for a minute

#### Scenario: Simultaneous attempts

- **WHEN** fifty wrong passwords for one user arrive from the network at the same moment
- **THEN** at most five are checked and the others are refused with 429

#### Scenario: Owner not locked out

- **WHEN** a machine of the network has just failed five sign-ins as `admin`
- **THEN** `admin` signs in in the window with the right password

### Requirement: Network serving state and errors

The Network group SHALL show whether the console is being served, with each address to open and a way to copy it, or
the reason it is not: the port is in use, the address is not on this computer, the port is not permitted. A failure
SHALL leave the window working and the choice stored, to be tried again. The group SHALL say that this computer's
firewall may have to allow the port.

#### Scenario: Serving

- **WHEN** network serving is on at `192.168.1.10`, port 8080
- **THEN** the group shows `http://192.168.1.10:8080` with a button that copies it

#### Scenario: All addresses listed

- **WHEN** it is on for all addresses
- **THEN** the group lists one address to open for each network address of the computer

#### Scenario: Port in use

- **WHEN** the chosen port is held by another program
- **THEN** the group says the port is in use and that the console is not being served, and the window keeps working

#### Scenario: Address gone at start

- **WHEN** the window starts on another network, where the stored address is not on this computer
- **THEN** the window opens as usual, nothing listens on the network, an administrator is told so after signing in,
  and saving the group again on the first network serves the console

#### Scenario: Served again at start

- **WHEN** the window starts with network serving stored as on and the console is served
- **THEN** an administrator is told after signing in that the console is being served on the network, and where

#### Scenario: Invalid input

- **WHEN** an address that is not an IPv4 address of this computer, or a port outside 1024 to 65535, is entered
- **THEN** it is refused naming the field and nothing is stored

#### Scenario: Firewall note

- **WHEN** network serving is on
- **THEN** the group says that if other computers cannot open the address, the firewall of this computer must allow
  the port

### Requirement: Network choice stored per installation

The network serving choice SHALL be stored with the installation's data, SHALL apply again when the window is next
started, and SHALL be audited when changed. `serve` SHALL NOT read it, and a settings export SHALL NOT contain it.

#### Scenario: Restart

- **WHEN** the window is closed and started again with network serving on
- **THEN** the console is served on the same address and port

#### Scenario: Web server ignores it

- **WHEN** `reqfire serve` runs on a data directory whose window has network serving on
- **THEN** it listens only on its own configured address

#### Scenario: Audited

- **WHEN** an administrator turns network serving on or off
- **THEN** the audit trail names the administrator, the address and the port

#### Scenario: Import from another installation

- **WHEN** a settings export of another installation is imported
- **THEN** network serving keeps the state it had

### Requirement: Theme kept on the account

The theme and look a signed-in user picks SHALL be stored on that user's account and applied wherever the browser
has no choice of its own, so that the desktop window opens in the theme its user picked last. A choice made in a
browser SHALL keep precedence in that browser. The server SHALL only bound the stored value; for an account with no
theme, or one the console does not know, a browser with no choice SHALL show the default theme.

#### Scenario: The window keeps the theme

- **WHEN** a user picks a theme and its flat look in the window, closes it and starts it again
- **THEN** the window opens in that theme and look

#### Scenario: A browser's own choice wins

- **WHEN** a browser where a theme was picked signs in to an account that stores another theme
- **THEN** the browser keeps showing the theme picked in it

#### Scenario: A browser with no choice

- **WHEN** a browser where no theme was ever picked signs in to an account that stores a theme
- **THEN** the console is shown in the account's theme and look

#### Scenario: Unknown or malformed value

- **WHEN** the stored theme names a theme the console does not have, or a value with other characters is sent
- **THEN** a browser with no choice shows the default theme in the first case, and the server refuses the value in the second

#### Scenario: Another account in the same browser

- **WHEN** an account that stores a theme signs out of a browser with no choice and an account with none signs in
- **THEN** the console is shown in the default theme, not in the first account's
