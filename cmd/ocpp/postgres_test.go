//go:build postgres

package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// runFor is how long the test lets the core run before it stops it.
const runFor = 3 * time.Second

//nolint:paralleltest // It shares one database with the other packages.
func TestRun_PostgreSQL(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), runFor)
	defer cancel()

	var logs bytes.Buffer

	err := run(ctx, env(map[string]string{
		databaseURL: os.Getenv("OCPP_DATABASE_URL"),
	}), &logs)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	for _, message := range []string{"core ready", "core stopped"} {
		if !strings.Contains(logs.String(), message) {
			t.Errorf("logs %q do not hold %q", logs.String(), message)
		}
	}
}
