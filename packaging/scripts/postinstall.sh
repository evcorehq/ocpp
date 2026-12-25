#!/bin/sh
# Runs after dpkg or rpm unpacks the package, on an install and an upgrade.
set -eu

# dpkg also calls this script to undo a failed removal or upgrade.
case "${1:-}" in
  abort-*) exit 0 ;;
esac

settings=/etc/ocpp/ocpp.env
# This file tells an upgrade from an install. The removal deletes it.
installed=/var/lib/ocpp/installed

if ! getent passwd ocpp >/dev/null; then
  useradd --system --user-group --no-create-home --home-dir /nonexistent \
    --shell /usr/sbin/nologin ocpp
fi

# The settings file holds a secret, so it is made here and never replaced.
if [ ! -e "${settings}" ]; then
  mkdir -p /etc/ocpp
  token="$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')"
  (
    umask 077
    sed "s/^OCPP_API_TOKEN=\"\"$/OCPP_API_TOKEN=\"${token}\"/" \
      /usr/share/ocpp/ocpp.env >"${settings}.new"
  )
  chown root:ocpp "${settings}.new"
  chmod 0640 "${settings}.new"
  mv "${settings}.new" "${settings}"
fi

if [ -e "${installed}" ]; then
  if [ -d /run/systemd/system ]; then
    systemctl daemon-reload
    systemctl try-restart ocpp.service ocpp-gateway.service
  fi
  exit 0
fi

mkdir -p /var/lib/ocpp
: >"${installed}"

# A host without PostgreSQL is not a failed install: ocpp-setup says what to
# do next.
ocpp-setup || true
