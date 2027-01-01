//go:build !unit && !integration

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// The engine refuses the Reset, so the station gets no CALL. The check says
// what the engine answered: "it names the step that failed" (README).
func TestCheck_namesTheRefusedReset(t *testing.T) {
	t.Parallel()

	const quick = 2 * time.Second

	engine := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			switch {
			case strings.HasSuffix(request.URL.Path, "/commands/Reset"):
				http.Error(writer, "queue is away",
					http.StatusServiceUnavailable)
			case request.Header.Get("Upgrade") == "":
			default:
				//nolint:exhaustruct_v5 // The defaults of the rest.
				conn, err := websocket.Accept(writer, request,
					&websocket.AcceptOptions{
						Subprotocols: []string{"ocpp1.6"},
					})
				if err != nil {
					return
				}

				_, _, _ = conn.Read(request.Context())
				_ = conn.Write(request.Context(), websocket.MessageText,
					[]byte(`[3,"boot-1",{"status":"Accepted"}]`))
				_, _, _ = conn.Read(request.Context())
			}
		},
	))
	t.Cleanup(engine.Close)

	target := install{
		api:      engine.URL,
		stations: "ws" + strings.TrimPrefix(engine.URL, "http"),
		token:    "token",
	}

	ctx, cancel := context.WithTimeout(t.Context(), quick)
	defer cancel()

	err := target.check(ctx)
	if ctx.Err() != nil || err == nil ||
		!strings.Contains(err.Error(), "queue is away") {
		t.Errorf("got %v after %v, want the answer to the Reset at once",
			err, ctx.Err())
	}
}
