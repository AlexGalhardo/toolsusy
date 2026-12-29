package desktopui

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadAndInstallGitHubEngineZipAndPathDiscovery(t *testing.T) {
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)

	w, err := zw.Create("vips-dev-8.16/bin/vips.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("fake-vips-binary")); err != nil {
		t.Fatal(err)
	}

	w2, err := zw.Create("vips-dev-8.16/bin/vipsheader.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w2.Write([]byte("fake-vipsheader-binary")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(githubLatestRelease{
				TagName: "v8.16.0",
				Assets: []githubReleaseAsset{
					{
						Name:               "vips-dev-w64-web-8.16.0.zip",
						BrowserDownloadURL: srv.URL + "/download/vips.zip",
						Size:               int64(zipBuf.Len()),
					},
				},
			})
		case "/download/vips.zip":
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(zipBuf.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	destDir := filepath.Join(managedEnginesRoot(dataDir), "libvips")

	var progressed bool
	err = downloadAndInstallGitHubEngine(
		t.Context(),
		srv.Client(),
		srv.URL+"/release",
		engineInstallSpecs["libvips"],
		"windows",
		"amd64",
		destDir,
		func(done, _ int64) {
			if done > 0 {
				progressed = true
			}
		},
	)
	if err != nil {
		t.Fatalf("downloadAndInstallGitHubEngine: %v", err)
	}

	if !progressed {
		t.Fatal("expected download progress callback to be invoked")
	}

	dirs := collectEngineBinDirs(destDir)
	if len(dirs) != 1 || !strings.HasSuffix(dirs[0], filepath.Join("vips-dev-8.16", "bin")) {
		t.Fatalf("collectEngineBinDirs = %v, want .../vips-dev-8.16/bin", dirs)
	}

	t.Setenv("PATH", os.Getenv("PATH"))

	ensureManagedEnginesPath(dataDir)
	if !strings.Contains(os.Getenv("PATH"), dirs[0]) {
		t.Fatalf("expected PATH to contain %q", dirs[0])
	}
}

func TestSafeExtractPathRejectsZipSlip(t *testing.T) {
	base := t.TempDir()
	if _, err := safeExtractPath(base, "../evil.exe"); err == nil {
		t.Fatal("expected zip-slip path to be rejected")
	}
	if _, err := safeExtractPath(base, "bin/../../evil.exe"); err == nil {
		t.Fatal("expected nested zip-slip path to be rejected")
	}
	got, err := safeExtractPath(base, "bin/vips.exe")
	if err != nil || !strings.HasPrefix(got, base) {
		t.Fatalf("safeExtractPath valid = %q, %v", got, err)
	}
}

func TestEngineFamilyMappingCoversAllEngines(t *testing.T) {
	cases := map[string]string{
		"vips":        "libvips",
		"vipsheader":  "libvips",
		"ffmpeg":      "ffmpeg",
		"ffprobe":     "ffmpeg",
		"qpdf":        "qpdf",
		"vtracer":     "vtracer",
		"yt-dlp":      "yt-dlp",
		"pdftoppm":    "poppler",
		"pdftotext":   "poppler",
		"gs":          "gs",
		"soffice":     "soffice",
		"ocrmypdf":    "ocrmypdf",
		"whisper-cli": "whisper",
	}
	for bin, want := range cases {
		if got := engineFamilyFor(bin); got != want {
			t.Errorf("engineFamilyFor(%q) = %q, want %q", bin, got, want)
		}
	}
}
