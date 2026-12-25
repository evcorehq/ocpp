//go:build !functional && !integration

package registry_test

import (
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/registry"
	"github.com/evcorehq/ocppsecurity"
)

// Add a station with security profile 1 and check its connection requests.
func ExampleStation_Admit() {
	key, err := ocppsecurity.ParseAuthorizationKey(
		"30313233343536373839414243444546",
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	hash, err := key.Hash()
	if err != nil {
		fmt.Println(err)

		return
	}

	station := registry.New("CS001").
		SetProfile(ocppsecurity.ProfileBasic).SetKey(hash)

	_, err = station.Admit(registry.Request{
		Identity:      "CS001",
		Authorization: "Basic Q1MwMDE6MDEyMzQ1Njc4OUFCQ0RFRg==",
		Certificate:   nil,
		TLS:           false,
	})
	fmt.Println(err)

	_, err = station.Admit(registry.Request{
		Identity: "CS001", Authorization: "", Certificate: nil, TLS: false,
	})
	fmt.Println(errors.Is(err, registry.ErrRefused))
	// Output:
	// <nil>
	// true
}
