package desktopui

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func buildTarGz(t *testing.T, entries map[string][]byte, corruptTail []byte) []byte {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	for name, body := range entries {
		hdr := &tar.Header{
			Name:     name,
			Mode:     0o755,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header %s: %v", name, err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatalf("write tar body %s: %v", name, err)
		}
	}

	if len(corruptTail) > 0 {
		// Flush valid entry then inject invalid tar header bytes inside the gzip stream.
		if err := tw.Flush(); err != nil {
			t.Fatalf("flush tar: %v", err)
		}
		if _, err := gz.Write(corruptTail); err != nil {
			t.Fatalf("write corrupt tail: %v", err)
		}
	} else if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}

	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}

	return buf.Bytes()
}

func TestDownloadAndInstallWhisperTarGzAndPathTraversal(t *testing.T) {
	t.Parallel()

	binName := whisperBinaryName()
	payload := buildTarGz(t, map[string][]byte{
		"whisper/bin/" + binName: []byte("fake-targz-whisper-cli"),
		"whisper/lib/libggml.so": []byte("fake-so-lib"),
		"../../evil.so":          []byte("traversal-so"),
		"/etc/libabs.so":         []byte("abs-so"),
		"whisper/README.txt":     []byte("readme"),
	}, nil)

	sumBytes := sha256.Sum256(payload)
	sum := hex.EncodeToString(sumBytes[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	root := t.TempDir()
	destDir := filepath.Join(root, "bin", "whisper")
	spec := whisperBinarySpec{
		URL:     srv.URL + "/whisper.tar.gz",
		SHA256:  sum,
		Size:    int64(len(payload)),
		Archive: "tar.gz",
	}

	binPath, err := downloadAndInstallWhisper(t.Context(), srv.Client(), spec, destDir, nil)
	if err != nil {
		t.Fatalf("downloadAndInstallWhisper(tar.gz): %v", err)
	}

	gotBin, err := os.ReadFile(binPath)
	if err != nil || string(gotBin) != "fake-targz-whisper-cli" {
		t.Fatalf("extracted binary = %q (%v)", gotBin, err)
	}

	if _, err := os.Stat(filepath.Join(destDir, "libggml.so")); err != nil {
		t.Fatalf("expected libggml.so extracted: %v", err)
	}

	for _, forbidden := range []string{
		filepath.Join(destDir, "evil.so"),
		filepath.Join(root, "evil.so"),
		filepath.Join(destDir, "libabs.so"),
		filepath.Join(destDir, "README.txt"),
	} {
		if _, err := os.Stat(forbidden); !os.IsNotExist(err) {
			t.Errorf("forbidden path should not exist: %s", forbidden)
		}
	}

	// An archive whose only binary is a path-traversal entry must be rejected.
	onlyEvil := buildTarGz(t, map[string][]byte{
		"../../" + binName: []byte("evil-binary"),
	}, nil)
	evilSum := sha256.Sum256(onlyEvil)
	evilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(onlyEvil)
	}))
	defer evilSrv.Close()

	evilSpec := whisperBinarySpec{
		URL:     evilSrv.URL + "/evil.tar.gz",
		SHA256:  hex.EncodeToString(evilSum[:]),
		Size:    int64(len(onlyEvil)),
		Archive: "tar.gz",
	}
	if _, err := downloadAndInstallWhisper(
		t.Context(),
		evilSrv.Client(),
		evilSpec,
		filepath.Join(t.TempDir(), "whisper"),
		nil,
	); err == nil {
		t.Fatal("expected tar.gz containing only path-traversal binary to fail")
	}
}

func TestDownloadAndInstallWhisperAtomicRollbackOnMidExtractionFailure(t *testing.T) {
	t.Parallel()

	binName := whisperBinaryName()
	parentDir := filepath.Join(t.TempDir(), "bin")
	destDir := filepath.Join(parentDir, "whisper")
	if err := os.MkdirAll(destDir, 0o750); err != nil {
		t.Fatalf("mkdir destDir: %v", err)
	}

	if err := os.WriteFile(filepath.Join(destDir, binName), []byte("existing-good-binary"), 0o700); err != nil {
		t.Fatalf("seed binary: %v", err)
	}
	if err := os.WriteFile(filepath.Join(destDir, "ggml-base.dll"), []byte("existing-good-dll"), 0o600); err != nil {
		t.Fatalf("seed dll: %v", err)
	}

	// First entry extracts cleanly into the staging dir; corrupt tar header bytes fail mid-extraction.
	corruptBlock := bytes.Repeat([]byte("X"), 512)
	payload := buildTarGz(t, map[string][]byte{
		"Release/ggml-base.dll": []byte("partial-new-dll"),
	}, corruptBlock)
	sumBytes := sha256.Sum256(payload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	spec := whisperBinarySpec{
		URL:     srv.URL + "/broken.tar.gz",
		SHA256:  hex.EncodeToString(sumBytes[:]),
		Size:    int64(len(payload)),
		Archive: "tar.gz",
	}

	if _, err := downloadAndInstallWhisper(t.Context(), srv.Client(), spec, destDir, nil); err == nil {
		t.Fatal("expected mid-extraction error")
	}

	// Existing installation must be completely untouched.
	gotBin, err := os.ReadFile(filepath.Join(destDir, binName))
	if err != nil || string(gotBin) != "existing-good-binary" {
		t.Fatalf("existing binary altered: %q (%v)", gotBin, err)
	}
	gotDLL, err := os.ReadFile(filepath.Join(destDir, "ggml-base.dll"))
	if err != nil || string(gotDLL) != "existing-good-dll" {
		t.Fatalf("existing dll altered: %q (%v)", gotDLL, err)
	}

	// Staging directory must have been cleaned up.
	entries, err := os.ReadDir(parentDir)
	if err != nil {
		t.Fatalf("readdir parent: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "whisper-stage-") || strings.HasSuffix(e.Name(), ".old") {
			t.Errorf("leftover temp dir in %s: %s", parentDir, e.Name())
		}
	}
}

func TestWhisperHTTPClientRejectsHTTPDowngradeAndTooManyRedirects(t *testing.T) {
	t.Parallel()

	plainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("insecure"))
	}))
	defer plainSrv.Close()

	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plainSrv.URL+"/whisper.zip", http.StatusFound)
	}))
	defer tlsSrv.Close()

	client := newWhisperHTTPClient()
	client.Transport = tlsSrv.Client().Transport

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, tlsSrv.URL+"/start", http.NoBody)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	resp, err := client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "non-HTTPS redirect") {
		t.Fatalf("expected non-HTTPS redirect error, got %v", err)
	}

	// Redirect count cap at 10.
	httpsReq, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/file", http.NoBody)
	via := make([]*http.Request, 10)
	if err := client.CheckRedirect(httpsReq, via); err == nil || !strings.Contains(err.Error(), "too many redirects") {
		t.Fatalf("expected too many redirects error, got %v", err)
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
