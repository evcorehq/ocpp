// Command csms16 is a whole Central System for OCPP 1.6 in one process,
// without a database. It accepts each Charge Point and each idTag.
//
// Copy it to start your own: put your business answers in decider.go, and
// replace memstore with a store that keeps its data. It checks no password and
// has no TLS, so do not open it to the internet as it is.
//
//	go run github.com/evcorehq/ocpp/examples/csms16@latest
//
// Then connect a Charge Point to ws://localhost:9000/CS001. The
// subprotocol is ocpp1.6. The flag -listen changes the address.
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
