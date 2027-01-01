//go:build !unit && !functional

package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/evcorehq/ocppapi/gateway"
	decider16 "github.com/evcorehq/ocppapi/ocpp16/decider"
	types16 "github.com/evcorehq/ocppapi/ocpp16/types"
	decider201 "github.com/evcorehq/ocppapi/ocpp201/decider"
	messages201 "github.com/evcorehq/ocppapi/ocpp201/messages"
	types201 "github.com/evcorehq/ocppapi/ocpp201/types"
	decider21 "github.com/evcorehq/ocppapi/ocpp21/decider"
	messages21 "github.com/evcorehq/ocppapi/ocpp21/messages"
	types21 "github.com/evcorehq/ocppapi/ocpp21/types"
	"github.com/evcorehq/ocppapi/openapi"
	"github.com/evcorehq/ocppapi/specjson"
	"github.com/evcorehq/ocppqueue/memory"
	"github.com/evcorehq/testkit/testdb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	restNode = "gateway-rest"
	// commandPath is in the path of each operation of the Command API.
	commandPath = "/commands/"
	stationPath = "/v1/stations/{stationId}"
	eventsPath  = "/v1/events"
	noBody      = ""
	emptyBody   = "{}"
	// idParameter is the parameter of a path that names the station.
	idParameter = "{stationId}"
	putStation  = "PUT " + stationPath
	quote       = `"`
	get         = "GET "
	// requestSuffix ends the name of each request message.
	requestSuffix = "Request"
	// typePart, idPart and actionPart are places in the array of a CALL.
	typePart   = 0
	idPart     = 1
	actionPart = 2
	// connections is how many times the station connects.
	connections = 1
	// deciderSetting is the setting of the address of the CSMS.
	deciderSetting = "OCPP_DECIDER_ADDRESS"
	// profile0Setting is the setting that allows stations without security.
	profile0Setting = "OCPP_ALLOW_SECURITY_PROFILE_0"
	// bootInterval is the heartbeat interval in seconds.
	bootInterval = 300
)

// accepting16 is a CSMS that accepts the station and its transactions.
type accepting16 struct {
	decider16.UnimplementedDeciderServiceServer
}

func (accepting16) BootNotification(
	context.Context, *decider16.BootNotificationRequest,
) (*decider16.BootNotificationResponse, error) {
	answer := new(decider16.BootNotificationResponse)
	answer.Status = types16.RegistrationStatus_REGISTRATION_STATUS_ACCEPTED
	answer.Interval = bootInterval

	return answer, nil
}

func (accepting16) StartTransaction(
	context.Context, *decider16.StartTransactionRequest,
) (*decider16.StartTransactionResponse, error) {
	answer := new(decider16.StartTransactionResponse)
	answer.IdTagInfo = new(types16.IdTagInfo)
	answer.IdTagInfo.Status = types16.
		AuthorizationStatus_AUTHORIZATION_STATUS_ACCEPTED

	return answer, nil
}

// accepting201 is a CSMS that accepts the station and its transactions.
type accepting201 struct {
	decider201.UnimplementedDeciderServiceServer
}

func (accepting201) BootNotification(
	context.Context, *decider201.BootNotificationRequest,
) (*decider201.BootNotificationResponse, error) {
	answer := new(decider201.BootNotificationResponse)
	answer.Status = types201.
		RegistrationStatusEnumType_REGISTRATION_STATUS_ENUM_TYPE_ACCEPTED
	answer.Interval = bootInterval

	return answer, nil
}

func (accepting201) TransactionEvent(
	context.Context, *decider201.TransactionEventRequest,
) (*decider201.TransactionEventResponse, error) {
	info := new(types201.IdTokenInfoType)
	info.Status = types201.
		AuthorizationStatusEnumType_AUTHORIZATION_STATUS_ENUM_TYPE_ACCEPTED

	answer := new(decider201.TransactionEventResponse)
	answer.Response = new(messages201.TransactionEventResponse)
	answer.Response.IdTokenInfo = info

	return answer, nil
}

// accepting21 is a CSMS that accepts the station and its transactions.
type accepting21 struct {
	decider21.UnimplementedDeciderServiceServer
}

func (accepting21) BootNotification(
	context.Context, *decider21.BootNotificationRequest,
) (*decider21.BootNotificationResponse, error) {
	answer := new(decider21.BootNotificationResponse)
	answer.Status = types21.
		RegistrationStatusEnumType_REGISTRATION_STATUS_ENUM_TYPE_ACCEPTED
	answer.Interval = bootInterval

	return answer, nil
}

func (accepting21) TransactionEvent(
	context.Context, *decider21.TransactionEventRequest,
) (*decider21.TransactionEventResponse, error) {
	info := new(types21.IdTokenInfoType)
	info.Status = types21.
		AuthorizationStatusEnumType_AUTHORIZATION_STATUS_ENUM_TYPE_ACCEPTED

	answer := new(decider21.TransactionEventResponse)
	answer.Response = new(messages21.TransactionEventResponse)
	answer.Response.IdTokenInfo = info

	return answer, nil
}

// serveAccepting serves the Decider of every version, and returns its address.
func serveAccepting(t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", anyPort)
	if err != nil {
		t.Fatal(err)
	}

	server := grpc.NewServer()
	decider16.RegisterDeciderServiceServer(server, new(accepting16))
	decider201.RegisterDeciderServiceServer(server, new(accepting201))
	decider21.RegisterDeciderServiceServer(server, new(accepting21))

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(server.Stop)

	return listener.Addr().String()
}

// restCommand is a command and the answer of the station.
type restCommand struct {
	// request is the body of the REST request.
	request string
	// answer is the payload of the CALLRESULT.
	answer string
}

// speaker is a station of one OCPP version.
type speaker struct {
	// commands has each command that the version has.
	commands map[string]restCommand
	// reports are the CALLs of the station, a BootNotification first.
	reports     []string
	subprotocol string
	// transaction is the id of the transaction in the reports, and
	// transactionID the field that shows it.
	transaction, transactionID string
	// hasVariables is false for OCPP 1.6, which has no device model.
	hasVariables bool
	// renamed has the name in the version of each command that OCPP 2.x
	// renamed.
	renamed map[string]string
}

// restRig is a running core with one station, and a client of its REST API.
type restRig struct {
	speaker

	node testNode
	// called holds each operation that the test called, as "METHOD path".
	called  map[string]bool
	answers map[string]string
	// schemas are the schemas of the OpenAPI document.
	schemas map[string]schema
	address string
}

// reference names a schema of the OpenAPI document.
type reference struct {
	Ref string `json:"$ref"`
}

// operation is a part of an operation of the OpenAPI document.
type operation struct {
	ID        string              `json:"operationId"`
	Responses map[string]response `json:"responses"`
}

// response is a response of an operation.
type response struct {
	Content map[string]media `json:"content"`
}

type media struct {
	Schema schema `json:"schema"`
}

type schema struct {
	reference

	Required []string `json:"required"`

	// Properties has the schema of a line of a stream, as result.
	Properties map[string]reference `json:"properties"`
}

// document is the part of the OpenAPI document that the test reads.
type document struct {
	Paths      map[string]map[string]operation `json:"paths"`
	Components components                      `json:"components"`
}

type components struct {
	Schemas map[string]schema `json:"schemas"`
}

func readDocument(t *testing.T) document {
	t.Helper()

	var found document

	err := json.Unmarshal(openapi.Document(), &found)
	if err != nil {
		t.Fatal(err)
	}

	return found
}

// operations returns the operations of the OpenAPI document, by "METHOD path".
func operations(t *testing.T) map[string]operation {
	t.Helper()

	found := make(map[string]operation)

	for path, methods := range readDocument(t).Paths {
		for method, given := range methods {
			found[strings.ToUpper(method)+" "+path] = given
		}
	}

	return found
}

// samples returns the commands of an OCPP 2.x version. The payloads in folder
// have every field of the spec.
func samples(t *testing.T, folder string) map[string]restCommand {
	t.Helper()

	found := make(map[string]restCommand)

	for name, given := range operations(t) {
		if !strings.Contains(name, commandPath) {
			continue
		}

		request, known := sample(t, folder, given.ID+requestSuffix)
		if !known {
			continue
		}

		if legal, changed := legal2()[given.ID]; changed {
			request = legal
		}

		answer, _ := sample(t, folder, given.ID+"Response")
		found[given.ID] = restCommand{request: request, answer: answer}
	}

	return found
}

// sample returns the payload of a message, and false if the version does not
// have the message. It has every field of the spec.
func sample(t *testing.T, folder, message string) (string, bool) {
	t.Helper()

	//nolint:gosec // a file of this module
	text, err := os.ReadFile(filepath.Join(
		"..", "..", folder, "testdata", "payloads", message+".json",
	))
	if os.IsNotExist(err) {
		return "", false
	}

	if err != nil {
		t.Fatal(err)
	}

	var (
		kinds struct {
			Full json.RawMessage `json:"full"`
		}
		line bytes.Buffer
	)

	err = json.Unmarshal(text, &kinds)
	if err != nil {
		t.Fatal(err)
	}

	err = json.Compact(&line, kinds.Full)
	if err != nil {
		t.Fatal(err)
	}

	return line.String(), true
}

// station2 is a station of an OCPP 2.x version, which reports every field that
// the Data API gives.
func station2(t *testing.T, folder, subprotocol, transaction string) speaker {
	t.Helper()

	actions := []string{
		"BootNotification", "StatusNotification", "NotifyReport",
		"TransactionEvent",
	}
	reports := make([]string, noMessages, len(actions))

	for _, action := range actions {
		payload, _ := sample(t, folder, action+requestSuffix)
		reports = append(reports,
			`[2,"`+action+`","`+action+`",`+payload+`]`)
	}

	return speaker{
		commands:      samples(t, folder),
		reports:       reports,
		subprotocol:   subprotocol,
		transaction:   transaction,
		transactionID: `"transactionId":"` + transaction + quote,
		hasVariables:  true,
		renamed:       nil,
	}
}

// send sends a message of the station to the core.
func (r restRig) send(t *testing.T, message *gateway.GatewayMessage) {
	t.Helper()

	message.OperatorSlug = gateway.DefaultOperator
	message.StationId = restartStation
	message.ConnectionId = restartConnection
	message.Subprotocol = r.subprotocol

	r.node.publish(t, message)
}

func (r restRig) frame(t *testing.T, text string) {
	t.Helper()

	data := new(gateway.Frame)
	data.Data = []byte(text)
	data.ReceivedAt = timestamppb.Now()

	message := new(gateway.GatewayMessage)
	message.Body = &gateway.GatewayMessage_Frame{Frame: data}
	r.send(t, message)
}

// connect connects the station and sends its reports.
func (r restRig) connect(t *testing.T) {
	t.Helper()

	offer := new(gateway.Connect)
	offer.Subprotocols = []string{r.subprotocol}

	message := new(gateway.GatewayMessage)
	message.Body = &gateway.GatewayMessage_Connect{Connect: offer}
	r.send(t, message)

	result := r.node.receive(t).GetConnectResult()
	if result.GetAccepted() == nil {
		t.Fatalf("ConnectResult: %v, want accepted", result)
	}

	for _, report := range r.reports {
		r.frame(t, report)

		answer := string(r.node.receive(t).GetSend().GetData())
		if !strings.HasPrefix(answer, "[3,") {
			t.Fatalf("%s\ngot %s, want a CALLRESULT", report, answer)
		}
	}
}

// answerCall answers the next CALL of the core, which must be action, with
// payload.
func (r restRig) answerCall(t *testing.T, action, payload string) {
	t.Helper()

	var parts []json.RawMessage

	text := r.node.receive(t).GetSend().GetData()

	err := json.Unmarshal(text, &parts)
	if err != nil || string(parts[typePart]) != "2" {
		t.Fatalf("sent %s, want a CALL: %v", text, err)
	}

	if sent := string(parts[actionPart]); sent != quote+action+quote {
		t.Errorf("sent %s, want %s", sent, action)
	}

	r.frame(t, `[3,`+string(parts[idPart])+`,`+payload+`]`)
}

// open sends a REST request. values are the values of the path parameters.
func (r restRig) open(
	ctx context.Context, t *testing.T, name, body string, values ...string,
) *http.Response {
	t.Helper()

	r.called[name] = true
	method, path, _ := strings.Cut(name, " ")

	request, err := http.NewRequestWithContext(
		ctx, method,
		"http://"+r.address+strings.NewReplacer(values...).Replace(path),
		strings.NewReader(body),
	)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Authorization", "Bearer "+apiToken)

	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	return answer
}

// do sends a REST request, and returns the status and the body.
func (r restRig) do(
	t *testing.T, name, body string, values ...string,
) (int, []byte) {
	t.Helper()

	answer := r.open(t.Context(), t, name, body, values...)
	defer answer.Body.Close() //nolint:errcheck // the body is read

	text, err := io.ReadAll(answer.Body)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	return answer.StatusCode, text
}

// want sends a REST request that must succeed. The answer must be the message
// that the OpenAPI document names.
func (r restRig) want(
	t *testing.T, name, body string, values ...string,
) []byte {
	t.Helper()

	status, text := r.do(t, name, body, values...)
	if status != http.StatusOK {
		t.Errorf("%s %s: %d %s, want 200", name, body, status, text)

		return text
	}

	r.checkAnswer(t, name, text)

	return text
}

// checkAnswer reads an answer as the message that the OpenAPI document names.
func (r restRig) checkAnswer(t *testing.T, name string, text []byte) {
	t.Helper()

	// "#/components/schemas/admin.GetStationResponse"
	_, schema, _ := strings.Cut(r.answers[name], "schemas/")
	service, message, _ := strings.Cut(schema, ".")

	kind, err := protoregistry.GlobalTypes.FindMessageByName(
		protoreflect.FullName("ocppapi." + service + ".v1." + message),
	)
	if err != nil {
		t.Fatalf("%s: schema %q: %v", name, schema, err)
	}

	err = specjson.Unmarshal(text, kind.New().Interface())
	if err != nil {
		t.Errorf("%s: %s is no %s: %v", name, text, schema, err)
	}

	missing := missingFields(t, text, r.schemas[schema].Required)
	if missing != "" {
		t.Errorf("%s: %s has no %s", name, text, missing)
	}
}

// missingFields returns the names of required that the object text does not
// have.
func missingFields(t *testing.T, text []byte, required []string) string {
	t.Helper()

	var fields map[string]json.RawMessage

	err := json.Unmarshal(text, &fields)
	if err != nil {
		t.Fatal(err)
	}

	missing := slices.DeleteFunc(
		slices.Clone(required),
		func(name string) bool {
			_, has := fields[name]

			return has
		},
	)

	return strings.Join(missing, ", ")
}

// refused sends a request that the OCPP version of the station does not have.
func (r restRig) refused(t *testing.T, name, body string) {
	t.Helper()

	var got struct {
		Code codes.Code `json:"code"`
	}

	status, text := r.do(t, name, body, idParameter, restartStation)

	err := json.Unmarshal(text, &got)
	if err != nil || got.Code != codes.FailedPrecondition {
		t.Errorf("%s: %d %s, want FailedPrecondition", name, status, text)
	}
}

// command calls a command. A version without it refuses the command.
func (r restRig) command(t *testing.T, name, action string) {
	t.Helper()

	given, known := r.commands[action]
	if !known {
		r.refused(t, name, anyRequest(t, action))

		return
	}

	done := make(chan struct{})

	go func() {
		defer close(done)

		r.want(t, name, given.request, idParameter, restartStation)
	}()

	r.answerCall(t, cmp.Or(r.renamed[action], action), given.answer)
	<-done
}

// anyRequest returns a request of a version that has the command.
func anyRequest(t *testing.T, action string) string {
	t.Helper()

	if given, known := commands16()[action]; known {
		return given.request
	}

	text, _ := sample(t, "grpc21", action+requestSuffix)

	return text
}

// newRestRig runs the core with a station that has reported its state.
func newRestRig(t *testing.T, given speaker) restRig {
	t.Helper()

	broker := memory.NewBroker()
	address, stop := startRun(
		t, testdb.Pool(t), broker,
		map[string]string{
			deciderSetting: serveAccepting(t), profile0Setting: "true",
		},
	)
	t.Cleanup(func() { stop() })

	rig := restRig{
		speaker: given,
		node:    testNode{queue: broker.Open(), id: restNode},
		called:  make(map[string]bool),
		answers: make(map[string]string),
		schemas: readDocument(t).Components.Schemas,
		address: address,
	}

	for name, known := range operations(t) {
		schema := known.Responses["200"].Content["application/json"].Schema
		rig.answers[name] = schema.Ref + schema.Properties["result"].Ref
	}

	rig.want(t, "POST /v1/stations", `{"stationId":"`+restartStation+`"}`)
	rig.connect(t)

	return rig
}

// read calls each operation that reads the station.
func (r restRig) read(t *testing.T) {
	t.Helper()

	r.want(t, "GET /v1/stations", noBody)

	for path, want := range map[string]string{
		"":                              quote + restartStation + quote,
		"/state":                        `"bootNotification"`,
		"/transactions":                 r.transactionID,
		"/transactions/{transactionId}": r.transactionID,
	} {
		text := r.want(t, get+stationPath+path, noBody,
			idParameter, restartStation, "{transactionId}", r.transaction)
		if !strings.Contains(string(text), want) {
			t.Errorf("GET %s: %s, want %s in it", path, text, want)
		}
	}

	name := get + stationPath + "/variables"
	if r.hasVariables {
		text := r.want(t, name, noBody, idParameter, restartStation)
		if !strings.Contains(string(text), `"component"`) {
			t.Errorf("%s: %s, want the reported variable", name, text)
		}

		return
	}

	r.refused(t, name, noBody)
}

// events reads the event of the connection and one for each report.
func (r restRig) events(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), startTimeout)
	defer cancel()

	answer := r.open(ctx, t, get+eventsPath, noBody)
	defer answer.Body.Close() //nolint:errcheck // cancel ends the stream

	lines := bufio.NewReader(answer.Body)

	for range len(r.reports) + connections {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			t.Fatalf("GET %s: %v", eventsPath, err)
		}

		var next struct {
			Result json.RawMessage `json:"result"`
		}

		err = json.Unmarshal(line, &next)
		if err != nil || next.Result == nil {
			t.Fatalf("GET %s: %s, want an event: %v", eventsPath, line, err)
		}

		r.checkAnswer(t, get+eventsPath, next.Result)
	}
}

// operators calls each operation of the operators.
func (r restRig) operators(t *testing.T) {
	t.Helper()

	const path = "/v1/operators/{operatorId}"

	var created struct {
		Operator map[string]string `json:"operator"`
	}

	text := r.want(t, "POST /v1/operators", `{"name":"`+secondName+`"}`)

	err := json.Unmarshal(text, &created)
	if err != nil {
		t.Fatal(err)
	}

	r.want(t, "GET /v1/operators", noBody)

	operatorID := created.Operator["operatorId"]

	for _, step := range []struct{ name, body string }{
		{get + path, noBody},
		{"PUT " + path + "/name", `{"name":"Other"}`},
		{"PUT " + path + "/decider", `{"deciderAddress":"csms:9000"}`},
		{"POST " + path + "/token", emptyBody},
		{"DELETE " + path, noBody},
	} {
		r.want(t, step.name, step.body, "{operatorId}", operatorID)
	}
}

// change calls each operation that changes the station. The last one deletes
// it.
func (r restRig) change(t *testing.T) {
	t.Helper()

	for _, step := range []struct{ name, body string }{
		{"POST " + stationPath + "/authorization-key", emptyBody},
		{
			putStation + "/certificate-subject",
			`{"serialNumber":"SN-1","organizationName":"ACME"}`,
		},
		{putStation + "/security-profile", `{"securityProfile":1}`},
		{"DELETE " + stationPath, noBody},
	} {
		r.want(t, step.name, step.body, idParameter, restartStation)
	}
}

// commandsOf calls every command in known.
func (r restRig) commandsOf(t *testing.T, known map[string]operation) {
	t.Helper()

	for _, name := range slices.Sorted(maps.Keys(known)) {
		if strings.Contains(name, commandPath) {
			r.command(t, name, known[name].ID)
		}
	}
}

// The test of the operations refuses an answer without a required field.
// specjson does not see it.
func TestMissingFields(t *testing.T) {
	t.Parallel()

	const field = "status"

	for text, want := range map[string]string{
		emptyBody: field, acceptedConf: "",
	} {
		got := missingFields(t, []byte(text), []string{field})
		if got != want {
			t.Errorf("missingFields(%s) = %q, want %q", text, got, want)
		}
	}
}

// Every operation of the OpenAPI document answers what the document says, on a
// real database and for a station of each OCPP version.
func TestRun_EveryRESTOperation(t *testing.T) {
	t.Parallel()

	for name, given := range map[string]speaker{
		"OCPP 1.6":   station16(),
		"OCPP 2.0.1": station2(t, "grpc201", "ocpp2.0.1", "A1"),
		"OCPP 2.1":   station2(t, "grpc21", "ocpp2.1", "id1"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkEveryOperation(t, given)
		})
	}
}

func checkEveryOperation(t *testing.T, given speaker) {
	t.Helper()

	known := operations(t)
	rig := newRestRig(t, given)

	rig.commandsOf(t, known)
	rig.read(t)
	rig.events(t)
	rig.operators(t)
	rig.change(t)
	// A CSMS still gets the events of a deleted station.
	rig.events(t)

	for name := range known {
		if !rig.called[name] {
			t.Errorf("%s: this test does not call it", name)
		}
	}
}
