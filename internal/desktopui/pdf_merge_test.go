package desktopui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlexGalhardo/transylo/internal/engine"
	"github.com/AlexGalhardo/transylo/internal/pdf"
)

const minimalPDF = "%PDF-1.4\n1 0 obj<< /Type /Catalog /Pages 2 0 R >>endobj\n2 0 obj<< /Type /Pages /Kids [3 0 R] /Count 1 >>endobj\n3 0 obj<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>endobj\n%%EOF\n"

type fakeQPDFRunner struct {
	calls []engine.Command
}

func (r *fakeQPDFRunner) Run(_ context.Context, cmd engine.Command) (engine.Result, error) {
	r.calls = append(r.calls, cmd)

	// qpdf --is-encrypted returns exit code 2 for unencrypted documents.
	if len(cmd.Args) > 0 && cmd.Args[0] == "--is-encrypted" {
		return engine.Result{}, &engine.ExitError{Code: 2}
	}

	// qpdf --json --json-key=pages prints the page list.
	for _, a := range cmd.Args {
		if a == "--json-key=pages" {
			if cmd.Stdout != nil {
				_, _ = cmd.Stdout.Write([]byte(`{"pages":[{"object":"3 0 R","pageposfrom1":1},{"object":"4 0 R","pageposfrom1":2}]}`))
			}
			return engine.Result{}, nil
		}
		if a == "--json-key=outlines" {
			if cmd.Stdout != nil {
				_, _ = cmd.Stdout.Write([]byte(`{"outlines":[{"title":"Chapter 1"}]}`))
			}
			return engine.Result{}, nil
		}
	}

	// Merge command writes to the last argument (output path).
	if len(cmd.Args) >= 4 {
		out := cmd.Args[len(cmd.Args)-1]
		if err := os.WriteFile(out, []byte(minimalPDF), 0o600); err != nil {
			return engine.Result{}, err
		}
	}

	return engine.Result{}, nil
}

func TestPDFProbeValidatesMagicBytesAndHeader(t *testing.T) {
	dir := t.TempDir()
	merger := NewPDFMergerWithEngines(nil, t.TempDir())

	validPath := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(validPath, []byte(minimalPDF), 0o600); err != nil {
		t.Fatalf("write pdf: %v", err)
	}

	info, err := merger.ProbePDF(context.Background(), validPath)
	if err != nil {
		t.Fatalf("ProbePDF valid: %v", err)
	}
	if info.Pages != 1 || !info.Estimated {
		t.Errorf("got Pages=%d Estimated=%v, want 1, true", info.Pages, info.Estimated)
	}

	// Text file named .pdf must be rejected by magic bytes.
	fake := filepath.Join(dir, "not-a-pdf.pdf")
	if err := os.WriteFile(fake, []byte("plain text claiming to be pdf"), 0o600); err != nil {
		t.Fatalf("write fake: %v", err)
	}
	if _, err := merger.ProbePDF(context.Background(), fake); err == nil {
		t.Fatal("expected non-PDF file to be refused")
	}
}

func TestPDFMergeUsesInternalPDFEnginesAndStreamsOutput(t *testing.T) {
	ctx := context.Background()
	srcDir := t.TempDir()
	outDir := t.TempDir()

	p1 := filepath.Join(srcDir, "cover.pdf")
	p2 := filepath.Join(srcDir, "report.pdf")
	for _, p := range []string{p1, p2} {
		if err := os.WriteFile(p, []byte(minimalPDF), 0o600); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}

	// Without qpdf installed, MergePDFs fails honestly with actionable message.
	noEngine := NewPDFMergerWithEngines(nil, t.TempDir())
	if noEngine.Available() {
		t.Fatal("expected Available()=false without qpdf")
	}
	_, err := noEngine.MergePDFs(ctx, []PDFFileInfo{
		{Path: p1, Name: "cover.pdf"},
		{Path: p2, Name: "report.pdf"},
	}, outDir, "merged", nil)
	if err == nil || !strings.Contains(err.Error(), "qpdf") {
		t.Fatalf("expected honest qpdf missing error, got %v", err)
	}

	// With real internal/pdf.Engines wired to fake qpdf runner:
	runner := &fakeQPDFRunner{}
	eng, err := pdf.NewEngines(staticPDFRegistry{pdf.EngineQPDF: "/usr/bin/qpdf"}, runner)
	if err != nil {
		t.Fatalf("pdf.NewEngines: %v", err)
	}
	merger := NewPDFMergerWithEngines(eng, t.TempDir())
	if !merger.Available() {
		t.Fatal("expected Available()=true with qpdf")
	}

	info1, err := merger.ProbePDF(ctx, p1)
	if err != nil {
		t.Fatalf("ProbePDF 1: %v", err)
	}
	info2, err := merger.ProbePDF(ctx, p2)
	if err != nil {
		t.Fatalf("ProbePDF 2: %v", err)
	}
	if info1.Pages != 2 || info1.Estimated {
		t.Errorf("expected exact page count 2 from qpdf inspect, got %+v", info1)
	}

	var progressCalls int
	res, err := merger.MergePDFs(ctx, []PDFFileInfo{info1, info2}, outDir, "quarterly-pack", func(done, total int) {
		progressCalls++
	})
	if err != nil {
		t.Fatalf("MergePDFs: %v", err)
	}
	if res.Pages != 4 || res.OutputName != "quarterly-pack.pdf" || res.BytesOut == 0 {
		t.Fatalf("unexpected merge outcome: %+v", res)
	}
	if progressCalls != 2 {
		t.Errorf("progressCalls = %d, want 2", progressCalls)
	}
	if _, err := os.Stat(res.OutputPath); err != nil {
		t.Fatalf("expected output file %q to exist: %v", res.OutputPath, err)
	}

	// Cancelled context stops immediately.
	cCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := merger.MergePDFs(cCtx, []PDFFileInfo{info1, info2}, outDir, "cancelled", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}
