// Command ocpp is the core program of the evcore OCPP engine.
//
// It reads its settings from environment variables (package settings;
// docs/design.md lists them all) and runs the database migrations: its own
// and those of the queue (ADR 0030 section 7). Then it takes the gateway
// contract from the queue, runs the OCPP 1.6 engine behind it, and serves
// the OCPP 1.6 Command service and the gRPC health service on the API
// address. It opens no websocket. It stops on SIGINT or SIGTERM.
//
// The only required setting is the database URL:
//
//	OCPP_DATABASE_URL=postgres://ocpp@localhost:5432/ocpp ocpp
//
// "ocpp healthcheck" asks the health service of a running core whether it
// serves, and exits 0 when it does. A container image without a shell
// uses it as its health check.
package main

import (
	"context"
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
	"github.com/evcorehq/ocpp/migrate"
	"github.com/evcorehq/ocpp/migrations"
	"github.com/evcorehq/ocpp/postgres"
	"github.com/evcorehq/ocpp/settings"
	"github.com/evcorehq/ocpp16/decider"
	deciderclient "github.com/evcorehq/ocpp16/grpc/decider"
	_ "github.com/jackc/pgx/v5/stdlib" // PostgreSQL driver (ADR 0020)
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// exitFailure is the exit code when the core cannot start.
const exitFailure = 1

// healthcheckCommand is the argument that runs the health check.
const healthcheckCommand = "healthcheck"

// commandArg is the place of the command in os.Args.
const commandArg = 1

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

	logger := slog.New(slog.NewJSONHandler(logOutput, &slog.HandlerOptions{
		AddSource:   false,
		Level:       config.LogLevel,
		ReplaceAttr: nil,
	}))

	database, err := sql.Open("pgx", config.DatabaseURL)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer database.Close() //nolint:errcheck // the process ends after this

	err = migrateAll(ctx, database)
	if err != nil {
		return err
	}

	decide, closeDecider, err := dialDecider(config.DeciderAddress)
	if err != nil {
		return err
	}
	defer closeDecider() //nolint:errcheck // the process ends after this

	return serve(ctx, newDatabaseCore(database, decide, logger), config, logger)
}

// newDatabaseCore composes the core on the queue and the stores of
// database, which holds the tables of migrateAll.
func newDatabaseCore(
	database *sql.DB,
	decide decider.Decider,
	logger *slog.Logger,
) *core {
	return newCore(coreConfig{
		Queue:    queuepostgres.NewCore(database),
		Stations: postgres.NewStations(database),
		Routes:   postgres.NewConnections(database),
		Sessions: postgres.NewSessions(database),
		Store16:  postgres.NewStore16(database),
		Events16: postgres.NewEventLog16(database),
		Decider:  decide,
		Logger:   logger,
	})
}

// migrateAll applies the core's migrations, then the queue's. The core
// runs the queue's migrations so the gateway never imports the runner
// (ADR 0030 section 7, Proposal).
func migrateAll(ctx context.Context, database *sql.DB) error {
	err := migrations.Up(ctx, database)
	if err != nil {
		return err //nolint:wrapcheck // Up names the migrations
	}

	err = migrate.Run(ctx, database, migrate.Source{
		FS:   queuepostgres.Migrations(),
		Name: queuepostgres.MigrationName,
	})
	if err != nil {
		return fmt.Errorf("%s migrations: %w", queuepostgres.MigrationName, err)
	}

	return nil
}

// dialDecider returns the Decider client of the CSMS at address, or no
// Decider when address is empty: then every business answer is the
// fallback of the spec (ADR 0017).
//
// Proposal: the link to the Decider has no TLS in M1; the link
// certificate setting comes in M2.
//
//nolint:ireturn // the Decider port, or none.
func dialDecider(address string) (decider.Decider, func() error, error) {
	if address == "" {
		return nil, func() error { return nil }, nil
	}

	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("decider: %w", err)
	}

	return deciderclient.NewClient(conn, time.Now), conn.Close, nil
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

	server := grpc.NewServer()
	composed.register(server)

	served := make(chan error, oneResult)

	go func() { served <- server.Serve(listener) }()

	logger.InfoContext(ctx, "core ready",
		slog.String("api_listen_address", listener.Addr().String()),
		slog.Bool("decider", config.DeciderAddress != ""),
		slog.Bool("queue_in_postgresql", true),
	)

	err = composed.serve(ctx)

	stopServer(server)

	// A stop that comes before Serve starts makes Serve return
	// ErrServerStopped: that is the stop, not a fault.
	serveErr := <-served
	if errors.Is(serveErr, grpc.ErrServerStopped) {
		serveErr = nil
	}

	if serveErr != nil && err == nil {
		err = fmt.Errorf("api server: %w", serveErr)
	}

	logger.InfoContext(context.WithoutCancel(ctx), "core stopped")

	return err
}

// stopServer stops the API server gracefully, or at once after
// stopTimeout.
func stopServer(server *grpc.Server) {
	stopped := make(chan struct{})

	go func() {
		server.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(stopTimeout):
		server.Stop()
	}
}
