@echo off
rem Waits for run.flag in the shared folder, then runs the check.ps1 found there (see desktop/qa/windows/README.md).
rem It runs in the signed-in user's session, so the window under test really opens and can be photographed.
:loop
rem ren claims the request: of two watchers (the one install.bat started and the one of the next logon) one runs it
ren \\host.lan\Data\run.flag running.flag 2>nul && (
  powershell -NoProfile -ExecutionPolicy Bypass -File \\host.lan\Data\check.ps1
  del \\host.lan\Data\running.flag
)
timeout /t 3 /nobreak >nul
goto loop
