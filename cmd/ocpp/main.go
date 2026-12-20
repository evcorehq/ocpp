// Command ocpp is the core program of the evcore OCPP engine.
//
// It reads its settings from environment variables (package settings;
// docs/design.md lists them all), runs the database migrations, and then
// waits for the gateway contract and the API servers, which later
// milestones add. It stops on SIGINT or SIGTERM.
//
// The only required setting is the database URL:
//
//	OCPP_DATABASE_URL=postgres://ocpp@localhost:5432/ocpp ocpp
package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/evcorehq/ocpp/migrate"
	"github.com/evcorehq/ocpp/migrations"
	"github.com/evcorehq/ocpp/settings"
	_ "github.com/jackc/pgx/v5/stdlib" // PostgreSQL driver (ADR 0020)
)

// exitFailure is the exit code when the core cannot start.
const exitFailure = 1

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM,
	)

	err := run(ctx, os.LookupEnv, os.Stderr)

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
	core, err := settings.Load(lookup)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}

	logger := slog.New(slog.NewJSONHandler(logOutput, &slog.HandlerOptions{
		AddSource:   false,
		Level:       core.LogLevel,
		ReplaceAttr: nil,
	}))

	database, err := sql.Open("pgx", core.DatabaseURL)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer database.Close() //nolint:errcheck // the process ends after this

	err = migrate.Run(ctx, database, migrations.Source())
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}

	logger.InfoContext(ctx, "core ready",
		slog.String("api_listen_address", core.APIListenAddress),
		slog.Bool("decider", core.DeciderAddress != ""),
		slog.Bool("queue_in_postgresql", core.QueueURL == ""),
	)

	<-ctx.Done()

	logger.InfoContext(context.WithoutCancel(ctx), "core stopped")

	return nil
}
