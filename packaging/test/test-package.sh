#!/usr/bin/env bash
# Tests the .deb files on a clean host: a container with systemd. PostgreSQL and
# the queue server come from the distribution, as dependencies. It needs Docker.
# test-package-vm.sh tests the .rpm files.
#
# usage: packaging/test/test-package.sh <ocpp file> <ocpp-server file> [base image]
set -euo pipefail

if [[ $# -lt 2 || $# -gt 3 || "$1" != *.deb || "$2" != *.deb ]]; then
  echo "usage: packaging/test/test-package.sh <ocpp file> <ocpp-server file> [base image]" >&2
  exit 2
fi

package="$1"
server_package="$2"
folder="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

base="${3:-debian:13}"

# One tag for each base, so tests of two bases can run at the same time.
image="ocpp-package-test:${base//[^a-z0-9.]/-}"
docker build --tag "${image}" --build-arg "BASE=${base}" \
  --file "${folder}/deb.Dockerfile" "${folder}"

# systemd needs a writable cgroup tree and its own /run.
container="$(docker run --detach --privileged --tmpfs /run --tmpfs /tmp \
  "${image}")"
trap 'docker rm --force "${container}" >/dev/null' EXIT

docker cp "${package}" "${container}:/root/ocpp.deb"
docker cp "${server_package}" "${container}:/root/ocpp-server.deb"
docker cp "${folder}/check-install.sh" "${container}:/root/check-install.sh"

for _ in $(seq 60); do
  state="$(docker exec "${container}" systemctl is-system-running 2>/dev/null || true)"
  [[ "${state}" == running || "${state}" == degraded ]] && break
  sleep 1
done

docker exec "${container}" \
  bash /root/check-install.sh "/root/ocpp.deb" "/root/ocpp-server.deb"
