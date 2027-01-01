package admin

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/evcorehq/ocpp/operator"
	pb "github.com/evcorehq/ocppapi/admin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The rules of the OperatorService on its fields.
const (
	maxName = 255
	// The base and the size in bits of a port number.
	portBase = 10
	portBits = 16
)

// Errors of a request about an operator that breaks a rule.
var (
	errName = errors.New(
		"name: must have 1 to 255 characters, with no control character",
	)
	errNameWithoutSlug = errors.New(
		"slug: the name has no letter or digit for a slug, so give one",
	)
	errDeciderAddress = errors.New(
		"decider_address: must be host:port, or empty",
	)
	errNoDeciderAddress = errors.New(
		"decider_address: required, and empty to remove the Decider",
	)
	errDefaultOperator = errors.New(
		"operator_id: the default operator cannot be deleted, and its token " +
			"and its Decider are settings of the engine",
	)
)

// unimplementedOperators answers Unimplemented to an operation the
// OperatorServer does not have.
type unimplementedOperators = pb.UnimplementedOperatorServiceServer

// OperatorServer is the OperatorService (docs/adr/0040). It is safe for
// concurrent use when its store is. Only the default operator may call it: the
// API server checks that.
type OperatorServer struct {
	pb.UnimplementedOperatorServiceServer

	operators operator.Store
}

// NewOperatorServer returns an OperatorServer on the store of the operators.
// Register it with pb.RegisterOperatorServiceServer.
func NewOperatorServer(operators operator.Store) *OperatorServer {
	return &OperatorServer{
		UnimplementedOperatorServiceServer: unimplementedOperators{},
		operators:                          operators,
	}
}

// CreateOperator adds an operator and makes its API token. It makes the slug
// from the name when the request has none.
func (s *OperatorServer) CreateOperator(
	ctx context.Context,
	req *pb.CreateOperatorRequest,
) (*pb.CreateOperatorResponse, error) {
	slug, slugErr := slugFor(req)

	err := errors.Join(
		checkName(req.GetName()), slugErr,
		checkDeciderAddress(req.GetDeciderAddress()),
	)
	if err != nil {
		return nil, invalidArgument(err)
	}

	token := operator.NewToken()
	created := operator.Operator{
		ID:             operator.NewID(),
		Name:           req.GetName(),
		Slug:           slug,
		DeciderAddress: req.GetDeciderAddress(),
	}

	err = s.operators.Create(ctx, created, operator.HashToken(token))
	if err != nil {
		return nil, operatorFailed(err)
	}

	return &pb.CreateOperatorResponse{
		Operator: operatorProto(created), ApiToken: token,
	}, nil
}

// GetOperator returns one operator.
func (s *OperatorServer) GetOperator(
	ctx context.Context,
	req *pb.GetOperatorRequest,
) (*pb.GetOperatorResponse, error) {
	found, err := s.operators.Operator(ctx, req.GetOperatorId())
	if err != nil {
		return nil, operatorFailed(err)
	}

	return &pb.GetOperatorResponse{Operator: operatorProto(found)}, nil
}

// ListOperators returns one page of the operators.
func (s *OperatorServer) ListOperators(
	ctx context.Context,
	req *pb.ListOperatorsRequest,
) (*pb.ListOperatorsResponse, error) {
	size, after, err := pageOf(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	found, err := s.operators.Operators(
		ctx, operator.Slug(after), size+oneMore,
	)
	if err != nil {
		return nil, operatorFailed(err)
	}

	next := ""

	if len(found) > size {
		found = found[:size]
		next = pageToken(string(found[size-oneMore].Slug))
	}

	operators := make([]*pb.Operator, len(found))
	for index, each := range found {
		operators[index] = operatorProto(each)
	}

	return &pb.ListOperatorsResponse{
		Operators: operators, NextPageToken: next,
	}, nil
}

// RenameOperator changes the name of an operator. Its slug stays.
func (s *OperatorServer) RenameOperator(
	ctx context.Context,
	req *pb.RenameOperatorRequest,
) (*pb.RenameOperatorResponse, error) {
	err := checkName(req.GetName())
	if err != nil {
		return nil, invalidArgument(err)
	}

	renamed, err := s.operators.Rename(
		ctx, req.GetOperatorId(), req.GetName(),
	)
	if err != nil {
		return nil, operatorFailed(err)
	}

	return &pb.RenameOperatorResponse{Operator: operatorProto(renamed)}, nil
}

// SetOperatorDecider changes the Decider address of an operator, from the next
// message of a station on. An empty address removes the Decider.
func (s *OperatorServer) SetOperatorDecider(
	ctx context.Context,
	req *pb.SetOperatorDeciderRequest,
) (*pb.SetOperatorDeciderResponse, error) {
	if req.DeciderAddress == nil {
		return nil, invalidArgument(errNoDeciderAddress)
	}

	err := checkDeciderAddress(req.GetDeciderAddress())
	if err != nil {
		return nil, invalidArgument(err)
	}

	if req.GetOperatorId() == operator.DefaultID {
		return nil, failedPrecondition(errDefaultOperator)
	}

	changed, err := s.operators.SetDecider(
		ctx, req.GetOperatorId(), req.GetDeciderAddress(),
	)
	if err != nil {
		return nil, operatorFailed(err)
	}

	return &pb.SetOperatorDeciderResponse{
		Operator: operatorProto(changed),
	}, nil
}

// ReplaceOperatorToken makes a new API token for an operator. No new request
// can use the old one. An event stream that is open goes on.
func (s *OperatorServer) ReplaceOperatorToken(
	ctx context.Context,
	req *pb.ReplaceOperatorTokenRequest,
) (*pb.ReplaceOperatorTokenResponse, error) {
	if req.GetOperatorId() == operator.DefaultID {
		return nil, failedPrecondition(errDefaultOperator)
	}

	token := operator.NewToken()

	err := s.operators.SetToken(
		ctx, req.GetOperatorId(), operator.HashToken(token),
	)
	if err != nil {
		return nil, operatorFailed(err)
	}

	return &pb.ReplaceOperatorTokenResponse{ApiToken: token}, nil
}

// DeleteOperator removes an operator without stations, and the history that
// its deleted stations left.
func (s *OperatorServer) DeleteOperator(
	ctx context.Context,
	req *pb.DeleteOperatorRequest,
) (*pb.DeleteOperatorResponse, error) {
	if req.GetOperatorId() == operator.DefaultID {
		return nil, failedPrecondition(errDefaultOperator)
	}

	err := s.operators.Delete(ctx, req.GetOperatorId())
	if err != nil {
		return nil, operatorFailed(err)
	}

	return &pb.DeleteOperatorResponse{}, nil
}

func operatorProto(found operator.Operator) *pb.Operator {
	return &pb.Operator{
		OperatorId:     found.ID,
		Name:           found.Name,
		Slug:           string(found.Slug),
		DeciderAddress: found.DeciderAddress,
	}
}

// slugFor returns the slug that req gives, or the one of its name.
func slugFor(req *pb.CreateOperatorRequest) (operator.Slug, error) {
	if req.GetSlug() == "" {
		slug, err := operator.NewSlug(req.GetName())
		if err != nil {
			return "", errNameWithoutSlug
		}

		return slug, nil
	}

	slug, err := operator.ParseSlug(req.GetSlug())
	if err != nil {
		return "", fmt.Errorf("slug: %w", err)
	}

	return slug, nil
}

func checkName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > maxName ||
		containsControl(name) {
		return errName
	}

	return nil
}

func checkDeciderAddress(address string) error {
	if address == "" {
		return nil
	}

	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || containsControl(host) ||
		strings.ContainsAny(host, notInHost) {
		return errDeciderAddress
	}

	number, err := strconv.ParseUint(port, portBase, portBits)
	if err != nil || number == noPort {
		return errDeciderAddress
	}

	return nil
}

// notInHost are characters that gRPC does not take in the host of an address,
// or that end the host there. The % starts the zone of an IPv6 address, which
// has a meaning only on one machine.
const notInHost = "%/?#@ "

// noPort is the port number that no service has.
const noPort = 0

// operatorFailed returns the status of an error of the operator store.
//
//nolint:wrapcheck // the status is the error of the API
func operatorFailed(err error) error {
	switch {
	case errors.Is(err, operator.ErrUnknown):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, operator.ErrSlugTaken):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, operator.ErrHasStations):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return failed(err)
	}
}
