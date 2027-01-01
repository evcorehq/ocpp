#!/usr/bin/env bash
# Tests the .deb files on a clean host: a container with systemd. PostgreSQL and
# the queue server come from the distribution, as dependencies. It needs Docker.
# test-package-vm.sh tests the .rpm files.
#
# usage: packaging/test/test-package.sh <evcore-ocpp file> <evcore-ocpp-server file> [base image]
set -euo pipefail

if [[ $# -lt 2 || $# -gt 3 || "$1" != *.deb || "$2" != *.deb ]]; then
  echo "usage: packaging/test/test-package.sh <evcore-ocpp file> <evcore-ocpp-server file> [base image]" >&2
  exit 2
fi

package="$1"
server_package="$2"
folder="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

base="${3:-debian:13}"

# The last release with the old name of the package (ADR 0053).
old_package="$(mktemp --suffix=.deb)"
trap 'rm -f "${old_package}"' EXIT
curl --fail --silent --show-error --location --retry 3 --output "${old_package}" \
  https://github.com/evcorehq/ocpp/releases/download/v0.11.1/ocpp_0.11.1_linux_amd64.deb

# One tag for each base, so tests of two bases can run at the same time.
image="ocpp-package-test:${base//[^a-z0-9.]/-}"
docker build --tag "${image}" --build-arg "BASE=${base}" \
  --file "${folder}/deb.Dockerfile" "${folder}"

# systemd needs a writable cgroup tree and its own /run.
container="$(docker run --detach --privileged --tmpfs /run --tmpfs /tmp \
  "${image}")"
trap 'docker rm --force "${container}" >/dev/null; rm -f "${old_package}"' EXIT

docker cp "${package}" "${container}:/root/ocpp.deb"
docker cp "${server_package}" "${container}:/root/ocpp-server.deb"
docker cp "${old_package}" "${container}:/root/ocpp-old.deb"
docker cp "${folder}/check-install.sh" "${container}:/root/check-install.sh"

for _ in $(seq 60); do
  state="$(docker exec "${container}" systemctl is-system-running 2>/dev/null || true)"
  [[ "${state}" == running || "${state}" == degraded ]] && break
  sleep 1
done

docker exec "${container}" \
  bash /root/check-install.sh "/root/ocpp.deb" "/root/ocpp-server.deb" \
  /root/ocpp-old.deb
