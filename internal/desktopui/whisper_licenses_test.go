package desktopui

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDownloadAndInstallWhisperVerifiesSHA256AndExtractsBinary(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	binName := whisperBinaryName()
	w, err := zw.Create("Release/" + binName)
	if err != nil {
		t.Fatalf("create zip binary: %v", err)
	}
	if _, err := w.Write([]byte("fake-whisper-cli-binary")); err != nil {
		t.Fatalf("write zip binary: %v", err)
	}

	dll, err := zw.Create("Release/ggml-base.dll")
	if err != nil {
		t.Fatalf("create zip dll: %v", err)
	}
	if _, err := dll.Write([]byte("fake-dll")); err != nil {
		t.Fatalf("write zip dll: %v", err)
	}

	// Unrelated file should be ignored by the extractor.
	readme, err := zw.Create("../../evil.sh")
	if err != nil {
		t.Fatalf("create evil entry: %v", err)
	}
	if _, err := readme.Write([]byte("should-not-be-extracted")); err != nil {
		t.Fatalf("write evil entry: %v", err)
	}

	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}

	payload := buf.Bytes()
	sumBytes := sha256.Sum256(payload)
	sum := hex.EncodeToString(sumBytes[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	destDir := filepath.Join(t.TempDir(), "bin", "whisper")
	spec := whisperBinarySpec{
		URL:     srv.URL + "/whisper.zip",
		SHA256:  sum,
		Size:    int64(len(payload)),
		Archive: "zip",
	}

	var gotProgress bool

	binPath, err := downloadAndInstallWhisper(t.Context(), srv.Client(), spec, destDir, func(done, total int64) {
		if done > 0 && total > 0 {
			gotProgress = true
		}
	})
	if err != nil {
		t.Fatalf("downloadAndInstallWhisper: %v", err)
	}

	if !gotProgress {
		t.Fatal("expected progress callback to fire")
	}

	if filepath.Base(binPath) != binName {
		t.Fatalf("binPath = %q, want %q", binPath, binName)
	}

	if _, err := os.Stat(filepath.Join(destDir, "ggml-base.dll")); err != nil {
		t.Fatalf("expected sibling dll extracted: %v", err)
	}

	if _, err := os.Stat(filepath.Join(destDir, "evil.sh")); !os.IsNotExist(err) {
		t.Fatalf("expected unrelated/evil entry to be skipped")
	}

	// Wrong checksum must fail closed.
	badSpec := spec
	badSpec.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	if _, err := downloadAndInstallWhisper(t.Context(), srv.Client(), badSpec, t.TempDir(), nil); err == nil {
		t.Fatal("expected SHA-256 mismatch error")
	}
}

func TestLicensesScreenAndSidebarAgentsRename(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	b := openTestBackend(t, true)

	if _, err := b.CreateAccount(ctx, "Alex", "alex@example.com", "StrongPass!2026", "StrongPass!2026"); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	app, err := NewApp(ctx, b, &NoopHost{})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close(ctx) })

	tt := ui.NewTester(app.View, 1366, 840)
	tt.Frame()

	// Sidebar shows "Agents" and "Licenses".
	if err := tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	if !tt.HasText("Agents (MCP)") {
		t.Fatalf("expected Agents (MCP) screen, texts=%q", tt.Texts())
	}

	if err := tt.Click("Licenses"); err != nil {
		t.Fatalf("click Licenses: %v", err)
	}
	for _, want := range []string{"Open-source licenses & credits", "vukem", "MyGo", "vtracer", "whisper.cpp", "Inter", "Liberation Mono"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q on Licenses screen, texts=%q", want, tt.Texts())
		}
	}

	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", untracked)
	}
	if owned := tt.OwnedWrites(); len(owned) > 0 {
		t.Fatalf("unexpected owned writes: %v", owned)
	}
}
