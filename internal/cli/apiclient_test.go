package cli_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/encoding"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/AlexGalhardo/toolsusy/internal/apiclientlab"
)

func TestHTTPCommandRESTAndJSONOutput(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"method": r.Method,
			"auth":   r.Header.Get("Authorization"),
			"custom": r.Header.Get("X-Test"),
			"body":   string(body),
		})
	}))
	defer srv.Close()

	res := execute(t, nil,
		"http", "POST", srv.URL+"/items",
		"-H", "X-Test: hello",
		"--bearer", "tok123",
		"-d", `{"name":"widget"}`,
		"--json",
	)
	if res.code != 0 {
		t.Fatalf("exit %d: stderr=%s", res.code, res.stderr)
	}

	var out struct {
		StatusCode int    `json:"status_code"`
		Body       string `json:"body"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &out); err != nil {
		t.Fatalf("decode json: %v\nstdout=%s", err, res.stdout)
	}

	if out.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want 200", out.StatusCode)
	}

	var echoed map[string]string
	if err := json.Unmarshal([]byte(out.Body), &echoed); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	if echoed["method"] != "POST" || echoed["auth"] != "Bearer tok123" || echoed["custom"] != "hello" {
		t.Fatalf("unexpected echo: %+v", echoed)
	}

	if !strings.Contains(echoed["body"], "widget") {
		t.Fatalf("body=%q, want widget", echoed["body"])
	}
}

func TestGraphQLCommandQueryAndIntrospect(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)

		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(payload.Query, "__schema") {
			_, _ = io.WriteString(
				w,
				`{"data":{"__schema":{"queryType":{"name":"Query"},"types":[{"kind":"OBJECT","name":"Query","fields":[{"name":"ping","args":[],"type":{"kind":"SCALAR","name":"String"}}]}]}}}`,
			)
			return
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{"hello": payload.Variables["name"]},
		})
	}))
	defer srv.Close()

	// Inline query + variables.
	res := execute(t, nil,
		"graphql", srv.URL,
		"--query", "query Hi($name: String!) { hello(name: $name) }",
		"--vars", `{"name":"Toolsusy"}`,
	)
	if res.code != 0 {
		t.Fatalf("exit %d: stderr=%s", res.code, res.stderr)
	}

	if !strings.Contains(res.stdout, "Toolsusy") {
		t.Fatalf("stdout=%q, want Toolsusy", res.stdout)
	}

	// Introspection mode.
	intro := execute(t, nil, "graphql", srv.URL, "--introspect", "--json")
	if intro.code != 0 {
		t.Fatalf("introspect exit %d: stderr=%s", intro.code, intro.stderr)
	}

	if !strings.Contains(intro.stdout, `"ping"`) {
		t.Fatalf("introspect stdout=%q, want ping field", intro.stdout)
	}
}

func TestJSONRPCCommand(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			ID     any             `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  map[string]any{"called": req.Method},
		})
	}))
	defer srv.Close()

	res := execute(t, nil,
		"jsonrpc", srv.URL, "tools/list",
		"--params", `{"cursor":"0"}`,
		"--json",
	)
	if res.code != 0 {
		t.Fatalf("exit %d: stderr=%s", res.code, res.stderr)
	}

	if !strings.Contains(res.stdout, `"called":"tools/list"`) {
		t.Fatalf("stdout=%q, want called tools/list", res.stdout)
	}
}

func TestCollectionRunPassFailAndBail(t *testing.T) {
	t.Parallel()

	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"ok":true}`)
		case "/fail":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"err":"boom"}`)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	colPath := filepath.Join(dir, "suite.json")
	envPath := filepath.Join(dir, "env.json")

	col := apiclientlab.Collection{
		Name: "Smoke",
		Items: []apiclientlab.CollectionItem{
			{
				Name:    "Health",
				Request: apiclientlab.Request{Protocol: apiclientlab.ProtocolREST, Method: "GET", URL: "{{base}}/ok"},
			},
			{
				Name:    "Failing",
				Request: apiclientlab.Request{Protocol: apiclientlab.ProtocolREST, Method: "GET", URL: "{{base}}/fail"},
			},
			{
				Name: "AfterFail",
				Request: apiclientlab.Request{
					Protocol: apiclientlab.ProtocolREST,
					Method:   "GET",
					URL:      "{{base}}/after",
				},
			},
		},
	}

	rawCol, err := apiclientlab.ExportToolsusyCollection(col, apiclientlab.ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(colPath, rawCol, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(envPath, []byte(`{"base":"`+srv.URL+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	res := execute(t, nil, "collection", "run", colPath, "--env", envPath, "--bail", "--json")
	if res.code != 1 {
		t.Fatalf("exit=%d, want 1; stdout=%s stderr=%s", res.code, res.stdout, res.stderr)
	}

	var report struct {
		Total  int `json:"total"`
		Passed int `json:"passed"`
		Failed int `json:"failed"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &report); err != nil {
		t.Fatalf("decode report: %v\nstdout=%s", err, res.stdout)
	}

	if report.Passed != 1 || report.Failed != 1 || hits != 2 {
		t.Fatalf("report=%+v hits=%d, want passed=1 failed=1 hits=2 (bail)", report, hits)
	}
}

type rawProtoCodec struct{}

func (rawProtoCodec) Name() string { return "proto" }

func (rawProtoCodec) Marshal(v any) ([]byte, error) {
	if msg, ok := v.(proto.Message); ok {
		return proto.Marshal(msg)
	}

	return nil, nil
}

func (rawProtoCodec) Unmarshal(data []byte, v any) error {
	if msg, ok := v.(proto.Message); ok {
		return proto.Unmarshal(data, msg)
	}

	return nil
}

func TestGRPCCommandWithProtoFile(t *testing.T) {
	t.Parallel()

	const protoSrc = `syntax = "proto3";
package cli.demo;
service Echo {
  rpc Say (SayReq) returns (SayResp);
}
message SayReq {
  string text = 1;
}
message SayResp {
  string reply = 1;
}
`

	dir := t.TempDir()
	protoPath := filepath.Join(dir, "echo.proto")
	if err := os.WriteFile(protoPath, []byte(protoSrc), 0o600); err != nil {
		t.Fatal(err)
	}

	fdp, err := apiclientlab.ParseProtoSource("echo.proto", protoSrc)
	if err != nil {
		t.Fatal(err)
	}

	files, err := protodesc.NewFiles(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{fdp}})
	if err != nil {
		t.Fatal(err)
	}

	reqDesc, _ := files.FindDescriptorByName("cli.demo.SayReq")
	respDesc, _ := files.FindDescriptorByName("cli.demo.SayResp")
	reqMD := reqDesc.(protoreflect.MessageDescriptor)
	respMD := respDesc.(protoreflect.MessageDescriptor)

	lis, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer lis.Close()

	gs := grpc.NewServer(grpc.ForceServerCodec(rawProtoCodec{}))
	encoding.RegisterCodec(rawProtoCodec{})
	gs.RegisterService(&grpc.ServiceDesc{
		ServiceName: "cli.demo.Echo",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "Say",
				Handler: func(_ any, _ context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
					in := dynamicpb.NewMessage(reqMD)
					if err := dec(in); err != nil {
						return nil, err
					}

					txt := in.Get(reqMD.Fields().ByName("text")).String()
					out := dynamicpb.NewMessage(respMD)
					out.Set(respMD.Fields().ByName("reply"), protoreflect.ValueOfString("echo:"+txt))

					return out, nil
				},
			},
		},
	}, new(any))

	go func() { _ = gs.Serve(lis) }()
	defer gs.Stop()

	res := execute(t, nil,
		"grpc", lis.Addr().String(), "cli.demo.Echo/Say",
		"--proto", protoPath,
		"--plaintext",
		"-d", `{"text":"hi"}`,
		"--json",
	)
	if res.code != 0 {
		t.Fatalf("grpc exit %d: stderr=%s stdout=%s", res.code, res.stderr, res.stdout)
	}

	if !strings.Contains(res.stdout, "echo:hi") {
		t.Fatalf("grpc stdout=%q, want echo:hi", res.stdout)
	}
}
