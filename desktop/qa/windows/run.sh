#!/bin/sh
# Checks reqfire.exe in a Windows 11 VM (dockur/windows: needs Docker and /dev/kvm).
#
#   sh desktop/qa/windows/run.sh dist/reqfire.exe
#
# The first run downloads and installs Windows 11 by itself (about half an hour; the screen is at
# http://127.0.0.1:8006); later runs reuse the installed VM and take about a minute. The result is
# desktop/qa/windows/shared/result.json, with window.png and explorer.png beside it.
set -eu

exe=$(realpath "$1")
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$here/shared" "$here/storage"
cp "$exe" "$here/shared/reqfire.exe"
cp "$here/check.ps1" "$here/shared/check.ps1"
rm -f "$here/shared/result.json"
: >"$here/shared/run.flag"
docker compose -f "$here/compose.yaml" up -d

echo "waiting for the VM to run the check (its screen: http://127.0.0.1:8006)"
n=0
until [ -f "$here/shared/result.json" ]; do
	n=$((n + 1))
	[ $n -lt 540 ] || { echo "no result after 90 minutes"; exit 1; }
	sleep 10
done
sleep 2 # let the VM finish writing
cat "$here/shared/result.json"
! grep -q '"ok": *false' "$here/shared/result.json"
