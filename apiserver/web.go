package apiserver

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/command"
	"github.com/evcorehq/ocppapi/data"
	"github.com/evcorehq/ocppapi/events"
	"github.com/evcorehq/ocppapi/openapi"
	"github.com/evcorehq/ocppapi/specjson"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// maxBody is the largest request body, the limit of a gRPC message.
const maxBody = 4 << 20

// jsonType is the media type of JSON.
const jsonType = "application/json"

// otherOrigin refuses a request that a page of another site sends through a
// browser.
const otherOrigin = "the API takes no request from a page of another origin"

// notText refuses a URL with other bytes than UTF-8.
const notText = "the URL is not UTF-8"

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

	origins := http.NewCrossOriginProtection()
	origins.SetDenyHandler(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			refuse(writer, codes.PermissionDenied, otherOrigin)
		},
	))

	return http.MaxBytesHandler(origins.Handler(checkText(mux)), maxBody), nil
}

// checkText refuses a URL that is not UTF-8, and lets next answer the others.
// The text of a gRPC message is UTF-8, so the services cannot get such a URL.
func checkText(next http.Handler) http.Handler {
	return http.HandlerFunc(func(
		writer http.ResponseWriter, request *http.Request,
	) {
		texts := []string{request.URL.Path}
		for key, values := range request.URL.Query() {
			texts = append(append(texts, key), values...)
		}

		if !utf8.ValidString(strings.Join(texts, " ")) {
			refuse(writer, codes.InvalidArgument, notText)

			return
		}

		next.ServeHTTP(writer, request)
	})
}

// refuse answers a request with a status, in the form that REST has for the
// error of a service.
//
// The server reads the rest of a request before it answers. The read deadline
// ends that for a client that announces a body and never sends it. Without it,
// a client without a token could keep the connection open.
func refuse(writer http.ResponseWriter, code codes.Code, message string) {
	// Every writer of this server takes a deadline.
	_ = http.NewResponseController(writer).SetReadDeadline(
		time.Now().Add(headerTimeout),
	)

	writer.Header().Set("Content-Type", jsonType)
	writer.WriteHeader(runtime.HTTPStatusFromCode(code))

	// A status of two plain values always has a JSON form.
	encoded, _ := specjson.Marshal(status.New(code, message).Proto())
	_, _ = writer.Write(encoded)
}

// newREST returns the REST form of every service that has REST paths. The
// gateway passes the Authorization header on.
func newREST(
	ctx context.Context,
	conn *grpc.ClientConn,
) (http.Handler, error) {
	mux := runtime.NewServeMux(
		runtime.WithMetadata(
			func(_ context.Context, request *http.Request) metadata.MD {
				return traceMetadata(request.Header)
			},
		),
		runtime.WithMarshalerOption(
			runtime.MIMEWildcard, new(specMarshaler),
		),
	)

	for _, register := range []func(
		context.Context, *runtime.ServeMux, *grpc.ClientConn,
	) error{
		admin.RegisterAdministrationServiceHandler,
		admin.RegisterOperatorServiceHandler,
		command.RegisterCommandServiceHandler,
		data.RegisterDataServiceHandler,
		events.RegisterEventsServiceHandler,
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
	writer.Header().Set("Content-Type", jsonType)

	_, _ = writer.Write(openapi.Document())
}
