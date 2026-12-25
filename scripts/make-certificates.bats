#!/usr/bin/env bats
# Tests of make-certificates.sh. They need openssl.

setup() {
  script="${BATS_TEST_DIRNAME}/make-certificates.sh"
  dir="${BATS_TEST_TMPDIR}/tls"
  mkdir -p "${dir}"
}

@test "without a directory it fails" {
  run "${script}"
  [ "${status}" -ne 0 ]
}

@test "the root certificate signs both certificates of the host" {
  GATEWAY_HOST=csms.example.com run "${script}" "${dir}"
  [ "${status}" -eq 0 ]

  [ "$(grep -c 'BEGIN CERTIFICATE' "${dir}/gateway.pem")" -eq 2 ]
  [ "$(grep -c 'BEGIN PRIVATE KEY' "${dir}/gateway.key")" -eq 2 ]

  csplit -s -f "${dir}/one" "${dir}/gateway.pem" '/BEGIN CERTIFICATE/' '{1}'
  for file in "${dir}/one01" "${dir}/one02"; do
    openssl verify -CAfile "${dir}/ca.pem" \
      -verify_hostname csms.example.com "${file}"
  done
}

@test "an IP address goes into the certificate as an IP address" {
  GATEWAY_HOST=192.0.2.7 run "${script}" "${dir}"
  [ "${status}" -eq 0 ]
  openssl verify -CAfile "${dir}/ca.pem" -verify_ip 192.0.2.7 \
    "${dir}/gateway.pem"
}

@test "only the owner reads the private keys, and the root key is gone" {
  run "${script}" "${dir}"
  [ "$(stat -c %a "${dir}/gateway.key")" = 400 ]
  [ "$(ls "${dir}")" = "$(printf 'ca.pem\ngateway.key\ngateway.pem')" ]
}

@test "a second run keeps the files" {
  "${script}" "${dir}"
  before="$(cksum "${dir}"/*)"
  run "${script}" "${dir}"
  [ "${status}" -eq 0 ]
  [ "$(cksum "${dir}"/*)" = "${before}" ]
}
