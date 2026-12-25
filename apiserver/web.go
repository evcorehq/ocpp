package apiserver

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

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
)

// maxBody is the largest request body, the limit of a gRPC message.
const maxBody = 4 << 20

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
	mux.Handle("/v1/", rest)
	mux.HandleFunc("GET /openapi.json", serveOpenAPI)
	mux.Handle("/mcp", tools)

	return http.MaxBytesHandler(
		http.NewCrossOriginProtection().Handler(mux), maxBody,
	), nil
}

// newREST returns the REST form of every service that has REST paths.
func newREST(
	ctx context.Context,
	conn *grpc.ClientConn,
) (http.Handler, error) {
	mux := runtime.NewServeMux()

	for _, register := range []func(
		context.Context, *runtime.ServeMux, *grpc.ClientConn,
	) error{
		admin.RegisterAdministrationServiceHandler,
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
