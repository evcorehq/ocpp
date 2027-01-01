//go:build !unit && !integration

package apiserver_test

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocppapi/admin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// The server refuses a gRPC call without a good token by its header. It does
// not wait for a message that never comes: a client without a token could keep
// any number of calls open.
func TestServer_RefusesCallWithoutMessage(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		source := pipeListener{conns: make(chan net.Conn, oneResult)}
		served, err := apiserver.New(
			t.Context(), services(), apiserver.OneToken(token, services()),
			slog.New(slog.DiscardHandler), apiserver.Telemetry{
				Tracers: nil, Meters: nil, Payloads: false,
			},
		)
		check(t, err)

		go func() { _ = served.Serve(t.Context(), source) }()

		conn, err := grpc.NewClient("passthrough:///pipe",
			grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithContextDialer(
				func(context.Context, string) (net.Conn, error) {
					client, server := net.Pipe()
					source.conns <- server

					return client, nil
				}),
		)
		check(t, err)

		ctx, cancel := context.WithTimeout(
			withToken(t.Context(), wrongToken), time.Hour,
		)
		defer cancel()

		// A client stream sends the header of the call, and no message.
		//nolint:exhaustruct_v5 // gRPC needs nothing else.
		call, err := conn.NewStream(ctx,
			&grpc.StreamDesc{ClientStreams: true},
			admin.AdministrationService_GetStation_FullMethodName,
		)
		check(t, err)

		err = call.RecvMsg(new(admin.GetStationResponse))
		if status.Code(err) != codes.Unauthenticated {
			t.Errorf("after an hour: %v, want %s", err, codes.Unauthenticated)
		}

		check(t, conn.Close())
		close(source.conns)
		served.Shutdown(t.Context())
	})
}
