//go:build !unit && !integration

package apiserver_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocppapi/admin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// grpcLimit is the largest message that a gRPC server and client take by
// default.
const grpcLimit = 4 << 20

// largeStation is an Administration service with an answer above grpcLimit.
type largeStation struct {
	admin.UnimplementedAdministrationServiceServer
}

func (largeStation) GetStation(
	context.Context, *admin.GetStationRequest,
) (*admin.GetStationResponse, error) {
	found := new(admin.Station)
	found.StationId = strings.Repeat("a", grpcLimit)

	return &admin.GetStationResponse{Station: found}, nil
}

// REST and MCP give an answer above the limit of a gRPC client: their caller
// cannot raise that limit.
func TestServer_LargeAnswer(t *testing.T) {
	t.Parallel()

	address := startAdmin(t, new(largeStation))

	code, body := request(
		t, http.MethodGet, scheme+address+stationPath+stationID, "", nil,
	)
	if code != http.StatusOK || len(body) < grpcLimit {
		t.Errorf("REST: %d, %d bytes", code, len(body))
	}

	call := new(mcp.CallToolParams)
	call.Name = stationTool
	call.Arguments = map[string]string{"stationId": stationID}

	result, err := connectAs(t, address, token).CallTool(t.Context(), call)
	check(t, err)

	if result.IsError || len(words(t, result)) < grpcLimit {
		t.Errorf("MCP: error %t, %d bytes",
			result.IsError, len(words(t, result)))
	}
}

// A body above the limit of a gRPC message is refused.
func TestServer_LargeBody(t *testing.T) {
	t.Parallel()

	// overhead is more than the bytes of the message around the text.
	const overhead = 1000

	address := scheme + startAdmin(t, new(subjects)) + subjectPath

	for size, want := range map[int]bool{
		grpcLimit - overhead: true, grpcLimit: false,
	} {
		code, body := request(t, http.MethodPut, address,
			`{"serialNumber":"`+strings.Repeat("a", size)+`"}`, nil)
		if served := code == http.StatusOK; served != want {
			t.Errorf("%d bytes: status %d, %.200s", size, code, body)
		}
	}
}

// A reverse proxy on the same host keeps the Host header of the client. MCP
// serves it as REST does.
func TestServer_MCPBehindProxy(t *testing.T) {
	t.Parallel()

	sent, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, scheme+start(t)+mcpPath,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`),
	)
	check(t, err)

	sent.Host = "ocpp.example.com"
	sent.Header.Set(authorization, bearer+token)
	sent.Header.Set("Content-Type", jsonType)
	sent.Header.Set("Accept", jsonType+", text/event-stream")

	answer, err := new(http.Client).Do(sent)
	check(t, err)

	_ = answer.Body.Close()

	if answer.StatusCode != http.StatusOK {
		t.Errorf("status %d, want %d", answer.StatusCode, http.StatusOK)
	}
}

// Two authorization headers do not say who calls, so the call is refused.
func TestServer_TwoTokens(t *testing.T) {
	t.Parallel()

	conn := dial(t, start(t), token, insecure.NewCredentials())

	_, err := admin.NewAdministrationServiceClient(conn).GetStation(
		metadata.AppendToOutgoingContext(
			t.Context(), authorization, bearer+wrongToken,
		),
		&admin.GetStationRequest{StationId: stationID},
	)
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("GetStation: %v, want %s", err, codes.Unauthenticated)
	}
}

// The APIs take TLS 1.2 or later.
func TestTLSConfig_MinVersion(t *testing.T) {
	t.Parallel()

	var emptyCertificate tls.Certificate

	got := apiserver.TLSConfig(emptyCertificate).MinVersion
	if got != tls.VersionTLS12 {
		t.Errorf("MinVersion = %s, want %s",
			tls.VersionName(got), tls.VersionName(tls.VersionTLS12))
	}
}

// pipeListener gives one connection in memory.
type pipeListener struct {
	conns chan net.Conn
}

func (l pipeListener) Accept() (net.Conn, error) {
	conn, ok := <-l.conns
	if !ok {
		return nil, net.ErrClosed
	}

	return conn, nil
}

func (pipeListener) Close() error { return nil }

func (pipeListener) Addr() net.Addr { return new(net.UnixAddr) }

// The server closes a connection on which nothing happens. Without that, a
// client without a token could keep each connection of the server open.
func TestServer_ClosesIdleConnection(t *testing.T) {
	t.Parallel()

	for name, text := range map[string]string{
		"silent":        "",
		"after a 401":   "GET /v1/stations HTTP/1.1\r\nHost: api\r\n\r\n",
		"half a header": "GET /v1/stations HTTP/1.1\r\n",
		"a body that never comes": "POST /v1/stations HTTP/1.1\r\n" +
			"Host: api\r\nContent-Length: 10\r\n\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { wantClosed(t, text) })
		})
	}
}

// wantClosed sends text on a new connection, and checks that the server closes
// it within an hour.
func wantClosed(t *testing.T, text string) {
	t.Helper()

	source := pipeListener{conns: make(chan net.Conn, oneResult)}
	served, err := apiserver.New(
		t.Context(), services(), apiserver.OneToken(token, services()),
		slog.New(slog.DiscardHandler), apiserver.Telemetry{
			Tracers: nil, Meters: nil, Payloads: false,
		},
	)
	check(t, err)

	go func() { _ = served.Serve(t.Context(), source) }()

	client, server := net.Pipe()
	source.conns <- server

	check(t, client.SetDeadline(time.Now().Add(time.Hour)))

	_, err = io.WriteString(client, text)
	check(t, err)

	_, err = io.Copy(io.Discard, bufio.NewReader(client))
	if err != nil {
		t.Errorf("connection still open after an hour: %v", err)
	}

	check(t, client.Close())
	close(source.conns)
	served.Shutdown(t.Context())
}
