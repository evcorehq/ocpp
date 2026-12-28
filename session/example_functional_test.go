//go:build !unit && !integration

package session_test

import (
	"context"
	"fmt"
	"time"

	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocpp16/memstore"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
)

// receivedUnix is 2013-02-01T20:53:32Z in Unix milliseconds.
const receivedUnix = 1_359_752_012_000

// printSender prints each frame instead of writing it to a socket.
type printSender struct{}

func (printSender) Send(
	_ context.Context, _ session.Connection, frame []byte,
) error {
	fmt.Println(string(frame))

	return nil
}

// A Charge Point sends a Heartbeat (OCPP 1.6 section 4.6) and the Runner sends
// the answer of the engine.
func ExampleRunner_Frame() {
	//nolint:exhaustruct_v5 // The example has one version and no CSMS.
	rules := engine.New(engine.Config{
		Stations: new(registry.Memory), Store16: memstore.New(),
	})
	//nolint:exhaustruct_v5 // The defaults of the other fields.
	runner := session.New(session.Config{
		Engine: func() *engine.Engine { return rules },
		Store:  new(ocppcore.MemoryStore),
		Sender: printSender{},
	})

	ctx := context.Background()
	conn := session.Connection{
		StationID: "CP001", ConnectionID: "conn-1", Subprotocol: engine.OCPP16,
	}

	err := runner.Open(ctx, conn)
	if err != nil {
		fmt.Println(err)
	}

	err = runner.Frame(
		ctx, conn, []byte(`[2,"19223201","Heartbeat",{}]`),
		time.UnixMilli(receivedUnix),
	)
	if err != nil {
		fmt.Println(err)
	}

	// Output:
	// [3,"19223201",{"currentTime":"2013-02-01T20:53:32Z"}]
}
