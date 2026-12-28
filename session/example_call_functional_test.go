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

// chargePoint stands in for the socket of a Charge Point. It accepts every
// CALL that it gets.
type chargePoint struct {
	frames chan []byte
}

func (c chargePoint) Send(
	_ context.Context, _ session.Connection, frame []byte,
) error {
	fmt.Println("to the station:", string(frame))

	c.frames <- []byte(`[3,"19223201",{"status":"Accepted"}]`)

	return nil
}

// The CSMS clears the cache of a Charge Point (OCPP 1.6 section 5.4) and waits
// for the answer.
func ExampleRunner_Call() {
	rules := engine.New(engine.Config{
		Stations: new(registry.Memory), Store16: memstore.New(),
	})
	station := chargePoint{frames: make(chan []byte)}
	runner := session.New(session.Config{
		Engine: func() *engine.Engine { return rules },
		Store:  new(ocppcore.MemoryStore),
		Sender: station,
	})

	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	conn := session.Connection{
		StationID: "CP001", ConnectionID: "conn-1", Subprotocol: engine.OCPP16,
	}

	err := runner.Open(ctx, conn)
	if err != nil {
		fmt.Println(err)

		return
	}

	// The program that holds the socket gives each frame to the Runner.
	go func() {
		for {
			select {
			case frame := <-station.frames:
				_ = runner.Frame(ctx, conn, frame, time.Now())
			case <-ctx.Done():
				return
			}
		}
	}()

	// Give each CALL a new message ID, for example with ocpp16j.NewUniqueId.
	call, err := rules.Read(
		engine.OCPP16, []byte(`[2,"19223201","ClearCache",{}]`),
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	answer, err := runner.Call(ctx, session.Command{
		StationID: "CP001", Subprotocol: engine.OCPP16, Call: call,
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println("answer:", string(answer.Payload))
	// Output:
	// to the station: [2,"19223201","ClearCache",{}]
	// answer: {"status":"Accepted"}
}
