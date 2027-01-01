#!/bin/sh
# ocpp-ctl controls the OCPP engine of this host.
#
# reconfigure applies /etc/ocpp/ocpp.env. It creates the database on the
# PostgreSQL of this host, and starts the services that the settings ask for. It
# keeps the data, so run it after each change of the settings.
#
# A package runs "reconfigure --install". It then does something only after a
# new install that is not set up yet, and it never fails.
set -eu

settings=/etc/ocpp/ocpp.env
template=/usr/share/ocpp/ocpp.env
socket=/var/run/postgresql
minimum=160000
# The install makes this file, and the first setup that works deletes it.
pending=/var/lib/ocpp/setup-pending
# A package that runs the engine with services of its own has this file.
managed=/usr/share/ocpp/managed

fail() {
  echo "ocpp-ctl: $*" >&2
  exit 1
}

# query runs one SQL statement as the administrator of PostgreSQL.
query() {
  runuser -u postgres -- \
    psql -h "${socket}" -d postgres -XtAq -v ON_ERROR_STOP=1 -c "$1"
}

server_version() {
  query 'SHOW server_version_num' 2>/dev/null
}

# start_postgresql does what Debian does and Red Hat leaves to the administrator:
# it creates the PostgreSQL cluster and starts it. A cluster that exists keeps
# its data.
start_postgresql() {
  [ -d /run/systemd/system ] && command -v postgresql-setup >/dev/null \
    || return 0

  if [ ! -e /var/lib/pgsql/data/PG_VERSION ]; then
    postgresql-setup --initdb || true
  fi

  # rpm creates the folder of the socket only at the end of the whole install,
  # and PostgreSQL does not start without it.
  systemd-tmpfiles --create postgresql.conf || true
  systemctl enable --now postgresql.service || true
}

create_database() {
  server_version >/dev/null || start_postgresql

  version="$(server_version)" || fail \
    "no PostgreSQL answers on this host. Install PostgreSQL 16 or later" \
    "(Debian and Ubuntu: sudo apt install postgresql), or set" \
    "OCPP_DATABASE_URL in ${settings}. Then run: sudo ocpp-ctl reconfigure"

  if [ "${version}" -lt "${minimum}" ]; then
    fail "the PostgreSQL of this host is too old: the engine needs version" \
      "16 or later. Upgrade it, or set OCPP_DATABASE_URL in ${settings}." \
      "Then run: sudo ocpp-ctl reconfigure"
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
      "OCPP_QUEUE_URL in ${settings}. Then run: sudo ocpp-ctl reconfigure"

  systemctl enable --quiet --now ocpp-queue.service || fail \
    "the queue does not run. See: journalctl -u ocpp-queue"
}

core_serves() {
  OCPP_API_LISTEN_ADDRESS="$(setting OCPP_API_LISTEN_ADDRESS "${settings}")" \
    OCPP_API_TLS_CERT_FILE="$(setting OCPP_API_TLS_CERT_FILE "${settings}")" \
    /usr/bin/ocpp healthcheck >/dev/null 2>&1
}

# start_services restarts the core, and the gateway when it is apart.
start_services() {
  systemctl enable --quiet "$@"
  systemctl restart "$@"

  tries=30
  until core_serves; do
    tries=$((tries - 1))
    if [ "${tries}" -eq 0 ]; then
      fail "the engine does not serve yet. See: journalctl -u ocpp"
    fi
    sleep 1
  done

  # With two names, is-active is content when one of them runs.
  for service in "$@"; do
    systemctl is-active --quiet "${service}" || fail \
      "${service} does not run. See: journalctl -u ${service}"
  done
}

# start_engine starts the services for the size of the install (ADR 0049).
start_engine() {
  case "$(setting OCPP_QUEUE_URL "${settings}")" in
    memory://)
      # The core takes over the port of the gateway.
      systemctl disable --quiet --now ocpp-gateway.service ocpp-queue.service
      start_services ocpp.service
      ;;
    unix:///run/ocpp-queue/queue.sock)
      start_queue
      start_services ocpp.service ocpp-gateway.service
      ;;
    *)
      systemctl disable --quiet --now ocpp-queue.service
      start_services ocpp.service ocpp-gateway.service
      ;;
  esac
}

# services prints the services for the size of the install.
services() {
  case "$(setting OCPP_QUEUE_URL "${settings}")" in
    memory://) echo ocpp.service ;;
    unix:///run/ocpp-queue/queue.sock)
      echo ocpp-queue.service ocpp.service ocpp-gateway.service
      ;;
    *) echo ocpp.service ocpp-gateway.service ;;
  esac
}

reconfigure() {
  # PostgreSQL's user cannot read every folder that root can.
  cd /

  if is_default OCPP_DATABASE_URL; then
    create_database
  fi

  if [ ! -d /run/systemd/system ]; then
    fail "systemd does not run here, so start ocpp yourself"
  fi

  systemctl daemon-reload
  start_engine
  rm -f "${pending}"

  cat <<TEXT
The OCPP engine runs, and stations can connect.
- Settings: ${settings}. After a change, run: sudo ocpp-ctl reconfigure
- Create a station with the API. It connects to ws://<this host>:9000/<station id>,
  the default address. See https://github.com/evcorehq/ocpp#linux-packages
TEXT
}

usage() {
  cat <<TEXT
usage: ocpp-ctl <command>

  reconfigure  apply ${settings}, and start the engine
  status       show the services
  start        start the services
  stop         stop the services, until the next start of the host
  restart      restart the services
  tail         follow the log
TEXT
}

command="${1:-help}"
case "${command}" in
  reconfigure | status | start | stop | restart | tail) ;;
  help | -h | --help)
    usage
    exit 0
    ;;
  *)
    usage >&2
    exit 2
    ;;
esac

[ "$(id -u)" -eq 0 ] || fail "run it as root: sudo ocpp-ctl ${command}"

if [ "${2:-}" = --install ]; then
  if [ -e "${pending}" ] && [ ! -e "${managed}" ]; then
    "$0" "${command}" || true
  fi
  exit 0
fi

if [ -e "${managed}" ]; then
  fail "$(cat "${managed}")"
fi

# shellcheck disable=SC2046 # services prints one word for each service.
case "${command}" in
  reconfigure) reconfigure ;;
  status) systemctl status --no-pager $(services) ;;
  # The settings can already name another size than the services that run.
  stop) systemctl stop ocpp-gateway.service ocpp.service ocpp-queue.service ;;
  tail) exec journalctl --follow --lines 50 $(services | sed 's/[^ ]*/-u &/g') ;;
  *) systemctl "${command}" $(services) ;;
esac
