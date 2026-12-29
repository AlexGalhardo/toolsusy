package pdf_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
	vipsimage "github.com/AlexGalhardo/toolsusy/internal/image"
	"github.com/AlexGalhardo/toolsusy/internal/pdf"
)

// allEngines resolves every engine to its own name, except the missing ones.
type allEngines struct{ missing []string }

func (a allEngines) Path(name string) (string, bool) { return name, a.Has(name) }

func (a allEngines) Has(name string) bool { return !slices.Contains(a.missing, name) }

// ocrRunner stands in for libvips and Tesseract: it answers the header probe
// with a picture of the given width and writes what Tesseract would.
type ocrRunner struct {
	width    string
	commands []engine.Command
}

func (r *ocrRunner) Run(_ context.Context, cmd engine.Command) (engine.Result, error) {
	r.commands = append(r.commands, cmd)

	switch cmd.Path {
	case pdf.EngineVipsHeader:
		_, err := cmd.Stdout.Write([]byte("width: " + r.width + "\nheight: 100\nvips-loader: pngload\n"))

		return engine.Result{}, err
	case pdf.EngineTesseract:
		return engine.Result{}, os.WriteFile(cmd.Args[1]+".txt", []byte("recognised words\n"), 0o600)
	default:
		return engine.Result{}, nil
	}
}

func (r *ocrRunner) ran(name string) []engine.Command {
	var out []engine.Command

	for i := range r.commands {
		if r.commands[i].Path == name {
			out = append(out, r.commands[i])
		}
	}

	return out
}

func imageText(t *testing.T, registry pdf.Registry, runner *ocrRunner, languages ...string) (string, error) {
	t.Helper()

	engines, err := pdf.NewEngines(registry, runner)
	if err != nil {
		t.Fatalf("engines: %v", err)
	}

	dir := t.TempDir()
	out := filepath.Join(dir, "words.txt")

	return out, engines.ImageText(context.Background(), pdf.ImageTextRequest{
		Dir: dir, Input: filepath.Join(dir, "input-0.jpg"), Output: out, Languages: languages,
	})
}

// Tesseract is handed a PNG this service wrote, never the upload: a file
// Tesseract cannot identify is read as a list of other files to open, and a
// phone photograph lies on its side until libvips applies its orientation.
func TestTesseractReadsTheUprightCopyAndNeverTheUpload(t *testing.T) {
	t.Parallel()

	runner := &ocrRunner{width: "200"}

	out, err := imageText(t, allEngines{}, runner, "eng", "por")
	if err != nil {
		t.Fatalf("ImageText: %v", err)
	}

	body, err := os.ReadFile(out)
	if err != nil || string(body) != "recognised words\n" {
		t.Fatalf("output = %q, %v", body, err)
	}

	calls := runner.ran(pdf.EngineTesseract)
	if len(calls) != 1 {
		t.Fatalf("tesseract ran %d times, want 1", len(calls))
	}

	args := calls[0].Args
	if filepath.Base(args[0]) != "output.png" {
		t.Errorf("tesseract reads %q, want the PNG libvips wrote", args[0])
	}

	if got := strings.Join(args[2:], " "); got != "-l eng+por -c page_separator=" {
		t.Errorf("options = %q", got)
	}

	if !slices.Contains(calls[0].Env, "OMP_THREAD_LIMIT=1") {
		t.Errorf("tesseract's threads are not bounded: %v", calls[0].Env)
	}

	if calls[0].Network {
		t.Error("tesseract was given the network")
	}
}

func TestImageTextDefaultsToEnglish(t *testing.T) {
	t.Parallel()

	runner := &ocrRunner{width: "200"}
	if _, err := imageText(t, allEngines{}, runner); err != nil {
		t.Fatalf("ImageText: %v", err)
	}

	if got := strings.Join(runner.ran(pdf.EngineTesseract)[0].Args, " "); !strings.Contains(got, "-l eng ") {
		t.Errorf("args = %q, want English", got)
	}
}

func TestImageTextRefusesBeforeAnyProcess(t *testing.T) {
	t.Parallel()

	for name, run := range map[string]struct {
		registry  allEngines
		languages []string
		check     func(error) bool
	}{
		"a language that is not installed": {languages: []string{"deu"}, check: func(err error) bool {
			_, ok := errors.AsType[*pdf.OptionError](err)

			return ok
		}},
		"no tesseract": {registry: allEngines{missing: []string{pdf.EngineTesseract}}, check: missingEngine},
		"no libvips":   {registry: allEngines{missing: []string{pdf.EngineVips}}, check: missingEngine},
		"no vipsheader": {
			registry: allEngines{missing: []string{pdf.EngineVipsHeader}}, check: missingEngine,
		},
	} {
		runner := &ocrRunner{width: "200"}

		_, err := imageText(t, run.registry, runner, run.languages...)
		if !run.check(err) {
			t.Errorf("%s: err = %v", name, err)
		}

		if len(runner.commands) != 0 {
			t.Errorf("%s: %d processes started", name, len(runner.commands))
		}
	}
}

func missingEngine(err error) bool {
	_, ok := errors.AsType[*pdf.EngineMissingError](err)

	return ok
}

func TestAnOversizedPictureNeverReachesTesseract(t *testing.T) {
	t.Parallel()

	runner := &ocrRunner{width: "1000000"}

	_, err := imageText(t, allEngines{}, runner)
	if _, ok := errors.AsType[*vipsimage.DimensionError](err); !ok {
		t.Fatalf("err = %v, want a *image.DimensionError", err)
	}

	if len(runner.ran(pdf.EngineTesseract)) != 0 {
		t.Error("tesseract ran on an oversized picture")
	}
}

// The end to end assertion, which needs the real engines: a page with known
// words is rendered to a picture and read back.
func TestTheWordsOfAPictureAreRead(t *testing.T) {
	engines := testEngines(t, pdf.EnginePDFToPPM, pdf.EngineVips, pdf.EngineVipsHeader, pdf.EngineTesseract)
	dir := t.TempDir()

	document := writeNamedFixture(t, dir, "page.pdf", []string{"Invoice number seven"})
	page := renderPage(t, engines, dir, document, 1, "page")
	out := filepath.Join(dir, "words.txt")

	if err := engines.ImageText(context.Background(), pdf.ImageTextRequest{
		Dir: dir, Input: page.Path, Output: out,
	}); err != nil {
		t.Fatalf("ImageText: %v", err)
	}

	body, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read the words: %v", err)
	}

	if !strings.Contains(string(body), "Invoice number seven") {
		t.Errorf("recognised %q", body)
	}
}
