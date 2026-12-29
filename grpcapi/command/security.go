package command

import (
	"context"

	pb "github.com/evcorehq/ocppapi/command"
)

// CertificateSigned implements [pb.CommandServiceServer].
func (s *Server) CertificateSigned(
	ctx context.Context,
	request *pb.CertificateSignedRequest,
) (*pb.CertificateSignedResponse, error) {
	return send(ctx, s.sender, request, new(pb.CertificateSignedResponse))
}

// DeleteCertificate implements [pb.CommandServiceServer].
func (s *Server) DeleteCertificate(
	ctx context.Context,
	request *pb.DeleteCertificateRequest,
) (*pb.DeleteCertificateResponse, error) {
	return send(ctx, s.sender, request, new(pb.DeleteCertificateResponse))
}

// GetInstalledCertificateIds implements [pb.CommandServiceServer].
//
//nolint:revive // the name of the RPC, as the spec writes it.
func (s *Server) GetInstalledCertificateIds(
	ctx context.Context,
	request *pb.GetInstalledCertificateIdsRequest,
) (*pb.GetInstalledCertificateIdsResponse, error) {
	return send(
		ctx,
		s.sender,
		request,
		new(pb.GetInstalledCertificateIdsResponse),
	)
}

// InstallCertificate implements [pb.CommandServiceServer].
func (s *Server) InstallCertificate(
	ctx context.Context,
	request *pb.InstallCertificateRequest,
) (*pb.InstallCertificateResponse, error) {
	return send(ctx, s.sender, request, new(pb.InstallCertificateResponse))
}
