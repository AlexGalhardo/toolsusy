package pdf

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	vipsimage "github.com/AlexGalhardo/toolsusy/internal/image"
)

// ocrTimeout bounds one OCR run. Recognition costs seconds per page, so a
// long scan needs minutes; the page cap keeps the worst case finite.
const ocrTimeout = 20 * time.Minute

// MaxOCRPages caps a scan. OCR is the most CPU-hungry operation in the
// service, and a bound the caller cannot raise is what keeps one request from
// holding a worker for an hour.
const MaxOCRPages = 100

// The OCR languages the image carries. A language is a Tesseract model that
// has to be installed, so the list is what the Dockerfile ships, not what
// Tesseract could do.
var ocrLanguages = []string{"eng", "por"}

// OCRLanguages returns the languages a client may name.
func OCRLanguages() []string { return slices.Clone(ocrLanguages) }

// OCRRequest is a scanned document to make searchable.
type OCRRequest struct {
	// Dir is the job's working directory.
	Dir string
	// Input and Output are PDFs inside Dir.
	Input, Output string
	// Languages are Tesseract codes from OCRLanguages. Empty means English.
	Languages []string
	// Deskew straightens pages that were scanned at a slight angle.
	Deskew bool
}

// OCR adds a text layer to a scanned PDF with OCRmyPDF and Tesseract.
//
// Pages that already carry text are left alone (--skip-text): redoing them
// would replace good text with a guess, and OCRmyPDF's default is to refuse
// the whole document. One job at a time (--jobs 1) because the service bounds
// concurrency itself and a second layer of parallelism would multiply the
// memory limit.
func (e *Engines) OCR(ctx context.Context, req OCRRequest) error {
	if !inside(req.Dir, req.Input) || !inside(req.Dir, req.Output) {
		return &OptionError{Field: "path", Reason: "The file is outside the working directory."}
	}

	langs, err := recognitionLanguages(req.Languages)
	if err != nil {
		return err
	}

	args := []string{"--skip-text", "--jobs", "1", "--output-type", "pdf", "-l", strings.Join(langs, "+")}
	if req.Deskew {
		args = append(args, "--deskew")
	}

	args = append(args, req.Input, req.Output)

	if _, err := e.run(
		ctx,
		command{
			engine:  EngineOCRmyPDF,
			dir:     req.Dir,
			args:    args,
			env:     []string{"OMP_THREAD_LIMIT=1"},
			timeout: ocrTimeout,
		},
	); err != nil {
		return err
	}

	return ValidateHeader(req.Output)
}

// recognitionLanguages defaults to English and refuses a model the image does
// not carry.
func recognitionLanguages(languages []string) ([]string, error) {
	if len(languages) == 0 {
		return []string{"eng"}, nil
	}

	for _, l := range languages {
		if !slices.Contains(ocrLanguages, l) {
			return nil, &OptionError{Field: "languages", Reason: "The language " + l + " is not installed."}
		}
	}

	return languages, nil
}

// ImageTextRequest is a picture whose words are wanted as plain text.
type ImageTextRequest struct {
	// Dir is the job's working directory.
	Dir string
	// Input is the picture and Output the .txt file, both inside Dir.
	Input, Output string
	// Languages are Tesseract codes from OCRLanguages. Empty means English.
	Languages []string
}

// ImageText reads the words of a picture with Tesseract.
//
// Tesseract is never handed the upload. libvips first writes it as a PNG,
// which bounds its size before decoding, applies the EXIF orientation a phone
// photograph carries (Tesseract ignores it and would read the page sideways),
// and guarantees a file Tesseract can identify: one it cannot is treated as a
// list of other files to open.
func (e *Engines) ImageText(ctx context.Context, req ImageTextRequest) error {
	if !inside(req.Dir, req.Input) || !inside(req.Dir, req.Output) {
		return &OptionError{Field: "path", Reason: "The file is outside the working directory."}
	}

	base, ok := strings.CutSuffix(req.Output, ".txt")
	if !ok {
		return fmt.Errorf("pdf: the recognised text must be written to a .txt file, not %s", req.Output)
	}

	langs, err := recognitionLanguages(req.Languages)
	if err != nil {
		return err
	}

	// All three before the first process, so a server missing one says so at
	// once rather than after converting the picture.
	for _, name := range []string{EngineVips, EngineVipsHeader, EngineTesseract} {
		if !e.Has(name) {
			return &EngineMissingError{Engine: name}
		}
	}

	upright, err := e.uprightPNG(ctx, req.Dir, req.Input)
	if err != nil {
		return err
	}

	_, err = e.run(ctx, command{
		engine: EngineTesseract,
		// No page separator: it is a form feed, noise at the end of a text
		// file made from one picture.
		args: []string{upright, base, "-l", strings.Join(langs, "+"), "-c", "page_separator="},
		dir:  req.Dir,
		// The service bounds concurrency itself; Tesseract's own OpenMP pool
		// is sized from the host's cores.
		env:     []string{"OMP_THREAD_LIMIT=1"},
		timeout: imageTimeout,
	})

	return err
}

// uprightPNG converts a picture through internal/image, which owns the pixel
// cap and the orientation and colour handling.
func (e *Engines) uprightPNG(ctx context.Context, dir, input string) (string, error) {
	vips, _ := e.registry.Path(EngineVips)
	header, _ := e.registry.Path(EngineVipsHeader)

	ctx, cancel := context.WithTimeout(ctx, imageTimeout)
	defer cancel()

	result, err := vipsimage.Convert(ctx, vipsimage.Engine{Vips: vips, VipsHeader: header}, e.runner, dir, input,
		vipsimage.Options{To: vipsimage.PNG})
	if err != nil {
		return "", fmt.Errorf("pdf: prepare the picture: %w", err)
	}

	return result.Path, nil
}
