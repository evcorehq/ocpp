package command

import (
	"context"

	pb "github.com/evcorehq/ocppapi/command"
)

// ClearDisplayMessage implements [pb.CommandServiceServer].
func (s *Server) ClearDisplayMessage(
	ctx context.Context,
	request *pb.ClearDisplayMessageRequest,
) (*pb.ClearDisplayMessageResponse, error) {
	return send(ctx, s.sender, request, new(pb.ClearDisplayMessageResponse))
}

// GetDisplayMessages implements [pb.CommandServiceServer].
func (s *Server) GetDisplayMessages(
	ctx context.Context,
	request *pb.GetDisplayMessagesRequest,
) (*pb.GetDisplayMessagesResponse, error) {
	return send(ctx, s.sender, request, new(pb.GetDisplayMessagesResponse))
}

// SetDisplayMessage implements [pb.CommandServiceServer].
func (s *Server) SetDisplayMessage(
	ctx context.Context,
	request *pb.SetDisplayMessageRequest,
) (*pb.SetDisplayMessageResponse, error) {
	return send(ctx, s.sender, request, new(pb.SetDisplayMessageResponse))
}
