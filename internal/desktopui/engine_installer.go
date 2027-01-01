package desktopui

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
	"github.com/AlexGalhardo/toolsusy/internal/pdf"
)

const (
	engineMaxArchiveBytes   = 256 << 20 // 256 MiB safety cap for prebuilt engine archives
	engineMaxExtractedBytes = 512 << 20
	engineDownloadTimeout   = 8 * time.Minute
)

// engineInstallSpec describes how to install one external conversion engine
// family with a single click from the desktop UI.
type engineInstallSpec struct {
	Family      string
	Title       string
	DownloadURL string // Official human download page fallback

	// GitHubRepo + asset matching rules for zero-setup self-contained download
	// directly into <DataDir>/bin/<Family>/ (no admin rights or PATH edits).
	GitHubRepo   string
	MatchAsset   func(goos, goarch, assetName string) bool
	SingleBinary bool

	// Native OS package manager fallbacks when no portable archive is published.
	WingetID string
	BrewArgs []string
}

var engineInstallSpecs = map[string]engineInstallSpec{
	"libvips": {
		Family:      "libvips",
		Title:       "libvips",
		DownloadURL: "https://github.com/libvips/build-win64-mxe/releases/latest",
		GitHubRepo:  "libvips/build-win64-mxe",
		MatchAsset: func(goos, goarch, name string) bool {
			low := strings.ToLower(name)
			if goos == "windows" && goarch == "amd64" {
				return (strings.HasPrefix(low, "vips-dev-x64-web-") || strings.HasPrefix(low, "vips-dev-w64-web-")) &&
					!strings.Contains(low, "-static") &&
					strings.HasSuffix(low, ".zip")
			}

			return false
		},
		BrewArgs: []string{"install", "vips"},
	},
	"qpdf": {
		Family:      "qpdf",
		Title:       "qpdf",
		DownloadURL: "https://github.com/qpdf/qpdf/releases/latest",
		GitHubRepo:  "qpdf/qpdf",
		MatchAsset: func(goos, goarch, name string) bool {
			low := strings.ToLower(name)
			switch goos + "/" + goarch {
			case "windows/amd64":
				return strings.HasSuffix(low, "-mingw64.zip") || strings.HasSuffix(low, "-msvc64.zip")
			case "darwin/arm64":
				return strings.HasSuffix(low, "-bin-macos-arm64.zip")
			case "linux/amd64":
				return strings.HasSuffix(low, "-bin-linux-x86_64.zip")
			default:
				return false
			}
		},
		WingetID: "qpdf.qpdf",
		BrewArgs: []string{"install", "qpdf"},
	},
	"vtracer": {
		Family:      "vtracer",
		Title:       "vtracer",
		DownloadURL: "https://github.com/visioncortex/vtracer/releases/latest",
		GitHubRepo:  "visioncortex/vtracer",
		MatchAsset: func(goos, goarch, name string) bool {
			low := strings.ToLower(name)
			switch goos + "/" + goarch {
			case "windows/amd64":
				return strings.Contains(low, "windows") && strings.HasSuffix(low, ".zip")
			case "linux/amd64":
				return strings.Contains(low, "linux") &&
					(strings.Contains(low, "x86_64") || strings.Contains(low, "amd64")) &&
					strings.HasSuffix(low, ".tar.gz")
			case "darwin/arm64":
				return (strings.Contains(low, "macos") || strings.Contains(low, "darwin")) &&
					strings.Contains(low, "aarch64") &&
					strings.HasSuffix(low, ".tar.gz")
			default:
				return false
			}
		},
		BrewArgs: []string{"install", "vtracer"},
	},
	"poppler": {
		Family:      "poppler",
		Title:       "Poppler",
		DownloadURL: "https://github.com/oschwartz10612/poppler-windows/releases/latest",
		GitHubRepo:  "oschwartz10612/poppler-windows",
		MatchAsset: func(goos, goarch, name string) bool {
			low := strings.ToLower(name)
			if goos == "windows" && goarch == "amd64" {
				return strings.HasPrefix(low, "release-") && strings.HasSuffix(low, ".zip")
			}

			return false
		},
		BrewArgs: []string{"install", "poppler"},
	},
	"gs": {
		Family:      "gs",
		Title:       "Ghostscript",
		DownloadURL: "https://ghostscript.com/releases/gsdnld.html",
		WingetID:    "ArtifexSoftware.GhostScript",
		BrewArgs:    []string{"install", "ghostscript"},
	},
	"soffice": {
		Family:      "soffice",
		Title:       "LibreOffice",
		DownloadURL: "https://www.libreoffice.org/download/download-libreoffice/",
		WingetID:    "TheDocumentFoundation.LibreOffice",
		BrewArgs:    []string{"install", "--cask", "libreoffice"},
	},
	"ocrmypdf": {
		Family:      "ocrmypdf",
		Title:       "OCRmyPDF",
		DownloadURL: "https://ocrmypdf.readthedocs.io/en/latest/installation.html",
		BrewArgs:    []string{"install", "ocrmypdf"},
	},
}

// engineFamilyFor maps any binary name to its installable engine family.
func engineFamilyFor(bin string) string {
	switch bin {
	case engineVips, engineVipsHeader:
		return "libvips"
	case pdf.EngineQPDF:
		return "qpdf"
	case engineVTracer:
		return "vtracer"
	case pdf.EnginePDFToPPM, pdf.EnginePDFToText:
		return "poppler"
	case pdf.EngineGhostscript:
		return "gs"
	case pdf.EngineLibreOffice:
		return "soffice"
	case pdf.EngineOCRmyPDF:
		return "ocrmypdf"
	default:
		return ""
	}
}

// engineInstallState tracks any in-flight 1-click engine download/install.
type engineInstallState struct {
	activeFamily *ui.Signal[string]
	installed    *ui.Signal[[]string]
	doneBytes    *ui.Signal[int64]
	totalBytes   *ui.Signal[int64]
	status       *ui.Signal[string]
	errFamily    *ui.Signal[string]
	errText      *ui.Signal[string]

	mu     sync.Mutex
	cancel context.CancelFunc
}

func newEngineInstallState() *engineInstallState {
	return &engineInstallState{
		activeFamily: ui.NewSignal(""),
		installed:    ui.NewSignalFunc([]string(nil), slices.Equal),
		doneBytes:    ui.NewSignal(int64(0)),
		totalBytes:   ui.NewSignal(int64(0)),
		status:       ui.NewSignal(""),
		errFamily:    ui.NewSignal(""),
		errText:      ui.NewSignal(""),
	}
}

func (e *engineInstallState) cancelActive() {
	if e == nil {
		return
	}

	e.mu.Lock()
	cancel := e.cancel
	e.cancel = nil
	e.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (e *engineInstallState) reset() {
	if e == nil {
		return
	}

	e.activeFamily.Set("")
	e.doneBytes.Set(0)
	e.totalBytes.Set(0)
	e.status.Set("")
	e.errFamily.Set("")
	e.errText.Set("")
}

func managedEnginesRoot(dataDir string) string {
	return filepath.Join(dataDir, "bin")
}

// bundledEnginesRoots returns candidate directories holding permissive core
// engines shipped inside desktop releases across Windows, Linux AppImage, and
// macOS .app bundles.
func bundledEnginesRoots(exePath string) []string {
	exePath = strings.TrimSpace(exePath)
	if exePath == "" {
		return nil
	}
	exeDir := filepath.Dir(exePath)
	return []string{
		filepath.Join(exeDir, "engines"),
		filepath.Join(exeDir, "..", "engines"),
		filepath.Join(exeDir, "..", "Resources", "engines"),
	}
}

func collectBundledEngineBinDirs(exePath string) []string {
	var dirs []string
	for _, root := range bundledEnginesRoots(exePath) {
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		for _, dir := range collectEngineBinDirs(root) {
			if !slices.Contains(dirs, dir) {
				dirs = append(dirs, dir)
			}
		}
	}
	return dirs
}

// ensureBundledEnginesPath prepends directories of engines bundled inside the
// desktop release (e.g. Toolsusy.app/Contents/Resources/engines, AppDir/usr/engines,
// or <installDir>/engines) to PATH and configures GS_LIB / POPPLER_DATADIR so
// bundled Ghostscript and Poppler locate their data files offline.
func ensureBundledEnginesPath() {
	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return
	}
	if resolved, evalErr := filepath.EvalSymlinks(exePath); evalErr == nil && resolved != "" {
		exePath = resolved
	}
	dirs := collectBundledEngineBinDirs(exePath)
	if len(dirs) > 0 {
		prependDirsToPath(dirs)
	}
	configureBundledEngineDataEnv(exePath)
}

func configureBundledEngineDataEnv(exePath string) {
	for _, root := range bundledEnginesRoots(exePath) {
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		if os.Getenv("GS_LIB") == "" {
			for _, pair := range [][2]string{
				{filepath.Join(root, "homebrew", "share", "ghostscript", "Resource", "Init"), filepath.Join(root, "homebrew", "share", "ghostscript", "lib")},
				{filepath.Join(root, "system", "share", "ghostscript", "Resource", "Init"), filepath.Join(root, "system", "share", "ghostscript", "lib")},
				{filepath.Join(root, "gs", "Resource", "Init"), filepath.Join(root, "gs", "lib")},
			} {
				if st, statErr := os.Stat(pair[0]); statErr == nil && st.IsDir() {
					val := pair[0]
					if st2, statErr2 := os.Stat(pair[1]); statErr2 == nil && st2.IsDir() {
						val = pair[0] + string(os.PathListSeparator) + pair[1]
					}
					_ = os.Setenv("GS_LIB", val)
					break
				}
			}
		}
		if os.Getenv("POPPLER_DATADIR") == "" {
			for _, cand := range []string{
				filepath.Join(root, "homebrew", "share", "poppler"),
				filepath.Join(root, "system", "share", "poppler"),
				filepath.Join(root, "poppler", "share", "poppler"),
			} {
				if st, statErr := os.Stat(cand); statErr == nil && st.IsDir() {
					_ = os.Setenv("POPPLER_DATADIR", cand)
					break
				}
			}
		}
	}
}

// ensureManagedEnginesPath prepends every directory under <DataDir>/bin that
// contains managed engine executables (e.g. libvips/vips-dev-*/bin, poppler/*/Library/bin)
// to PATH so Toolsusy discovers them automatically without external configuration.
func ensureManagedEnginesPath(dataDir string) {
	root := managedEnginesRoot(dataDir)
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}

	var dirs []string
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "whisper" {
			continue
		}

		famDir := filepath.Join(root, entry.Name())
		dirs = append(dirs, collectEngineBinDirs(famDir)...)
	}

	if len(dirs) == 0 {
		return
	}

	prependDirsToPath(dirs)
}

func collectEngineBinDirs(famDir string) []string {
	var found []string

	_ = filepath.WalkDir(famDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil //nolint:nilerr // skip unreadable entries during best-effort PATH discovery
		}

		if d.IsDir() {
			rel, relErr := filepath.Rel(famDir, path)
			if relErr == nil && strings.Count(rel, string(filepath.Separator)) >= 4 {
				return filepath.SkipDir
			}

			return nil
		}

		name := strings.ToLower(d.Name())
		if isManagedEngineBinary(name) {
			dir := filepath.Dir(path)
			if !slices.Contains(found, dir) {
				found = append(found, dir)
			}
		}

		return nil
	})

	return found
}

func isManagedEngineBinary(lowerName string) bool {
	stem := strings.TrimSuffix(lowerName, ".exe")
	switch stem {
	case "vips", "vipsheader", "qpdf", "vtracer",
		"pdftoppm", "pdftotext", "gs", "gswin64c", "soffice", "ocrmypdf":
		return true
	default:
		return false
	}
}

func prependDirsToPath(dirs []string) {
	existing := filepath.SplitList(os.Getenv("PATH"))
	var toAdd []string
	for _, d := range dirs {
		if d == "" || slices.Contains(existing, d) || slices.Contains(toAdd, d) {
			continue
		}

		toAdd = append(toAdd, d)
	}

	if len(toAdd) == 0 {
		return
	}

	joined := strings.Join(append(toAdd, existing...), string(os.PathListSeparator))
	_ = os.Setenv("PATH", joined)
}

func newEngineHTTPClient() *http.Client {
	return &http.Client{
		Timeout: engineDownloadTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("desktopui: too many redirects")
			}

			if req.URL.Scheme != "https" {
				return errors.New("desktopui: refusing non-HTTPS redirect")
			}

			return nil
		},
	}
}

// InstallEngine installs the requested missing engine family in one click.
func (a *App) InstallEngine(family string) {
	spec, ok := engineInstallSpecs[family]
	if !ok {
		return
	}

	es := a.engineInstall
	if es == nil || es.activeFamily.Peek() != "" {
		return
	}

	// Prefer direct self-contained GitHub Releases download when available for
	// this OS/arch, falling back to native winget/brew, then official page.
	if spec.GitHubRepo != "" && spec.MatchAsset != nil && hasDirectAssetRule(spec, runtime.GOOS, runtime.GOARCH) {
		a.installEngineFromGitHub(spec)
		return
	}

	if runtime.GOOS == "windows" && spec.WingetID != "" {
		if winget, err := exec.LookPath("winget"); err == nil {
			a.installEngineWithPackageManager(spec, winget, []string{
				"install", "--id", spec.WingetID, "--exact", "--silent",
				"--accept-package-agreements", "--accept-source-agreements",
			})
			return
		}
	}

	if runtime.GOOS == "darwin" && len(spec.BrewArgs) > 0 {
		if brew, err := findBrewBinary(); err == nil {
			a.installEngineWithPackageManager(spec, brew, spec.BrewArgs)
			return
		}
	}

	_ = a.host.OpenURL(spec.DownloadURL)
	es.errFamily.Set("")
	es.errText.Set("")
	es.status.Set(a.t("engine_install.opened_page", spec.Title))
}

func findBrewBinary() (string, error) {
	if brew, err := exec.LookPath("brew"); err == nil {
		return brew, nil
	}
	for _, candidate := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if brew, err := exec.LookPath(candidate); err == nil {
			return brew, nil
		}
	}
	return "", errors.New("brew not found")
}

func hasDirectAssetRule(spec engineInstallSpec, goos, goarch string) bool {
	if spec.MatchAsset == nil {
		return false
	}

	probes := []string{
		"vips-dev-x64-web-8.19.0.zip",
		"vips-dev-w64-web-8.16.0.zip",
		"ffmpeg-master-latest-win64-gpl.zip",
		"qpdf-12.4.4-mingw64.zip",
		"qpdf-12.4.4-bin-macos-arm64.zip",
		"qpdf-12.4.4-bin-linux-x86_64.zip",
		"vtracer-x86_64-pc-windows-msvc.zip",
		"vtracer-x86_64-unknown-linux-musl.tar.gz",
		"vtracer-aarch64-apple-darwin.tar.gz",
		"yt-dlp.exe",
		"yt-dlp_linux",
		"yt-dlp_macos",
		"Release-24.08.0-0.zip",
	}
	for _, p := range probes {
		if spec.MatchAsset(goos, goarch, p) {
			return true
		}
	}

	return false
}

func (a *App) installEngineFromGitHub(spec engineInstallSpec) {
	es := a.engineInstall
	ctx, cancel := context.WithTimeout(context.Background(), engineDownloadTimeout)

	es.mu.Lock()
	es.cancel = cancel
	es.mu.Unlock()

	es.errFamily.Set("")
	es.errText.Set("")
	es.doneBytes.Set(0)
	es.totalBytes.Set(0)
	es.status.Set(a.t("engine_install.downloading", spec.Title))
	es.activeFamily.Set(spec.Family)

	post := a.sessionPost()
	destDir := filepath.Join(managedEnginesRoot(a.backend.dataDir), spec.Family)
	client := a.backend.updateHTTP
	if client == nil {
		client = newEngineHTTPClient()
	}

	a.run(func() {
		defer func() {
			es.mu.Lock()
			es.cancel = nil
			es.mu.Unlock()
			cancel()
		}()

		var lastUpdate time.Time
		err := downloadAndInstallGitHubEngine(
			ctx,
			client,
			"https://api.github.com/repos/"+spec.GitHubRepo+"/releases/latest",
			spec,
			runtime.GOOS,
			runtime.GOARCH,
			destDir,
			func(done, total int64) {
				now := time.Now()
				if done < total && now.Sub(lastUpdate) < 100*time.Millisecond {
					return
				}

				lastUpdate = now
				post(func() {
					es.doneBytes.Set(done)
					es.totalBytes.Set(total)
				})
			},
		)
		if err == nil {
			ensureManagedEnginesPath(a.backend.dataDir)
		}

		post(func() {
			es.activeFamily.Set("")
			es.doneBytes.Set(0)
			es.totalBytes.Set(0)

			if err != nil {
				es.status.Set("")
				if !errors.Is(err, context.Canceled) {
					es.errFamily.Set(spec.Family)
					es.errText.Set(err.Error())
				}

				return
			}

			cur := slices.Clone(es.installed.Peek())
			if !slices.Contains(cur, spec.Family) {
				cur = append(cur, spec.Family)
			}
			es.installed.Set(cur)
			es.status.Set(a.t("engine_install.installed_restart", spec.Title))
		})
	})
}

func (a *App) installEngineWithPackageManager(spec engineInstallSpec, bin string, args []string) {
	es := a.engineInstall
	ctx, cancel := context.WithTimeout(context.Background(), engineDownloadTimeout)

	es.mu.Lock()
	es.cancel = cancel
	es.mu.Unlock()

	es.errFamily.Set("")
	es.errText.Set("")
	es.doneBytes.Set(0)
	es.totalBytes.Set(0)
	es.status.Set(a.t("engine_install.pkg_running", spec.Title))
	es.activeFamily.Set(spec.Family)

	post := a.sessionPost()

	a.run(func() {
		defer func() {
			es.mu.Lock()
			es.cancel = nil
			es.mu.Unlock()
			cancel()
		}()

		runner, runnerErr := engine.NewRunner(engine.RunnerOptions{
			Limits: engine.Limits{Timeout: engineDownloadTimeout},
		})
		var (
			res    engine.Result
			runErr error
		)
		if runnerErr != nil {
			runErr = runnerErr
		} else {
			env := []string{"PATH=" + os.Getenv("PATH")}
			for _, key := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "TEMP", "TMP", "SYSTEMROOT"} {
				if val := os.Getenv(key); val != "" {
					env = append(env, key+"="+val)
				}
			}

			res, runErr = runner.Run(ctx, engine.Command{
				Path:    bin,
				Args:    args,
				Dir:     os.TempDir(),
				Network: true,
				Env:     env,
			})
		}

		post(func() {
			es.activeFamily.Set("")

			if runErr != nil {
				es.status.Set("")
				if !errors.Is(runErr, context.Canceled) {
					msg := strings.TrimSpace(res.Stderr)
					if len(msg) > 160 {
						msg = msg[len(msg)-160:]
					}
					if msg == "" {
						msg = runErr.Error()
					}
					es.errFamily.Set(spec.Family)
					es.errText.Set(msg)
				}

				return
			}

			cur := slices.Clone(es.installed.Peek())
			if !slices.Contains(cur, spec.Family) {
				cur = append(cur, spec.Family)
			}
			es.installed.Set(cur)
			es.status.Set(a.t("engine_install.installed_restart", spec.Title))
		})
	})
}

// CancelEngineInstall aborts an in-flight 1-click engine installation.
func (a *App) CancelEngineInstall() {
	a.engineInstall.cancelActive()
}

type githubReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type githubLatestRelease struct {
	TagName string               `json:"tag_name"`
	Assets  []githubReleaseAsset `json:"assets"`
}

func downloadAndInstallGitHubEngine(
	ctx context.Context,
	client *http.Client,
	releaseAPIURL string,
	spec engineInstallSpec,
	goos, goarch string,
	destDir string,
	onProgress func(done, total int64),
) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseAPIURL, http.NoBody)
	if err != nil {
		return err
	}

	req.Header.Set("User-Agent", "Toolsusy-Desktop")
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch %s release: %w", spec.Title, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch %s release: HTTP %d", spec.Title, resp.StatusCode)
	}

	var rel githubLatestRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return fmt.Errorf("parse %s release: %w", spec.Title, err)
	}

	var asset *githubReleaseAsset
	for i := range rel.Assets {
		if spec.MatchAsset(goos, goarch, rel.Assets[i].Name) {
			asset = &rel.Assets[i]
			break
		}
	}

	if asset == nil || asset.BrowserDownloadURL == "" {
		return fmt.Errorf("no prebuilt %s package found for %s/%s", spec.Title, goos, goarch)
	}

	return downloadAndExtractEngineAsset(ctx, client, spec, *asset, destDir, onProgress)
}

func downloadAndExtractEngineAsset(
	ctx context.Context,
	client *http.Client,
	spec engineInstallSpec,
	asset githubReleaseAsset,
	destDir string,
	onProgress func(done, total int64),
) error {
	parentDir := filepath.Dir(destDir)
	if err := os.MkdirAll(parentDir, 0o750); err != nil {
		return fmt.Errorf("create engine folder: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, http.NoBody)
	if err != nil {
		return err
	}

	req.Header.Set("User-Agent", "Toolsusy-Desktop")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", spec.Title, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", spec.Title, resp.StatusCode)
	}

	tmp, err := os.CreateTemp(parentDir, "engine-dl-*")
	if err != nil {
		return err
	}

	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	total := resp.ContentLength
	if total <= 0 {
		total = asset.Size
	}

	limited := io.LimitReader(resp.Body, engineMaxArchiveBytes+1)
	buf := make([]byte, 32*1024)
	var written int64

	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > engineMaxArchiveBytes {
				_ = tmp.Close()
				return fmt.Errorf("%s package exceeded maximum allowed size", spec.Title)
			}

			if _, wErr := tmp.Write(buf[:n]); wErr != nil {
				_ = tmp.Close()
				return wErr
			}

			if onProgress != nil {
				onProgress(written, total)
			}
		}

		if errors.Is(readErr, io.EOF) {
			break
		}

		if readErr != nil {
			_ = tmp.Close()
			return readErr
		}
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	stageDir, err := os.MkdirTemp(parentDir, "engine-stage-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stageDir)

	low := strings.ToLower(asset.Name)
	switch {
	case spec.SingleBinary:
		binName := spec.Family
		if runtime.GOOS == "windows" {
			binName += ".exe"
		}
		target := filepath.Join(stageDir, binName)
		if err := copyFileTo(tmpPath, target, 0o755); err != nil {
			return err
		}
	case strings.HasSuffix(low, ".zip"):
		if err := extractEngineZip(tmpPath, stageDir); err != nil {
			return err
		}
	case strings.HasSuffix(low, ".tar.gz") || strings.HasSuffix(low, ".tgz"):
		if err := extractEngineTarGz(tmpPath, stageDir); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported archive format: %s", asset.Name)
	}

	_ = os.RemoveAll(destDir)
	if err := os.Rename(stageDir, destDir); err != nil {
		return fmt.Errorf("install %s: %w", spec.Title, err)
	}

	return nil
}

func copyFileTo(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}

	return out.Close()
}

func safeExtractPath(destDir, entryName string) (string, error) {
	cleaned := filepath.Clean(entryName)
	if filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "..") {
		return "", fmt.Errorf("unsafe archive path %q", entryName)
	}

	target := filepath.Join(destDir, cleaned)
	rel, err := filepath.Rel(destDir, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("unsafe archive path %q", entryName)
	}

	return target, nil
}

func extractEngineZip(zipPath, destDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer zr.Close()

	var totalExtracted int64
	for _, f := range zr.File {
		target, err := safeExtractPath(destDir, f.Name)
		if err != nil {
			return err
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o750); err != nil {
				return err
			}
			continue
		}

		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}

		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		if isManagedEngineBinary(strings.ToLower(filepath.Base(target))) {
			mode |= 0o111
		}

		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			_ = rc.Close()
			return err
		}

		n, copyErr := io.Copy(out, io.LimitReader(rc, engineMaxExtractedBytes-totalExtracted+1))
		totalExtracted += n
		_ = rc.Close()
		closeErr := out.Close()

		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if totalExtracted > engineMaxExtractedBytes {
			return errors.New("engine archive exceeded maximum extracted size")
		}
	}

	return nil
}

func extractEngineTarGz(tarGzPath, destDir string) error {
	f, err := os.Open(tarGzPath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open gzip: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	var totalExtracted int64

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar: %w", err)
		}

		target, err := safeExtractPath(destDir, hdr.Name)
		if err != nil {
			return err
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o750); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
				return err
			}

			mode := os.FileMode(hdr.Mode).Perm() //nolint:gosec // Perm() masks to 0o777.
			if mode == 0 {
				mode = 0o644
			}
			if isManagedEngineBinary(strings.ToLower(filepath.Base(target))) {
				mode |= 0o111
			}

			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}

			n, copyErr := io.Copy(out, io.LimitReader(tr, engineMaxExtractedBytes-totalExtracted+1))
			totalExtracted += n
			closeErr := out.Close()

			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			if totalExtracted > engineMaxExtractedBytes {
				return errors.New("engine archive exceeded maximum extracted size")
			}
		}
	}

	return nil
}

const engineAllFamilyKey = "__all__"

var (
	// engineFamilyOrder is the display order on the Settings -> Conversion engines card.
	engineFamilyOrder = []string{"libvips", "qpdf", "vtracer", "poppler", "gs", "ocrmypdf", "soffice"}
	// bulkInstallEngineFamilies excludes LibreOffice (~600 MB) from the 1-click
	// "Install all missing" batch; users can still install LibreOffice individually.
	bulkInstallEngineFamilies = []string{"libvips", "qpdf", "vtracer", "poppler", "gs", "ocrmypdf"}
)

func engineFamilyBins(family string) []string {
	switch family {
	case "libvips":
		return []string{"vips"}
	case "qpdf":
		return []string{"qpdf"}
	case "vtracer":
		return []string{"vtracer"}
	case "poppler":
		return []string{"pdftoppm"}
	case "gs":
		if runtime.GOOS == "windows" {
			return []string{"gswin64c", "gs"}
		}
		return []string{"gs"}
	case "ocrmypdf":
		return []string{"ocrmypdf"}
	case "soffice":
		return []string{"soffice"}
	default:
		return nil
	}
}

func engineFamilyBinaryAvailable(family string) bool {
	for _, bin := range engineFamilyBins(family) {
		if _, err := exec.LookPath(bin); err == nil {
			return true
		}
	}
	return false
}

// IsEngineFamilyReady reports whether family is currently on PATH or was
// installed during this desktop session.
func (a *App) IsEngineFamilyReady(family string) bool {
	if a.engineInstall != nil && slices.Contains(a.engineInstall.installed.Peek(), family) {
		return true
	}
	return engineFamilyBinaryAvailable(family)
}

// MissingEngineFamilies returns bulk-installable CLI engine families that are
// not yet available in PATH or installed this session.
func (a *App) MissingEngineFamilies() []string {
	var missing []string
	for _, fam := range bulkInstallEngineFamilies {
		if !a.IsEngineFamilyReady(fam) {
			missing = append(missing, fam)
		}
	}
	return missing
}

// InstallAllMissingEngines installs every missing CLI conversion engine in one
// click (batch Homebrew install on macOS, or sequential portable GitHub /
// winget installs on Windows and Linux).
func (a *App) InstallAllMissingEngines() {
	es := a.engineInstall
	if es == nil || es.activeFamily.Peek() != "" {
		return
	}

	missing := a.MissingEngineFamilies()
	if len(missing) == 0 {
		return
	}

	// macOS with Homebrew: install all missing CLI formulas in one fast batch.
	if runtime.GOOS == "darwin" {
		if brew, err := findBrewBinary(); err == nil {
			formulas := make([]string, 0, len(missing))
			for _, fam := range missing {
				spec := engineInstallSpecs[fam]
				if len(spec.BrewArgs) >= 2 && spec.BrewArgs[0] == "install" {
					formulas = append(formulas, spec.BrewArgs[len(spec.BrewArgs)-1])
				}
			}
			if len(formulas) > 0 {
				a.installAllWithBrew(brew, missing, formulas)
				return
			}
		}
	}

	// Windows / Linux / macOS without brew: install portable GitHub releases
	// sequentially, followed by winget packages on Windows when available.
	var githubSpecs []engineInstallSpec
	var wingetSpecs []engineInstallSpec
	for _, fam := range missing {
		spec, ok := engineInstallSpecs[fam]
		if !ok {
			continue
		}
		if spec.GitHubRepo != "" && spec.MatchAsset != nil && hasDirectAssetRule(spec, runtime.GOOS, runtime.GOARCH) {
			githubSpecs = append(githubSpecs, spec)
		} else if runtime.GOOS == "windows" && spec.WingetID != "" {
			wingetSpecs = append(wingetSpecs, spec)
		}
	}

	wingetBin := ""
	if len(wingetSpecs) > 0 {
		if found, err := exec.LookPath("winget"); err == nil {
			wingetBin = found
		} else {
			wingetSpecs = nil
		}
	}

	totalSteps := len(githubSpecs) + len(wingetSpecs)
	if totalSteps == 0 {
		es.errFamily.Set(engineAllFamilyKey)
		es.errText.Set(a.t("engine_install.install_all_none"))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), engineDownloadTimeout*time.Duration(totalSteps))
	es.mu.Lock()
	es.cancel = cancel
	es.mu.Unlock()

	es.errFamily.Set("")
	es.errText.Set("")
	es.doneBytes.Set(0)
	es.totalBytes.Set(0)
	es.activeFamily.Set(engineAllFamilyKey)

	post := a.sessionPost()
	dataDir := a.backend.dataDir
	client := a.backend.updateHTTP
	if client == nil {
		client = newEngineHTTPClient()
	}

	a.run(func() {
		defer func() {
			es.mu.Lock()
			es.cancel = nil
			es.mu.Unlock()
			cancel()
		}()

		var installedNow []string
		var firstErr error
		step := 0

		for _, spec := range githubSpecs {
			if ctx.Err() != nil {
				break
			}
			step++
			stepIdx := step
			specCopy := spec
			post(func() {
				es.doneBytes.Set(0)
				es.totalBytes.Set(0)
				es.status.Set(a.t("engine_install.install_all_step", specCopy.Title, stepIdx, totalSteps))
			})
			destDir := filepath.Join(managedEnginesRoot(dataDir), specCopy.Family)
			var lastUpdate time.Time
			err := downloadAndInstallGitHubEngine(
				ctx,
				client,
				"https://api.github.com/repos/"+specCopy.GitHubRepo+"/releases/latest",
				specCopy,
				runtime.GOOS,
				runtime.GOARCH,
				destDir,
				func(done, total int64) {
					now := time.Now()
					if done < total && now.Sub(lastUpdate) < 100*time.Millisecond {
						return
					}
					lastUpdate = now
					post(func() {
						es.doneBytes.Set(done)
						es.totalBytes.Set(total)
					})
				},
			)
			if err != nil {
				if firstErr == nil && !errors.Is(err, context.Canceled) {
					firstErr = fmt.Errorf("%s: %w", specCopy.Title, err)
				}
				continue
			}
			installedNow = append(installedNow, specCopy.Family)
		}

		for _, spec := range wingetSpecs {
			if ctx.Err() != nil {
				break
			}
			step++
			stepIdx := step
			specCopy := spec
			post(func() {
				es.doneBytes.Set(0)
				es.totalBytes.Set(0)
				es.status.Set(a.t("engine_install.install_all_step", specCopy.Title, stepIdx, totalSteps))
			})
			runner, rErr := engine.NewRunner(engine.RunnerOptions{
				Limits: engine.Limits{Timeout: engineDownloadTimeout},
			})
			if rErr != nil {
				if firstErr == nil {
					firstErr = rErr
				}
				continue
			}
			env := []string{"PATH=" + os.Getenv("PATH")}
			for _, key := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "TEMP", "TMP", "SYSTEMROOT"} {
				if val := os.Getenv(key); val != "" {
					env = append(env, key+"="+val)
				}
			}
			_, runErr := runner.Run(ctx, engine.Command{
				Path: wingetBin,
				Args: []string{
					"install", "--id", specCopy.WingetID, "--exact", "--silent",
					"--accept-package-agreements", "--accept-source-agreements",
				},
				Dir:     os.TempDir(),
				Network: true,
				Env:     env,
			})
			if runErr != nil {
				if firstErr == nil && !errors.Is(runErr, context.Canceled) {
					firstErr = fmt.Errorf("%s: %w", specCopy.Title, runErr)
				}
				continue
			}
			installedNow = append(installedNow, specCopy.Family)
		}

		if len(installedNow) > 0 {
			ensureManagedEnginesPath(dataDir)
		}

		post(func() {
			es.activeFamily.Set("")
			es.doneBytes.Set(0)
			es.totalBytes.Set(0)
			if len(installedNow) > 0 {
				cur := slices.Clone(es.installed.Peek())
				for _, fam := range installedNow {
					if !slices.Contains(cur, fam) {
						cur = append(cur, fam)
					}
				}
				es.installed.Set(cur)
				es.status.Set(a.t("engine_install.install_all_done", len(installedNow)))
			}
			if firstErr != nil {
				es.errFamily.Set(engineAllFamilyKey)
				es.errText.Set(firstErr.Error())
			}
		})
	})
}

func (a *App) installAllWithBrew(brew string, families, formulas []string) {
	es := a.engineInstall
	ctx, cancel := context.WithTimeout(context.Background(), engineDownloadTimeout*2)
	es.mu.Lock()
	es.cancel = cancel
	es.mu.Unlock()

	es.errFamily.Set("")
	es.errText.Set("")
	es.doneBytes.Set(0)
	es.totalBytes.Set(0)
	es.status.Set(a.t("engine_install.install_all_brew"))
	es.activeFamily.Set(engineAllFamilyKey)

	post := a.sessionPost()
	args := append([]string{"install"}, formulas...)

	a.run(func() {
		defer func() {
			es.mu.Lock()
			es.cancel = nil
			es.mu.Unlock()
			cancel()
		}()

		runner, runnerErr := engine.NewRunner(engine.RunnerOptions{
			Limits: engine.Limits{Timeout: engineDownloadTimeout * 2},
		})
		var (
			res    engine.Result
			runErr error
		)
		if runnerErr != nil {
			runErr = runnerErr
		} else {
			env := []string{"PATH=" + os.Getenv("PATH")}
			for _, key := range []string{"HOME", "TEMP", "TMP"} {
				if val := os.Getenv(key); val != "" {
					env = append(env, key+"="+val)
				}
			}
			res, runErr = runner.Run(ctx, engine.Command{
				Path:    brew,
				Args:    args,
				Dir:     os.TempDir(),
				Network: true,
				Env:     env,
			})
		}

		post(func() {
			es.activeFamily.Set("")
			if runErr != nil {
				es.status.Set("")
				if !errors.Is(runErr, context.Canceled) {
					msg := strings.TrimSpace(res.Stderr)
					if len(msg) > 160 {
						msg = msg[len(msg)-160:]
					}
					if msg == "" {
						msg = runErr.Error()
					}
					es.errFamily.Set(engineAllFamilyKey)
					es.errText.Set(msg)
				}
				return
			}
			cur := slices.Clone(es.installed.Peek())
			for _, fam := range families {
				if !slices.Contains(cur, fam) {
					cur = append(cur, fam)
				}
			}
			es.installed.Set(cur)
			es.status.Set(a.t("engine_install.install_all_done", len(families)))
		})
	})
}

// settingsEnginesCard renders the Conversion engines card on Settings with
// per-engine status badges, individual 1-click install buttons, and an
// "Install all missing" action.
func (a *App) settingsEnginesCard() {
	es := a.engineInstall
	if es == nil {
		return
	}

	settingsCard(iconDownload, a.t("settings.engines_title"), func() {
		ui.Text(a.t("settings.engines_hint")).Style(
			s.FontSize(12),
			s.TextColor(colorDim),
			s.LineHeight(1.45),
		)

		ui.DynamicOn(func() struct {
			active  string
			instLen int
			errFam  string
			errText string
		} {
			return struct {
				active  string
				instLen int
				errFam  string
				errText string
			}{
				active:  es.activeFamily.Get(),
				instLen: len(es.installed.Get()),
				errFam:  es.errFamily.Get(),
				errText: es.errText.Get(),
			}
		}, func(st struct {
			active  string
			instLen int
			errFam  string
			errText string
		},
		) {
			missing := a.MissingEngineFamilies()

			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				switch {
				case st.active == engineAllFamilyKey:
					ui.Row().
						Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).
						Children(func() {
							ui.Text(es.status).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorAccent))
							ActionButton(a.t("common.cancel"), nil, "danger", a.CancelEngineInstall)
						})
					ui.Show(func() bool { return es.totalBytes.Get() > 0 }, func() {
						ui.ProgressBar(func() float64 {
							done, total := es.doneBytes.Get(), es.totalBytes.Get()
							if total <= 0 {
								return 0
							}
							return min(float64(done)/float64(total), 1)
						}).Label(a.t("engine_install.progress_label")).Style(s.Width(s.Fill), s.Height(6))
					})
				case len(missing) > 0:
					ActionButton(
						a.t("engine_install.install_all"),
						iconDownload,
						"primary",
						a.InstallAllMissingEngines,
					).Disabled(func() bool { return es.activeFamily.Get() != "" })
				default:
					StateTag(a.t("settings.engines_all_ready"), ToneOk, iconCircleCheck)
				}

				if st.errFam == engineAllFamilyKey && st.errText != "" {
					ui.Text(st.errText).Style(s.FontSize(11), s.TextColor(colorDanger), s.LineHeight(1.35))
				}

				for _, fam := range engineFamilyOrder {
					spec := engineInstallSpecs[fam]
					ready := a.IsEngineFamilyReady(fam)
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(6, 0),
						s.BorderWidth(1, 0, 0, 0),
						s.BorderColor(colorLine),
						s.Justify(s.SpaceBetween),
						s.Align(s.Center),
						s.Gap(8),
					).Children(func() {
						ui.Text(spec.Title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
						switch {
						case ready:
							StateTag(a.t("whisper_install.ready_badge"), ToneOk, iconCircleCheck)
						case st.active == spec.Family:
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								ui.Text(es.status).Style(s.FontSize(11), s.TextColor(colorAccent))
								ActionButton(a.t("common.cancel"), nil, "danger", a.CancelEngineInstall)
							})
						default:
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								StateTag(a.t("settings.engines_missing_badge"), ToneWarn, nil)
								ActionButton(
									a.t("engine_install.button", spec.Title),
									iconDownload,
									"secondary",
									func() { a.InstallEngine(spec.Family) },
								).Disabled(func() bool { return es.activeFamily.Get() != "" })
							})
						}
					})
				}
			})
		})
	})
}

// engineInstallControls renders a 1-click download/install action for each
// missing engine family inside the Engine missing banner.
func (a *App) engineInstallControls(missing []string) {
	es := a.engineInstall
	if es == nil || len(missing) == 0 {
		return
	}

	var families []string
	for _, bin := range missing {
		fam := engineFamilyFor(bin)
		if fam == "" || fam == "whisper" || slices.Contains(families, fam) {
			continue
		}

		if _, ok := engineInstallSpecs[fam]; ok {
			families = append(families, fam)
		}
	}

	if len(families) == 0 {
		return
	}

	if len(families) > 1 {
		ui.Row().Style(s.Padding(4, 0, 2, 0)).Children(func() {
			ActionButton(
				a.t("engine_install.install_all"),
				iconDownload,
				"secondary",
				a.InstallAllMissingEngines,
			).Disabled(func() bool { return es.activeFamily.Get() != "" })
		})
	}

	for _, fam := range families {
		spec := engineInstallSpecs[fam]
		ui.DynamicOn(func() struct {
			active    string
			installed bool
			errFam    string
			errText   string
		} {
			return struct {
				active    string
				installed bool
				errFam    string
				errText   string
			}{
				active:    es.activeFamily.Get(),
				installed: slices.Contains(es.installed.Get(), spec.Family),
				errFam:    es.errFamily.Get(),
				errText:   es.errText.Get(),
			}
		}, func(st struct {
			active    string
			installed bool
			errFam    string
			errText   string
		},
		) {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(4, 0, 0, 0)).Children(func() {
				switch {
				case st.installed:
					StateTag(a.t("whisper_install.ready_badge"), ToneOk, iconCircleCheck)
					if msg := es.status.Peek(); msg != "" {
						ui.Text(msg).Style(s.FontSize(11), s.TextColor(colorOk), s.LineHeight(1.35))
					}

				case st.active == spec.Family:
					ui.Row().
						Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).
						Children(func() {
							ui.Text(es.status).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorAccent))
							ActionButton(a.t("common.cancel"), nil, "danger", a.CancelEngineInstall)
						})
					ui.Show(func() bool { return es.totalBytes.Get() > 0 }, func() {
						ui.ProgressBar(func() float64 {
							done, total := es.doneBytes.Get(), es.totalBytes.Get()
							if total <= 0 {
								return 0
							}
							return min(float64(done)/float64(total), 1)
						}).Label(a.t("engine_install.progress_label")).Style(s.Width(s.Fill), s.Height(6))
					})

				default:
					ActionButton(
						a.t("engine_install.button", spec.Title),
						iconDownload,
						"primary",
						func() { a.InstallEngine(spec.Family) },
					).Disabled(func() bool { return es.activeFamily.Get() != "" })
				}

				if st.errFam == spec.Family && st.errText != "" {
					ui.Text(st.errText).Style(s.FontSize(11), s.TextColor(colorDanger), s.LineHeight(1.35))
				}
			})
		})
	}
}
