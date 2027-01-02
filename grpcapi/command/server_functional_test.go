//go:build !unit && !integration

package command_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/evcorehq/ocpp/grpcapi/command"
	pb "github.com/evcorehq/ocppapi/command"
	"github.com/evcorehq/ocppapi/specjson"
	"github.com/evcorehq/ocppapi/translate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	stationID = "CS001"
	// accepted is the payload of a response with the status Accepted.
	accepted = `{"status":"Accepted"}`
	reset    = "Reset"
	resetNow = `{"type":"Immediate"}`
)

var errBroken = errors.New("broken")

// call is a CALL that a station got (OCPP-J 1.6, section 4.2.1; OCPP 2.1 Part
// 4, section 4.2.1).
type call struct {
	id      string
	action  string
	payload json.RawMessage
}

// readCall reads the CALL in frame.
func readCall(t *testing.T, frame []byte) call {
	t.Helper()

	var (
		number int
		got    call
	)

	parts := []any{&number, &got.id, &got.action, &got.payload}

	err := json.Unmarshal(frame, &parts)
	if err != nil {
		t.Errorf("%s: %v", frame, err)
	}

	return got
}

// station is a Caller with one connected station.
type station struct {
	version translate.Version
	// answer returns the frame that answers a CALL.
	answer func(frame []byte) ([]byte, error)
}

// Version implements command.Caller.
func (s station) Version(
	_ context.Context, id string,
) (translate.Version, error) {
	if id != stationID {
		return "", command.ErrNotConnected
	}

	return s.version, nil
}

// Call implements command.Caller.
func (s station) Call(
	_ context.Context, _ string, version translate.Version, frame []byte,
) ([]byte, error) {
	if version != s.version {
		return nil, errBroken
	}

	return s.answer(frame)
}

// answers returns a station that answers with a CALLRESULT. It fails the test
// unless the CALL has the Action and the payload.
func answers(
	t *testing.T,
	version translate.Version,
	action, payload, response string,
) station {
	t.Helper()

	return station{version: version, answer: func(
		frame []byte,
	) ([]byte, error) {
		got := readCall(t, frame)
		if got.action != action {
			t.Errorf("sent %s, want %s", got.action, action)
		}

		sameJSON(t, got.payload, payload)

		return []byte(`[3,"` + got.id + `",` + response + `]`), nil
	}}
}

// sameJSON fails the test unless got and want are the same JSON value.
func sameJSON(t *testing.T, got []byte, want string) {
	t.Helper()

	first, second := compact(t, got), compact(t, []byte(want))
	if first != second {
		t.Errorf("got  %s\nwant %s", first, second)
	}
}

// compact returns the JSON text with sorted keys.
func compact(t *testing.T, text []byte) string {
	t.Helper()

	var value any

	err := json.Unmarshal(text, &value)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}

	sorted, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return string(sorted)
}

// run calls the method of the server with the request in the JSON of the spec,
// and returns the response in the same form, without the exchange.
func run(
	t *testing.T,
	caller command.Caller,
	method, request string,
) (string, *pb.Exchange, error) {
	t.Helper()

	index := slices.IndexFunc(pb.CommandService_ServiceDesc.Methods,
		func(known grpc.MethodDesc) bool { return known.MethodName == method })

	answer, err := pb.CommandService_ServiceDesc.Methods[index].Handler(
		command.NewServer(caller), t.Context(),
		func(into any) error { return fill(into, request) }, nil,
	)
	if err != nil {
		return "", nil, err //nolint:wrapcheck // the test reads the status
	}

	message, ok := answer.(proto.Message)
	if !ok {
		t.Fatalf("%s returned %T", method, answer)
	}

	reflected := message.ProtoReflect()
	field := reflected.Descriptor().Fields().ByName("exchange")

	exchange, found := reflected.Get(field).Message().Interface().(*pb.Exchange)
	if !found {
		t.Fatalf("%s has no exchange", method)
	}

	reflected.Clear(field)

	text, err := specjson.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}

	return string(text), exchange, nil
}

// fill sets a request from the JSON of the spec.
func fill(into any, text string) error {
	message, ok := into.(proto.Message)
	if !ok {
		return errBroken
	}

	err := specjson.Unmarshal([]byte(text), message)
	if err != nil {
		return err //nolint:wrapcheck // the test reports it
	}

	reflected := message.ProtoReflect()

	field := reflected.Descriptor().Fields().ByName("station_id")
	if !reflected.Has(field) {
		reflected.Set(field, protoreflect.ValueOfString(stationID))
	}

	return nil
}

// sample returns the payload of a message with every field of the spec.
func sample(t *testing.T, version, message string) string {
	t.Helper()

	//nolint:gosec // a file of this module
	text, err := os.ReadFile(filepath.Join(
		"..", "..", version, "testdata", "payloads", message+".json",
	))
	if err != nil {
		t.Fatal(err)
	}

	var found struct {
		Full json.RawMessage `json:"full"`
	}

	err = json.Unmarshal(text, &found)
	if err != nil {
		t.Fatal(err)
	}

	return string(found.Full)
}

// Every command sends the message of the spec with all its fields to a station
// of OCPP 2.0.1 and 2.1, and returns all the fields of the response.
func TestServer_ocpp2(t *testing.T) {
	t.Parallel()

	for _, method := range pb.CommandService_ServiceDesc.Methods {
		name := method.MethodName

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			exchanges(t, translate.OCPP201, "grpc201", name)
			exchanges(t, translate.OCPP21, "grpc21", name)
		})
	}
}

// exchanges checks that the command sends the sample request in the folder, and
// returns the sample response. A version without the message refuses it.
func exchanges(
	t *testing.T, version translate.Version, folder, name string,
) {
	t.Helper()

	if !speaks(version, name) {
		refuses(t, version, name)

		return
	}

	request := sample(t, folder, name+"Request")
	response := sample(t, folder, name+"Response")

	got, exchange, err := run(
		t, answers(t, version, name, request, response), name, request,
	)
	if err != nil {
		t.Fatal(err)
	}

	sameJSON(t, []byte(got), response)
	checkExchange(t, exchange, &pb.Exchange{
		OcppVersion: string(version), Action: name,
		Request: request, Response: response, Omitted: nil,
	})
}

func checkExchange(t *testing.T, got, want *pb.Exchange) {
	t.Helper()

	if got.GetOcppVersion() != want.GetOcppVersion() ||
		got.GetAction() != want.GetAction() ||
		!slices.Equal(got.GetOmitted(), want.GetOmitted()) {
		t.Errorf("exchange %v, want %v", got, want)
	}

	sameJSON(t, []byte(got.GetRequest()), want.GetRequest())
	sameJSON(t, []byte(got.GetResponse()), want.GetResponse())
}

// speaks reports whether the version of OCPP 2 has the message.
func speaks(version translate.Version, action string) bool {
	switch action {
	case changeConfiguration, getConfiguration, getDiagnostics:
		return false
	case "AFRRSignal", "AdjustPeriodicEventStream", "ChangeTransactionTariff",
		"ClearDERControl", "ClearTariffs", "GetDERControl",
		"GetPeriodicEventStream", "GetTariffs", "NotifyAllowedEnergyTransfer",
		"NotifyWebPaymentStarted", "RequestBatterySwap", "SetDERControl",
		"SetDefaultTariff",
		"UpdateDynamicSchedule", "UsePriorityCharging":
		return version == translate.OCPP21
	default:
		return true
	}
}

// refuses checks that a command that the version does not have sends nothing.
func refuses(t *testing.T, version translate.Version, action string) {
	t.Helper()

	_, _, err := run(t, silent(t, version), action, anyRequest(t, action))
	if status.Code(err) != codes.FailedPrecondition {
		t.Errorf("got %v, want FailedPrecondition", err)
	}
}

// anyRequest returns a request of a version that has the command.
func anyRequest(t *testing.T, method string) string {
	t.Helper()

	for _, entry := range commands16() {
		if entry.method == method {
			return entry.request
		}
	}

	return sample(t, "grpc21", method+"Request")
}

// silent returns a station that must get nothing.
func silent(t *testing.T, version translate.Version) station {
	t.Helper()

	return station{version: version, answer: func(
		frame []byte,
	) ([]byte, error) {
		t.Errorf("sent %s", frame)

		return nil, errBroken
	}}
}

// The station speaks another version than the request says: it gets the message
// of its own version, and the CSMS gets the names of the fields left out.
func TestServer_ocpp16(t *testing.T) {
	t.Parallel()

	for _, entry := range commands16() {
		t.Run(entry.action, func(t *testing.T) {
			t.Parallel()

			got, exchange, err := run(t, answers(
				t, translate.OCPP16, entry.action, entry.payload, entry.conf,
			), entry.method, entry.request)
			if err != nil {
				t.Fatal(err)
			}

			sameJSON(t, []byte(got), entry.response)
			checkExchange(t, exchange, &pb.Exchange{
				OcppVersion: string(translate.OCPP16), Action: entry.action,
				Request: entry.payload, Response: entry.conf,
				Omitted: entry.omitted,
			})
		})
	}
}

func fails(err error) func([]byte) ([]byte, error) {
	return func([]byte) ([]byte, error) { return nil, err }
}

func says(text string) func([]byte) ([]byte, error) {
	return func([]byte) ([]byte, error) { return []byte(text), nil }
}

// A refusal can come with a fault of the database. The caller gets only the
// refusal, because the text of a fault can name an address or a user.
func TestServer_refusalWithFault(t *testing.T) {
	t.Parallel()

	for refusal, want := range map[error]codes.Code{
		command.ErrInvalidCall:      codes.InvalidArgument,
		command.ErrNotAccepted:      codes.FailedPrecondition,
		command.ErrAlreadyAccepted:  codes.FailedPrecondition,
		command.ErrTooManyPasswords: codes.FailedPrecondition,
		command.ErrNotConnected:     codes.Unavailable,
		command.ErrNotSent:          codes.Unavailable,
		command.ErrNoAnswer:         codes.DeadlineExceeded,
		command.ErrInvalidAnswer:    codes.Internal,
	} {
		t.Run(refusal.Error(), func(t *testing.T) {
			t.Parallel()

			_, _, err := run(t, station{
				version: translate.OCPP16,
				answer:  fails(errors.Join(refusal, errBroken)),
			}, reset, resetNow)
			wantCode(t, err, want)

			wantText(t, err, refusal)

			if !errors.Is(err, errBroken) {
				t.Errorf("the log gets %v, without the fault", err)
			}
		})
	}
}

// The caller of an invalid CALL still learns what is wrong with it.
func TestServer_invalidCallWithFault(t *testing.T) {
	t.Parallel()

	refusal := fmt.Errorf("%w: a lower profile", command.ErrInvalidCall)

	_, _, err := run(t, station{
		version: translate.OCPP16,
		answer:  fails(errors.Join(refusal, errBroken)),
	}, reset, resetNow)
	wantCode(t, err, codes.InvalidArgument)

	wantText(t, err, refusal)
}

// An error that wraps two refusals always gives the same status.
func TestServer_twoRefusals(t *testing.T) {
	t.Parallel()

	const attempts = 20

	both := errors.Join(command.ErrInvalidCall, command.ErrNotConnected)

	for range attempts {
		_, _, err := run(t,
			station{version: translate.OCPP16, answer: fails(both)},
			reset, resetNow)
		wantCode(t, err, codes.InvalidArgument)
		wantText(t, err, command.ErrInvalidCall)
	}
}

// wantText checks that the caller gets only the text of refusal.
func wantText(t *testing.T, err, refusal error) {
	t.Helper()

	if got := status.Convert(err).Message(); got != refusal.Error() {
		t.Errorf("the caller gets %q, want %q", got, refusal)
	}
}

func TestServer_failures(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		answer func([]byte) ([]byte, error)
		want   codes.Code
	}{
		"invalid call": {fails(command.ErrInvalidCall), codes.InvalidArgument},
		"not accepted": {
			fails(command.ErrNotAccepted), codes.FailedPrecondition,
		},
		"already accepted": {
			fails(command.ErrAlreadyAccepted), codes.FailedPrecondition,
		},
		"too many passwords": {
			fails(command.ErrTooManyPasswords), codes.FailedPrecondition,
		},
		"not sent":  {fails(command.ErrNotSent), codes.Unavailable},
		"offline":   {fails(command.ErrNotConnected), codes.Unavailable},
		"no answer": {fails(command.ErrNoAnswer), codes.DeadlineExceeded},
		"invalid answer": {
			fails(command.ErrInvalidAnswer), codes.Internal,
		},
		"canceled":      {fails(context.Canceled), codes.Canceled},
		"broken":        {fails(errBroken), codes.Internal},
		"no frame":      {says("{"), codes.Internal},
		"another frame": {says(`[2,"1","Heartbeat",{}]`), codes.Internal},
		"no value of the spec": {
			says(`[3,"1",{"status":"Maybe"}]`), codes.Internal,
		},
	} {
		for _, version := range allVersions() {
			t.Run(name+" "+string(version), func(t *testing.T) {
				t.Parallel()

				_, _, err := run(t,
					station{version: version, answer: test.answer},
					reset, resetNow)
				wantCode(t, err, test.want)
			})
		}
	}
}

// A timeout of the database or the queue can name its address and its user. The
// caller gets the code, and not that text.
func TestServer_hidesTimeout(t *testing.T) {
	t.Parallel()

	const address = "dial tcp 10.0.0.7:6379"

	for _, version := range allVersions() {
		for err, want := range map[error]codes.Code{
			context.DeadlineExceeded: codes.DeadlineExceeded,
			context.Canceled:         codes.Canceled,
		} {
			_, _, got := run(t, station{
				version: version,
				answer:  fails(fmt.Errorf("%s: %w", address, err)),
			}, reset, resetNow)
			wantCode(t, got, want)

			if strings.Contains(status.Convert(got).Message(), address) {
				t.Errorf("the caller gets %v", got)
			}
		}
	}
}

// A response with the results of another request tells the CSMS nothing (OCPP
// 2.0.1 and 2.1, B05.FR.01 to B05.FR.03).
func TestServer_answerForAnotherRequest(t *testing.T) {
	t.Parallel()

	const (
		request = `{"setVariableData":[{"attributeValue":"30",` +
			`"component":{"name":"OCPPCommCtrlr"},` +
			`"variable":{"name":"HeartbeatInterval"}}]}`
		answer = `[3,"1",{"setVariableResult":[{` +
			`"attributeStatus":"Accepted",` +
			`"component":{"name":"OCPPCommCtrlr"},` +
			`"variable":{"name":"WebSocketPingInterval"}}]}]`
	)

	for _, version := range []translate.Version{
		translate.OCPP201, translate.OCPP21,
	} {
		_, _, err := run(t,
			station{version: version, answer: says(answer)},
			"SetVariables", request)
		wantCode(t, err, codes.Internal)

		if !strings.Contains(status.Convert(err).Message(), "B05.FR.02") {
			t.Errorf("%s: %v, want the rule B05.FR.02", version, err)
		}
	}
}

// allVersions returns the OCPP versions of the engine.
func allVersions() []translate.Version {
	return []translate.Version{
		translate.OCPP16, translate.OCPP201, translate.OCPP21,
	}
}

func wantCode(t *testing.T, err error, want codes.Code) {
	t.Helper()

	if status.Code(err) != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

func TestServer_station(t *testing.T) {
	t.Parallel()

	server := command.NewServer(silent(t, translate.OCPP21))

	for stationID, want := range map[string]codes.Code{
		"":      codes.InvalidArgument,
		"CS999": codes.Unavailable,
	} {
		request := &pb.ClearCacheRequest{StationId: stationID, CustomData: nil}

		_, err := server.ClearCache(t.Context(), request)
		wantCode(t, err, want)
	}
}

// An unknown OCPP version is a fault of the engine.
func TestServer_unknownVersion(t *testing.T) {
	t.Parallel()

	_, _, err := run(t, silent(t, "3.0"), "ClearCache", noFields)
	if status.Code(err) != codes.Internal {
		t.Errorf("got %v, want Internal", err)
	}
}

// OCPP-J 1.6 section 4.2.3 and OCPP 2.1 Part 4 section 4.2.3: the CSMS gets
// the CALLERROR of the station.
func TestServer_callError(t *testing.T) {
	t.Parallel()

	want := &pb.CallError{
		ErrorCode: "NotSupported", ErrorDescription: "no",
		ErrorDetails: `{"a":1}`,
	}

	for _, version := range allVersions() {
		_, _, err := run(t, station{version: version, answer: says(
			`[4,"1","NotSupported","no",{"a":1}]`,
		)}, reset, resetNow)
		wantCode(t, err, codes.Aborted)

		details := status.Convert(err).Details()
		if !slices.ContainsFunc(details, func(detail any) bool {
			got, ok := detail.(*pb.CallError)

			return ok && proto.Equal(got, want)
		}) {
			t.Errorf("%s: got %v, want %v", version, details, want)
		}
	}
}

// A request that breaks the spec of the version sends nothing.
func TestServer_invalidRequest(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		version         translate.Version
		method, request string
	}{
		"value of another version": {
			translate.OCPP201, reset, `{"type":"Hard"}`,
		},
		"no decimal": {
			translate.OCPP21, "CostUpdated",
			`{"totalCost":1,"transactionId":"` +
				`0123456789012345678901234567890123456789"}`,
		},
		"seven decimal places": {
			translate.OCPP21, "CostUpdated",
			`{"totalCost":1.1234567,"transactionId":"T1"}`,
		},
		"no place in 1.6": {
			translate.OCPP16, reset, `{"type":"OnIdle"}`,
		},
		"profile for another connector": {
			// OCPP 1.6, section 5.16: a ChargePointMaxProfile is for
			// connector 0 only.
			translate.OCPP16, setChargingProfile,
			`{"evseId":1,"chargingProfile":{"id":1,"stackLevel":0,` +
				`"chargingProfilePurpose":"ChargingStationMaxProfile",` +
				`"chargingProfileKind":"Relative","chargingSchedule":[` +
				`{"id":1,"chargingRateUnit":"A","chargingSchedulePeriod":` +
				`[{"startPeriod":0,"limit":16}]}]}}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := run(
				t, silent(t, test.version), test.method, test.request,
			)
			if status.Code(err) != codes.InvalidArgument {
				t.Errorf("got %v, want InvalidArgument", err)
			}
		})
	}
}

// A status goes out in the header fields of the answer. Many gRPC clients take
// 8 KiB of them, so a long text is cut, and long errorDetails are left out.
func TestServer_longStatus(t *testing.T) {
	t.Parallel()

	const (
		limit   = 8 << 10
		tooLong = 6 << 10
		// maxDetails is the size of errorDetails that can still go out.
		maxDetails = 4 << 10
		wrapper    = len(`{"a":""}`)
	)

	long := strings.Repeat("é", tooLong)
	details := `{"a":"` + strings.Repeat("x", maxDetails-wrapper) + `"}`

	for name, test := range map[string]struct {
		answer func([]byte) ([]byte, error)
		want   codes.Code
		// details are the errorDetails that go out.
		details string
	}{
		"refused": {
			fails(fmt.Errorf("%w: %s", command.ErrInvalidCall, long)),
			codes.InvalidArgument, "",
		},
		"CALLERROR": {
			says(`[4,"1","NotSupported","no",{"a":"` + long + `"}]`),
			codes.Aborted, "{}",
		},
		"CALLERROR with long texts": {
			says(`[4,"1","NotSupported","` + long + `",` + details + `]`),
			codes.Aborted, details,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, _, err := run(t,
				station{version: translate.OCPP16, answer: test.answer},
				reset, resetNow)
			wantCode(t, err, test.want)

			got := status.Convert(err)

			// gRPC sends the details in base64, in a header field.
			size := base64.StdEncoding.EncodedLen(proto.Size(got.Proto()))
			if size > limit || !utf8.ValidString(got.Message()) {
				t.Errorf("a status of %d bytes: %s", size, got.Message())
			}

			wantDetails(t, got, test.details)
		})
	}
}

// wantDetails checks the errorDetails of the CALLERROR in failed. A status
// without a CALLERROR has none.
func wantDetails(t *testing.T, failed *status.Status, want string) {
	t.Helper()

	got := ""

	for _, detail := range failed.Details() {
		callError, isCallError := detail.(*pb.CallError)
		if isCallError {
			got = callError.GetErrorDetails()
		}
	}

	if got != want {
		t.Errorf("errorDetails of %d bytes, want %d", len(got), len(want))
	}
}

// The caller does not get the text of a fault of the core.
func TestServer_faultWithoutText(t *testing.T) {
	t.Parallel()

	_, _, err := run(t,
		station{version: translate.OCPP16, answer: fails(errBroken)},
		reset, resetNow)

	got := status.Convert(err).Message()
	if strings.Contains(got, errBroken.Error()) || !errors.Is(err, errBroken) {
		t.Errorf("status text %q of %v", got, err)
	}
}
