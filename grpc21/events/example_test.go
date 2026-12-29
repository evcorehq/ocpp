//go:build !functional && !integration

package events_test

import (
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/grpc21/events"
	domain "github.com/evcorehq/ocpp21/events"
	"github.com/evcorehq/ocpp21j"
)

// A store turns each domain event into its proto form, and gives it an id.
func ExampleNewEvent() {
	identity, err := ocpp21j.NewChargingStationIdentity("CS001")
	if err != nil {
		fmt.Println(err)

		return
	}

	event, err := events.NewEvent(domain.Record{
		Identity:   identity,
		Event:      domain.Connected{Subprotocol: "ocpp2.1"},
		ReceivedAt: time.Now(),
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	event.EventId = "1"

	happened := event.GetOcpp21()
	fmt.Println(event.GetStationId(), happened.GetConnected().GetSubprotocol())
	// Output: CS001 ocpp2.1
}
