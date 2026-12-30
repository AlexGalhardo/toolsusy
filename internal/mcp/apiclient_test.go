package mcp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/mcp"
	"github.com/AlexGalhardo/toolsusy/internal/toolkit"
)

func TestNetworkAPIToolsDisabledByDefault(t *testing.T) {
	t.Parallel()

	srv := mcp.New(toolkit.NewRunner(toolkit.Config{}, nil), "0.13.0")

	resp, send := srv.Handle(t.Context(), mcp.Request{
		JSONRPC: "2.0",
		ID:      json.RawMessage("1"),
		Method:  "tools/list",
	})
	if !send || resp.Error != nil {
		t.Fatalf("tools/list failed: %+v", resp)
	}

	listed, ok := resp.Result.(map[string]any)["tools"].([]mcp.Tool)
	if !ok {
		t.Fatalf("unexpected tools result: %T", resp.Result)
	}

	if len(listed) != 66 {
		t.Fatalf("default tools/list returned %d tools, want 66", len(listed))
	}

	callResp, _ := srv.Handle(t.Context(), mcp.Request{
		JSONRPC: "2.0",
		ID:      json.RawMessage("2"),
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name":"api-http","arguments":{"method":"GET","url":"http://127.0.0.1:9999"}}`),
	})
	if callResp.Error != nil {
		t.Fatalf("expected structured tool error, got rpc error: %+v", callResp.Error)
	}

	resMap := callResp.Result.(map[string]any)
	if resMap["isError"] != true {
		t.Fatalf("expected isError=true when --allow-network is off, got %+v", resMap)
	}
}

func TestNetworkAPIToolsAllowNetworkAndAllowHosts(t *testing.T) {
	t.Parallel()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"method": r.Method, "path": r.URL.Path})
	}))
	defer ts.Close()

	parsed, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatal(err)
	}

	srv := mcp.New(toolkit.NewRunner(toolkit.Config{}, nil), "0.13.0")
	srv.AllowNetwork = true
	srv.AllowHosts = []string{parsed.Hostname()}

	listResp, _ := srv.Handle(t.Context(), mcp.Request{
		JSONRPC: "2.0",
		ID:      json.RawMessage("1"),
		Method:  "tools/list",
	})
	listed := listResp.Result.(map[string]any)["tools"].([]mcp.Tool)
	if len(listed) != 70 {
		t.Fatalf("allow-network tools/list returned %d tools, want 70", len(listed))
	}

	// Allowed host succeeds.
	params, err := json.Marshal(map[string]any{
		"name": "api-http",
		"arguments": map[string]any{
			"method": "GET",
			"url":    ts.URL + "/ping",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	okResp, _ := srv.Handle(t.Context(), mcp.Request{
		JSONRPC: "2.0",
		ID:      json.RawMessage("2"),
		Method:  "tools/call",
		Params:  params,
	})
	okMap := okResp.Result.(map[string]any)
	if okMap["isError"] != false {
		t.Fatalf("allowed host failed: %+v", okMap)
	}

	// Disallowed host fails closed before dialing.
	deniedParams, err := json.Marshal(map[string]any{
		"name": "api-http",
		"arguments": map[string]any{
			"method": "GET",
			"url":    "https://blocked.example.com/secret",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	deniedResp, _ := srv.Handle(t.Context(), mcp.Request{
		JSONRPC: "2.0",
		ID:      json.RawMessage("3"),
		Method:  "tools/call",
		Params:  deniedParams,
	})
	deniedMap := deniedResp.Result.(map[string]any)
	if deniedMap["isError"] != true {
		t.Fatalf("disallowed host should fail closed: %+v", deniedMap)
	}
}
