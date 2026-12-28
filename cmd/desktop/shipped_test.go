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
// what people get. It must stay the web pages in a window, which reach every
// tool, until the native app in ./cmd/transylo-desktop does the same.
func TestTheShippedDesktopAppStillServesEveryTool(t *testing.T) {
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
		"github.com/wailsapp/wails/v3/pkg/application",
		"github.com/AlexGalhardo/transylo/internal/desktop",
	} {
		if !slices.Contains(imports, want) {
			t.Errorf("cmd/desktop no longer imports %s", want)
		}
	}

	if slices.Contains(imports, "github.com/AlexGalhardo/transylo/internal/desktopui") {
		t.Error("cmd/desktop opens the native UI, which does not have every catalogue tool yet")
	}
}
