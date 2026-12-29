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
				return strings.HasPrefix(low, "vips-dev-w64-web-") && strings.HasSuffix(low, ".zip")
			}

			return false
		},
		BrewArgs: []string{"install", "vips"},
	},
	"ffmpeg": {
		Family:      "ffmpeg",
		Title:       "FFmpeg",
		DownloadURL: "https://github.com/BtbN/FFmpeg-Builds/releases",
		GitHubRepo:  "BtbN/FFmpeg-Builds",
		MatchAsset: func(goos, goarch, name string) bool {
			low := strings.ToLower(name)
			if goos == "windows" && goarch == "amd64" {
				return low == "ffmpeg-master-latest-win64-gpl.zip"
			}

			return false
		},
		WingetID: "Gyan.FFmpeg",
		BrewArgs: []string{"install", "ffmpeg"},
	},
	"qpdf": {
		Family:      "qpdf",
		Title:       "qpdf",
		DownloadURL: "https://github.com/qpdf/qpdf/releases/latest",
		GitHubRepo:  "qpdf/qpdf",
		MatchAsset: func(goos, goarch, name string) bool {
			low := strings.ToLower(name)
			if goos == "windows" && goarch == "amd64" {
				return strings.HasSuffix(low, "-mingw64.zip") || strings.HasSuffix(low, "-msvc64.zip")
			}

			return false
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
	"yt-dlp": {
		Family:       "yt-dlp",
		Title:        "yt-dlp",
		DownloadURL:  "https://github.com/yt-dlp/yt-dlp/releases/latest",
		GitHubRepo:   "yt-dlp/yt-dlp",
		SingleBinary: true,
		MatchAsset: func(goos, _, name string) bool {
			switch goos {
			case "windows":
				return name == "yt-dlp.exe"
			case "linux":
				return name == "yt-dlp_linux"
			case "darwin":
				return name == "yt-dlp_macos"
			default:
				return false
			}
		},
		WingetID: "yt-dlp.yt-dlp",
		BrewArgs: []string{"install", "yt-dlp"},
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
	case engineFFmpeg, engineFFprobe:
		return "ffmpeg"
	case pdf.EngineQPDF:
		return "qpdf"
	case engineVTracer:
		return "vtracer"
	case engineYTDLP:
		return "yt-dlp"
	case pdf.EnginePDFToPPM, pdf.EnginePDFToText:
		return "poppler"
	case pdf.EngineGhostscript:
		return "gs"
	case pdf.EngineLibreOffice:
		return "soffice"
	case pdf.EngineOCRmyPDF:
		return "ocrmypdf"
	case engineWhisper:
		return "whisper"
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
	case "vips", "vipsheader", "ffmpeg", "ffprobe", "qpdf", "vtracer",
		"yt-dlp", "pdftoppm", "pdftotext", "gs", "gswin64c", "soffice", "ocrmypdf":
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
	if family == "whisper" {
		a.InstallWhisperEngine()
		return
	}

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
		if brew, err := exec.LookPath("brew"); err == nil {
			a.installEngineWithPackageManager(spec, brew, spec.BrewArgs)
			return
		}
	}

	_ = a.host.OpenURL(spec.DownloadURL)
	es.errFamily.Set("")
	es.errText.Set("")
	es.status.Set(a.t("engine_install.opened_page", spec.Title))
}

func hasDirectAssetRule(spec engineInstallSpec, goos, goarch string) bool {
	if spec.MatchAsset == nil {
		return false
	}

	probes := []string{
		"vips-dev-w64-web-8.16.0.zip",
		"ffmpeg-master-latest-win64-gpl.zip",
		"qpdf-12.0.0-mingw64.zip",
		"vtracer-windows-x86_64.zip",
		"vtracer-linux-x86_64.tar.gz",
		"vtracer-macos-aarch64.tar.gz",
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
