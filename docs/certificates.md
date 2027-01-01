# Certificates from your own CA

In security profiles 2 and 3 the stations connect with `wss`, and the gateway
needs a certificate. This page makes it with a CA of your own, puts the CA on
the stations and moves them to profile 2.

You need Bash, OpenSSL 3, `curl` and `jq`. The commands use features that
other shells do not have.

## What the spec asks for

The rules are in "Certificate Properties": section 2.6.1 of the OCPP 1.6
Security Whitepaper, and section 1.4.1 of Part 2 A of OCPP 2.0.1 and 2.1.

| Rule | The certificate of the gateway |
| --- | --- |
| A00.FR.509 | "SHALL contain the organization name of the certificate owner in the O (`organizationName`) RDN" |
| A00.FR.510 | Its commonName is the FQDN that the stations connect to. A wildcard does not match it |
| A00.FR.502, A00.FR.503 | An RSA key has 2048 bits or more, an ECDSA key 224 bits or more |
| A00.FR.505, A00.FR.506 | The CA signs with ECDSA or RSA-PSS, and SHA-256 |
| A00.FR.511 | It has no dnsName, unless the stations reach the gateway through several network paths |
| A00.FR.317 | There are two certificates, one RSA and one ECDSA, to serve every station |

| Certificate | Fits |
| --- | --- |
| From your own CA | Yes, every rule |
| Organization-validated, from a public CA | The rules with a SHALL. It always has a dnsName |
| Domain-validated, for example from Let's Encrypt | No. It has no organizationName, and the gateway does not start with it |

## 1. Create the CA

Do steps 1 and 2 on a computer that is not the gateway. Give the FQDN of the
gateway and the name of your company:

```sh
export CSMS_HOST="csms.example.com"
export CSMS_OWNER="Example Charging"
```

The passphrase protects the keys of the CA. Keep it in your password manager:

```sh
read -rs CA_PASSPHRASE && export CA_PASSPHRASE
```

A station that supports only RSA may not be able to check an ECDSA signature,
so each algorithm has its own root:

<!-- commands: ca -->

```sh
umask 077

openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 \
    -sha256 -days 3650 -subj "/O=$CSMS_OWNER/CN=$CSMS_OWNER Root ECDSA" \
    -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -passout env:CA_PASSPHRASE -keyout ca-ecdsa.key -out ca-ecdsa.crt

openssl req -x509 -newkey rsa:3072 \
    -sigopt rsa_padding_mode:pss -sigopt rsa_pss_saltlen:digest \
    -sha256 -days 3650 -subj "/O=$CSMS_OWNER/CN=$CSMS_OWNER Root RSA" \
    -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -passout env:CA_PASSPHRASE -keyout ca-rsa.key -out ca-rsa.crt
```

Keep `ca-ecdsa.key` and `ca-rsa.key` offline. Who has them can pretend to be
your CSMS.

## 2. Issue the certificates of the gateway

<!-- commands: gateway -->

```bash
openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -noenc \
    -subj "/O=$CSMS_OWNER/CN=$CSMS_HOST" -keyout csms-ecdsa.key |
    openssl x509 -req -sha256 -days 365 -CAcreateserial \
        -CA ca-ecdsa.crt -CAkey ca-ecdsa.key -passin env:CA_PASSPHRASE \
        -extfile <(printf '%s\n' "basicConstraints=critical,CA:FALSE" \
            "keyUsage=critical,digitalSignature") \
        -out csms-ecdsa.crt

openssl req -new -newkey rsa:3072 -noenc \
    -subj "/O=$CSMS_OWNER/CN=$CSMS_HOST" -keyout csms-rsa.key |
    openssl x509 -req -sha256 -days 365 -CAcreateserial \
        -sigopt rsa_padding_mode:pss -sigopt rsa_pss_saltlen:digest \
        -CA ca-rsa.crt -CAkey ca-rsa.key -passin env:CA_PASSPHRASE \
        -extfile <(printf '%s\n' "basicConstraints=critical,CA:FALSE" \
            "keyUsage=critical,digitalSignature,keyEncipherment") \
        -out csms-rsa.crt

cat csms-ecdsa.crt csms-rsa.crt > csms.crt
cat csms-ecdsa.key csms-rsa.key > csms.key
```

`csms.crt` and `csms.key` hold both certificates and both keys. When several
operators share the engine, repeat this step for the host name of each one.

## 3. Turn on wss in the gateway

The certificate turns on TLS for the port of the stations. When some stations
still connect with `ws`, set `OCPP_STATION_TLS_LISTEN_ADDRESS`, for example to
`:9443`. This second port is then for `wss`, and the first one stays `ws`.

**Linux packages.** Copy the two files to the host. Set
`OCPP_TLS_CERT_FILE="/etc/ocpp/csms.crt"` and
`OCPP_TLS_KEY_FILE="/etc/ocpp/csms.key"` in `/etc/ocpp/ocpp.env`. Then run:

```sh
sudo install -o root -g ocpp -m 0640 csms.crt csms.key /etc/ocpp/
sudo ocpp-ctl reconfigure
```

**Docker Compose.** The gateway runs as the user 65532, which must be able to
read the key:

```sh
sudo chown 65532 csms.crt csms.key
```

Add a file `compose.tls.yaml`, and start with
`docker compose -f compose.yaml -f compose.tls.yaml up --build`:

```yaml
services:
  gateway:
    environment:
      OCPP_TLS_CERT_FILE: /tls/csms.crt
      OCPP_TLS_KEY_FILE: /tls/csms.key
    volumes:
      - ./csms.crt:/tls/csms.crt:ro
      - ./csms.key:/tls/csms.key:ro
```

When some stations still connect with `ws`, add this to the service `gateway`:

```yaml
    environment:
      OCPP_STATION_TLS_LISTEN_ADDRESS: ":9443"
    ports:
      - "9443:9443"
```

**Helm chart.** Make a Secret, and give its name to the chart:

```sh
kubectl create secret tls ocpp-stations --cert=csms.crt --key=csms.key
helm upgrade ocpp oci://ghcr.io/evcorehq/charts/ocpp \
    --reuse-values --set gateway.tlsSecret=ocpp-stations
```

The chart has one port for the stations, so this command turns `ws` off. Stations
that still use `ws` cannot connect until they use `wss`.

**Several operators.** Put the files in the folder `OCPP_TLS_CERT_DIR`, as
`<host name>.crt` and `<host name>.key`.

Check each certificate from another computer. With a second port for `wss`, set
it first, for example with `export WSS_PORT=9443`. Both commands print
`Verify return code: 0 (ok)`:

<!-- commands: check -->

```sh
openssl s_client -connect "$CSMS_HOST:${WSS_PORT:-9000}" -servername "$CSMS_HOST" \
    -verify_hostname "$CSMS_HOST" -CAfile ca-ecdsa.crt -tls1_2 \
    -cipher ECDHE-ECDSA-AES128-GCM-SHA256 </dev/null | grep "Verify return"

openssl s_client -connect "$CSMS_HOST:${WSS_PORT:-9000}" -servername "$CSMS_HOST" \
    -verify_hostname "$CSMS_HOST" -CAfile ca-rsa.crt -tls1_2 \
    -cipher AES128-GCM-SHA256 </dev/null | grep "Verify return"
```

## 4. Install the root on each station

A station needs the root before it moves to profile 2 or 3. Without it, the
station refuses the change (OCPP 1.6 Security Whitepaper, A05.FR.03, and OCPP
2.0.1 and 2.1 Part 2, A05.FR.02).

Send `ca-ecdsa.crt` to a station that supports the ECDSA cipher suites, and
`ca-rsa.crt` to one that supports only RSA. The manual of the station says
which. This works in every OCPP version, over the connection that the station
has now:

<!-- commands: install -->

```sh
curl -H "Authorization: Bearer $OCPP_API_TOKEN" -X POST \
    localhost:8080/v1/stations/CP001/commands/InstallCertificate \
    -d "$(jq -n --rawfile certificate ca-ecdsa.crt \
        '{certificateType: "CSMSRootCertificate", $certificate}')"
```

The status in the answer must be `Accepted`. In profile 1 the root crosses the
network without TLS, so someone on the way can replace it. Do it on a network
that you trust, or install the root when you put the station into service.

## 5. Move the station to profile 2

The station keeps its password. A station on profile 0 has none: give it one
first.

**OCPP 1.6.** The station reconnects by itself (A05.FR.06 and A05.FR.07):

<!-- commands: profile -->

```sh
curl -H "Authorization: Bearer $OCPP_API_TOKEN" -X POST \
    localhost:8080/v1/stations/CP001/commands/ChangeConfiguration \
    -d '{"key": "SecurityProfile", "value": "2"}'
```

OCPP 1.6 has no configuration key for the address of the CSMS. If the station
does not change `ws` to `wss` by itself, set the address as its manual says. Do
this also when `wss` has a port of its own: the station must then use that port,
for example `wss://csms.example.com:9443`.

**OCPP 2.0.1 and 2.1.** Use case A05 has three steps:

1. `SetNetworkProfile` with the `wss` address and `securityProfile` 2, in a
   free configuration slot.
2. `SetVariables` of `OCPPCommCtrlr.NetworkConfigurationPriority`, with that
   slot first.
3. `Reset`, because the station takes the new profile after a reboot.

Once the station has connected with profile 2, the core refuses a lower one
(OCPP 1.6 Security Whitepaper, A05.FR.09, and OCPP 2.0.1 and 2.1 Part 2,
A05.FR.07). Move one station first, and the others after it works.

## Profile 3

The station then has a certificate too. Its CSMS signs it: the station sends
a SignCertificate request, and the CSMS answers with `CertificateSigned`. Your CA
can be the one that signs. Give its roots to the gateway in
`OCPP_STATION_CA_FILE`, and the serial number and the owner of the station to
the core with `SetCertificateSubject`. The [README](../README.md) has the rules.

The CSMS must verify with the CA that a station certificate is still valid
(A00.FR.705 of OCPP 2.0.1 and 2.1, A00.FR.704 of the OCPP 1.6 Security
Whitepaper). For that, the gateway reads the certificate revocation lists (CRL)
of the CAs in `OCPP_STATION_CRL_FILE`. Make them with the keys of step 1, first
with no certificate in them:

<!-- commands: revocation -->

```bash
for name in ecdsa rsa; do
    touch "index-$name.txt"
    printf '%s\n' "[ca]" "default_ca = own" "[own]" \
        "database = index-$name.txt" "default_md = sha256" \
        "crl_extensions = ext" "[ext]" "authorityKeyIdentifier = keyid" \
        > "crl-$name.cnf"
    openssl ca -gencrl -config "crl-$name.cnf" -crldays 30 \
        -cert "ca-$name.crt" -keyfile "ca-$name.key" \
        -passin env:CA_PASSPHRASE -out "stations-$name.crl"
done

cat ca-ecdsa.crt ca-rsa.crt > stations-ca.crt
cat stations-ecdsa.crl stations-rsa.crl > stations.crl
```

`stations-ca.crt` is the file for `OCPP_STATION_CA_FILE`, and `stations.crl` the
one for `OCPP_STATION_CRL_FILE`. The gateway does not start with only one of
them.

To revoke a certificate, use the names of the CA that signed it, here `ecdsa`:

```sh
openssl ca -config crl-ecdsa.cnf -cert ca-ecdsa.crt -keyfile ca-ecdsa.key \
    -passin env:CA_PASSPHRASE -revoke station.crt
```

Then make the lists again, and replace the file. The gateway reads it again by
itself. It refuses the next connection with that certificate, and does not end
an open one: send a `Reset` to end it.

## Renew

- **The certificate of the gateway**, each year: repeat step 2 and replace the
  files. The gateway reads `OCPP_TLS_CERT_DIR` again by itself. For
  `OCPP_TLS_CERT_FILE`, restart it. The stations need no change, because the
  root is the same.
- **The revocation lists**, before their 30 days end: run the commands of
  profile 3 again, and replace `stations.crl`. With a list that is too old, the
  gateway refuses every new connection of profile 3.
- **The root**, before its ten years end: make a new one, install it on every
  station, and only then replace the certificate of the gateway. A station with
  `AdditionalRootCertificateCheck` takes only a new root that the old root
  signed (OCPP 1.6 Security Whitepaper, M05.FR.09).

## When a station does not connect

| The station or the gateway says | Cause |
| --- | --- |
| `no organizationName in the subject (A00.FR.509)` | The certificate is domain-validated, or was made without `O=` |
| Unknown CA, or `InvalidCentralSystemCertificate` | The station does not have the root of this algorithm. Install the other one too |
| `no current revocation list` | `OCPP_STATION_CRL_FILE` has no list of the CA that signed the station certificate, or the list is too old. Make a new one |
| The name does not match | The commonName is not the host name in the address of the station. Some TLS libraries read only the dnsName. Such a station does not follow A00.FR.412: ask its manufacturer |
| No common cipher suite | The file has only one of the two certificates |
