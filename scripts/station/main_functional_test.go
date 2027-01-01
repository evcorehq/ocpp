//go:build !unit && !integration

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// A check that cannot connect before its limit deletes its station. Else the
// next check fails, because the station exists.
func TestCheck_deletesTheStationAfterTheLimit(t *testing.T) {
	t.Parallel()

	const quick = 100 * time.Millisecond

	var deleted atomic.Bool

	api := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, request *http.Request) {
			if request.Method == http.MethodDelete {
				deleted.Store(true)
			}
		},
	))
	t.Cleanup(api.Close)

	// No gateway listens on port 1.
	target := install{
		api: api.URL, stations: "ws://127.0.0.1:1", token: "token",
	}

	ctx, cancel := context.WithTimeout(t.Context(), quick)
	defer cancel()

	if target.check(ctx) == nil {
		t.Error("the check passed without a gateway")
	}

	if !deleted.Load() {
		t.Error("the station is still there after the check")
	}
}
