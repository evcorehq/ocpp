#!/usr/bin/env bash
# Installs, upgrades and removes the packages on this host, and connects a
# station. test-package.sh runs it in a container and test-package-vm.sh on a
# virtual machine: it deletes the database of the engine, so never run it on a
# host you need.
#
# usage: check-install.sh <ocpp package> <ocpp-server package>
set -euo pipefail

package="$1"
server_package="$2"
settings=/etc/ocpp/ocpp.env

case "${package}" in
  *.deb)
    install_package() { dpkg -i "$@"; }
    upgrade_package() { dpkg -i "$@"; }
    install_with_dependencies() {
      DEBIAN_FRONTEND=noninteractive apt-get install -y "$@"
    }
    remove_packages() { dpkg -r ocpp-server ocpp; }
    ;;
  *.rpm)
    install_package() { rpm -i "$@"; }
    upgrade_package() { rpm -U --replacepkgs "$@"; }
    install_with_dependencies() { dnf install -y "$@"; }
    remove_packages() { rpm -e ocpp-server ocpp; }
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

services_run() {
  systemctl is-active --quiet ocpp-queue.service || fail "the queue does not run"
  systemctl is-active --quiet ocpp.service || fail "the core does not run"
  systemctl is-active --quiet ocpp-gateway.service \
    || fail "the gateway does not run"
}

step "install ocpp alone"
output="$(install_package "${package}" 2>&1)" || fail "install: ${output}"
[[ "${output}" == *"install the package ocpp-server"* ]] \
  || fail "the install does not name ocpp-server: ${output}"
systemctl is-active --quiet ocpp.service && fail "the core runs"
output="$(ocpp-setup 2>&1)" && fail "ocpp-setup works without PostgreSQL"
[[ "${output}" == *"no PostgreSQL answers on this host"* ]] \
  || fail "ocpp-setup does not say that PostgreSQL is missing: ${output}"

step "install ocpp-server, with PostgreSQL and the queue server"
install_with_dependencies "${server_package}"
services_run

step "ocpp-setup without a queue server"
server="$(command -v valkey-server || command -v redis-server)"
mv "${server}" /root/queue-server
output="$(ocpp-setup 2>&1)" && fail "ocpp-setup works without a queue server"
mv /root/queue-server "${server}"
[[ "${output}" == *"no Valkey or Redis on this host"* ]] \
  || fail "ocpp-setup does not say that the queue server is missing: ${output}"

step "remove, then install both at once"
remove_packages
rm -rf "${settings}"
runuser -u postgres -- psql -d postgres -c 'DROP DATABASE ocpp' \
  -c 'DROP ROLE ocpp'
install_package "${package}" "${server_package}"
services_run
equal "mode of the settings" "$(stat -c '%a %U %G' "${settings}")" "640 root ocpp"
equal "length of the token" "$(token | tr -d '\n' | wc -c)" 64
equal "create a station" \
  "$(api -X POST localhost:8080/v1/stations -d '{"stationId":"CP001"}')" 200
equal "a request without the token" \
  "$(curl -s -o /dev/null -w '%{http_code}' localhost:8080/v1/stations/CP001)" 401
equal "a known station" "$(station CP001)" 101
equal "an unknown station" "$(station NOPE)" 404

address="$(hostname -I | awk '{print $1}')"
curl --silent --max-time 3 "http://${address}:8080/" >/dev/null \
  && fail "the API answers on ${address}, not only on this host"

pid="$(systemctl show --property MainPID --value ocpp-gateway.service)"
grep -qzE '^OCPP_(API_TOKEN|DATABASE_URL)=' "/proc/${pid}/environ" \
  && fail "the gateway has the API token or the database"

runuser -u nobody -- test -S /run/ocpp-queue/queue.sock \
  && fail "another user can reach the queue"

step "upgrade from a version without a queue server"
systemctl disable --quiet --now ocpp-queue.service
sed -i '/^OCPP_QUEUE_URL=/d' "${settings}"
upgrade_package "${package}" "${server_package}"
services_run
equal "mode of the settings" "$(stat -c '%a %U %G' "${settings}")" "640 root ocpp"
equal "a known station" "$(station CP001)" 101

step "upgrade"
before="$(token)"
core="$(systemctl show --property MainPID --value ocpp.service)"
upgrade_package "${package}" "${server_package}"
services_run
equal "the token after an upgrade" "$(token)" "${before}"
[[ "$(systemctl show --property MainPID --value ocpp.service)" != "${core}" ]] \
  || fail "the upgrade did not restart the core"

step "restart"
systemctl is-enabled --quiet ocpp-queue.service ocpp.service ocpp-gateway.service \
  || fail "the services do not start with the host"

step "remove"
remove_packages
systemctl is-active --quiet ocpp-gateway.service && fail "the gateway runs"
equal "the token after a removal" "$(token)" "${before}"

step "install again: the station is still there"
# On Red Hat, the install also starts a PostgreSQL that the administrator left off.
[[ "${package}" == *.deb ]] || systemctl disable --quiet --now postgresql.service
install_package "${package}" "${server_package}"
services_run
equal "the station after a new install" \
  "$(api localhost:8080/v1/stations/CP001)" 200

if [[ "${package}" == *.deb ]]; then
  step "purge"
  dpkg --purge ocpp-server ocpp
  [[ ! -e /etc/ocpp ]] || fail "the purge left /etc/ocpp"
  equal "the database after a purge" "$(runuser -u postgres -- psql -d postgres \
    -XtAc "SELECT count(*) FROM pg_database WHERE datname = 'ocpp'")" 1
fi

echo "passed: ${package} ${server_package}"
