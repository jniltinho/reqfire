#!/bin/sh
set -e
# a command runs the CLI in the same environment: docker exec/run … reqfire user list
if [ "$#" -gt 0 ]; then
  exec "$@"
fi
# exec: the console is the container's main process and gets its stop signal, so a running test is stored
exec reqfire serve
