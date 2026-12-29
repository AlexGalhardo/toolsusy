// Command transylo-desktop runs Transylo's native Go desktop UI with MyGo
// (github.com/egoist/mygo/ui) — no webview, no CGO on desktops.
//
// It boots Transylo in local SQLite mode in this process, opens a native MyGo
// window with the Cobalt + Route design system, and shuts the database down
// cleanly on exit. Set TRANSYLO_TOOL (e.g. "image-convert") to jump straight
// to a tool after signing in.
//
// It is not what the installers ship: ./cmd/desktop (the web pages in a window)
// stays the released app until this one reaches every tool in the catalogue.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/bootstrap"
	"github.com/AlexGalhardo/toolsusy/internal/desktop"
	"github.com/AlexGalhardo/toolsusy/internal/desktopui"
	"github.com/AlexGalhardo/toolsusy/internal/envvar"
)

// version is the release, set with -X main.version at build time.
var version = "dev"

// stopTimeout bounds the clean shutdown of the local database.
const stopTimeout = 15 * time.Second

func main() {
	os.Exit(run())
}

func run() int {
	// A desktop install runs locally, not as a hosted production container.
	if os.Getenv("APP_ENV") != "testing" {
		_ = os.Setenv("APP_ENV", "local")
	}

	dataDir, err := bootstrap.DataDir()
	if err != nil {
		return fatalStartup(err)
	}

	bootCtx, cancelBoot := context.WithTimeout(context.Background(), 60*time.Second)
	backend, err := desktopui.OpenBackend(bootCtx, desktopui.BackendOptions{
		DataDir: dataDir,
		Version: desktop.ReleaseLabel(version),
		Secrets: secretStore(),
	})
	cancelBoot()
	if running, ok := errors.AsType[*desktop.RunningError](err); ok {
		return alreadyRunning(running.Origin)
	}
	if err != nil {
		return fatalStartup(err)
	}

	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
		defer cancel()
		if err := backend.Close(ctx); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()

	host := &mygoHost{}
	app, err := desktopui.NewApp(context.Background(), backend, host)
	if err != nil {
		return fatalStartup(err)
	}
	// Runs before the backend closes: running jobs stop before the database does.
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
		defer cancel()
		if err := app.Close(ctx); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()

	if slug := strings.TrimSpace(envvar.Get(os.Getenv, envvar.Tool)); slug != "" {
		app.OpenTool(slug)
	}

	title := "Transylo"
	if lbl := desktop.ReleaseLabel(version); lbl != "" && lbl != "dev" {
		title += " " + lbl
	}

	mygo.App.SetName("Transylo")
	mygo.App.WhenReady(func() {
		if _, err := desktopui.RegisterFonts(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}

		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     title,
			Width:     1366,
			Height:    840,
			MinWidth:  960,
			MinHeight: 640,
			StateKey:  "main",
			Content:   ui.View(app.View),
		})
		host.setWindow(win)
		backend.OnFocusRequest(func() {
			win.Restore()
			win.Focus()
		})
	})

	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	return 0
}

// alreadyRunning brings the running native app forward. The web-view app cannot
// be asked to, so for it, or when the request fails, a dialog says why nothing
// else opened.
func alreadyRunning(origin string) int {
	if desktop.FocusRunning(context.Background(), origin) {
		return 0
	}

	mygo.App.SetName("Transylo")
	mygo.App.WhenReady(func() {
		// Off the UI thread: the dialog waits for the person.
		go func() {
			_, err := mygo.Dialog.Message(mygo.MessageOptions{
				Title:   "Transylo",
				Message: "Transylo is already open.",
				Detail:  "Close the other Transylo window, then start this one again.",
			})
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}

			mygo.App.Quit()
		}()
	})

	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}

	return 1
}

func fatalStartup(cause error) int {
	fmt.Fprintln(os.Stderr, cause)
	return 1
}

type mygoHost struct {
	mu  sync.RWMutex
	win *mygo.Window
}

func (h *mygoHost) setWindow(w *mygo.Window) {
	h.mu.Lock()
	h.win = w
	h.mu.Unlock()
}

func (h *mygoHost) window() *mygo.Window {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.win
}

func (h *mygoHost) PickImages() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:   h.window(),
		Title:    "Choose images",
		Multiple: true,
		Filters: []mygo.FileFilter{
			{
				Name:       "Images",
				Extensions: []string{"png", "jpg", "jpeg", "webp", "avif", "gif", "tiff", "tif", "bmp", "ico"},
			},
		},
	})
}

func (h *mygoHost) PickPDFs() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:   h.window(),
		Title:    "Choose PDFs",
		Multiple: true,
		Filters: []mygo.FileFilter{
			{Name: "PDF Documents", Extensions: []string{"pdf"}},
		},
	})
}

func (h *mygoHost) PickMedia() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:   h.window(),
		Title:    "Choose videos or audio",
		Multiple: true,
		Filters: []mygo.FileFilter{
			{
				Name:       "Video & Audio",
				Extensions: []string{"mp4", "webm", "mkv", "mov", "avi", "mp3", "wav", "flac", "ogg", "aac", "m4a"},
			},
		},
	})
}

func (h *mygoHost) PickFiles(title string, extensions []string, multiple bool) ([]string, error) {
	options := mygo.OpenDialogOptions{Parent: h.window(), Title: title, Multiple: multiple}
	if len(extensions) > 0 {
		options.Filters = []mygo.FileFilter{{Name: title, Extensions: extensions}}
	}

	return mygo.Dialog.Open(options)
}

func (h *mygoHost) SaveFile(defaultName string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      h.window(),
		Title:       "Save file",
		DefaultPath: defaultName,
	})
}

func (h *mygoHost) PickDirectory(initial string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      h.window(),
		Title:       "Choose output folder",
		Directory:   true,
		DefaultPath: initial,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}

	return paths[0], nil
}

func (*mygoHost) OpenFolder(path string) error {
	return mygo.Shell.OpenPath(path)
}

func (*mygoHost) OpenURL(url string) error {
	return mygo.Shell.OpenExternal(url)
}

func (h *mygoHost) ToggleFullScreen() bool {
	win := h.window()
	if win == nil {
		return false
	}

	win.ToggleFullScreen()
	return win.IsFullScreen()
}

func (h *mygoHost) IsFullScreen() bool {
	win := h.window()
	if win == nil {
		return false
	}

	return win.IsFullScreen()
}

func (h *mygoHost) SetWindowTitle(title string) {
	if win := h.window(); win != nil {
		win.SetTitle(title)
	}
}
