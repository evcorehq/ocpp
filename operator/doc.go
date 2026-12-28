// Package operator holds the operators of the engine: the companies that run
// the stations ([ADR 0040]). Every station belongs to one operator, and its
// identity is unique for that operator.
//
// The engine always has the [Default] operator. A self-hosted engine needs no
// other one.
//
// An operator has a [Slug]: the form of its name that is valid in a host name.
// Its stations connect to that subdomain, so the slug never changes. [NewSlug]
// makes a slug from a name, and [ParseSlug] checks one.
//
// Each operator has its own API token, which selects the operator in every API.
// The [Store] keeps only the [TokenHash]. The PostgreSQL store is in package
// postgres; [Memory] is the store in memory.
//
// [ADR 0040]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0040-operators.md
package operator
