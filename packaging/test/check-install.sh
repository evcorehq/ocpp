#!/usr/bin/env bash
# Installs, upgrades and removes the packages on this host, and connects a
# station. test-package.sh runs it in a container and test-package-vm.sh on a
# virtual machine: it deletes the database of the engine, so never run it on a
# host you need.
#
# usage: check-install.sh <evcore-ocpp package> <evcore-ocpp-server package> \
#   <ocpp package of an earlier version>
set -euo pipefail

package="$1"
server_package="$2"
old_package="$3"
settings=/etc/ocpp/ocpp.env

case "${package}" in
  *.deb)
    install_package() { dpkg -i "$@"; }
    upgrade_package() { dpkg -i "$@"; }
    install_with_dependencies() {
      DEBIAN_FRONTEND=noninteractive apt-get install -y "$@"
    }
    install_postgresql() { install_with_dependencies postgresql; }
    install_queue_server() {
      install_with_dependencies valkey-server \
        || install_with_dependencies redis-server
    }
    remove_packages() { dpkg -r evcore-ocpp-server evcore-ocpp; }
    remove_postgresql() {
      DEBIAN_FRONTEND=noninteractive apt-get purge -y "postgresql*"
      rm -rf /var/lib/postgresql
    }
    ;;
  *.rpm)
    install_package() { rpm -i "$@"; }
    upgrade_package() { rpm -U --replacepkgs "$@"; }
    install_with_dependencies() { dnf install -y "$@"; }
    # rpm runs no script of evcore-ocpp when PostgreSQL comes later.
    install_postgresql() { install_with_dependencies "${server_package}"; }
    install_queue_server() { install_with_dependencies valkey; }
    remove_packages() {
      rpm -e evcore-ocpp-server || true
      rpm -e evcore-ocpp
    }
    remove_postgresql() {
      dnf remove -y postgresql-server
      rm -rf /var/lib/pgsql/data
    }
    ;;
  *)
    echo "unknown package: ${package}" >&2
    exit 2
    ;;
esac

step() { echo "--- $*"; }

fail() {
  echo "FAILED: $*" >&2
  journalctl --no-pager -n 60 -u "postgresql*" -u ocpp-queue -u ocpp \
    -u ocpp-gateway >&2 || true
  # On Red Hat, PostgreSQL writes its log in files.
  tail -n 20 /var/lib/pgsql/data/log/*.log >&2 2>/dev/null || true
  exit 1
}

equal() { [[ "$2" == "$3" ]] || fail "$1: got '$2', want '$3'"; }

token() { sed -n 's/^OCPP_API_TOKEN="\(.*\)"$/\1/p' "${settings}"; }

api() {
  curl --silent --output /dev/null --write-out '%{http_code}' \
    -H "Authorization: Bearer $(token)" "$@"
}

# station prints the HTTP status of a WebSocket handshake. curl keeps the
# open socket until --max-time, so its own exit code says nothing.
station() {
  curl --silent --output /dev/null --write-out '%{http_code}' --max-time 3 \
    --http1.1 -H 'Connection: Upgrade' -H 'Upgrade: websocket' \
    -H 'Sec-WebSocket-Version: 13' \
    -H 'Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==' \
    -H 'Sec-WebSocket-Protocol: ocpp1.6' "localhost:9000/$1" || true
}

is_active() { systemctl is-active --quiet "$1.service"; }

# answers waits until the stations get an answer: an upgrade restarts the
# services, and does not wait for them.
answers() {
  for _ in $(seq 30); do
    [[ "$(station NOPE)" == 000 ]] || break
    sleep 1
  done
  equal "an unknown station" "$(station NOPE)" 404
}

# small_runs and large_runs check the services of the two sizes (ADR 0049).
small_runs() {
  is_active ocpp || fail "the engine does not run"
  ! is_active ocpp-gateway || fail "the gateway of a large install runs"
  ! is_active ocpp-queue || fail "the queue of a large install runs"
  answers
}

large_runs() {
  is_active ocpp-queue || fail "the queue does not run"
  is_active ocpp || fail "the core does not run"
  is_active ocpp-gateway || fail "the gateway does not run"
  answers
}

# start_clean removes what the last steps installed, and their data.
start_clean() {
  remove_packages
  rm -rf /etc/ocpp
}

set_queue() {
  sed -i "s|^OCPP_QUEUE_URL=.*|OCPP_QUEUE_URL=\"$1\"|" "${settings}"
}

step "install evcore-ocpp alone, on a host without PostgreSQL"
output="$(install_package "${package}" 2>&1)" || fail "install: ${output}"
[[ "${output}" == *"no PostgreSQL answers on this host"* ]] \
  || fail "the install does not say that PostgreSQL is missing: ${output}"
! is_active ocpp || fail "the engine runs"
ocpp-ctl reconfigure && fail "ocpp-ctl reconfigure works without PostgreSQL"

step "install PostgreSQL later: the engine runs"
install_postgresql
small_runs

step "install evcore-ocpp on an empty host: PostgreSQL comes with it"
start_clean
remove_postgresql
install_with_dependencies "${package}"
small_runs

step "install evcore-ocpp on a host with PostgreSQL, without a package repository"
start_clean
runuser -u postgres -- psql -d postgres -c 'DROP DATABASE ocpp' \
  -c 'DROP ROLE ocpp'
install_package "${package}"
small_runs
equal "mode of the settings" "$(stat -c '%a %U %G' "${settings}")" "640 root ocpp"
equal "length of the token" "$(token | tr -d '\n' | wc -c)" 64
equal "create a station" \
  "$(api -X POST localhost:8080/v1/stations -d '{"stationId":"CP001"}')" 200
equal "a request without the token" \
  "$(curl -s -o /dev/null -w '%{http_code}' localhost:8080/v1/stations/CP001)" 401
equal "a known station" "$(station CP001)" 101

address="$(hostname -I | awk '{print $1}')"
curl --silent --max-time 3 "http://${address}:8080/" >/dev/null \
  && fail "the API answers on ${address}, not only on this host"

step "upgrade from a version without a queue"
sed -i '/^OCPP_QUEUE_URL=/d' "${settings}"
upgrade_package "${package}"
small_runs
equal "mode of the settings" "$(stat -c '%a %U %G' "${settings}")" "640 root ocpp"
equal "a known station" "$(station CP001)" 101

step "upgrade a stopped engine from a version without a queue"
sed -i '/^OCPP_QUEUE_URL=/d' "${settings}"
systemctl stop ocpp.service
upgrade_package "${package}"
systemctl is-active --quiet ocpp.service \
  && fail "the upgrade started an engine that was stopped"
ocpp-ctl reconfigure
small_runs

step "ocpp-ctl"
ocpp-ctl stop
! is_active ocpp || fail "ocpp-ctl stop leaves the engine on"
ocpp-ctl status >/dev/null && fail "ocpp-ctl status does not see a stopped engine"
ocpp-ctl start
small_runs
ocpp-ctl restart
small_runs
ocpp-ctl status >/dev/null || fail "ocpp-ctl status does not see the engine"
log="$(timeout 3 ocpp-ctl tail || true)"
[[ -n "${log}" ]] || fail "ocpp-ctl tail shows no log"

step "upgrade a small install"
before="$(token)"
core="$(systemctl show --property MainPID --value ocpp.service)"
upgrade_package "${package}"
small_runs
equal "the token after an upgrade" "$(token)" "${before}"
[[ "$(systemctl show --property MainPID --value ocpp.service)" != "${core}" ]] \
  || fail "the upgrade did not restart the engine"

step "change to a large install, without a queue server"
set_queue unix:///run/ocpp-queue/queue.sock
output="$(ocpp-ctl reconfigure 2>&1)" && fail "ocpp-ctl reconfigure works without a queue server"
[[ "${output}" == *"no Valkey or Redis on this host"* ]] \
  || fail "ocpp-ctl reconfigure does not say that the queue server is missing: ${output}"

step "change to a large install"
install_queue_server
ocpp-ctl reconfigure
large_runs
equal "a known station" "$(station CP001)" 101

pid="$(systemctl show --property MainPID --value ocpp-gateway.service)"
grep -qzE '^OCPP_(API_TOKEN|DATABASE_URL)=' "/proc/${pid}/environ" \
  && fail "the gateway has the API token or the database"

runuser -u nobody -- test -S /run/ocpp-queue/queue.sock \
  && fail "another user can reach the queue"

step "upgrade a large install"
core="$(systemctl show --property MainPID --value ocpp.service)"
upgrade_package "${package}"
large_runs
equal "the token after an upgrade" "$(token)" "${before}"
[[ "$(systemctl show --property MainPID --value ocpp.service)" != "${core}" ]] \
  || fail "the upgrade did not restart the core"

step "restart"
systemctl is-enabled --quiet ocpp-queue.service ocpp.service ocpp-gateway.service \
  || fail "the services do not start with the host"

step "change back to a small install"
set_queue memory://
ocpp-ctl stop
for name in ocpp-gateway ocpp ocpp-queue; do
  ! is_active "${name}" || fail "ocpp-ctl stop leaves ${name} on"
done
ocpp-ctl reconfigure
small_runs
equal "a known station" "$(station CP001)" 101
systemctl is-enabled --quiet ocpp.service \
  || fail "the engine does not start with the host"
! systemctl is-enabled --quiet ocpp-gateway.service \
  || fail "the gateway still starts with the host"

step "remove"
remove_packages
! is_active ocpp || fail "the engine runs"
equal "the token after a removal" "$(token)" "${before}"

step "install evcore-ocpp-server: the station is still there"
# On Red Hat, the install also starts a PostgreSQL that the administrator left off.
[[ "${package}" == *.deb ]] || systemctl disable --quiet --now postgresql.service
install_package "${package}" "${server_package}"
small_runs
equal "the station after a new install" \
  "$(api localhost:8080/v1/stations/CP001)" 200

step "replace the package ocpp of an earlier version"
start_clean
install_package "${old_package}"
before="$(token)"
[[ -n "${before}" ]] || fail "the package ocpp made no token"
set_queue memory://
upgrade_package "${package}"
small_runs
equal "the token after the change of package" "$(token)" "${before}"
equal "a known station" "$(station CP001)" 101
! command -v ocpp-setup >/dev/null || fail "the package ocpp is still there"

if [[ "${package}" == *.deb ]]; then
  step "purge"
  dpkg --purge evcore-ocpp-server evcore-ocpp ocpp
  [[ ! -e /etc/ocpp ]] || fail "the purge left /etc/ocpp"
  equal "the database after a purge" "$(runuser -u postgres -- psql -d postgres \
    -XtAc "SELECT count(*) FROM pg_database WHERE datname = 'ocpp'")" 1
fi

echo "passed: ${package} ${server_package}"
