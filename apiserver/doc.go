// Package apiserver serves the APIs of the core on one address, in three
// forms (docs/adr/0014, docs/adr/0024):
//
//   - gRPC: the services that the program registered on its [Services].
//   - REST, under /v1/: the same services through grpc-gateway. The OpenAPI
//     document is at /openapi.json.
//   - MCP, at /mcp: the tools of package github.com/evcorehq/ocppapi/mcp, over
//     the Streamable HTTP transport, without sessions.
//
// A gRPC client speaks HTTP/2 from its first byte, so the first bytes of a
// connection tell whether it goes to the gRPC server or to the HTTP/1.1
// server of REST and MCP. These two call the gRPC server over a connection
// inside the process, so an operation gives the same answer in every form.
//
// Each request sends the token of the API as "Authorization: Bearer <token>"
// (docs/adr/0034). Only the gRPC health service needs none. The token selects
// the implementation of each service: [Access] finds the Services of the
// operator behind the token (docs/adr/0040). A service that they do not have
// answers PERMISSION_DENIED. [OneToken] is the Access for a server with one
// token. The server also refuses a request that a web page of another site
// sends.
//
// [Telemetry] records each request (docs/adr/0037). A client with the token can
// send a traceparent, and the request is then part of its trace. An event
// stream is recorded until its first event only.
//
// [TLSConfig] is the configuration of a listener with TLS.
package apiserver
