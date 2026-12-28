package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/AlexGalhardo/transylo/app/catalog"
	"github.com/AlexGalhardo/transylo/internal/engine"
	vipsimage "github.com/AlexGalhardo/transylo/internal/image"
	"github.com/AlexGalhardo/transylo/internal/jobs"
	"github.com/AlexGalhardo/transylo/internal/pdf"
)

func TestTheOCRToolReadsPicturesAsWellAsPDFs(t *testing.T) {
	t.Parallel()

	var accepted []string

	for _, tool := range pdfRegistered() {
		if tool.Name() == NamePDFOCR {
			accepted = tool.(jobs.Accepter).Accepted()
		}
	}

	for _, mime := range []string{
		"application/pdf", "image/png", "image/jpeg", "image/webp", "image/tiff", "image/bmp",
	} {
		if !slices.Contains(accepted, mime) {
			t.Errorf("pdf-ocr does not accept %s", mime)
		}
	}

	if slices.Contains(accepted, "image/svg+xml") {
		t.Error("pdf-ocr accepts SVG, which is XML no engine here may see unsanitised")
	}

	entry, ok := catalog.Find(NamePDFOCR)
	if !ok || !slices.Contains(entry.In, "PNG") || !slices.Contains(entry.Out, "TXT") {
		t.Errorf("the catalogue does not say pdf-ocr turns a picture into text: %v to %v", entry.In, entry.Out)
	}
}

// ocrEngines has every engine, and stands in for libvips and Tesseract.
type ocrEngines struct{ words string }

func (ocrEngines) Path(name string) (string, bool) { return name, true }

func (ocrEngines) Has(string) bool { return true }

func (e ocrEngines) Run(_ context.Context, cmd engine.Command) (engine.Result, error) {
	switch cmd.Path {
	case pdf.EngineVipsHeader:
		_, err := cmd.Stdout.Write([]byte("width: 200\nheight: 100\nvips-loader: jpegload\n"))

		return engine.Result{}, err
	case pdf.EngineTesseract:
		return engine.Result{}, os.WriteFile(cmd.Args[1]+".txt", []byte(e.words), 0o600)
	default:
		return engine.Result{}, nil
	}
}

func recognise(t *testing.T, words string, options PDFOCROptions) (pdfResult, error) {
	t.Helper()

	fake := ocrEngines{words: words}

	engines, err := pdf.NewEngines(fake, fake)
	if err != nil {
		t.Fatalf("engines: %v", err)
	}

	dir := t.TempDir()

	return ocrPDF(context.Background(), pdfWork[PDFOCROptions]{
		Engines: engines,
		Dir:     dir,
		Inputs:  []pdfInput{{Path: filepath.Join(dir, "input-0.jpg"), Name: "receipt.jpg", MIME: "image/jpeg"}},
		Options: options,
	})
}

func TestAPictureComesBackAsATextFile(t *testing.T) {
	t.Parallel()

	got, err := recognise(t, "total 10\n", PDFOCROptions{Languages: []string{"eng"}})
	if err != nil {
		t.Fatalf("ocr: %v", err)
	}

	if len(got.Outputs) != 1 || got.Outputs[0].Name != "receipt.txt" || got.Outputs[0].MIME != "text/plain" {
		t.Fatalf("outputs = %+v", got.Outputs)
	}

	body, err := os.ReadFile(got.Outputs[0].Path)
	if err != nil || string(body) != "total 10\n" {
		t.Errorf("text = %q, %v", body, err)
	}
}

// An empty file with no explanation reads as a broken tool.
func TestAPictureWithNoWordsSaysSo(t *testing.T) {
	t.Parallel()

	got, err := recognise(t, "", PDFOCROptions{Languages: []string{"eng"}})
	if err != nil {
		t.Fatalf("ocr: %v", err)
	}

	if got.Message != noWordsMessage {
		t.Errorf("message = %q", got.Message)
	}
}

func TestStraighteningAPictureIsRefusedRatherThanIgnored(t *testing.T) {
	t.Parallel()

	_, err := recognise(t, "x", PDFOCROptions{Languages: []string{"eng"}, Deskew: true})

	option, ok := errors.AsType[*pdf.OptionError](err)
	if !ok || option.Field != "deskew" {
		t.Fatalf("err = %v, want a refusal naming deskew", err)
	}
}

// The recogniser and libvips fail on a picture, so the refusal must not talk
// about a PDF.
func TestAPictureFailureIsWordedForAPicture(t *testing.T) {
	t.Parallel()

	for name, err := range map[string]error{
		"tesseract": &pdf.EngineError{Engine: pdf.EngineTesseract, Code: 1},
		"too large": &vipsimage.DimensionError{Width: 100_000, Height: 100_000},
		"markup":    &vipsimage.SVGError{Reason: "it is not an SVG document"},
		"unreadable": &vipsimage.EngineError{
			Doing: "read the image header", Kind: vipsimage.KindUnreadable,
		},
	} {
		got, ok := errors.AsType[*jobs.ConversionError](classifyPDF(err))
		if !ok {
			t.Fatalf("%s: not classified", name)
		}

		if got.Type == jobs.Internal {
			t.Errorf("%s was classified as internal", name)
		}
	}
}
