//go:build !unit && !integration

package link

import (
	"context"
	"errors"
	"testing"

	"github.com/evcorehq/ocppcore/registry"
	"github.com/evcorehq/ocppsecurity"
)

func setKey(hash ocppsecurity.KeyHash) func(registry.Station) registry.Station {
	return func(s registry.Station) registry.Station { return s.SetKey(hash) }
}

// The Ack of a removal is lost, and the caller gives up before the lease of the
// queue ends. It sees that the station is gone and creates it again. The
// removal that comes again must not delete the new station.
func TestRemove_ackLostAndCallerGone(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)

	ctx, giveUp := context.WithTimeout(t.Context(), removeWait)
	defer giveUp()

	result := make(chan error, oneMessage)

	go func() { result <- fix.server.Remove(ctx, station) }()

	delivery, err := fix.hub.receive(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	fix.hub.take(
		t.Context(), lostAck{delivery}, func(context.Context, Failure) {},
	)

	err = <-result
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Remove: %v, want context.DeadlineExceeded", err)
	}

	_, err = fix.registry.Station(t.Context(), station)
	if !errors.Is(err, registry.ErrUnknownStation) {
		t.Fatalf("Station: %v, want ErrUnknownStation", err)
	}

	fix.add(t, registry.New(station))

	err = delivery.Release(t.Context()) // the lease ends
	if err != nil {
		t.Fatal(err)
	}

	fix.takeAll(t, oneMessage)

	_, err = fix.registry.Station(t.Context(), station)
	if err != nil {
		t.Errorf("the new station is gone: %v", err)
	}
}
