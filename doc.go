// Package ocpp is the core of the evcore OCPP engine, a pure OCPP engine
// for the CSMS side of OCPP 1.6, 2.0.1 and 2.1.
//
// The core is composition only. It reads the settings, runs the database
// migrations, keeps the station registry, serves the gateway contract and
// the Administration API, and picks the version engine for each station by
// the websocket subprotocol. It knows no OCPP message name: the version
// engines ocpp16, ocpp201 and ocpp21 do.
//
// The core opens no websocket. The gateway program holds the station
// sockets and talks to the core through the gateway contract, over a queue
// keyed by station id. The core holds no state in memory: the session state
// lives in PostgreSQL, so core instances can start and stop without touching
// a station's connection.
//
// The engine is not a CSMS. Business answers come from the CSMS through the
// Decider. With no Decider, the engine sends the answer the spec defines for
// each message.
//
// The design and its decisions are in docs/design.md and docs/adr of the
// repository.
package ocpp
