package desktopui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/AlexGalhardo/transylo/internal/detect"
	"github.com/AlexGalhardo/transylo/internal/engine"
	"github.com/AlexGalhardo/transylo/internal/pdf"
)

// PDFFileInfo is the magic-byte- and header-verified metadata of a queued PDF.
type PDFFileInfo struct {
	Path      string
	Name      string
	SizeBytes int64
	Pages     int // 0 if page count could not be read without qpdf
	Estimated bool
}

// PDFMergeOutcome is the result of a PDF Merge run.
type PDFMergeOutcome struct {
	OutputPath  string
	OutputName  string
	Pages       int
	BytesOut    int64
	OutlineKept bool
	Elapsed     time.Duration
}

// PDFMerger probes and merges PDF documents using Transylo's internal/pdf engine.
type PDFMerger interface {
	EngineLabel() string
	Available() bool
	ProbePDF(ctx context.Context, path string) (PDFFileInfo, error)
	MergePDFs(
		ctx context.Context,
		files []PDFFileInfo,
		outputDir, baseName string,
		onProgress func(done, total int),
	) (PDFMergeOutcome, error)
}

type staticPDFRegistry map[string]string

func (r staticPDFRegistry) Path(name string) (string, bool) {
	p, ok := r[name]
	return p, ok && p != ""
}

func (r staticPDFRegistry) Has(name string) bool {
	_, ok := r.Path(name)
	return ok
}

// LocalPDFMerger wires Transylo's internal/pdf.Engines (qpdf) with streaming
// scratch staging and atomic output creation.
type LocalPDFMerger struct {
	workRoot string
	engines  *pdf.Engines
}

// NewLocalPDFMerger probes PATH / QPDF_PATH for qpdf and returns a PDFMerger.
func NewLocalPDFMerger(workRoot string) *LocalPDFMerger {
	if workRoot != "" {
		_ = os.MkdirAll(workRoot, 0o700)
	}

	m := &LocalPDFMerger{workRoot: workRoot}

	qpdfPath := strings.TrimSpace(os.Getenv("QPDF_PATH"))
	if qpdfPath == "" {
		if p, err := exec.LookPath("qpdf"); err == nil {
			qpdfPath = p
		}
	}

	if qpdfPath == "" {
		return m
	}

	runner, err := engine.NewRunner(engine.RunnerOptions{
		Limits: engine.Limits{
			Timeout:      10 * time.Minute,
			AddressSpace: 3 << 30,
			CPU:          5 * time.Minute,
			FileSize:     2 << 30,
			Processes:    128,
			OpenFiles:    512,
		},
	})
	if err != nil {
		return m
	}

	eng, err := pdf.NewEngines(staticPDFRegistry{pdf.EngineQPDF: qpdfPath}, runner)
	if err == nil {
		m.engines = eng
	}

	return m
}

// NewPDFMergerWithEngines builds a LocalPDFMerger backed by explicit internal/pdf.Engines
// (used in unit tests to verify real pdf.Engines.Merge wiring without qpdf installed).
func NewPDFMergerWithEngines(eng *pdf.Engines, workRoot string) *LocalPDFMerger {
	return &LocalPDFMerger{workRoot: workRoot, engines: eng}
}

// Available reports whether qpdf is installed and ready to merge PDFs.
func (m *LocalPDFMerger) Available() bool {
	return m != nil && m.engines != nil && m.engines.Has(pdf.EngineQPDF)
}

// EngineLabel truthfully names the active PDF engine status.
func (m *LocalPDFMerger) EngineLabel() string {
	if m.Available() {
		return "qpdf"
	}

	return "qpdf not found"
}

// ProbePDF validates the file via magic bytes (internal/detect) and PDF header
// (internal/pdf.ValidateHeader), then reads page count via qpdf (or estimates
// it from PDF page dictionaries when qpdf is absent).
func (m *LocalPDFMerger) ProbePDF(ctx context.Context, path string) (PDFFileInfo, error) {
	if err := ctx.Err(); err != nil {
		return PDFFileInfo{}, err
	}

	stat, err := os.Stat(path)
	if err != nil {
		return PDFFileInfo{}, fmt.Errorf("Cannot read file: %w", err)
	}
	if stat.IsDir() {
		return PDFFileInfo{}, errors.New("That path is a folder, not a PDF file.")
	}
	if stat.Size() == 0 {
		return PDFFileInfo{}, errors.New("That file is empty.")
	}

	f, err := os.Open(path)
	if err != nil {
		return PDFFileInfo{}, fmt.Errorf("Cannot open file: %w", err)
	}
	kind, detErr := detect.Of(f)
	_ = f.Close()
	if detErr != nil || kind.MIME != "application/pdf" {
		if detErr == nil && kind.Label != "" {
			return PDFFileInfo{}, fmt.Errorf("That file is %s, not a PDF document.", kind.Label)
		}
		return PDFFileInfo{}, errors.New("That file is not a valid PDF document.")
	}

	if err := pdf.ValidateHeader(path); err != nil {
		return PDFFileInfo{}, errors.New("That file does not have a valid %PDF- header.")
	}

	info := PDFFileInfo{
		Path:      path,
		Name:      filepath.Base(path),
		SizeBytes: stat.Size(),
	}

	// If qpdf is present, inspect real page count & encryption status.
	if m.Available() {
		workDir, err := os.MkdirTemp(m.workRoot, "transylo-pdf-probe-")
		if err == nil {
			defer func() { _ = os.RemoveAll(workDir) }()
			staged := filepath.Join(workDir, "probe.pdf")
			if _, copyErr := streamFile(path, staged); copyErr == nil {
				doc, inspErr := m.engines.Inspect(ctx, workDir, staged)
				if inspErr != nil {
					if errors.Is(inspErr, pdf.ErrEncrypted) {
						return PDFFileInfo{}, errors.New("This PDF is password protected. Unlock it before merging.")
					}
					return PDFFileInfo{}, friendlyPDFError(inspErr)
				}
				info.Pages = doc.Count
				return info, nil
			}
		}
	}

	// Lightweight bounded scan for /Type /Page count when qpdf is absent.
	if est := estimatePDFPages(path); est > 0 {
		info.Pages = est
		info.Estimated = true
	}

	return info, nil
}

// MergePDFs stages all inputs into an isolated work directory via streaming
// io.Copy, invokes internal/pdf.Engines.Merge, and atomically writes the
// joined PDF into outputDir.
func (m *LocalPDFMerger) MergePDFs(
	ctx context.Context,
	files []PDFFileInfo,
	outputDir, baseName string,
	onProgress func(done, total int),
) (PDFMergeOutcome, error) {
	start := time.Now()
	if err := ctx.Err(); err != nil {
		return PDFMergeOutcome{}, err
	}

	if len(files) < 2 {
		return PDFMergeOutcome{}, errors.New("Merging needs at least two PDF documents.")
	}
	if len(files) > pdf.MaxMergeInputs {
		return PDFMergeOutcome{}, fmt.Errorf("A merge takes at most %d PDF documents.", pdf.MaxMergeInputs)
	}
	if !m.Available() {
		return PDFMergeOutcome{}, errors.New("PDF merging requires qpdf installed in PATH or QPDF_PATH.")
	}

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return PDFMergeOutcome{}, fmt.Errorf("Cannot create output folder: %w", err)
	}

	workDir, err := os.MkdirTemp(m.workRoot, "transylo-pdf-merge-")
	if err != nil {
		return PDFMergeOutcome{}, fmt.Errorf("Cannot create scratch directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	staged := make([]string, 0, len(files))
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return PDFMergeOutcome{}, err
		}
		dst := filepath.Join(workDir, fmt.Sprintf("input-%03d.pdf", i+1))
		if _, err := streamFile(f.Path, dst); err != nil {
			return PDFMergeOutcome{}, fmt.Errorf("Cannot stage %s: %w", f.Name, err)
		}
		staged = append(staged, dst)
	}

	mergedTmp := filepath.Join(workDir, "merged.pdf")
	res, err := m.engines.Merge(ctx, pdf.MergeRequest{
		Dir:      workDir,
		Inputs:   staged,
		Output:   mergedTmp,
		Progress: onProgress,
	})
	if err != nil {
		return PDFMergeOutcome{}, friendlyPDFError(err)
	}

	cleanName := strings.TrimSpace(strings.TrimSuffix(baseName, ".pdf"))
	if cleanName == "" {
		cleanName = "merged"
	}

	destPath, written, err := streamToUniqueOutput(mergedTmp, outputDir, cleanName+".pdf", ".pdf")
	if err != nil {
		return PDFMergeOutcome{}, fmt.Errorf("Cannot save merged PDF: %w", err)
	}

	return PDFMergeOutcome{
		OutputPath:  destPath,
		OutputName:  filepath.Base(destPath),
		Pages:       res.Pages,
		BytesOut:    written,
		OutlineKept: res.OutlineKept,
		Elapsed:     time.Since(start),
	}, nil
}

func friendlyPDFError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pdf.ErrEncrypted) {
		return errors.New("This PDF is password protected. Unlock it before merging.")
	}
	var carrier interface{ Message() string }
	if errors.As(err, &carrier) {
		return errors.New(carrier.Message())
	}
	return err
}

var pdfPageRe = regexp.MustCompile(`/Type\s*/Page\b`)

// estimatePDFPages scans at most 4 MiB for /Type /Page markers (excluding /Pages)
// so users see page counts even when qpdf is not installed locally.
func estimatePDFPages(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, 4<<20))
	if err != nil {
		return 0
	}
	// Quick sanity check that it looks like PDF bytes.
	if !bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")) {
		return 0
	}

	return len(pdfPageRe.FindAllIndex(data, -1))
}
