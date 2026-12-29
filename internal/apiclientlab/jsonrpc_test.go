package apiclientlab

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJSONRPCBuildAndErrorClassification(t *testing.T) {
	t.Parallel()

	// Notification omits id.
	built, err := BuildJSONRPCRequest(Request{
		Protocol: ProtocolJSONRPC,
		URL:      "http://example.test/rpc",
		JSONRPC: &JSONRPCConfig{
			Method:       "notifications/initialized",
			Notification: true,
		},
	})
	if err != nil {
		t.Fatalf("BuildJSONRPCRequest notification failed: %v", err)
	}

	if strings.Contains(built.Body.Raw, `"id"`) {
		t.Fatalf("notification unexpectedly included id: %s", built.Body.Raw)
	}

	// Auto-generated ID when omitted and not a notification.
	builtAuto, err := BuildJSONRPCRequest(Request{
		Protocol: ProtocolJSONRPC,
		URL:      "http://example.test/rpc",
		JSONRPC:  &JSONRPCConfig{Method: "ping", Params: `{"a":1}`},
	})
	if err != nil {
		t.Fatalf("BuildJSONRPCRequest auto id failed: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(builtAuto.Body.Raw), &decoded); err != nil {
		t.Fatalf("unmarshal built request: %v", err)
	}

	if decoded["jsonrpc"] != "2.0" || decoded["id"] == "" || decoded["id"] == nil {
		t.Fatalf("unexpected built request: %+v", decoded)
	}

	// Primitive params rejected.
	if _, err := BuildJSONRPCRequest(Request{
		Protocol: ProtocolJSONRPC,
		URL:      "http://example.test/rpc",
		JSONRPC:  &JSONRPCConfig{Method: "bad", Params: `"scalar"`},
	}); !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("expected ErrInvalidJSON for scalar params, got %v", err)
	}

	// Error code classification.
	cases := map[int]string{
		-32700: "Parse error",
		-32600: "Invalid Request",
		-32601: "Method not found",
		-32602: "Invalid params",
		-32603: "Internal error",
		-32042: "Server error",
		4001:   "Application error",
	}
	for code, want := range cases {
		if got := ClassifyJSONRPCErrorCode(code); got != want {
			t.Fatalf("ClassifyJSONRPCErrorCode(%d) = %q, want %q", code, got, want)
		}
	}
}

func TestExecuteJSONRPCSingleBatchAndMCPPresets(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		trimmed := strings.TrimSpace(string(raw))
		w.Header().Set("Content-Type", "application/json")

		if strings.HasPrefix(trimmed, "[") {
			_, _ = w.Write([]byte(`[
				{"jsonrpc":"2.0","id":"1","result":{"sum":3}},
				{"jsonrpc":"2.0","id":"2","error":{"code":-32601,"message":"not found"}}
			]`))
			return
		}

		var single struct {
			Method string          `json:"method"`
			ID     json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(raw, &single)

		if len(single.ID) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		switch single.Method {
		case "initialize":
			if err := json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      single.ID,
				"result":  map[string]any{"protocolVersion": "2024-11-05"},
			}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
		case "tools/list":
			if err := json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      single.ID,
				"result":  map[string]any{"tools": []string{"convert"}},
			}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
		default:
			if err := json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      single.ID,
				"error":   map[string]any{"code": -32010, "message": "custom server failure"},
			}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
		}
	}))
	defer srv.Close()

	// Batch call.
	batchResp, err := ExecuteJSONRPC(t.Context(), Request{
		Protocol: ProtocolJSONRPC,
		URL:      srv.URL,
		JSONRPC: &JSONRPCConfig{
			Batch: []JSONRPCRequestItem{
				{Method: "add", Params: `[1,2]`, ID: "1"},
				{Method: "missing", ID: "2"},
			},
		},
	}, Limits{})
	if err != nil {
		t.Fatalf("batch ExecuteJSONRPC failed: %v", err)
	}

	if !batchResp.IsBatch || len(batchResp.Results) != 2 {
		t.Fatalf("unexpected batch response: %+v", batchResp)
	}

	if batchResp.Results[1].Error == nil || batchResp.Results[1].Error.Category != "Method not found" {
		t.Fatalf("unexpected batch error: %+v", batchResp.Results[1].Error)
	}

	// Notification call (204 empty body).
	notifResp, err := ExecuteJSONRPC(t.Context(), Request{
		Protocol: ProtocolJSONRPC,
		URL:      srv.URL,
		JSONRPC:  &JSONRPCConfig{Method: "notify", Notification: true},
	}, Limits{})
	if err != nil {
		t.Fatalf("notification failed: %v", err)
	}

	if notifResp.HTTP.StatusCode != http.StatusNoContent || len(notifResp.Results) != 0 {
		t.Fatalf("unexpected notification response: %+v", notifResp)
	}

	// MCP presets.
	presets := MCPPresets(srv.URL)
	if len(presets) != 3 {
		t.Fatalf("expected 3 MCP presets, got %d", len(presets))
	}

	initResp, err := ExecuteJSONRPC(t.Context(), presets[0].Request, Limits{})
	if err != nil {
		t.Fatalf("MCP initialize failed: %v", err)
	}

	if len(initResp.Results) != 1 || initResp.Results[0].Error != nil {
		t.Fatalf("unexpected MCP initialize result: %+v", initResp.Results)
	}
}
