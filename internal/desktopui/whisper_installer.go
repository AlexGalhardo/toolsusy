package desktopui

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
)

const (
	whisperReleaseTag        = "b5907"
	whisperReleasesURL       = "https://github.com/ggml-org/whisper.cpp/releases"
	whisperMaxArchiveBytes   = 64 << 20 // 64 MiB safety cap for prebuilt CPU archives
	whisperMaxExtractedBytes = 128 << 20
	whisperDownloadTimeout   = 5 * time.Minute
)

// whisperBinarySpec describes one official pinned ggml-org/whisper.cpp release
// archive and its verified SHA-256 digest.
type whisperBinarySpec struct {
	URL     string
	SHA256  string
	Size    int64
	Archive string // "zip" or "tar.gz"
}

func whisperSpecFor(goos, goarch string) (whisperBinarySpec, bool) {
	const base = "https://github.com/ggml-org/whisper.cpp/releases/download/" + whisperReleaseTag + "/"

	switch goos + "/" + goarch {
	case "windows/amd64":
		return whisperBinarySpec{
			URL:     base + "whisper-bin-x64.zip",
			SHA256:  "ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b",
			Size:    9168428,
			Archive: "zip",
		}, true
	case "windows/arm64":
		return whisperBinarySpec{
			URL:     base + "whisper-bin-win-cpu-arm64.zip",
			SHA256:  "4e522946827dcbc517d3cd7ee8d6cfe760e8143076924ac8513622694aa3ccfd",
			Size:    4379517,
			Archive: "zip",
		}, true
	case "linux/amd64":
		return whisperBinarySpec{
			URL:     base + "whisper-bin-ubuntu-x64.tar.gz",
			SHA256:  "a6199027fe5b4239c84171d2bca4c0ff44ec86a515494d5a39b237b212d429bd",
			Size:    10413708,
			Archive: "tar.gz",
		}, true
	case "linux/arm64":
		return whisperBinarySpec{
			URL:     base + "whisper-bin-ubuntu-arm64.tar.gz",
			SHA256:  "da2e86ac058e1db0281167355428665b82c0d92e4506d186a3894bec55ceefef",
			Size:    4623550,
			Archive: "tar.gz",
		}, true
	default:
		return whisperBinarySpec{}, false
	}
}

type whisperInstallState struct {
	busy       *ui.Signal[bool]
	installed  *ui.Signal[bool]
	doneBytes  *ui.Signal[int64]
	totalBytes *ui.Signal[int64]
	status     *ui.Signal[string]
	err        *ui.Signal[string]

	mu     sync.Mutex
	cancel context.CancelFunc
}

func newWhisperInstallState() *whisperInstallState {
	return &whisperInstallState{
		busy:       ui.NewSignal(false),
		installed:  ui.NewSignal(false),
		doneBytes:  ui.NewSignal(int64(0)),
		totalBytes: ui.NewSignal(int64(0)),
		status:     ui.NewSignal(""),
		err:        ui.NewSignal(""),
	}
}

func (w *whisperInstallState) cancelActive() {
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (w *whisperInstallState) reset() {
	w.busy.Set(false)
	w.doneBytes.Set(0)
	w.totalBytes.Set(0)
	w.status.Set("")
	w.err.Set("")
}

func newWhisperHTTPClient() *http.Client {
	return &http.Client{
		Timeout: whisperDownloadTimeout,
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

// whisperBinDir returns the desktop profile's managed folder for whisper.cpp.
func whisperBinDir(dataDir string) string {
	return filepath.Join(dataDir, "bin", "whisper")
}

// whisperBinaryName is the platform executable name for whisper-cli.
func whisperBinaryName() string {
	if runtime.GOOS == "windows" {
		return "whisper-cli.exe"
	}

	return "whisper-cli"
}

// findInstalledWhisper returns the path to a managed whisper-cli binary inside
// dataDir when present.
func findInstalledWhisper(dataDir string) (string, bool) {
	p := filepath.Join(whisperBinDir(dataDir), whisperBinaryName())
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p, true
	}

	return "", false
}

// ensureWhisperPathEnv wires a previously installed desktop whisper-cli binary
// into WHISPER_PATH when the user has not explicitly configured one.
func ensureWhisperPathEnv(dataDir string) {
	if strings.TrimSpace(os.Getenv("WHISPER_PATH")) != "" {
		return
	}

	if p, ok := findInstalledWhisper(dataDir); ok {
		_ = os.Setenv("WHISPER_PATH", p)
	}
}

// InstallWhisperEngine downloads, SHA-256 verifies, and extracts the official
// pinned whisper.cpp binary into the app's data directory in a single click.
func (a *App) InstallWhisperEngine() {
	ws := a.whisperInstall
	if ws.busy.Peek() {
		return
	}

	spec, hasDirect := whisperSpecFor(runtime.GOOS, runtime.GOARCH)
	if !hasDirect {
		if runtime.GOOS == "darwin" {
			a.installWhisperMacOS()
			return
		}

		_ = a.host.OpenURL(whisperReleasesURL)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), whisperDownloadTimeout)

	ws.mu.Lock()
	ws.cancel = cancel
	ws.mu.Unlock()

	ws.err.Set("")
	ws.status.Set(a.t("whisper_install.downloading"))
	ws.doneBytes.Set(0)
	ws.totalBytes.Set(spec.Size)
	ws.busy.Set(true)

	post := a.sessionPost()
	destDir := whisperBinDir(a.backend.dataDir)
	client := a.backend.updateHTTP
	if client == nil {
		client = newWhisperHTTPClient()
	}

	a.run(func() {
		defer func() {
			ws.mu.Lock()
			ws.cancel = nil
			ws.mu.Unlock()
			cancel()
		}()

		var lastUpdate time.Time

		binPath, err := downloadAndInstallWhisper(ctx, client, spec, destDir, func(done, total int64) {
			now := time.Now()
			if done < total && now.Sub(lastUpdate) < 100*time.Millisecond {
				return
			}

			lastUpdate = now

			post(func() {
				ws.doneBytes.Set(done)
				ws.totalBytes.Set(total)
			})
		})
		if err == nil {
			_ = os.Setenv("WHISPER_PATH", binPath)
		}

		post(func() {
			ws.busy.Set(false)
			ws.doneBytes.Set(0)
			ws.totalBytes.Set(0)

			if err != nil {
				ws.status.Set("")
				if !errors.Is(err, context.Canceled) {
					ws.err.Set(err.Error())
				}

				return
			}

			ws.installed.Set(true)
			ws.status.Set(a.t("whisper_install.installed_restart"))
		})
	})
}

func (a *App) installWhisperMacOS() {
	ws := a.whisperInstall
	brew, err := exec.LookPath("brew")
	if err != nil {
		_ = a.host.OpenURL(whisperReleasesURL)
		ws.status.Set(a.t("whisper_install.macos_open_hint"))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), whisperDownloadTimeout)
	ws.mu.Lock()
	ws.cancel = cancel
	ws.mu.Unlock()

	ws.err.Set("")
	ws.status.Set(a.t("whisper_install.macos_brew_running"))
	ws.busy.Set(true)

	post := a.sessionPost()

	a.run(func() {
		defer func() {
			ws.mu.Lock()
			ws.cancel = nil
			ws.mu.Unlock()
			cancel()
		}()

		runner, runnerErr := engine.NewRunner(engine.RunnerOptions{
			Limits: engine.Limits{Timeout: whisperDownloadTimeout},
		})
		var (
			res    engine.Result
			runErr error
		)
		if runnerErr != nil {
			runErr = runnerErr
		} else {
			env := []string{"PATH=" + os.Getenv("PATH")}
			if home, homeErr := os.UserHomeDir(); homeErr == nil && home != "" {
				env = append(env, "HOME="+home)
			}

			res, runErr = runner.Run(ctx, engine.Command{
				Path:    brew,
				Args:    []string{"install", "whisper-cpp"},
				Dir:     os.TempDir(),
				Network: true,
				Env:     env,
			})
		}

		post(func() {
			ws.busy.Set(false)
			if runErr != nil {
				ws.status.Set("")
				if !errors.Is(runErr, context.Canceled) {
					msg := strings.TrimSpace(res.Stderr)
					if len(msg) > 160 {
						msg = msg[len(msg)-160:]
					}
					if msg == "" {
						msg = runErr.Error()
					}
					ws.err.Set(msg)
				}

				return
			}

			ws.installed.Set(true)
			ws.status.Set(a.t("whisper_install.installed_restart"))
		})
	})
}

// CancelWhisperInstall aborts an in-flight whisper.cpp installation.
func (a *App) CancelWhisperInstall() {
	a.whisperInstall.cancelActive()
}

func downloadAndInstallWhisper(
	ctx context.Context,
	client *http.Client,
	spec whisperBinarySpec,
	destDir string,
	onProgress func(done, total int64),
) (string, error) {
	parentDir := filepath.Dir(destDir)
	if err := os.MkdirAll(parentDir, 0o750); err != nil {
		return "", fmt.Errorf("create whisper folder: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, spec.URL, http.NoBody)
	if err != nil {
		return "", err
	}

	req.Header.Set("User-Agent", "Toolsusy-Desktop")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download whisper.cpp: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download whisper.cpp: HTTP %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp(parentDir, "whisper-download-*")
	if err != nil {
		return "", fmt.Errorf("create temp archive: %w", err)
	}

	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	total := resp.ContentLength
	if total <= 0 {
		total = spec.Size
	}

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, whisperMaxArchiveBytes+1)
	buf := make([]byte, 32*1024)

	var written int64

	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > whisperMaxArchiveBytes {
				_ = tmp.Close()
				return "", errors.New("whisper.cpp archive exceeded maximum allowed size")
			}

			if _, werr := tmp.Write(buf[:n]); werr != nil {
				_ = tmp.Close()
				return "", werr
			}

			_, _ = hasher.Write(buf[:n])

			if onProgress != nil {
				onProgress(written, total)
			}
		}

		if errors.Is(readErr, io.EOF) {
			break
		}

		if readErr != nil {
			_ = tmp.Close()
			return "", fmt.Errorf("read whisper.cpp archive: %w", readErr)
		}
	}

	if err := tmp.Close(); err != nil {
		return "", err
	}

	gotSum := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(gotSum, spec.SHA256) {
		return "", fmt.Errorf("whisper.cpp SHA-256 mismatch (got %s)", gotSum[:12])
	}

	stageDir, err := os.MkdirTemp(parentDir, "whisper-stage-*")
	if err != nil {
		return "", fmt.Errorf("create whisper staging folder: %w", err)
	}
	defer os.RemoveAll(stageDir)

	switch spec.Archive {
	case "zip":
		if err := extractWhisperZip(tmpPath, stageDir); err != nil {
			return "", err
		}
	case "tar.gz":
		if err := extractWhisperTarGz(tmpPath, stageDir); err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("unsupported whisper archive format %q", spec.Archive)
	}

	stagedBin := filepath.Join(stageDir, whisperBinaryName())
	if _, err := os.Stat(stagedBin); err != nil {
		return "", fmt.Errorf("whisper.cpp archive did not contain %s", whisperBinaryName())
	}

	backupDir := destDir + ".old"
	hadOld := false
	if _, statErr := os.Stat(destDir); statErr == nil {
		_ = os.RemoveAll(backupDir)
		if err := os.Rename(destDir, backupDir); err != nil {
			return "", fmt.Errorf("backup existing whisper folder: %w", err)
		}
		hadOld = true
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", fmt.Errorf("stat whisper folder: %w", statErr)
	}

	if err := os.Rename(stageDir, destDir); err != nil {
		if hadOld {
			_ = os.Rename(backupDir, destDir)
		}
		return "", fmt.Errorf("install whisper folder: %w", err)
	}

	if hadOld {
		_ = os.RemoveAll(backupDir)
	}

	return filepath.Join(destDir, whisperBinaryName()), nil
}

func hasPathTraversal(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "\\") || filepath.IsAbs(name) {
		return true
	}

	if len(name) >= 2 && name[1] == ':' {
		return true
	}

	return slices.Contains(strings.FieldsFunc(name, func(r rune) bool { return r == '/' || r == '\\' }), "..")
}

// isWantedWhisperFile keeps whisper-cli and its shared libraries (.dll/.so/.dylib)
// flattened into destDir so the executable resolves sibling libraries cleanly.
func isWantedWhisperFile(base string) bool {
	lower := strings.ToLower(base)
	if lower == "whisper-cli" || lower == "whisper-cli.exe" {
		return true
	}

	if strings.HasSuffix(lower, ".dll") || strings.HasSuffix(lower, ".dylib") {
		return true
	}

	if strings.HasSuffix(lower, ".so") || strings.Contains(lower, ".so.") {
		return true
	}

	return false
}

func extractWhisperZip(archivePath, destDir string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open whisper zip: %w", err)
	}
	defer zr.Close()

	var totalExtracted int64

	for _, f := range zr.File {
		if f.FileInfo().IsDir() || hasPathTraversal(f.Name) {
			continue
		}

		base := filepath.Base(f.Name)
		if base == "." || base == ".." || !isWantedWhisperFile(base) {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}

		n, writeErr := writeExtractedBinary(destDir, base, rc, whisperMaxExtractedBytes-totalExtracted)
		_ = rc.Close()

		if writeErr != nil {
			return writeErr
		}

		totalExtracted += n
	}

	return nil
}

func extractWhisperTarGz(archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open whisper tar.gz: %w", err)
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
			return fmt.Errorf("read whisper tar: %w", err)
		}

		if hdr.Typeflag != tar.TypeReg || hasPathTraversal(hdr.Name) {
			continue
		}

		base := filepath.Base(hdr.Name)
		if base == "." || base == ".." || !isWantedWhisperFile(base) {
			continue
		}

		n, writeErr := writeExtractedBinary(destDir, base, tr, whisperMaxExtractedBytes-totalExtracted)
		if writeErr != nil {
			return writeErr
		}

		totalExtracted += n
	}

	return nil
}

func writeExtractedBinary(destDir, base string, src io.Reader, remaining int64) (int64, error) {
	if remaining <= 0 {
		return 0, errors.New("whisper.cpp extracted size limit exceeded")
	}

	outPath := filepath.Join(destDir, base)
	// #nosec G304 -- base is validated through filepath.Base and isWantedWhisperFile.
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}

	n, copyErr := io.Copy(out, io.LimitReader(src, remaining+1))
	closeErr := out.Close()

	if copyErr != nil {
		_ = os.Remove(outPath)
		return 0, copyErr
	}

	if closeErr != nil {
		_ = os.Remove(outPath)
		return 0, closeErr
	}

	if n > remaining {
		_ = os.Remove(outPath)
		return 0, errors.New("whisper.cpp extracted size limit exceeded")
	}

	if strings.EqualFold(base, whisperBinaryName()) {
		// #nosec G302 -- whisper-cli must be owner-executable to run as a subprocess.
		if err := os.Chmod(outPath, 0o700); err != nil {
			_ = os.Remove(outPath)
			return 0, err
		}
	}

	return n, nil
}

func (a *App) whisperEnginePanel() {
	ws := a.whisperInstall

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Radius(10),
		s.Background(colorBg),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.Gap(8),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(a.t("whisper_install.title")).
				Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
			StateTag(a.t("common.online"), ToneWarn, iconGlobe)
		})

		ui.Text(a.t("whisper_install.subtitle")).
			Style(s.FontSize(12), s.LineHeight(1.45), s.TextColor(colorMuted))

		ui.Dynamic(func() {
			busy := ws.busy.Get()
			installed := ws.installed.Get()
			status := ws.status.Get()
			errMsg := ws.err.Get()
			done := ws.doneBytes.Get()
			total := ws.totalBytes.Get()

			if installed {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					StateTag(a.t("whisper_install.ready_badge"), ToneOk, iconCircleCheck)
					if status != "" {
						ui.Text(status).Style(s.FontSize(12), s.TextColor(colorOk), s.Grow(1))
					}
				})
				return
			}

			if busy {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					label := status
					if total > 0 {
						pct := min(100, int(done*100/total))
						label = fmt.Sprintf("%s (%s / %s · %d%%)", status, FormatBytes(done), FormatBytes(total), pct)
					}

					ui.Text(label).Style(styleMono, s.FontSize(11), s.TextColor(colorAccent))
					ActionButton(a.t("common.cancel"), iconX, "secondary", a.CancelWhisperInstall)
				})
				return
			}

			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ActionButton(a.t("whisper_install.button"), iconDownload, "primary", a.InstallWhisperEngine)
				if errMsg != "" {
					ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(colorDanger))
				}
			})
		})
	})
}
