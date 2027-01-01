//go:build !unit && !integration

package main

import (
	"fmt"
	"testing"

	"github.com/evcorehq/ocpp/link"
	"github.com/evcorehq/ocpp/operator"
	"github.com/evcorehq/ocppcore/engine"
	"github.com/evcorehq/ocppqueue/memory"
	"github.com/evcorehq/ocppsecurity"
)

// OCPP 2.0.1 and 2.1 without security are no valid implementation (Part 2,
// section A 1.3), so only the setting for labs allows security profile 0. OCPP
// 1.6 is valid without security (docs/adr/0047).
func TestCore_SecurityProfile0(t *testing.T) {
	t.Parallel()

	const (
		none  = ocppsecurity.ProfileNone
		basic = ocppsecurity.ProfileBasic
	)

	for given, want := range map[profileRequest]bool{
		{engine.OCPP16, none, false}:   true,
		{engine.OCPP201, none, false}:  false,
		{engine.OCPP21, none, false}:   false,
		{engine.OCPP201, none, true}:   true,
		{engine.OCPP21, none, true}:    true,
		{engine.OCPP201, basic, false}: true,
		{engine.OCPP21, basic, false}:  true,
	} {
		t.Run(fmt.Sprintf("%+v", given), func(t *testing.T) {
			t.Parallel()

			if got := given.allowed(t); got != want {
				t.Errorf("AllowsProfile = %t, want %t", got, want)
			}
		})
	}
}

// profileRequest is a station that connects with a security profile to a core
// with the setting for labs, or without it.
type profileRequest struct {
	subprotocol string
	profile     ocppsecurity.Profile
	lab         bool
}

func (r profileRequest) allowed(t *testing.T) bool {
	t.Helper()

	config := memoryConfig(memory.NewBroker().Open())
	config.AllowProfile0 = r.lab
	composed := newCore(config)

	_, err := composed.services(t.Context())
	if err != nil {
		t.Fatalf("services: %v", err)
	}

	engines := composed.operators.cores[operator.DefaultID].link.Engines

	return engines[r.subprotocol].AllowsProfile(t.Context(), link.Conn{
		StationID: stationID, ConnectionID: connID, GatewayID: gatewayID,
		BootID: nodeBoot, Subprotocol: r.subprotocol,
		PendingProfile: ocppsecurity.ProfileNone,
	}, r.profile)
}
