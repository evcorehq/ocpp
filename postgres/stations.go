package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/evcorehq/ocpp/postgres/gen"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppsecurity"
)

// wrapStation is the format of an error about one station.
const wrapStation = "postgres: %q: %w"

// noHash is the stored hash of a station without a password.
const noHash = ""

// Stations is the [registry.Store] on the table station. Build it with
// [NewStations]. It is safe for concurrent use.
type Stations struct {
	scope
}

var _ registry.Store = (*Stations)(nil)

// errSecurityProfile reports a security profile that the spec does not
// have: the profiles run from 0 to 3.
var errSecurityProfile = errors.New("security profile out of range")

// NewStations returns the station registry on database
// for the operator with the id.
func NewStations(database *sql.DB, operatorID string) *Stations {
	return &Stations{scope{database: database, operatorID: operatorID}}
}

// Station implements [registry.Store].
func (s *Stations) Station(
	ctx context.Context,
	identity string,
) (registry.Station, error) {
	if strings.Contains(identity, nul) {
		return registry.Station{}, unknownStation(identity)
	}

	row, err := s.queries().GetStation(ctx, gen.GetStationParams{
		OperatorID: s.operatorID,
		Identity:   identity,
	})
	if err != nil {
		return registry.Station{}, stationError(identity, err)
	}

	return decodeStation(row)
}

// Stations implements [registry.Store].
func (s *Stations) Stations(
	ctx context.Context,
	after string,
	limit int,
) ([]registry.Station, error) {
	rows, err := s.queries().ListStations(ctx, gen.ListStationsParams{
		OperatorID: s.operatorID,
		After:      after,
		//nolint:gosec // min keeps it in range
		MaxStations: int32(min(limit, math.MaxInt32)),
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: list stations: %w", err)
	}

	stations := make([]registry.Station, len(rows))
	for index, row := range rows {
		stations[index], err = decodeStation(gen.GetStationRow(row))
		if err != nil {
			return nil, err
		}
	}

	return stations, nil
}

// Create implements [registry.Store].
func (s *Stations) Create(
	ctx context.Context,
	station registry.Station,
) error {
	row, err := encodeStation(station)
	if err != nil {
		return err
	}

	added, err := s.queries().AddStation(ctx, gen.AddStationParams{
		OperatorID:           s.operatorID,
		Identity:             row.Identity,
		Subprotocol:          row.Subprotocol,
		SecurityProfile:      row.SecurityProfile,
		AuthorizationKeyHash: row.AuthorizationKeyHash,
		KeyChanges:           row.KeyChanges,
		ProfileChanges:       row.ProfileChanges,
		SerialNumber:         row.SerialNumber,
		OrganizationName:     row.OrganizationName,
		NetworkKeys:          row.NetworkKeys,
		ActiveSlot:           row.ActiveSlot,
	})
	if err != nil {
		return fmt.Errorf("postgres: add station: %w", err)
	}

	if added == noRows {
		return fmt.Errorf(
			wrapStation, station.Identity, registry.ErrStationExists,
		)
	}

	return nil
}

// Update implements [registry.Store].
func (s *Stations) Update(
	ctx context.Context,
	identity string,
	change func(registry.Station) registry.Station,
) error {
	if strings.Contains(identity, nul) {
		return unknownStation(identity)
	}

	return s.inTransaction(ctx, func(queries scopedQueries) error {
		locked, err := queries.LockStation(ctx, gen.LockStationParams{
			OperatorID: queries.operatorID,
			Identity:   identity,
		})
		if err != nil {
			return stationError(identity, err)
		}

		station, err := decodeStation(gen.GetStationRow(locked))
		if err != nil {
			return err
		}

		return setStation(ctx, queries, identity, change(station))
	})
}

// setStation saves station in the row of identity.
func setStation(
	ctx context.Context,
	queries scopedQueries,
	identity string,
	station registry.Station,
) error {
	row, err := encodeStation(station)
	if err != nil {
		return err
	}

	err = queries.SetStation(ctx, gen.SetStationParams{
		OperatorID:           queries.operatorID,
		Subprotocol:          row.Subprotocol,
		SecurityProfile:      row.SecurityProfile,
		AuthorizationKeyHash: row.AuthorizationKeyHash,
		KeyChanges:           row.KeyChanges,
		ProfileChanges:       row.ProfileChanges,
		SerialNumber:         row.SerialNumber,
		OrganizationName:     row.OrganizationName,
		NetworkKeys:          row.NetworkKeys,
		ActiveSlot:           row.ActiveSlot,
		Identity:             identity,
	})
	if err != nil {
		return fmt.Errorf("postgres: set station: %w", err)
	}

	return nil
}

// Delete implements [registry.Store]. It is a soft delete (docs/adr/0033):
// the history of the station stays, under a random pseudonym and without its
// personal data. The connection, the session and the password go. Nothing
// links the pseudonym to the identity, so this cannot be undone.
func (s *Stations) Delete(ctx context.Context, identity string) error {
	if strings.Contains(identity, nul) {
		return unknownStation(identity)
	}

	return s.inTransaction(ctx, func(queries scopedQueries) error {
		pseudonym := newPseudonym()

		deleted, err := queries.DeleteStation(ctx, gen.DeleteStationParams{
			OperatorID: queries.operatorID,
			Pseudonym:  pseudonym, Identity: identity,
		})
		if err != nil {
			return fmt.Errorf("postgres: delete station: %w", err)
		}

		if deleted == noRows {
			return unknownStation(identity)
		}

		err = moveStationData(ctx, queries, identity, pseudonym)
		if err != nil {
			return err
		}

		return anonymize(ctx, queries, pseudonym)
	})
}

// moveStationData removes what is live of a station, and gives its history the
// pseudonym.
func moveStationData(
	ctx context.Context,
	queries scopedQueries,
	identity, pseudonym string,
) error {
	// A save in progress ends first. The next statement then sees its rows.
	err := queries.LockSession(ctx, gen.LockSessionParams{
		OperatorID: queries.operatorID, Identity: identity,
	})
	if err != nil {
		return fmt.Errorf("postgres: lock session: %w", err)
	}

	err = queries.MoveStationData(ctx, gen.MoveStationDataParams{
		OperatorID: queries.operatorID,
		Identity:   identity, Pseudonym: pseudonym,
	})
	if err != nil {
		return fmt.Errorf("postgres: move station data: %w", err)
	}

	return nil
}

// holdStation keeps the station from being deleted until the transaction ends.
// It returns an error that wraps registry.ErrUnknownStation when it is gone.
func holdStation(
	ctx context.Context,
	queries scopedQueries,
	identity string,
) error {
	_, err := queries.HoldStation(ctx, gen.HoldStationParams{
		OperatorID: queries.operatorID, Identity: identity,
	})
	if err != nil {
		return stationError(identity, err)
	}

	return nil
}

// stationError returns the error of a query for one station.
func stationError(identity string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return unknownStation(identity)
	}

	return fmt.Errorf("postgres: get station: %w", err)
}

// unknownStation returns the error of an identity that the registry does not
// have. An identity with U+0000 is one: Create cannot store it.
func unknownStation(identity string) error {
	return fmt.Errorf(wrapStation, identity, registry.ErrUnknownStation)
}

// networkKey is the stored form of a registry.NetworkKey.
type networkKey struct {
	Slot    string `json:"slot"`
	KeyHash string `json:"keyHash"`
}

// keyChange is the stored form of a registry.KeyChange. KeyHash is empty for a
// slot that gets no password.
type keyChange struct {
	MessageID  string `json:"messageId"`
	Slot       string `json:"slot,omitempty"`
	ActiveSlot string `json:"activeSlot,omitempty"`
	KeyHash    string `json:"keyHash"`
	// Action is empty for a change that an older version stored.
	Action string `json:"action,omitempty"`
}

// profileChange is the stored form of a registry.ProfileChange. Action is as in
// a keyChange.
type profileChange struct {
	MessageID string `json:"messageId"`
	Action    string `json:"action,omitempty"`
	Slot      string `json:"slot,omitempty"`
	Profile   int    `json:"profile"`
}

func encodeStation(station registry.Station) (gen.GetStationRow, error) {
	if !station.SecurityProfile.IsValid() {
		return gen.GetStationRow{}, fmt.Errorf(
			"postgres: %q: %w: %d", station.Identity, errSecurityProfile,
			station.SecurityProfile,
		)
	}

	keys := make([]keyChange, len(station.KeyChanges))
	for index, change := range station.KeyChanges {
		keys[index] = keyChange{
			MessageID: change.MessageID, Slot: change.Slot,
			ActiveSlot: change.ActiveSlot, KeyHash: encodeHash(change.Key),
			Action: change.Action,
		}
	}

	profiles := make([]profileChange, len(station.ProfileChanges))
	for index, change := range station.ProfileChanges {
		profiles[index] = profileChange{
			MessageID: change.MessageID, Action: change.Action,
			Slot: change.Slot, Profile: int(change.Profile),
		}
	}

	network := make([]networkKey, len(station.NetworkKeys))
	for index, key := range station.NetworkKeys {
		network[index] = networkKey{Slot: key.Slot, KeyHash: key.Key.String()}
	}

	networkKeys, networkErr := json.Marshal(network)
	keyChanges, keyErr := json.Marshal(keys)
	profileChanges, profileErr := json.Marshal(profiles)

	err := errors.Join(networkErr, keyErr, profileErr)
	if err != nil {
		return gen.GetStationRow{}, fmt.Errorf(
			wrapStation, station.Identity, err,
		)
	}

	return gen.GetStationRow{
		Identity:    station.Identity,
		Subprotocol: station.Subprotocol,
		//nolint:gosec // a valid profile is 0 to 3
		SecurityProfile:      int16(station.SecurityProfile),
		AuthorizationKeyHash: encodeHash(station.Key),
		KeyChanges:           keyChanges,
		ProfileChanges:       profileChanges,
		SerialNumber:         station.CertificateSubject.SerialNumber,
		OrganizationName:     station.CertificateSubject.OrganizationName,
		NetworkKeys:          networkKeys,
		ActiveSlot:           station.ActiveSlot,
	}, nil
}

func decodeStation(row gen.GetStationRow) (registry.Station, error) {
	station := registry.New(row.Identity)
	station.Subprotocol = row.Subprotocol
	station.ActiveSlot = row.ActiveSlot
	station.SecurityProfile = ocppsecurity.Profile(row.SecurityProfile)
	station.CertificateSubject = ocppsecurity.StationSubject{
		SerialNumber:     row.SerialNumber,
		OrganizationName: row.OrganizationName,
	}

	var (
		hashErr    error
		networkErr error
		keyErr     error
		profileErr error
	)

	station.Key, hashErr = decodeHash(row.AuthorizationKeyHash)
	station.NetworkKeys, networkErr = decodeNetworkKeys(row.NetworkKeys)
	station.KeyChanges, keyErr = decodeKeyChanges(row.KeyChanges)
	station.ProfileChanges, profileErr = decodeProfileChanges(
		row.ProfileChanges,
	)

	err := errors.Join(hashErr, networkErr, keyErr, profileErr)
	if err != nil {
		return registry.Station{}, fmt.Errorf(wrapStation, row.Identity, err)
	}

	return station, nil
}

// encodeHash returns the stored form of hash. The zero hash means that there is
// no password.
func encodeHash(hash ocppsecurity.KeyHash) string {
	if hash == (ocppsecurity.KeyHash{}) {
		return noHash
	}

	return hash.String()
}

func decodeHash(text string) (ocppsecurity.KeyHash, error) {
	if text == noHash {
		return ocppsecurity.KeyHash{}, nil
	}

	//nolint:wrapcheck // decodeStation names the station.
	return ocppsecurity.ParseKeyHash(text)
}

func decodeNetworkKeys(text json.RawMessage) ([]registry.NetworkKey, error) {
	var stored []networkKey

	err := json.Unmarshal(text, &stored)
	if err != nil {
		return nil, fmt.Errorf("network keys: %w", err)
	}

	keys := make([]registry.NetworkKey, len(stored))
	for index, key := range stored {
		hash, err := ocppsecurity.ParseKeyHash(key.KeyHash)
		if err != nil {
			return nil, fmt.Errorf("network keys: %w", err)
		}

		keys[index] = registry.NetworkKey{Slot: key.Slot, Key: hash}
	}

	return keys, nil
}

func decodeKeyChanges(text json.RawMessage) ([]registry.KeyChange, error) {
	var stored []keyChange

	err := json.Unmarshal(text, &stored)
	if err != nil {
		return nil, fmt.Errorf("key changes: %w", err)
	}

	changes := make([]registry.KeyChange, len(stored))
	for index, change := range stored {
		hash, err := decodeHash(change.KeyHash)
		if err != nil {
			return nil, fmt.Errorf("key changes: %w", err)
		}

		changes[index] = registry.KeyChange{
			MessageID: change.MessageID, Slot: change.Slot,
			ActiveSlot: change.ActiveSlot, Key: hash,
			Action: change.Action,
		}
	}

	return changes, nil
}

func decodeProfileChanges(
	text json.RawMessage,
) ([]registry.ProfileChange, error) {
	var stored []profileChange

	err := json.Unmarshal(text, &stored)
	if err != nil {
		return nil, fmt.Errorf("profile changes: %w", err)
	}

	changes := make([]registry.ProfileChange, len(stored))
	for index, change := range stored {
		changes[index] = registry.ProfileChange{
			MessageID: change.MessageID,
			Action:    change.Action,
			Slot:      change.Slot,
			Profile:   ocppsecurity.Profile(change.Profile),
		}
	}

	return changes, nil
}
