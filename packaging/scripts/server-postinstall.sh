#!/bin/sh
# Runs after dpkg or rpm installs ocpp-server. PostgreSQL and the package ocpp
# are its dependencies, so they are there by now.
set -eu

# dpkg passes "configure" and the old version, if any. rpm passes the number of
# installed versions. Only a new install continues: the package ocpp does the
# work of an upgrade.
case "${1:-}:${2:-}" in
  configure: | 1:*) ;;
  *) exit 0 ;;
esac

# A service that does not start is not a failed install: ocpp-setup says what
# to do next.
ocpp-setup || true
