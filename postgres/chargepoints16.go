package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/events"
	"github.com/evcorehq/ocpp16/store"
	"github.com/evcorehq/ocpp16messages/bootnotification"
	"github.com/evcorehq/ocpp16messages/metervalues"
	"github.com/evcorehq/ocpp16messages/statusnotification"
	types "github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/ocppcore/engine"
)

// Store16 is the store port of the OCPP 1.6 engine: the Charge Points on
// the tables station_state, connector_status and connector_meter_value, and
// the transactions on the tables transaction and transaction_meter_value.
// Build it with [NewStore16]. It is safe for concurrent use.
//
// It keeps each message as the Charge Point reported it, and builds an
// aggregate again from its messages. PostgreSQL keeps the time of receipt
// to the microsecond. It saves the events of a change with the change, in the
// table event, where [EventLog] reads them.
type Store16 struct {
	scope
}

var (
	_ store.ChargePoints = (*Store16)(nil)
	_ store.Transactions = (*Store16)(nil)
)

// NewStore16 returns the store of the OCPP 1.6 engine on database
// for the operator with the id.
func NewStore16(database *sql.DB, operatorID string) *Store16 {
	return &Store16{scope{database: database, operatorID: operatorID}}
}

// ChargePoint implements [github.com/evcorehq/ocpp16/store.ChargePoints].
func (s *Store16) ChargePoint(
	ctx context.Context,
	identity chargepoint.Identity,
) (chargepoint.ChargePoint, error) {
	if strings.Contains(string(identity), nul) {
		return chargepoint.ChargePoint{}, unknownChargePoint(identity)
	}

	queries := s.queries()

	row, err := queries.GetStationState(ctx, gen.GetStationStateParams{
		OperatorID:  queries.operatorID,
		Identity:    string(identity),
		Subprotocol: engine.OCPP16,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return chargepoint.ChargePoint{}, unknownChargePoint(identity)
	}

	if err != nil {
		return chargepoint.ChargePoint{}, fmt.Errorf(
			"postgres: get station state: %w", err,
		)
	}

	loaded, err := bootedChargePoint(row)
	if err != nil {
		return chargepoint.ChargePoint{}, err
	}

	loaded, err = withStatuses(ctx, queries, loaded)
	if err != nil {
		return chargepoint.ChargePoint{}, err
	}

	return withMeterValues(ctx, queries, loaded)
}

func unknownChargePoint(identity chargepoint.Identity) error {
	return fmt.Errorf(
		"postgres: charge point %q: %w", identity, store.ErrNotFound,
	)
}

// SaveChargePoint implements [github.com/evcorehq/ocpp16/store.ChargePoints].
func (s *Store16) SaveChargePoint(
	ctx context.Context,
	chargePoint chargepoint.ChargePoint,
	saved ...events.Record,
) error {
	state, err := toStationState(s.operatorID, chargePoint)
	if err != nil {
		return err
	}

	added, err := storedEvents(saved, encodeEvent16)
	if err != nil {
		return err
	}

	return s.inSession(ctx, func(queries scopedQueries) error {
		err := queries.PutStationState(ctx, state)
		if err != nil {
			return fmt.Errorf("postgres: put station state: %w", err)
		}

		err = putConnectors(ctx, queries, chargePoint)
		if err != nil {
			return err
		}

		return addEvents(ctx, queries, added)
	})
}

// putConnectors stores the state of each connector of chargePoint.
func putConnectors(
	ctx context.Context,
	queries scopedQueries,
	chargePoint chargepoint.ChargePoint,
) error {
	for _, connectorId := range chargePoint.Connectors() {
		err := putStatus(ctx, queries, chargePoint, connectorId)
		if err != nil {
			return err
		}

		err = putMeterValue(ctx, queries, chargePoint, connectorId)
		if err != nil {
			return err
		}
	}

	return nil
}

// toStationState returns the row of the boot of chargePoint.
func toStationState(
	operatorID string,
	chargePoint chargepoint.ChargePoint,
) (gen.PutStationStateParams, error) {
	boot := json.RawMessage(noMessage)

	if request, booted := chargePoint.LastBoot(); booted {
		encoded, err := encode16(request)
		if err != nil {
			return gen.PutStationStateParams{}, err
		}

		boot = encoded
	}

	triggered, err := json.Marshal(
		append([]chargepoint.Instruction{}, chargePoint.Triggered()...),
	)
	if err != nil {
		return gen.PutStationStateParams{}, fmt.Errorf(
			"postgres: encode triggers: %w", err,
		)
	}

	return gen.PutStationStateParams{
		OperatorID:         operatorID,
		Identity:           string(chargePoint.Identity()),
		Subprotocol:        engine.OCPP16,
		RegistrationStatus: string(chargePoint.RegistrationStatus()),
		BootRequest:        boot,
		Triggered:          triggered,
	}, nil
}

// putStatus stores the last status report of the connector, if any.
func putStatus(
	ctx context.Context,
	queries scopedQueries,
	chargePoint chargepoint.ChargePoint,
	connectorId types.Integer,
) error {
	report, reported := chargePoint.Status(connectorId)
	if !reported {
		return nil
	}

	request, err := encode16(report.Request)
	if err != nil {
		return err
	}

	err = queries.PutConnectorStatus(ctx, gen.PutConnectorStatusParams{
		OperatorID:  queries.operatorID,
		Identity:    string(chargePoint.Identity()),
		Subprotocol: engine.OCPP16,
		EvseID:      noEvse,
		ConnectorID: connectorId.Value(),
		Request:     request,
		ReceivedAt:  report.ReceivedAt,
	})
	if err != nil {
		return fmt.Errorf("postgres: put connector status: %w", err)
	}

	return nil
}

// putMeterValue stores the newest meter value of the connector outside a
// transaction, if any.
func putMeterValue(
	ctx context.Context,
	queries scopedQueries,
	chargePoint chargepoint.ChargePoint,
	connectorId types.Integer,
) error {
	value, reported := chargePoint.LastMeterValue(connectorId)
	if !reported {
		return nil
	}

	request, err := encodeMeterValue16(connectorId, nil, value)
	if err != nil {
		return err
	}

	err = queries.PutConnectorMeterValue(ctx, gen.PutConnectorMeterValueParams{
		OperatorID:  queries.operatorID,
		Identity:    string(chargePoint.Identity()),
		Subprotocol: engine.OCPP16,
		EvseID:      noEvse,
		ConnectorID: connectorId.Value(),
		Request:     request,
	})
	if err != nil {
		return fmt.Errorf("postgres: put connector meter value: %w", err)
	}

	return nil
}

// bootedChargePoint returns the Charge Point of row with its last boot, and
// without its connectors.
func bootedChargePoint(
	row gen.GetStationStateRow,
) (chargepoint.ChargePoint, error) {
	chargePoint := chargepoint.New(chargepoint.Identity(row.Identity))
	if string(row.BootRequest) == noMessage {
		// A trigger can go out before the first BootNotification.
		return withTriggers(chargePoint, row.Triggered)
	}

	request, err := decode16[bootnotification.Req](row.BootRequest)
	if err != nil {
		return chargepoint.ChargePoint{}, err
	}

	// The aggregate keeps only the status of the response.
	response, err := bootnotification.NewConf(bootnotification.ConfFields{
		CurrentTime: types.DateTime{},
		Interval:    types.Integer{},
		Status:      types.RegistrationStatus(row.RegistrationStatus),
	})
	if err != nil {
		return chargepoint.ChargePoint{}, fmt.Errorf(
			"postgres: registration status: %w", err,
		)
	}

	chargePoint, _, err = chargePoint.Boot(request, response)
	if err != nil {
		return chargepoint.ChargePoint{}, fmt.Errorf(
			"postgres: registration status: %w", err,
		)
	}

	return withTriggers(chargePoint, row.Triggered)
}

// withTriggers returns chargePoint with the messages that the Central System
// asked it for.
func withTriggers(
	chargePoint chargepoint.ChargePoint,
	stored json.RawMessage,
) (chargepoint.ChargePoint, error) {
	triggered, err := decodeTriggers[chargepoint.Instruction](stored)
	if err != nil {
		return chargepoint.ChargePoint{}, err
	}

	for _, instruction := range triggered {
		chargePoint = chargePoint.Trigger(instruction)
	}

	return chargePoint, nil
}

// withStatuses returns chargePoint with its stored status reports.
func withStatuses(
	ctx context.Context,
	queries scopedQueries,
	chargePoint chargepoint.ChargePoint,
) (chargepoint.ChargePoint, error) {
	rows, err := queries.ListConnectorStatuses(
		ctx, gen.ListConnectorStatusesParams{
			OperatorID:  queries.operatorID,
			Identity:    string(chargePoint.Identity()),
			Subprotocol: engine.OCPP16,
		},
	)
	if err != nil {
		return chargepoint.ChargePoint{}, fmt.Errorf(
			"postgres: list connector statuses: %w", err,
		)
	}

	for _, row := range rows {
		request, err := decode16[statusnotification.Req](row.Request)
		if err != nil {
			return chargepoint.ChargePoint{}, err
		}

		chargePoint, _ = chargePoint.ReportStatus(request, row.ReceivedAt)
	}

	return chargePoint, nil
}

// withMeterValues returns chargePoint with its stored meter values.
func withMeterValues(
	ctx context.Context,
	queries scopedQueries,
	chargePoint chargepoint.ChargePoint,
) (chargepoint.ChargePoint, error) {
	rows, err := queries.ListConnectorMeterValues(
		ctx, gen.ListConnectorMeterValuesParams{
			OperatorID:  queries.operatorID,
			Identity:    string(chargePoint.Identity()),
			Subprotocol: engine.OCPP16,
		},
	)
	if err != nil {
		return chargepoint.ChargePoint{}, fmt.Errorf(
			"postgres: list connector meter values: %w", err,
		)
	}

	requests, err := decodeAll16[metervalues.Req](rows)
	if err != nil {
		return chargepoint.ChargePoint{}, err
	}

	for _, request := range requests {
		chargePoint, _ = chargePoint.RecordMeterValues(request)
	}

	return chargePoint, nil
}
