#!/usr/bin/env bash
# Makes the TLS files of the gateway for compose.yaml. It does nothing when
# the directory holds a certificate already.
#
# Usage: GATEWAY_HOST=<host name> scripts/make-certificates.sh <directory>
#
#   ca.pem        the root certificate, for the stations
#   gateway.pem   an RSA and an ECDSA certificate for GATEWAY_HOST
#   gateway.key   the private keys of both
#
# The private key of the root certificate is deleted, so nobody can sign
# another certificate with it.
set -euo pipefail

dir="${1:?usage: make-certificates.sh <directory>}"
host="${GATEWAY_HOST:-localhost}"
days=825
# The user of the gateway image.
owner=65532

if [[ -s "${dir}/gateway.pem" ]]; then
  echo "keep ${dir}/gateway.pem"
  exit 0
fi

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

openssl req -x509 -newkey rsa:3072 -nodes -sha256 -days "${days}" \
  -subj "/O=ocpp/CN=ocpp gateway root" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -keyout "${work}/ca.key" -out "${work}/ca.pem" 2>/dev/null

name=DNS
if [[ "${host}" =~ ^[0-9.]+$ || "${host}" == *:* ]]; then
  name=IP
fi

cat >"${work}/extensions" <<EXTENSIONS
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth
subjectAltName=${name}:${host}
EXTENSIONS

# The commonName is the host name of the CSMS (A00.FR.510).
sign() {
  openssl req -new -nodes "$@" -subj "/O=ocpp/CN=${host}" \
    -keyout "${work}/one.key" -out "${work}/one.csr" 2>/dev/null
  openssl x509 -req -sha256 -days "${days}" -in "${work}/one.csr" \
    -CA "${work}/ca.pem" -CAkey "${work}/ca.key" \
    -set_serial "0x$(openssl rand -hex 16)" \
    -extfile "${work}/extensions" 2>/dev/null >>"${work}/gateway.pem"
  cat "${work}/one.key" >>"${work}/gateway.key"
}

sign -newkey rsa:3072
sign -newkey ec -pkeyopt ec_paramgen_curve:P-256

# gateway.pem comes last: it marks the files as complete.
install -m 644 "${work}/ca.pem" "${dir}/ca.pem"
install -m 400 "${work}/gateway.key" "${dir}/gateway.key"
if [[ "$(id -u)" == 0 ]]; then
  chown "${owner}" "${dir}/gateway.key"
fi
install -m 644 "${work}/gateway.pem" "${dir}/gateway.pem"
echo "made certificates for ${host} in ${dir}"
