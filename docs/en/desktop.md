# Reqfire on the desktop

Reqfire opens its console in a window of its own, like a desktop app: no server to set up and no address to
type. It is the same program and the same console as `reqfire serve` gives a browser.

![The Reqfire window](../img/en/desktop.png)

## 1. Start

Download the file of your system from the [latest release](https://github.com/jniltinho/reqfire/releases/latest)
and start it **with no command**:

| System | File | Start |
|---|---|---|
| Linux x86-64 | `reqfire-<version>-x86_64.AppImage` | `chmod +x reqfire-*.AppImage`, then double-click it or run `./reqfire-*.AppImage` |
| Linux x86-64 | `reqfire_<version>_linux_amd64.tar.gz` | extract, then `./reqfire` |
| Windows 10/11 (64-bit) | `reqfire_<version>_windows_amd64.zip` | extract, then double-click `reqfire.exe` |

`reqfire desktop` does the same and, when the window cannot open, says why. Every other command (`serve`, `run`,
`probe`, `http`…) works as before and opens no window.

## 2. What the window is

- **The same console.** Every page, theme and language of the web console; nothing is different or missing.
- **Yours only, until you share it.** The console is served to this machine alone (`127.0.0.1`, on a port chosen at
  each start). Nobody else on the network reaches it unless you turn on *Serving on the network* (section 4).
- **Tests run inside the window.** Closing it while a test is running or waiting asks first; if you confirm, the
  test is cancelled and what was measured so far is kept.
- **One window per data folder.** Starting Reqfire again brings the open window to the front.
- **Files.** Exports (PDF, CSV, JSON, JUnit) are saved in your downloads folder, and a notice names the file.
  Links to other sites open in your browser.

## 3. Signing in

The window asks who you are, as the web console does.

- **First start.** The window opens on *Choose the administrator password*: type the password of the `admin`
  account twice (at least 8 characters) and you are in. The password generated at installation, kept in
  `admin-password.txt` in the data folder, stops working and the file is removed. A data folder of an earlier
  version, whose window opened without asking, shows this page once.
- **After that** the window opens on the sign-in page, for any user of the console.
- **Keep me signed in on this computer** (ticked by default) opens the window already signed in for 30 days,
  counted again at each start. It ends when you sign out, when your password or role changes, or when the account
  is disabled. Untick it on a computer other people use.
- When the administrator password was set before the first start (`REQFIRE_ADMIN_PASSWORD`, or `admin_password`
  in the configuration file) there is nothing to choose: the window opens on the sign-in page.
- **Forgot the password?** Close the window and run `reqfire user reset-password admin` in a terminal: it prints
  a new one.

## 4. Serving on the network

Other people on the same network can use the console from their browsers, with no server to set up:

1. As an administrator, open **Settings → Network** in the window (the tab exists only there).
2. Tick **Serve this console on the local network**, choose the address of this computer (one address, or all of
   them) and the port (8080 is suggested; 1024 to 65535), and save.
3. Give people the address shown, such as `http://192.168.1.10:8080`, and create their accounts in **Users**:
   each person signs in with an account and a role of their own.

What to know:

- **It is not encrypted**, passwords included. Use it on a network you trust: whoever reaches the port can try to
  sign in (wrong attempts are limited and audited). For anything else use `reqfire serve` behind HTTPS.
- **It stops with the window** and comes back on at the next start: a notice says where the console is being
  served, or why it is not (the port is in use, the address is no longer on this computer).
- **One address or all.** One address serves the network that address belongs to. *All addresses* goes with the
  computer to every network it joins, a café or a hotel included.
- **Open it by the address shown**, not by the name of the computer: other names are refused.
- **Firewall.** When another computer cannot open the address, allow the port on this one:

  ```bash
  sudo ufw allow 8080/tcp                    # Ubuntu, Debian (ufw)
  sudo firewall-cmd --add-port=8080/tcp      # Fedora, openSUSE (firewalld); add --permanent to keep it
  ```

  On Windows, the first time, the system asks whether Reqfire may be reached from the network: allow it for
  **private networks**.

## 5. Where the data is

The window, the command line and `serve` use the same data folder, so a test started in the window shows up in
`reqfire runs list` in a terminal, and the other way round.

```bash
reqfire version --paths      # prints the data folder and the database in use
```

| Rule, in this order | Folder |
|---|---|
| `REQFIRE_DATA_DIR`, or `data_dir` in the configuration file | the one given |
| a `data` folder exists where Reqfire is started | `./data` |
| otherwise, Linux | `~/.local/share/reqfire` (`$XDG_DATA_HOME/reqfire`) |
| otherwise, Windows | `%LocalAppData%\reqfire` |

Back up `reqfire.db` together with `reqfire.key`: without the key the stored secrets cannot be read.

## 6. Linux

The window uses the system's GTK 4 and WebKitGTK 6.0, which most desktops of 2024 and later already have. If they
are missing, Reqfire says so and names the packages:

```bash
sudo apt install libgtk-4-1 libwebkitgtk-6.0-4      # Debian 13, Ubuntu 24.04 and later
sudo dnf install gtk4 webkitgtk6.0                   # Fedora
```

- The **AppImage** is one file to download and start; it uses the same system libraries. Where FUSE is not
  available (some containers), run it with `--appimage-extract-and-run`.
- The **tar.gz** also holds `reqfire.desktop` and `reqfire.png`, for the applications menu: put `reqfire` in your
  `PATH`, then copy the first to `~/.local/share/applications/` and the second to
  `~/.local/share/icons/hicolor/256x256/apps/`.
- The window carries the Reqfire icon by itself on X11 and on KDE Plasma 6.3 or newer (with GTK 4.18 or newer).
  Elsewhere on Wayland (GNOME, an older Plasma) the desktop takes the icon from the installed `reqfire.desktop`:
  copy the two files above.
- The Linux x86-64 binary needs glibc (any mainstream distribution). On Alpine, or on a server with no desktop at
  all, nothing changes for `serve` and the command line; for a container use the image.
- Linux arm64 has no window yet: use `reqfire serve` and a browser.

## 7. Windows

Windows 11 already has what the window needs (WebView2). On an old Windows 10 without it, Reqfire shows a message
with the address to install it from.

- `reqfire.exe` is also the command-line program, so a double-click may show a console window for an instant
  before the Reqfire window appears.
- An export opens the window's **Downloads** panel, and a file of the same name gets a number
  (`orders (1).json`); on Linux the newer file replaces the older one.
- The executable is not digitally signed: if Windows shows "Windows protected your PC" (SmartScreen), click
  **More info → Run anyway**.
- To run it as a server for other machines, or at startup: [windows.md](windows.md).

## 8. When to use `serve` instead

| You want | Use |
|---|---|
| a console for the team that is always on, encrypted, or reached from outside the local network | `reqfire serve` behind HTTPS, or the Docker image |
| a machine with no screen (a server, CI) | `reqfire serve`, or the command line alone |
| macOS, FreeBSD, Linux arm64 | `reqfire serve` and a browser (built from source where there is no release) |

## 9. If the window does not open

| What you see | Cause and fix |
|---|---|
| the help text, with no window | there is no display session (SSH, a server). Use `reqfire serve`. |
| `the desktop window needs GTK 4 and WebKitGTK 6.0` | install the packages of section 6. |
| `this build has no desktop window` | this binary was built without it (Linux arm64, the container image, a plain `go build`). |
| nothing at all on Linux, from a menu | run `reqfire desktop` in a terminal to read the reason. |

`reqfire desktop --self-test` opens the window, waits until the console is loaded, closes it and
exits 0 (1 after 60 seconds): a quick check after installing.
