// Command station checks an install of the engine with a simulated charging
// station. It creates a station with the Administration API, connects it,
// sends a BootNotification, answers a Reset that it asks for with the Command
// API, and deletes the station.
//
//	OCPP_API_TOKEN=... go run ./scripts/station \
//	  -api http://localhost:8080 -stations ws://localhost:9000
//
// It exits 0 when each step works.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"
)

const (
	// identity is the station that the check creates and deletes.
	identity = "INSTALL-CHECK"
	// limit bounds the whole check.
	limit = time.Minute
	// again is the time between two tries to connect: a gateway or a proxy
	// can start after its container does.
	again       = time.Second
	exitFailure = 1
	oneAnswer   = 1

	bootCall = `[2,"boot-1","BootNotification",` +
		`{"chargePointVendor":"evcore","chargePointModel":"check"}]`
	bootAnswer = `[3,"boot-1",{`
	resetBody  = `{"type":"Soft"}`
)

var errCheck = errors.New("check failed")

// install is the engine that the check looks at.
type install struct {
	api      string
	stations string
	token    string
}

func main() {
	var target install

	flag.StringVar(&target.api, "api", "http://localhost:8080",
		"address of the APIs")
	flag.StringVar(&target.stations, "stations", "ws://localhost:9000",
		"address where the stations connect")
	flag.Parse()

	target.token = os.Getenv("OCPP_API_TOKEN")

	ctx, cancel := context.WithTimeout(context.Background(), limit)
	err := target.check(ctx)

	cancel()

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "station:", err)

		os.Exit(exitFailure)
	}

	_, _ = fmt.Fprintln(os.Stdout,
		"passed: create, connect, boot, reset and delete a station")
}

// check takes the station through its life.
func (i install) check(ctx context.Context) error {
	err := i.request(ctx, http.MethodPost, "/v1/stations",
		`{"stationId":"`+identity+`"}`)
	if err != nil {
		return err
	}

	err = i.connected(ctx)

	// A check that ran into its limit deletes its station too. Else the next
	// one finds it, and fails.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
	defer cancel()

	return errors.Join(err, i.request(
		ctx, http.MethodDelete, "/v1/stations/"+identity, "",
	))
}

// connected runs the steps of a station with a connection.
func (i install) connected(ctx context.Context) error {
	conn, err := i.connect(ctx)
	if err != nil {
		return err
	}
	defer conn.CloseNow() //nolint:errcheck // The check is over.

	answer, err := exchange(ctx, conn, bootCall)
	if err != nil {
		return err
	}

	if !strings.HasPrefix(answer, bootAnswer) {
		return fmt.Errorf("%w: BootNotification: %s", errCheck, answer)
	}

	return i.reset(ctx, conn)
}

// reset asks the API for a Reset, and answers it as the station. When the API
// refuses it, no CALL comes, so the answer of the API ends the wait.
func (i install) reset(ctx context.Context, conn *websocket.Conn) error {
	waiting, stop := context.WithCancelCause(ctx)
	defer stop(nil)

	done := make(chan error, oneAnswer)

	go func() {
		err := i.request(ctx, http.MethodPost,
			"/v1/stations/"+identity+"/commands/Reset", resetBody)
		if err != nil {
			stop(err)
		}

		done <- err
	}()

	_, call, err := conn.Read(waiting)
	if err != nil {
		return fmt.Errorf(
			"no Reset: %w", errors.Join(context.Cause(waiting), err),
		)
	}

	// [2,"<UniqueId>","Reset",{...}]
	rest, isCall := strings.CutPrefix(string(call), `[2,"`)

	uniqueID, _, isWhole := strings.Cut(rest, `"`)
	if !isCall || !isWhole {
		return fmt.Errorf("%w: want a Reset: %s", errCheck, call)
	}

	err = conn.Write(ctx, websocket.MessageText,
		[]byte(`[3,"`+uniqueID+`",{"status":"Accepted"}]`))
	if err != nil {
		return fmt.Errorf("answer the Reset: %w", err)
	}

	return <-done
}

// connect opens the connection of the station. It tries until ctx ends.
func (i install) connect(ctx context.Context) (*websocket.Conn, error) {
	options := new(websocket.DialOptions)
	options.Subprotocols = []string{"ocpp1.6"}

	for {
		//nolint:bodyclose // No body after an upgrade.
		conn, _, err := websocket.Dial(ctx, i.stations+"/"+identity, options)
		if err == nil {
			return conn, nil
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("connect: %w", err)
		case <-time.After(again):
		}
	}
}

// exchange sends a CALL and returns the next frame.
func exchange(
	ctx context.Context, conn *websocket.Conn, call string,
) (string, error) {
	err := conn.Write(ctx, websocket.MessageText, []byte(call))
	if err != nil {
		return "", fmt.Errorf("send: %w", err)
	}

	_, answer, err := conn.Read(ctx)
	if err != nil {
		return "", fmt.Errorf("receive: %w", err)
	}

	return string(answer), nil
}

// request sends a request to the API, which must succeed.
func (i install) request(
	ctx context.Context, method, path, body string,
) error {
	request, err := http.NewRequestWithContext(
		ctx, method, i.api+path, strings.NewReader(body),
	)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	request.Header.Set("Authorization", "Bearer "+i.token)

	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}

	text, err := io.ReadAll(answer.Body)

	err = errors.Join(err, answer.Body.Close())
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}

	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s %s: %s: %s",
			errCheck, method, path, answer.Status, text)
	}

	return nil
}
