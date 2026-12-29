//go:build !functional && !integration

package events_test

import (
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/grpc16/events"
	"github.com/evcorehq/ocpp16/chargepoint"
	domain "github.com/evcorehq/ocpp16/events"
)

// A store turns each domain event into its proto form, and gives it an id.
func ExampleNewEvent() {
	event, err := events.NewEvent(domain.Record{
		Event: chargepoint.Connected{
			Identity: "CP001", Subprotocol: "ocpp1.6",
		},
		ReceivedAt: time.Now(),
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	event.EventId = "1"

	happened := event.GetOcpp16()
	fmt.Println(event.GetStationId(), happened.GetConnected().GetSubprotocol())
	// Output:
	// CP001 ocpp1.6
}
