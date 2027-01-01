//go:build !functional && !integration

package mask_test

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/ocpp/internal/mask"
)

// password is a secret that no output may hold.
const password = "PASSWORD-7"

// Each payload keeps its data and loses its secret, whatever the version puts
// it in.
func TestJSON(t *testing.T) {
	t.Parallel()

	tests := jsonTests()
	maps.Copy(tests, looseTests())

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := mask.JSON([]byte(test.data))
			if got != test.want {
				t.Errorf("got  %s\nwant %s", got, test.want)
			}
		})
	}
}

// jsonTest is a payload and what the traces show of it.
type jsonTest struct{ data, want string }

//nolint:funlen // One list of cases.
func jsonTests() map[string]jsonTest {
	return map[string]jsonTest{
		"no secret": {
			`{"idTag":"TAG1","meterStart":12345678901234567890}`,
			`{"idTag":"TAG1","meterStart":12345678901234567890}`,
		},
		"idToken is no secret": {
			`{"idToken":{"idToken":"TAG1","type":"ISO14443"}}`,
			`{"idToken":{"idToken":"TAG1","type":"ISO14443"}}`,
		},
		"field": {
			`{"stationId":"CP001","basicAuthPassword":"PASSWORD-7"}`,
			`{"basicAuthPassword":"***","stationId":"CP001"}`,
		},
		"token of an operator": {
			`{"apiToken":"PASSWORD-7","operator":{"slug":"acme"}}`,
			`{"apiToken":"***","operator":{"slug":"acme"}}`,
		},
		"flag about a secret": {
			`{"hasAuthorizationKey":true}`, `{"hasAuthorizationKey":true}`,
		},
		"variable VpnKey of 2.1": {
			`{"attributeValue":"PASSWORD-7","variable":{"name":"VpnKey"}}`,
			`{"attributeValue":"***","variable":{"name":"VpnKey"}}`,
		},
		"ChangeConfiguration of 1.6": {
			`{"key":"AuthorizationKey","value":"PASSWORD-7"}`,
			`{"key":"AuthorizationKey","value":"***"}`,
		},
		"GetConfiguration of 1.6": {
			`{"configurationKey":[{"key":"WifiPassword","readonly":false,` +
				`"value":"PASSWORD-7"},{"key":"Interval","value":"5"}]}`,
			`{"configurationKey":[{"key":"WifiPassword","readonly":false,` +
				`"value":"***"},{"key":"Interval","value":"5"}]}`,
		},
		"SetVariables of 2.0.1": {
			`{"setVariableData":[{"attributeValue":"PASSWORD-7",` +
				`"component":{"name":"SecurityCtrlr"},` +
				`"variable":{"name":"BasicAuthPassword"}}]}`,
			`{"setVariableData":[{"attributeValue":"***",` +
				`"component":{"name":"SecurityCtrlr"},` +
				`"variable":{"name":"BasicAuthPassword"}}]}`,
		},
		"NotifyReport of 2.0.1": {
			`{"variable":{"name":"BasicAuthPassword"},` +
				`"variableAttribute":[{"type":"Actual","value":"PASSWORD-7"}]}`,
			`{"variable":{"name":"BasicAuthPassword"},` +
				`"variableAttribute":[{"type":"Actual","value":"***"}]}`,
		},
		"SetNetworkProfile of 2.0.1": {
			`{"apn":{"apnPassword":"PASSWORD-7","simPin":1234},` +
				`"vpn":{"key":"PASSWORD-7","password":"PASSWORD-7"}}`,
			`{"apn":{"apnPassword":"***","simPin":"***"},` +
				`"vpn":{"key":"***","password":"***"}}`,
		},
		"frame in a session": {
			`{"outbox":["[2,\"1\",\"ChangeConfiguration\",{\"key\":` +
				`\"AuthorizationKey\",\"value\":\"PASSWORD-7\"}]"]}`,
			`{"outbox":["[2,\"1\",\"ChangeConfiguration\",{\"key\":` +
				`\"AuthorizationKey\",\"value\":\"***\"}]"]}`,
		},
		"URL": {
			`{"location":"ftp://user:PASSWORD-7@host/a?x=1&sig=PASSWORD-7"}`,
			`{"location":"ftp://***@host/a?x=1&sig=***"}`,
		},
		"private key": {
			`{"data":"-----BEGIN EC PRIVATE KEY-----\nPASSWORD-7"}`,
			`{"data":"***"}`,
		},
		"not JSON": {
			`{"password":"PASSWORD-7"`, `[24 bytes that are not JSON]`,
		},
	}
}

// looseTests are payloads that break a rule, and still show no secret.
func looseTests() map[string]jsonTest {
	return map[string]jsonTest{
		"password of a URL that is not escaped": {
			`{"location":"ftp://user:PASS/WORD-7@PASSWORD-7@host/a b@c"}`,
			`{"location":"ftp://***@host/a b@c"}`,
		},
		"password that looks like a parameter": {
			`{"location":"ftp://user:PASSWORD-7&sig=PASSWORD-7@host/a"}`,
			`{"location":"ftp://***@host/a"}`,
		},
		"parameter with an at sign": {
			`{"location":"https://host/a?password=PASSWORD-7@PASSWORD-7"}`,
			`{"location":"https://host/a?password=***"}`,
		},
		"VPN with the name of a secret": {
			`{"vpn":{"key":"AuthorizationKey","value":"PASSWORD-7"}}`,
			`{"vpn":{"key":"***","value":"***"}}`,
		},
		"PIN of a driver": {
			`[{"idToken":{"idToken":"482913","type":"keycode"}},` +
				`{"idToken":{"idToken":"482913",` +
				`"type":"ID_TOKEN_ENUM_TYPE_KEY_CODE"}},` +
				`{"idToken":{"idToken":"A1B2","type":"ISO14443"}}]`,
			`[{"idToken":{"idToken":"***","type":"keycode"}},` +
				`{"idToken":{"idToken":"***",` +
				`"type":"ID_TOKEN_ENUM_TYPE_KEY_CODE"}},` +
				`{"idToken":{"idToken":"A1B2","type":"ISO14443"}}]`,
		},
		"PIN of a driver as additional information": {
			`{"idToken":{"idToken":"A1B2","type":"Central","additionalInfo":` +
				`[{"additionalIdToken":"482913","type":"KeyCode"}]}}`,
			`{"idToken":{"additionalInfo":` +
				`[{"additionalIdToken":"***","type":"KeyCode"}],` +
				`"idToken":"A1B2","type":"Central"}}`,
		},
		"VPN without a password": {
			`{"vpn":{"key":"PASSWORD-7","server":"vpn.example.com"}}`,
			`{"vpn":{"key":"***","server":"vpn.example.com"}}`,
		},
		// C04.FR.04. The type of the token can be in another message.
		"token that a reader read": {
			`[{"actualValue":"482913","component":{"name":"TokenReader"},` +
				`"variable":{"name":"Token"}},` +
				`{"actualValue":"KeyCode","variable":{"name":"TokenType"}}]`,
			`[{"actualValue":"***","component":{"name":"TokenReader"},` +
				`"variable":{"name":"Token"}},` +
				`{"actualValue":"KeyCode","variable":{"name":"TokenType"}}]`,
		},
		"keys of a vendor": {
			`[{"key":"AuthToken","value":"PASSWORD-7"},` +
				`{"key":"WifiPSK","value":"PASSWORD-7"},` +
				`{"key":"WifiPwd","value":"PASSWORD-7"}]`,
			`[{"key":"AuthToken","value":"***"},` +
				`{"key":"WifiPSK","value":"***"},` +
				`{"key":"WifiPwd","value":"***"}]`,
		},
		"JSON after a blank": {
			`{"data":" {\"password\":\"PASSWORD-7\"}"}`,
			`{"data":"{\"password\":\"***\"}"}`,
		},
	}
}

// A signed message has its payload in base64url (Part 4, section 7.1). It shows
// as masked JSON, or not at all. The signature is hidden too: with it, anyone
// can find a short PIN by trying them all.
func TestJSON_signed(t *testing.T) {
	t.Parallel()

	const pin = `{"idToken":{"idToken":"482913","type":"KeyCode"}}`

	encoded := base64.RawURLEncoding.EncodeToString([]byte(pin))

	for name, test := range map[string]jsonTest{
		"one signature": {
			`{"payload":"` + encoded + `","protected":"e30","signature":"abc"}`,
			`{"payload":{"idToken":{"idToken":"***","type":"KeyCode"}},` +
				`"protected":"e30","signature":"***"}`,
		},
		"padding and a list": {
			`{"payload":"` + encoded + `==","signatures":[{"signature":"a"}]}`,
			`{"payload":{"idToken":{"idToken":"***","type":"KeyCode"}},` +
				`"signatures":"***"}`,
		},
		"no base64url": {
			`{"payload":"!` + encoded + `","protected":"e30"}`,
			`{"payload":"***","protected":"e30"}`,
		},
		"no JSON": {
			`{"payload":"eA","protected":"e31"}`,
			`{"payload":"***","protected":"e31"}`,
		},
		"not signed": {
			`{"payload":"text","topic":"x"}`, `{"payload":"text","topic":"x"}`,
		},
	} {
		if got := mask.JSON([]byte(test.data)); got != test.want {
			t.Errorf("%s:\ngot  %s\nwant %s", name, got, test.want)
		}
	}
}

// A long payload is cut between two characters.
func TestJSON_Long(t *testing.T) {
	t.Parallel()

	const limit = 16 << 10

	got := mask.JSON([]byte(`"` + strings.Repeat("é", limit) + `"`))
	if len(got) > limit+len("…") || !strings.HasSuffix(got, "é…") {
		t.Errorf("length = %d, want a cut after a whole character", len(got))
	}
}

// The arguments of a query show, unless the query or one of them names a
// secret: then all are hidden.
func TestArguments(t *testing.T) {
	t.Parallel()

	const (
		allHidden   = "*** ***"
		connector   = 7
		secretField = `{"password":"PASSWORD-7"}`
		insert      = "INSERT INTO device_variable VALUES ($1, $2)"
	)

	for name, test := range map[string]struct {
		query     string
		want      string
		arguments []any
	}{
		"shown": {
			insert, `CP001 7 NULL {"idTag":"TAG1"} [3 bytes that are not JSON]`,
			[]any{
				"CP001", connector, nil,
				[]byte(`{"idTag":"TAG1"}`), []byte("\x01ab"),
			},
		},
		"secret column": {
			"UPDATE station SET authorization_key_hash = $1", allHidden,
			[]any{password, "CP001"},
		},
		"token column": {
			"UPDATE operator SET token_hash = $1", allHidden,
			[]any{password, "acme"},
		},
		"secret name": {insert, allHidden, []any{"WifiPassword", password}},
		"secret name in a list": {
			insert, allHidden,
			[]any{
				[]string{"Interval", "WifiPassword"}, []string{"5", password},
			},
		},
		"lists": {
			insert, `[a, {"password":"***"}] [{"password":"***"}] ` +
				`[{"password":"***"}] {"password":"***"}`,
			[]any{
				[]string{"a", secretField},
				[][]byte{[]byte(secretField)},
				[]json.RawMessage{json.RawMessage(secretField)},
				json.RawMessage(secretField),
			},
		},
		"time": {insert, "0001-01-01T00:00:00Z true", []any{
			time.Time{}, true,
		}},
		"no text": {insert, "[chan int]", []any{make(chan int)}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := strings.Join(mask.Arguments(test.query, test.arguments), " ")
			if got != test.want {
				t.Errorf("got %s, want %s", got, test.want)
			}
		})
	}
}
