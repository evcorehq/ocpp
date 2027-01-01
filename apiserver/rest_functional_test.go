//go:build !unit && !integration

package apiserver_test

import (
	"context"
	"encoding/json"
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
	tb testing.TB, given admin.AdministrationServiceServer,
) string {
	tb.Helper()

	all := new(apiserver.Services)
	admin.RegisterAdministrationServiceServer(all, given)
	admin.RegisterOperatorServiceServer(
		all, new(admin.UnimplementedOperatorServiceServer),
	)
	command.RegisterCommandServiceServer(
		all, new(command.UnimplementedCommandServiceServer),
	)

	source := listen(tb)

	return serveOn(tb, source, all, apiserver.OneToken(token, all))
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
// "METHOD path". There is at least one.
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

	if found == nil {
		t.Error("the OpenAPI document has no operation with a body")
	}

	return found
}

// The server can decode the body of each operation. It either calls the
// service, which has no implementation here, or names a required field. A
// request without a body gets the same answer as one with an empty message.
func TestREST_everyBody(t *testing.T) {
	t.Parallel()

	address := scheme + startAdmin(
		t, new(admin.UnimplementedAdministrationServiceServer),
	)
	parameter := regexp.MustCompile(`\{[^}]*\}`)

	for _, operation := range withBody(t) {
		method, path, _ := strings.Cut(operation, " ")
		path = address + parameter.ReplaceAllString(path, stationID)

		code, body := request(t, method, path, "{}", nil)
		if code != http.StatusNotImplemented &&
			!strings.Contains(body, "required, and not given") {
			t.Errorf("%s: %d %s", operation, code, body)
		}

		noCode, noBody := request(t, method, path, "", nil)
		if noCode != code || message(t, noBody) != message(t, body) {
			t.Errorf("%s without a body: %d %s", operation, noCode, noBody)
		}
	}
}

// message returns the message of a status in JSON.
func message(t *testing.T, body string) string {
	t.Helper()

	var status struct {
		Message string `json:"message"`
	}

	check(t, json.Unmarshal([]byte(body), &status))

	return status.Message
}

// Every refusal is a status in JSON, as the OpenAPI document promises, also
// one from before the REST API.
func TestREST_refusalIsJSON(t *testing.T) {
	t.Parallel()

	address := scheme + startTwo(t) + stationPath + stationID

	for name, test := range map[string]struct {
		header    http.Header
		challenge string
		status    int
		code      codes.Code
	}{
		"wrong token": {
			http.Header{authorization: {bearer + wrongToken}},
			"Bearer", http.StatusUnauthorized, codes.Unauthenticated,
		},
		"token not checked": {
			http.Header{authorization: {bearer + brokenToken}},
			"", http.StatusServiceUnavailable, codes.Unavailable,
		},
		"other origin": {
			http.Header{
				authorization: {bearer + token},
				"Origin":      {"https://example.org"},
			},
			"", http.StatusForbidden, codes.PermissionDenied,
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
			answer.Header.Get("WWW-Authenticate") != test.challenge ||
			answer.Header.Get("Content-Type") != "application/json" {
			t.Errorf("%s: %d %+v %v, %v",
				name, answer.StatusCode, got, answer.Header, err)
		}
	}
}

// subjectOf sends text as the certificate subject of a station. It returns the
// HTTP status, and the subject in the answer.
func subjectOf(t *testing.T, address, text string) (int, string) {
	t.Helper()

	code, body := request(t, http.MethodPut, address, text, nil)

	var answer struct {
		Station map[string]json.RawMessage `json:"station"`
	}

	check(t, json.Unmarshal([]byte(body), &answer))

	return code, string(answer.Station["certificateSubject"])
}

// fuzzSubject sends text as a certificate subject, and then sends back the one
// that the server accepted.
func fuzzSubject(t *testing.T, address, text string) {
	t.Helper()

	code, first := subjectOf(t, address, text)
	if code == http.StatusBadRequest {
		return
	}

	if code != http.StatusOK {
		t.Fatalf("PUT %q: %d", text, code)
	}

	_, second := subjectOf(t, address, first)
	if second != first {
		t.Errorf("PUT %q gave %s, and then %s", text, first, second)
	}
}

// The server answers any body, of a message or of one field, and never fails.
// A subject that it accepts comes back the same.
func FuzzREST_body(f *testing.F) {
	f.Add(`{"serialNumber":"SN-1","organizationName":"ACME"}`)
	f.Add(`{"type":"OnIdle"}`)
	f.Add(``)
	f.Add(`null`)
	f.Add(`{"serialNumber":`)

	address := scheme + startAdmin(f, new(subjects)) + subjectPath
	resets := startSpec(f)

	f.Fuzz(func(t *testing.T, text string) {
		fuzzSubject(t, address, text)

		code, body := post(t, resets, text)
		if code >= http.StatusInternalServerError {
			t.Errorf("POST %q: %d %s", text, code, body)
		}
	})
}

// A URL with text that is not UTF-8 is a mistake of the caller: 400, and not a
// fault of the engine.
func TestServer_InvalidUTF8(t *testing.T) {
	t.Parallel()

	address := scheme + start(t)

	for _, path := range []string{
		"/v1/stations/%FF", "/v1/stations?pageToken=%FF",
		"/v1/events?afterEventId=%FF",
	} {
		code, body := request(t, http.MethodGet, address+path, "", nil)
		if code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want %d",
				path, code, body, http.StatusBadRequest)
		}
	}
}
