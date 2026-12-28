# mask

```go
import "github.com/evcorehq/ocpp/internal/mask"
```

Only this module can import this package.

Package mask writes payloads for the traces, with every password, token and key
shown as "\*\*\*" ([ADR
0038](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0038-payloads-in-traces.md)).

It fails closed. What it cannot read, it does not show: [JSON] gives only the
size of data that is not JSON, and [Arguments] hides every argument of a query
that names a secret.

## Example

A trace shows the payload without its secrets. Data that is not JSON gives only
its size.

```go
fmt.Println(mask.JSON([]byte(
    `{"vendorName":"Acme","password":"correct horse"}`,
)))
fmt.Println(mask.JSON([]byte("password=correct horse")))
```

Output:

```text
{"password":"***","vendorName":"Acme"}
[22 bytes that are not JSON]
```

## Reference

| Name | What it is |
| --- | --- |
| [`Arguments`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/mask#Arguments) | Arguments returns the arguments of a query with their secrets masked. |
| [`JSON`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/mask#JSON) | JSON returns data with its secrets masked. |
| [`Hidden`](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/mask#Hidden) | Hidden stands in place of a secret. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/internal/mask).
This package is part of [`ocpp`](../../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Arguments]: https://pkg.go.dev/github.com/evcorehq/ocpp/internal/mask#Arguments
[JSON]: https://pkg.go.dev/github.com/evcorehq/ocpp/internal/mask#JSON
