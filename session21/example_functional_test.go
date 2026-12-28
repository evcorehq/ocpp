//go:build !unit && !integration

package session21_test

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/session21"
	"github.com/evcorehq/ocpp21j"
	"github.com/evcorehq/ocppcore"
)

// printSender prints each frame instead of writing it to a socket.
type printSender struct{}

func (printSender) Send(
	_ context.Context,
	_ session21.Connection,
	frame []byte,
) error {
	fmt.Println(string(frame))

	return nil
}

// A Charging Station sends a Heartbeat (use case G02) and the Runner
// sends the answer of the HandleFunc.
func ExampleRunner_Frame() {
	runner := session21.New(session21.Config{
		Store:  new(ocppcore.MemoryStore),
		Sender: printSender{},
		Handle: func(
			_ context.Context,
			_ ocpp21j.ChargingStationIdentity,
			call ocpp21j.Call,
			receivedAt time.Time,
		) (ocpp21j.Message, error) {
			payload := fmt.Sprintf(`{"currentTime":%q}`,
				receivedAt.Format(time.RFC3339))

			return ocpp21j.NewCallResult(
				call.MessageId(),
				json.RawMessage(payload),
			)
		},
		HandleSend: nil,
		Sending:    nil,
		Check:      nil,
		Answered:   nil,
		Lock:       nil,
		Timeout:    ocppcore.ResponseTimeout,
		Now:        nil,
	})

	ctx := context.Background()

	identity, err := ocpp21j.NewChargingStationIdentity("CS001")
	if err != nil {
		fmt.Println(err)
	}

	conn := session21.Connection{Identity: identity, ConnectionId: "conn-1"}

	err = runner.Open(ctx, conn)
	if err != nil {
		fmt.Println(err)
	}

	receivedAt, err := time.Parse(time.RFC3339, "2013-02-01T20:53:32Z")
	if err != nil {
		fmt.Println(err)
	}

	err = runner.Frame(ctx, conn, []byte(`[2,"19223201","Heartbeat",{}]`),
		receivedAt)
	if err != nil {
		fmt.Println(err)
	}

	// Output:
	// [3,"19223201",{"currentTime":"2013-02-01T20:53:32Z"}]
}
