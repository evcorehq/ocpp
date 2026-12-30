//go:build !unit && !integration

package apiserver_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/internal/fault"
	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/events"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// publicText is what the caller gets in place of errSecret.
const publicText = "database error"

var errSecret = errors.New("connect to 10.0.0.7 as ocpp")

// faulty is a service whose database is away.
type faulty struct {
	admin.UnimplementedAdministrationServiceServer
	events.UnimplementedEventsServiceServer
}

func (faulty) GetStation(
	context.Context, *admin.GetStationRequest,
) (*admin.GetStationResponse, error) {
	//nolint:wrapcheck // a service returns a status as it is.
	return nil, fault.New(errSecret, codes.Internal, publicText)
}

func (faulty) Subscribe(
	*events.SubscribeRequest,
	grpc.ServerStreamingServer[events.SubscribeResponse],
) error {
	//nolint:wrapcheck // a service returns a status as it is.
	return fault.New(errSecret, codes.Internal, publicText)
}

// The text of an internal fault goes to the log and not to the caller.
func TestServer_LogsHiddenFaults(t *testing.T) {
	t.Parallel()

	var log bytes.Buffer

	given := new(apiserver.Services)
	admin.RegisterAdministrationServiceServer(given, new(faulty))
	events.RegisterEventsServiceServer(given, new(faulty))

	source, err := new(net.ListenConfig).Listen(t.Context(), network, loopback)
	check(t, err)

	address := serveAndLog(
		t, source, given, apiserver.OneToken(token, given),
		slog.New(slog.NewTextHandler(&log, nil)),
	)
	conn := dial(t, address, token, insecure.NewCredentials())

	_, err = admin.NewAdministrationServiceClient(conn).GetStation(
		t.Context(), new(admin.GetStationRequest),
	)
	wantHidden(t, err)

	stream, err := events.NewEventsServiceClient(conn).Subscribe(
		metadata.AppendToOutgoingContext(
			t.Context(), authorization, bearer+token,
		), new(events.SubscribeRequest),
	)
	check(t, err)

	_, err = stream.Recv()
	wantHidden(t, err)

	const calls = 2
	if got := strings.Count(log.String(), errSecret.Error()); got != calls {
		t.Errorf("the log has the fault %d times, want %d: %s",
			got, calls, log.String())
	}
}

func wantHidden(t *testing.T, err error) {
	t.Helper()

	got := status.Convert(err)
	if got.Code() != codes.Internal || got.Message() != publicText {
		t.Errorf("the caller gets %v, want %q", got, publicText)
	}
}
