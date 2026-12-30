package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocppapi/ocpp16/types"
	types201 "github.com/evcorehq/ocppapi/ocpp201/types"
	types21 "github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	// pseudonymPrefix starts the pseudonym of a deleted station.
	pseudonymPrefix = "deleted-"

	// idTagLength is the length of the pseudonym of an idTag, a CiString20
	// (OCPP 1.6 section 7.2).
	idTagLength = 20

	// anonymizeBatch is how many rows anonymize reads at once.
	anonymizeBatch = 500

	// beforeFirstSeqNo is lower than each seqNo. OCPP 2.0.1 gives the integer
	// seqNo no lower limit.
	beforeFirstSeqNo = math.MinInt32 - 1

	// signedData is the ValueFormat of a signed reading (OCPP 1.6 section
	// 7.42). It can hold the identity of the driver and of the meter.
	signedData = "SignedData"

	// addressType is the message of the Events API that holds the name and
	// the address of a driver or a company.
	addressType = "AddressType"
)

// newPseudonym returns a random name for a deleted station. It is in lower
// case, as an identity_key.
func newPseudonym() string {
	return pseudonymPrefix + strings.ToLower(rand.Text())
}

// anonymizer takes the personal data out of the history of one station. An
// idTag, or an idToken of OCPP 2.0.1 and 2.1, gets the same pseudonym in every
// row, so the transactions of one driver still belong together. The
// pseudonyms are random, and nothing keeps their list.
type anonymizer struct {
	queries scopedQueries
	station string
	idTags  map[string]string
}

// anonymize takes the personal data out of the history that carries the
// pseudonym. It knows the messages of OCPP 1.6, 2.0.1 and 2.1.
func anonymize(
	ctx context.Context,
	queries scopedQueries,
	pseudonym string,
) error {
	work := anonymizer{
		queries: queries, station: pseudonym, idTags: map[string]string{},
	}

	for _, step := range []func(context.Context) error{
		work.boot, work.statuses, work.connectorValues,
		work.transactions, work.transactionValues, work.events,
	} {
		err := step(ctx)
		if err != nil {
			return fmt.Errorf("postgres: anonymize station: %w", err)
		}
	}

	return nil
}

func (a anonymizer) boot(ctx context.Context) error {
	requests, err := a.queries.ListBootRequests(
		ctx, gen.ListBootRequestsParams{
			OperatorID:  a.queries.operatorID,
			IdentityKey: a.station,
		},
	)
	if err != nil {
		return fmt.Errorf("list boots: %w", err)
	}

	// The table has one row for each station.
	for _, request := range requests {
		request, err = a.message(request)
		if err != nil {
			return err
		}

		err = a.queries.SetBootRequest(ctx, gen.SetBootRequestParams{
			OperatorID: a.queries.operatorID,
			Request:    request, IdentityKey: a.station,
		})
		if err != nil {
			return fmt.Errorf("set boot: %w", err)
		}
	}

	return nil
}

func (a anonymizer) statuses(ctx context.Context) error {
	rows, err := a.queries.ListStatusRequests(
		ctx, gen.ListStatusRequestsParams{
			OperatorID:  a.queries.operatorID,
			IdentityKey: a.station,
		},
	)
	if err != nil {
		return fmt.Errorf("list statuses: %w", err)
	}

	for _, row := range rows {
		request, err := a.message(row.Request)
		if err != nil {
			return err
		}

		err = a.queries.SetStatusRequest(ctx, gen.SetStatusRequestParams{
			OperatorID: a.queries.operatorID,
			Request:    request, IdentityKey: a.station,
			Subprotocol: row.Subprotocol, EvseID: row.EvseID,
			ConnectorID: row.ConnectorID,
		})
		if err != nil {
			return fmt.Errorf("set status: %w", err)
		}
	}

	return nil
}

func (a anonymizer) connectorValues(ctx context.Context) error {
	rows, err := a.queries.ListSignedConnectorMeterValues(
		ctx, gen.ListSignedConnectorMeterValuesParams{
			OperatorID:  a.queries.operatorID,
			IdentityKey: a.station,
		},
	)
	if err != nil {
		return fmt.Errorf("list connector meter values: %w", err)
	}

	for _, row := range rows {
		request, err := a.message(row.Request)
		if err != nil {
			return err
		}

		err = a.queries.SetConnectorMeterValue(
			ctx, gen.SetConnectorMeterValueParams{
				OperatorID: a.queries.operatorID,
				Request:    request, IdentityKey: a.station,
				Subprotocol: row.Subprotocol, EvseID: row.EvseID,
				ConnectorID: row.ConnectorID,
			},
		)
		if err != nil {
			return fmt.Errorf("set connector meter value: %w", err)
		}
	}

	return nil
}

func (a anonymizer) transactions(ctx context.Context) error {
	next := gen.ListTransactionMessagesParams{
		OperatorID:  a.queries.operatorID,
		IdentityKey: a.station, AfterSubprotocol: "", AfterID: "",
		MaxCount: anonymizeBatch,
	}

	for {
		rows, err := a.queries.ListTransactionMessages(ctx, next)
		if err != nil {
			return fmt.Errorf("list transactions: %w", err)
		}

		if len(rows) == noRows {
			return nil
		}

		err = a.transactionBatch(ctx, rows, &next)
		if err != nil {
			return err
		}
	}
}

// transactionBatch makes the rows anonymous, and sets next to go on after
// them.
func (a anonymizer) transactionBatch(
	ctx context.Context,
	rows []gen.ListTransactionMessagesRow,
	next *gen.ListTransactionMessagesParams,
) error {
	for _, row := range rows {
		err := a.transaction(ctx, row)
		if err != nil {
			return err
		}

		err = a.transactionEvents(ctx, row.Position)
		if err != nil {
			return err
		}

		next.AfterSubprotocol = row.Subprotocol
		next.AfterID = row.TransactionID
	}

	return nil
}

func (a anonymizer) transaction(
	ctx context.Context,
	row gen.ListTransactionMessagesRow,
) error {
	for _, message := range []*json.RawMessage{
		&row.StartRequest, &row.StartResponse, &row.StopRequest,
	} {
		changed, err := a.message(*message)
		if err != nil {
			return err
		}

		*message = changed
	}

	err := a.queries.SetTransactionMessages(
		ctx, gen.SetTransactionMessagesParams{
			StartRequest: row.StartRequest, StartResponse: row.StartResponse,
			StopRequest: row.StopRequest, Position: row.Position,
		},
	)
	if err != nil {
		return fmt.Errorf("set transaction: %w", err)
	}

	return nil
}

func (a anonymizer) transactionValues(ctx context.Context) error {
	rows, err := a.queries.ListSignedTransactionMeterValues(
		ctx, gen.ListSignedTransactionMeterValuesParams{
			OperatorID:  a.queries.operatorID,
			IdentityKey: a.station,
		},
	)
	if err != nil {
		return fmt.Errorf("list transaction meter values: %w", err)
	}

	for _, row := range rows {
		request, err := a.message(row.Request)
		if err != nil {
			return err
		}

		err = a.queries.SetTransactionMeterValue(
			ctx, gen.SetTransactionMeterValueParams{
				OperatorID: a.queries.operatorID,
				Request:    request, IdentityKey: a.station,
				Subprotocol:   row.Subprotocol,
				TransactionID: row.TransactionID, Position: row.Position,
			},
		)
		if err != nil {
			return fmt.Errorf("set transaction meter value: %w", err)
		}
	}

	return nil
}

// transactionEvents cleans the Updated events of OCPP 2.0.1 and 2.1 of the
// transaction at position.
func (a anonymizer) transactionEvents(
	ctx context.Context,
	position int64,
) error {
	next := gen.ListTransactionEventsParams{
		TransactionPosition: position, AfterSeqNo: beforeFirstSeqNo,
		MaxCount: anonymizeBatch,
	}

	for {
		rows, err := a.queries.ListTransactionEvents(ctx, next)
		if err != nil {
			return fmt.Errorf("list transaction events: %w", err)
		}

		if len(rows) == noRows {
			return nil
		}

		err = a.transactionEventBatch(ctx, rows, &next)
		if err != nil {
			return err
		}
	}
}

// transactionEventBatch makes the rows anonymous, and sets next to go on
// after them.
func (a anonymizer) transactionEventBatch(
	ctx context.Context,
	rows []gen.TransactionEvent,
	next *gen.ListTransactionEventsParams,
) error {
	seqNos := make([]int32, len(rows))
	requests := make([]json.RawMessage, len(rows))

	for index, row := range rows {
		request, err := a.message(row.Request)
		if err != nil {
			return err
		}

		seqNos[index], requests[index] = row.SeqNo, request
		next.AfterSeqNo = int64(row.SeqNo)
	}

	seqNoList, seqNoErr := json.Marshal(seqNos)
	requestList, requestErr := json.Marshal(requests)

	err := errors.Join(seqNoErr, requestErr)
	if err != nil {
		return fmt.Errorf("encode transaction events: %w", err)
	}

	err = a.queries.SetTransactionEvents(ctx, gen.SetTransactionEventsParams{
		SeqNos: seqNoList, Requests: requestList,
		TransactionPosition: next.TransactionPosition,
	})
	if err != nil {
		return fmt.Errorf("set transaction events: %w", err)
	}

	return nil
}

// eventPayload is one item of the query SetEventPayloads.
type eventPayload struct {
	Payload []byte `json:"payload"`
	Id      int64  `json:"id"`
}

// events cleans the events of every OCPP version.
func (a anonymizer) events(ctx context.Context) error {
	next := gen.ListStationEventsParams{
		OperatorID:  a.queries.operatorID,
		IdentityKey: a.station,
		AfterID:     oldestEvent, MaxCount: anonymizeBatch,
	}

	for {
		rows, err := a.queries.ListStationEvents(ctx, next)
		if err != nil {
			return fmt.Errorf("list events: %w", err)
		}

		if len(rows) == noRows {
			return nil
		}

		err = a.eventBatch(ctx, rows, &next)
		if err != nil {
			return err
		}
	}
}

// eventBatch makes the rows anonymous, and sets next to go on after them.
func (a anonymizer) eventBatch(
	ctx context.Context,
	rows []gen.ListStationEventsRow,
	next *gen.ListStationEventsParams,
) error {
	changed := make([]eventPayload, len(rows))

	for index, row := range rows {
		payload, err := a.event(row.Subprotocol, row.Payload)
		if err != nil {
			return err
		}

		changed[index] = eventPayload{Id: row.EventID, Payload: payload}
		next.AfterID = row.EventID
	}

	list, err := json.Marshal(changed)
	if err != nil {
		return fmt.Errorf("encode events: %w", err)
	}

	err = a.queries.SetEventPayloads(ctx, list)
	if err != nil {
		return fmt.Errorf("set events: %w", err)
	}

	return nil
}

// idTag returns the pseudonym of an idTag or an idToken. It ignores the case,
// as a CiString and an identifierString do. An empty one names nobody, and
// stays: a token of type NoAuthorization is empty (OCPP 2.0.1 and 2.1,
// C02.FR.01).
func (a anonymizer) idTag(idTag string) string {
	if idTag == "" {
		return idTag
	}

	key := strings.ToLower(idTag)

	pseudonym, known := a.idTags[key]
	if !known {
		pseudonym = rand.Text()[:idTagLength]
		a.idTags[key] = pseudonym
	}

	return pseudonym
}

// message returns the JSON form of a message without its personal data.
func (a anonymizer) message(payload json.RawMessage) (json.RawMessage, error) {
	var value any

	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber() // A number keeps its text.

	err := decoder.Decode(&value)
	if err != nil {
		return nil, fmt.Errorf("decode message: %w", err)
	}

	a.clean(value)

	changed, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode message: %w", err)
	}

	return changed, nil
}

// clean takes the personal data out of a JSON value, in place.
func (a anonymizer) clean(value any) {
	switch value := value.(type) {
	case []any:
		for _, item := range value {
			a.clean(item)
		}
	case map[string]any:
		if value["format"] == signedData {
			value["value"] = ""
		}

		for name, field := range value {
			a.cleanField(value, name, field)
		}
	default:
		// Only a field with a name can hold personal data.
	}
}

func (a anonymizer) cleanField(message map[string]any, name string, field any) {
	switch name {
	case "idTag", "parentIdTag", "idToken", "additionalIdToken":
		a.cleanToken(message, name, field)
	case "chargeBoxSerialNumber", "chargePointSerialNumber", "iccid", "imsi",
		"meterSerialNumber", "info", "vendorErrorCode",
		// OCPP 2.0.1 and 2.1
		"serialNumber", "signedMeterValue", "customData":
		delete(message, name)
	default:
		a.clean(field)
	}
}

// cleanToken gives a token its pseudonym. In OCPP 2.0.1 and 2.1 an idToken is
// an object that holds the token under the same name.
func (a anonymizer) cleanToken(
	message map[string]any,
	name string,
	field any,
) {
	token, ok := field.(string)
	if !ok {
		a.clean(field)

		return
	}

	message[name] = a.idTag(token)
}

// event returns the stored form of an event without its personal data.
func (a anonymizer) event(subprotocol string, payload []byte) ([]byte, error) {
	event, body, err := decodeEvent(subprotocol, payload)
	if err != nil {
		return nil, fmt.Errorf("decode event: %w", err)
	}

	event.StationId = a.station
	a.cleanProto(body.ProtoReflect())

	return encodeEvent(event, body)
}

// cleanProto takes the personal data out of an event. A text stays only when
// it holds a decimal, or when cleanText names its field, so a new field of the
// Events API is safe by default.
func (a anonymizer) cleanProto(message protoreflect.Message) {
	message.Range(func(
		field protoreflect.FieldDescriptor, value protoreflect.Value,
	) bool {
		switch {
		case field.IsList() && field.Message() != nil:
			list := value.List()
			for index := range list.Len() {
				a.cleanProto(list.Get(index).Message())
			}
		case field.Message() != nil:
			a.cleanProto(value.Message())
		case isDecimal(field):
			// A number names nobody.
		case field.Kind() == protoreflect.StringKind:
			a.cleanText(message, field, value.String())
		default:
			// A number, an enum or a time names nobody.
		}

		return true
	})
}

func (a anonymizer) cleanText(
	message protoreflect.Message,
	field protoreflect.FieldDescriptor,
	text string,
) {
	switch field.Name() {
	case "id_tag", "parent_id_tag", "id_token", "additional_id_token":
		message.Set(field, protoreflect.ValueOfString(a.idTag(text)))
	case "subprotocol", "charge_point_model", "charge_point_vendor",
		"firmware_version", "meter_type", "vendor_id", "message_id", "type",
		// OCPP 2.0.1 and 2.1
		"model", "vendor_name", "transaction_id", "instance", "unit",
		"reason_code", "tech_code",
		// CallRefused, whose payload goes
		"action", "unique_id", "error_code":
	case "name":
		// The name of a Component or a Variable stays. The name in an
		// address is that of a driver or a company (OCPP 2.1).
		if message.Descriptor().Name() == addressType {
			message.Clear(field)
		}
	case "value":
		if isSigned(message) {
			message.Clear(field)
		}
	default:
		message.Clear(field)
	}
}

// isDecimal reports whether a text holds a number of the spec, such as a meter
// reading of OCPP 2.0.1 or 2.1.
func isDecimal(field protoreflect.FieldDescriptor) bool {
	options := field.Options()

	return proto.GetExtension(options, types201.E_Encoding) ==
		types201.Encoding_ENCODING_DECIMAL ||
		proto.GetExtension(options, types21.E_Encoding) ==
			types21.Encoding_ENCODING_DECIMAL
}

// isSigned reports whether a SampledValue is a signed reading.
func isSigned(sample protoreflect.Message) bool {
	value, ok := sample.Interface().(*types.SampledValue)

	return !ok ||
		value.GetFormat() == types.ValueFormat_VALUE_FORMAT_SIGNED_DATA
}
