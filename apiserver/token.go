package apiserver

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	// authorization is the gRPC metadata with the token. gRPC writes it in
	// lower case, and HTTP takes any case.
	authorization = "authorization"
	// authorizationHeader is the HTTP header with the token.
	authorizationHeader = "Authorization"
	// bearer is the authentication scheme (RFC 6750, section 2.1).
	bearer = "Bearer"
	// equal is the answer of subtle.ConstantTimeCompare for equal texts.
	equal = 1
	// tokenNeeded tells a client why its request was refused.
	tokenNeeded = "the API needs its token: Authorization: Bearer <token>"
	// tokenUnchecked tells it that the server could not look the token up.
	tokenUnchecked = "cannot check the API token now"
	// serviceDenied refuses a service that the token does not give.
	serviceDenied = "the API token does not give access to this service"
	// A call has one token.
	oneHeader   = 1
	firstHeader = 0
)

// authenticator finds the client behind each request by its token.
type authenticator struct {
	access Access
	logger *slog.Logger
}

// callerKey is the context key of the caller of a request.
type callerKey struct{}

// caller is the client behind a request: the services that its token gives, or
// the error that tells why there are none.
type caller struct {
	services *Services
	err      error
}

// callerOf returns the caller that identify stored in ctx.
func callerOf(ctx context.Context) caller {
	found, ok := ctx.Value(callerKey{}).(caller)
	if !ok {
		return caller{services: nil, err: ErrUnknownToken}
	}

	return found
}

// implementation returns the implementation of offered for the client. For a
// client that may not call it, check refuses the call before it gets there.
func (c caller) implementation(offered service) any {
	if c.err != nil {
		return offered.implementation
	}

	own, ok := c.services.found[offered.description.ServiceName]
	if !ok {
		return offered.implementation
	}

	return own.implementation
}

// known reports whether the token of the client behind ctx gives services.
func known(ctx context.Context) bool {
	return callerOf(ctx).err == nil
}

// find returns the caller that sends value as its Authorization header.
func (a authenticator) find(ctx context.Context, value string) caller {
	scheme, token, _ := strings.Cut(value, " ")
	if !strings.EqualFold(scheme, bearer) {
		return caller{services: nil, err: ErrUnknownToken}
	}

	services, err := a.access.Services(ctx, token)
	if err != nil && !errors.Is(err, ErrUnknownToken) && ctx.Err() == nil {
		a.logger.WarnContext(ctx, "check API token", slog.Any("error", err))
	}

	return caller{services: services, err: err}
}

// identify returns ctx, of a gRPC call, with its caller.
func (a authenticator) identify(ctx context.Context) context.Context {
	var value string

	values := metadata.ValueFromIncomingContext(ctx, authorization)
	if len(values) == oneHeader {
		value = values[firstHeader]
	}

	return context.WithValue(ctx, callerKey{}, a.find(ctx, value))
}

// check returns the status that refuses a gRPC call: Unauthenticated without a
// good token, and PermissionDenied for a service that the token does not give.
// A health check needs no token: it says only that the core serves.
func check(ctx context.Context, method string) error {
	name, _, _ := strings.Cut(strings.TrimPrefix(method, "/"), "/")
	if name == healthpb.Health_ServiceDesc.ServiceName {
		return nil
	}

	client := callerOf(ctx)

	switch {
	case errors.Is(client.err, ErrUnknownToken):
		//nolint:wrapcheck // the status is the answer of the call.
		return status.Error(codes.Unauthenticated, tokenNeeded)
	case client.err != nil:
		//nolint:wrapcheck // the status is the answer of the call.
		return status.Error(codes.Unavailable, tokenUnchecked)
	default:
	}

	if _, ok := client.services.found[name]; !ok {
		//nolint:wrapcheck // the status is the answer of the call.
		return status.Error(codes.PermissionDenied, serviceDenied)
	}

	return nil
}

// checkUnary checks a call with one request and one response.
func checkUnary(
	ctx context.Context,
	request any,
	call *grpc.UnaryServerInfo,
	next grpc.UnaryHandler,
) (any, error) {
	err := check(ctx, call.FullMethod)
	if err != nil {
		return nil, err
	}

	return next(ctx, request)
}

// identifyStream finds the caller of a call that opens a stream.
func (a authenticator) identifyStream(
	implementation any,
	stream grpc.ServerStream,
	_ *grpc.StreamServerInfo,
	next grpc.StreamHandler,
) error {
	return next(implementation, identifiedStream{
		ServerStream: stream, ctx: a.identify(stream.Context()),
	})
}

// identifiedStream is a stream whose context has the caller.
type identifiedStream struct {
	grpc.ServerStream

	//nolint:containedctx // gRPC takes the context of a stream from it.
	ctx context.Context
}

// Context implements [grpc.ServerStream].
func (s identifiedStream) Context() context.Context {
	return s.ctx
}

// checkStream checks a call that opens a stream.
func checkStream(
	implementation any,
	stream grpc.ServerStream,
	call *grpc.StreamServerInfo,
	next grpc.StreamHandler,
) error {
	err := check(stream.Context(), call.FullMethod)
	if err != nil {
		return err
	}

	return next(implementation, stream)
}

// handler finds the caller of every HTTP request for next.
func (a authenticator) handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(
		writer http.ResponseWriter, request *http.Request,
	) {
		ctx := request.Context()
		found := a.find(ctx, request.Header.Get(authorizationHeader))

		next.ServeHTTP(writer, request.WithContext(
			context.WithValue(ctx, callerKey{}, found),
		))
	})
}

// checkWeb checks every HTTP request, and lets next answer the good ones.
func checkWeb(next http.Handler) http.Handler {
	return http.HandlerFunc(func(
		writer http.ResponseWriter, request *http.Request,
	) {
		err := callerOf(request.Context()).err

		switch {
		case err == nil:
			next.ServeHTTP(writer, request)
		case errors.Is(err, ErrUnknownToken):
			writer.Header().Set("WWW-Authenticate", bearer)
			http.Error(writer, tokenNeeded, http.StatusUnauthorized)
		default:
			http.Error(writer, tokenUnchecked, http.StatusServiceUnavailable)
		}
	})
}

// TLSConfig returns the TLS configuration of a listener for
// [Server.Serve]: TLS 1.2 or later, with certificate.
//
// gRPC clients offer only HTTP/2. An HTTP client that offers HTTP/1.1 too gets
// HTTP/1.1, because the protocol tells the two apart.
func TLSConfig(certificate tls.Certificate) *tls.Config {
	config := new(tls.Config)
	config.MinVersion = tls.VersionTLS12
	config.Certificates = []tls.Certificate{certificate}
	// The server takes the first one that the client offers too.
	config.NextProtos = []string{"http/1.1", "h2"}

	return config
}
