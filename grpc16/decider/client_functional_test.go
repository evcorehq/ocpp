//go:build !unit && !integration

package decider_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/grpc16/decider"
	"github.com/evcorehq/ocpp16j"
	"github.com/evcorehq/ocpp16messages/authorize"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp16messages/datatransfer"
	"github.com/evcorehq/ocpp16messages/signcertificate"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	"github.com/evcorehq/ocpp16messages/stoptransaction"
	types "github.com/evcorehq/ocpp16types"
	pb "github.com/evcorehq/ocppapi/ocpp16/decider"
	pbtypes "github.com/evcorehq/ocppapi/ocpp16/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	// clockSeconds is the engine clock of every test, 2026-12-21 13:00 UTC.
	clockSeconds  = 1797858000
	noNanoseconds = 0
	// station is the Charge Point identity of every test.
	station = "CP001"
	// bufferSize is the size of the in-memory connection buffer.
	bufferSize = 1 << 20
	// heartbeat is the interval the fake CSMS answers, in seconds.
	heartbeat = 300
	// meterStart and meterStop are meter readings in Wh.
	meterStart = 1000
	meterStop  = 1500
	// connector and transaction ids of the transaction tests.
	connector   = 1
	transaction = 42
	reservation = 7
	// unknownStatus is a RegistrationStatus number that is no spec value.
	unknownStatus pbtypes.RegistrationStatus = 99
	// idTag is the idTag of every test.
	idTag = "04A2B3C4"
	// badRequest reports a request that the fake CSMS got wrong.
	badRequest = "request = %v"
)

// The statuses that the fake CSMS answers with.
const (
	unspecified = pbtypes.
			RegistrationStatus_REGISTRATION_STATUS_UNSPECIFIED
	transferred = pbtypes.
			DataTransferStatus_DATA_TRANSFER_STATUS_ACCEPTED
)

// unimplemented answers Unimplemented to every operation.
type unimplemented = pb.UnimplementedDeciderServiceServer

// csms is a fake DeciderService. Each test sets the answers it needs and
// reads back the request it got.
type csms struct {
	pb.UnimplementedDeciderServiceServer

	boot     *pb.BootNotificationResponse
	auth     *pb.AuthorizeResponse
	start    *pb.StartTransactionResponse
	stop     *pb.StopTransactionResponse
	transfer *pb.DataTransferResponse
	sign     *pb.SignCertificateResponse
	block    bool
	last     proto.Message
}

func (s *csms) BootNotification(
	ctx context.Context,
	request *pb.BootNotificationRequest,
) (*pb.BootNotificationResponse, error) {
	s.last = request

	if s.block {
		<-ctx.Done()

		return nil, fmt.Errorf("fake CSMS: %w", ctx.Err())
	}

	return s.boot, nil
}

func (s *csms) Authorize(
	_ context.Context,
	request *pb.AuthorizeRequest,
) (*pb.AuthorizeResponse, error) {
	s.last = request

	return s.auth, nil
}

func (s *csms) StartTransaction(
	_ context.Context,
	request *pb.StartTransactionRequest,
) (*pb.StartTransactionResponse, error) {
	s.last = request

	return s.start, nil
}

func (s *csms) StopTransaction(
	_ context.Context,
	request *pb.StopTransactionRequest,
) (*pb.StopTransactionResponse, error) {
	s.last = request

	return s.stop, nil
}

func (s *csms) DataTransfer(
	_ context.Context,
	request *pb.DataTransferRequest,
) (*pb.DataTransferResponse, error) {
	s.last = request

	return s.transfer, nil
}

func (s *csms) SignCertificate(
	_ context.Context,
	request *pb.SignCertificateRequest,
) (*pb.SignCertificateResponse, error) {
	s.last = request

	return s.sign, nil
}

// wantRequest checks that the CSMS got the request with the fields in text.
func (s *csms) wantRequest(t *testing.T, want proto.Message, text string) {
	t.Helper()

	err := protojson.Unmarshal([]byte(text), want)
	if err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if !proto.Equal(s.last, want) {
		t.Errorf(badRequest+", want %v", s.last, want)
	}
}

// newCSMS returns a fake CSMS with no answers set.
func newCSMS() *csms {
	return &csms{
		UnimplementedDeciderServiceServer: unimplemented{},
		boot:                              nil,
		auth:                              nil,
		start:                             nil,
		stop:                              nil,
		transfer:                          nil,
		sign:                              nil,
		block:                             false,
		last:                              nil,
	}
}

// fixedClock is the engine clock of every test.
func fixedClock() time.Time {
	return time.Unix(clockSeconds, noNanoseconds).UTC()
}

// dial serves the fake CSMS on an in-memory connection and returns a Client
// that calls it.
func dial(t *testing.T, server pb.DeciderServiceServer) *decider.Client {
	t.Helper()

	listener := bufconn.Listen(bufferSize)
	grpcServer := grpc.NewServer()
	pb.RegisterDeciderServiceServer(grpcServer, server)

	go func() { _ = grpcServer.Serve(listener) }()

	t.Cleanup(grpcServer.Stop)

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(
			func(ctx context.Context, _ string) (net.Conn, error) {
				return listener.DialContext(ctx)
			},
		),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return decider.NewClient(conn, fixedClock)
}

// result holds the two results of a constructor.
type result[T any] struct {
	value T
	err   error
}

// ok takes the results of a constructor, for result.get.
func ok[T any](value T, err error) result[T] {
	return result[T]{value: value, err: err}
}

// get fails the test on an error and returns the value.
//
//nolint:ireturn // T is a type parameter, not an interface.
func (r result[T]) get(t *testing.T) T {
	t.Helper()

	if r.err != nil {
		t.Fatal(r.err)
	}

	return r.value
}

// idToken returns the IdToken of every test.
func idToken(t *testing.T) types.IdToken {
	t.Helper()

	return types.NewIdToken(ok(types.NewCiString20Type(idTag)).get(t))
}

// integer returns an Integer of a test value.
func integer(t *testing.T, value int) types.Integer {
	t.Helper()

	return ok(types.NewInteger(value)).get(t)
}

// dateTime returns the DateTime of the fixed clock.
func dateTime(t *testing.T) types.DateTime {
	t.Helper()

	return ok(types.NewDateTime(fixedClock().Format(time.RFC3339))).get(t)
}

// bootRequest is the BootNotification.req of OCPP 1.6, section 6.3, with every
// field.
func bootRequest(t *testing.T) bootnotification.Req {
	t.Helper()

	return ok(ocpp16j.DecodePayload[bootnotification.Req](json.RawMessage(`{
		"chargePointModel":"Model","chargePointVendor":"Vendor",
		"chargeBoxSerialNumber":"Box","chargePointSerialNumber":"Serial",
		"firmwareVersion":"1.0","iccid":"Iccid","imsi":"Imsi",
		"meterSerialNumber":"Meter","meterType":"Type"}`))).get(t)
}

// idTagInfo returns a proto IdTagInfo with a status only.
func idTagInfo(value pbtypes.AuthorizationStatus) *pbtypes.IdTagInfo {
	return &pbtypes.IdTagInfo{
		ExpiryDate:  nil,
		ParentIdTag: nil,
		Status:      value,
	}
}

// The CSMS's status and interval reach BootNotification.conf, and
// currentTime comes from the engine's clock (OCPP 1.6, section 6.4).
func TestClient_BootNotification(t *testing.T) {
	t.Parallel()

	fake := newCSMS()
	fake.boot = &pb.BootNotificationResponse{
		Status:   pbtypes.RegistrationStatus_REGISTRATION_STATUS_ACCEPTED,
		Interval: heartbeat,
	}

	client := dial(t, fake)

	conf := ok(client.BootNotification(
		t.Context(), station, bootRequest(t),
	)).get(t)

	if conf.Status() != types.RegistrationStatusAccepted {
		t.Errorf("status = %s, want Accepted", conf.Status())
	}

	if conf.Interval().Value() != heartbeat {
		t.Errorf("interval = %d, want %d", conf.Interval().Value(), heartbeat)
	}

	if !conf.CurrentTime().Value().Equal(fixedClock()) {
		t.Errorf("currentTime = %s, want the clock", conf.CurrentTime())
	}

	fake.wantRequest(t, new(pb.BootNotificationRequest), `{
		"stationId":"CP001","chargePointModel":"Model",
		"chargePointVendor":"Vendor","chargeBoxSerialNumber":"Box",
		"chargePointSerialNumber":"Serial","firmwareVersion":"1.0",
		"iccid":"Iccid","imsi":"Imsi","meterSerialNumber":"Meter",
		"meterType":"Type"}`)
}

// An answer that breaks the spec is no answer: the engine then sends the
// fallback of ADR 0017.
func TestClient_BootNotification_invalidAnswer(t *testing.T) {
	t.Parallel()

	answers := map[string]*pb.BootNotificationResponse{
		"unspecified status": {
			Status:   unspecified,
			Interval: heartbeat,
		},
		"unknown status number": {
			Status:   unknownStatus,
			Interval: heartbeat,
		},
	}

	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := newCSMS()
			fake.boot = answer

			_, err := dial(t, fake).BootNotification(
				t.Context(), station, bootRequest(t),
			)
			if !errors.Is(err, decider.ErrInvalidAnswer) {
				t.Errorf("err = %v, want ErrInvalidAnswer", err)
			}
		})
	}
}

// The caller's deadline ends a slow call: the Decider deadline stays below
// the Charge Point's timeout (ADR 0017).
func TestClient_BootNotification_deadline(t *testing.T) {
	t.Parallel()

	fake := newCSMS()
	fake.block = true

	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()

	_, err := dial(t, fake).BootNotification(ctx, station, bootRequest(t))
	if status.Code(err) != codes.DeadlineExceeded {
		t.Errorf("err = %v, want DeadlineExceeded", err)
	}
}

// Authorize sends the idTag and returns the CSMS's idTagInfo with its
// optional fields (OCPP 1.6, sections 6.1, 6.2 and 7.27).
func TestClient_Authorize(t *testing.T) {
	t.Parallel()

	parent := "PARENT"
	fake := newCSMS()
	fake.auth = &pb.AuthorizeResponse{IdTagInfo: &pbtypes.IdTagInfo{
		ExpiryDate:  timestamppb.New(fixedClock()),
		ParentIdTag: &parent,
		Status:      pbtypes.AuthorizationStatus_AUTHORIZATION_STATUS_BLOCKED,
	}}

	request := authorize.NewReq(authorize.ReqFields{
		IdTag: idToken(t),
	})

	conf := ok(dial(t, fake).Authorize(t.Context(), station, request)).get(t)

	info := conf.IdTagInfo()
	if info.Status() != types.AuthorizationStatusBlocked ||
		info.ParentIdTag() == nil || info.ExpiryDate() == nil {
		t.Errorf("idTagInfo = %s", info)
	}

	fake.wantRequest(t, new(pb.AuthorizeRequest),
		`{"stationId":"CP001","idTag":"04A2B3C4"}`)
}

// startRequest is a StartTransaction.req with every field.
func startRequest(t *testing.T) starttransaction.Req {
	t.Helper()

	reservationID := integer(t, reservation)

	return ok(starttransaction.NewReq(starttransaction.ReqFields{
		ConnectorId:   integer(t, connector),
		IdTag:         idToken(t),
		MeterStart:    integer(t, meterStart),
		ReservationId: &reservationID,
		Timestamp:     dateTime(t),
	})).get(t)
}

// StartTransaction sends every field of the .req (OCPP 1.6, section 6.45)
// and returns the idTagInfo.
func TestClient_StartTransaction(t *testing.T) {
	t.Parallel()

	fake := newCSMS()
	fake.start = &pb.StartTransactionResponse{IdTagInfo: idTagInfo(
		pbtypes.AuthorizationStatus_AUTHORIZATION_STATUS_CONCURRENT_TX,
	)}

	info := ok(dial(t, fake).StartTransaction(
		t.Context(), station, startRequest(t),
	)).get(t)
	if info.Status() != types.AuthorizationStatusConcurrentTx {
		t.Errorf("status = %s, want ConcurrentTx", info.Status())
	}

	fake.wantRequest(t, new(pb.StartTransactionRequest), `{
		"stationId":"CP001","connectorId":1,"idTag":"04A2B3C4",
		"meterStart":1000,"reservationId":7,
		"timestamp":"2026-12-21T13:00:00Z"}`)
}

// stopRequest is a StopTransaction.req (OCPP 1.6, section 6.49) with an
// optional idTag, reason Local and one meter value.
func stopRequest(t *testing.T, tag *types.IdToken) stoptransaction.Req {
	t.Helper()

	measurand := types.MeasurandEnergyActiveImportRegister
	sampled := ok(types.NewSampledValue(types.SampledValueFields{
		Value:     "1500",
		Context:   nil,
		Format:    nil,
		Measurand: &measurand,
		Phase:     nil,
		Location:  nil,
		Unit:      nil,
	})).get(t)
	meter := ok(types.NewMeterValue(types.MeterValueFields{
		Timestamp:    dateTime(t),
		SampledValue: []types.SampledValue{sampled},
	})).get(t)
	reason := types.ReasonLocal

	return ok(stoptransaction.NewReq(stoptransaction.ReqFields{
		IdTag:           tag,
		MeterStop:       integer(t, meterStop),
		Timestamp:       dateTime(t),
		TransactionId:   integer(t, transaction),
		Reason:          &reason,
		TransactionData: []types.MeterValue{meter},
	})).get(t)
}

// StopTransaction sends the .req with its transaction data, and returns
// the idTagInfo (OCPP 1.6, sections 6.49 and 6.50).
func TestClient_StopTransaction(t *testing.T) {
	t.Parallel()

	fake := newCSMS()
	fake.stop = &pb.StopTransactionResponse{IdTagInfo: idTagInfo(
		pbtypes.AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED,
	)}

	tag := idToken(t)

	info := ok(dial(t, fake).StopTransaction(
		t.Context(), station, stopRequest(t, &tag),
	)).get(t)
	if info.Status() != types.AuthorizationStatusAccepted {
		t.Errorf("status = %s, want Accepted", info.Status())
	}

	fake.wantRequest(t, new(pb.StopTransactionRequest), `{
		"stationId":"CP001","idTag":"04A2B3C4","meterStop":1500,
		"timestamp":"2026-12-21T13:00:00Z","transactionId":42,
		"reason":"REASON_LOCAL","transactionData":[{
		"timestamp":"2026-12-21T13:00:00Z","sampledValue":[{"value":"1500",
		"measurand":"MEASURAND_ENERGY_ACTIVE_IMPORT_REGISTER"}]}]}`)
}

// With no idTag there is nothing to decide: no call, ErrNoIdTag.
func TestClient_StopTransaction_noIdTag(t *testing.T) {
	t.Parallel()

	fake := newCSMS()

	_, err := dial(t, fake).StopTransaction(
		t.Context(), station, stopRequest(t, nil),
	)
	if !errors.Is(err, decider.ErrNoIdTag) {
		t.Errorf("err = %v, want ErrNoIdTag", err)
	}

	if fake.last != nil {
		t.Error("the CSMS was called")
	}
}

// transferRequest is a DataTransfer.req with every field.
func transferRequest(t *testing.T) datatransfer.Req {
	t.Helper()

	data := `{"a":[1,2]}`
	messageID := ok(types.NewCiString50Type("price")).get(t)

	return datatransfer.NewReq(datatransfer.ReqFields{
		VendorId:  ok(types.NewCiString255Type("com.example")).get(t),
		MessageId: &messageID,
		Data:      &data,
	})
}

// DataTransfer passes vendorId, messageId and data through untouched, both
// ways (OCPP 1.6, sections 6.15 and 6.16).
func TestClient_DataTransfer(t *testing.T) {
	t.Parallel()

	answerData := `{"price":"0.25"}`
	fake := newCSMS()
	fake.transfer = &pb.DataTransferResponse{
		Status: transferred,
		Data:   &answerData,
	}

	conf := ok(dial(t, fake).DataTransfer(
		t.Context(), station, transferRequest(t),
	)).get(t)
	if conf.Status() != types.DataTransferStatusAccepted ||
		conf.Data() == nil || *conf.Data() != answerData {
		t.Errorf("conf = %v %v", conf.Status(), conf.Data())
	}

	fake.wantRequest(t, new(pb.DataTransferRequest), `{
		"stationId":"CP001","vendorId":"com.example","messageId":"price",
		"data":"{\"a\":[1,2]}"}`)
}

// SignCertificate passes the csr through untouched and brings the status
// back (OCPP 1.6 Security Whitepaper, sections 5.17 and 5.18). A status that
// is no spec value is no answer.
func TestClient_SignCertificate(t *testing.T) {
	t.Parallel()

	const (
		accepted = pb.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_ACCEPTED
		rejected = pb.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_REJECTED
		none     = pb.GenericStatusEnumType_GENERIC_STATUS_ENUM_TYPE_UNSPECIFIED
	)

	request := ok(signcertificate.NewReq(
		signcertificate.ReqFields{Csr: "CSR"},
	)).get(t)

	for given, want := range map[pb.GenericStatusEnumType]struct {
		err    error
		status types.GenericStatusEnumType
	}{
		accepted: {nil, types.GenericStatusEnumTypeAccepted},
		rejected: {nil, types.GenericStatusEnumTypeRejected},
		none:     {decider.ErrInvalidAnswer, ""},
	} {
		fake := newCSMS()
		fake.sign = &pb.SignCertificateResponse{Status: given}

		conf, err := dial(t, fake).SignCertificate(
			t.Context(), station, request,
		)
		if !errors.Is(err, want.err) || conf.Status() != want.status {
			t.Errorf("%s: %s, %v; want %s, %v",
				given, conf.Status(), err, want.status, want.err)
		}

		fake.wantRequest(t, new(pb.SignCertificateRequest),
			`{"stationId":"CP001","csr":"CSR"}`)
	}
}

// operations calls each operation of the Client, and returns its error.
func operations(t *testing.T) map[string]func(*decider.Client) error {
	t.Helper()

	boot, start, transfer := bootRequest(t), startRequest(t), transferRequest(t)
	tag := idToken(t)
	stop := stopRequest(t, &tag)
	auth := authorize.NewReq(authorize.ReqFields{IdTag: tag})
	sign := ok(signcertificate.NewReq(
		signcertificate.ReqFields{Csr: "CSR"},
	)).get(t)
	ctx := t.Context()

	return map[string]func(*decider.Client) error{
		"BootNotification": func(client *decider.Client) error {
			return ok(client.BootNotification(ctx, station, boot)).err
		},
		"Authorize": func(client *decider.Client) error {
			return ok(client.Authorize(ctx, station, auth)).err
		},
		"StartTransaction": func(client *decider.Client) error {
			return ok(client.StartTransaction(ctx, station, start)).err
		},
		"StopTransaction": func(client *decider.Client) error {
			return ok(client.StopTransaction(ctx, station, stop)).err
		},
		"DataTransfer": func(client *decider.Client) error {
			return ok(client.DataTransfer(ctx, station, transfer)).err
		},
		"SignCertificate": func(client *decider.Client) error {
			return ok(client.SignCertificate(ctx, station, sign)).err
		},
	}
}

// A failed call gives no answer, and is not an invalid answer. An answer
// without its required field is an invalid one. Each operation reports both: a
// lost error would send an empty answer to the Charge Point.
func TestClient_noAnswer(t *testing.T) {
	t.Parallel()

	empty := newCSMS()
	empty.boot = new(pb.BootNotificationResponse)
	empty.auth = new(pb.AuthorizeResponse)
	empty.start = new(pb.StartTransactionResponse)
	empty.stop = new(pb.StopTransactionResponse)
	empty.transfer = new(pb.DataTransferResponse)
	empty.sign = new(pb.SignCertificateResponse)

	failing, silent := dial(t, unimplemented{}), dial(t, empty)

	for name, ask := range operations(t) {
		err := ask(failing)
		if status.Code(err) != codes.Unimplemented ||
			errors.Is(err, decider.ErrInvalidAnswer) {
			t.Errorf("%s: err = %v, want Unimplemented", name, err)
		}

		err = ask(silent)
		if !errors.Is(err, decider.ErrInvalidAnswer) {
			t.Errorf("%s: err = %v, want ErrInvalidAnswer", name, err)
		}
	}
}
