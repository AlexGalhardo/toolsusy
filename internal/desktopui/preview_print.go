package desktopui

import (
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // preview decoding
	_ "image/jpeg" // preview decoding
	_ "image/png"  // preview decoding
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/bmp" // preview decoding
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/tiff" // preview decoding
	_ "golang.org/x/image/webp" // preview decoding

	"github.com/AlexGalhardo/toolsusy/internal/engine"
	vipsimage "github.com/AlexGalhardo/toolsusy/internal/image"
)

const previewMaxSide = 360

// previewEntry caches one decoded thumbnail bitmap for a file path.
type previewEntry struct {
	bitmap  *ui.Bitmap
	width   int
	height  int
	isPDF   bool
	errText string
}

type previewCache struct {
	mu      sync.Mutex
	items   map[string]previewEntry
	loading map[string]bool
	rev     *ui.Signal[int]
	notice  *ui.Signal[string]
}

func newPreviewCache() *previewCache {
	return &previewCache{
		items:   map[string]previewEntry{},
		loading: map[string]bool{},
		rev:     ui.NewSignal(0),
		notice:  ui.NewSignal(""),
	}
}

func (c *previewCache) reset() {
	c.mu.Lock()
	c.items = map[string]previewEntry{}
	c.loading = map[string]bool{}
	c.mu.Unlock()
	c.rev.Set(c.rev.Peek() + 1)
	c.notice.Set("")
}

func isPreviewableImagePath(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".tif", ".tiff", ".webp":
		return true
	default:
		return false
	}
}

func isPreviewablePDFPath(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".pdf")
}

func isPrintablePath(path string) bool {
	return isPreviewableImagePath(path) || isPreviewablePDFPath(path) || strings.EqualFold(filepath.Ext(path), ".svg")
}

// loadPreview returns a cached bitmap for path or triggers background decoding.
func (a *App) loadPreview(path string) (previewEntry, bool) {
	if path == "" || a.previews == nil {
		return previewEntry{}, false
	}

	// Read revision signal so callers re-render when background decoding lands.
	_ = a.previews.rev.Get()

	a.previews.mu.Lock()
	if entry, ok := a.previews.items[path]; ok {
		a.previews.mu.Unlock()
		return entry, true
	}
	if a.previews.loading[path] {
		a.previews.mu.Unlock()
		return previewEntry{}, false
	}
	a.previews.loading[path] = true
	a.previews.mu.Unlock()

	post := a.sessionPost()
	a.run(func() {
		var entry previewEntry
		switch {
		case isPreviewableImagePath(path):
			bmp, w, h, err := decodeImagePreview(path, previewMaxSide)
			if err == nil {
				entry = previewEntry{bitmap: bmp, width: w, height: h}
			} else {
				entry = previewEntry{errText: err.Error()}
			}
		case isPreviewablePDFPath(path):
			entry.isPDF = true
			bmp, w, h, err := a.renderPDFPreview(path)
			if err == nil {
				entry.bitmap, entry.width, entry.height = bmp, w, h
			} else {
				entry.errText = err.Error()
			}
		}

		post(func() {
			a.previews.mu.Lock()
			a.previews.items[path] = entry
			delete(a.previews.loading, path)
			a.previews.mu.Unlock()
			a.previews.rev.Set(a.previews.rev.Peek() + 1)
		})
	})

	return previewEntry{}, false
}

func decodeImagePreview(path string, maxSide int) (*ui.Bitmap, int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, 0, err
	}
	defer func() { _ = f.Close() }()

	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, 0, 0, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > vipsimage.MaxPixels {
		return nil, 0, 0, fmt.Errorf("image dimensions %dx%d exceed preview cap", cfg.Width, cfg.Height)
	}

	if _, err := f.Seek(0, 0); err != nil {
		return nil, 0, 0, err
	}

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, 0, 0, err
	}

	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	tw, th := w, h
	if max(w, h) > maxSide {
		if w >= h {
			tw = maxSide
			th = max(1, h*maxSide/w)
		} else {
			th = maxSide
			tw = max(1, w*maxSide/h)
		}
	}

	thumb := image.NewNRGBA(image.Rect(0, 0, tw, th))
	xdraw.BiLinear.Scale(thumb, thumb.Bounds(), src, b, xdraw.Over, nil)

	return ui.NewBitmap(thumb), w, h, nil
}

func (a *App) renderPDFPreview(path string) (*ui.Bitmap, int, int, error) {
	if a.backend == nil || a.backend.work == nil || a.backend.work.conv == nil {
		return nil, 0, 0, errors.New("pdftoppm unavailable")
	}

	pdftoppm, ok := a.backend.work.conv.Engines().Path("pdftoppm")
	if !ok {
		return nil, 0, 0, errors.New("pdftoppm unavailable")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dir, staged, remove, err := a.backend.work.scratch(path, "preview.pdf")
	if err != nil {
		return nil, 0, 0, err
	}
	defer remove()

	prefix := filepath.Join(dir, "page")
	_, err = a.backend.work.conv.Runner().Run(ctx, engine.Command{
		Path: pdftoppm,
		Args: []string{"-png", "-f", "1", "-l", "1", "-r", "96", "-singlefile", staged, prefix},
		Dir:  dir,
	})
	if err != nil {
		return nil, 0, 0, err
	}

	return decodeImagePreview(prefix+".png", previewMaxSide)
}

// PrintLocalFile sends path to the OS printer via Host.PrintFile off the UI
// thread and shows a brief status notice.
func (a *App) PrintLocalFile(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}

	post := a.sessionPost()
	a.run(func() {
		err := a.host.PrintFile(path)
		post(func() {
			if err != nil {
				a.previews.notice.Set(a.t("preview.print_failed", err.Error()))
				return
			}
			a.previews.notice.Set(a.t("preview.print_started"))
		})
	})
}

// mediaPreviewStrip renders an inline thumbnail/page preview card with a Print
// button for uploaded or processed images and PDFs.
func (a *App) mediaPreviewStrip(badge, path string) {
	if path == "" || !isPrintablePath(path) {
		return
	}

	entry, ready := a.loadPreview(path)

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Gap(8),
		s.Radius(8),
		s.Background(colorBg),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
				StateTag(badge, ToneAccent, iconEye)
				ui.Text(filepath.Base(path)).
					Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true), s.Grow(1))
			})

			ActionButton(a.t("preview.print"), iconPrinter, "secondary", func() {
				a.PrintLocalFile(path)
			})
		})

		if ready && entry.bitmap != nil {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Height(170),
				s.Radius(6),
				s.Background(colorRaised),
				s.BorderWidth(1),
				s.BorderColor(colorLine),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Padding(6),
			).Children(func() {
				ui.Image(entry.bitmap).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		} else if isPreviewablePDFPath(path) && ready && entry.errText != "" {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(4, 2)).Children(func() {
				ui.Icon(iconFileText).Style(s.Width(16), s.Height(16), s.TextColor(colorMuted))
				ui.Text(a.t("preview.pdf_unavailable")).Style(s.FontSize(12), s.TextColor(colorDim))
			})
		}

		ui.Show(func() bool { return a.previews.notice.Get() != "" }, func() {
			ui.Dynamic(func() {
				ui.Text(a.previews.notice.Get()).Style(s.FontSize(11), s.TextColor(colorMuted))
			})
		})
	})
}
