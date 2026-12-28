# operator

```go
import "github.com/evcorehq/ocpp/operator"
```

Package operator holds the operators of the engine: the companies that run the
stations ([ADR
0040](https://github.com/evcorehq/ocpp/blob/main/docs/adr/0040-operators.md)).
Every station belongs to one operator, and its identity is unique for that
operator.

The engine always has the [Default] operator. A self-hosted engine needs no
other one.

An operator has a [Slug]: the form of its name that is valid in a host name. Its
stations connect to that subdomain, so the slug never changes. [NewSlug] makes a
slug from a name, and [ParseSlug] checks one.

Each operator has its own API token, which selects the operator in every API.
The [Store] keeps only the [TokenHash]. The PostgreSQL store is in package
postgres; [Memory] is the store in memory.

## Example

The stations of the operator connect to energia-sur-s-l.\<domain>.

```go
slug, err := operator.NewSlug("Energía Sur S.L.")
if err != nil {
    fmt.Println(err)

    return
}

fmt.Println(slug)
```

Output:

```text
energia-sur-s-l
```

## Reference

| Name | What it is |
| --- | --- |
| [`NewID`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#NewID) | NewID returns the id of a new operator: a random UUID (RFC 9562 section 5.4). |
| [`NewToken`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#NewToken) | NewToken returns a new API token: 64 hexadecimal digits. |
| [`Memory`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Memory) | Memory is a Store in memory, for tests and for projects that embed the engine. |
| [`NewMemory`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#NewMemory) | NewMemory returns a store with the default operator, which has no API token yet. |
| [`Operator`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Operator) | Operator is a company that runs stations. |
| [`Default`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Default) | Default returns the operator that every engine has. |
| [`Slug`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Slug) | Slug is the form of the name of an operator that is valid in a host name: one label (RFC 1123 section 2.1), in lower case. |
| [`NewSlug`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#NewSlug) | NewSlug returns the slug of a name, for example "energia-sur-s-l" for "Energía Sur S.L.". |
| [`ParseSlug`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#ParseSlug) | ParseSlug returns text as a slug, or ErrInvalidSlug. |
| [`DefaultSlug`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#DefaultSlug) | DefaultSlug is the slug of the operator that every engine has. |
| [`Store`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Store) | Store keeps the operators. |
| [`TokenHash`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#TokenHash) | TokenHash is the SHA-256 hash of an API token. |
| [`HashToken`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#HashToken) | HashToken returns the hash of token. |
| [`DefaultID`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#DefaultID) | DefaultID is the id of the operator that every engine has. |
| [`ErrUnknown`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#ErrUnknown) | ErrUnknown reports that no operator has the id, the slug or the token. |
| [`ErrSlugTaken`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#ErrSlugTaken) | ErrSlugTaken reports that another operator has the slug. |
| [`ErrHasStations`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#ErrHasStations) | ErrHasStations reports an operator that cannot be deleted, because it still has stations. |
| [`ErrInvalidSlug`](https://pkg.go.dev/github.com/evcorehq/ocpp/operator#ErrInvalidSlug) | ErrInvalidSlug reports a text that is not a slug, or a name that gives none. |

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/evcorehq/ocpp/operator).
This package is part of [`ocpp`](../README.md).

_This file comes from the Go source: change the package comment or the example,
then run `make readmes`._

[Default]: https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Default
[Memory]: https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Memory
[NewSlug]: https://pkg.go.dev/github.com/evcorehq/ocpp/operator#NewSlug
[ParseSlug]: https://pkg.go.dev/github.com/evcorehq/ocpp/operator#ParseSlug
[Slug]: https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Slug
[Store]: https://pkg.go.dev/github.com/evcorehq/ocpp/operator#Store
[TokenHash]: https://pkg.go.dev/github.com/evcorehq/ocpp/operator#TokenHash
