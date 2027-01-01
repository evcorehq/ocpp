//go:build !unit && !integration

package link

import (
	"errors"
	"testing"

	"github.com/evcorehq/ocppsecurity"
)

// A Connect whose Open failed comes again. When the CSMS changed the password
// in between, the core refuses it. The gateway then drops the socket and sends
// no Closed, so the core must not keep the connection as open.
func TestHandle_refusedAfterFailedOpen(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	added, header := protected(t)
	fix.add(t, added)

	fix.engine.err = errBroken

	err := fix.server.Handle(t.Context(), secureConnect(header, true))
	if !errors.Is(err, errBroken) {
		t.Fatalf(wantBroken, err)
	}

	fix.engine.err = nil

	key, err := ocppsecurity.ParseAuthorizationKey(
		"46454443424139383736353433323130",
	)
	if err != nil {
		t.Fatal(err)
	}

	hash, err := key.Hash()
	if err != nil {
		t.Fatal(err)
	}

	err = fix.registry.Update(t.Context(), secured, setKey(hash))
	if err != nil {
		t.Fatal(err)
	}

	fix.handle(t, secureConnect(header, true))
	wantResult(t, fix.next(t, gatewayA), statusUnauthorized)

	_, err = fix.server.Route(t.Context(), secured)
	if !errors.Is(err, ErrOffline) {
		t.Errorf("Route of a refused station: %v, want ErrOffline", err)
	}
}
