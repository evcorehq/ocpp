# 0047. The security profiles of OCPP 2.0.1 and 2.1

- Status: Accepted
- Date: 2027-01-01

## Context

OCPP 2.0.1 and 2.1 define the security profiles 1, 2 and 3 (Part 2, section
A 1.3). The name "profile 0" is ours: no security. The spec says about it: "In
some cases (e.g. lab installations, test setups, etc.) one might prefer to use
OCPP 2.0.1 without implementing security. While this is possible, it is NOT
considered a valid OCPP 2.0.1 implementation." Part 2 of OCPP 2.1 says the same.
The engine took such a station without a word.

OCPP 1.6 is different: its security comes from a later whitepaper, so a Charge
Point without it is valid.

The spec also has one way down. A station MAY go from profile 3 to profile 2 when
its variable `AllowSecurityProfileDowngrade` is true (A00.FR.005). The same
requirement calls a lower profile "for security reasons, not recommended". No
requirement obliges the CSMS to offer it.

## Decision

- The core refuses a station of OCPP 2.0.1 or 2.1 on profile 0 with HTTP 401, and
  logs why.
- The setting `OCPP_ALLOW_SECURITY_PROFILE_0` of the core lets such a station
  connect. It is for labs and test setups. The default is `false`.
- OCPP 1.6 does not change: profile 0 stays allowed.
- The engine never sends a change from profile 3 to profile 2. It also refuses a
  command of the CSMS that asks for a lower profile, in every version.

## Consequences

- This breaks an install with stations of OCPP 2.x on profile 0. Connections that
  are open stay open until they close. Before the update, move each station to a
  higher profile:
  1. Set a password on the station itself, and the same one in the core with
     `SetAuthorizationKey`.
  2. Set the profile. With commands of the CSMS, the core takes the new profile
     when the station connects with it.
     [Certificates from your own CA](../certificates.md) has the steps for
     profile 2. When you set the profile on the station itself, also set it in
     the core, with `SetSecurityProfile`.
- For a station that can't move, turn the setting on.
- It is the first setting that changes what the engine allows, not only its
  infrastructure. [ADR 0022](0022-closed-settings-list.md) names it as the one
  exception.
- An operator that must move a station from profile 3 to 2 first sets the same
  password on the station and in the core, because a station on profile 3 can have
  none. Then the operator changes the profile on the station itself, and in the
  core with `SetSecurityProfile` of the Administration API.
