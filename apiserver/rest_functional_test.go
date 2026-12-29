//go:build !unit && !integration

package apiserver_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocppapi/admin"
	"github.com/evcorehq/ocppapi/command"
	"github.com/evcorehq/ocppapi/openapi"
	"google.golang.org/grpc/codes"
)

const subjectPath = stationPath + stationID + "/certificate-subject"

// subjects is an Administration service that gives back the subject it gets.
type subjects struct {
	admin.UnimplementedAdministrationServiceServer
}

func (subjects) SetCertificateSubject(
	_ context.Context, request *admin.SetCertificateSubjectRequest,
) (*admin.SetCertificateSubjectResponse, error) {
	station := new(admin.Station)
	station.StationId = request.GetStationId()
	station.CertificateSubject = request.GetCertificateSubject()

	return &admin.SetCertificateSubjectResponse{Station: station}, nil
}

// startAdmin serves given, and returns the address.
func startAdmin(
	t *testing.T, given admin.AdministrationServiceServer,
) string {
	t.Helper()

	all := new(apiserver.Services)
	admin.RegisterAdministrationServiceServer(all, given)
	admin.RegisterOperatorServiceServer(
		all, new(admin.UnimplementedOperatorServiceServer),
	)
	command.RegisterCommandServiceServer(
		all, new(command.UnimplementedCommandServiceServer),
	)

	source, err := new(net.ListenConfig).Listen(t.Context(), network, loopback)
	check(t, err)

	return serveOn(t, source, all, apiserver.OneToken(token, all))
}

// The body of SetCertificateSubject is one field of the request.
func TestREST_bodyIsAField(t *testing.T) {
	t.Parallel()

	address := scheme + startAdmin(t, new(subjects)) + subjectPath

	for given, want := range map[string]struct {
		text string
		code int
	}{
		`{"serialNumber":"SN-1"}`: {`"serialNumber":"SN-1"`, http.StatusOK},
		``:                        {`"stationId":"CP001"`, http.StatusOK},
		`{"serial":"SN-1"}`:       {`\"serial\"`, http.StatusBadRequest},
	} {
		code, body := request(t, http.MethodPut, address, given, nil)
		if code != want.code || !strings.Contains(body, want.text) {
			t.Errorf("PUT %q: %d %s, want %v", given, code, body, want)
		}
	}
}

// withBody returns the operations of the OpenAPI document that take a body, as
// "METHOD path".
func withBody(t *testing.T) []string {
	t.Helper()

	var document struct {
		Paths map[string]map[string]struct {
			RequestBody json.RawMessage `json:"requestBody"`
		} `json:"paths"`
	}

	check(t, json.Unmarshal(openapi.Document(), &document))

	var found []string

	for path, operations := range document.Paths {
		for method, operation := range operations {
			if operation.RequestBody != nil {
				found = append(found, strings.ToUpper(method)+" "+path)
			}
		}
	}

	return found
}

// The server can decode the body of each operation. It either calls the
// service, which has no implementation here, or names a required field.
func TestREST_everyBody(t *testing.T) {
	t.Parallel()

	address := scheme + startAdmin(
		t, new(admin.UnimplementedAdministrationServiceServer),
	)
	parameter := regexp.MustCompile(`\{[^}]*\}`)

	operations := withBody(t)
	if operations == nil {
		t.Error("the OpenAPI document has no operation with a body")
	}

	for _, operation := range operations {
		method, path, _ := strings.Cut(operation, " ")

		code, body := request(
			t, method, address+parameter.ReplaceAllString(path, stationID),
			"{}", nil,
		)
		if code != http.StatusNotImplemented &&
			!strings.Contains(body, "required, and not given") {
			t.Errorf("%s: %d %s", operation, code, body)
		}
	}
}

// Every refusal is a status in JSON, as the OpenAPI document promises, also
// one from before the REST API.
func TestREST_refusalIsJSON(t *testing.T) {
	t.Parallel()

	address := scheme + startTwo(t) + stationPath + stationID

	for name, test := range map[string]struct {
		header http.Header
		status int
		code   codes.Code
	}{
		"wrong token": {
			http.Header{authorization: {bearer + wrongToken}},
			http.StatusUnauthorized, codes.Unauthenticated,
		},
		"token not checked": {
			http.Header{authorization: {bearer + brokenToken}},
			http.StatusServiceUnavailable, codes.Unavailable,
		},
		"other origin": {
			http.Header{
				authorization: {bearer + token},
				"Origin":      {"https://example.org"},
			},
			http.StatusForbidden, codes.PermissionDenied,
		},
	} {
		sent, err := http.NewRequestWithContext(
			t.Context(), http.MethodPost, address, strings.NewReader("{}"),
		)
		check(t, err)

		sent.Header = test.header

		answer, err := new(http.Client).Do(sent)
		check(t, err)

		var got struct {
			Message string     `json:"message"`
			Code    codes.Code `json:"code"`
		}

		err = json.NewDecoder(answer.Body).Decode(&got)
		_ = answer.Body.Close()

		if err != nil || answer.StatusCode != test.status ||
			got.Code != test.code || got.Message == "" ||
			answer.Header.Get("Content-Type") != "application/json" {
			t.Errorf("%s: %d %+v, %v", name, answer.StatusCode, got, err)
		}
	}
}
