package main

import (
	"context"
	"strconv"

	"github.com/evcorehq/ocpp/internal/mask"
	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// argumentTracer adds the arguments of each query to the span that QueryTracer
// starts for it, with the secrets masked (docs/adr/0038).
type argumentTracer struct {
	pgx.QueryTracer
}

// argumentAttr is the attribute of an argument, before its position
// (OpenTelemetry semantic conventions for databases).
const argumentAttr = "db.query.parameter."

// TraceQueryStart implements [pgx.QueryTracer].
func (a argumentTracer) TraceQueryStart(
	ctx context.Context,
	conn *pgx.Conn,
	data pgx.TraceQueryStartData,
) context.Context {
	ctx = a.QueryTracer.TraceQueryStart(ctx, conn, data)
	span := trace.SpanFromContext(ctx)

	if !span.IsRecording() {
		return ctx
	}

	for index, argument := range mask.Arguments(
		data.SQL, withoutOptions(data.Args),
	) {
		span.SetAttributes(
			attribute.String(argumentAttr+strconv.Itoa(index), argument),
		)
	}

	return ctx
}

// withoutOptions returns arguments without the options for pgx itself, which
// database/sql puts first.
func withoutOptions(arguments []any) []any {
	for index, argument := range arguments {
		switch argument.(type) {
		case pgx.QueryExecMode, pgx.QueryResultFormats,
			pgx.QueryResultFormatsByOID:
		default:
			return arguments[index:]
		}
	}

	return nil
}
