//go:build !functional && !integration

package registry_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/registry"
)

func ExampleMemory() {
	// Security profile 2: TLS with Basic Authentication.
	const tlsBasicAuth = 2

	var store registry.Memory

	ctx := context.Background()

	err := store.Save(ctx, registry.Station{
		Identity:        "CS001",
		Subprotocol:     "ocpp1.6",
		SecurityProfile: tlsBasicAuth,
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	station, err := store.Station(ctx, "CS001")
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(station.Subprotocol, station.SecurityProfile)

	_, err = store.Station(ctx, "CS404")
	fmt.Println(errors.Is(err, registry.ErrUnknownStation))
	// Output:
	// ocpp1.6 2
	// true
}
