@echo off
rem Runs once, at the end of the Windows installation (dockur/windows copies this folder to C:\OEM).
rem From then on, at every logon, watch.cmd waits in the user's session for a check to be asked for.
rem Files the host puts in the shared folder do not break the directory leases Samba hands out: without this the
rem VM keeps its first listing of the folder and never sees run.flag.
powershell -NoProfile -Command "Set-SmbClientConfiguration -DirectoryCacheLifetime 0 -FileInfoCacheLifetime 0 -FileNotFoundCacheLifetime 0 -Force"
copy /y C:\OEM\watch.cmd "%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\reqfire-qa.cmd"
start "reqfire-qa" /min "%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\reqfire-qa.cmd"
