#!/usr/bin/env bash
# Tests a package on a clean host: a container with systemd and PostgreSQL
# 19. It needs Docker.
#
# usage: packaging/test/test-package.sh <package file> [base image]
set -euo pipefail

if [[ $# -lt 1 || $# -gt 2 ]]; then
  echo "usage: packaging/test/test-package.sh <package file> [base image]" >&2
  exit 2
fi

package="$1"
folder="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

case "${package}" in
  *.deb) format=deb base="${2:-debian:13}" postgresql=postgresql ;;
  *.rpm) format=rpm base="${2:-rockylinux/rockylinux:9}" postgresql=postgresql-19 ;;
  *) echo "not a .deb or .rpm file: ${package}" >&2; exit 2 ;;
esac

# One tag for each base, so tests of two bases can run at the same time.
image="ocpp-package-test:${base//[^a-z0-9.]/-}"
docker build --tag "${image}" --build-arg "BASE=${base}" \
  --file "${folder}/${format}.Dockerfile" "${folder}"

# systemd needs a writable cgroup tree and its own /run.
container="$(docker run --detach --privileged --tmpfs /run --tmpfs /tmp \
  "${image}")"
trap 'docker rm --force "${container}" >/dev/null' EXIT

docker cp "${package}" "${container}:/root/ocpp.${format}"
docker cp "${folder}/check-install.sh" "${container}:/root/check-install.sh"

for _ in $(seq 60); do
  state="$(docker exec "${container}" systemctl is-system-running 2>/dev/null || true)"
  [[ "${state}" == running || "${state}" == degraded ]] && break
  sleep 1
done

if [[ "${format}" == rpm ]]; then
  # The PostgreSQL packages for Enterprise Linux create no database cluster.
  docker exec "${container}" /usr/pgsql-19/bin/postgresql-19-setup initdb
  docker exec "${container}" systemctl start postgresql-19
fi

docker exec "${container}" \
  bash /root/check-install.sh "/root/ocpp.${format}" "${postgresql}"
