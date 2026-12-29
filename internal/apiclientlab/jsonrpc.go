package apiclientlab

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// JSON-RPC 2.0 specification constants and standard error codes.
const (
	// JSONRPCVersion is the required protocol version string.
	JSONRPCVersion = "2.0"

	// JSONRPCParseErrorCode indicates invalid JSON was received by the server.
	JSONRPCParseErrorCode = -32700
	// JSONRPCInvalidRequestCode indicates the JSON sent is not a valid Request object.
	JSONRPCInvalidRequestCode = -32600
	// JSONRPCMethodNotFoundCode indicates the method does not exist or is not available.
	JSONRPCMethodNotFoundCode = -32601
	// JSONRPCInvalidParamsCode indicates invalid method parameter(s).
	JSONRPCInvalidParamsCode = -32602
	// JSONRPCInternalErrorCode indicates an internal JSON-RPC error.
	JSONRPCInternalErrorCode = -32603
)

// JSONRPCError represents an error object returned in a JSON-RPC 2.0 response.
type JSONRPCError struct {
	Code     int             `json:"code"`
	Message  string          `json:"message"`
	Data     json.RawMessage `json:"data,omitempty"`
	Category string          `json:"category,omitempty"`
}

// JSONRPCResultItem represents one response object in a single or batch JSON-RPC 2.0 reply.
type JSONRPCResultItem struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *JSONRPCError   `json:"error,omitempty"`
}

// JSONRPCResponse holds the decoded JSON-RPC 2.0 results along with the raw HTTP response.
type JSONRPCResponse struct {
	HTTP    *Response           `json:"http"`
	IsBatch bool                `json:"is_batch"`
	Results []JSONRPCResultItem `json:"results,omitempty"`
}

// ClassifyJSONRPCErrorCode maps a JSON-RPC 2.0 numeric error code to its standard label.
func ClassifyJSONRPCErrorCode(code int) string {
	switch {
	case code == JSONRPCParseErrorCode:
		return "Parse error"
	case code == JSONRPCInvalidRequestCode:
		return "Invalid Request"
	case code == JSONRPCMethodNotFoundCode:
		return "Method not found"
	case code == JSONRPCInvalidParamsCode:
		return "Invalid params"
	case code == JSONRPCInternalErrorCode:
		return "Internal error"
	case code >= -32099 && code <= -32000:
		return "Server error"
	default:
		return "Application error"
	}
}

type jsonrpcWireRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
	ID      any             `json:"id,omitempty"`
}

// BuildJSONRPCRequest validates a JSON-RPC 2.0 single or batch Request and converts
// it into a POST REST Request.
func BuildJSONRPCRequest(req Request) (Request, error) {
	if req.JSONRPC == nil {
		return Request{}, fmt.Errorf("%w: missing jsonrpc configuration", ErrInvalidRequest)
	}

	cfg := req.JSONRPC
	version := strings.TrimSpace(cfg.Version)
	if version == "" {
		version = JSONRPCVersion
	}

	if version != JSONRPCVersion {
		return Request{}, fmt.Errorf("%w: unsupported jsonrpc version %q", ErrInvalidRequest, version)
	}

	var encoded []byte

	if len(cfg.Batch) > 0 {
		wireBatch := make([]jsonrpcWireRequest, 0, len(cfg.Batch))
		for i, item := range cfg.Batch {
			wire, err := buildJSONRPCWireItem(version, item)
			if err != nil {
				return Request{}, fmt.Errorf("batch item %d: %w", i, err)
			}

			wireBatch = append(wireBatch, wire)
		}

		var err error
		encoded, err = json.Marshal(wireBatch)
		if err != nil {
			return Request{}, fmt.Errorf("encode jsonrpc batch: %w", err)
		}
	} else {
		item := JSONRPCRequestItem{
			Method:       cfg.Method,
			Params:       cfg.Params,
			ID:           cfg.ID,
			Notification: cfg.Notification,
		}

		wire, err := buildJSONRPCWireItem(version, item)
		if err != nil {
			return Request{}, err
		}

		encoded, err = json.Marshal(wire)
		if err != nil {
			return Request{}, fmt.Errorf("encode jsonrpc request: %w", err)
		}
	}

	out := cloneRequest(req)
	out.Protocol = ProtocolREST
	out.Method = http.MethodPost
	out.Body = BodyConfig{
		Mode:        BodyJSON,
		Raw:         string(encoded),
		ContentType: "application/json",
	}

	return out, nil
}

func buildJSONRPCWireItem(version string, item JSONRPCRequestItem) (jsonrpcWireRequest, error) {
	method := strings.TrimSpace(item.Method)
	if method == "" {
		return jsonrpcWireRequest{}, fmt.Errorf("%w: jsonrpc method is required", ErrInvalidRequest)
	}

	wire := jsonrpcWireRequest{
		JSONRPC: version,
		Method:  method,
	}

	rawParams := strings.TrimSpace(item.Params)
	if rawParams != "" {
		if !json.Valid([]byte(rawParams)) {
			return jsonrpcWireRequest{}, fmt.Errorf("%w: jsonrpc params is not valid JSON", ErrInvalidJSON)
		}

		first := rawParams[0]
		if first != '{' && first != '[' {
			return jsonrpcWireRequest{}, fmt.Errorf(
				"%w: jsonrpc params must be a JSON object or array",
				ErrInvalidJSON,
			)
		}

		var compacted bytes.Buffer
		if err := json.Compact(&compacted, []byte(rawParams)); err != nil {
			return jsonrpcWireRequest{}, fmt.Errorf("%w: compact jsonrpc params: %w", ErrInvalidJSON, err)
		}

		wire.Params = compacted.Bytes()
	}

	if !item.Notification {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			var err error
			id, err = generateJSONRPCID()
			if err != nil {
				return jsonrpcWireRequest{}, err
			}
		}

		wire.ID = id
	}

	return wire, nil
}

func generateJSONRPCID() (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate jsonrpc request id: %w", err)
	}

	return "rpc-" + hex.EncodeToString(raw[:]), nil
}

// ExecuteJSONRPC executes a JSON-RPC 2.0 single or batch request and decodes the response.
func ExecuteJSONRPC(ctx context.Context, req Request, limits Limits) (*JSONRPCResponse, error) {
	built, err := BuildJSONRPCRequest(req)
	if err != nil {
		return nil, err
	}

	httpResp, err := ExecuteREST(ctx, built, limits)
	if err != nil {
		return nil, err
	}

	rpcResp := &JSONRPCResponse{HTTP: httpResp}
	trimmed := bytes.TrimSpace(httpResp.Body)
	if len(trimmed) == 0 {
		return rpcResp, nil
	}

	if trimmed[0] == '[' {
		var batch []JSONRPCResultItem
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			return nil, fmt.Errorf("%w: decode jsonrpc batch response: %w", ErrInvalidJSON, err)
		}

		for i := range batch {
			if batch[i].Error != nil {
				batch[i].Error.Category = ClassifyJSONRPCErrorCode(batch[i].Error.Code)
			}
		}

		rpcResp.IsBatch = true
		rpcResp.Results = batch

		return rpcResp, nil
	}

	var single JSONRPCResultItem
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return nil, fmt.Errorf("%w: decode jsonrpc response: %w", ErrInvalidJSON, err)
	}

	if single.Error != nil {
		single.Error.Category = ClassifyJSONRPCErrorCode(single.Error.Code)
	}

	rpcResp.Results = []JSONRPCResultItem{single}

	return rpcResp, nil
}

// NewMCPInitializeRequest returns a ready-to-run MCP JSON-RPC 2.0 "initialize" request.
func NewMCPInitializeRequest(endpoint string) Request {
	return Request{
		Protocol: ProtocolJSONRPC,
		Method:   http.MethodPost,
		URL:      endpoint,
		Headers: []KeyValue{
			{Key: "Accept", Value: "application/json, text/event-stream", Enabled: true},
		},
		JSONRPC: &JSONRPCConfig{
			Version: JSONRPCVersion,
			Method:  "initialize",
			Params: `{"protocolVersion":"2024-11-05","capabilities":{},` +
				`"clientInfo":{"name":"toolsusy","version":"0.13.0"}}`,
		},
	}
}

// NewMCPToolsListRequest returns a ready-to-run MCP JSON-RPC 2.0 "tools/list" request.
func NewMCPToolsListRequest(endpoint string) Request {
	return Request{
		Protocol: ProtocolJSONRPC,
		Method:   http.MethodPost,
		URL:      endpoint,
		Headers: []KeyValue{
			{Key: "Accept", Value: "application/json, text/event-stream", Enabled: true},
		},
		JSONRPC: &JSONRPCConfig{
			Version: JSONRPCVersion,
			Method:  "tools/list",
			Params:  `{}`,
		},
	}
}

// NewMCPToolsCallRequest returns a ready-to-run MCP JSON-RPC 2.0 "tools/call" request.
func NewMCPToolsCallRequest(endpoint, toolName string, arguments map[string]any) Request {
	if arguments == nil {
		arguments = map[string]any{}
	}

	paramsBytes, err := json.Marshal(struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}{
		Name:      toolName,
		Arguments: arguments,
	})
	if err != nil {
		paramsBytes = []byte(`{"name":"","arguments":{}}`)
	}

	return Request{
		Protocol: ProtocolJSONRPC,
		Method:   http.MethodPost,
		URL:      endpoint,
		Headers: []KeyValue{
			{Key: "Accept", Value: "application/json, text/event-stream", Enabled: true},
		},
		JSONRPC: &JSONRPCConfig{
			Version: JSONRPCVersion,
			Method:  "tools/call",
			Params:  string(paramsBytes),
		},
	}
}

// MCPPresets returns built-in Model Context Protocol (MCP) JSON-RPC 2.0 preset items.
func MCPPresets(endpoint string) []CollectionItem {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = "http://localhost:8080/mcp"
	}

	return []CollectionItem{
		{
			ID:          "mcp-initialize",
			Name:        "MCP: initialize",
			FolderPath:  "MCP",
			Description: "Initialize an MCP JSON-RPC 2.0 session.",
			Request:     NewMCPInitializeRequest(endpoint),
		},
		{
			ID:          "mcp-tools-list",
			Name:        "MCP: tools/list",
			FolderPath:  "MCP",
			Description: "List tools exposed by an MCP server.",
			Request:     NewMCPToolsListRequest(endpoint),
		},
		{
			ID:          "mcp-tools-call",
			Name:        "MCP: tools/call",
			FolderPath:  "MCP",
			Description: "Invoke a named tool on an MCP server.",
			Request:     NewMCPToolsCallRequest(endpoint, "example_tool", map[string]any{}),
		},
	}
}
