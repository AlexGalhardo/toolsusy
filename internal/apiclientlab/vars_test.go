package apiclientlab

import (
	"slices"
	"strings"
	"testing"
)

func TestResolveString(t *testing.T) {
	t.Parallel()

	vars := map[string]string{
		"host":   "api.example.com",
		"token":  "s3cr3t-{{nested}}",
		"nested": "SHOULD_NOT_EXPAND",
	}

	got, missing := ResolveString("https://{{ host }}/v1?auth={{token}}&a={{zeta}}&b={{alpha}}&c={{zeta}}", vars)
	want := "https://api.example.com/v1?auth=s3cr3t-{{nested}}&a={{zeta}}&b={{alpha}}&c={{zeta}}"
	if got != want {
		t.Fatalf("ResolveString() = %q, want %q", got, want)
	}

	wantMissing := []string{"alpha", "zeta"}
	if !slices.Equal(missing, wantMissing) {
		t.Fatalf("missing = %v, want %v", missing, wantMissing)
	}

	for _, name := range missing {
		if strings.Contains(name, "s3cr3t") || strings.Contains(name, "SHOULD_NOT_EXPAND") {
			t.Fatalf("unresolved list leaked secret value: %q", name)
		}
	}
}

func TestResolveRequestAcrossProtocols(t *testing.T) {
	t.Parallel()

	orig := Request{
		Protocol: ProtocolREST,
		Method:   "POST",
		URL:      "{{base}}/items/{{item_id}}",
		Headers: []KeyValue{
			{Key: "X-{{hdr_key}}", Value: "val-{{hdr_val}}", Enabled: true},
		},
		QueryParams: []KeyValue{
			{Key: "q", Value: "{{query_val}}", Enabled: true},
		},
		Auth: AuthConfig{
			Type:        AuthBearer,
			Token:       "{{secret_token}}",
			Username:    "{{user}}",
			Password:    "{{pass}}",
			APIKeyName:  "{{key_name}}",
			APIKeyValue: "{{key_val}}",
		},
		Body: BodyConfig{
			Mode:        BodyJSON,
			Raw:         `{"id":"{{item_id}}","missing":"{{missing_body}}"}`,
			ContentType: "{{ct}}",
			Form:        []KeyValue{{Key: "f", Value: "{{form_v}}", Enabled: true}},
			Multipart:   []MultipartField{{Key: "m", Value: "{{mp_v}}", FilePath: "{{mp_path}}", Enabled: true}},
		},
		GraphQL: &GraphQLConfig{
			Query:         "query {{op}} { item(id: {{item_id}}) { id } }",
			OperationName: "{{op}}",
			Variables:     `{"id":"{{item_id}}"}`,
		},
		JSONRPC: &JSONRPCConfig{
			Method: "{{rpc_method}}",
			Params: `{"v":"{{rpc_param}}"}`,
			ID:     "{{rpc_id}}",
			Batch: []JSONRPCRequestItem{
				{Method: "{{rpc_method}}", Params: `["{{missing_batch}}"]`, ID: "1"},
			},
		},
		GRPC: &GRPCConfig{
			Service:  "{{grpc_svc}}",
			Method:   "{{grpc_meth}}",
			Payload:  `{"msg":"{{grpc_msg}}"}`,
			Metadata: []KeyValue{{Key: "x-meta", Value: "{{grpc_meta}}", Enabled: true}},
		},
		Subprotocols: []string{"{{subproto}}"},
	}

	env := []EnvVar{
		{Key: "base", Value: "https://example.test", Enabled: true},
		{Key: "item_id", Value: "42", Enabled: true},
		{Key: "hdr_key", Value: "Custom", Enabled: true},
		{Key: "hdr_val", Value: "ok", Enabled: true},
		{Key: "query_val", Value: "search", Enabled: true},
		{Key: "secret_token", Value: "top-secret-tok", Enabled: true, Secret: true},
		{Key: "disabled_var", Value: "ignored", Enabled: false},
		{Key: "user", Value: "alice", Enabled: true},
		{Key: "pass", Value: "pw", Enabled: true, Secret: true},
		{Key: "key_name", Value: "X-Key", Enabled: true},
		{Key: "key_val", Value: "kv", Enabled: true, Secret: true},
		{Key: "ct", Value: "application/json", Enabled: true},
		{Key: "form_v", Value: "fv", Enabled: true},
		{Key: "mp_v", Value: "mv", Enabled: true},
		{Key: "mp_path", Value: "/tmp/a.txt", Enabled: true},
		{Key: "op", Value: "GetItem", Enabled: true},
		{Key: "rpc_method", Value: "ping", Enabled: true},
		{Key: "rpc_param", Value: "p1", Enabled: true},
		{Key: "rpc_id", Value: "99", Enabled: true},
		{Key: "grpc_svc", Value: "demo.Echo", Enabled: true},
		{Key: "grpc_meth", Value: "Say", Enabled: true},
		{Key: "grpc_msg", Value: "hello", Enabled: true},
		{Key: "grpc_meta", Value: "mval", Enabled: true},
		{Key: "subproto", Value: "chat.v1", Enabled: true},
	}

	resolved, missing := ResolveRequest(orig, env)
	if resolved.URL != "https://example.test/items/42" {
		t.Fatalf("URL = %q", resolved.URL)
	}

	if orig.URL != "{{base}}/items/{{item_id}}" {
		t.Fatalf("ResolveRequest mutated original request")
	}

	if resolved.Auth.Token != "top-secret-tok" {
		t.Fatalf("Auth.Token = %q", resolved.Auth.Token)
	}

	if resolved.GraphQL.OperationName != "GetItem" || resolved.JSONRPC.Method != "ping" ||
		resolved.GRPC.Payload != `{"msg":"hello"}` {
		t.Fatalf(
			"protocol fields not resolved: gql=%+v rpc=%+v grpc=%+v",
			resolved.GraphQL,
			resolved.JSONRPC,
			resolved.GRPC,
		)
	}

	if resolved.Subprotocols[0] != "chat.v1" {
		t.Fatalf("subprotocol = %q", resolved.Subprotocols[0])
	}

	wantMissing := []string{"missing_batch", "missing_body"}
	if !slices.Equal(missing, wantMissing) {
		t.Fatalf("missing = %v, want %v", missing, wantMissing)
	}
}

func TestRedactRequest(t *testing.T) {
	t.Parallel()

	req := Request{
		URL: "https://example.test",
		Auth: AuthConfig{
			Type:        AuthBearer,
			Token:       "bearer-secret",
			Password:    "basic-pass",
			APIKeyValue: "api-secret",
		},
		Headers: []KeyValue{
			{Key: "Authorization", Value: "Bearer raw", Enabled: true},
			{Key: "X-Custom-Secret", Value: "hidden", Enabled: true, Secret: true},
			{Key: "Accept", Value: "application/json", Enabled: true},
		},
		QueryParams: []KeyValue{
			{Key: "token", Value: "qsecret", Enabled: true, Secret: true},
		},
		GRPC: &GRPCConfig{
			Metadata: []KeyValue{
				{Key: "authorization", Value: "Bearer g", Enabled: true},
			},
		},
	}

	redacted := RedactRequest(req)
	if redacted.Auth.Token != redactedPlaceholder || redacted.Auth.Password != redactedPlaceholder ||
		redacted.Auth.APIKeyValue != redactedPlaceholder {
		t.Fatalf("auth not redacted: %+v", redacted.Auth)
	}

	if redacted.Headers[0].Value != redactedPlaceholder || redacted.Headers[1].Value != redactedPlaceholder {
		t.Fatalf("sensitive headers not redacted: %+v", redacted.Headers)
	}

	if redacted.Headers[2].Value != "application/json" {
		t.Fatalf("non-sensitive header altered: %+v", redacted.Headers[2])
	}

	if redacted.QueryParams[0].Value != redactedPlaceholder {
		t.Fatalf("secret query param not redacted")
	}

	if redacted.GRPC.Metadata[0].Value != redactedPlaceholder {
		t.Fatalf("grpc metadata not redacted")
	}
}
