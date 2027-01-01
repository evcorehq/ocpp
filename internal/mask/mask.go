// Package mask writes payloads for the traces, with every password, token and
// key shown as "***" ([ADR 0038]).
//
// It fails closed. What it cannot read, it does not show: [JSON] gives only the
// size of data that is not JSON, and [Arguments] hides every argument of a
// query that names a secret.
//
// [ADR 0038]: https://github.com/evcorehq/ocpp/blob/main/docs/adr/0038-payloads-in-traces.md
package mask

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Hidden stands in place of a secret.
const Hidden = "***"

// maxLength is the most bytes of one payload. The rest is cut: a frame can
// have 1 MiB, and a collector refuses a large span.
const maxLength = 16 << 10

// readToken is the variable of a TokenReader with the last token that it read,
// in lower case. That can be the PIN of a driver (OCPP 2.0.1 Part 2, appendix
// 3). It is no part of secretNames, because idToken and TokenType have it too.
const readToken = "token"

// cut ends a payload that was too long.
const cut = "…"

// hiddenInfo takes the place of the user and the password of a URL.
const hiddenInfo = "://" + Hidden + "@"

// keyField is the field with the name of a value in OCPP 1.6, and with the
// shared secret of a VPN in OCPP 2.
const keyField = "key"

// secretNames are the parts of a name that tell of a secret, in lower case and
// without separators. An idToken is not one: it names a driver, and the
// setting asks for it. Only a KeyCode is a secret, see hideKeyCode.
//
//nolint:gochecknoglobals // A constant list.
var secretNames = []string{
	"password", "passwd", "passphrase", "secret", "credential",
	"authorizationkey", "privatekey", "apikey", "accesstoken", "sharedkey",
	"simpin", "apitoken", "tokenhash", "vpnkey", "authtoken", "psk", "pwd",
}

var (
	// userInfo is the user and the password of a URL (RFC 3986, section 3.2).
	userInfo = regexp.MustCompile(`://[^\s"/?#]*@`)
	// looseInfo is the same for a password that breaks the RFC, because it
	// holds a slash that is not escaped. It ends at the last at sign.
	looseInfo = regexp.MustCompile(`://[^\s"]*@`)
	// signature is a parameter of a URL that gives access to a file.
	signature = regexp.MustCompile(
		`(?i)([?&][^=&\s]*(?:token|sig|signature|password|secret|key|` +
			`credential)[^=&\s]*=)[^&#\s"]*`,
	)
	// privateKey is a key in PEM.
	privateKey = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)
)

// JSON returns data with its secrets masked. The fields of each object come
// in the order of their names. For data that is not JSON it returns the size
// only.
func JSON(data []byte) string {
	masked, ok := maskJSON(data)
	if !ok {
		return fmt.Sprintf("[%d bytes that are not JSON]", len(data))
	}

	return shorten(masked)
}

// Arguments returns the arguments of a query with their secrets masked. It
// hides them all when the query names a column that holds a secret, or when an
// argument is the name of one: the value is then in another argument.
func Arguments(query string, arguments []any) []string {
	hidden := isSecret(query)
	shown := make([]string, len(arguments))

	for index, argument := range arguments {
		hidden = hidden || names(argument)
		shown[index] = shorten(render(argument))
	}

	if hidden {
		for index := range shown {
			shown[index] = Hidden
		}
	}

	return shown
}

// names reports whether argument is the name of a secret, or a list that has
// one.
func names(argument any) bool {
	switch value := argument.(type) {
	case string:
		return isSecretName(value)
	case []string:
		return slices.ContainsFunc(value, isSecretName)
	default:
		return false
	}
}

// isSecretName reports whether value is the name of a secret. JSON is no name:
// it is masked by its fields.
func isSecretName(value string) bool {
	return !json.Valid([]byte(value)) && hasSecretValue(value)
}

// render returns one argument of a query as text. It shows only the types that
// it can mask: for another one it gives the name of the type.
func render(argument any) string {
	switch value := argument.(type) {
	case nil:
		return "NULL"
	case string:
		return text(value)
	case []byte:
		return JSON(value)
	case json.RawMessage:
		return JSON(value)
	case time.Time:
		return value.Format(time.RFC3339Nano)
	case bool, int, int16, int32, int64, float32, float64:
		return fmt.Sprint(value)
	default:
		return renderList(argument)
	}
}

// renderList is render for the types that hold a list.
func renderList(argument any) string {
	switch value := argument.(type) {
	case []string:
		return list(value, text)
	case [][]byte:
		return list(value, JSON)
	case []json.RawMessage:
		return list(value, func(data json.RawMessage) string {
			return JSON(data)
		})
	default:
		return fmt.Sprintf("[%T]", argument)
	}
}

// list returns values as text, each one masked with show.
func list[T any](values []T, show func(T) string) string {
	shown := make([]string, len(values))
	for index, value := range values {
		shown[index] = show(value)
	}

	return "[" + strings.Join(shown, ", ") + "]"
}

// maskJSON masks JSON data. It reports false when data is not JSON.
func maskJSON(data []byte) (string, bool) {
	if !json.Valid(data) {
		return "", false
	}

	var value any

	// Numbers stay as the sender wrote them.
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	err := decoder.Decode(&value)
	if err != nil {
		return "", false
	}

	var masked strings.Builder

	encoder := json.NewEncoder(&masked)
	encoder.SetEscapeHTML(false)

	err = encoder.Encode(walk(value, false))
	if err != nil {
		return "", false
	}

	return strings.TrimSuffix(masked.String(), "\n"), true
}

// walk masks value. named is true inside an object that names a secret, whose
// values are then secrets.
func walk(value any, named bool) any {
	switch value := value.(type) {
	case map[string]any:
		return fields(value, named || namesSecret(value))
	case []any:
		for index := range value {
			value[index] = walk(value[index], named)
		}

		return value
	case string:
		return text(value)
	default:
		return value
	}
}

// fields masks the fields of one object. A boolean stays: it only tells whether
// there is a secret.
func fields(object map[string]any, named bool) map[string]any {
	// The key next to a password is the shared secret of a VPN (OCPP 2.0.1
	// Part 2, VPNType).
	if hasPassword(object) {
		object[keyField] = Hidden
	}

	for name, value := range object {
		_, isBool := value.(bool)
		holdsValue := named && strings.Contains(plain(name), "value")

		switch {
		case isSecret(name) && !isBool, holdsValue && isLeaf(value):
			object[name] = Hidden
		default:
			object[name] = walk(value, named)
		}

		// After walk, for which the key can be the name of a secret.
		hideVPNKey(name, value)
	}

	hideKeyCode(object)
	openSigned(object)

	return object
}

// signedField is the field of a signed message with its payload.
const signedField = "payload"

// openSigned shows the payload of a signed message as masked JSON: a JWS has it
// in base64url (OCPP 2.0.1 and 2.1 Part 4, section 7.1). It hides one that it
// cannot read, and the signature, with which anyone can find a short PIN.
func openSigned(object map[string]any) {
	payload, isText := object[signedField].(string)
	if !isText || !isSigned(object) {
		return
	}

	for _, name := range []string{"signature", "signatures"} {
		if _, found := object[name]; found {
			object[name] = Hidden
		}
	}

	object[signedField] = Hidden

	decoded, err := base64.RawURLEncoding.DecodeString(
		strings.TrimRight(payload, "="),
	)
	if err != nil {
		return
	}

	masked, ok := maskJSON(decoded)
	if ok {
		object[signedField] = json.RawMessage(masked)
	}
}

// isSigned reports whether object has a field of a JWS beside its payload.
func isSigned(object map[string]any) bool {
	for _, name := range []string{"protected", "signature", "signatures"} {
		if _, found := object[name]; found {
			return true
		}
	}

	return false
}

// hideKeyCode hides the idToken of an IdTokenType with the type KeyCode, the
// PIN of a driver: "The Charging Station or CSMS SHALL NOT show the IdToken in
// any logging" (OCPP 2.0.1 and 2.1 Part 2, C04.FR.04). In the APIs of OCPP
// 2.0.1 the type is ID_TOKEN_ENUM_TYPE_KEY_CODE. The additionalIdToken of an
// AdditionalInfoType can hold a PIN too: its type is free text.
func hideKeyCode(object map[string]any) {
	kind, isText := object["type"].(string)
	if !isText || !strings.HasSuffix(plain(kind), "keycode") {
		return
	}

	for name := range object {
		if strings.HasSuffix(plain(name), "idtoken") {
			object[name] = Hidden
		}
	}
}

// hideVPNKey hides the shared secret in value when name is the one of a VPN.
// The message can break the spec and have no password beside it.
func hideVPNKey(name string, value any) {
	settings, ok := value.(map[string]any)
	if !ok || plain(name) != "vpn" {
		return
	}

	if _, hasKey := settings[keyField]; hasKey {
		settings[keyField] = Hidden
	}
}

// hasPassword reports whether object has a key and a password.
func hasPassword(object map[string]any) bool {
	_, hasKey := object[keyField]
	_, hasPassword := object["password"]

	return hasKey && hasPassword
}

// isLeaf reports whether value is one value, not a list or an object.
func isLeaf(value any) bool {
	switch value.(type) {
	case string, json.Number:
		return true
	default:
		return false
	}
}

// namesSecret reports whether object has the name of a secret, and so its
// value: {"key": "AuthorizationKey", "value": …} in OCPP 1.6, and {"variable":
// {"name": "BasicAuthPassword"}, "attributeValue": …} in OCPP 2.
func namesSecret(object map[string]any) bool {
	for field, value := range object {
		if isNameField(field) && isSecretText(value) {
			return true
		}
	}

	return false
}

// isNameField reports whether field holds the name of the value next to it.
func isNameField(field string) bool {
	switch plain(field) {
	case keyField, "name", "variable", "variablename":
		return true
	default:
		return false
	}
}

// isSecretText reports whether value is the name of a secret, or an object
// with such a name.
func isSecretText(value any) bool {
	switch value := value.(type) {
	case string:
		return hasSecretValue(value)
	case map[string]any:
		return namesSecret(value)
	default:
		return false
	}
}

// text masks a string. A string that holds JSON, such as a frame that waits in
// a session, is masked as JSON.
func text(value string) string {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		masked, ok := maskJSON([]byte(trimmed))
		if ok {
			return masked
		}
	}

	if privateKey.MatchString(value) {
		return Hidden
	}

	// A password can look like a parameter, and a parameter can hold an at
	// sign, at which looseInfo would end.
	value = userInfo.ReplaceAllString(value, hiddenInfo)
	value = signature.ReplaceAllString(value, "${1}"+Hidden)

	return looseInfo.ReplaceAllString(value, hiddenInfo)
}

// isSecret reports whether name tells of a secret.
func isSecret(name string) bool {
	name = plain(name)

	for _, part := range secretNames {
		if strings.Contains(name, part) {
			return true
		}
	}

	return false
}

// hasSecretValue reports whether the setting or variable called name has a
// secret value.
func hasSecretValue(name string) bool {
	return isSecret(name) || plain(name) == readToken
}

// plain returns name in lower case, without the separators that JSON, SQL and
// the vendors of stations put in names.
func plain(name string) string {
	return strings.NewReplacer("_", "", "-", "", ".", "", " ", "").
		Replace(strings.ToLower(name))
}

// shorten cuts masked at maxLength, between two characters.
func shorten(masked string) string {
	if len(masked) <= maxLength {
		return masked
	}

	end := maxLength
	for !utf8.RuneStart(masked[end]) {
		end--
	}

	return masked[:end] + cut
}
