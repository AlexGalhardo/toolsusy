package main_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// The installers and release workflows build this command, so what it opens is
// what people get. Now that the native MyGo desktop UI has full parity with
// the catalogue (all 56 tools, 2FA, updates, MCP setup and speech models),
// cmd/desktop ships internal/desktopui directly without Wails or a WebView.
func TestTheShippedDesktopAppRunsNativeDesktopUI(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	var imports []string

	for _, name := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, spec := range f.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}

			imports = append(imports, path)
		}
	}

	for _, want := range []string{
		"github.com/egoist/mygo",
		"github.com/AlexGalhardo/transylo/internal/desktopui",
	} {
		if !slices.Contains(imports, want) {
			t.Errorf("cmd/desktop no longer imports %s", want)
		}
	}

	if slices.Contains(imports, "github.com/wailsapp/wails/v3/pkg/application") {
		t.Error("cmd/desktop still imports Wails after switching to native desktopui")
	}
}
