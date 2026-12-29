package desktopui

import (
	"context"
	"time"
)

// PDFFileInfo is the magic-byte- and header-verified metadata of a queued PDF.
type PDFFileInfo struct {
	Path      string
	Name      string
	SizeBytes int64
	Pages     int // exact page count via qpdf --show-npages or pure-Go parser; 0 only if unreadable
}

// PDFMergeOutcome is the result of a PDF Merge run.
type PDFMergeOutcome struct {
	OutputPath string
	OutputName string
	Pages      int
	BytesOut   int64
	Elapsed    time.Duration
}

// PDFMerger probes and merges PDF documents using Toolsusy's internal/pdf engine.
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
