//go:build !unit && !integration

package session16_test

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/session16"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocppcore"
)

// printSender prints each frame instead of writing it to a socket.
type printSender struct{}

func (printSender) Send(
	_ context.Context,
	_ session16.Connection,
	frame []byte,
) error {
	fmt.Println(string(frame))

	return nil
}

// A Charge Point sends a Heartbeat (OCPP 1.6 section 4.6) and the Runner
// sends the answer of the HandleFunc.
func ExampleRunner_Frame() {
	runner := session16.New(session16.Config{
		Store:  new(ocppcore.MemoryStore),
		Sender: printSender{},
		Handle: func(
			_ context.Context,
			_ chargepoint.Identity,
			call ocpp16j.Call,
			receivedAt time.Time,
		) (ocpp16j.Message, error) {
			payload := fmt.Sprintf(`{"currentTime":%q}`,
				receivedAt.Format(time.RFC3339))

			return ocpp16j.NewCallResult(
				call.UniqueId(),
				json.RawMessage(payload),
			)
		},
		Answered: nil,
		Lock:     nil,
		Timeout:  ocppcore.ResponseTimeout,
		Now:      nil,
	})

	ctx := context.Background()
	conn := session16.Connection{Identity: "CP001", ConnectionId: "conn-1"}

	err := runner.Open(ctx, conn)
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
