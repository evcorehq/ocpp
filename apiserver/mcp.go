package apiserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"

	tools "github.com/evcorehq/ocppapi/mcp"
	"github.com/evcorehq/ocppapi/specjson"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// newMCP returns the MCP endpoint. Each tool calls its method over conn.
//
// The endpoint keeps no session, so any core instance can answer any
// request. It speaks every protocol version of the SDK.
func newMCP(
	conn grpc.ClientConnInterface,
	logger *slog.Logger,
) (http.Handler, error) {
	options := new(mcp.ServerOptions)
	// It logs each request, so it gets no Logger. The transport logs faults.
	// The tools never change while the server runs.
	options.Capabilities = new(mcp.ServerCapabilities)
	options.Capabilities.Tools = new(mcp.ToolCapabilities)

	about := new(mcp.Implementation)
	about.Name = "evcore-ocpp"
	about.Version = version()

	server := mcp.NewServer(about, options)

	for _, tool := range tools.Tools() {
		call, err := newMethod(conn, tool.Method)
		if err != nil {
			return nil, err
		}

		definition := new(mcp.Tool)
		definition.Name = tool.Name
		definition.Description = tool.Description
		definition.InputSchema = tool.InputSchema
		definition.Annotations = new(mcp.ToolAnnotations)
		definition.Annotations.ReadOnlyHint = tool.ReadOnly

		server.AddTool(definition, call.handle)
	}

	transport := new(mcp.StreamableHTTPOptions)
	transport.Stateless = true
	transport.JSONResponse = true
	transport.PropagateRequestCancellation = true
	// The check refuses a proxy on this host that keeps the name of the client.
	// It protects servers without a password, and each request here has the
	// API token.
	transport.DisableLocalhostProtection = true
	transport.Logger = logger

	return mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server }, transport,
	), nil
}

// version returns the version of the program, as the build recorded it.
func version() string {
	info, _ := debug.ReadBuildInfo()

	return info.Main.Version
}

// method is a gRPC method that a tool calls.
type method struct {
	conn grpc.ClientConnInterface
	// name is the full name, for example "/package.Service/Method".
	name   string
	input  protoreflect.MessageType
	output protoreflect.MessageType
}

// newMethod looks the method up among the services of the program.
func newMethod(conn grpc.ClientConnInterface, name string) (method, error) {
	fullName := strings.ReplaceAll(strings.TrimPrefix(name, "/"), "/", ".")

	found, err := protoregistry.GlobalFiles.FindDescriptorByName(
		protoreflect.FullName(fullName),
	)
	if err != nil {
		return method{}, fmt.Errorf("apiserver: MCP method %s: %w", name, err)
	}

	descriptor, ok := found.(protoreflect.MethodDescriptor)
	if !ok {
		return method{}, fmt.Errorf(
			"apiserver: MCP method %s: %w", name, protoregistry.NotFound,
		)
	}

	// The generated code that registers a method registers its messages too.
	input, _ := protoregistry.GlobalTypes.FindMessageByName(
		descriptor.Input().FullName(),
	)
	output, _ := protoregistry.GlobalTypes.FindMessageByName(
		descriptor.Output().FullName(),
	)

	return method{conn: conn, name: name, input: input, output: output}, nil
}

// handle answers a tool call. An error of the method is a tool result, not a
// protocol error, so the agent sees it and can correct its call.
func (m method) handle(
	ctx context.Context,
	call *mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	if call.Extra != nil {
		ctx = withHeader(ctx, call.Extra.Header)
	}

	answer, err := m.invoke(ctx, call.Params.Arguments)
	if err != nil {
		return failure(status.Convert(err)), nil
	}

	return result(answer)
}

// invoke calls the method with the JSON form of its request, as the spec has
// it.
//
//nolint:ireturn // the message type depends on the method.
func (m method) invoke(
	ctx context.Context,
	arguments json.RawMessage,
) (proto.Message, error) {
	request := m.input.New().Interface()

	if arguments != nil {
		err := specjson.Unmarshal(arguments, request)
		if err != nil {
			//nolint:wrapcheck // the status is the error of the tool.
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
	}

	response := m.output.New().Interface()

	//nolint:wrapcheck // the status is the error of the tool.
	return response, m.conn.Invoke(ctx, m.name, request, response)
}

// result returns the tool result that holds message as JSON.
func result(message proto.Message) (*mcp.CallToolResult, error) {
	encoded, err := specjson.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("apiserver: MCP result: %w", err)
	}

	answer := new(mcp.CallToolResult)
	answer.StructuredContent = json.RawMessage(encoded)
	answer.Content = []mcp.Content{text(string(encoded))}

	return answer, nil
}

// failure returns the tool result of an error: its code, message and
// details.
func failure(fault *status.Status) *mcp.CallToolResult {
	answer, err := result(fault.Proto())
	if err != nil {
		answer = new(mcp.CallToolResult)
	}

	answer.IsError = true
	answer.Content = []mcp.Content{
		text(fault.Code().String() + ": " + fault.Message()),
	}

	return answer
}

// text returns the content that holds words.
func text(words string) *mcp.TextContent {
	content := new(mcp.TextContent)
	content.Text = words

	return content
}
