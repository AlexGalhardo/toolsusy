package desktopui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/apiclientlab"
)

func TestAPIClientRESTEnvVarsPreviewCapAndCurlCopy(t *testing.T) {
	var largePayload strings.Builder
	largePayload.WriteString(`{"ok":true,"items":[`)
	for i := range 500 {
		if i > 0 {
			largePayload.WriteByte(',')
		}
		fmt.Fprintf(&largePayload, `{"idx":%d,"text":"0123456789abcdefghijklmnopqrstuvwxyz"}`, i)
	}
	largePayload.WriteString(`],"tail":"TAIL_MARKER_API"}`)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/echo":
			bodyBytes, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Echo-Auth", r.Header.Get("Authorization"))
			if err := json.NewEncoder(w).Encode(map[string]string{
				"method": r.Method,
				"query":  r.URL.Query().Get("page"),
				"header": r.Header.Get("X-Custom"),
				"auth":   r.Header.Get("Authorization"),
				"body":   string(bodyBytes),
			}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
		case "/v1/large":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(largePayload.String()))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t),
		Secrets: newMemorySecrets(),
	})
	signUp(t, b, "apirest@example.com")

	savedFile := filepath.Join(t.TempDir(), "resp.json")
	host := &fakeHost{savedPath: savedFile}
	app, err := NewApp(t.Context(), b, host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	tt := ui.NewTester(app.View, 1400, 900)
	t.Cleanup(tt.Close)

	// Navigate to API Client via sidebar.
	if err := tt.Click("API Client"); err != nil {
		t.Fatalf("click API Client: %v", err)
	}
	tt.Frame()
	if app.ActiveRoute.Peek() != RouteAPIClient {
		t.Fatalf("ActiveRoute = %q, want %q", app.ActiveRoute.Peek(), RouteAPIClient)
	}

	// Configure Environment {{base_url}} and secret {{token}} in Local env.
	app.APIActiveEnvIdx.Set(1)
	app.APIEnvVarKey.Set("base_url")
	app.APIEnvVarVal.Set(srv.URL)
	app.APIEnvVarSecret.Set(false)
	app.AddAPIEnvVar()

	app.APIEnvVarKey.Set("token")
	app.APIEnvVarVal.Set("super-secret-bearer")
	app.APIEnvVarSecret.Set(true)
	app.AddAPIEnvVar()

	// Compose a POST request with {{var}} placeholders, query param, header, Bearer auth, and JSON body.
	app.APIMethod.Set(http.MethodPost)
	app.APIURL.Set("{{base_url}}/v1/echo")
	app.APIParams.Set([]apiclientlab.KeyValue{{Key: "page", Value: "2", Enabled: true}})
	app.APIHeaders.Set([]apiclientlab.KeyValue{{Key: "X-Custom", Value: "toolsusy", Enabled: true}})
	app.APIAuthType.Set(1) // Bearer
	app.APIAuthToken.Set("{{token}}")
	app.APIBodyMode.Set(1) // JSON
	app.APIBodyRaw.Set(`{"ping":"pong"}`)
	tt.Frame()

	// Copy as cURL must mask the secret token.
	app.CopyAPIAsCURL()
	tt.Frame()
	curlCmd := tt.Clipboard()
	if !strings.Contains(curlCmd, srv.URL+"/v1/echo") || strings.Contains(curlCmd, "super-secret-bearer") {
		t.Fatalf("Copy as cURL failed to resolve URL or leaked secret: %q", curlCmd)
	}

	// Send REST request and verify response inspector.
	if err := tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	waitFor(t, tt, "REST response ready", func() bool {
		return !app.APIBusy.Peek() && app.APIResp.Peek().Ready
	})

	resp := app.APIResp.Peek()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("StatusCode = %d, want 200 (err=%q)", resp.StatusCode, app.APIError.Peek())
	}
	if !strings.Contains(resp.PrettyBody, `"auth": "Bearer super-secret-bearer"`) ||
		!strings.Contains(resp.PrettyBody, `"query": "2"`) ||
		!strings.Contains(resp.PrettyBody, `"header": "toolsusy"`) {
		t.Fatalf("unexpected REST pretty response: %s", resp.PrettyBody)
	}

	// Switch inspector tabs (Headers, Timings) and verify rendering.
	app.APIRespTab.Set(2) // Headers
	tt.Frame()
	if !tt.HasText("X-Echo-Auth") {
		t.Fatalf("expected X-Echo-Auth header in Headers tab, texts=%q", tt.Texts())
	}
	app.APIRespTab.Set(4) // Timings
	tt.Frame()
	if !tt.HasText("TTFB") {
		t.Fatalf("expected TTFB in Timings tab, texts=%q", tt.Texts())
	}

	// Test 16 KB UI preview cap + full Copy and full Save.
	app.APIMethod.Set(http.MethodGet)
	app.APIURL.Set("{{base_url}}/v1/large")
	app.APIParams.Set(nil)
	app.APIBodyMode.Set(0)
	app.APIRespTab.Set(0)
	tt.Frame()

	app.SendAPIRequest()
	waitFor(t, tt, "large REST response", func() bool {
		return !app.APIBusy.Peek() && strings.Contains(app.APIResp.Peek().RawBody, "TAIL_MARKER_API")
	})

	notice := app.t("dev.preview_cut", maxPreview>>10)
	if !tt.HasText(notice) {
		t.Fatalf("expected 16 KB preview cut notice %q, texts=%q", notice, tt.Texts())
	}
	if tt.HasText("TAIL_MARKER_API") {
		t.Fatal("rendered preview must cap output at 16 KB and hide tail marker")
	}

	app.CopyAPIResponseBody()
	if !strings.Contains(tt.Clipboard(), "TAIL_MARKER_API") {
		t.Fatal("CopyAPIResponseBody must copy full untruncated response")
	}

	app.SaveAPIResponseBodyAsync()
	waitFor(t, tt, "saved API response file", func() bool {
		_, statErr := os.Stat(savedFile)
		return statErr == nil
	})
	rawSaved, err := os.ReadFile(savedFile)
	if err != nil || !strings.Contains(string(rawSaved), "TAIL_MARKER_API") {
		t.Fatalf("saved response missing full content: err=%v len=%d", err, len(rawSaved))
	}

	// Unified History ledger (Plan 020) should have recorded the API Client run with safe SourceURL.
	runs := app.RecentRuns.Peek()
	if len(runs) == 0 || runs[0].ToolName != "api-client" || !IsSafeHTTPURL(runs[0].SourceURL) {
		t.Fatalf("expected unified history to include api-client run with safe URL, got %+v", runs)
	}

	checkHygiene(t, tt)
}

func TestAPIClientGraphQLIntrospectionJSONRPCImportAndSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/graphql":
			var body struct {
				Query string `json:"query"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(body.Query, "__schema") {
				_, _ = w.Write([]byte(`{
					"data": {
						"__schema": {
							"queryType": {"name": "Query"},
							"types": [
								{
									"kind": "OBJECT",
									"name": "Query",
									"fields": [
										{"name": "health", "type": {"kind": "SCALAR", "name": "String"}}
									]
								}
							]
						}
					}
				}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"health":"ok"}}`))

		case "/rpc":
			var rpcReq struct {
				JSONRPC string `json:"jsonrpc"`
				Method  string `json:"method"`
				ID      any    `json:"id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&rpcReq)
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      rpcReq.ID,
				"result":  map[string]any{"tools": []string{"image-convert"}, "method": rpcReq.Method},
			}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}

		case "/events":
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			flusher, _ := w.(http.Flusher)
			_, _ = w.Write([]byte("event: ping\ndata: {\"tick\":1}\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
			<-r.Context().Done()

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t),
		Secrets: newMemorySecrets(),
	})
	signUp(t, b, "apiproto@example.com")

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	tt := ui.NewTester(app.View, 1400, 900)
	t.Cleanup(tt.Close)

	app.OpenAPIClient()
	tt.Frame()

	// 1. GraphQL Introspection & Query.
	app.APIProtocol.Set(apiProtoGraphQL)
	app.APIURL.Set(srv.URL + "/graphql")
	tt.Frame()

	app.IntrospectGraphQL()
	waitFor(t, tt, "GraphQL schema introspected", func() bool {
		return !app.APIGQLSchemaBusy.Peek() && app.APIGQLSchema.Peek() != nil
	})
	if !tt.HasText("health: String") {
		t.Fatalf("expected introspected GraphQL field 'health: String', texts=%q", tt.Texts())
	}

	app.APIGQLQuery.Set("query { health }")
	app.SendAPIRequest()
	waitFor(t, tt, "GraphQL response", func() bool {
		return !app.APIBusy.Peek() && strings.Contains(app.APIResp.Peek().RawBody, `"health":"ok"`)
	})

	// 2. JSON-RPC 2.0 + MCP tools/list preset.
	app.APIProtocol.Set(apiProtoJSONRPC)
	app.LoadAPIRequest(apiclientlab.NewMCPToolsListRequest(srv.URL + "/rpc"))
	tt.Frame()

	app.SendAPIRequest()
	waitFor(t, tt, "JSON-RPC response", func() bool {
		return !app.APIBusy.Peek() && strings.Contains(app.APIResp.Peek().RawBody, `"tools/list"`)
	})

	// 3. Import cURL command.
	app.APIShowImport.Set(true)
	app.APIImportMode.Set(0)
	app.APIImportDraft.Set(`curl -X PUT -H "X-Imported: yes" https://example.com/imported`)
	tt.Frame()
	app.ImportAPIDraft()
	waitFor(t, tt, "cURL imported", func() bool {
		return !app.APIShowImport.Peek() && app.APIURL.Peek() == "https://example.com/imported"
	})
	if app.APIMethod.Peek() != http.MethodPut {
		t.Fatalf("imported method = %q, want PUT", app.APIMethod.Peek())
	}

	// 4. Live SSE stream connect, receive event, filter, disconnect.
	app.APIProtocol.Set(apiProtoStream)
	app.APIStreamKind.Set(1) // SSE
	app.APIURL.Set(srv.URL + "/events")
	tt.Frame()

	app.ConnectAPIStream()
	waitFor(t, tt, "SSE event received", func() bool {
		return len(app.APIStreamLog.Peek()) > 0 && tt.HasText(`{"tick":1}`)
	})

	app.DisconnectAPIStream()
	waitFor(t, tt, "SSE disconnected", func() bool {
		return !app.APIStreamConnected.Peek()
	})

	// 5. SignOut resets and cancels cleanly.
	app.SignOut()
	tt.Frame()
	if app.APIURL.Peek() != "" || len(app.APIStreamLog.Peek()) != 0 || app.APIResp.Peek().Ready {
		t.Fatal("expected SignOut to reset API Client state cleanly")
	}

	checkHygiene(t, tt)
}
