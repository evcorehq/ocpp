//go:build !unit && !integration

package session201_test

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/session201"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocppcore"
)

// printSender prints each frame instead of writing it to a socket.
type printSender struct{}

func (printSender) Send(
	_ context.Context,
	_ session201.Connection,
	frame []byte,
) error {
	fmt.Println(string(frame))

	return nil
}

// A Charging Station sends a Heartbeat (use case G02) and the Runner
// sends the answer of the HandleFunc.
func ExampleRunner_Frame() {
	runner := session201.New(session201.Config{
		Store:  new(ocppcore.MemoryStore),
		Sender: printSender{},
		Handle: func(
			_ context.Context,
			_ ocpp201j.ChargingStationIdentity,
			call ocpp201j.Call,
			receivedAt time.Time,
		) (ocpp201j.Message, error) {
			payload := fmt.Sprintf(`{"currentTime":%q}`,
				receivedAt.Format(time.RFC3339))

			return ocpp201j.NewCallResult(
				call.MessageId(),
				json.RawMessage(payload),
			)
		},
		Sending:  nil,
		Answered: nil,
		Lock:     nil,
		Timeout:  ocppcore.ResponseTimeout,
		Now:      nil,
	})

	ctx := context.Background()

	identity, err := ocpp201j.NewChargingStationIdentity("CS001")
	if err != nil {
		fmt.Println(err)
	}

	conn := session201.Connection{Identity: identity, ConnectionId: "conn-1"}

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
