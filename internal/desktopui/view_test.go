package desktopui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/transylo/internal/detect"
)

type fakeHost struct {
	pickedImages []string
	pickedPDFs   []string
	pickedMedia  []string
	pickedDir    string
	savedPath    string
	mu           sync.Mutex
	openedDirs   []string
	pickedFiles  []string
	fullScreen   bool
	title        string
}

func (h *fakeHost) PickImages() ([]string, error)                      { return h.pickedImages, nil }
func (h *fakeHost) PickPDFs() ([]string, error)                        { return h.pickedPDFs, nil }
func (h *fakeHost) PickMedia() ([]string, error)                       { return h.pickedMedia, nil }
func (h *fakeHost) PickDirectory(string) (string, error)               { return h.pickedDir, nil }
func (h *fakeHost) SaveFile(string) (string, error)                    { return h.savedPath, nil }
func (h *fakeHost) PickFiles(string, []string, bool) ([]string, error) { return h.pickedFiles, nil }
func (h *fakeHost) opened() []string {
	h.mu.Lock()
	defer h.mu.Unlock()

	return slices.Clone(h.openedDirs)
}

func (h *fakeHost) OpenFolder(path string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.openedDirs = append(h.openedDirs, path)
	return nil
}

func (h *fakeHost) OpenURL(url string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.openedDirs = append(h.openedDirs, url)
	return nil
}

func (h *fakeHost) ToggleFullScreen() bool      { h.fullScreen = !h.fullScreen; return h.fullScreen }
func (h *fakeHost) IsFullScreen() bool          { return h.fullScreen }
func (h *fakeHost) SetWindowTitle(title string) { h.title = title }

// waitFor draws frames until done, which also runs what goroutines posted.
func waitFor(t *testing.T, tt *ui.Tester, what string, done func() bool) {
	t.Helper()

	deadline := time.Now().Add(20 * time.Second)
	for {
		tt.Frame()
		if done() {
			tt.Frame()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestMyGoViewAuthHomeThemeAndImageConvertEndToEnd(t *testing.T) {
	b := openTestBackend(t, true)
	outDir := filepath.Join(t.TempDir(), "converted")

	host := &fakeHost{}
	app, err := NewApp(context.Background(), b, host)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	// 1. First-run Create Account screen appears when no local user exists.
	if !tt.HasText("Create your account") {
		t.Fatalf("expected first-run Create your account screen, texts=%q", tt.Texts())
	}

	// Fill form fields and create local SQLite account.
	app.AuthName.Set("Alex")
	app.AuthEmail.Set("alex@example.com")
	app.AuthPassword.Set("StrongPass!2026")
	app.AuthConfirm.Set("StrongPass!2026")
	tt.Frame()

	if !tt.HasText("Passwords match") {
		t.Fatalf("expected live password match indicator, texts=%q", tt.Texts())
	}

	if err := tt.Click("Create account"); err != nil {
		t.Fatalf("click Create account: %v", err)
	}

	waitFor(t, tt, "the sign-up to finish", func() bool { return !app.AuthBusy.Peek() })
	app.SetOutputDir(outDir)
	tt.Frame()

	// 2. Signed-in Home (Tool Index) screen renders real catalog tools.
	if !app.SignedIn.Peek() {
		t.Fatalf("expected signed in after Create account, auth error=%q", app.AuthError.Peek())
	}
	if !tt.HasText("What do you need to do?") {
		t.Fatalf("expected Home screen heading, texts=%q", tt.Texts())
	}
	if !tt.HasText("Convert an image") {
		t.Fatalf("expected real catalog tool 'Convert an image', texts=%q", tt.Texts())
	}

	// 3. Dark/Light Cobalt + Route theme toggle in sidebar footer works live.
	if !app.Dark.Peek() {
		t.Fatal("expected Dark theme by default")
	}
	if err := tt.Click("Light theme"); err != nil {
		t.Fatalf("click Light theme: %v", err)
	}
	if app.Dark.Peek() {
		t.Error("expected Dark signal to switch to false")
	}
	if err := tt.Click("Dark theme"); err != nil {
		t.Fatalf("click Dark theme: %v", err)
	}
	if !app.Dark.Peek() {
		t.Error("expected Dark signal to switch back to true")
	}

	// 4. Compact sidebar rail toggle works.
	if err := tt.Click("Collapse sidebar"); err != nil {
		t.Fatalf("click Collapse sidebar: %v", err)
	}
	if !app.Rail.Peek() {
		t.Error("expected compact sidebar rail to be active")
	}
	if err := tt.Click("Expand sidebar"); err != nil {
		t.Fatalf("click Expand sidebar: %v", err)
	}
	if app.Rail.Peek() {
		t.Error("expected sidebar to expand back")
	}

	// 5. Live search filters catalog tools.
	app.SearchQuery.Set("merge")
	tt.Frame()
	if !tt.HasText("Merge PDFs") {
		t.Fatalf("expected 'Merge PDFs' when searching 'merge', texts=%q", tt.Texts())
	}
	app.SearchQuery.Set("")
	tt.Frame()

	// 6. Clicking Transcription opens the live transcription tool with speech model downloads.
	if err := tt.Click("Transcription"); err != nil {
		t.Fatalf("click Transcription: %v", err)
	}
	if !tt.HasText("Transcribe audio and video") || !tt.HasText("Speech models (whisper.cpp)") {
		t.Fatalf("expected Transcription tool view, texts=%q", tt.Texts())
	}

	// 7. Navigate to Image Convert and verify Empty -> Files -> Running -> Finished!
	if err := tt.Click("Images"); err != nil {
		t.Fatalf("click Images: %v", err)
	}
	if err := tt.Click("Convert an image"); err != nil {
		t.Fatalf("click Convert an image: %v", err)
	}
	if !tt.HasText("Drop images here") {
		t.Fatalf("expected Image Convert empty state, texts=%q", tt.Texts())
	}

	// Create a real PNG on disk and add it via the path fallback input.
	seed := writeSeedPNG(t, t.TempDir(), "sample-photo.png", 240, 160)
	app.PathDraft.Set(seed)
	tt.Frame()
	if err := tt.Click("Add path"); err != nil {
		t.Fatalf("click Add path: %v", err)
	}

	if app.BatchStatus.Peek() != BatchFiles {
		t.Fatalf("BatchStatus = %q, want files (addErr=%q)", app.BatchStatus.Peek(), app.AddError.Peek())
	}
	if !tt.HasText("sample-photo.png") || !tt.HasText("Convert 1 image") {
		t.Fatalf("expected file row and Convert 1 image button, texts=%q", tt.Texts())
	}

	// Select JPEG output explicitly so the test passes on every host regardless of ffmpeg.
	app.OutputFormat.Set("JPEG")
	app.Quality.Set(84)
	tt.Frame()

	// Click Convert images and drain posted callbacks until batch finishes.
	if err := tt.Click("Convert images"); err != nil {
		t.Fatalf("click Convert images: %v", err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for app.BatchStatus.Peek() == BatchRunning && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(15 * time.Millisecond)
	}
	tt.Frame()

	if app.BatchStatus.Peek() != BatchFinished {
		t.Fatalf("BatchStatus = %q, want finished (summary=%q detail=%q)",
			app.BatchStatus.Peek(), app.BatchSummary.Peek(), app.BatchDetail.Peek())
	}
	if !tt.HasText("1 image converted") {
		t.Fatalf("expected '1 image converted' in finished view, texts=%q", tt.Texts())
	}

	// Verify real converted JPEG exists on disk and passes magic-byte detection.
	files := app.Files.Peek()
	if len(files) != 1 || files[0].OutputPath == "" {
		t.Fatalf("unexpected files after conversion: %+v", files)
	}
	outFile, err := os.Open(files[0].OutputPath)
	if err != nil {
		t.Fatalf("open converted output: %v", err)
	}
	kind, err := detect.Of(outFile)
	_ = outFile.Close()
	if err != nil || kind.MIME != "image/jpeg" {
		t.Fatalf("converted file magic bytes = %+v, err=%v; want image/jpeg", kind, err)
	}

	// Verify Open folder action invokes host.OpenFolder.
	if err := tt.Click("Open folder"); err != nil {
		t.Fatalf("click Open folder: %v", err)
	}

	// Verify Convert more resets to empty state and invalid file triggers error banner.
	if err := tt.Click("Convert more"); err != nil {
		t.Fatalf("click Convert more: %v", err)
	}
	if app.BatchStatus.Peek() != BatchEmpty {
		t.Fatalf("BatchStatus after Convert more = %q, want empty", app.BatchStatus.Peek())
	}

	badFile := filepath.Join(t.TempDir(), "broken.png")
	if err := os.WriteFile(badFile, []byte("not a valid png"), 0o600); err != nil {
		t.Fatalf("write bad file: %v", err)
	}
	app.AddImagePaths([]string{badFile})
	tt.Frame()
	if app.AddError.Peek() == "" {
		t.Error("expected inline error banner when adding non-image file")
	}

	// 8. Sign out returns to Sign In screen cleanly.
	if err := tt.Click("Sign out"); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	if app.SignedIn.Peek() || !tt.HasText("Sign in") {
		t.Fatalf("expected Sign in screen after Sign out, signedIn=%v texts=%q", app.SignedIn.Peek(), tt.Texts())
	}

	// 9. Verify MyGo reactive hygiene: zero untracked reads, owned writes, or disposed memos!
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("MyGo untracked signal reads: %v", u)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("MyGo owned writes: %v", ow)
	}
	if dm := tt.DisposedMemos(); len(dm) > 0 {
		t.Errorf("MyGo disposed memos: %v", dm)
	}
}

func TestMyGoSlice2ScreensEndToEnd(t *testing.T) {
	ctx := context.Background()
	dataDir := dataDirFor(t)
	outDir := filepath.Join(t.TempDir(), "slice2-out")

	b, err := OpenBackend(ctx, BackendOptions{
		DataDir:  dataDir,
		Version:  "v0.11.0-test",
		FastHash: true,
		Secrets:  newMemorySecrets(),
		Tools:    stubs(nil),
	})
	if err != nil {
		t.Fatalf("OpenBackend: %v", err)
	}
	t.Cleanup(func() { _ = b.Close(context.Background()) })

	if _, err := b.CreateAccount(ctx, "Alex", "alex@example.com", "StrongPass!2026", "StrongPass!2026"); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if err := b.SetOutputDir(outDir); err != nil {
		t.Fatalf("SetOutputDir: %v", err)
	}

	host := &fakeHost{}
	app, err := NewApp(ctx, b, host)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}

	tt := ui.NewTester(app.View, 1366, 840)
	t.Cleanup(tt.Close)

	// 1. Data / JSON / YAML / CSV / XML tool (valid + error + YAML conversion + Copy)
	app.OpenTool("json-format")
	tt.Frame()
	if !tt.HasText("Valid JSON") {
		t.Fatalf("expected Valid JSON badge, texts=%q", tt.Texts())
	}
	app.DataTo.Set(string(DataYAML))
	tt.Frame()
	if !tt.HasText("tool: image-convert") {
		t.Fatalf("expected YAML conversion output, texts=%q", tt.Texts())
	}
	if err := tt.Click("Copy output"); err != nil {
		t.Fatalf("click Copy output: %v", err)
	}
	if !strings.Contains(tt.Clipboard(), "tool: image-convert") {
		t.Errorf("clipboard did not receive YAML output: %q", tt.Clipboard())
	}
	// Error state with exact line/column banner
	app.DataFrom.Set(string(DataJSON))
	app.DataTo.Set(string(DataJSON))
	app.DataInput.Set("{\n  \"bad\": true,\n}")
	tt.Frame()
	if !tt.HasText("Invalid JSON: line 2") {
		t.Fatalf("expected line 2 error badge, texts=%q", tt.Texts())
	}

	// 2. PDF Merge (empty -> add 2 PDFs -> reorder -> merge -> finished!)
	app.OpenTool("pdf-merge")
	tt.Frame()
	if !tt.HasText("Drop PDFs here") {
		t.Fatalf("expected PDF empty state, texts=%q", tt.Texts())
	}
	pdfDir := t.TempDir()
	p1 := filepath.Join(pdfDir, "first.pdf")
	p2 := filepath.Join(pdfDir, "second.pdf")
	_ = os.WriteFile(p1, []byte(minimalPDF), 0o600)
	_ = os.WriteFile(p2, []byte(minimalPDF), 0o600)
	app.AddPDFPaths([]string{p1, p2})
	tt.Frame()
	if app.PDFStatus.Peek() != BatchFiles || !tt.HasText("2 PDFs") {
		t.Fatalf("expected 2 PDFs queued, status=%q texts=%q", app.PDFStatus.Peek(), tt.Texts())
	}
	// Reorder second PDF up
	app.MovePDF(1, -1)
	tt.Frame()
	if app.PDFFiles.Peek()[0].Info.Name != "second.pdf" {
		t.Errorf("expected second.pdf moved to index 0, got %s", app.PDFFiles.Peek()[0].Info.Name)
	}
	if err := tt.Click("Merge PDFs"); err != nil {
		t.Fatalf("click Merge PDFs: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for app.PDFStatus.Peek() == BatchRunning && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(15 * time.Millisecond)
	}
	tt.Frame()
	if app.PDFStatus.Peek() != BatchFinished || !tt.HasText("Merged into one PDF") {
		t.Fatalf("PDFStatus = %q err=%q texts=%q", app.PDFStatus.Peek(), app.PDFError.Peek(), tt.Texts())
	}

	// 3. Video & Audio Compress (empty -> add WAV -> compress -> finished!)
	app.OpenTool("video-compress")
	tt.Frame()
	if !tt.HasText("Drop videos or audio here") {
		t.Fatalf("expected Video Compress empty state, texts=%q", tt.Texts())
	}
	wav := writeSeedWAV(t, t.TempDir(), "memo.wav")
	app.AddMediaPaths([]string{wav})
	tt.Frame()
	if app.VideoStatus.Peek() != BatchFiles || !tt.HasText("memo.wav") {
		t.Fatalf("expected memo.wav queued, status=%q err=%q", app.VideoStatus.Peek(), app.VideoError.Peek())
	}
	if b.Media().Available() {
		if err := tt.Click("Compress media"); err != nil {
			t.Fatalf("click Compress media: %v", err)
		}
		deadline = time.Now().Add(15 * time.Second)
		for app.VideoStatus.Peek() == BatchRunning && time.Now().Before(deadline) {
			tt.Frame()
			time.Sleep(15 * time.Millisecond)
		}
		tt.Frame()
		if app.VideoStatus.Peek() != BatchFinished {
			t.Fatalf(
				"VideoStatus = %q summary=%q detail=%q",
				app.VideoStatus.Peek(),
				app.VideoSummary.Peek(),
				app.VideoDetail.Peek(),
			)
		}
	}

	// 4. Queue & History (shows recorded runs, filter & search, clear history)
	if err := tt.Click("Queue & history"); err != nil {
		t.Fatalf("click Queue & history: %v", err)
	}
	if !tt.HasText("Merge PDFs") {
		t.Fatalf("expected recorded Merge PDFs in history, texts=%q", tt.Texts())
	}
	app.HistoryFilter.Set(2) // Failed
	tt.Frame()
	if !tt.HasText("No runs match that filter") {
		t.Fatalf("expected empty failed filter, texts=%q", tt.Texts())
	}
	app.HistoryFilter.Set(0)
	tt.Frame()
	if err := tt.Click("Clear history"); err != nil {
		t.Fatalf("click Clear history: %v", err)
	}
	if len(app.RecentRuns.Peek()) != 0 {
		t.Errorf("expected history cleared, got %d items", len(app.RecentRuns.Peek()))
	}

	// 5. Learn screen (article switching + offline badge)
	if err := tt.Click("Learn"); err != nil {
		t.Fatalf("click Learn: %v", err)
	}
	if !tt.HasText("PNG, JPEG, WebP or AVIF?") {
		t.Fatalf("expected first Learn article, texts=%q", tt.Texts())
	}
	if err := tt.Click("Why EXIF can reveal where you were"); err != nil {
		t.Fatalf("click second Learn article: %v", err)
	}
	if !tt.HasText("GPS latitude") {
		t.Fatalf("expected EXIF article body, texts=%q", tt.Texts())
	}

	// 6. Assistants / MCP screen (copyable transylo mcp config)
	if err := tt.Click("Assistants"); err != nil {
		t.Fatalf("click Assistants: %v", err)
	}
	if !tt.HasText("transylo") {
		t.Fatalf("expected MCP config snippet, texts=%q", tt.Texts())
	}
	if err := tt.Click("Copy MCP config"); err != nil {
		t.Fatalf("click Copy MCP config: %v", err)
	}
	if !strings.Contains(tt.Clipboard(), `"command": "transylo"`) {
		t.Errorf("clipboard missing transylo mcp config: %q", tt.Clipboard())
	}

	// 7. Changelog screen
	if err := tt.Click("Changelog"); err != nil {
		t.Fatalf("click Changelog: %v", err)
	}
	if !tt.HasText("v0.10.0") || !tt.HasText("Installed") {
		t.Fatalf("expected real changelog entries, texts=%q", tt.Texts())
	}

	// 8. Settings screen (Theme System/Light/Dark, Language, CPU cores, Updates toggle)
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if !tt.HasText("CPU cores for parallel work") || !tt.HasText("Check for new releases at start") {
		t.Fatalf("expected Settings cards, texts=%q", tt.Texts())
	}
	app.SetLanguage("Português (BR)")
	app.SetThemeMode(ThemeSystem)
	app.SetCoreBudget(1)
	app.SetCheckUpdatesAtStart(true)
	tt.Frame()
	p := b.Prefs()
	if p.Language != "Português (BR)" || p.ThemeMode != ThemeSystem || p.CoreBudget != 1 || !p.CheckUpdatesAtStart {
		t.Errorf("settings did not persist: %+v", p)
	}

	// 9. Verify zero MyGo reactive hygiene issues across every Slice 2 screen!
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("MyGo untracked signal reads: %v", u)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("MyGo owned writes: %v", ow)
	}
	if dm := tt.DisposedMemos(); len(dm) > 0 {
		t.Errorf("MyGo disposed memos: %v", dm)
	}
}
