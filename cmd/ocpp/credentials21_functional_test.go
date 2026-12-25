//go:build !unit && !integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/evcorehq/ocpp21j"
	adminpb "github.com/evcorehq/ocppapi/admin"
	commandpb "github.com/evcorehq/ocppapi/ocpp21/command"
	"github.com/evcorehq/ocppapi/ocpp21/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// create21 adds the station on security profile 1, with a password of OCPP
// 2.1.
func (fix fixture) create21(t *testing.T, password string) {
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

// setPassword21 is the SetVariablesRequest that changes the password (A01).
func setPassword21(password string) *commandpb.SetVariablesRequest {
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

// setProfile21 is the SetNetworkProfileRequest with a security profile (A05).
func setProfile21(profile int32) *commandpb.SetNetworkProfileRequest {
	return &commandpb.SetNetworkProfileRequest{
		StationId:         stationID,
		ConfigurationSlot: networkSlot,
		ConnectionData: &types.NetworkConnectionProfileType{
			Apn: nil,
			OcppVersion: types.
				OCPPVersionEnumType_OCPP_VERSION_ENUM_TYPE_OCPP21,
			OcppTransport: types.
				OCPPTransportEnumType_OCPP_TRANSPORT_ENUM_TYPE_JSON,
			OcppCsmsUrl:     "wss://csms.example/ocpp",
			MessageTimeout:  networkTimeout,
			SecurityProfile: profile,
			OcppInterface: types.
				OCPPInterfaceEnumType_OCPP_INTERFACE_ENUM_TYPE_WIRED0,
			Vpn:               nil,
			Identity:          nil,
			BasicAuthPassword: nil,
			CustomData:        nil,
		},
		CustomData: nil,
	}
}

// answered21 runs command while the station answers it with payload.
func (fix fixture) answered21(
	t *testing.T,
	payload string,
	command func(commandpb.CommandServiceClient) error,
) {
	t.Helper()

	results := make(chan error, oneAnswer)

	go func() {
		results <- command(commandpb.NewCommandServiceClient(fix.conn))
	}()

	parsed, err := ocpp21j.Parse([]byte(fix.sent(t)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	call, ok := parsed.(ocpp21j.Call)
	if !ok {
		t.Fatalf("sent %v, want a CALL", parsed)
	}

	reply, err := ocpp21j.NewCallResult(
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

func (fix fixture) changePassword21(t *testing.T, password, answer string) {
	t.Helper()

	fix.answered21(t, answer,
		func(client commandpb.CommandServiceClient) error {
			_, err := client.SetVariables(
				context.Background(), setPassword21(password),
			)

			return err //nolint:wrapcheck // the test shows it as it is
		},
	)
}

// The station that accepts a new BasicAuthPassword connects with it, and no
// longer with the old one (A01.FR.03). One that rejects it keeps the old one
// (A01.FR.04).
func TestCore21_ChangesPassword(t *testing.T) {
	t.Parallel()

	fix := newFixture21(t)
	fix.create21(t, oldPassword)

	got := fix.dial(t, basicText(oldPassword))
	if got.GetAccepted() == nil {
		t.Fatalf("ConnectResult %v, want accepted", got)
	}

	fix.changePassword21(t, refusedPassword, rejectedAnswer)
	fix.changePassword21(t, newPassword, acceptedAnswer)

	for _, wrong := range []string{oldPassword, refusedPassword} {
		wantRefused(t,
			fix.dial(t, basicText(wrong)), http.StatusUnauthorized,
		)
	}

	got = fix.dial(t, basicText(newPassword))
	if got.GetAccepted() == nil {
		t.Errorf("ConnectResult %v, want accepted with the new one", got)
	}
}

// A network profile with the security profile of the station changes no
// credentials. One with a higher profile opens a change: the station may
// still connect as before until it uses the new one (A05).
func TestCore21_NetworkProfileKeepsAccess(t *testing.T) {
	t.Parallel()

	const tlsBasicAuth = 2

	fix := newFixture21(t)
	fix.create21(t, oldPassword)
	fix.dial(t, basicText(oldPassword))

	for _, profile := range []int32{basicAuth, tlsBasicAuth} {
		fix.answered21(t, `{"status":"Accepted"}`,
			func(client commandpb.CommandServiceClient) error {
				_, err := client.SetNetworkProfile(
					context.Background(), setProfile21(profile),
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
func TestCore21_RefusesInvalidCredentials(t *testing.T) {
	t.Parallel()

	const clientCertificate = 3

	fix := newFixture21(t)
	fix.connect(t)

	client := commandpb.NewCommandServiceClient(fix.conn)

	_, password := client.SetVariables(t.Context(), setPassword21("short"))
	_, profile := client.SetNetworkProfile(
		t.Context(), setProfile21(clientCertificate),
	)

	for name, err := range map[string]error{
		"password": password, "profile": profile,
	} {
		if status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v, want InvalidArgument", name, err)
		}
	}
}
