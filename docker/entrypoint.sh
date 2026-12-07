#!/bin/sh
set -e
# a command runs the CLI in the same environment: docker exec/run … reqfire user list
if [ "$#" -gt 0 ]; then
  exec "$@"
fi
mkdir -p /data/redis
exec supervisord -c /etc/reqfire/supervisord.conf
