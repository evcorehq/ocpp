package apiserver

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/evcorehq/ocppapi/admin"
	command16 "github.com/evcorehq/ocppapi/ocpp16/command"
	data16 "github.com/evcorehq/ocppapi/ocpp16/data"
	events16 "github.com/evcorehq/ocppapi/ocpp16/events"
	command201 "github.com/evcorehq/ocppapi/ocpp201/command"
	data201 "github.com/evcorehq/ocppapi/ocpp201/data"
	events201 "github.com/evcorehq/ocppapi/ocpp201/events"
	command21 "github.com/evcorehq/ocppapi/ocpp21/command"
	data21 "github.com/evcorehq/ocppapi/ocpp21/data"
	events21 "github.com/evcorehq/ocppapi/ocpp21/events"
	"github.com/evcorehq/ocppapi/openapi"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// maxBody is the largest request body, the limit of a gRPC message.
const maxBody = 4 << 20

// The paths of the HTTP server.
const (
	restRoute    = "/v1/"
	openAPIRoute = "/openapi.json"
	mcpRoute     = "/mcp"
)

// routeOf returns the route that serves path.
func routeOf(path string) string {
	switch {
	case strings.HasPrefix(path, restRoute):
		return restRoute
	case path == openAPIRoute, path == mcpRoute:
		return path
	default:
		return otherRoute
	}
}

// newHandler returns the handler of REST, the OpenAPI document and MCP. They
// call the services over conn.
func newHandler(
	ctx context.Context,
	conn *grpc.ClientConn,
	logger *slog.Logger,
) (http.Handler, error) {
	rest, err := newREST(ctx, conn)
	if err != nil {
		return nil, err
	}

	tools, err := newMCP(conn, logger)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle(restRoute, rest)
	mux.HandleFunc("GET "+openAPIRoute, serveOpenAPI)
	mux.Handle(mcpRoute, tools)

	return http.MaxBytesHandler(
		http.NewCrossOriginProtection().Handler(mux), maxBody,
	), nil
}

// newREST returns the REST form of every service that has REST paths. The
// gateway passes the Authorization header on.
func newREST(
	ctx context.Context,
	conn *grpc.ClientConn,
) (http.Handler, error) {
	mux := runtime.NewServeMux(runtime.WithMetadata(
		func(_ context.Context, request *http.Request) metadata.MD {
			return traceMetadata(request.Header)
		},
	))

	for _, register := range []func(
		context.Context, *runtime.ServeMux, *grpc.ClientConn,
	) error{
		admin.RegisterAdministrationServiceHandler,
		admin.RegisterOperatorServiceHandler,
		command16.RegisterCommandServiceHandler,
		data16.RegisterDataServiceHandler,
		events16.RegisterEventsServiceHandler,
		command201.RegisterCommandServiceHandler,
		data201.RegisterDataServiceHandler,
		events201.RegisterEventsServiceHandler,
		command21.RegisterCommandServiceHandler,
		data21.RegisterDataServiceHandler,
		events21.RegisterEventsServiceHandler,
	} {
		err := register(ctx, mux, conn)
		if err != nil {
			return nil, fmt.Errorf("apiserver: REST: %w", err)
		}
	}

	return mux, nil
}

// serveOpenAPI answers with the OpenAPI document of the REST API.
func serveOpenAPI(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/json")

	_, _ = writer.Write(openapi.Document())
}
