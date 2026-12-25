// Package apiserver serves the APIs of the core on one address, in three
// forms (docs/adr/0014, docs/adr/0024):
//
//   - gRPC: the services that the program registered on its [grpc.Server].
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
// The server refuses a request that a web page of another site sends,
// because the API has no client authentication (Proposal).
package apiserver
