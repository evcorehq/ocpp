//go:build !unit && !integration

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/evcorehq/ocpp201j"
	adminpb "github.com/evcorehq/ocppapi/admin"
	commandpb "github.com/evcorehq/ocppapi/command"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Passwords of an OCPP 2.0.1 station, and the answers to their change.
const (
	oldPassword     = "Old-Password_2.0.1"
	refusedPassword = "Refused-Password:2.0.1"
	newPassword     = "New-Password|2.0.1"
	rejectedAnswer  = `{"setVariableResult":[{"attributeStatus":"Rejected",` +
		passwordVariable + `}]}`
	acceptedAnswer = `{"setVariableResult":[{"attributeStatus":"Accepted",` +
		passwordVariable + `}]}`
	passwordVariable = `"component":{"name":"SecurityCtrlr"},` +
		`"variable":{"name":"BasicAuthPassword"}`
)

// basicText returns the Authorization header of an OCPP 2.0.1 station, which
// sends its password as it is (A00.FR.205).
func basicText(password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString(
		[]byte(stationID+":"+password),
	)
}

// create201 adds the station on security profile 1, with a password of OCPP
// 2.0.1.
func (fix fixture) create201(t *testing.T, password string) {
	t.Helper()

	_, err := fix.admin.CreateStation(
		t.Context(), &adminpb.CreateStationRequest{
			StationId:          stationID,
			SecurityProfile:    basicAuth,
			AuthorizationKey:   nil,
			CertificateSubject: nil,
			BasicAuthPassword:  &password,
		},
	)
	if err != nil {
		t.Fatalf("CreateStation: %v", err)
	}
}

// setPassword is the SetVariablesRequest that changes the password (A01).
func setPassword(password string) *commandpb.SetVariablesRequest {
	return &commandpb.SetVariablesRequest{
		StationId: stationID,
		SetVariableData: []*types.SetVariableDataType{{
			AttributeType: types.
				AttributeEnumType_ATTRIBUTE_ENUM_TYPE_UNSPECIFIED,
			AttributeValue: password,
			Component: &types.ComponentType{
				Evse: nil, Name: "SecurityCtrlr", Instance: nil,
				CustomData: nil,
			},
			Variable: &types.VariableType{
				Name: "BasicAuthPassword", Instance: nil, CustomData: nil,
			},
			CustomData: nil,
		}},
		CustomData: nil,
	}
}

// networkSlot and networkTimeout fill a network profile.
const (
	networkSlot    = 1
	networkTimeout = 30
)

// setProfile is the SetNetworkProfileRequest with a security profile (A05).
func setProfile(profile int32) *commandpb.SetNetworkProfileRequest {
	return &commandpb.SetNetworkProfileRequest{
		StationId:         stationID,
		ConfigurationSlot: networkSlot,
		ConnectionData: &types.NetworkConnectionProfileType{
			Apn: nil, Identity: nil, BasicAuthPassword: nil,
			OcppVersion: types.
				OCPPVersionEnumType_OCPP_VERSION_ENUM_TYPE_OCPP20,
			OcppTransport: types.
				OCPPTransportEnumType_OCPP_TRANSPORT_ENUM_TYPE_JSON,
			OcppCsmsUrl:     "wss://csms.example/ocpp",
			MessageTimeout:  networkTimeout,
			SecurityProfile: profile,
			OcppInterface: types.
				OCPPInterfaceEnumType_OCPP_INTERFACE_ENUM_TYPE_WIRED0,
			Vpn:        nil,
			CustomData: nil,
		},
		CustomData: nil,
	}
}

// answered201 runs command while the station answers it with payload.
func (fix fixture) answered201(
	t *testing.T,
	payload string,
	command func(commandpb.CommandServiceClient) error,
) {
	t.Helper()

	results := make(chan error, oneAnswer)

	go func() {
		results <- command(commandpb.NewCommandServiceClient(fix.conn))
	}()

	parsed, err := ocpp201j.Parse([]byte(fix.sent(t)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	call, ok := parsed.(ocpp201j.Call)
	if !ok {
		t.Fatalf("sent %v, want a CALL", parsed)
	}

	reply, err := ocpp201j.NewCallResult(
		call.MessageId(), json.RawMessage(payload),
	)
	if err != nil {
		t.Fatalf("NewCallResult: %v", err)
	}

	data, err := reply.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}

	fix.frame(t, string(data))

	err = <-results
	if err != nil {
		t.Fatalf("command: %v", err)
	}
}

func (fix fixture) changePassword201(t *testing.T, password, answer string) {
	t.Helper()

	fix.answered201(t, answer,
		func(client commandpb.CommandServiceClient) error {
			_, err := client.SetVariables(
				context.Background(), setPassword(password),
			)

			return err //nolint:wrapcheck // the test shows it as it is
		},
	)
}

// The station that accepts a new BasicAuthPassword connects with it, and no
// longer with the old one (A01.FR.03). One that rejects it keeps the old one
// (A01.FR.04).
func TestCore201_ChangesPassword(t *testing.T) {
	t.Parallel()

	fix := newFixture201(t)
	fix.create201(t, oldPassword)

	got := fix.dial(t, basicText(oldPassword))
	if got.GetAccepted() == nil {
		t.Fatalf("ConnectResult %v, want accepted", got)
	}

	fix.changePassword201(t, refusedPassword, rejectedAnswer)
	fix.changePassword201(t, newPassword, acceptedAnswer)

	for _, wrong := range []string{oldPassword, refusedPassword} {
		wantRefused(t,
			fix.redial(t, basicText(wrong)), http.StatusUnauthorized,
		)
	}

	got = fix.redial(t, basicText(newPassword))
	if got.GetAccepted() == nil {
		t.Errorf("ConnectResult %v, want accepted with the new one", got)
	}
}

// A network profile with the security profile of the station changes no
// credentials. One with a higher profile opens a change: the station may
// still connect as before until it uses the new one (A05).
func TestCore201_NetworkProfileKeepsAccess(t *testing.T) {
	t.Parallel()

	const tlsBasicAuth = 2

	fix := newFixture201(t)
	fix.create201(t, oldPassword)
	fix.dial(t, basicText(oldPassword))

	for _, profile := range []int32{basicAuth, tlsBasicAuth} {
		fix.answered201(t, `{"status":"Accepted"}`,
			func(client commandpb.CommandServiceClient) error {
				_, err := client.SetNetworkProfile(
					context.Background(), setProfile(profile),
				)

				return err //nolint:wrapcheck // the test shows it
			},
		)
	}

	got := fix.dial(t, basicText(oldPassword))
	if got.GetAccepted() == nil {
		t.Errorf("ConnectResult %v, want accepted", got)
	}
}

// A password that the spec does not allow, and security profile 3 for a
// station without a certificate subject, are not sent.
func TestCore201_RefusesInvalidCredentials(t *testing.T) {
	t.Parallel()

	const clientCertificate = 3

	fix := newFixture201(t)
	fix.connect(t)

	client := commandpb.NewCommandServiceClient(fix.conn)

	_, password := client.SetVariables(t.Context(), setPassword("short"))
	_, profile := client.SetNetworkProfile(
		t.Context(), setProfile(clientCertificate),
	)

	for name, err := range map[string]error{
		"password": password, "profile": profile,
	} {
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v, want InvalidArgument", name, err)
		}
	}
}
