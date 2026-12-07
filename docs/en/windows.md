# Running on Windows without Docker

Reqfire is a single file, `reqfire.exe`, with the web console embedded. On Windows it runs without Docker: one
process serves the console and runs the tests. All it needs is Windows 10/11 or Windows Server 2016+ (64-bit).

This guide is about running it as a server (`reqfire serve`), for a browser and for other machines. To use it as a
desktop app, double-click `reqfire.exe`: [desktop.md](desktop.md).

## 1. Download

1. Open <https://github.com/jniltinho/reqfire/releases/latest>.
2. Download `reqfire_<version>_windows_amd64.zip` and `checksums.txt`.
3. (Optional) Check the archive in PowerShell. The result must match the `.zip` line in `checksums.txt`:

   ```powershell
   Get-FileHash .\reqfire_0.2.0_windows_amd64.zip -Algorithm SHA256
   ```

From the command line, with the [GitHub CLI](https://cli.github.com/):

```powershell
gh release download -R jniltinho/reqfire -p "*windows_amd64.zip" -p checksums.txt
```

## 2. Extract

Extract the `.zip` into a folder on a **local disk**, for example `C:\reqfire`:

```powershell
Expand-Archive .\reqfire_0.2.0_windows_amd64.zip -DestinationPath C:\reqfire
cd C:\reqfire
Unblock-File .\reqfire.exe        # removes the "downloaded from the internet" mark
.\reqfire.exe version
```

> **Use a local folder.** The database (SQLite) does not work on a network share, on OneDrive in "on demand" mode or
> in a WSL folder (`\\wsl$\...`). In those cases the console stops with `database data\reqfire.db: Incorrect function`.

If Windows shows "Windows protected your PC" (SmartScreen), click **More info → Run anyway**. The executable is not
digitally signed.

## 3. First start

In PowerShell, inside `C:\reqfire`:

```powershell
mkdir data                        # keeps the data beside the program (see below)
$env:REQFIRE_ADMIN_PASSWORD = "choose-a-strong-password"
.\reqfire.exe serve
```

You will see `console started addr=http://127.0.0.1:8080`. Open <http://localhost:8080> and sign in as **`admin`**
with the password you chose. The password is used only on the first start, when the database is created. Without
it, the console generates one and writes it to `C:\reqfire\data\admin-password.txt`.

The console runs while the window is open. Press **Ctrl+C** to stop it.

Everything lives in `C:\reqfire\data`, because that folder exists: reqfire uses a `data` folder in the folder it
is started from when there is one, and `%LocalAppData%\reqfire` otherwise (which is what the desktop window uses
by default). `.\reqfire.exe version --paths` prints the folder in use; `data_dir` in the configuration file fixes it.

| File | What it is |
|---|---|
| `reqfire.db` | The database: scenarios, plans, runs, users, settings. |
| `reqfire.key` | The key that encrypts the stored secrets (tokens, cookies, passwords). **Back it up with the database.** |
| `admin-password.txt` | Only there if the `admin` password was generated; delete it once noted. |

## 4. Configuration (optional)

The `REQFIRE_*` variables from the [README](../../README.md#️-configuration) work on Windows. To avoid typing them
every time, create `C:\reqfire\config.toml`:

```toml
addr = "127.0.0.1:8080"     # "0.0.0.0:8080" to open it to the network
data_dir = "data"
session_hours = 12
log_level = "info"
```

and run `.\reqfire.exe serve -c config.toml`.

### Opening it to other machines

1. Use `addr = "0.0.0.0:8080"`.
2. Allow the port in the firewall. Open PowerShell **as administrator**:

   ```powershell
   New-NetFirewallRule -DisplayName "Reqfire" -Direction Inbound -Protocol TCP -LocalPort 8080 -Action Allow
   ```

3. Colleagues open `http://<machine-name-or-ip>:8080`. Create a user for each of them in **Users**.

## 5. Keeping it running without a window

Create `C:\reqfire\start.bat`:

```bat
@echo off
cd /d C:\reqfire
reqfire.exe serve -c config.toml >> data\serve.log 2>&1
```

To start it with Windows, even with nobody signed in, register a scheduled task. Open PowerShell **as
administrator**:

```powershell
$action = New-ScheduledTaskAction -Execute "C:\reqfire\start.bat" -WorkingDirectory "C:\reqfire"
$trigger = New-ScheduledTaskTrigger -AtStartup
Register-ScheduledTask -TaskName "Reqfire" -Action $action -Trigger $trigger -User "SYSTEM" -RunLevel Highest
Start-ScheduledTask -TaskName "Reqfire"
```

To stop it: `Stop-ScheduledTask -TaskName "Reqfire"`, or `taskkill /F /IM reqfire.exe`. To remove it:
`Unregister-ScheduledTask -TaskName "Reqfire" -Confirm:$false`.

## 6. Command line

The same `.exe` runs tests without the console, using the data in `data\`:

```powershell
.\reqfire.exe probe search
.\reqfire.exe run --scenario auth --agents 10,20 --duration 2m --slo-p50 500ms --slo-p95 2s --pdf report.pdf
.\reqfire.exe runs list
.\reqfire.exe user reset-password admin
```

Or it drives a console that is already running (on another machine, or in a container), with a token created in
**Tokens**:

```powershell
$env:REQFIRE_TOKEN = "<token>"
.\reqfire.exe run --server http://server:8080 --plan sandbox
```

## 7. Bringing the data from another installation

To use on Windows the data of another installation (a container, a Linux machine, or the Docker package in `dist/`):

1. Stop the console on both sides.
2. Copy `reqfire.db` **and** `reqfire.key` to `C:\reqfire\data\`. Without the key the stored secrets cannot be
   opened.
3. Start with `.\reqfire.exe serve`. Users and passwords are those of the source installation.

## 8. Upgrading

1. Stop the console.
2. Back up `C:\reqfire\data`.
3. Replace `reqfire.exe` with the one from the new release and start it again. The database is upgraded on start.

## Troubleshooting

| Message | Cause and fix |
|---|---|
| `Incorrect function` when opening the database | The `data` folder is on a network share, OneDrive or WSL. Use a folder on a local disk. |
| `bind: Only one usage of each socket address` | The port is already in use, maybe by another `reqfire.exe`. Close it (`taskkill /F /IM reqfire.exe`) or use another port (`$env:REQFIRE_ADDR="127.0.0.1:8090"`). |
| The antivirus deletes or blocks the `.exe` | New Go executables are sometimes flagged by mistake. Check the hash against `checksums.txt` and ask for the `C:\reqfire` folder to be allowed. |
| Forgot the `admin` password | Stop the console and run `.\reqfire.exe user reset-password admin`. The new password is printed. |
| A run is refused with "host not authorized" | Authorize the host in **Settings → Authorized targets**. |
