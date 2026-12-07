# The Windows 11 window check

`reqfire.exe` is checked on a real Windows 11, in a VM that runs inside a container
([dockur/windows](https://github.com/dockur/windows), over KVM). It is a local gate before a release that touches
the window, not part of CI: it needs `/dev/kvm`, about 30 GB of disk and, the first time, half an hour.

```bash
make dist                                               # or build reqfire.exe with the Go on this machine
unzip -o dist/reqfire_*_windows_amd64.zip reqfire.exe -d /tmp/reqfire-win
sh desktop/qa/windows/run.sh /tmp/reqfire-win/reqfire.exe
```

| File | What it is |
|---|---|
| `compose.yaml` | The VM: Windows 11, 4 CPUs, 8 GB, its screen at <http://127.0.0.1:8006> |
| `oem/install.bat`, `oem/watch.cmd` | Copied into the VM at installation: from then on, at each logon, the VM waits for a check to be asked for |
| `check.ps1` | The check, run inside the VM in the signed-in user's session |
| `run.sh` | Copies the executable and `check.ps1` to the shared folder, starts the VM, asks for the check and waits for `result.json` |
| `storage/`, `shared/` | The VM's disk and the folder shared with it (`\\host.lan\Data`); neither is committed |

The first run downloads Windows 11 from Microsoft and installs it unattended; the following runs reuse the
installed VM and take about a minute. `docker compose -f desktop/qa/windows/compose.yaml down` stops the VM;
deleting `storage/` starts over.

## What is checked

`check.ps1` writes `shared/result.json`, with `window.png` and `explorer.png` beside it:

| Check | Passes when |
|---|---|
| `version` | `reqfire.exe version` prints `windows/amd64` and exits 0 |
| `paths` | `version --paths` prints the data folder set for the check |
| `desktop --self-test` | the window opens, loads the console, signs in and exits 0 |
| `run exit code 2` | a run that fails its criteria ends with exit code 2 in PowerShell (the executable is a console program) |
| `window from a terminal` | `reqfire.exe desktop` shows a window titled Reqfire, which closes when asked to |
| `window from Explorer` | started the way a double-click starts it, the window opens and no console host stays attached; the time the console existed is reported |

## By hand, in the VM

These need a person (or a driven browser) at <http://127.0.0.1:8006>, with the window open on a data folder that has
a finished run (`reqfire.exe seed`, `reqfire.exe mock` and a short run give one):

| Check | Expected |
|---|---|
| **Runs → a run → Export → Full PDF** | the PDF is in `Downloads`, and the Downloads panel names it |
| **Scenarios → ⋯ → Export (JSON)** | the JSON is in `Downloads` |
| **Scenarios → Import requests → choose a file** | the Windows file dialog opens and the file is imported |
| a link to another site (a run's **Server logs → open in the console**) | opens in the default browser; the window stays on the console |
| closing the window during a run | the question "Close and cancel / Keep running" appears with those captions |

Signing in and serving on the network, with the window open on an empty data folder:

| Check | Expected |
|---|---|
| first start | the page "Choose the administrator password"; after it, the console opens signed in |
| **Settings → Network → Serve this console on the local network → Save** | Windows asks whether to allow `reqfire.exe`; after *Allow*, another machine opens the address shown |
| the same, on a port another program holds on that address | "port N is in use by another program" |
| the window started with a stored address the computer no longer has | "the address A is not on this computer now" |

## Results

Last recorded run: `reqfire 0.5.0-dev`, Windows 11 Pro 10.0.26200, WebView2 145.0.3800.97. The files are in
[`results/`](results/).

`check.ps1` ([`result.json`](results/result.json), [`window.png`](results/window.png),
[`explorer.png`](results/explorer.png)): the six checks pass. Started by Explorer, the console host existed for
about 52 ms (99 ms in an earlier run) and the window was up after about 0.75 s.

By hand, through the VM's screen:

| Check | Result |
|---|---|
| double click on `reqfire.exe` in File Explorer | the window opens, maximised on the VM's 1280x800 screen; no console window stays |
| **Runs → a run → Export → PDF summary** | `run-1-summary.pdf` in `Downloads`; WebView2 shows its Downloads panel |
| **Scenarios → ⋯ → Export (JSON)** | `orders.json` in `Downloads`; a second export is saved as `orders (1).json` |
| **Scenarios → Import requests → Choose File** | the Windows "Open" dialog; the file is read and two scenarios are created |
| **Settings → Log connections → Check filters → open in the console** | opens in Microsoft Edge ([`external-link.png`](results/external-link.png)); the window stays on the console |
| Alt+F4 during a run | "Close and cancel / Keep running" ([`close-dialog.png`](results/close-dialog.png)), and "Fechar e cancelar / Continuar executando" in Portuguese; *Keep running* lets the run end (passed), *Close and cancel* closes the window and the run is stored as cancelled with its 3,452 requests |

### Signing in and serving on the network

Recorded with `reqfire 0.4.0-dirty` (the change `add-desktop-login-lan-server`), Windows 11 Pro 10.0.26200. The six
checks of `check.ps1` pass with it, and so do the Windows builds of this change's tests, run in the VM
(`go test -c` of `internal/service` and `internal/server`: the 20 tests of the window, the network listener, the first
password, the sign-in limit and the theme).

| Check | Result |
|---|---|
| first start on an empty data folder | "Choose the administrator password", with *Keep me signed in on this computer* ticked ([`first-password.png`](results/first-password.png)); after *Save and continue* the console opens as Administrator, and the next start opens signed in |
| **Settings → Network**, address `172.30.0.2` (the VM's), port 8080, **Save** | the console says it is being served, and Windows Security asks "Do you want to allow public and private networks to access this app?", "Windows Firewall has blocked some features of reqfire.exe on all public and private networks", publisher Unknown, **Allow** / **Cancel** ([`firewall.png`](results/firewall.png)). The listener is up before the answer: until *Allow*, a connection from the host times out |
| after **Allow** | Windows adds two inbound rules named `reqfire` for that executable's path, on the Private profile (the VM's network is Private). From the host, `/api/health` and the console's page answer 200 and a sign-in is accepted; the window's own routes answer 404 there. A request that names another address in `Host` gets 403 "this console answers by its own address only" |
| a port another program holds on the same address (`172.30.0.2:8098`) | "The console is not being served on the network: port 8098 is in use by another program", with **Try again** ([`port-in-use.png`](results/port-in-use.png)): Winsock 10048 |
| a port another program holds on all addresses (`0.0.0.0:8099`) | the console is served on `172.30.0.2:8099` and answers there: Windows lets a listener on one address share the port with one on all addresses that did not ask for exclusive use |
| the window started with `10.99.99.99` stored (the row edited in the database while the window was closed) | **Settings → Network** shows "Not being served: the address 10.99.99.99 is not on this computer now", with **Try again** ([`missing-address.png`](results/missing-address.png)): Winsock 10049 |

How the host reached the VM: the VM is behind the container's address translation, so the host connected to the
container's address, which forwards every port to the VM, and sent the served address in `Host`. The rule Windows
adds is for the program, not the port: the other ports tried afterwards needed no new answer. The screen's keyboard
did not reach the VM from the driven browser; the text was typed by a script inside the VM (`SendKeys`).

Three defects were found and fixed with these checks (the notes are in decision 8 of the change's `design.md`): the
start from Explorer was refused by Cobra, the link and download script was not injected on Windows, and the window
started with its title bar off a small screen. The VM itself needed two fixes, both in `oem/`: Windows kept its first
listing of the shared folder (directory cache), and two watchers ran the same request.
