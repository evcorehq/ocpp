#!/bin/sh
# Runs after dpkg or rpm installs ocpp-server. PostgreSQL, the queue server and
# the package ocpp are its dependencies, so they are all there by now.
set -eu

# dpkg passes "configure" and the old version, if any. rpm passes the number of
# installed versions. Only a new install continues: the package ocpp does the
# work of an upgrade.
case "${1:-}:${2:-}" in
  configure: | 1:*) ;;
  *) exit 0 ;;
esac

# Debian creates the PostgreSQL cluster and starts it. Red Hat leaves both to
# the administrator. A cluster that exists keeps its data.
if [ -d /run/systemd/system ] && command -v postgresql-setup >/dev/null; then
  if [ ! -e /var/lib/pgsql/data/PG_VERSION ]; then
    postgresql-setup --initdb || true
  fi
  # rpm creates the folder of the socket only at the end of the whole install,
  # and PostgreSQL does not start without it.
  systemd-tmpfiles --create postgresql.conf || true
  systemctl enable --now postgresql.service || true
fi

# A service that does not start is not a failed install: ocpp-setup says what
# to do next.
ocpp-setup || true
