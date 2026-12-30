#!/usr/bin/env bats

# compose.yaml builds the gateway from a commit, and the packages and images
# build it from go.mod. Both must be the same gateway.

@test "compose.yaml builds the gateway of go.mod" {
  cd "${BATS_TEST_DIRNAME}/.."
  module=github.com/evcorehq/ocppgateway
  version="$(go list -m -f '{{.Version}}' "${module}")"
  want="$(go mod download -json "${module}@${version}" \
    | sed -n 's/.*"Hash": "\([0-9a-f]\{40\}\)".*/\1/p')"
  got="$(sed -n 's/.*ocppgateway\.git#\([0-9a-f]\{40\}\)".*/\1/p' compose.yaml)"
  [ -n "${want}" ]
  [ "${got}" = "${want}" ]
}
