// Command ocpp is the core program of the evcore OCPP engine.
//
// It reads its settings from environment variables (package settings;
// docs/design.md lists them all) and runs the database migrations. Then it
// takes the gateway contract from the queue. Behind it, it runs the engines of
// OCPP 1.6, 2.0.1 and 2.1, and serves the Administration service, the Command,
// Data and Events services of each version and the gRPC health service on the
// API address. Each operator of the engine has its own engines, stores and
// Decider ([ADR 0040]). The same address serves these APIs as REST and as MCP
// tools (package apiserver). It stops on SIGINT or SIGTERM.
//
// The queue URL sets the size of the install ([ADR 0049]):
//
//   - memory:// is a small install. The program also runs the gateway, so the
//     stations connect to it. It needs the settings of the gateway and no queue
//     server. A host has exactly one.
//   - The address of a Redis or Valkey server is a large install ([ADR 0043]).
//     The gateways are programs of their own, and this one opens no websocket.
//
// The required settings are the database URL, the queue URL and the token of
// the APIs ([ADR 0034]):
//
//	export OCPP_API_TOKEN="$(openssl rand -hex 32)"
//	OCPP_DATABASE_URL=postgres://ocpp@localhost:5432/ocpp \
//	  OCPP_QUEUE_URL=memory:// ocpp
//
// A client sends the same token.
//
// "ocpp healthcheck" asks the health service of a running core whether it
// serves, and exits 0 when it does. A container image without a shell uses it
// as its health check.
//
// [ADR 0034]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0034-api-token-over-tls.md
// [ADR 0040]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0040-operators.md
// [ADR 0043]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0043-queue-drivers.md
// [ADR 0049]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0049-small-install-in-one-program.md
package main

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/evcorehq/ocpp/apiserver"
	client16 "github.com/evcorehq/ocpp/grpc16/decider"
	client201 "github.com/evcorehq/ocpp/grpc201/decider"
	client21 "github.com/evcorehq/ocpp/grpc21/decider"
	"github.com/evcorehq/ocpp/internal/dbtelemetry"
	"github.com/evcorehq/ocpp/migrations"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp/settings"
	decider16 "github.com/evcorehq/ocpp16/decider"
	decider201 "github.com/evcorehq/ocpp201/decider"
	decider21 "github.com/evcorehq/ocpp21/decider"
	deciderpb201 "github.com/evcorehq/ocppapi/ocpp201/decider"
	deciderpb21 "github.com/evcorehq/ocppapi/ocpp21/decider"
	"github.com/evcorehq/ocppgateway/telemetry"
	"github.com/evcorehq/ocppqueue"
	"github.com/evcorehq/ocppqueue/driver"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
)

// exitFailure is the exit code when the core cannot start.
const exitFailure = 1

// healthcheckCommand is the argument that runs the health check.
const healthcheckCommand = "healthcheck"

// commandArg is the place of the command in os.Args.
const commandArg = 1

// databaseFailed is the format of the error of a database that cannot open.
const databaseFailed = "database: %w"

// oneResult is the buffer of a channel that carries one result.
const oneResult = 1

// The stop of the API server.
const (
	// stopTimeout is how long the open requests get to end. A command that
	// still waits for its station then ends without an answer.
	stopTimeout = 5 * time.Second
	// cutTimeout is how long after stopTimeout every request is cut.
	cutTimeout = time.Second
)

// maxConnections is the most connections of the core to the database, open or
// idle. PostgreSQL allows 100 by default, for all its clients. A request waits
// for a free one. docs/install.md and the Helm chart count on this number.
const maxConnections = 40

// maxIdleTime is how long a connection to the database stays open without a
// query. PostgreSQL then has a free place for another instance of the core.
const maxIdleTime = time.Minute

// openQueue opens the queue at address. Tests pass one in memory.
type openQueue func(
	ctx context.Context, address string,
) (ocppqueue.Queue, error)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM,
	)

	var err error
	if len(os.Args) > commandArg && os.Args[commandArg] == healthcheckCommand {
		err = healthcheck(ctx, os.LookupEnv)
	} else {
		err = run(ctx, os.LookupEnv, os.Stderr, driver.Open)
	}

	stop()

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "ocpp:", err)

		os.Exit(exitFailure)
	}
}

// run starts the core and returns when ctx is done or the start fails. An end
// of ctx during the start is a stop too, and no failure.
func run(
	ctx context.Context,
	lookup func(string) (string, bool),
	logOutput io.Writer,
	open openQueue,
) error {
	err := runUntil(ctx, lookup, logOutput, open)
	if ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return nil
	}

	return err
}

// runUntil is run, with the error of a start that ctx ended.
func runUntil(
	ctx context.Context,
	lookup func(string) (string, bool),
	logOutput io.Writer,
	open openQueue,
) error {
	config, err := settings.Load(lookup)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}

	record, err := startTelemetry(ctx, config, logOutput)
	if err != nil {
		return err
	}
	defer stopTelemetry(ctx, record)

	database, err := openDatabase(config.DatabaseURL, providers(record, config))
	if err != nil {
		return err
	}
	defer database.Close() //nolint:errcheck // the process ends after this

	if config.TelemetryPayloads {
		record.Logger().WarnContext(ctx, "the traces hold payloads and "+
			"personal data")
	}

	gateways, err := linkGateways(ctx, config, lookup, record, open)
	if err != nil {
		return err
	}
	defer gateways.queue.Close() //nolint:errcheck // the process ends next

	return runOn(ctx, database, gateways, config, record)
}

// runOn migrates database and runs the core on it until ctx is done.
func runOn(
	ctx context.Context,
	database *sql.DB,
	gateways gatewayLink,
	config settings.Core,
	record *telemetry.Telemetry,
) error {
	logger := record.Logger()

	err := background(ctx, record.TracerProvider(), "migrate the database",
		func(ctx context.Context) error { return migrations.Up(ctx, database) },
	)
	if err != nil {
		return err
	}

	shared := newSharedGate()
	recorded := decidersRecorded(providers(record, config), logger)
	composed := newDatabaseCore(database, gateways.queue,
		func(address string) (deciders, func() error, error) {
			return dialDecider(shared, address, recorded)
		}, logger, providers(record, config), config.AllowProfile0,
	)

	defer composed.operators.close()

	err = composed.setDefault(ctx, config.APIToken, config.DeciderAddress)
	if err != nil {
		return err
	}

	return serve(ctx, composed, gateways.stations, config, logger)
}

// errDatabaseURL reports an OCPP_DATABASE_URL that the core cannot read. The
// text of the driver can hold a part of the password, so it is left out.
var errDatabaseURL = errors.New("cannot read OCPP_DATABASE_URL: want " +
	"postgres://user:password@host:port/database, with %40 for an @ and %2F " +
	"for a / in the password")

// parseDatabase reads the address of the database. No error of it, and no later
// error of the connection, shows a part of the password: an @ or a / that is
// not escaped can move the rest of it into the host or the database name.
func parseDatabase(address string) (*pgx.ConnConfig, error) {
	config, err := pgx.ParseConfig(address)
	if err != nil {
		// The driver hides the password of a URL, but not that of another form.
		if isDatabaseURL(address) && !hasLatePassword(address) {
			return nil, err //nolint:wrapcheck // openDatabase wraps it.
		}

		return nil, errDatabaseURL
	}

	if isDatabaseURL(address) && hasSplitPassword(address) {
		return nil, errDatabaseURL
	}

	return config, nil
}

// isDatabaseURL reports whether the driver reads address as a URL, and not as
// a list of keywords and values.
func isDatabaseURL(address string) bool {
	return strings.HasPrefix(address, "postgres://") ||
		strings.HasPrefix(address, "postgresql://")
}

// userEnd ends the name and the password in a URL.
const userEnd = "@"

// hasSplitPassword reports whether a URL has an @ that is not escaped, other
// than the one before the host. A part of the password is then in the host, or
// after a / in the path. A name with %40, and the host and database of the
// other form, can have an @.
func hasSplitPassword(address string) bool {
	_, rest, _ := strings.Cut(address, "://")
	rest, _, _ = strings.Cut(rest, "?")
	authority, path, _ := strings.Cut(rest, "/")
	_, host, _ := strings.Cut(authority, userEnd)

	return strings.Contains(host+path, userEnd)
}

// hasLatePassword reports whether an @ of a URL comes after its authority: a /
// or a ? in the password can have ended that.
func hasLatePassword(address string) bool {
	_, rest, _ := strings.Cut(address, "://")
	afterAuthority := strings.TrimLeftFunc(rest, func(char rune) bool {
		return char != '/' && char != '?'
	})

	return strings.Contains(afterAuthority, userEnd)
}

// openDatabase opens the database at address with the pgx driver (ADR 0020).
// record gets every query and the connections of the pool.
func openDatabase(
	address string,
	record apiserver.Telemetry,
) (*sql.DB, error) {
	config, err := parseDatabase(address)
	if err != nil {
		return nil, fmt.Errorf(databaseFailed, err)
	}

	config.Tracer, err = dbtelemetry.NewQueryTracer(
		record.Tracers,
		record.Meters,
	)
	if err != nil {
		return nil, fmt.Errorf(databaseFailed, err)
	}

	if record.Payloads {
		config.Tracer = argumentTracer{QueryTracer: config.Tracer}
	}

	database := stdlib.OpenDB(*config)
	database.SetMaxOpenConns(maxConnections)
	database.SetMaxIdleConns(maxConnections)
	database.SetConnMaxIdleTime(maxIdleTime)

	err = dbtelemetry.ObservePool(record.Meters, database)
	if err != nil {
		return nil, errors.Join(
			fmt.Errorf(databaseFailed, err), database.Close(),
		)
	}

	return database, nil
}

// newDatabaseCore composes the core on queue and the stores of database, which
// holds the tables of the migrations.
func newDatabaseCore(
	database *sql.DB,
	queue ocppqueue.Queue,
	dial dialFunc,
	logger *slog.Logger,
	record apiserver.Telemetry,
	allowProfile0 bool,
) *core {
	operators := postgres.NewOperators(database)

	return newCore(coreConfig{
		Queue:     queue,
		Nodes:     postgres.NewNodes(database),
		Operators: operators,
		OnNode:    operators.OnNode,
		Stores: func(operatorID string) stores {
			return databaseStores(database, operatorID)
		},
		Dial:          dial,
		Logger:        logger,
		Record:        record,
		AllowProfile0: allowProfile0,
	})
}

// databaseStores returns the stores of the operator with the id.
func databaseStores(database *sql.DB, operatorID string) stores {
	return stores{
		Stations: postgres.NewStations(database, operatorID),
		Routes:   postgres.NewConnections(database, operatorID),
		Sessions: postgres.NewSessions(database, operatorID),
		Events:   postgres.NewEventLog(database, operatorID),
		OCPP16:   stores16{Store: postgres.NewStore16(database, operatorID)},
		OCPP201:  stores201{Store: postgres.NewStore201(database, operatorID)},
		OCPP21:   stores21{Store: postgres.NewStore21(database, operatorID)},
	}
}

// deciders holds the Decider of the CSMS for each OCPP version. The zero value
// has none.
type deciders struct {
	ocpp16  decider16.Decider
	ocpp201 decider201.Decider
	ocpp21  decider21.Decider
}

// dialDecider returns the Decider clients of the CSMS at address, or no
// Decider when address is empty: then every business answer is the
// fallback of the spec (ADR 0017). The CSMS serves the Decider services of
// all versions at one address. All Deciders share one gate.
//
// Proposal: the link to the Decider has no TLS in M1; the link
// certificate setting comes in M2.
func dialDecider(
	shared *deciderGate,
	address string,
	options ...grpc.DialOption,
) (deciders, func() error, error) {
	if address == "" {
		none := deciders{ocpp16: nil, ocpp201: nil, ocpp21: nil}

		return none, func() error { return nil }, nil
	}

	conn, err := newDeciderLink(shared, address, options...)
	if err != nil {
		return deciders{}, nil, err
	}

	return deciders{
		ocpp16: client16.NewClient(conn, time.Now),
		ocpp201: client201.NewClient(
			deciderpb201.NewDeciderServiceClient(conn),
		),
		ocpp21: client21.NewClient(
			deciderpb21.NewDeciderServiceClient(conn),
		),
	}, conn.Close, nil
}

// serve listens on the API address and runs the core until ctx ends.
func serve(
	ctx context.Context,
	composed *core,
	stations serveStations,
	config settings.Core,
	logger *slog.Logger,
) error {
	listener, err := new(net.ListenConfig).Listen(
		ctx, "tcp", config.APIListenAddress,
	)
	if err != nil {
		return fmt.Errorf("api listener: %w", err)
	}

	listener, err = secure(ctx, listener, config, logger)
	if err != nil {
		return errors.Join(err, listener.Close())
	}

	return serveOn(ctx, composed, stations, listener, logger,
		slog.Bool("api_tls", config.APITLSCertFile != ""),
		slog.Bool("decider", config.DeciderAddress != ""),
	)
}

// serveOn runs the API server on listener, the core and stations, until ctx
// ends or one of them fails. The log line of the start gets the attributes in
// about.
//
// It stops them in the reverse order of the start: the open requests can end
// while the core still takes the messages that they wait for, and the Closed of
// each station.
func serveOn(
	ctx context.Context,
	composed *core,
	stations serveStations,
	listener net.Listener,
	logger *slog.Logger,
	about ...slog.Attr,
) error {
	services, err := composed.services(ctx)
	if err != nil {
		if ctx.Err() != nil {
			err = nil // the program stops before it has started
		}

		return errors.Join(err, listener.Close())
	}

	server, err := apiserver.New(
		ctx, services, composed.operators, logger, composed.record,
	)
	if err != nil {
		return errors.Join(err, listener.Close())
	}

	working, stopWork := context.WithCancel(context.WithoutCancel(ctx))
	defer stopWork()

	connected, stopStations := context.WithCancel(ctx)
	defer stopStations()

	// The health service says that the core serves when it takes messages, so
	// the stations can connect before that.
	gateway := startStations(connected, stations)
	api := start(func() error { return server.Serve(ctx, listener) })
	work := start(func() error { return composed.serve(working) })

	logger.LogAttrs(ctx, slog.LevelInfo, "core ready", append([]slog.Attr{
		slog.String("api_listen_address", listener.Addr().String()),
	}, about...)...)

	select {
	case <-ctx.Done():
	case <-api.ended:
	case <-work.ended:
	case <-gateway.ended:
	}

	composed.beginStop()
	stopStations()

	stopErr := stopServer(working, composed, server, listener)
	gatewayErr := gateway.result()

	stopWork()

	err = errors.Join(work.result(), gatewayErr, stopErr, api.result())

	logger.InfoContext(working, "core stopped")

	return err
}

// startStations starts stations, and returns when they can connect or when it
// has ended.
func startStations(ctx context.Context, stations serveStations) *task {
	ready := make(chan struct{})
	once := sync.OnceFunc(func() { close(ready) })
	started := start(func() error { return stations(ctx, once) })

	select {
	case <-ready:
	case <-started.ended:
	}

	return started
}

// task is a function that runs beside the others.
type task struct {
	err   error
	ended chan struct{}
}

// start runs the function in a goroutine.
func start(run func() error) *task {
	started := &task{err: nil, ended: make(chan struct{})}

	go func() {
		defer close(started.ended)

		started.err = run()
	}()

	return started
}

// result waits for the end of the task and returns its error.
func (t *task) result() error {
	<-t.ended

	return t.err
}

// secure returns listener with TLS, or listener itself when there is no
// certificate or when it cannot be read.
func secure(
	ctx context.Context,
	listener net.Listener,
	config settings.Core,
	logger *slog.Logger,
) (net.Listener, error) {
	if config.APITLSCertFile == "" {
		logger.WarnContext(ctx, "the APIs have no TLS, so the API token "+
			"is in clear text on the network")

		return listener, nil
	}

	files, err := newCertificateFiles(
		config.APITLSCertFile, config.APITLSKeyFile, logger,
	)
	if err != nil {
		return listener, err
	}

	return tls.NewListener(listener, files.config()), nil
}

// stopServer takes no new connection, and lets the open requests end for no
// longer than stopTimeout. Then it ends the commands that still wait for their
// station, and cuts every other request.
func stopServer(
	ctx context.Context,
	composed *core,
	server *apiserver.Server,
	listener net.Listener,
) error {
	err := listener.Close()
	if errors.Is(err, net.ErrClosed) {
		err = nil // the listener failed, and serve returns why
	}

	timer := time.AfterFunc(stopTimeout, composed.endCommands)
	defer composed.endCommands()
	defer timer.Stop()

	ctx, cancel := context.WithTimeout(ctx, stopTimeout+cutTimeout)
	defer cancel()

	server.Shutdown(ctx)

	if err != nil {
		return fmt.Errorf("api listener: %w", err)
	}

	return nil
}
