package desktopui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAddPDFPathsProbesOffUIThread(t *testing.T) {
	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t),
		Secrets: newMemorySecrets(),
	})
	signUp(t, b, "pdf-probe@example.com")

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(t.Context()) })

	started1 := make(chan struct{})
	release1 := make(chan struct{})
	started2 := make(chan struct{})
	release2 := make(chan struct{})

	pdfDir := t.TempDir()
	p1 := filepath.Join(pdfDir, "one.pdf")
	p2 := filepath.Join(pdfDir, "two.pdf")

	app.mu.Lock()
	app.probePDF = func(ctx context.Context, path string) (PDFFileInfo, error) {
		switch path {
		case p1:
			close(started1)
			select {
			case <-release1:
			case <-ctx.Done():
				return PDFFileInfo{}, ctx.Err()
			}
			return PDFFileInfo{Path: path, Name: "one.pdf", SizeBytes: 1024, Pages: 2}, nil
		case p2:
			close(started2)
			select {
			case <-release2:
			case <-ctx.Done():
				return PDFFileInfo{}, ctx.Err()
			}
			return PDFFileInfo{Path: path, Name: "two.pdf", SizeBytes: 2048, Pages: 3}, nil
		default:
			return PDFFileInfo{}, fmt.Errorf("unexpected path %s", path)
		}
	}
	app.mu.Unlock()

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	app.OpenTool("pdf-merge")
	tt.Frame()

	// AddPDFPaths must return immediately before the slow probe finishes.
	returned := make(chan struct{})
	go func() {
		app.AddPDFPaths([]string{p1})
		close(returned)
	}()

	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("AddPDFPaths blocked waiting for ProbePDF")
	}

	<-started1
	tt.Frame()
	if !app.PDFProbing.Peek() {
		t.Fatal("expected PDFProbing to be true while probe 1 is running")
	}

	// Overlapping second drop keeps probing active until both complete.
	app.AddPDFPaths([]string{p2})
	<-started2
	tt.Frame()

	// Release second probe first; PDFProbing must remain true while probe 1 is still blocked.
	close(release2)
	waitFor(t, tt, "second PDF added while first still probing", func() bool {
		return len(app.PDFFiles.Peek()) == 1
	})
	if !app.PDFProbing.Peek() {
		t.Fatal("expected PDFProbing to stay true while first probe is still running")
	}

	// StartPDFMerge must refuse to start while probing is still active.
	app.StartPDFMerge()
	if app.PDFStatus.Peek() == BatchRunning {
		t.Fatal("StartPDFMerge should not start while PDFProbing is true")
	}

	// Release first probe; both PDFs should now be merged cleanly and PDFProbing cleared.
	close(release1)
	waitFor(t, tt, "both PDFs probed", func() bool {
		return !app.PDFProbing.Peek() && len(app.PDFFiles.Peek()) == 2
	})

	if app.PDFStatus.Peek() != BatchFiles || !tt.HasText("2 PDFs") {
		t.Fatalf("PDFStatus=%q texts=%q", app.PDFStatus.Peek(), tt.Texts())
	}

	checkHygiene(t, tt)
}

func TestAddMediaPathsProbesOffUIThread(t *testing.T) {
	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t),
		Secrets: newMemorySecrets(),
	})
	signUp(t, b, "media-probe@example.com")

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(t.Context()) })

	started := make(chan struct{})
	release := make(chan struct{})
	clip := filepath.Join(t.TempDir(), "clip.mp4")

	app.mu.Lock()
	app.probeMedia = func(ctx context.Context, path string) (MediaFileInfo, error) {
		close(started)
		select {
		case <-release:
		case <-ctx.Done():
			return MediaFileInfo{}, ctx.Err()
		}
		return MediaFileInfo{
			Path:      path,
			Name:      "clip.mp4",
			MIME:      "video/mp4",
			FormatTag: "MP4",
			SizeBytes: 4096,
			IsVideo:   true,
			Width:     1920,
			Height:    1080,
			Duration:  12 * time.Second,
		}, nil
	}
	app.mu.Unlock()

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	app.OpenTool("video-compress")
	tt.Frame()

	returned := make(chan struct{})
	go func() {
		app.AddMediaPaths([]string{clip})
		close(returned)
	}()

	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("AddMediaPaths blocked waiting for ProbeMedia")
	}

	<-started
	tt.Frame()
	if !app.VideoProbing.Peek() {
		t.Fatal("expected VideoProbing to be true while probe is running")
	}

	// StartVideoCompress must not start while probing is still active.
	app.StartVideoCompress(false)
	if app.VideoStatus.Peek() == BatchRunning {
		t.Fatal("StartVideoCompress should not start while VideoProbing is true")
	}

	close(release)
	waitFor(t, tt, "media probe finished", func() bool {
		return !app.VideoProbing.Peek() && app.VideoStatus.Peek() == BatchFiles && tt.HasText("clip.mp4")
	})

	checkHygiene(t, tt)
}

func TestDataToolRunsOffThreadAndCapsPreviewAt16KB(t *testing.T) {
	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t),
		Secrets: newMemorySecrets(),
	})
	signUp(t, b, "data-preview@example.com")

	savedFile := filepath.Join(t.TempDir(), "large.json")
	host := &fakeHost{savedPath: savedFile}

	app, err := NewApp(t.Context(), b, host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(t.Context()) })

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	// Build a valid JSON document well over 16 KB (maxPreview) with a distinct tail marker.
	var sb strings.Builder
	sb.WriteString(`{"entries":[`)
	for i := range 600 {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, `{"id":%d,"payload":"abcdefghijklmnopqrstuvwxyz0123456789"}`, i)
	}
	sb.WriteString(`],"tail_marker":"END_OF_LARGE_DOCUMENT"}`)
	largeJSON := sb.String()
	if len(largeJSON) <= maxPreview {
		t.Fatalf("test fixture JSON too small: %d bytes", len(largeJSON))
	}

	app.OpenTool("json-format")
	app.DataFrom.Set(string(DataJSON))
	app.DataTo.Set(string(DataYAML))
	app.DataInput.Set(largeJSON)

	notice := app.t("dev.preview_cut", maxPreview>>10)
	waitFor(t, tt, "truncated preview notice", func() bool {
		return tt.HasText("Valid JSON") && tt.HasText(notice)
	})

	// Rendered result text must be capped (the YAML tail past 16 KB must not be rendered).
	if tt.HasText("tail_marker: END_OF_LARGE_DOCUMENT") {
		t.Fatal("rendered preview should not include text past the 16 KB cap")
	}

	// Copy output must still copy the FULL YAML document, including the tail marker.
	if err := tt.Click("Copy output"); err != nil {
		t.Fatalf("click Copy output: %v", err)
	}
	copied := tt.Clipboard()
	if len(copied) <= maxPreview || !strings.Contains(copied, "tail_marker: END_OF_LARGE_DOCUMENT") {
		t.Fatalf("clipboard length=%d, expected full YAML document containing tail marker", len(copied))
	}

	// Save must write the FULL document to disk.
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	waitFor(t, tt, "saved large JSON notice", func() bool {
		return strings.Contains(app.DataNotice.Peek(), "large.json")
	})

	raw, err := os.ReadFile(savedFile)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if string(raw) != copied {
		t.Fatalf("saved file length=%d, want %d (matching full copied output)", len(raw), len(copied))
	}

	checkHygiene(t, tt)
}
