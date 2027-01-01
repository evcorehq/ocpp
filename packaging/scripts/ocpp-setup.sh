#!/bin/sh
# ocpp-setup makes the OCPP engine ready for stations. It creates the
# database on the PostgreSQL of this host, then starts the queue, the core and
# the gateway. The install of the package ocpp-server runs it. Run it yourself
# after you install PostgreSQL, Valkey or Redis, or change /etc/ocpp/ocpp.env:
# it keeps what exists.
set -eu

settings=/etc/ocpp/ocpp.env
template=/usr/share/ocpp/ocpp.env
socket=/var/run/postgresql
minimum=160000

fail() {
  echo "ocpp-setup: $*" >&2
  exit 1
}

# query runs one SQL statement as the administrator of PostgreSQL.
query() {
  runuser -u postgres -- \
    psql -h "${socket}" -d postgres -XtAq -v ON_ERROR_STOP=1 -c "$1"
}

create_database() {
  version="$(query 'SHOW server_version_num' 2>/dev/null)" || fail \
    "no PostgreSQL answers on this host. Install and start PostgreSQL 16" \
    "or later, or set OCPP_DATABASE_URL in ${settings}. Then run: sudo ocpp-setup"

  if [ "${version}" -lt "${minimum}" ]; then
    fail "the PostgreSQL of this host is too old: the engine needs version" \
      "16 or later. Upgrade it, or set OCPP_DATABASE_URL in ${settings}." \
      "Then run: sudo ocpp-setup"
  fi

  if [ -z "$(query "SELECT 1 FROM pg_roles WHERE rolname = 'ocpp'")" ]; then
    query 'CREATE ROLE ocpp LOGIN'
  fi

  if [ -z "$(query "SELECT 1 FROM pg_database WHERE datname = 'ocpp'")" ]; then
    query 'CREATE DATABASE ocpp OWNER ocpp'
  fi
}

# setting prints the value of a setting in a file, as systemd reads it
# (EnvironmentFile in systemd.exec(5)): the last line of the setting counts, and
# the blanks and the quotes around the value are not part of it.
setting() {
  sed -n "s/^[[:blank:]]*$1[[:blank:]]*=[[:blank:]]*//p" "$2" | tail -n 1 \
    | sed -e 's/[[:blank:]]*$//' -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'\$/\1/"
}

# is_default reports whether a setting still has the value of the package. An
# address that somebody changed points to a server of their own.
is_default() {
  [ "$(setting "$1" "${settings}")" = "$(setting "$1" "${template}")" ]
}

start_queue() {
  command -v valkey-server >/dev/null || command -v redis-server >/dev/null \
    || fail "no Valkey or Redis on this host. Install one of them, or set" \
      "OCPP_QUEUE_URL in ${settings}. Then run: sudo ocpp-setup"

  systemctl enable --quiet --now ocpp-queue.service || fail \
    "the queue does not run. See: journalctl -u ocpp-queue"
}

core_serves() {
  OCPP_API_LISTEN_ADDRESS="$(setting OCPP_API_LISTEN_ADDRESS "${settings}")" \
    OCPP_API_TLS_CERT_FILE="$(setting OCPP_API_TLS_CERT_FILE "${settings}")" \
    /usr/bin/ocpp healthcheck >/dev/null 2>&1
}

start_services() {
  systemctl enable --quiet ocpp.service ocpp-gateway.service
  systemctl restart ocpp.service ocpp-gateway.service

  tries=30
  until core_serves; do
    tries=$((tries - 1))
    if [ "${tries}" -eq 0 ]; then
      fail "the core does not serve yet. See: journalctl -u ocpp"
    fi
    sleep 1
  done

  systemctl is-active --quiet ocpp-gateway.service || fail \
    "the gateway does not run. See: journalctl -u ocpp-gateway"
}

[ "$(id -u)" -eq 0 ] || fail "run it as root: sudo ocpp-setup"

# PostgreSQL's user cannot read every folder that root can.
cd /

if is_default OCPP_DATABASE_URL; then
  create_database
fi

if [ ! -d /run/systemd/system ]; then
  fail "systemd does not run here, so start ocpp and ocpp-gateway yourself"
fi

systemctl daemon-reload

if is_default OCPP_QUEUE_URL; then
  start_queue
else
  systemctl disable --quiet --now ocpp-queue.service
fi

start_services

cat <<TEXT
The OCPP engine runs. Its settings are in ${settings}.
Create a station with the API, and it can connect to
ws://<this host>:9000/<station id>, the default address. See
https://github.com/evcorehq/ocpp#linux-packages
TEXT
