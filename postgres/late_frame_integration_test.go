//go:build !unit && !functional

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp/session"
	"github.com/evcorehq/ocpp16/chargepoint"
	"github.com/evcorehq/ocpp16/decider"
	"github.com/evcorehq/ocpp16messages/starttransaction"
	types "github.com/evcorehq/ocpp16types"
	"github.com/evcorehq/ocppcore"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/testkit/testdb"
)

// hungStore runs hang before it looks for a message ID: the core stops there,
// and goes on later.
type hungStore struct {
	*postgres.Sessions

	hang func()
}

func (h hungStore) Seen(
	ctx context.Context, key ocppcore.MessageKey,
) (bool, error) {
	h.hang()

	return h.Sessions.Seen(ctx, key) //nolint:wrapcheck // as the store does
}

// offline is a Sender whose station is gone.
type offline struct{}

func (offline) Send(context.Context, session.Connection, []byte) error {
	return session.ErrOffline
}

// acceptor accepts every idTag.
type acceptor struct{ decider.Decider }

func (acceptor) StartTransaction(
	context.Context, chargepoint.Identity, starttransaction.Req,
) (types.IdTagInfo, error) {
	//nolint:exhaustruct_v5 // A test needs the status alone.
	return types.NewIdTagInfo(types.IdTagInfoFields{
		Status: types.AuthorizationStatusAccepted,
	})
}

// cores are two cores on one database. The first one hangs with a frame of old
// while the second one works.
type cores struct {
	database *sql.DB
	stations *postgres.Stations
	kept     *postgres.Store16
	sessions *postgres.Sessions
	second   *session.Runner
	old      session.Connection
}

func newCores(t *testing.T) cores {
	t.Helper()

	database := testdb.Pool(t)
	test := cores{
		database: database,
		stations: postgres.NewStations(database, operator.DefaultID),
		kept:     postgres.NewStore16(database, operator.DefaultID),
		sessions: postgres.NewSessions(database, operator.DefaultID),
		second:   nil,
		old:      connection16(connectionOne),
	}
	test.second = test.runner(test.sessions)

	check(t, test.stations.Create(t.Context(), registry.New(identity)))
	check(t, test.second.Open(t.Context(), test.old))

	return test
}

func connection16(connectionID string) session.Connection {
	return session.Connection{
		StationID: identity, ConnectionID: connectionID,
		Subprotocol: engine.OCPP16,
	}
}

// runner returns the Runner of a core.
func (c cores) runner(sessions ocppcore.SessionStore) *session.Runner {
	//nolint:exhaustruct_v5 // The test uses OCPP 1.6 alone.
	rules := engine.New(engine.Config{
		Stations: c.stations, Store16: c.kept, Decider16: acceptor{},
	})

	//nolint:exhaustruct_v5 // The defaults of the rest.
	return session.New(session.Config{
		Engine: func() *engine.Engine { return rules },
		Store:  sessions, Sender: offline{},
	})
}

// lateFrame gives frame to the first core, which hangs while the second one
// does work. The first one must then change nothing.
func (c cores) lateFrame(t *testing.T, frame string, work func()) {
	t.Helper()

	first := c.runner(hungStore{Sessions: c.sessions, hang: work})

	err := first.Frame(t.Context(), c.old, []byte(frame), received(t))
	if !errors.Is(err, ocppcore.ErrNoSession) {
		t.Errorf("Frame: %v, want ErrNoSession", err)
	}
}

// Nothing of a station that was removed comes back with a frame that a core
// took before (docs/adr/0033, docs/adr/0043 section 1).
func TestFrame_LateAfterDelete(t *testing.T) {
	t.Parallel()

	test := newCores(t)
	test.lateFrame(t, `[2,"m1","StartTransaction",`+startReq+`]`, func() {
		check(t, test.second.Closed(t.Context(), test.old))
		check(t, test.stations.Delete(t.Context(), identity))
	})

	for _, table := range []string{
		transactionTable, eventTable, sessionTable, messageTable,
	} {
		wantNoSecrets(t, test.database, table)
	}
}

// A late frame does not undo what another core saved since, also when the
// connection closed in between.
func TestFrame_LateAfterClosed(t *testing.T) {
	t.Parallel()

	const (
		status    = `[2,"m1","StatusNotification",` + statusCharger + `]`
		newStatus = `[2,"m2","StatusNotification",{"connectorId":0,` +
			`"errorCode":"NoError","status":"Unavailable"}]`
		chargePoint = 0
	)

	test := newCores(t)
	test.lateFrame(t, status, func() {
		// The queue gives the frame to the second core too.
		for _, frame := range []string{status, newStatus} {
			wantError(t, test.second.Frame(
				t.Context(), test.old, []byte(frame), received(t),
			), session.ErrOffline)
		}

		check(t, test.second.Closed(t.Context(), test.old))
	})

	station, err := test.kept.ChargePoint(t.Context(), identity)
	check(t, err)

	report, _ := station.Status(integer(t, chargePoint))
	if got := report.Request.Status(); got !=
		types.ChargePointStatusUnavailable {
		t.Errorf("status = %s, want the newer Unavailable", got)
	}

	if got := len(rowsOf(t, test.database, sessionTable)); got != noRows {
		t.Errorf("a closed connection has %d sessions", got)
	}
}

// A late frame of a connection that a newer one replaced leaves the session of
// the newer one alone (docs/adr/0013).
func TestFrame_LateAfterReconnect(t *testing.T) {
	t.Parallel()

	test := newCores(t)
	frame := `[2,"m1","StatusNotification",` + statusCharger + `]`
	test.lateFrame(t, frame, func() {
		check(t, test.second.Open(t.Context(), connection16(connectionTwo)))
	})

	got, err := test.sessions.Load(t.Context(), identity)
	check(t, err)

	if got.ConnectionId != connectionTwo {
		t.Errorf("the session is of connection %s, want the open one %s",
			got.ConnectionId, connectionTwo)
	}
}
