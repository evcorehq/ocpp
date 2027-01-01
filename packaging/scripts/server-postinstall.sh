#!/bin/sh
# Runs after dpkg or rpm installs evcore-ocpp-server. PostgreSQL and the package
# evcore-ocpp are its dependencies, so they are there by now.
set -eu

# dpkg passes "configure" and the old version, if any. rpm passes the number of
# installed versions. Only a new install continues: the package evcore-ocpp does
# the work of an upgrade.
case "${1:-}:${2:-}" in
  configure: | 1:*) ;;
  *) exit 0 ;;
esac

# A service that does not start is not a failed install: ocpp-ctl says what
# to do next.
ocpp-ctl reconfigure || true
