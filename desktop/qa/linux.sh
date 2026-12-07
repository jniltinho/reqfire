#!/bin/sh
# Checks a Linux binary (or AppImage) that has the desktop window compiled in. Needs only Docker.
#
#   sh desktop/qa/linux.sh bin/reqfire
#
# 1. the window: in an image with GTK 4, WebKitGTK 6.0 and a virtual display, `desktop --self-test` opens the
#    window, loads the console, signs in and exits 0;
# 2. the server: in an image with no GTK at all, the same file prints its version, serves the console, prints its
#    help when started with no command, and says which packages the window needs.
set -eu

bin=$(realpath "${1:-bin/reqfire}")
here=$(cd "$(dirname "$0")" && pwd)
# an AppImage mounts itself with FUSE, which a container does not have: unpack and run instead
case "$bin" in *.AppImage) run="reqfire --appimage-extract-and-run" ;; *) run="reqfire" ;; esac

# QA_BASE picks the distribution of the window check (default debian:13-slim; ubuntu:24.04 is the oldest checked)
base=${QA_BASE:-debian:13-slim}
image=reqfire-qa-linux-$(echo "$base" | tr -c 'a-z0-9\n' '-')
docker build -q --build-arg BASE="$base" -t "$image" -f "$here/linux.Dockerfile" "$here" >/dev/null

# WebKit's sandbox (bubblewrap) needs user namespaces and its own /proc, which Docker's defaults deny
docker run --rm --security-opt seccomp=unconfined --security-opt apparmor=unconfined --security-opt systempaths=unconfined \
	-e GTK_A11Y=none -v "$bin:/usr/local/bin/reqfire:ro" "$image" \
	dbus-run-session -- xvfb-run -a -s "-screen 0 1400x900x24" $run desktop --self-test
echo "ok ($base): the window opens, loads the console and signs in"

case "$bin" in *.AppImage) exit 0 ;; esac

docker run --rm -v "$bin:/usr/local/bin/reqfire:ro" debian:13-slim sh -euc '
	cd /tmp
	reqfire version
	reqfire serve >serve.log 2>&1 &
	n=0
	until reqfire healthcheck 2>/dev/null; do
		n=$((n + 1))
		[ $n -lt 20 ] || { echo "serve did not become healthy"; cat serve.log; exit 1; }
		sleep 0.5
	done
	if grep -Eiq "gtk|webkit|warn|error" serve.log; then echo "serve wrote a warning:"; cat serve.log; exit 1; fi
	reqfire | grep -q "Available Commands" || { echo "no command and no display: the help was expected"; exit 1; }
	if DISPLAY=:1 reqfire desktop 2>desktop.err; then echo "desktop: an error was expected without GTK"; exit 1; fi
	grep -q "libgtk-4-1" desktop.err || { echo "desktop: the packages to install were not named:"; cat desktop.err; exit 1; }
'
echo "ok: without GTK the same binary serves, prints its help and names the packages the window needs"
