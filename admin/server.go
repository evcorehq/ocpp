package admin

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/evcorehq/ocpp/internal/fault"
	pb "github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppsecurity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// The rules of the Administration API on its fields.
const (
	maxStationID    = 255
	defaultPageSize = 100
	maxPageSize     = 1000
	// maxSubject is the longest commonName and organizationName of X.520.
	maxSubject = 64
	noPageSize = 0
	// oneMore station than the page holds shows whether there is a next
	// page.
	oneMore = 1
)

// Errors of a request that breaks a rule. None of them shows a password.
var (
	errStationID = errors.New(
		"station_id: must have 1 to 255 characters, with no \"/\" and no " +
			"control character",
	)
	errSecurityProfile    = errors.New("security_profile: must be 0, 1, 2 or 3")
	errNoSecurityProfile  = errors.New("security_profile: required")
	errCertificateSubject = errors.New(
		"certificate_subject: serial_number and organization_name must " +
			"have 1 to 64 characters, and no control characters",
	)
	errNoCertificateSubject = errors.New(
		"certificate_subject: security profile 3 needs it",
	)
	errNoPassword = errors.New(
		"authorization_key: security profiles 1 and 2 need a password",
	)
	errTwoPasswords = errors.New(
		keyField + " and " + textField + ": a station has one password, " +
			"so give one of them",
	)
	errPageSize  = errors.New("page_size: must be 0 to 1000")
	errPageToken = errors.New("page_token: not from this API")
)

// Link is the part of the gateway link that the API needs. The link.Server
// of the core is one, next to its routes.
type Link interface {
	// Connected returns which of the stations have an open connection.
	Connected(
		ctx context.Context,
		stationIDs []string,
	) (map[string]bool, error)
	// Remove closes the connection of the station and deletes the station
	// from the registry. It returns an error that wraps
	// registry.ErrUnknownStation when there is no such station.
	Remove(ctx context.Context, stationID string) error
}

// unimplemented answers Unimplemented to an operation the Server does not
// have, such as one a newer ocppapi adds.
type unimplemented = pb.UnimplementedAdministrationServiceServer

// Server is the AdministrationService. It is safe for concurrent use when
// its store and its Link are.
type Server struct {
	pb.UnimplementedAdministrationServiceServer

	stations registry.Store
	link     Link
}

// NewServer returns a Server on the registry and the gateway link. Register
// it with pb.RegisterAdministrationServiceServer.
func NewServer(stations registry.Store, link Link) *Server {
	return &Server{
		UnimplementedAdministrationServiceServer: unimplemented{},
		stations:                                 stations,
		link:                                     link,
	}
}

// CreateStation adds a station. It makes a password for a station on
// security profile 1 or 2 when the request has none.
func (s *Server) CreateStation(
	ctx context.Context,
	req *pb.CreateStationRequest,
) (*pb.CreateStationResponse, error) {
	station, err := newStation(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	var made newPassword

	if req.AuthorizationKey != nil || req.BasicAuthPassword != nil ||
		station.SecurityProfile.UsesAuthorizationKey() {
		made, err = newKey(req.AuthorizationKey, req.BasicAuthPassword)
		if err != nil {
			return nil, err
		}

		station = station.SetKey(made.hash)
	}

	err = s.stations.Create(ctx, station)
	if err != nil {
		return nil, failed(err)
	}

	return &pb.CreateStationResponse{
		Station:           stationProto(station, false),
		AuthorizationKey:  made.key,
		BasicAuthPassword: made.text,
	}, nil
}

// GetStation returns one station.
func (s *Server) GetStation(
	ctx context.Context,
	req *pb.GetStationRequest,
) (*pb.GetStationResponse, error) {
	station, err := s.station(ctx, req.GetStationId())
	if err != nil {
		return nil, err
	}

	return &pb.GetStationResponse{Station: station}, nil
}

// ListStations returns one page of the stations.
func (s *Server) ListStations(
	ctx context.Context,
	req *pb.ListStationsRequest,
) (*pb.ListStationsResponse, error) {
	size, after, err := pageOf(req)
	if err != nil {
		return nil, invalidArgument(err)
	}

	found, err := s.stations.Stations(ctx, after, size+oneMore)
	if err != nil {
		return nil, failed(err)
	}

	next := ""

	if len(found) > size {
		found = found[:size]
		next = pageToken(found[size-oneMore].Identity)
	}

	stations, err := s.withConnection(ctx, found)
	if err != nil {
		return nil, err
	}

	return &pb.ListStationsResponse{
		Stations: stations, NextPageToken: next,
	}, nil
}

// SetSecurityProfile gives a station another security profile, from its next
// connection on. It ends a change of the profile that is still open. Profiles 1
// and 2 need a password first, and profile 3 needs a certificate subject.
func (s *Server) SetSecurityProfile(
	ctx context.Context,
	req *pb.SetSecurityProfileRequest,
) (*pb.SetSecurityProfileResponse, error) {
	if req.SecurityProfile == nil {
		return nil, invalidArgument(errNoSecurityProfile)
	}

	profile, err := newProfile(req.GetSecurityProfile())
	if err != nil {
		return nil, invalidArgument(err)
	}

	var refused error

	err = s.stations.Update(ctx, req.GetStationId(),
		func(station registry.Station) registry.Station {
			changed := station.SetProfile(profile)

			refused = missing(changed)
			if refused != nil {
				return station
			}

			return changed
		},
	)
	if err != nil {
		return nil, failed(err)
	}

	if refused != nil {
		return nil, failedPrecondition(refused)
	}

	station, err := s.station(ctx, req.GetStationId())
	if err != nil {
		return nil, err
	}

	return &pb.SetSecurityProfileResponse{Station: station}, nil
}

// SetCertificateSubject gives a station another certificate subject, from its
// next connection on.
func (s *Server) SetCertificateSubject(
	ctx context.Context,
	req *pb.SetCertificateSubjectRequest,
) (*pb.SetCertificateSubjectResponse, error) {
	subject, err := newSubject(req.GetCertificateSubject())
	if err != nil {
		return nil, invalidArgument(err)
	}

	err = s.stations.Update(ctx, req.GetStationId(),
		func(station registry.Station) registry.Station {
			return station.SetCertificateSubject(subject)
		},
	)
	if err != nil {
		return nil, failed(err)
	}

	station, err := s.station(ctx, req.GetStationId())
	if err != nil {
		return nil, err
	}

	return &pb.SetCertificateSubjectResponse{Station: station}, nil
}

// SetAuthorizationKey gives a station another password, from its next
// connection on. It ends a change of the password that is still open.
func (s *Server) SetAuthorizationKey(
	ctx context.Context,
	req *pb.SetAuthorizationKeyRequest,
) (*pb.SetAuthorizationKeyResponse, error) {
	made, err := newKey(req.AuthorizationKey, req.BasicAuthPassword)
	if err != nil {
		return nil, err
	}

	err = s.stations.Update(ctx, req.GetStationId(),
		func(station registry.Station) registry.Station {
			return station.SetKey(made.hash)
		},
	)
	if err != nil {
		return nil, failed(err)
	}

	return &pb.SetAuthorizationKeyResponse{
		AuthorizationKey: made.key, BasicAuthPassword: made.text,
	}, nil
}

// DeleteStation closes the connection of a station and deletes it. Its
// history stays, without the identity and the personal data.
func (s *Server) DeleteStation(
	ctx context.Context,
	req *pb.DeleteStationRequest,
) (*pb.DeleteStationResponse, error) {
	err := s.link.Remove(ctx, req.GetStationId())
	if err != nil {
		return nil, failed(err)
	}

	return &pb.DeleteStationResponse{}, nil
}

// station returns the proto form of one station.
func (s *Server) station(
	ctx context.Context,
	stationID string,
) (*pb.Station, error) {
	station, err := s.stations.Station(ctx, stationID)
	if err != nil {
		return nil, failed(err)
	}

	connected, err := s.link.Connected(ctx, []string{station.Identity})
	if err != nil {
		return nil, failed(err)
	}

	return stationProto(station, connected[station.Identity]), nil
}

// withConnection returns the proto form of the stations, each with whether
// it is connected.
func (s *Server) withConnection(
	ctx context.Context,
	stations []registry.Station,
) ([]*pb.Station, error) {
	stationIDs := make([]string, len(stations))
	for index, station := range stations {
		stationIDs[index] = station.Identity
	}

	connected, err := s.link.Connected(ctx, stationIDs)
	if err != nil {
		return nil, failed(err)
	}

	protos := make([]*pb.Station, len(stations))
	for index, station := range stations {
		protos[index] = stationProto(station, connected[station.Identity])
	}

	return protos, nil
}

// pageRequest is a request for one page of a list.
type pageRequest interface {
	GetPageSize() int32
	GetPageToken() string
}

// pageToken returns the token of the page after the entry last.
func pageToken(last string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(last))
}

// pageOf returns the size of the page that req asks for, and the entry
// before it.
func pageOf(req pageRequest) (int, string, error) {
	size := int(req.GetPageSize())
	if size < noPageSize || size > maxPageSize {
		return noPageSize, "", errPageSize
	}

	if size == noPageSize {
		size = defaultPageSize
	}

	after, err := base64.RawURLEncoding.DecodeString(req.GetPageToken())
	if err != nil || !utf8.Valid(after) || containsControl(string(after)) {
		return noPageSize, "", errPageToken
	}

	return size, string(after), nil
}

func stationProto(station registry.Station, connected bool) *pb.Station {
	return &pb.Station{
		StationId: station.Identity,
		//nolint:gosec // a profile is 0 to 3
		SecurityProfile:     int32(station.SecurityProfile),
		HasAuthorizationKey: station.HasKey(),
		Subprotocol:         station.Subprotocol,
		Connected:           connected,
		CertificateSubject:  subjectProto(station),
	}
}

// newStation returns the station that req asks for, without a password.
func newStation(req *pb.CreateStationRequest) (registry.Station, error) {
	station := registry.New(req.GetStationId())

	err := checkStationID(req.GetStationId())
	if err != nil {
		return station, err
	}

	profile, err := newProfile(req.GetSecurityProfile())
	if err != nil {
		return station, err
	}

	station = station.SetProfile(profile)

	if req.GetCertificateSubject() != nil {
		subject, err := newSubject(req.GetCertificateSubject())
		if err != nil {
			return station, err
		}

		station = station.SetCertificateSubject(subject)
	}

	if !fitsCertificate(station) {
		return station, errNoCertificateSubject
	}

	return station, nil
}

// subjectProto returns nil for a station without a certificate subject.
func subjectProto(station registry.Station) *pb.CertificateSubject {
	if !station.HasCertificateSubject() {
		return nil
	}

	return &pb.CertificateSubject{
		SerialNumber:     station.CertificateSubject.SerialNumber,
		OrganizationName: station.CertificateSubject.OrganizationName,
	}
}

// missing returns an error for a station that does not have what its security
// profile needs, and so could never connect.
func missing(station registry.Station) error {
	needsPassword := station.SecurityProfile == ocppsecurity.ProfileBasic ||
		station.SecurityProfile == ocppsecurity.ProfileTLSBasic

	switch {
	case !fitsCertificate(station):
		return errNoCertificateSubject
	case needsPassword && !station.HasKey():
		return errNoPassword
	default:
		return nil
	}
}

// fitsCertificate reports whether a certificate can fit the station. Security
// profile 3 needs a certificate subject for that.
func fitsCertificate(station registry.Station) bool {
	return station.HasCertificateSubject() ||
		station.SecurityProfile != ocppsecurity.ProfileTLSClientCertificate
}

func newSubject(
	subject *pb.CertificateSubject,
) (ocppsecurity.StationSubject, error) {
	if !validSubject(subject.GetSerialNumber()) ||
		!validSubject(subject.GetOrganizationName()) {
		return ocppsecurity.StationSubject{}, errCertificateSubject
	}

	return ocppsecurity.StationSubject{
		SerialNumber:     subject.GetSerialNumber(),
		OrganizationName: subject.GetOrganizationName(),
	}, nil
}

func validSubject(value string) bool {
	return value != "" && !containsControl(value) &&
		utf8.RuneCountInString(value) <= maxSubject
}

// The fields of a password in a request.
const (
	keyField  = "authorization_key"
	textField = "basic_auth_password"
)

// newPassword is a password for a station.
type newPassword struct {
	// key and text are the password that the engine made: the same bytes in
	// hexadecimal digits (OCPP 1.6), and as a text (OCPP 2.0.1 and 2.1). They
	// are nil for a password that the request gave.
	key, text *string
	hash      ocppsecurity.KeyHash
}

// newKey returns the password in a request: key holds it in hexadecimal digits,
// password as a text. Without either, newKey makes one for a station of any
// version.
func newKey(key, password *string) (newPassword, error) {
	var none newPassword

	switch {
	case key != nil && password != nil:
		return none, invalidArgument(errTwoPasswords)
	case password != nil:
		hash, err := ocppsecurity.HashBasicAuthPassword(*password)

		return newPassword{key: nil, text: nil, hash: hash},
			passwordError(textField, err)
	case key != nil:
		parsed, err := ocppsecurity.ParseAuthorizationKey(*key)
		if err != nil {
			return none, passwordError(keyField, err)
		}

		hash, err := parsed.Hash()

		return newPassword{key: nil, text: nil, hash: hash},
			passwordError(keyField, err)
	default:
		text := ocppsecurity.NewBasicAuthPassword()
		hash, err := ocppsecurity.HashBasicAuthPassword(text)

		return newPassword{
			key:  new(strings.ToUpper(hex.EncodeToString([]byte(text)))),
			text: &text,
			hash: hash,
		}, passwordError(textField, err)
	}
}

// passwordError returns the status of a password that breaks a rule. It is
// nil when err is.
func passwordError(field string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ocppsecurity.ErrInvalidKey),
		errors.Is(err, ocppsecurity.ErrInvalidPassword):
		return invalidArgument(fmt.Errorf("%s: %w", field, err))
	default:
		return failed(err)
	}
}

func newProfile(number int32) (ocppsecurity.Profile, error) {
	profile := ocppsecurity.Profile(number)
	if !profile.IsValid() {
		return ocppsecurity.ProfileNone, errSecurityProfile
	}

	return profile, nil
}

// checkStationID checks the identity of a new station. It is the last
// segment of the path of the connection URL, so it has no "/" (OCPP-J 1.6,
// section 3.1.1).
func checkStationID(stationID string) error {
	if stationID == "" || utf8.RuneCountInString(stationID) > maxStationID ||
		strings.ContainsRune(stationID, '/') ||
		containsControl(stationID) {
		return errStationID
	}

	return nil
}

func containsControl(text string) bool {
	return strings.ContainsFunc(text, unicode.IsControl)
}

// invalidArgument returns the status of a request that breaks a rule.
func invalidArgument(err error) error {
	//nolint:wrapcheck // the status is the error of the API
	return status.Error(codes.InvalidArgument, err.Error())
}

// failedPrecondition returns the status of a request that the station is not
// ready for.
func failedPrecondition(err error) error {
	//nolint:wrapcheck // the status is the error of the API
	return status.Error(codes.FailedPrecondition, err.Error())
}

// failed returns the status of an error of the registry or the link.
//
//nolint:wrapcheck // the status is the error of the API
func failed(err error) error {
	switch {
	case errors.Is(err, registry.ErrUnknownStation):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, registry.ErrStationExists):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	default:
		return fault.New(err, codes.Internal, "the core failed")
	}
}
