// Command desktop runs Toolsusy's native Go desktop UI with MyGo
// (github.com/egoist/mygo/ui) — no webview, no CGO on desktops.
//
// It boots Toolsusy in local SQLite mode in this process, opens a native MyGo
// window with the Cobalt + Route design system, and shuts the database down
// cleanly on exit. Set TOOLSUSY_TOOL (e.g. "image-convert") to jump straight
// to a tool after signing in.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/bootstrap"
	"github.com/AlexGalhardo/toolsusy/internal/desktop"
	"github.com/AlexGalhardo/toolsusy/internal/desktopui"
	"github.com/AlexGalhardo/toolsusy/internal/envvar"
	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

//go:embed icon.png
var appIconPNG []byte

// version is the release, set with -X main.version at build time.
var version = "0.14.1"

// stopTimeout bounds the clean shutdown of the local database.
const stopTimeout = 15 * time.Second

func main() {
	os.Exit(run())
}

func run() (exitCode int) {
	// A desktop install runs locally, not as a hosted production container.
	if os.Getenv("APP_ENV") != "testing" {
		_ = os.Setenv("APP_ENV", "local")
	}

	dataDir, err := bootstrap.DataDir()
	if err != nil {
		return fatalStartup(err)
	}

	releaseLabel := desktop.ReleaseLabel(version)

	// Top-level panic recovery persists a sanitized crash dump to DataDir so
	// the next startup consumes it into the local Error reports ledger.
	defer func() {
		if rec := recover(); rec != nil {
			stack := debug.Stack()
			_ = errorreport.WritePendingCrash(dataDir, errorreport.PendingCrash{
				Area:       "desktop",
				Target:     "main",
				Recovered:  fmt.Sprintf("%v", rec),
				Stack:      string(stack),
				AppVersion: releaseLabel,
			})
			fmt.Fprintf(os.Stderr, "toolsusy desktop panic: %v\n%s\n", rec, stack)
			exitCode = 2
		}
	}()

	bootCtx, cancelBoot := context.WithTimeout(context.Background(), 60*time.Second)
	var reporter *errorreport.Reporter
	if rep, repErr := errorreport.New(errorreport.Config{
		DataDir:    dataDir,
		AppVersion: releaseLabel,
	}); repErr == nil {
		reporter = rep
		errorreport.Install(reporter)
		_, _, _ = reporter.ConsumePendingCrash(bootCtx)
	}

	actorKind, actorLabel := defaultActor()
	backend, err := desktopui.OpenBackend(bootCtx, desktopui.BackendOptions{
		DataDir:    dataDir,
		Version:    releaseLabel,
		Secrets:    secretStore(),
		Reporter:   reporter,
		ActorKind:  actorKind,
		ActorLabel: actorLabel,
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

	title := "Toolsusy"
	if lbl := desktop.ReleaseLabel(version); lbl != "" && lbl != "dev" {
		title += " " + lbl
	}

	mygo.App.SetName("Toolsusy")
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
		if err := win.SetIcon(appIconPNG); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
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

	mygo.App.SetName("Toolsusy")
	mygo.App.WhenReady(func() {
		// Off the UI thread: the dialog waits for the person.
		go func() {
			_, err := mygo.Dialog.Message(mygo.MessageOptions{
				Title:   "Toolsusy",
				Message: "Toolsusy is already open.",
				Detail:  "Close the other Toolsusy window, then start this one again.",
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
	mu         sync.RWMutex
	win        *mygo.Window
	fullScreen bool
}

func (h *mygoHost) setWindow(w *mygo.Window) {
	h.mu.Lock()
	h.win = w
	if w != nil {
		h.fullScreen = w.IsFullScreen()
	}
	h.mu.Unlock()
	if w != nil {
		w.OnEnterFullScreen(func() {
			h.mu.Lock()
			h.fullScreen = true
			h.mu.Unlock()
		})
		w.OnLeaveFullScreen(func() {
			h.mu.Lock()
			h.fullScreen = false
			h.mu.Unlock()
		})
	}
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

func (*mygoHost) PrintFile(path string) error {
	return printFileOS(path)
}

func (h *mygoHost) ToggleFullScreen() bool {
	h.mu.Lock()
	win := h.win
	if win == nil {
		h.mu.Unlock()
		return false
	}

	next := !h.fullScreen
	h.fullScreen = next
	h.mu.Unlock()

	win.SetFullScreen(next)
	return next
}

func (h *mygoHost) IsFullScreen() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.win == nil {
		return false
	}

	return h.fullScreen
}

func (h *mygoHost) SetWindowTitle(title string) {
	if win := h.window(); win != nil {
		win.SetTitle(title)
	}
}
