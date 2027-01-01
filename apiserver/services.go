package apiserver

import (
	"context"
	"crypto/subtle"
	"errors"

	"github.com/evcorehq/ocpp/operator"
	"google.golang.org/grpc"
)

// ErrUnknownToken reports a token that gives no services.
var ErrUnknownToken = errors.New("unknown API token")

// Services holds gRPC services, as a [grpc.Server] does, without serving them.
// Register services on it before its first use. The zero value has none.
type Services struct {
	found map[string]service
	// names has the services in the order of their registration.
	names []string
}

// service is a gRPC service with its implementation.
type service struct {
	description    *grpc.ServiceDesc
	implementation any
}

var _ grpc.ServiceRegistrar = (*Services)(nil)

// RegisterService implements [grpc.ServiceRegistrar]. The Register functions
// of the generated code call it.
func (s *Services) RegisterService(
	description *grpc.ServiceDesc,
	implementation any,
) {
	if s.found == nil {
		s.found = make(map[string]service)
	}

	s.found[description.ServiceName] = service{
		description: description, implementation: implementation,
	}
	s.names = append(s.names, description.ServiceName)
}

// Access finds the services that a token gives (docs/adr/0040). An
// implementation is safe for concurrent use.
type Access interface {
	// Services returns the services for the client that sends token, or an
	// error that wraps ErrUnknownToken.
	Services(ctx context.Context, token string) (*Services, error)
}

// OneToken returns an Access where only token gives services.
//
//nolint:ireturn // the type has nothing but the method.
func OneToken(token string, services *Services) Access {
	return oneToken{hash: operator.HashToken(token), services: services}
}

// oneToken keeps the hash of the token, so every comparison takes the same
// time.
type oneToken struct {
	services *Services
	hash     operator.TokenHash
}

// Services implements [Access].
func (o oneToken) Services(
	_ context.Context,
	token string,
) (*Services, error) {
	hash := operator.HashToken(token)
	if subtle.ConstantTimeCompare(hash[:], o.hash[:]) != equal {
		return nil, ErrUnknownToken
	}

	return o.services, nil
}

// offer registers every service of all on server. Each call goes to the
// implementation that the token of its client gives.
func offer(server *grpc.Server, all *Services, access authenticator) {
	for _, name := range all.names {
		offered := all.found[name]
		description := *offered.description

		description.Methods = make(
			[]grpc.MethodDesc, len(offered.description.Methods),
		)
		for index, method := range offered.description.Methods {
			description.Methods[index] = access.method(offered, method)
		}

		description.Streams = make(
			[]grpc.StreamDesc, len(offered.description.Streams),
		)
		for index, stream := range offered.description.Streams {
			description.Streams[index] = offeredStream(offered, stream)
		}

		server.RegisterService(&description, offered.implementation)
	}
}

// method returns method with the implementation of the client. gRPC takes the
// implementation before it calls the interceptors, so method looks the client
// up first.
func (a authenticator) method(
	offered service,
	method grpc.MethodDesc,
) grpc.MethodDesc {
	name := offered.description.ServiceName + "/" + method.MethodName
	handler := method.Handler
	method.Handler = func(
		_ any,
		ctx context.Context,
		decode func(any) error,
		interceptor grpc.UnaryServerInterceptor,
	) (any, error) {
		ctx = a.identify(ctx)
		if check(ctx, name) != nil {
			// checkUnary refuses the call, but the handler reads the message
			// before. A client could send none, and keep the call open.
			decode = unread
		}

		return handler(
			callerOf(ctx).implementation(offered), ctx, decode, interceptor,
		)
	}

	return method
}

// unread leaves the message of a call unread.
func unread(any) error {
	return nil
}

// offeredStream returns stream with the implementation of the client, which
// the interceptors looked up.
func offeredStream(offered service, stream grpc.StreamDesc) grpc.StreamDesc {
	handler := stream.Handler
	stream.Handler = func(_ any, target grpc.ServerStream) error {
		return handler(
			callerOf(target.Context()).implementation(offered), target,
		)
	}

	return stream
}
