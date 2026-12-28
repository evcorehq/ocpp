# registry

```go
import "github.com/evcorehq/ocpp/registry"
```

Package registry holds the station registry of the core: the stations the engine
knows, with the facts it needs before a version engine takes over.

The registry is shared by all OCPP versions, so it uses no version's types. A
station is a Charge Point in OCPP 1.6 and a Charging Station in OCPP 2.0.1 and
2.1; the registry calls both a station. Its key is the identity from the last
segment of the websocket URL path (OCPP-J 1.6 and 2.x, section 3.1.1). The
caller checks the identity with the OCPP-J library of the station's version
before it reaches the registry.

The registry stores no idTag and no business data: those stay with the CSMS
(docs/adr/0002, docs/adr/0016).

A station connects only when [Station.Admit] lets it. Its security profile
decides what it must show (OCPP 1.6 Security Whitepaper, section 2): nothing in
profile 0, a password in profiles 1 and 2, and a client certificate in profile 3.
The registry keeps a salted hash of the password, never the password
(A01.FR.08).

[Memory] is the store in memory. Package postgres holds the store of the core
program.

## Example

Add a station with security profile 1 and check its connection requests.

```go
key, err := ocppsecurity.ParseAuthorizationKey(
    "30313233343536373839414243444546",
)
if err != nil {
    fmt.Println(err)

    return
}

hash, err := key.Hash()
if err != nil {
    fmt.Println(err)

    return
}

station := registry.New("CS001").
    SetProfile(ocppsecurity.ProfileBasic).SetKey(hash)

_, err = station.Admit(registry.Request{
    Identity:      "CS001",
    Authorization: "Basic Q1MwMDE6MDEyMzQ1Njc4OUFCQ0RFRg==",
    Certificate:   nil,
    TLS:           false,
})
fmt.Println(err)

_, err = station.Admit(registry.Request{
    Identity: "CS001", Authorization: "", Certificate: nil, TLS: false,
})
fmt.Println(errors.Is(err, registry.ErrRefused))
```

Output:

```text
<nil>
true
```

## Reference

| Name | What it is |
| --- | --- |
| [`KeyChange`](https://pkg.go.dev/github.com/evcorehq/ocpp/registry#KeyChange) | KeyChange is a new password on its way to the station. |
| [`Memory`](https://pkg.go.dev/github.com/evcorehq/ocpp/registry#Memory) | Memory is a Store in memory, for tests and for projects that embed the engine. |
| [`ProfileChange`](https://pkg.go.dev/github.com/evcorehq/ocpp/registry#ProfileChange) | ProfileChange is a new security profile on its way to the station. |
| [`Request`](https://pkg.go.dev/github.com/evcorehq/ocpp/registry#Request) | Request is what a connection request of a station shows. |
| [`Station`](https://pkg.go.dev/github.com/evcorehq/ocpp/registry#Station) | Station is one station that may connect. |
| [`New`](https://pkg.go.dev/github.com/evcorehq/ocpp/registry#New) | New returns a station with security profile 0 and no password. |
| [`Store`](https://pkg.go.dev/github.com/evcorehq/ocpp/registry#Store) | Store keeps the registry. |
| [`ErrUnknownStation`](https://pkg.go.dev/github.com/evcorehq/ocpp/registry#ErrUnknownStation) | ErrUnknownStation reports that the registry has no station with the given identity. |
| [`ErrStationExists`](https://pkg.go.dev/github.com/evcorehq/ocpp/registry#ErrStationExists) | ErrStationExists reports that the registry already has a station with the given identity. |
| [`ErrRefused`](https://pkg.go.dev/github.com/evcorehq/ocpp/registry#ErrRefused) | ErrRefused reports a connection request that does not match the security profile or the password of the station. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/registry).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Memory]: https://pkg.go.dev/github.com/evcorehq/ocpp/registry#Memory
[Station.Admit]: https://pkg.go.dev/github.com/evcorehq/ocpp/registry#Station.Admit
