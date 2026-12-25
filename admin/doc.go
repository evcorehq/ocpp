// Package admin serves the Administration API of the engine (ocppapi,
// package admin): the stations that may connect, with the security profile
// and the password of each. Every OCPP version shares it (docs/adr/0015).
//
// [Server] checks each request, keeps the stations in the registry
// ([registry.Store]) and asks the gateway link which of them are connected.
//
// The API never returns a password that the caller gave. It returns one that
// the engine made, once: the engine keeps only a salted hash (OCPP 1.6
// Security Whitepaper, A01.FR.08).
package admin
