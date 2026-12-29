package desktopui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/transcribe"
)

type speechModelStore interface {
	Installed() ([]string, error)
	Download(ctx context.Context, name string, progress func(done, total int64)) (string, error)
}

type speechModelsState struct {
	installed   *ui.Signal[[]string]
	downloading *ui.Signal[string]
	doneBytes   *ui.Signal[int64]
	totalBytes  *ui.Signal[int64]
	err         *ui.Signal[string]

	// openStore overrides Backend.SpeechModelStore in tests.
	openStore func() (speechModelStore, error)

	mu     sync.Mutex
	cancel context.CancelFunc
}

func newSpeechModelsState() *speechModelsState {
	return &speechModelsState{
		installed:   ui.NewSignalFunc([]string(nil), slices.Equal),
		downloading: ui.NewSignal(""),
		doneBytes:   ui.NewSignal(int64(0)),
		totalBytes:  ui.NewSignal(int64(0)),
		err:         ui.NewSignal(""),
	}
}

func (m *speechModelsState) cancelActive() {
	m.mu.Lock()
	cancel := m.cancel
	m.cancel = nil
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (m *speechModelsState) reset() {
	m.downloading.Set("")
	m.doneBytes.Set(0)
	m.totalBytes.Set(0)
	m.err.Set("")
}

func (a *App) speechModelStore() (speechModelStore, error) {
	if a.speechModels.openStore != nil {
		return a.speechModels.openStore()
	}

	return a.backend.SpeechModelStore()
}

// SpeechModelStore returns the whisper.cpp model store rooted in this desktop
// profile's data directory.
func (b *Backend) SpeechModelStore() (*transcribe.Store, error) {
	dir := transcribe.ModelDir(func(key string) string {
		if key == "DATA_DIR" {
			return b.dataDir
		}

		return os.Getenv(key)
	})

	return transcribe.NewStore(dir)
}

// RefreshSpeechModels reads the installed transcription models from disk.
func (a *App) RefreshSpeechModels() {
	store, err := a.speechModelStore()
	if err != nil {
		return
	}

	installed, err := store.Installed()
	if err != nil {
		return
	}

	a.speechModels.installed.Set(installed)
}

// DownloadSpeechModel fetches a pinned whisper.cpp ggml model with SHA-256
// verification and throttled live progress updates.
func (a *App) DownloadSpeechModel(name string) {
	if a.speechModels.downloading.Peek() != "" {
		return
	}

	store, err := a.speechModelStore()
	if err != nil {
		a.speechModels.err.Set(err.Error())
		return
	}

	var targetSize int64
	for _, m := range transcribe.Models() {
		if m.Name == name {
			targetSize = m.Size
			break
		}
	}

	ctx, cancel := context.WithCancel(context.Background())

	a.speechModels.mu.Lock()
	a.speechModels.cancel = cancel
	a.speechModels.mu.Unlock()

	a.speechModels.err.Set("")
	a.speechModels.downloading.Set(name)
	a.speechModels.doneBytes.Set(0)
	a.speechModels.totalBytes.Set(targetSize)

	post := a.sessionPost()

	a.run(func() {
		defer func() {
			a.speechModels.mu.Lock()
			a.speechModels.cancel = nil
			a.speechModels.mu.Unlock()
			cancel()
		}()

		var lastUpdate time.Time

		_, err := store.Download(ctx, name, func(done, total int64) {
			now := time.Now()
			if done < total && now.Sub(lastUpdate) < 100*time.Millisecond {
				return
			}

			lastUpdate = now

			post(func() {
				a.speechModels.doneBytes.Set(done)
				a.speechModels.totalBytes.Set(total)
			})
		})

		installed, _ := store.Installed()

		post(func() {
			a.speechModels.downloading.Set("")
			a.speechModels.doneBytes.Set(0)
			a.speechModels.totalBytes.Set(0)
			a.speechModels.installed.Set(installed)

			if err != nil && !errors.Is(err, context.Canceled) {
				a.speechModels.err.Set(err.Error())
			}
		})
	})
}

// CancelSpeechModelDownload aborts an in-flight model download.
func (a *App) CancelSpeechModelDownload() {
	a.speechModels.cancelActive()
}

func (a *App) speechModelsPanel() {
	sm := a.speechModels

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(12),
		s.Radius(8),
		s.Background(colorBg),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.Gap(8),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("transcribe.models_heading")).
				Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorText))
			StateTag(a.t("common.online"), ToneWarn, iconGlobe)
		})

		ui.Text(a.t("transcribe.models_hint")).
			Style(s.FontSize(11), s.TextColor(colorDim), s.LineHeight(1.4))

		ui.Show(func() bool { return sm.err.Get() != "" }, func() {
			ui.Text(sm.err).Style(s.FontSize(11), s.TextColor(colorDanger))
		})

		for _, m := range transcribe.Models() {
			model := m
			ui.Row().Style(
				s.Width(s.Fill),
				s.Justify(s.SpaceBetween),
				s.Align(s.Center),
				s.Gap(8),
				s.Padding(6, 0),
				s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(colorLine),
			).Children(func() {
				ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(model.Name).
						Style(styleMono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text(FormatBytes(model.Size)).Style(s.FontSize(11), s.TextColor(colorDim))
				})

				ui.DynamicOn(func() struct {
					installed bool
					active    string
				} {
					return struct {
						installed bool
						active    string
					}{
						installed: slices.Contains(sm.installed.Get(), model.Name),
						active:    sm.downloading.Get(),
					}
				}, func(st struct {
					installed bool
					active    string
				},
				) {
					switch {
					case st.installed:
						StateTag(a.t("transcribe.model_installed"), ToneOk, iconCircleCheck)
					case st.active == model.Name:
						ActionButton(a.t("common.cancel"), nil, "danger", a.CancelSpeechModelDownload)
					default:
						ActionButton(a.t("transcribe.model_download"), iconDownload, "secondary", func() {
							a.DownloadSpeechModel(model.Name)
						}).Disabled(func() bool { return sm.downloading.Get() != "" })
					}
				})
			})
		}

		// Live progress bar when a download is active.
		ui.Show(func() bool { return sm.downloading.Get() != "" }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Padding(4, 0, 0, 0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(func() string {
						return a.t("transcribe.downloading_model", sm.downloading.Get())
					}).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorAccent))
					ui.Text(func() string {
						done, total := sm.doneBytes.Get(), sm.totalBytes.Get()
						if total <= 0 {
							return FormatBytes(done)
						}
						pct := min(done*100/total, 100)
						return fmt.Sprintf("%d%% · %s / %s", pct, FormatBytes(done), FormatBytes(total))
					}).Style(styleMono, s.FontSize(11), s.TextColor(colorMuted))
				})

				ui.ProgressBar(func() float64 {
					done, total := sm.doneBytes.Get(), sm.totalBytes.Get()
					if total <= 0 {
						return 0
					}
					return min(float64(done)/float64(total), 1)
				}).Label(a.t("transcribe.download_progress_label")).Style(s.Width(s.Fill), s.Height(6))
			})
		})
	})
}
