#!/bin/sh
# Runs before dpkg or rpm removes the files. dpkg passes "remove" and rpm
# passes 0 for a removal. An upgrade does nothing here.
set -eu

case "${1:-}" in
  remove | 0)
    if [ -d /run/systemd/system ]; then
      systemctl disable --quiet --now ocpp-gateway.service ocpp.service \
        ocpp-queue.service
    fi
    rm -f /var/lib/ocpp/installed /var/lib/ocpp/setup-pending
    ;;
esac
