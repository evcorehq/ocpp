#!/usr/bin/env bats

# docs/certificates.md tells an operator how to make the certificate of the
# gateway. These tests run its commands.

bats_require_minimum_version 1.5.0

# commands prints the shell block of the guide with the given name.
commands() {
  awk -v marker="<!-- commands: $1 -->" '
    $0 == marker { found = 1; next }
    found && /^```(sh|bash)$/ { inside = 1; next }
    inside && /^```$/ { exit }
    inside
  ' "${BATS_TEST_DIRNAME}/../docs/certificates.md"
}

setup_file() {
  export CSMS_HOST="csms.example.com"
  export CSMS_OWNER="Example Charging"
  export CA_PASSPHRASE="only for this test"

  cd "${BATS_FILE_TMPDIR}"
  commands ca > ca.sh
  commands gateway > gateway.sh
  commands revocation > revocation.sh
  [ -s ca.sh ]
  [ -s gateway.sh ]
  [ -s revocation.sh ]
  bash -euo pipefail ca.sh
  bash -euo pipefail gateway.sh
  bash -euo pipefail revocation.sh
}

setup() {
  cd "${BATS_FILE_TMPDIR}"
}

@test "each root signs a certificate for the host name" {
  for algorithm in ecdsa rsa; do
    run -0 openssl verify -CAfile "ca-${algorithm}.crt" \
      -verify_hostname "${CSMS_HOST}" "csms-${algorithm}.crt"
  done
}

@test "every certificate names its owner (A00.FR.509)" {
  for certificate in ca-ecdsa ca-rsa csms-ecdsa csms-rsa; do
    run -0 openssl x509 -in "${certificate}.crt" -noout -subject -nameopt RFC2253
    [[ "${output}" == *"O=${CSMS_OWNER}"* ]]
  done
}

@test "the CA signs with ECDSA and RSA-PSS (A00.FR.505)" {
  run -0 openssl x509 -in csms-ecdsa.crt -noout -text
  [[ "${output}" == *"ecdsa-with-SHA256"* ]]
  run -0 openssl x509 -in csms-rsa.crt -noout -text
  [[ "${output}" == *"rsassaPss"* ]]
}

@test "the certificates have no dnsName (A00.FR.511)" {
  for algorithm in ecdsa rsa; do
    run -0 openssl x509 -in "csms-${algorithm}.crt" -noout -text
    [[ "${output}" != *"Subject Alternative Name"* ]]
  done
}

@test "a root fits in InstallCertificate of OCPP 1.6 (5500 characters)" {
  for algorithm in ecdsa rsa; do
    [ "$(wc -c < "ca-${algorithm}.crt")" -le 5500 ]
  done
}

@test "the revocation lists have version 2, which the gateway needs" {
  for algorithm in ecdsa rsa; do
    run -0 openssl crl -in "stations-${algorithm}.crl" -noout -text
    [[ "${output}" == *"Version 2 "* ]]
  done
}
