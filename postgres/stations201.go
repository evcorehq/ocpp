package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/evcorehq/ocpp/grpc201/data"
	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocpp201/chargingstation"
	"github.com/evcorehq/ocpp201/devicemodel"
	"github.com/evcorehq/ocpp201/events"
	"github.com/evcorehq/ocpp201/store"
	"github.com/evcorehq/ocpp201j"
	"github.com/evcorehq/ocpp201messages/bootnotification"
	"github.com/evcorehq/ocpp201messages/metervalues"
	"github.com/evcorehq/ocpp201messages/statusnotification"
	types "github.com/evcorehq/ocpp201types"
	"github.com/evcorehq/ocppcore/engine"
)

// Store201 is the store port of the OCPP 2.0.1 engine, and the reader of its
// Data API. It uses the tables of [Store16] (docs/adr/0027), and the tables
// transaction_event and device_variable. Build it with [NewStore201]. It is
// safe for concurrent use.
//
// It keeps each message as the Charging Station reported it, and builds an
// aggregate again from its messages. PostgreSQL keeps the time of receipt to
// the microsecond. It saves the events of a change with the change, in the
// table event, where [EventLog] reads them.
type Store201 struct {
	scope
}

var (
	_ store.Store = (*Store201)(nil)
	_ data.Reader = (*Store201)(nil)
)

// NewStore201 returns the store of the OCPP 2.0.1 engine on database
// for the operator with the id.
func NewStore201(database *sql.DB, operatorID string) *Store201 {
	return &Store201{scope{database: database, operatorID: operatorID}}
}

// ChargingStation implements [github.com/evcorehq/ocpp201/store.Store].
func (s *Store201) ChargingStation(
	ctx context.Context,
	identity ocpp201j.ChargingStationIdentity,
) (chargingstation.ChargingStation, error) {
	queries := s.queries()

	row, err := queries.GetStationState(ctx, gen.GetStationStateParams{
		OperatorID:  queries.operatorID,
		Identity:    identity.Value(),
		Subprotocol: engine.OCPP201,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return chargingstation.ChargingStation{}, fmt.Errorf(
			"postgres: charging station %q: %w", identity, store.ErrNotFound,
		)
	}

	if err != nil {
		return chargingstation.ChargingStation{}, fmt.Errorf(
			"postgres: get station state: %w", err,
		)
	}

	station, err := bootedStation201(row)
	if err != nil {
		return chargingstation.ChargingStation{}, err
	}

	return withConnectors201(ctx, queries, station)
}

// SaveChargingStation implements [github.com/evcorehq/ocpp201/store.Store].
func (s *Store201) SaveChargingStation(
	ctx context.Context,
	station chargingstation.ChargingStation,
	saved ...events.Record,
) error {
	state, err := toStationState201(s.operatorID, station)
	if err != nil {
		return err
	}

	added, err := storedEvents(saved, encodeEvent201)
	if err != nil {
		return err
	}

	return s.inSession(ctx, func(queries scopedQueries) error {
		err := queries.PutStationState(ctx, state)
		if err != nil {
			return fmt.Errorf("postgres: put station state: %w", err)
		}

		err = putConnectors201(ctx, queries, station)
		if err != nil {
			return err
		}

		return addEvents(ctx, queries, added)
	})
}

// SaveReport implements [github.com/evcorehq/ocpp201/store.Store].
func (s *Store201) SaveReport(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	reports []types.ReportDataType,
	saved ...events.Record,
) error {
	added, err := storedEvents(saved, encodeEvent201)
	if err != nil {
		return err
	}

	return s.inSession(ctx, func(queries scopedQueries) error {
		variables, err := mergedVariables201(ctx, queries, station, reports)
		if err != nil {
			return err
		}

		err = queries.PutVariables(ctx, gen.PutVariablesParams{
			OperatorID:  queries.operatorID,
			Identity:    station.Value(),
			Subprotocol: engine.OCPP201,
			Keys:        variables.keys,
			Reports:     variables.reports,
		})
		if err != nil {
			return fmt.Errorf("postgres: put variables: %w", err)
		}

		return addEvents(ctx, queries, added)
	})
}

// mergedVariables201 returns the lists of the query PutVariables for reports.
// The model keeps the last of two reports about one variable, and the
// characteristics that a report leaves out.
func mergedVariables201(
	ctx context.Context,
	queries scopedQueries,
	station ocpp201j.ChargingStationIdentity,
	reports []types.ReportDataType,
) (variableLists, error) {
	var incomplete []string

	for _, given := range reports {
		if given.VariableCharacteristics() == nil {
			incomplete = append(
				incomplete, string(devicemodel.KeyOf(given)),
			)
		}
	}

	stored, err := findVariables(
		ctx, queries, station.Value(), engine.OCPP201, incomplete,
	)
	if err != nil {
		return variableLists{}, err
	}

	kept, err := decodeVariables201(stored)
	if err != nil {
		return variableLists{}, err
	}

	var model devicemodel.Model

	return encodeVariables201(
		model.Report(kept...).Report(reports...).
			Variables("", len(reports)),
	)
}

// SaveEvents implements [github.com/evcorehq/ocpp201/store.Store].
func (s *Store201) SaveEvents(
	ctx context.Context,
	saved ...events.Record,
) error {
	added, err := storedEvents(saved, encodeEvent201)
	if err != nil {
		return err
	}

	return s.inSession(ctx, func(queries scopedQueries) error {
		return addEvents(ctx, queries, added)
	})
}

// Variables implements [github.com/evcorehq/ocpp/grpc201/data.Reader].
func (s *Store201) Variables(
	ctx context.Context,
	station ocpp201j.ChargingStationIdentity,
	after devicemodel.Key,
	limit int,
) ([]types.ReportDataType, error) {
	rows, err := s.queries().ListVariables(
		ctx, gen.ListVariablesParams{
			OperatorID:  s.operatorID,
			Identity:    station.Value(),
			Subprotocol: engine.OCPP201,
			AfterKey:    string(after),
			MaxCount:    int32(limit), //nolint:gosec // a page size
		},
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: list variables: %w", err)
	}

	return decodeVariables201(rows)
}

// toStationState201 returns the row of the boot of station.
func toStationState201(
	operatorID string,
	station chargingstation.ChargingStation,
) (gen.PutStationStateParams, error) {
	boot := json.RawMessage(noMessage)

	if request, booted := station.LastBoot(); booted {
		encoded, err := encode201(request)
		if err != nil {
			return gen.PutStationStateParams{}, err
		}

		boot = encoded
	}

	triggered, err := json.Marshal(
		append([]chargingstation.Instruction{}, station.Triggered()...),
	)
	if err != nil {
		return gen.PutStationStateParams{}, fmt.Errorf(
			"postgres: encode triggers: %w", err,
		)
	}

	return gen.PutStationStateParams{
		OperatorID:         operatorID,
		Identity:           station.Identity().Value(),
		Subprotocol:        engine.OCPP201,
		RegistrationStatus: string(station.RegistrationStatus()),
		BootRequest:        boot,
		Triggered:          triggered,
	}, nil
}

// putConnectors201 stores the last report of each connector and the meter
// values of each EVSE.
func putConnectors201(
	ctx context.Context,
	queries scopedQueries,
	station chargingstation.ChargingStation,
) error {
	for _, report := range station.Statuses() {
		err := putStatus201(ctx, queries, station.Identity(), report)
		if err != nil {
			return err
		}
	}

	for _, request := range station.MeterValues() {
		err := putMeterValues201(ctx, queries, station.Identity(), request)
		if err != nil {
			return err
		}
	}

	return nil
}

func putStatus201(
	ctx context.Context,
	queries scopedQueries,
	station ocpp201j.ChargingStationIdentity,
	report chargingstation.StatusReport,
) error {
	request, err := encode201(report.Request)
	if err != nil {
		return err
	}

	err = queries.PutConnectorStatus(ctx, gen.PutConnectorStatusParams{
		OperatorID:  queries.operatorID,
		Identity:    station.Value(),
		Subprotocol: engine.OCPP201,
		EvseID:      report.Request.EvseId().Value(),
		ConnectorID: report.Request.ConnectorId().Value(),
		Request:     request,
		ReceivedAt:  report.ReceivedAt,
	})
	if err != nil {
		return fmt.Errorf("postgres: put connector status: %w", err)
	}

	return nil
}

func putMeterValues201(
	ctx context.Context,
	queries scopedQueries,
	station ocpp201j.ChargingStationIdentity,
	request metervalues.Request,
) error {
	encoded, err := encode201(request)
	if err != nil {
		return err
	}

	err = queries.PutConnectorMeterValue(ctx, gen.PutConnectorMeterValueParams{
		OperatorID:  queries.operatorID,
		Identity:    station.Value(),
		Subprotocol: engine.OCPP201,
		EvseID:      request.EvseId().Value(),
		ConnectorID: noConnector,
		Request:     encoded,
	})
	if err != nil {
		return fmt.Errorf("postgres: put meter values: %w", err)
	}

	return nil
}

// noConnector is the connector_id of the meter values of an EVSE.
const noConnector = 0

// bootedStation201 returns the Charging Station of row with its last boot, and
// without its connectors.
func bootedStation201(
	row gen.GetStationStateRow,
) (chargingstation.ChargingStation, error) {
	identity, err := ocpp201j.NewChargingStationIdentity(row.Identity)
	if err != nil {
		return chargingstation.ChargingStation{}, fmt.Errorf(
			"postgres: station state: %w", err,
		)
	}

	station := chargingstation.New(identity)

	if string(row.BootRequest) != noMessage {
		station, err = withBoot201(station, row)
		if err != nil {
			return chargingstation.ChargingStation{}, err
		}
	}

	triggered, err := decodeTriggers[chargingstation.Instruction](row.Triggered)
	if err != nil {
		return chargingstation.ChargingStation{}, err
	}

	for _, instruction := range triggered {
		station = station.Trigger(instruction)
	}

	return station, nil
}

func withBoot201(
	station chargingstation.ChargingStation,
	row gen.GetStationStateRow,
) (chargingstation.ChargingStation, error) {
	request, err := decode201[bootnotification.Request](row.BootRequest)
	if err != nil {
		return station, err
	}

	booted, err := station.Boot(
		request, types.RegistrationStatusEnumType(row.RegistrationStatus),
	)
	if err != nil {
		return station, fmt.Errorf("postgres: station state: %w", err)
	}

	return booted, nil
}

// withConnectors201 returns station with its stored status reports and meter
// values.
func withConnectors201(
	ctx context.Context,
	queries scopedQueries,
	station chargingstation.ChargingStation,
) (chargingstation.ChargingStation, error) {
	statuses, err := queries.ListConnectorStatuses(
		ctx, gen.ListConnectorStatusesParams{
			OperatorID:  queries.operatorID,
			Identity:    station.Identity().Value(),
			Subprotocol: engine.OCPP201,
		},
	)
	if err != nil {
		return station, fmt.Errorf("postgres: list statuses: %w", err)
	}

	for _, row := range statuses {
		request, err := decode201[statusnotification.Request](row.Request)
		if err != nil {
			return station, err
		}

		station = station.ReportStatus(request, row.ReceivedAt)
	}

	values, err := queries.ListConnectorMeterValues(
		ctx, gen.ListConnectorMeterValuesParams{
			OperatorID:  queries.operatorID,
			Identity:    station.Identity().Value(),
			Subprotocol: engine.OCPP201,
		},
	)
	if err != nil {
		return station, fmt.Errorf("postgres: list meter values: %w", err)
	}

	requests, err := decodeAll201[metervalues.Request](values)
	if err != nil {
		return station, err
	}

	for _, request := range requests {
		station = station.RecordMeterValues(request)
	}

	return station, nil
}
