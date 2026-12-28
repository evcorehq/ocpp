// Command ocpp is the core program of the evcore OCPP engine.
//
// It reads its settings from environment variables (package settings;
// docs/design.md lists them all) and runs the database migrations: its own
// and those of the queue (ADR 0030 section 7). Then it takes the gateway
// contract from the queue, runs the engines of OCPP 1.6, 2.0.1 and 2.1
// behind it, and serves the Administration service, the Command, Data and
// Events services of each version and the gRPC health service on the API
// address. Each operator of the engine has its own engines, stores and
// Decider (docs/adr/0040). The same address
// serves these APIs as REST and as MCP tools (package apiserver). It opens
// no websocket. It stops on SIGINT or SIGTERM.
//
// The required settings are the database URL and the token of the APIs
// (docs/adr/0034):
//
//	export OCPP_API_TOKEN="$(openssl rand -hex 32)"
//	OCPP_DATABASE_URL=postgres://ocpp@localhost:5432/ocpp ocpp
//
// A client sends the same token.
//
// "ocpp healthcheck" asks the health service of a running core whether it
// serves, and exits 0 when it does. A container image without a shell
// uses it as its health check.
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
	"syscall"
	"time"

	queuepostgres "github.com/evcorehq/ocpp-gateway/queue/postgres"
	"github.com/evcorehq/ocpp-gateway/telemetry"
	"github.com/evcorehq/ocpp/apiserver"
	"github.com/evcorehq/ocpp/internal/migrate"
	"github.com/evcorehq/ocpp/migrations"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp/settings"
	decider16 "github.com/evcorehq/ocpp16/decider"
	client16 "github.com/evcorehq/ocpp16/grpc/decider"
	decider201 "github.com/evcorehq/ocpp201/decider"
	client201 "github.com/evcorehq/ocpp201/grpc/decider"
	decider21 "github.com/evcorehq/ocpp21/decider"
	client21 "github.com/evcorehq/ocpp21/grpc/decider"
	deciderpb201 "github.com/evcorehq/ocppapi/ocpp201/decider"
	deciderpb21 "github.com/evcorehq/ocppapi/ocpp21/decider"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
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

// stopTimeout bounds the graceful stop of the API server.
const stopTimeout = 5 * time.Second

// errQueueURL reports an OCPP_QUEUE_URL, which M1 does not serve yet.
var errQueueURL = errors.New(
	"OCPP_QUEUE_URL is set, but this core runs the queue in PostgreSQL only",
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM,
	)

	var err error
	if len(os.Args) > commandArg && os.Args[commandArg] == healthcheckCommand {
		err = healthcheck(ctx, os.LookupEnv)
	} else {
		err = run(ctx, os.LookupEnv, os.Stderr)
	}

	stop()

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "ocpp:", err)

		os.Exit(exitFailure)
	}
}

// run starts the core and returns when ctx is done or start fails.
func run(
	ctx context.Context,
	lookup func(string) (string, bool),
	logOutput io.Writer,
) error {
	config, err := settings.Load(lookup)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}

	if config.QueueURL != "" {
		return errQueueURL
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

	return runOn(ctx, database, config, record)
}

// runOn migrates database and runs the core on it until ctx is done.
func runOn(
	ctx context.Context,
	database *sql.DB,
	config settings.Core,
	record *telemetry.Telemetry,
) error {
	logger := record.Logger()

	err := background(ctx, record.TracerProvider(), "migrate the database",
		func(ctx context.Context) error { return migrateAll(ctx, database) },
	)
	if err != nil {
		return err
	}

	recorded := decidersRecorded(providers(record, config), logger)
	composed := newDatabaseCore(database,
		func(address string) (deciders, func() error, error) {
			return dialDecider(address, recorded)
		}, logger, providers(record, config),
	)

	defer composed.operators.close()

	err = composed.setDefault(ctx, config.APIToken, config.DeciderAddress)
	if err != nil {
		return err
	}

	return serve(ctx, composed, config, logger)
}

// openDatabase opens the database at address with the pgx driver (ADR 0020).
// record gets every query and the connections of the pool.
func openDatabase(
	address string,
	record apiserver.Telemetry,
) (*sql.DB, error) {
	config, err := pgx.ParseConfig(address)
	if err != nil {
		return nil, fmt.Errorf(databaseFailed, err)
	}

	config.Tracer, err = telemetry.NewQueryTracer(record.Tracers, record.Meters)
	if err != nil {
		return nil, fmt.Errorf(databaseFailed, err)
	}

	if record.Payloads {
		config.Tracer = argumentTracer{QueryTracer: config.Tracer}
	}

	database := stdlib.OpenDB(*config)

	err = telemetry.ObservePool(record.Meters, database)
	if err != nil {
		return nil, errors.Join(
			fmt.Errorf(databaseFailed, err), database.Close(),
		)
	}

	return database, nil
}

// newDatabaseCore composes the core on the queue and the stores of
// database, which holds the tables of migrateAll.
func newDatabaseCore(
	database *sql.DB,
	dial dialFunc,
	logger *slog.Logger,
	record apiserver.Telemetry,
) *core {
	operators := postgres.NewOperators(database)

	return newCore(coreConfig{
		Queue:     queuepostgres.NewCore(database),
		Operators: operators,
		OnNode:    operators.OnNode,
		Stores: func(operatorID string) stores {
			return databaseStores(database, operatorID)
		},
		Dial:   dial,
		Logger: logger,
		Record: record,
	})
}

// databaseStores returns the stores of the operator with the id.
func databaseStores(database *sql.DB, operatorID string) stores {
	return stores{
		Stations: postgres.NewStations(database, operatorID),
		Routes:   postgres.NewConnections(database, operatorID),
		Sessions: postgres.NewSessions(database, operatorID),
		OCPP16: stores16{
			Store:  postgres.NewStore16(database, operatorID),
			Events: postgres.NewEventLog16(database, operatorID),
		},
		OCPP201: stores201{
			Store:  postgres.NewStore201(database, operatorID),
			Events: postgres.NewEventLog201(database, operatorID),
		},
		OCPP21: stores21{
			Store:  postgres.NewStore21(database, operatorID),
			Events: postgres.NewEventLog21(database, operatorID),
		},
	}
}

// migrateAll applies the core's migrations, then the queue's. The core
// runs the queue's migrations so the gateway never imports the runner
// (ADR 0030 section 7, Proposal).
func migrateAll(ctx context.Context, database *sql.DB) error {
	err := migrations.Up(ctx, database)
	if err != nil {
		return err //nolint:wrapcheck // Up names the migrations
	}

	//nolint:wrapcheck // the error names the migrations
	return migrate.Up(
		ctx, database, queuepostgres.MigrationName, queuepostgres.Migrations(),
	)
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
// all versions at one address.
//
// Proposal: the link to the Decider has no TLS in M1; the link
// certificate setting comes in M2.
func dialDecider(
	address string,
	options ...grpc.DialOption,
) (deciders, func() error, error) {
	if address == "" {
		none := deciders{ocpp16: nil, ocpp201: nil, ocpp21: nil}

		return none, func() error { return nil }, nil
	}

	conn, err := grpc.NewClient(address, append(options,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)...)
	if err != nil {
		return deciders{}, nil, fmt.Errorf("decider: %w", err)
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

// serve runs the API server and the core until ctx ends.
func serve(
	ctx context.Context,
	composed *core,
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

	served := make(chan error, oneResult)

	go func() { served <- server.Serve(ctx, listener) }()

	logger.InfoContext(ctx, "core ready",
		slog.String("api_listen_address", listener.Addr().String()),
		slog.Bool("api_tls", config.APITLSCertFile != ""),
		slog.Bool("decider", config.DeciderAddress != ""),
		slog.Bool("queue_in_postgresql", true),
	)

	err = composed.serve(ctx)

	stopErr := stopServer(context.WithoutCancel(ctx), server, listener)

	err = errors.Join(err, stopErr, <-served)

	logger.InfoContext(context.WithoutCancel(ctx), "core stopped")

	return err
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

	certificate, err := tls.LoadX509KeyPair(
		config.APITLSCertFile, config.APITLSKeyFile,
	)
	if err != nil {
		return listener, fmt.Errorf("api certificate: %w", err)
	}

	return tls.NewListener(listener, apiserver.TLSConfig(certificate)), nil
}

// stopServer takes no new connection, and lets the open requests end for no
// longer than stopTimeout.
func stopServer(
	ctx context.Context,
	server *apiserver.Server,
	listener net.Listener,
) error {
	ctx, cancel := context.WithTimeout(ctx, stopTimeout)
	defer cancel()

	err := listener.Close()

	server.Shutdown(ctx)

	if err != nil {
		return fmt.Errorf("api listener: %w", err)
	}

	return nil
}
