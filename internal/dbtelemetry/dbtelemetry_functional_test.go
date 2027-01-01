//go:build !unit && !integration

package dbtelemetry

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

var errAway = errors.New("database away")

// secret stands for a value that a query or an error of PostgreSQL holds.
const secret = "DEADBEEF"

const (
	none  = 0
	first = 0
)

func TestQueryName(t *testing.T) {
	t.Parallel()

	for query, want := range map[string]string{
		"-- name: AddEvent :exec\nINSERT INTO event VALUES ($1)": "AddEvent",
		"\n\tselect 1": "SELECT",
		"begin":        "BEGIN",
		"":             "NONE",
		"-- name:":     "none",
	} {
		if got := queryName(query); got != want {
			t.Errorf("queryName(%q) = %q, want %q", query, got, want)
		}
	}
}

func TestFaultOf(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // Only the code and the texts matter.
	refused := fmt.Errorf("add: %w", &pgconn.PgError{
		Code: "23505", Message: secret, Detail: secret,
	})

	for _, test := range []struct {
		err  error
		want string
	}{
		{err: refused, want: "23505"},
		{err: context.Canceled, want: "canceled"},
		{err: context.DeadlineExceeded, want: "timeout"},
		{err: errors.New(secret), want: "other"}, //nolint:err113 // Any error.
	} {
		got := attribute.NewSet(faultOf(test.err)...)

		value, _ := got.Value(errorTypeKey)
		if value.AsString() != test.want {
			t.Errorf("faultOf(%v) = %v, want %s", test.err, value, test.want)
		}

		if strings.Contains(
			got.Encoded(attribute.DefaultEncoder()), secret,
		) {
			t.Errorf("faultOf(%v) shows a value of the query", test.err)
		}
	}

	if faultOf(nil) != nil {
		t.Error("faultOf(nil) is not nil")
	}
}

// runQuery traces one query that ends with failure.
func runQuery(
	ctx context.Context,
	t *testing.T,
	tracers trace.TracerProvider,
	meters metric.MeterProvider,
	failure error,
) {
	t.Helper()

	queries, err := NewQueryTracer(tracers, meters)
	if err != nil {
		t.Fatal(err)
	}

	ctx = queries.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{
		SQL: "SELECT $1", Args: []any{secret},
	})
	queries.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{
		CommandTag: pgconn.CommandTag{}, Err: failure,
	})
}

func TestQueryTracer(t *testing.T) {
	t.Parallel()

	spans := tracetest.NewSpanRecorder()
	tracers := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	ctx, parent := tracers.Tracer("test").Start(t.Context(), "message")

	runQuery(ctx, t, tracers, metricnoop.NewMeterProvider(), errAway)
	parent.End()

	query := spans.Ended()[first]
	if query.Name() != "SQL SELECT" || query.Status().Code != codes.Error ||
		query.Parent().SpanID() != parent.SpanContext().SpanID() {
		t.Errorf("query span = %q %v, want a failed SELECT of the message",
			query.Name(), query.Status())
	}

	set := attribute.NewSet(query.Attributes()...)
	if strings.Contains(set.Encoded(attribute.DefaultEncoder()), secret) {
		t.Error("the span holds an argument of the query")
	}
}

// A query outside a trace, such as one that stores a heartbeat of a gateway
// node, gives a metric and no span.
func TestQueryTracer_outsideATrace(t *testing.T) {
	t.Parallel()

	spans := tracetest.NewSpanRecorder()
	tracers := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	reader := sdkmetric.NewManualReader()
	meters := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	runQuery(t.Context(), t, tracers, meters, nil)

	if got := spans.Ended(); len(got) > none {
		t.Errorf("spans outside a trace = %v, want none", got)
	}

	var data metricdata.ResourceMetrics

	err := reader.Collect(t.Context(), &data)
	if err != nil {
		t.Fatal(err)
	}

	if got := data.ScopeMetrics[first].Metrics[first].Name; got !=
		"db.client.operation.duration" {
		t.Errorf("metric = %q, want the duration of the query", got)
	}
}

func TestQueryTracer_endWithoutStart(t *testing.T) {
	t.Parallel()

	queries, err := NewQueryTracer(
		sdktrace.NewTracerProvider(), metricnoop.NewMeterProvider(),
	)
	if err != nil {
		t.Fatal(err)
	}

	queries.TraceQueryEnd(t.Context(), nil, pgx.TraceQueryEndData{
		CommandTag: pgconn.CommandTag{}, Err: nil,
	})
}

// connector opens connections to no database, for a pool without PostgreSQL.
type connector struct{ driver.Connector }

func (connector) Connect(context.Context) (driver.Conn, error) {
	return new(connection), nil
}

// connection is a connection that the pool only opens and closes.
type connection struct{ driver.Conn }

func (*connection) Close() error { return nil }

func TestObservePool(t *testing.T) {
	t.Parallel()

	const used, idle = 2, 1

	reader := sdkmetric.NewManualReader()
	database := sql.OpenDB(new(connector))

	t.Cleanup(func() { _ = database.Close() })

	err := ObservePool(
		sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)), database,
	)
	if err != nil {
		t.Fatal(err)
	}

	for range used {
		openConn(t, database)
	}

	// Another connection goes back to the pool.
	_ = openConn(t, database).Close()

	want := map[string]int64{"used": used, "idle": idle}
	if got := poolStates(t, reader); !maps.Equal(got, want) {
		t.Errorf("connections = %v, want %v", got, want)
	}
}

// openConn takes a connection of database until the end of the test.
func openConn(t *testing.T, database *sql.DB) *sql.Conn {
	t.Helper()

	conn, err := database.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// poolStates returns the connections that the metric counts in each state.
func poolStates(t *testing.T, reader sdkmetric.Reader) map[string]int64 {
	t.Helper()

	var data metricdata.ResourceMetrics

	err := reader.Collect(t.Context(), &data)
	if err != nil {
		t.Fatal(err)
	}

	sum, isSum := data.ScopeMetrics[first].Metrics[first].
		Data.(metricdata.Sum[int64])
	if !isSum {
		t.Fatalf("metrics = %v, want a sum", data.ScopeMetrics)
	}

	states := map[string]int64{}

	for _, point := range sum.DataPoints {
		state, _ := point.Attributes.Value(stateKey)
		states[state.AsString()] = point.Value
	}

	return states
}
