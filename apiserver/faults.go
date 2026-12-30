package apiserver

import (
	"context"
	"log/slog"

	"github.com/evcorehq/ocpp/internal/fault"
	"google.golang.org/grpc"
)

// faultLog logs the faults of the services whose text the caller does not get.
type faultLog struct {
	logger *slog.Logger
}

// unary is a [grpc.UnaryServerInterceptor].
func (f faultLog) unary(
	ctx context.Context,
	request any,
	call *grpc.UnaryServerInfo,
	next grpc.UnaryHandler,
) (any, error) {
	answer, err := next(ctx, request)
	f.log(ctx, call.FullMethod, err)

	return answer, err
}

// stream is a [grpc.StreamServerInterceptor].
func (f faultLog) stream(
	service any,
	stream grpc.ServerStream,
	call *grpc.StreamServerInfo,
	next grpc.StreamHandler,
) error {
	err := next(service, stream)
	f.log(stream.Context(), call.FullMethod, err)

	return err
}

func (f faultLog) log(ctx context.Context, method string, err error) {
	if fault.Is(err) {
		f.logger.WarnContext(ctx, "api request",
			slog.String("method", method), slog.Any("error", err))
	}
}
