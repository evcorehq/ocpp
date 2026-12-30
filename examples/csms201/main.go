// Command csms201 is a whole CSMS for OCPP 2.0.1 in one process, without a
// database. It accepts each Charging Station, and each IdToken that comes
// without a contract certificate.
//
// Copy it to start your own: put your business answers in decider.go, and
// replace memstore with a store that keeps its data. It checks no password and
// has no TLS, so do not open it to the internet as it is.
//
//	go run github.com/evcorehq/ocpp/examples/csms201@latest
//
// Then connect a Charging Station to ws://localhost:9000/CS001. The
// subprotocol is ocpp2.0.1. The flag -listen changes the address.
package main

import (
	"flag"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"
)

// readHeaderTimeout ends a connection that sends no HTTP request.
const readHeaderTimeout = 10 * time.Second

func main() {
	listen := flag.String("listen", "localhost:9000", "address to listen on")

	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	//nolint:exhaustruct_v5 // The other fields keep the net/http defaults.
	server := &http.Server{
		Addr:              *listen,
		Handler:           newHandler(logger, business{}),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	logger.Info("listening", "address", *listen)

	log.Fatal(server.ListenAndServe())
}
