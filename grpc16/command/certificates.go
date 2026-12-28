package command

import (
	"context"
	"fmt"

	"github.com/evcorehq/ocpp/grpc16/internal/pbconv"
	"github.com/evcorehq/ocpp16messages/deletecertificate"
	"github.com/evcorehq/ocpp16messages/getinstalledcertificateids"
	"github.com/evcorehq/ocpp16messages/installcertificate"
	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/command"
)

// DeleteCertificate sends DeleteCertificate.req (OCPP 1.6 Security
// Whitepaper, use case M04).
func (s *Server) DeleteCertificate(
	ctx context.Context,
	req *pb.DeleteCertificateRequest,
) (*pb.DeleteCertificateResponse, error) {
	data, err := certificateHashData(req.GetCertificateHashData())
	if err != nil {
		return nil, invalidArgument(err)
	}

	request, err := deletecertificate.NewReq(deletecertificate.ReqFields{
		CertificateHashData: data,
	})
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[deletecertificate.Req, deletecertificate.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.DeleteCertificateResponse{
		Status: pbconv.ProtoValue[pb.DeleteCertificateStatusEnumType](
			conf.Status(), deleteCertificateStatuses(),
		),
	}, nil
}

// GetInstalledCertificateIds sends GetInstalledCertificateIds.req (OCPP 1.6
// Security Whitepaper, use case M03).
//
//nolint:revive // the name of the RPC, as the spec writes it.
func (s *Server) GetInstalledCertificateIds(
	ctx context.Context,
	req *pb.GetInstalledCertificateIdsRequest,
) (*pb.GetInstalledCertificateIdsResponse, error) {
	use, err := pbconv.SpecValue(
		certificateTypeField, req.GetCertificateType(), certificateUses(),
	)
	if err != nil {
		return nil, invalidArgument(err)
	}

	request, err := getinstalledcertificateids.NewReq(
		getinstalledcertificateids.ReqFields{CertificateType: use},
	)
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[
		getinstalledcertificateids.Req, getinstalledcertificateids.Conf,
	](ctx, s.caller, req.GetStationId(), request)
	if err != nil {
		return nil, err
	}

	data := make(
		[]*pb.CertificateHashDataType, len(conf.CertificateHashData()),
	)
	for index, certificate := range conf.CertificateHashData() {
		data[index] = certificateHashDataProto(certificate)
	}

	return &pb.GetInstalledCertificateIdsResponse{
		Status: pbconv.ProtoValue[pb.GetInstalledCertificateStatusEnumType](
			conf.Status(), installedCertificateStatuses(),
		),
		CertificateHashData: data,
	}, nil
}

// InstallCertificate sends InstallCertificate.req (OCPP 1.6 Security
// Whitepaper, use case M05).
func (s *Server) InstallCertificate(
	ctx context.Context,
	req *pb.InstallCertificateRequest,
) (*pb.InstallCertificateResponse, error) {
	use, err := pbconv.SpecValue(
		certificateTypeField, req.GetCertificateType(), certificateUses(),
	)
	if err != nil {
		return nil, invalidArgument(err)
	}

	request, err := installcertificate.NewReq(installcertificate.ReqFields{
		CertificateType: use,
		Certificate:     req.GetCertificate(),
	})
	if err != nil {
		return nil, invalidArgument(err)
	}

	conf, err := send[installcertificate.Req, installcertificate.Conf](
		ctx, s.caller, req.GetStationId(), request,
	)
	if err != nil {
		return nil, err
	}

	return &pb.InstallCertificateResponse{
		Status: pbconv.ProtoValue[pb.CertificateStatusEnumType](
			conf.Status(), certificateStatuses(),
		),
	}, nil
}

// certificateHashData builds a CertificateHashDataType (OCPP 1.6 Security
// Whitepaper, section 6.1) from its proto form.
func certificateHashData(
	data *pb.CertificateHashDataType,
) (types.CertificateHashDataType, error) {
	var none types.CertificateHashDataType

	algorithm, err := pbconv.SpecValue(
		"hashAlgorithm", data.GetHashAlgorithm(), hashAlgorithms(),
	)
	if err != nil {
		return none, err
	}

	name, err := types.NewCiString128Type(data.GetIssuerNameHash())
	if err != nil {
		return none, fmt.Errorf("issuerNameHash: %w", err)
	}

	key, err := types.NewCiString128Type(data.GetIssuerKeyHash())
	if err != nil {
		return none, fmt.Errorf("issuerKeyHash: %w", err)
	}

	serial, err := types.NewCiString40Type(data.GetSerialNumber())
	if err != nil {
		return none, fmt.Errorf("serialNumber: %w", err)
	}

	return types.NewCertificateHashDataType(
		types.CertificateHashDataTypeFields{
			HashAlgorithm:  algorithm,
			IssuerNameHash: name,
			IssuerKeyHash:  key,
			SerialNumber:   serial,
		},
	)
}

// certificateHashDataProto returns the proto form of a
// CertificateHashDataType.
func certificateHashDataProto(
	data types.CertificateHashDataType,
) *pb.CertificateHashDataType {
	return &pb.CertificateHashDataType{
		HashAlgorithm: pbconv.ProtoValue[pb.HashAlgorithmEnumType](
			data.HashAlgorithm(), hashAlgorithms(),
		),
		IssuerNameHash: data.IssuerNameHash().Value(),
		IssuerKeyHash:  data.IssuerKeyHash().Value(),
		SerialNumber:   data.SerialNumber().Value(),
	}
}
