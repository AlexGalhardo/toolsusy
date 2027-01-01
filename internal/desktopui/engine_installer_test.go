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
		"vips":       "libvips",
		"vipsheader": "libvips",
		"qpdf":       "qpdf",
		"vtracer":    "vtracer",
		"pdftoppm":   "poppler",
		"pdftotext":  "poppler",
		"gs":         "gs",
		"soffice":    "soffice",
		"ocrmypdf":   "ocrmypdf",
	}
	for bin, want := range cases {
		if got := engineFamilyFor(bin); got != want {
			t.Errorf("engineFamilyFor(%q) = %q, want %q", bin, got, want)
		}
	}
}

func TestCollectBundledEngineBinDirsAcrossOSLayouts(t *testing.T) {
	root := t.TempDir()

	// 1. macOS .app bundle: Toolsusy.app/Contents/MacOS/toolsusy -> Contents/Resources/engines/...
	macExe := filepath.Join(root, "Toolsusy.app", "Contents", "MacOS", "toolsusy")
	macQpdfBin := filepath.Join(root, "Toolsusy.app", "Contents", "Resources", "engines", "qpdf", "bin")
	macVtracerBin := filepath.Join(root, "Toolsusy.app", "Contents", "Resources", "engines", "vtracer")
	for _, d := range []string{filepath.Dir(macExe), macQpdfBin, macVtracerBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(macQpdfBin, "qpdf"), []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(macVtracerBin, "vtracer"), []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	gotMac := collectBundledEngineBinDirs(macExe)
	if len(gotMac) != 2 {
		t.Fatalf("macOS bundled dirs = %v, want 2 dirs", gotMac)
	}

	// 2. Linux AppImage: AppDir/usr/bin/toolsusy -> AppDir/usr/engines/...
	linExe := filepath.Join(root, "AppDir", "usr", "bin", "toolsusy")
	linQpdfBin := filepath.Join(root, "AppDir", "usr", "engines", "qpdf", "bin")
	if err := os.MkdirAll(filepath.Dir(linExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(linQpdfBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linQpdfBin, "qpdf"), []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	gotLin := collectBundledEngineBinDirs(linExe)
	if len(gotLin) != 1 || gotLin[0] != linQpdfBin {
		t.Fatalf("linux bundled dirs = %v, want [%s]", gotLin, linQpdfBin)
	}

	// 3. Windows installed/portable: Toolsusy/toolsusy.exe -> Toolsusy/engines/...
	winExe := filepath.Join(root, "Toolsusy", "toolsusy.exe")
	winVipsBin := filepath.Join(root, "Toolsusy", "engines", "libvips", "bin")
	if err := os.MkdirAll(filepath.Dir(winExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(winVipsBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(winVipsBin, "vips.exe"), []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	gotWin := collectBundledEngineBinDirs(winExe)
	if len(gotWin) != 1 || gotWin[0] != winVipsBin {
		t.Fatalf("windows bundled dirs = %v, want [%s]", gotWin, winVipsBin)
	}
}

func TestDirectAssetMatchingCoversModernLibvipsAndCrossPlatformQpdf(t *testing.T) {
	vips := engineInstallSpecs["libvips"]
	if !vips.MatchAsset("windows", "amd64", "vips-dev-x64-web-8.19.0.zip") {
		t.Error("expected libvips to match vips-dev-x64-web-8.19.0.zip")
	}
	if vips.MatchAsset("windows", "amd64", "vips-dev-x64-web-8.19.0-static.zip") {
		t.Error("libvips should not match static-only zip")
	}

	qpdf := engineInstallSpecs["qpdf"]
	if !qpdf.MatchAsset("darwin", "arm64", "qpdf-12.4.4-bin-macos-arm64.zip") {
		t.Error("expected qpdf to match macOS arm64 zip")
	}
	if !qpdf.MatchAsset("linux", "amd64", "qpdf-12.4.4-bin-linux-x86_64.zip") {
		t.Error("expected qpdf to match Linux x86_64 zip")
	}
	if !qpdf.MatchAsset("windows", "amd64", "qpdf-12.4.4-mingw64.zip") {
		t.Error("expected qpdf to match Windows mingw64 zip")
	}
}
