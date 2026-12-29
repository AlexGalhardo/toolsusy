package mcp_test

import (
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
	"github.com/AlexGalhardo/toolsusy/internal/mcp"
	"github.com/AlexGalhardo/toolsusy/internal/toolkit"
)

func TestLocalDevtoolsRunOfflineWithoutServerOrKey(t *testing.T) {
	t.Parallel()

	// No HTTP server and no API key configured: local tools must still execute.
	srv := mcp.New(toolkit.NewRunner(toolkit.Config{BaseURL: "http://127.0.0.1:1"}, nil), "test")

	t.Run("json-format happy path and invalid syntax", func(t *testing.T) {
		t.Parallel()

		res := call(t, srv, "json-format", map[string]any{
			"input":     `{"z":1,"a":[true,null]}`,
			"indent":    0,
			"sort_keys": true,
		})
		if res["isError"] == true {
			t.Fatalf("json-format failed: %v", res)
		}

		got := structured(t, res)
		if got["output"] != `{"a":[true,null],"z":1}` {
			t.Fatalf("output = %v", got["output"])
		}

		bad := call(t, srv, "json-format", map[string]any{"input": `{"broken": }`})
		if bad["isError"] != true || structured(t, bad)["error"].(map[string]any)["code"] != toolkit.CodeInvalidInput {
			t.Fatalf("expected invalid_input for broken JSON, got %v", bad)
		}
	})

	t.Run("data-convert happy path and unknown format", func(t *testing.T) {
		t.Parallel()

		res := call(t, srv, "data-convert", map[string]any{
			"input": "name,count\nToolsusy,56\n",
			"from":  "csv",
			"to":    "json",
		})
		if res["isError"] == true {
			t.Fatalf("data-convert failed: %v", res)
		}

		got := structured(t, res)
		out, _ := got["output"].(string)
		if !strings.Contains(out, `"Toolsusy"`) || !strings.Contains(out, `"56"`) {
			t.Fatalf("unexpected JSON output: %q", out)
		}

		bad := call(t, srv, "data-convert", map[string]any{
			"input": "a: 1",
			"from":  "toml",
			"to":    "json",
		})
		if bad["isError"] != true || structured(t, bad)["error"].(map[string]any)["code"] != toolkit.CodeInvalidInput {
			t.Fatalf("expected invalid_input for unsupported format, got %v", bad)
		}
	})

	t.Run("token-count happy path and >2 MiB input cap", func(t *testing.T) {
		t.Parallel()

		res := call(t, srv, "token-count", map[string]any{
			"input": "Toolsusy runs offline.",
		})
		if res["isError"] == true {
			t.Fatalf("token-count failed: %v", res)
		}

		got := structured(t, res)
		if got["words"] != float64(3) || got["tokens"].(float64) < 3 {
			t.Fatalf("unexpected token-count result: %v", got)
		}

		oversized := call(t, srv, "token-count", map[string]any{
			"input": strings.Repeat("x", devtools.MaxInput+1),
		})
		if oversized["isError"] != true ||
			structured(t, oversized)["error"].(map[string]any)["code"] != toolkit.CodeFileTooLarge {
			t.Fatalf("expected file_too_large for >2 MiB input, got %v", oversized)
		}
	})
}
