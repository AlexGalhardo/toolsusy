package bootstrap

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	vukem "github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/config"

	"github.com/AlexGalhardo/transylo/internal/transcribe"
)

func modelApp(t *testing.T) (*vukem.App, *bytes.Buffer) {
	t.Helper()

	out := &bytes.Buffer{}

	app, err := New(
		vukem.WithEnv(os.DirFS(t.TempDir()), lookup(map[string]string{
			"APP_ENV":              "development",
			"APP_KEY":              config.GenerateKey(),
			"DATABASE_URL":         "file::memory:",
			"TRANSCRIBE_MODEL_DIR": t.TempDir(),
		})),
		vukem.WithStdout(out),
	)
	if err != nil {
		t.Fatal(err)
	}

	return app, out
}

// Without a name, or with one it does not know, the command says which models
// there are and downloads nothing.
func TestTheModelCommandListsWhatItCanInstall(t *testing.T) {
	t.Parallel()

	app, out := modelApp(t)

	if err := app.Call(t.Context(), "transcribe:model", nil); !errors.Is(err, vukem.ErrUsage) {
		t.Errorf("without a name: %v", err)
	}

	for _, m := range transcribe.Models() {
		if !strings.Contains(out.String(), m.Name) {
			t.Errorf("the list lacks %s:\n%s", m.Name, out)
		}
	}

	if err := app.Call(t.Context(), "transcribe:model", []string{"huge"}); !errors.Is(err, transcribe.ErrUnknownModel) {
		t.Errorf("an unknown name: %v", err)
	}
}

func TestDownloadProgressPrintsOneLineForEachTenPercent(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	progress := printProgress(&out)
	for done := int64(0); done <= 200<<20; done += 1 << 20 {
		progress(done, 200<<20)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 11 || !strings.Contains(lines[0], "0%") || lines[10] != "100% of 200 MB" {
		t.Errorf("%d lines:\n%s", len(lines), out.String())
	}
}
