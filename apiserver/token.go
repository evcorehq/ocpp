package apiserver

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"net/http"
	"slices"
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
	// bearer is the authentication scheme (RFC 6750, section 2.1).
	bearer = "Bearer"
	// equal is the answer of subtle.ConstantTimeCompare for equal texts.
	equal = 1
	// tokenNeeded tells a client why its request was refused.
	tokenNeeded = "the API needs its token: Authorization: Bearer <token>"
)

// authenticator checks the token of each request. It keeps the hash of the
// token, so every comparison takes the same time.
type authenticator [sha256.Size]byte

func newAuthenticator(token string) authenticator {
	return sha256.Sum256([]byte(token))
}

// accepts reports whether value is an Authorization header with the token.
func (a authenticator) accepts(value string) bool {
	scheme, token, _ := strings.Cut(value, " ")
	hash := sha256.Sum256([]byte(token))

	return strings.EqualFold(scheme, bearer) &&
		subtle.ConstantTimeCompare(hash[:], a[:]) == equal
}

// holds reports whether the gRPC call behind ctx has the token.
func (a authenticator) holds(ctx context.Context) bool {
	return slices.ContainsFunc(
		metadata.ValueFromIncomingContext(ctx, authorization), a.accepts,
	)
}

// check returns the status Unauthenticated for a gRPC call without the
// token. A health check needs none: it says only that the core serves.
func (a authenticator) check(ctx context.Context, method string) error {
	if method == healthpb.Health_Check_FullMethodName ||
		method == healthpb.Health_Watch_FullMethodName {
		return nil
	}

	if a.holds(ctx) {
		return nil
	}

	//nolint:wrapcheck // the status is the answer of the call.
	return status.Error(codes.Unauthenticated, tokenNeeded)
}

// unary checks a call with one request and one response.
func (a authenticator) unary(
	ctx context.Context,
	request any,
	call *grpc.UnaryServerInfo,
	next grpc.UnaryHandler,
) (any, error) {
	err := a.check(ctx, call.FullMethod)
	if err != nil {
		return nil, err
	}

	return next(ctx, request)
}

// stream checks a call that opens a stream.
func (a authenticator) stream(
	service any,
	stream grpc.ServerStream,
	call *grpc.StreamServerInfo,
	next grpc.StreamHandler,
) error {
	err := a.check(stream.Context(), call.FullMethod)
	if err != nil {
		return err
	}

	return next(service, stream)
}

// handler checks every HTTP request, and lets next answer the good ones.
func (a authenticator) handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(
		writer http.ResponseWriter, request *http.Request,
	) {
		if !a.accepts(request.Header.Get("Authorization")) {
			writer.Header().Set("WWW-Authenticate", bearer)
			http.Error(writer, tokenNeeded, http.StatusUnauthorized)

			return
		}

		next.ServeHTTP(writer, request)
	})
}

// localToken sends the token with each call of REST and MCP to the gRPC
// server. The connection stays inside the process, so it needs no TLS.
type localToken string

// GetRequestMetadata implements [credentials.PerRPCCredentials].
func (t localToken) GetRequestMetadata(
	context.Context, ...string,
) (map[string]string, error) {
	return map[string]string{authorization: bearer + " " + string(t)}, nil
}

// RequireTransportSecurity implements [credentials.PerRPCCredentials].
func (localToken) RequireTransportSecurity() bool { return false }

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
