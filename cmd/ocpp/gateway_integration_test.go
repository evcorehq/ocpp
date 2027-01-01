//go:build !unit && !functional

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/evcorehq/ocppqueue"
	"github.com/evcorehq/testkit/testdb"
)

const (
	aloneStation = "CP-ALONE"
	// startsAlone is a start and a restart.
	startsAlone = 2
)

// errQueueServer reports that the program looked for a queue server.
var errQueueServer = errors.New("a small install has no queue server")

//nolint:ireturn // openQueue asks for it.
func noQueueServer(context.Context, string) (ocppqueue.Queue, error) {
	return nil, errQueueServer
}

// createWithPassword creates a station with security profile 1 over REST, and
// returns its password.
func createWithPassword(t *testing.T, address, station string) string {
	t.Helper()

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, "http://"+address+"/v1/stations",
		strings.NewReader(
			`{"stationId":"`+station+`","securityProfile":1}`,
		),
	)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	request.Header.Set("Authorization", "Bearer "+apiToken)

	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("CreateStation: %v", err)
	}
	defer answer.Body.Close() //nolint:errcheck // the test is over

	var created struct {
		AuthorizationKey string `json:"authorizationKey"`
	}

	err = json.NewDecoder(answer.Body).Decode(&created)
	if err != nil || created.AuthorizationKey == "" {
		t.Fatalf("CreateStation: %s, error %v, want a password",
			answer.Status, err)
	}

	return created.AuthorizationKey
}

// A small install needs PostgreSQL and nothing else. A station connects to the
// program, also after a restart, when the database still holds the connection
// of the program that stopped.
func TestRun_OneProgram(t *testing.T) {
	t.Parallel()

	database := testdb.Pool(t)
	password := ""

	for range startsAlone {
		logs, stop := startRunLogs(t, database, noQueueServer,
			map[string]string{
				queueURLSetting:               "memory://",
				"OCPP_STATION_LISTEN_ADDRESS": anyPort,
				"OCPP_GATEWAY_ID":             telemetryNode,
			})

		if password == "" {
			password = createWithPassword(
				t, apiAddress(logs.String()), aloneStation,
			)
		}

		conn := dialStation(
			t, loggedAddress(logs.String(), "address"), aloneStation, password,
		)
		wantBoot(t, conn)

		// The station loses its connection, so the stop waits for nobody.
		_ = conn.CloseNow()

		stop()
	}
}
