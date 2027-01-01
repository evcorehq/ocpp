//go:build !unit && !integration

//nolint:exhaustruct_v5 // a request leaves out the fields it does not set
package admin_test

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/admin"
	pb "github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppcore/registry"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const (
	stationID = "CS001"
	otherCase = "cs001"

	unknownProfile  = 4
	tooLong         = 256
	tooLongSubject  = 65
	tooManyStations = 1001
	pageSize        = 2
	oneStation      = 1
	secureProfile   = 2

	certificateProfile = 3
	noProfile          = 0
	basicProfile       = 1
	firstName          = "a"

	serialNumber = "SN-0001"
	organization = "Example CPO"

	givenKey = "30313233343536373839414243444546"
	// givenPassword is a password of an OCPP 2.0.1 station.
	givenPassword = "a:Passw0rd|of_2.0.1"
)

var errBroken = errors.New("broken")

// fakeLink is the gateway link with one connected station.
type fakeLink struct {
	stations *registry.Memory
	online   string
	failure  error
}

func (l fakeLink) Connected(
	_ context.Context,
	stationIDs []string,
) (map[string]bool, error) {
	return map[string]bool{
		l.online: slices.Contains(stationIDs, l.online),
	}, l.failure
}

func (l fakeLink) Remove(ctx context.Context, stationID string) error {
	return errors.Join(l.failure, l.stations.Delete(ctx, stationID))
}

func newServer() (*admin.Server, *registry.Memory) {
	stations := new(registry.Memory)

	return admin.NewServer(stations, fakeLink{
		stations: stations, online: stationID, failure: nil,
	}), stations
}

func wantCode(t *testing.T, err error, want codes.Code) {
	t.Helper()

	if status.Code(err) != want {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func create(
	t *testing.T,
	server *admin.Server,
	request *pb.CreateStationRequest,
) *pb.CreateStationResponse {
	t.Helper()

	response, err := server.CreateStation(t.Context(), request)
	if err != nil {
		t.Fatalf("CreateStation: %v", err)
	}

	return response
}

// admits reports whether the station may connect with key over plain
// WebSocket.
func admits(
	t *testing.T,
	stations *registry.Memory,
	key string,
) bool {
	t.Helper()

	password, err := hex.DecodeString(key)
	if err != nil {
		t.Fatalf("key %q: %v", key, err)
	}

	return admitsText(t, stations, string(password))
}

// admitsText reports whether password, sent as it is, admits the station.
func admitsText(
	t *testing.T,
	stations *registry.Memory,
	password string,
) bool {
	t.Helper()

	station, err := stations.Station(t.Context(), stationID)
	if err != nil {
		t.Fatalf("Station: %v", err)
	}

	_, err = station.Admit(registry.Request{
		Identity:    stationID,
		Certificate: nil,
		Authorization: "Basic " + base64.StdEncoding.EncodeToString(
			[]byte(stationID+":"+password),
		),
		TLS: false,
	})

	return err == nil
}

func TestCreateStation_plain(t *testing.T) {
	t.Parallel()

	server, _ := newServer()

	got := create(t, server, &pb.CreateStationRequest{StationId: stationID})
	if got.AuthorizationKey != nil ||
		got.GetStation().GetStationId() != stationID ||
		got.GetStation().GetSecurityProfile() != noProfile ||
		got.GetStation().GetHasAuthorizationKey() {
		t.Errorf("response = %v, want a station on profile 0", got)
	}

	_, err := server.CreateStation(t.Context(), &pb.CreateStationRequest{
		StationId: strings.ToLower(stationID),
	})
	wantCode(t, err, codes.AlreadyExists)
}

// A station on profile 1 or 2 without a given password gets one from the
// engine, in the form of OCPP 1.6 and in the one of OCPP 2.0.1 and 2.1.
func TestCreateStation_makesKey(t *testing.T) {
	t.Parallel()

	server, stations := newServer()

	got := create(t, server, &pb.CreateStationRequest{
		StationId: stationID, SecurityProfile: basicProfile,
	})
	if !got.GetStation().GetHasAuthorizationKey() ||
		!admits(t, stations, got.GetAuthorizationKey()) ||
		!admitsText(t, stations, got.GetBasicAuthPassword()) {
		t.Errorf("response = %v, want a key and a password that work", got)
	}
}

func TestCreateStation_givenKey(t *testing.T) {
	t.Parallel()

	server, stations := newServer()
	key := givenKey

	got := create(t, server, &pb.CreateStationRequest{
		StationId:        stationID,
		SecurityProfile:  basicProfile,
		AuthorizationKey: &key,
	})
	if got.AuthorizationKey != nil || !admits(t, stations, givenKey) {
		t.Errorf("response = %v, want no key, and the given one works", got)
	}
}

func TestCreateStation_invalid(t *testing.T) {
	t.Parallel()

	short := "00"
	key, password := givenKey, givenPassword

	tests := map[string]*pb.CreateStationRequest{
		"no id":           {},
		"long id":         {StationId: strings.Repeat("a", tooLong)},
		"id with slash":   {StationId: "a/b"},
		"id with control": {StationId: "a\x00b"},
		"profile": {
			StationId:       stationID,
			SecurityProfile: unknownProfile,
		},
		"key":      {StationId: stationID, AuthorizationKey: &short},
		"password": {StationId: stationID, BasicAuthPassword: &short},
		"two passwords": {
			StationId:         stationID,
			AuthorizationKey:  &key,
			BasicAuthPassword: &password,
		},
		"profile 3 without a subject": {
			StationId: stationID, SecurityProfile: certificateProfile,
		},
	}

	for name, request := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, _ := newServer()

			_, err := server.CreateStation(t.Context(), request)
			wantCode(t, err, codes.InvalidArgument)
		})
	}
}

func TestCreateStation_invalidSubject(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", tooLongSubject)

	for name, subject := range map[string]*pb.CertificateSubject{
		"no organization":  {SerialNumber: serialNumber},
		"no serial number": {OrganizationName: organization},
		"long serial": {
			SerialNumber: long, OrganizationName: organization,
		},
		"long organization": {
			SerialNumber: serialNumber, OrganizationName: long,
		},
		"control": {
			SerialNumber: "S\x00N", OrganizationName: organization,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, _ := newServer()

			_, err := server.CreateStation(
				t.Context(), &pb.CreateStationRequest{
					StationId: stationID, CertificateSubject: subject,
				},
			)
			wantCode(t, err, codes.InvalidArgument)
		})
	}
}

func TestGetStation(t *testing.T) {
	t.Parallel()

	server, stations := newServer()
	create(t, server, &pb.CreateStationRequest{StationId: stationID})

	err := stations.Update(t.Context(), stationID,
		func(station registry.Station) registry.Station {
			station.Subprotocol = "ocpp1.6"

			return station
		},
	)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := server.GetStation(
		t.Context(), &pb.GetStationRequest{StationId: otherCase},
	)
	if err != nil || !got.GetStation().GetConnected() ||
		got.GetStation().GetSubprotocol() != "ocpp1.6" {
		t.Errorf("GetStation = %v, %v; want it connected", got, err)
	}
}

func TestListStations(t *testing.T) {
	t.Parallel()

	server, _ := newServer()

	for _, name := range []string{"b", "C", firstName} {
		create(t, server, &pb.CreateStationRequest{StationId: name})
	}

	first := list(t, server, "")
	second := list(t, server, first.GetNextPageToken())

	if got := names(first); !slices.Equal(got, []string{firstName, "b"}) {
		t.Errorf("first page = %q, want a and b", got)
	}

	if got := names(second); !slices.Equal(got, []string{"C"}) ||
		second.GetNextPageToken() != "" {
		t.Errorf("second page = %v, want C, the last one", second)
	}
}

func list(
	t *testing.T,
	server *admin.Server,
	token string,
) *pb.ListStationsResponse {
	t.Helper()

	page, err := server.ListStations(t.Context(),
		&pb.ListStationsRequest{PageSize: pageSize, PageToken: token})
	if err != nil {
		t.Fatalf("ListStations: %v", err)
	}

	return page
}

func names(page *pb.ListStationsResponse) []string {
	identities := make([]string, len(page.GetStations()))
	for index, station := range page.GetStations() {
		identities[index] = station.GetStationId()
	}

	return identities
}

// A full last page has no next page.
func TestListStations_fullPage(t *testing.T) {
	t.Parallel()

	server, _ := newServer()
	create(t, server, &pb.CreateStationRequest{StationId: stationID})

	page, err := server.ListStations(
		t.Context(), &pb.ListStationsRequest{PageSize: oneStation},
	)
	if err != nil || page.GetNextPageToken() != "" ||
		len(page.GetStations()) != oneStation {
		t.Errorf("page = %v, %v; want one station and no token", page, err)
	}
}

func TestListStations_invalid(t *testing.T) {
	t.Parallel()

	server, _ := newServer()

	// AA is the token of a page after U+0000.
	for _, request := range []*pb.ListStationsRequest{
		{PageSize: -oneStation},
		{PageSize: tooManyStations},
		{PageToken: "?"},
		{PageToken: "AA"},
	} {
		_, err := server.ListStations(t.Context(), request)
		wantCode(t, err, codes.InvalidArgument)
	}
}

func TestSetSecurityProfile(t *testing.T) {
	t.Parallel()

	server, _ := newServer()
	create(t, server, &pb.CreateStationRequest{StationId: stationID})

	_, err := server.SetAuthorizationKey(t.Context(),
		&pb.SetAuthorizationKeyRequest{StationId: stationID})
	if err != nil {
		t.Fatal(err)
	}

	got, err := server.SetSecurityProfile(t.Context(),
		&pb.SetSecurityProfileRequest{
			StationId: stationID, SecurityProfile: new(int32(secureProfile)),
		})
	if err != nil || got.GetStation().GetSecurityProfile() != secureProfile {
		t.Errorf("SetSecurityProfile = %v, %v; want profile 2", got, err)
	}

	_, err = server.SetSecurityProfile(t.Context(),
		&pb.SetSecurityProfileRequest{
			StationId: stationID, SecurityProfile: new(int32(-secureProfile)),
		})
	wantCode(t, err, codes.InvalidArgument)
}

// A request that forgets the profile must not set 0, the profile without a
// password.
func TestSetSecurityProfile_missing(t *testing.T) {
	t.Parallel()

	server, _ := newServer()
	create(t, server, &pb.CreateStationRequest{
		StationId: stationID, SecurityProfile: secureProfile,
	})

	request := new(pb.SetSecurityProfileRequest)
	request.StationId = stationID

	_, err := server.SetSecurityProfile(t.Context(), request)
	wantCode(t, err, codes.InvalidArgument)

	got, err := server.GetStation(
		t.Context(), &pb.GetStationRequest{StationId: stationID},
	)
	if err != nil || got.GetStation().GetSecurityProfile() != secureProfile {
		t.Errorf("GetStation = %v, %v; want profile 2", got, err)
	}
}

// Security profiles 1 and 2 need a password (OCPP 1.6 Security Whitepaper,
// A00.FR.203 and A00.FR.302). A station that came with profile 3 has none.
func TestSetSecurityProfile_noPassword(t *testing.T) {
	t.Parallel()

	const basicProfile = 1

	server, _ := newServer()
	create(t, server, &pb.CreateStationRequest{
		StationId:          stationID,
		SecurityProfile:    certificateProfile,
		CertificateSubject: certificateSubject(),
	})

	for _, profile := range []int32{basicProfile, secureProfile} {
		_, err := server.SetSecurityProfile(t.Context(),
			&pb.SetSecurityProfileRequest{
				StationId: stationID, SecurityProfile: &profile,
			})
		wantCode(t, err, codes.FailedPrecondition)
	}

	_, err := server.SetAuthorizationKey(t.Context(),
		&pb.SetAuthorizationKeyRequest{StationId: stationID})
	if err != nil {
		t.Fatal(err)
	}

	_, err = server.SetSecurityProfile(t.Context(),
		&pb.SetSecurityProfileRequest{
			StationId: stationID, SecurityProfile: new(int32(secureProfile)),
		})
	if err != nil {
		t.Errorf("SetSecurityProfile with a password: %v", err)
	}
}

func certificateSubject() *pb.CertificateSubject {
	return &pb.CertificateSubject{
		SerialNumber:     serialNumber,
		OrganizationName: organization,
	}
}

// A station on profile 3 has a certificate, so the engine makes no password.
func TestCreateStation_certificateSubject(t *testing.T) {
	t.Parallel()

	server, _ := newServer()

	got := create(t, server, &pb.CreateStationRequest{
		StationId:          stationID,
		SecurityProfile:    certificateProfile,
		CertificateSubject: certificateSubject(),
	})
	if got.AuthorizationKey != nil || !proto.Equal(
		got.GetStation().GetCertificateSubject(), certificateSubject(),
	) {
		t.Errorf("response = %v, want the subject and no key", got)
	}
}

// Profile 3 needs a certificate subject: without it the station could never
// connect.
func TestSetCertificateSubject(t *testing.T) {
	t.Parallel()

	server, _ := newServer()
	create(t, server, &pb.CreateStationRequest{StationId: stationID})

	toCertificate := &pb.SetSecurityProfileRequest{
		StationId:       stationID,
		SecurityProfile: new(int32(certificateProfile)),
	}

	_, err := server.SetSecurityProfile(t.Context(), toCertificate)
	wantCode(t, err, codes.FailedPrecondition)

	set, err := server.SetCertificateSubject(t.Context(),
		&pb.SetCertificateSubjectRequest{
			StationId: stationID, CertificateSubject: certificateSubject(),
		})
	if err != nil || !proto.Equal(
		set.GetStation().GetCertificateSubject(), certificateSubject(),
	) {
		t.Errorf("SetCertificateSubject = %v, %v", set, err)
	}

	got, err := server.SetSecurityProfile(t.Context(), toCertificate)
	if err != nil ||
		got.GetStation().GetSecurityProfile() != certificateProfile {
		t.Errorf("SetSecurityProfile = %v, %v; want profile 3", got, err)
	}

	_, err = server.SetCertificateSubject(t.Context(),
		&pb.SetCertificateSubjectRequest{StationId: stationID})
	wantCode(t, err, codes.InvalidArgument)
}

func TestSetAuthorizationKey(t *testing.T) {
	t.Parallel()

	server, stations := newServer()
	first := create(t, server, &pb.CreateStationRequest{
		StationId: stationID, SecurityProfile: basicProfile,
	}).GetAuthorizationKey()

	made, err := server.SetAuthorizationKey(t.Context(),
		&pb.SetAuthorizationKeyRequest{StationId: stationID})
	if err != nil || !admits(t, stations, made.GetAuthorizationKey()) ||
		!admitsText(t, stations, made.GetBasicAuthPassword()) ||
		admits(t, stations, first) {
		t.Errorf("SetAuthorizationKey = %v, %v; want only the new key",
			made, err)
	}

	key := givenKey

	given, err := server.SetAuthorizationKey(t.Context(),
		&pb.SetAuthorizationKeyRequest{
			StationId: stationID, AuthorizationKey: &key,
		})
	if err != nil || given.AuthorizationKey != nil ||
		!admits(t, stations, givenKey) {
		t.Errorf("SetAuthorizationKey = %v, %v; want the given key",
			given, err)
	}
}

// The password of an OCPP 2.0.1 station is a text that the station sends as
// it is (OCPP 2.0.1 Part 2, A00.FR.205). No answer shows it.
func TestBasicAuthPassword(t *testing.T) {
	t.Parallel()

	server, stations := newServer()
	first, second := givenPassword, givenKey

	made := create(t, server, &pb.CreateStationRequest{
		StationId:         stationID,
		SecurityProfile:   basicProfile,
		BasicAuthPassword: &first,
	})
	if made.AuthorizationKey != nil || made.BasicAuthPassword != nil ||
		!admitsText(t, stations, first) {
		t.Errorf("CreateStation = %v, want the given password", made)
	}

	given, err := server.SetAuthorizationKey(t.Context(),
		&pb.SetAuthorizationKeyRequest{
			StationId: stationID, BasicAuthPassword: &second,
		})
	if err != nil || given.AuthorizationKey != nil ||
		!admitsText(t, stations, second) || admitsText(t, stations, first) {
		t.Errorf("SetAuthorizationKey = %v, %v; want only the new password",
			given, err)
	}
}

func TestSetAuthorizationKey_invalid(t *testing.T) {
	t.Parallel()

	server, _ := newServer()
	key := "not a key"

	_, err := server.SetAuthorizationKey(t.Context(),
		&pb.SetAuthorizationKeyRequest{
			StationId: stationID, AuthorizationKey: &key,
		})
	wantCode(t, err, codes.InvalidArgument)

	if strings.Contains(err.Error(), key) {
		t.Errorf("the error shows the password: %v", err)
	}
}

func TestDeleteStation(t *testing.T) {
	t.Parallel()

	server, _ := newServer()
	create(t, server, &pb.CreateStationRequest{StationId: stationID})

	_, err := server.DeleteStation(
		t.Context(), &pb.DeleteStationRequest{StationId: stationID},
	)
	if err != nil {
		t.Errorf("DeleteStation: %v", err)
	}
}

// one calls each method that names one station.
func one(ctx context.Context, server *admin.Server) map[string]error {
	_, getErr := server.GetStation(
		ctx, &pb.GetStationRequest{StationId: stationID})
	_, profileErr := server.SetSecurityProfile(
		ctx, &pb.SetSecurityProfileRequest{
			StationId: stationID, SecurityProfile: new(int32(secureProfile)),
		})
	_, keyErr := server.SetAuthorizationKey(
		ctx, &pb.SetAuthorizationKeyRequest{StationId: stationID})
	_, subjectErr := server.SetCertificateSubject(
		ctx, &pb.SetCertificateSubjectRequest{
			StationId: stationID, CertificateSubject: certificateSubject(),
		})
	_, deleteErr := server.DeleteStation(
		ctx, &pb.DeleteStationRequest{StationId: stationID})

	return map[string]error{
		"GetStation":            getErr,
		"SetSecurityProfile":    profileErr,
		"SetAuthorizationKey":   keyErr,
		"SetCertificateSubject": subjectErr,
		"DeleteStation":         deleteErr,
	}
}

func TestServer_unknownStation(t *testing.T) {
	t.Parallel()

	server, _ := newServer()

	for name, err := range one(t.Context(), server) {
		if status.Code(err) != codes.NotFound {
			t.Errorf("%s: %v, want NotFound", name, err)
		}
	}
}

// A timeout of the database or the queue can name its address and its user. The
// caller gets the code, and not that text.
func TestServer_hidesTimeout(t *testing.T) {
	t.Parallel()

	const address = "dial tcp 10.0.0.7:6379"

	for failure, want := range map[error]codes.Code{
		context.DeadlineExceeded: codes.DeadlineExceeded,
		context.Canceled:         codes.Canceled,
	} {
		_, stations := newServer()
		server := admin.NewServer(stations, fakeLink{
			stations: stations, online: "",
			failure: fmt.Errorf("%s: %w", address, failure),
		})
		create(t, server, &pb.CreateStationRequest{StationId: stationID})

		_, err := server.GetStation(
			t.Context(), &pb.GetStationRequest{StationId: stationID},
		)
		wantCode(t, err, want)

		if strings.Contains(status.Convert(err).Message(), address) {
			t.Errorf("the caller gets %v", err)
		}
	}
}

// A fault of the store or of the link is Internal, and a canceled call is
// Canceled.
func TestServer_faults(t *testing.T) {
	t.Parallel()

	server, stations := newServer()
	create(t, server, &pb.CreateStationRequest{StationId: stationID})

	broken := admin.NewServer(stations, fakeLink{
		stations: stations, online: "", failure: errBroken,
	})

	_, err := broken.GetStation(
		t.Context(), &pb.GetStationRequest{StationId: stationID})
	wantCode(t, err, codes.Internal)

	_, err = broken.ListStations(t.Context(), &pb.ListStationsRequest{})
	wantCode(t, err, codes.Internal)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	for name, err := range one(ctx, server) {
		if status.Code(err) != codes.Canceled {
			t.Errorf("%s: %v, want Canceled", name, err)
		}
	}

	_, err = server.ListStations(ctx, &pb.ListStationsRequest{})
	wantCode(t, err, codes.Canceled)

	_, err = server.CreateStation(
		ctx, &pb.CreateStationRequest{StationId: stationID})
	wantCode(t, err, codes.Canceled)
}
