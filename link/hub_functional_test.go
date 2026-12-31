//go:build !unit && !integration

package link

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/ocppapi/gateway"
	"github.com/evcorehq/ocppcore/registry"
)

const (
	otherOperator   = "energia-sur"
	unknownOperator = "nobody"
)

// addOperator adds a second operator to the hub, with a station of the same
// identity as the one of the default operator.
func (fix fixture) addOperator(t *testing.T) fixture {
	t.Helper()

	operators, ok := fix.hub.Operators.(fakeOperators)
	if !ok {
		t.Fatal("the hub has other operators")
	}

	other := newFixture(t)
	other.broker, other.queue = fix.broker, fix.queue
	other.server.Queue, other.server.Replies = fix.queue, fix.server.Replies
	other.server.Operator = otherOperator
	operators[otherOperator] = other.server

	return other
}

// of returns msg for the operator with the slug.
func of(slug string, msg *gateway.GatewayMessage) *gateway.GatewayMessage {
	msg.OperatorSlug = slug

	return msg
}

// handleAt gives msg to the hub.
func (fix fixture) handleAt(t *testing.T, msg *gateway.GatewayMessage) {
	t.Helper()

	err := fix.hub.Handle(t.Context(), msg)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
}

// Two operators can have a station with the same identity. Neither connection
// closes the other one (docs/adr/0040).
func TestHub_SameIdentityTwice(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	other := fix.addOperator(t)

	fix.handleAt(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handleAt(t, of(otherOperator,
		connectMsg(station, newerConn, gatewayA, ocpp16)))

	for _, want := range []string{"", otherOperator} {
		answer := fix.next(t, gatewayA)
		if answer.GetOperatorSlug() != want ||
			answer.GetConnectResult().GetAccepted() == nil {
			t.Errorf("answer = %v, want accepted for %q", answer, want)
		}
	}

	fix.none(t)
	fix.wantMethods(t, opened+firstConn)
	other.wantMethods(t, opened+newerConn)

	// A frame reaches the engine of its own operator only.
	fix.handleAt(t, of(otherOperator,
		frameMsg(station, newerConn, gatewayA)))
	fix.wantMethods(t, opened+firstConn)
	other.wantMethods(t, opened+newerConn, framed+newerConn)
}

// A station of an operator that does not exist gets HTTP 404. It never falls
// back to the default operator.
func TestHub_UnknownOperator(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)

	fix.handleAt(t, of(unknownOperator,
		connectMsg(station, firstConn, gatewayA, ocpp16)))

	answer := fix.next(t, gatewayA)
	if answer.GetConnectResult().GetRefused().GetHttpStatus() !=
		statusNotFound || answer.GetOperatorSlug() != unknownOperator {
		t.Errorf("answer = %v, want 404 for %s", answer, unknownOperator)
	}

	fix.handleAt(t, of(unknownOperator,
		frameMsg(station, firstConn, gatewayA)))

	if got := fix.next(t, gatewayA).GetClose().GetCode(); got != closeNormal {
		t.Errorf("close code = %d, want %d", got, closeNormal)
	}

	fix.handleAt(t, of(unknownOperator, closedMsg(firstConn, gatewayA)))
	fix.none(t)
	fix.wantMethods(t)

	for _, bad := range []*gateway.GatewayMessage{
		envelope(station, firstConn, gatewayA),
		envelope("", firstConn, gatewayA),
	} {
		err := fix.hub.Handle(t.Context(), of(unknownOperator, bad))
		if !errors.Is(err, ErrBadMessage) {
			t.Errorf("Handle: %v, want ErrBadMessage", err)
		}
	}
}

// A gateway node that is gone ends the connections of every operator.
func TestHub_CheckNodeOfEveryOperator(t *testing.T) {
	t.Parallel()

	fix := newFixture(t)
	other := fix.addOperator(t)
	other.add(t, registry.New(otherOpen))

	fix.handleAt(t, connectMsg(station, firstConn, gatewayA, ocpp16))
	fix.handleAt(t, of(otherOperator,
		connectMsg(otherOpen, newerConn, gatewayA, ocpp16)))

	err := fix.hub.endGone(t.Context(), Node{
		ID: gatewayA, BootID: bootID, Age: NodeTimeout,
	})
	if err != nil {
		t.Fatalf("endGone: %v", err)
	}

	fix.wantMethods(t, opened+firstConn, closed+firstConn)
	other.wantMethods(t, opened+newerConn, closed+newerConn)
}

// hungNodes is the node table of a database that hangs.
type hungNodes struct {
	*MemoryNodes
}

func (hungNodes) Nodes(ctx context.Context) ([]Node, error) {
	<-ctx.Done()

	return nil, ctx.Err() //nolint:wrapcheck // The hub names the fault.
}

// No heartbeat is stored while the database hangs. A read that waits for it
// gives ages that are too high, so it is a fault.
func TestHub_CheckNodesOfHungDatabase(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		//nolint:exhaustruct_v5 // The hub reads only the nodes.
		hub := &Hub{Nodes: hungNodes{new(MemoryNodes)}}

		for name, read := range map[string]func(context.Context) error{
			"CheckNodes": hub.CheckNodes, "ReadNodes": hub.ReadNodes,
		} {
			began := time.Now()

			err := read(t.Context())
			if !errors.Is(err, context.DeadlineExceeded) ||
				time.Since(began) != nodesTimeout {
				t.Errorf("%s: %v after %v", name, err, time.Since(began))
			}
		}
	})
}
