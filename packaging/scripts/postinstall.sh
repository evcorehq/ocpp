#!/bin/sh
# Runs after dpkg or rpm unpacks the package, on an install and an upgrade.
set -eu

# dpkg also calls this script to undo a failed removal or upgrade.
case "${1:-}" in
  abort-*) exit 0 ;;
  # The end of a run of dpkg that installed this package or PostgreSQL. By now,
  # PostgreSQL runs, whatever the order of the two was.
  triggered)
    ocpp-ctl reconfigure --install
    exit 0
    ;;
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

# Settings from a version without a queue become those of a small install.
queue=known
if ! grep -q '^OCPP_QUEUE_URL=' "${settings}"; then
  queue=new
  printf '\n# memory:// is a small install, without a queue server.\n%s\n' \
    "$(grep '^OCPP_QUEUE_URL=' /usr/share/ocpp/ocpp.env)" >>"${settings}"
fi

if [ -e "${installed}" ]; then
  if [ "${queue}" = new ]; then
    # One service replaces the core and the gateway. An engine that somebody
    # stopped stays off.
    if systemctl is-active --quiet ocpp.service; then
      ocpp-ctl reconfigure || true
    else
      echo "ocpp does not run. To start it, run: sudo ocpp-ctl reconfigure"
    fi
  elif [ -d /run/systemd/system ]; then
    systemctl daemon-reload
    systemctl try-restart ocpp-queue.service ocpp.service ocpp-gateway.service
  fi
  exit 0
fi

mkdir -p /var/lib/ocpp
: >"${installed}"
: >/var/lib/ocpp/setup-pending

# ocpp-ctl runs at the end of the whole install, because PostgreSQL can be a
# later part of it. On rpm, the script posttrans.sh runs it.
if [ -n "${DPKG_MAINTSCRIPT_PACKAGE:-}" ]; then
  dpkg-trigger --no-await ocpp-reconfigure
fi
