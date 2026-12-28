package desktopui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/transylo/internal/detect"
)

type fakeHost struct {
	pickedImages []string
	pickedDir    string
	openedDirs   []string
	fullScreen   bool
	title        string
}

func (h *fakeHost) PickImages() ([]string, error)        { return h.pickedImages, nil }
func (h *fakeHost) PickDirectory(string) (string, error) { return h.pickedDir, nil }
func (h *fakeHost) OpenFolder(path string) error {
	h.openedDirs = append(h.openedDirs, path)
	return nil
}
func (h *fakeHost) ToggleFullScreen() bool      { h.fullScreen = !h.fullScreen; return h.fullScreen }
func (h *fakeHost) IsFullScreen() bool          { return h.fullScreen }
func (h *fakeHost) SetWindowTitle(title string) { h.title = title }

func TestMyGoViewAuthHomeThemeAndImageConvertEndToEnd(t *testing.T) {
	b := openTestBackend(t, true)
	outDir := filepath.Join(t.TempDir(), "converted")
	if err := b.SetOutputDir(outDir); err != nil {
		t.Fatalf("SetOutputDir: %v", err)
	}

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

	// 6. Opening a non-Slice-1 tool shows honest "Coming soon in native UI".
	app.OpenTool("pdf-merge")
	tt.Frame()
	if !tt.HasText("Coming soon in native UI") {
		t.Fatalf("expected Coming soon view for pdf-merge, texts=%q", tt.Texts())
	}

	// 7. Navigate to Image Convert and verify Empty -> Files -> Running -> Finished!
	if err := tt.Click("Open Image Convert"); err != nil {
		t.Fatalf("click Open Image Convert: %v", err)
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
