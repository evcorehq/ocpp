package command

import (
	"context"

	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/certificatesigned"
	"github.com/evcorehq/ocpp201messages/deletecertificate"
	"github.com/evcorehq/ocpp201messages/getinstalledcertificateids"
	"github.com/evcorehq/ocpp201messages/installcertificate"
	pb "github.com/evcorehq/ocppapi/ocpp201/command"
)

// CertificateSigned sends CertificateSignedRequest to the Charging Station
// (Messages, section 1.4).
func (s *Server) CertificateSigned(
	ctx context.Context,
	request *pb.CertificateSignedRequest,
) (*pb.CertificateSignedResponse, error) {
	return send[certificatesigned.Request, certificatesigned.Response](
		ctx, s.caller, ocpp201j.ActionCertificateSigned, request,
		new(pb.CertificateSignedResponse),
	)
}

// DeleteCertificate sends DeleteCertificateRequest to the Charging Station
// (Messages, section 1.14).
func (s *Server) DeleteCertificate(
	ctx context.Context,
	request *pb.DeleteCertificateRequest,
) (*pb.DeleteCertificateResponse, error) {
	return send[deletecertificate.Request, deletecertificate.Response](
		ctx, s.caller, ocpp201j.ActionDeleteCertificate, request,
		new(pb.DeleteCertificateResponse),
	)
}

// GetInstalledCertificateIds sends GetInstalledCertificateIdsRequest to the
// Charging Station (Messages, section 1.22).
//
//nolint:revive // the name of the RPC, as the spec writes it.
func (s *Server) GetInstalledCertificateIds(
	ctx context.Context,
	request *pb.GetInstalledCertificateIdsRequest,
) (*pb.GetInstalledCertificateIdsResponse, error) {
	return send[
		getinstalledcertificateids.Request, getinstalledcertificateids.Response,
	](
		ctx, s.caller, ocpp201j.ActionGetInstalledCertificateIds, request,
		new(pb.GetInstalledCertificateIdsResponse),
	)
}

// InstallCertificate sends InstallCertificateRequest to the Charging Station
// (Messages, section 1.30).
func (s *Server) InstallCertificate(
	ctx context.Context,
	request *pb.InstallCertificateRequest,
) (*pb.InstallCertificateResponse, error) {
	return send[installcertificate.Request, installcertificate.Response](
		ctx, s.caller, ocpp201j.ActionInstallCertificate, request,
		new(pb.InstallCertificateResponse),
	)
}
