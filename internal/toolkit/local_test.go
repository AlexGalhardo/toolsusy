package toolkit_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
	"github.com/AlexGalhardo/toolsusy/internal/toolkit"
)

func mustJSON(t *testing.T, v map[string]any) json.RawMessage {
	t.Helper()

	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}

	return raw
}

func TestLocalToolsPrototypeDispatch(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"json-format", "data-convert", "token-count"} {
		if _, ok := toolkit.FindLocal(name); !ok {
			t.Fatalf("expected %q to be registered in LocalTools", name)
		}
	}

	if _, ok := toolkit.FindLocal("base64"); ok {
		t.Fatal("base64 should remain browser-only in this spike")
	}

	t.Run("json-format sorts keys and formats", func(t *testing.T) {
		t.Parallel()

		lt, _ := toolkit.FindLocal("json-format")
		args := mustJSON(t, map[string]any{
			"input":     `{"b":1,"a":2}`,
			"indent":    2,
			"sort_keys": true,
		})

		raw, err := lt.Run(t.Context(), args)
		if err != nil {
			t.Fatalf("json-format failed: %v", err)
		}

		got := raw.(toolkit.JSONFormatResult)
		want := "{\n  \"a\": 2,\n  \"b\": 1\n}"
		if got.Output != want {
			t.Fatalf("output = %q, want %q", got.Output, want)
		}
	})

	t.Run("data-convert JSON to YAML and CSV", func(t *testing.T) {
		t.Parallel()

		lt, _ := toolkit.FindLocal("data-convert")
		args := mustJSON(t, map[string]any{
			"input": `{"name":"Toolsusy","count":56}`,
			"from":  "json",
			"to":    "yaml",
		})

		raw, err := lt.Run(t.Context(), args)
		if err != nil {
			t.Fatalf("data-convert failed: %v", err)
		}

		got := raw.(toolkit.DataConvertResult)
		if !strings.Contains(got.Output, "name: Toolsusy") || !strings.Contains(got.Output, "count: 56") {
			t.Fatalf("unexpected YAML output: %q", got.Output)
		}
	})

	t.Run("token-count measures text offline", func(t *testing.T) {
		t.Parallel()

		lt, _ := toolkit.FindLocal("token-count")
		args := mustJSON(t, map[string]any{"input": "Hello world from Toolsusy."})

		raw, err := lt.Run(t.Context(), args)
		if err != nil {
			t.Fatalf("token-count failed: %v", err)
		}

		got := raw.(toolkit.TokenCountResult)
		if got.Tokens <= 0 || got.Words != 4 || got.Characters != len("Hello world from Toolsusy.") {
			t.Fatalf("unexpected stats: %+v", got)
		}
	})

	t.Run("rejects inputs larger than 2 MiB", func(t *testing.T) {
		t.Parallel()

		lt, _ := toolkit.FindLocal("token-count")
		oversized := strings.Repeat("a", devtools.MaxInput+1)
		args := mustJSON(t, map[string]any{"input": oversized})

		_, err := lt.Run(t.Context(), args)
		if err == nil || err.Code != toolkit.CodeFileTooLarge {
			t.Fatalf("err = %v, want code %s", err, toolkit.CodeFileTooLarge)
		}
	})
}
