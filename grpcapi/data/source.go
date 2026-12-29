package data

import (
	"context"
	"errors"

	pb "github.com/evcorehq/ocppapi/data"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/ocppapi/translate"
)

// ErrNotFound reports a station or a transaction that is not stored.
var ErrNotFound = errors.New("data: not found")

// Versions knows the OCPP versions of the stations. The core implements it on
// the last connection of each station.
type Versions interface {
	// LastVersion returns the OCPP version of the last connection of the
	// station, open or closed. The error wraps [ErrNotFound] when the
	// station never connected.
	LastVersion(
		ctx context.Context, stationID string,
	) (translate.Version, error)
}

// Source reads the state of the stations in one OCPP version.
type Source interface {
	// State returns what the station reported last. The error wraps
	// [ErrNotFound] when the station is not stored in this version.
	State(
		ctx context.Context, stationID string,
	) (*pb.GetStateResponse, error)
	// Transaction returns the transaction with all that the station reported
	// about it. The error wraps [ErrNotFound] when it is not stored in this
	// version.
	Transaction(
		ctx context.Context, stationID, transactionID string,
	) (*pb.Transaction, error)
	// Transactions returns the transactions of the station before the one
	// with the id before, the newest first, and no more than limit. An empty
	// before starts with the newest one. It returns none, and no error, when
	// there is none. The error may wrap [ErrNotFound] for an unknown before.
	Transactions(
		ctx context.Context, stationID, before string, limit int,
	) ([]*pb.Transaction, error)
}

// DeviceModel is the [Source] of an OCPP version that has a device model
// (OCPP 2.0.1 and 2.1, Part 1).
type DeviceModel interface {
	Source
	// Variables returns the variables of the station after the one with the
	// key after, in the order of the keys, and no more than limit. An empty
	// key starts with the first one. It returns none, and no error, when the
	// station reported none.
	Variables(
		ctx context.Context, stationID, after string, limit int,
	) ([]Variable, error)
}

// Variable is one variable of a device model.
type Variable struct {
	// Report is what the station reported about the variable.
	Report *types.ReportDataType
	// Key orders the variables of a station.
	Key string
}
