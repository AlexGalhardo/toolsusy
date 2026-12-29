package desktopui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestDedicatedWorkbenchesDisableStartWhenEngineMissing verifies that Image
// Convert, PDF Merge, and Video Compress consistently disable their Start
// button when their required engine is unavailable (matching view_tool.go).
func TestDedicatedWorkbenchesDisableStartWhenEngineMissing(t *testing.T) {
	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t),
		Secrets: newMemorySecrets(),
	})
	signUp(t, b, "missing-engine@example.com")

	// Simulate all native engines missing on this host.
	b.work.has = func(string) bool { return false }

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(t.Context()) })

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	// 1. Image Convert: queue a real PNG, verify Start ("Convert images") is disabled.
	app.OpenTool("image-convert")
	tt.Frame()
	if !tt.HasText(app.t("image.engine_missing_reason")) {
		t.Fatalf("expected missing image engine notice, texts=%q", tt.Texts())
	}
	seed := writeSeedPNG(t, t.TempDir(), "photo.png", 16, 16)
	app.AddImagePaths([]string{seed})
	tt.Frame()
	if app.BatchStatus.Peek() != BatchFiles {
		t.Fatalf("Image BatchStatus = %q, want %q", app.BatchStatus.Peek(), BatchFiles)
	}
	_ = tt.Click("Convert images")
	tt.Frame()
	if app.BatchStatus.Peek() == BatchRunning || app.AddError.Peek() != "" {
		t.Fatalf("Image Convert Start fired when engine is missing (status=%q err=%q)",
			app.BatchStatus.Peek(), app.AddError.Peek())
	}

	// 2. PDF Merge: queue two real PDFs, verify Start ("Merge PDFs") is disabled.
	app.OpenTool("pdf-merge")
	tt.Frame()
	if !tt.HasText(app.t("pdf.engine_missing_reason")) {
		t.Fatalf("expected missing PDF engine notice, texts=%q", tt.Texts())
	}
	pdfDir := t.TempDir()
	p1 := filepath.Join(pdfDir, "a.pdf")
	p2 := filepath.Join(pdfDir, "b.pdf")
	if err := os.WriteFile(p1, []byte(minimalPDF), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte(minimalPDF), 0o600); err != nil {
		t.Fatal(err)
	}
	app.AddPDFPaths([]string{p1, p2})
	waitFor(t, tt, "2 PDFs queued", func() bool {
		return !app.PDFProbing.Peek() && app.PDFStatus.Peek() == BatchFiles
	})
	_ = tt.Click("Merge PDFs")
	tt.Frame()
	if app.PDFStatus.Peek() == BatchRunning || app.PDFError.Peek() != "" {
		t.Fatalf("PDF Merge Start fired when engine is missing (status=%q err=%q)",
			app.PDFStatus.Peek(), app.PDFError.Peek())
	}

	// 3. Video Compress: queue a real WAV, verify Start ("Compress media") is disabled.
	app.OpenTool("video-compress")
	tt.Frame()
	if !tt.HasText(app.t("video.engine_missing_reason")) {
		t.Fatalf("expected missing media engine notice, texts=%q", tt.Texts())
	}
	wav := writeSeedWAV(t, t.TempDir(), "clip.wav")
	app.AddMediaPaths([]string{wav})
	waitFor(t, tt, "clip.wav queued", func() bool {
		return !app.VideoProbing.Peek() && app.VideoStatus.Peek() == BatchFiles
	})
	_ = tt.Click("Compress media")
	tt.Frame()
	if app.VideoStatus.Peek() == BatchRunning || app.VideoError.Peek() != "" {
		t.Fatalf("Video Compress Start fired when engine is missing (status=%q err=%q)",
			app.VideoStatus.Peek(), app.VideoError.Peek())
	}

	checkHygiene(t, tt)
}
