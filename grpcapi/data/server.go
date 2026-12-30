package data

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/evcorehq/ocpp/internal/fault"
	types "github.com/evcorehq/ocpp21types"
	pb "github.com/evcorehq/ocppapi/data"
	reports "github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/ocppapi/translate"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The page sizes of the lists.
const (
	noPageSize      = 0
	defaultPageSize = 100
	maxPageSize     = 1000
	// oneMore is the item that tells whether another page follows.
	oneMore = 1
)

// firstVersion is the index where a list without a token starts.
const firstVersion = 0

// tokenSeparator stands between the version and the item in a page token.
const tokenSeparator = " "

// nul is a character that no item in a page token has. A database can refuse
// it.
const nul = '\x00'

var (
	errStationID     = errors.New("stationId: empty")
	errTransactionID = errors.New("transactionId: empty")
	errPageSize      = errors.New("pageSize: must be 0 to 1000")
	errPageToken     = errors.New("pageToken: not from this API")
	// errNoDeviceModel reports a station of OCPP 1.6.
	errNoDeviceModel = errors.New(
		"OCPP 1.6 has no device model: send GetConfiguration",
	)
)

// Server is the DataService, for the stations of every OCPP version.
//
// A Server is safe for concurrent use when its Versions and its Sources are.
type Server struct {
	pb.UnimplementedDataServiceServer

	versions Versions
	sources  map[translate.Version]Source
}

// NewServer returns a Server that answers from the source of each OCPP version.
// Register it with pb.RegisterDataServiceServer.
func NewServer(
	versions Versions,
	sources map[translate.Version]Source,
) *Server {
	return &Server{
		UnimplementedDataServiceServer: pb.UnimplementedDataServiceServer{},
		versions:                       versions,
		sources:                        sources,
	}
}

// GetState returns what the station reported last. A station that has reported
// nothing in the version of its last connection still has its older state.
func (s *Server) GetState(
	ctx context.Context,
	request *pb.GetStateRequest,
) (*pb.GetStateResponse, error) {
	stationID := request.GetStationId()
	if stationID == "" {
		return nil, invalid(errStationID)
	}

	last, err := s.versions.LastVersion(ctx, stationID)
	if err != nil {
		return nil, failure(ctx, err)
	}

	return firstFound(ctx,
		append([]translate.Version{last}, s.newestFirst()...),
		func(version translate.Version) (*pb.GetStateResponse, error) {
			source, known := s.sources[version]
			if !known {
				return nil, ErrNotFound
			}

			return source.State(ctx, stationID)
		},
	)
}

// GetTransaction returns one transaction, with all that the station reported
// about it.
func (s *Server) GetTransaction(
	ctx context.Context,
	request *pb.GetTransactionRequest,
) (*pb.GetTransactionResponse, error) {
	stationID, transactionID := request.GetStationId(),
		request.GetTransactionId()

	switch "" {
	case stationID:
		return nil, invalid(errStationID)
	case transactionID:
		return nil, invalid(errTransactionID)
	default:
	}

	// The integer of OCPP 1.6 is a valid text too.
	_, err := types.NewIdentifierString36(transactionID)
	if err != nil {
		return nil, invalid(fmt.Errorf("transactionId: %w", err))
	}

	found, err := firstFound(ctx, s.newestFirst(),
		func(version translate.Version) (*pb.Transaction, error) {
			return s.sources[version].Transaction(
				ctx, stationID, transactionID,
			)
		},
	)
	if err != nil {
		return nil, err
	}

	return &pb.GetTransactionResponse{Transaction: found}, nil
}

// firstFound returns the first thing that read finds in the versions, or a gRPC
// status error.
//
//nolint:ireturn // T is a type parameter, not an interface.
func firstFound[T any](
	ctx context.Context,
	versions []translate.Version,
	read func(translate.Version) (T, error),
) (T, error) {
	var none T

	for _, version := range versions {
		found, err := read(version)
		if err == nil {
			return found, nil
		}

		if !errors.Is(err, ErrNotFound) {
			return none, failure(ctx, err)
		}
	}

	return none, failure(ctx, ErrNotFound)
}

// ListTransactions returns one page of transactions, without the reports
// between the first and the last one. Those of the newest OCPP version come
// first.
func (s *Server) ListTransactions(
	ctx context.Context,
	request *pb.ListTransactionsRequest,
) (*pb.ListTransactionsResponse, error) {
	asked, err := newPage(request)
	if err != nil {
		return nil, invalid(err)
	}

	found, err := s.transactions(ctx, request.GetStationId(), asked)
	if err != nil {
		return nil, err
	}

	found, last := cut(found, asked.size)
	response := &pb.ListTransactionsResponse{
		Transactions: found, NextPageToken: "",
	}

	if last != nil {
		response.NextPageToken = tokenOf(*last)
	}

	return response, nil
}

// tokenOf returns the token of the page after the transaction.
func tokenOf(last *pb.Transaction) string {
	switch found := last.GetTransaction().(type) {
	case *pb.Transaction_Ocpp16:
		return encodeToken(translate.OCPP16, strconv.Itoa(
			int(found.Ocpp16.GetTransactionId()),
		))
	case *pb.Transaction_Ocpp201:
		return encodeToken(
			translate.OCPP201, found.Ocpp201.GetTransactionId(),
		)
	default:
		return encodeToken(
			translate.OCPP21, last.GetOcpp21().GetTransactionId(),
		)
	}
}

// ListVariables returns one page of the device model, in the version of the
// last connection of the station.
func (s *Server) ListVariables(
	ctx context.Context,
	request *pb.ListVariablesRequest,
) (*pb.ListVariablesResponse, error) {
	asked, err := newPage(request)
	if err != nil {
		return nil, invalid(err)
	}

	model, version, err := s.deviceModel(ctx, request.GetStationId(), asked)
	if err != nil {
		return nil, err
	}

	found, err := model.Variables(
		ctx, request.GetStationId(), asked.after, asked.size+oneMore,
	)
	if err != nil {
		return nil, failure(ctx, err)
	}

	found, last := cut(found, asked.size)
	response := &pb.ListVariablesResponse{
		Variables:     make([]*reports.ReportDataType, len(found)),
		NextPageToken: "",
	}

	for index, variable := range found {
		response.Variables[index] = variable.Report
	}

	if last != nil {
		response.NextPageToken = encodeToken(version, last.Key)
	}

	return response, nil
}

// newestFirst returns the OCPP versions that the server has a source for, the
// newest first.
func (s *Server) newestFirst() []translate.Version {
	var versions []translate.Version

	for _, version := range []translate.Version{
		translate.OCPP21, translate.OCPP201, translate.OCPP16,
	} {
		if s.sources[version] != nil {
			versions = append(versions, version)
		}
	}

	return versions
}

// transactions returns the transactions of the page, and one more when there is
// a next page. The error is a gRPC status error.
func (s *Server) transactions(
	ctx context.Context,
	stationID string,
	asked page,
) ([]*pb.Transaction, error) {
	var found []*pb.Transaction

	// The versions before the one of the token were on the pages before.
	versions := s.newestFirst()
	start := max(slices.Index(versions, asked.version), firstVersion)

	for _, version := range versions[start:] {
		more, err := s.sources[version].Transactions(
			ctx, stationID, asked.after, asked.size+oneMore-len(found),
		)
		if err != nil {
			return nil, pageFailure(ctx, asked, err)
		}

		found = append(found, more...)
		if len(found) > asked.size {
			break
		}

		// The next version starts with its newest transaction.
		asked.after = ""
	}

	return found, nil
}

// pageFailure returns err as a gRPC status error. A source does not find the
// last item of the page before when the token is not one of this server.
func pageFailure(ctx context.Context, asked page, err error) error {
	if asked.after != "" && errors.Is(err, ErrNotFound) {
		return invalid(errPageToken)
	}

	return failure(ctx, err)
}

// deviceModel returns the source of the device model and its version: the one
// of the page token, or else the one of the last connection. The error is a
// gRPC status error.
//
//nolint:ireturn // each version has its own source.
func (s *Server) deviceModel(
	ctx context.Context,
	stationID string,
	asked page,
) (DeviceModel, translate.Version, error) {
	version := asked.version

	if version == "" {
		last, err := s.versions.LastVersion(ctx, stationID)
		if err != nil {
			return nil, "", failure(ctx, err)
		}

		version = last
	}

	model, ok := s.sources[version].(DeviceModel)
	if !ok {
		return nil, "", status.Error(
			codes.FailedPrecondition, errNoDeviceModel.Error(),
		)
	}

	return model, version, nil
}

// page is what a list request asks for.
type page struct {
	// version and after name the last item of the page before. They are empty
	// for the first page.
	version translate.Version
	after   string
	size    int
}

// listRequest is a request for a page of a list.
type listRequest interface {
	GetStationId() string
	GetPageSize() int32
	GetPageToken() string
}

func newPage(request listRequest) (page, error) {
	size := int(request.GetPageSize())

	switch {
	case request.GetStationId() == "":
		return page{}, errStationID
	case size < noPageSize || size > maxPageSize:
		return page{}, errPageSize
	case size == noPageSize:
		size = defaultPageSize
	default:
	}

	version, after, err := decodeToken(request.GetPageToken())
	if err != nil {
		return page{}, err
	}

	return page{version: version, after: after, size: size}, nil
}

// decodeToken returns the version and the last item in a page token. They are
// empty for the first page.
func decodeToken(token string) (translate.Version, string, error) {
	if token == "" {
		return "", "", nil
	}

	text, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", "", errPageToken
	}

	name, after, _ := strings.Cut(string(text), tokenSeparator)
	if after == "" || !utf8.ValidString(after) ||
		strings.ContainsRune(after, nul) {
		return "", "", errPageToken
	}

	switch version := translate.Version(name); version {
	case translate.OCPP16, translate.OCPP201, translate.OCPP21:
		return version, after, nil
	default:
		return "", "", errPageToken
	}
}

func encodeToken(version translate.Version, last string) string {
	return base64.RawURLEncoding.EncodeToString(
		[]byte(string(version) + tokenSeparator + last),
	)
}

// cut returns the first size items, and the last of them when more follow.
func cut[T any](found []T, size int) ([]T, *T) {
	if len(found) <= size {
		return found, nil
	}

	return found[:size], &found[size-oneMore]
}

// invalid returns the status of a request that breaks a rule of the API.
func invalid(err error) error {
	return status.Error(codes.InvalidArgument, err.Error())
}

// failure returns the status of an error of a Source or of the Versions.
func failure(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return status.FromContextError(ctx.Err()).Err()
	case errors.Is(err, ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		return fault.New(fmt.Errorf("data: %w", err), codes.Internal,
			"the core cannot read its data")
	}
}
