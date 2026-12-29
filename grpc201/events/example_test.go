//go:build !functional && !integration

package events_test

import (
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/grpc201/events"
	domain "github.com/evcorehq/ocpp201/events"
	"github.com/evcorehq/ocpp201j"
)

// A store turns each domain event into its proto form, and gives it an id.
func ExampleNewEvent() {
	identity, err := ocpp201j.NewChargingStationIdentity("CS001")
	if err != nil {
		fmt.Println(err)

		return
	}

	event, err := events.NewEvent(domain.Record{
		Identity:   identity,
		Event:      domain.Connected{Subprotocol: "ocpp2.0.1"},
		ReceivedAt: time.Now(),
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	event.EventId = "1"

	happened := event.GetOcpp201()
	fmt.Println(event.GetStationId(), happened.GetConnected().GetSubprotocol())
	// Output: CS001 ocpp2.0.1
}
