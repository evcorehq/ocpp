package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocpp16/session"
	pb "github.com/evcorehq/ocppapi/ocpp16/events"
	"github.com/evcorehq/ocppapi/ocpp16/types"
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

	// signedData is the ValueFormat of a signed reading (OCPP 1.6 section
	// 7.42). It can hold the identity of the driver and of the meter.
	signedData = "SignedData"
)

// newPseudonym returns a random name for a deleted station. It is in lower
// case, as an identity_key.
func newPseudonym() string {
	return pseudonymPrefix + strings.ToLower(rand.Text())
}

// anonymizer takes the personal data out of the history of one station. An
// idTag gets the same pseudonym in every row, so the transactions of one
// driver still belong together. The pseudonyms are random, and nothing keeps
// their list.
type anonymizer struct {
	queries *gen.Queries
	station string
	idTags  map[string]string
}

// anonymize takes the personal data out of the history that carries the
// pseudonym. It knows the messages of OCPP 1.6, the only version with a
// history so far.
func anonymize(
	ctx context.Context,
	queries *gen.Queries,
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
	requests, err := a.queries.ListBootRequests(ctx, a.station)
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
			Request: request, IdentityKey: a.station,
		})
		if err != nil {
			return fmt.Errorf("set boot: %w", err)
		}
	}

	return nil
}

func (a anonymizer) statuses(ctx context.Context) error {
	rows, err := a.queries.ListStatusRequests(ctx, a.station)
	if err != nil {
		return fmt.Errorf("list statuses: %w", err)
	}

	for _, row := range rows {
		request, err := a.message(row.Request)
		if err != nil {
			return err
		}

		err = a.queries.SetStatusRequest(ctx, gen.SetStatusRequestParams{
			Request: request, IdentityKey: a.station,
			Subprotocol: row.Subprotocol, ConnectorID: row.ConnectorID,
		})
		if err != nil {
			return fmt.Errorf("set status: %w", err)
		}
	}

	return nil
}

func (a anonymizer) connectorValues(ctx context.Context) error {
	rows, err := a.queries.ListSignedConnectorMeterValues(ctx, a.station)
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
				Request: request, IdentityKey: a.station,
				Subprotocol: row.Subprotocol, ConnectorID: row.ConnectorID,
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
			StopRequest: row.StopRequest, IdentityKey: a.station,
			Subprotocol: row.Subprotocol, TransactionID: row.TransactionID,
		},
	)
	if err != nil {
		return fmt.Errorf("set transaction: %w", err)
	}

	return nil
}

func (a anonymizer) transactionValues(ctx context.Context) error {
	rows, err := a.queries.ListSignedTransactionMeterValues(ctx, a.station)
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
				Request: request, IdentityKey: a.station,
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

// eventPayload is one item of the query SetEventPayloads.
type eventPayload struct {
	Payload []byte `json:"payload"`
	Id      int64  `json:"id"`
}

func (a anonymizer) events(ctx context.Context) error {
	next := gen.ListStationEventsParams{
		IdentityKey: a.station, Subprotocol: session.Subprotocol,
		AfterID: oldestEvent, MaxCount: anonymizeBatch,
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
		payload, err := a.event(row.Payload)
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

// idTag returns the pseudonym of an idTag. It ignores the case, as a
// CiString does.
func (a anonymizer) idTag(idTag string) string {
	key := strings.ToLower(idTag)

	pseudonym, known := a.idTags[key]
	if !known {
		pseudonym = rand.Text()[:idTagLength]
		a.idTags[key] = pseudonym
	}

	return pseudonym
}

// message returns the JSON form of an OCPP 1.6 message without its personal
// data.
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
	case "idTag", "parentIdTag":
		message[name] = a.idTag(fmt.Sprint(field))
	case "chargeBoxSerialNumber", "chargePointSerialNumber", "iccid", "imsi",
		"meterSerialNumber", "info", "vendorErrorCode":
		delete(message, name)
	default:
		a.clean(field)
	}
}

// event returns the stored form of an event without its personal data.
func (a anonymizer) event(payload []byte) ([]byte, error) {
	event := new(pb.Event)

	err := proto.Unmarshal(payload, event)
	if err != nil {
		return nil, fmt.Errorf("decode event: %w", err)
	}

	a.cleanProto(event.ProtoReflect())
	event.StationId = a.station

	changed, err := proto.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("encode event: %w", err)
	}

	return changed, nil
}

// cleanProto takes the personal data out of an event. A text stays only when
// this list names it, so a new field of the Events API is safe by default.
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
	case "id_tag", "parent_id_tag":
		message.Set(field, protoreflect.ValueOfString(a.idTag(text)))
	case "subprotocol", "charge_point_model", "charge_point_vendor",
		"firmware_version", "meter_type", "vendor_id", "message_id", "type":
	case "value":
		if isSigned(message) {
			message.Clear(field)
		}
	default:
		message.Clear(field)
	}
}

// isSigned reports whether a SampledValue is a signed reading.
func isSigned(sample protoreflect.Message) bool {
	value, ok := sample.Interface().(*types.SampledValue)

	return !ok ||
		value.GetFormat() == types.ValueFormat_VALUE_FORMAT_SIGNED_DATA
}
