# 0034. The gateway serves TLS only

- Status: Accepted
- Date: 2026-12-25

## Context

The gateway served one port, plain or TLS, and the two TLS files were optional
([ADR 0022](0022-closed-settings-list.md)). A plain connection sends the
password of the station and every message in clear text, and nothing proves that
the CSMS is the right one. The OCPP 1.6 Security Whitepaper calls profile 1
"Unsecured Transport with Basic Authentication".

## Decision

The gateway serves TLS only. A station connects with `wss://`.

- `OCPP_TLS_CERT_FILE` and `OCPP_TLS_KEY_FILE` are required. The gateway does
  not start without them. This changes the list of ADR 0022.
- There is no setting that turns TLS off.
- `compose.yaml` makes a root certificate and a gateway certificate on its first
  start, so the quick start still needs one command.

## Consequences

- The gateway does not serve security profile 1, because this profile has no
  TLS. A station that supports only profile 1 cannot connect.
- Profile 2 serves the same password over TLS.
- A station with profile 0 in the registry can still connect, over TLS and
  without a password. The operator chooses the profile of each station.
- The registry still knows every profile. It describes what a station must use,
  and it works with any gateway of the contract.
- The upgrade of a station from profile 1 to 2 (A05 of the whitepaper) does not
  happen here, because no station connects with profile 1.
- For the OCPP 1.6 certificate, the optional feature C-11, "Support for Security
  Profile 1", is "No". Test case TC_083 needs two security profiles, so it does
  not apply until the engine has profile 3.
- A proxy that ends TLS in front of the gateway must open a TLS connection to
  the gateway.
