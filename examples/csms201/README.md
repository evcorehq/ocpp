# csms201

```sh
go install github.com/evcorehq/ocpp/examples/csms201@latest
```

Command csms201 is a whole CSMS for OCPP 2.0.1 in one process, without a
database. It accepts each Charging Station, and each IdToken that comes without
a contract certificate.

Copy it to start your own: put your business answers in decider.go, and replace
memstore with a store that keeps its data. It checks no password and has no TLS,
so do not open it to the internet as it is.

```text
go run github.com/evcorehq/ocpp/examples/csms201@latest
```

Then connect a Charging Station to ws://localhost:9000/CS001. The subprotocol is
ocpp2.0.1. The flag -listen changes the address.

This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._
