#!/bin/sh
# Runs after dpkg or rpm removed the files. The settings stay after a
# removal; "dpkg --purge" deletes them. The database always stays: it belongs
# to PostgreSQL.
set -eu

case "${1:-}" in
  remove | 0)
    if [ -d /run/systemd/system ]; then
      systemctl daemon-reload
    fi
    ;;
  purge)
    rm -rf /etc/ocpp /var/lib/ocpp /var/lib/ocpp-queue
    ;;
esac
