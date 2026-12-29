package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/apiclientlab"
	"github.com/AlexGalhardo/toolsusy/internal/toolkit"
)

const (
	toolAPIHTTP    = "api-http"
	toolAPIGraphQL = "api-graphql"
	toolAPIJSONRPC = "api-jsonrpc"
	toolAPIGRPC    = "api-grpc"
)

func isNetworkAPITool(name string) bool {
	switch name {
	case toolAPIHTTP, toolAPIGraphQL, toolAPIJSONRPC, toolAPIGRPC:
		return true
	default:
		return false
	}
}

func networkAPITools() []Tool {
	headersProp := map[string]any{
		"type":                 "object",
		"additionalProperties": map[string]any{"type": "string"},
		"description":          "Optional request headers or metadata as key-value string pairs.",
	}

	return []Tool{
		{
			Name:        toolAPIHTTP,
			Title:       "HTTP request",
			Description: "Execute an HTTP/REST request (requires --allow-network).",
			Meta:        map[string]any{"kind": "network", "group": "developer", "opt_in": true},
			InputSchema: map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []any{"method", "url"},
				"properties": map[string]any{
					"method": map[string]any{
						"type":        "string",
						"description": "HTTP method (GET, POST, PUT, PATCH, DELETE, HEAD).",
					},
					"url":     map[string]any{"type": "string", "description": "Target http:// or https:// URL."},
					"headers": headersProp,
					"body": map[string]any{
						"type":        "string",
						"description": "Optional request body text or JSON.",
					},
					"content_type": map[string]any{"type": "string", "description": "Optional Content-Type header."},
					"timeout_ms":   map[string]any{"type": "integer", "minimum": 100, "maximum": 120000},
				},
			},
		},
		{
			Name:        toolAPIGraphQL,
			Title:       "GraphQL request",
			Description: "Execute a GraphQL query or __schema introspection (requires --allow-network).",
			Meta:        map[string]any{"kind": "network", "group": "developer", "opt_in": true},
			InputSchema: map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []any{"url"},
				"properties": map[string]any{
					"url": map[string]any{"type": "string", "description": "GraphQL endpoint URL."},
					"query": map[string]any{
						"type":        "string",
						"description": "GraphQL query or mutation document.",
					},
					"variables": map[string]any{
						"type":        "string",
						"description": "Optional variables JSON object.",
					},
					"operation_name": map[string]any{"type": "string", "description": "Optional operation name."},
					"introspect": map[string]any{
						"type":        "boolean",
						"description": "Run __schema introspection instead of query.",
					},
					"headers":    headersProp,
					"timeout_ms": map[string]any{"type": "integer", "minimum": 100, "maximum": 120000},
				},
			},
		},
		{
			Name:        toolAPIJSONRPC,
			Title:       "JSON-RPC 2.0 call",
			Description: "Execute a JSON-RPC 2.0 method call over HTTP (requires --allow-network).",
			Meta:        map[string]any{"kind": "network", "group": "developer", "opt_in": true},
			InputSchema: map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []any{"url", "method"},
				"properties": map[string]any{
					"url":    map[string]any{"type": "string", "description": "JSON-RPC 2.0 endpoint URL."},
					"method": map[string]any{"type": "string", "description": "JSON-RPC method name."},
					"params": map[string]any{
						"type":        "string",
						"description": "Optional params JSON object or array.",
					},
					"id": map[string]any{
						"type":        "string",
						"description": "Optional request ID (default \"1\").",
					},
					"headers":    headersProp,
					"timeout_ms": map[string]any{"type": "integer", "minimum": 100, "maximum": 120000},
				},
			},
		},
		{
			Name:        toolAPIGRPC,
			Title:       "gRPC call",
			Description: "Discover services or invoke a dynamic gRPC RPC (requires --allow-network).",
			Meta:        map[string]any{"kind": "network", "group": "developer", "opt_in": true},
			InputSchema: map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []any{"target"},
				"properties": map[string]any{
					"target":    map[string]any{"type": "string", "description": "gRPC host:port address."},
					"service":   map[string]any{"type": "string", "description": "Fully qualified gRPC service name."},
					"method":    map[string]any{"type": "string", "description": "RPC method name."},
					"payload":   map[string]any{"type": "string", "description": "Request message JSON."},
					"metadata":  headersProp,
					"plaintext": map[string]any{"type": "boolean", "description": "Connect without TLS."},
					"list": map[string]any{
						"type":        "boolean",
						"description": "Discover services via server reflection.",
					},
					"timeout_ms": map[string]any{"type": "integer", "minimum": 100, "maximum": 120000},
				},
			},
		},
	}
}

func (s *Server) listTools() []Tool {
	base := Tools()
	if !s.AllowNetwork {
		return base
	}

	return append(base, networkAPITools()...)
}

func (s *Server) callNetworkAPITool(ctx context.Context, name string, raw json.RawMessage) any {
	if !s.AllowNetwork {
		return failure(&toolkit.Error{
			Code:    toolkit.CodeMissingAbility,
			Message: name + " is disabled by default; start MCP with --allow-network",
		})
	}

	switch name {
	case toolAPIHTTP:
		return s.callAPIHTTP(ctx, raw)
	case toolAPIGraphQL:
		return s.callAPIGraphQL(ctx, raw)
	case toolAPIJSONRPC:
		return s.callAPIJSONRPC(ctx, raw)
	case toolAPIGRPC:
		return s.callAPIGRPC(ctx, raw)
	default:
		return failure(&toolkit.Error{Code: toolkit.CodeUnknownTool, Message: "unknown tool " + name})
	}
}

func (s *Server) checkHostAllowed(rawHost string) *toolkit.Error {
	if len(s.AllowHosts) == 0 {
		return nil
	}

	host := strings.ToLower(strings.TrimSpace(rawHost))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}

	host = strings.Trim(host, "[]")
	if host == "" {
		return &toolkit.Error{Code: toolkit.CodeInvalidInput, Message: "target host is empty"}
	}

	for _, allowed := range s.AllowHosts {
		pattern := strings.ToLower(strings.TrimSpace(allowed))
		if pattern == "" {
			continue
		}

		if h, _, err := net.SplitHostPort(pattern); err == nil {
			pattern = h
		}

		pattern = strings.Trim(pattern, "[]")

		if pattern == host {
			return nil
		}

		if suffix, ok := strings.CutPrefix(pattern, "*."); ok && suffix != "" {
			if strings.HasSuffix(host, "."+suffix) {
				return nil
			}
		}
	}

	return &toolkit.Error{
		Code:    toolkit.CodeMissingAbility,
		Message: fmt.Sprintf("host %q is not in --allow-hosts", host),
	}
}

func (s *Server) checkURLAllowed(rawURL string) *toolkit.Error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" {
		return &toolkit.Error{Code: toolkit.CodeInvalidInput, Message: "invalid target URL"}
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return &toolkit.Error{Code: toolkit.CodeInvalidInput, Message: "only http and https URLs are allowed"}
	}

	return s.checkHostAllowed(parsed.Hostname())
}

func (s *Server) networkLimits(timeoutMS int) apiclientlab.Limits {
	timeout := apiclientlab.DefaultTimeout
	if timeoutMS >= 100 && timeoutMS <= 120000 {
		timeout = time.Duration(timeoutMS) * time.Millisecond
	}

	limits := apiclientlab.Limits{
		Timeout:             timeout,
		DisallowInsecureTLS: true,
	}

	if len(s.AllowHosts) > 0 {
		limits.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= apiclientlab.DefaultMaxRedirects {
				return apiclientlab.ErrTooManyRedirects
			}

			if te := s.checkURLAllowed(req.URL.String()); te != nil {
				return fmt.Errorf("redirect blocked: %s", te.Message)
			}

			return nil
		}
	}

	return limits
}

func mapToKeyValues(m map[string]string) []apiclientlab.KeyValue {
	if len(m) == 0 {
		return nil
	}

	out := make([]apiclientlab.KeyValue, 0, len(m))
	for k, v := range m {
		if strings.TrimSpace(k) == "" {
			continue
		}

		out = append(out, apiclientlab.KeyValue{Key: k, Value: v, Enabled: true})
	}

	return out
}

func decodeStrictArgs(raw json.RawMessage, dst any) *toolkit.Error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return &toolkit.Error{Code: toolkit.CodeInvalidInput, Message: "arguments: " + err.Error()}
	}

	return nil
}

func okStructured(res any) map[string]any {
	return map[string]any{
		"content":           []any{map[string]any{"type": "text", "text": encode(res)}},
		"structuredContent": res,
		"isError":           false,
	}
}

func (s *Server) callAPIHTTP(ctx context.Context, raw json.RawMessage) any {
	var args struct {
		Method      string            `json:"method"`
		URL         string            `json:"url"`
		Headers     map[string]string `json:"headers"`
		Body        string            `json:"body"`
		ContentType string            `json:"content_type"`
		TimeoutMS   int               `json:"timeout_ms"`
	}
	if te := decodeStrictArgs(raw, &args); te != nil {
		return failure(te)
	}

	if te := s.checkURLAllowed(args.URL); te != nil {
		return failure(te)
	}

	bodyCfg := apiclientlab.BodyConfig{Mode: apiclientlab.BodyNone}
	if args.Body != "" {
		if args.ContentType == "" && json.Valid([]byte(args.Body)) {
			bodyCfg = apiclientlab.BodyConfig{Mode: apiclientlab.BodyJSON, Raw: args.Body}
		} else {
			bodyCfg = apiclientlab.BodyConfig{Mode: apiclientlab.BodyRaw, Raw: args.Body, ContentType: args.ContentType}
		}
	}

	resp, err := apiclientlab.ExecuteREST(ctx, apiclientlab.Request{
		Protocol: apiclientlab.ProtocolREST,
		Method:   strings.ToUpper(strings.TrimSpace(args.Method)),
		URL:      args.URL,
		Headers:  mapToKeyValues(args.Headers),
		Body:     bodyCfg,
	}, s.networkLimits(args.TimeoutMS))
	if err != nil {
		return failure(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()})
	}

	return okStructured(map[string]any{
		"status_code":  resp.StatusCode,
		"status":       resp.Status,
		"headers":      resp.Headers,
		"content_type": resp.ContentType,
		"size_bytes":   resp.SizeBytes,
		"truncated":    resp.Truncated,
		"final_url":    resp.FinalURL,
		"timing":       resp.Timing,
		"body":         string(resp.Body),
	})
}

func (s *Server) callAPIGraphQL(ctx context.Context, raw json.RawMessage) any {
	var args struct {
		URL           string            `json:"url"`
		Query         string            `json:"query"`
		Variables     string            `json:"variables"`
		OperationName string            `json:"operation_name"`
		Introspect    bool              `json:"introspect"`
		Headers       map[string]string `json:"headers"`
		TimeoutMS     int               `json:"timeout_ms"`
	}
	if te := decodeStrictArgs(raw, &args); te != nil {
		return failure(te)
	}

	if te := s.checkURLAllowed(args.URL); te != nil {
		return failure(te)
	}

	limits := s.networkLimits(args.TimeoutMS)

	if args.Introspect {
		schema, err := apiclientlab.Introspect(
			ctx,
			args.URL,
			mapToKeyValues(args.Headers),
			apiclientlab.AuthConfig{},
			limits,
		)
		if err != nil {
			return failure(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()})
		}

		return okStructured(schema)
	}

	if strings.TrimSpace(args.Query) == "" {
		return failure(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: "query or introspect is required"})
	}

	resp, err := apiclientlab.ExecuteGraphQL(ctx, apiclientlab.Request{
		Protocol: apiclientlab.ProtocolGraphQL,
		Method:   http.MethodPost,
		URL:      args.URL,
		Headers:  mapToKeyValues(args.Headers),
		GraphQL: &apiclientlab.GraphQLConfig{
			Query:         args.Query,
			OperationName: args.OperationName,
			Variables:     args.Variables,
		},
	}, limits)
	if err != nil {
		return failure(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()})
	}

	return okStructured(resp)
}

func (s *Server) callAPIJSONRPC(ctx context.Context, raw json.RawMessage) any {
	var args struct {
		URL       string            `json:"url"`
		Method    string            `json:"method"`
		Params    string            `json:"params"`
		ID        string            `json:"id"`
		Headers   map[string]string `json:"headers"`
		TimeoutMS int               `json:"timeout_ms"`
	}
	if te := decodeStrictArgs(raw, &args); te != nil {
		return failure(te)
	}

	if te := s.checkURLAllowed(args.URL); te != nil {
		return failure(te)
	}

	if strings.TrimSpace(args.Method) == "" {
		return failure(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: "method is required"})
	}

	id := strings.TrimSpace(args.ID)
	if id == "" {
		id = "1"
	}

	resp, err := apiclientlab.ExecuteJSONRPC(ctx, apiclientlab.Request{
		Protocol: apiclientlab.ProtocolJSONRPC,
		Method:   http.MethodPost,
		URL:      args.URL,
		Headers:  mapToKeyValues(args.Headers),
		JSONRPC: &apiclientlab.JSONRPCConfig{
			Version: apiclientlab.JSONRPCVersion,
			Method:  args.Method,
			Params:  args.Params,
			ID:      id,
		},
	}, s.networkLimits(args.TimeoutMS))
	if err != nil {
		return failure(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()})
	}

	return okStructured(resp)
}

func (s *Server) callAPIGRPC(ctx context.Context, raw json.RawMessage) any {
	var args struct {
		Target    string            `json:"target"`
		Service   string            `json:"service"`
		Method    string            `json:"method"`
		Payload   string            `json:"payload"`
		Metadata  map[string]string `json:"metadata"`
		Plaintext bool              `json:"plaintext"`
		List      bool              `json:"list"`
		TimeoutMS int               `json:"timeout_ms"`
	}
	if te := decodeStrictArgs(raw, &args); te != nil {
		return failure(te)
	}

	if strings.TrimSpace(args.Target) == "" {
		return failure(&toolkit.Error{Code: toolkit.CodeInvalidInput, Message: "target is required"})
	}

	if te := s.checkHostAllowed(args.Target); te != nil {
		return failure(te)
	}

	limits := s.networkLimits(args.TimeoutMS)

	if args.List {
		services, _, err := apiclientlab.DiscoverGRPCServices(
			ctx, args.Target, args.Plaintext, false, mapToKeyValues(args.Metadata), limits,
		)
		if err != nil {
			return failure(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()})
		}

		return okStructured(map[string]any{"services": services})
	}

	resp, err := apiclientlab.InvokeGRPC(ctx, apiclientlab.GRPCInvokeRequest{
		Target:    args.Target,
		Service:   args.Service,
		Method:    args.Method,
		Payload:   args.Payload,
		Metadata:  mapToKeyValues(args.Metadata),
		Plaintext: args.Plaintext,
	}, nil, limits)
	if err != nil {
		return failure(&toolkit.Error{Code: toolkit.CodeNetwork, Message: err.Error()})
	}

	return okStructured(resp)
}
