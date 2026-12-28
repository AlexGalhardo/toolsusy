package desktopui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/transylo/app/models"
	"github.com/AlexGalhardo/transylo/app/tools"
	vipsimage "github.com/AlexGalhardo/transylo/internal/image"
)

// Host provides OS desktop services (native dialogs, folder reveal, fullscreen)
// so the UI remains decoupled from OS window handles and fully testable in unit
// tests.
type Host interface {
	PickImages() ([]string, error)
	PickDirectory(initial string) (string, error)
	OpenFolder(path string) error
	ToggleFullScreen() bool
	IsFullScreen() bool
	SetWindowTitle(title string)
}

// NoopHost is a safe default Host when running without a live desktop window.
type NoopHost struct {
	fullScreen bool
}

func (*NoopHost) PickImages() ([]string, error)        { return nil, nil }
func (*NoopHost) PickDirectory(string) (string, error) { return "", nil }
func (*NoopHost) OpenFolder(string) error              { return nil }
func (h *NoopHost) ToggleFullScreen() bool             { h.fullScreen = !h.fullScreen; return h.fullScreen }
func (h *NoopHost) IsFullScreen() bool                 { return h.fullScreen }
func (*NoopHost) SetWindowTitle(string)                {}

// Route identifies the active signed-in screen.
type Route string

const (
	RouteHome         Route = "home"
	RouteImageConvert Route = "image-convert"
	RouteHistory      Route = "history"
	RouteComingSoon   Route = "coming-soon"
)

// AuthMode chooses between first-run account creation and sign-in.
type AuthMode string

const (
	AuthSignIn        AuthMode = "sign-in"
	AuthCreateAccount AuthMode = "create-account"
)

// BatchStatus tracks the five design states of the Image Convert workbench.
type BatchStatus string

const (
	BatchEmpty    BatchStatus = "empty"
	BatchFiles    BatchStatus = "files"
	BatchRunning  BatchStatus = "running"
	BatchFinished BatchStatus = "finished"
	BatchError    BatchStatus = "error"
)

// FileStatus tracks the state of a single file row in Image Convert.
type FileStatus string

const (
	FileReady   FileStatus = "ready"
	FileWaiting FileStatus = "waiting"
	FileRunning FileStatus = "running"
	FileDone    FileStatus = "done"
	FileFailed  FileStatus = "failed"
)

// QueuedImage is one row in the Image Convert files bench.
type QueuedImage struct {
	ID         int
	Info       ImageFileInfo
	Status     FileStatus
	OutputPath string
	OutputName string
	BytesOut   int64
	SavedPct   int
	ErrorText  string
}

// App is the top-level controller and signal container for Transylo's native
// desktop UI. All signal reads/writes happen on the UI thread (or via uiCtx.Post).
type App struct {
	backend *Backend
	host    Host
	catalog []ToolEntry

	// Appearance & Shell signals
	Dark       *ui.Signal[bool]
	Rail       *ui.Signal[bool]
	FullScreen *ui.Signal[bool]

	// Auth signals
	SignedIn         *ui.Signal[bool]
	AuthMode         *ui.Signal[AuthMode]
	UserName         *ui.Signal[string]
	UserEmail        *ui.Signal[string]
	AuthName         *ui.Signal[string]
	AuthEmail        *ui.Signal[string]
	AuthPassword     *ui.Signal[string]
	AuthConfirm      *ui.Signal[string]
	AuthRemember     *ui.Signal[bool]
	AuthShowPassword *ui.Signal[bool]
	AuthError        *ui.Signal[string]
	AuthBusy         *ui.Signal[bool]

	// Navigation & Home signals
	ActiveRoute      *ui.Signal[Route]
	ActiveNav        *ui.Signal[string]
	ComingSoonTool   *ui.Signal[string]
	ComingSoonTitle  *ui.Signal[string]
	ComingSoonDetail *ui.Signal[string]
	SearchQuery      *ui.Signal[string]
	SelectedCategory *ui.Signal[string]
	Favorites        *ui.Signal[[]string]
	RecentRuns       *ui.Signal[[]RecentRun]
	HomeDropHover    *ui.Signal[bool]

	// Image Convert workbench signals
	BatchStatus   *ui.Signal[BatchStatus]
	Files         *ui.Signal[[]QueuedImage]
	PathDraft     *ui.Signal[string]
	AddError      *ui.Signal[string]
	DropHover     *ui.Signal[bool]
	OutputFormat  *ui.Signal[string]
	Quality       *ui.Signal[float64]
	ResizeModeIdx *ui.Signal[int]
	ResizeWidth   *ui.Signal[string]
	ResizeHeight  *ui.Signal[string]
	Upscale       *ui.Signal[bool]
	RotateLabel   *ui.Signal[string]
	FlipLabel     *ui.Signal[string]
	KeepMetadata  *ui.Signal[bool]
	OutputDir     *ui.Signal[string]
	ActiveCores   *ui.Signal[int]
	BatchProgress *ui.Signal[float64]
	BatchSummary  *ui.Signal[string]
	BatchDetail   *ui.Signal[string]

	TotalCores int
	MaxCores   int

	writableFormats []vipsimage.Format
	formatLabels    []string

	// Batch cancellation & UI dispatch synchronization
	mu        sync.Mutex
	nextID    int
	uiCtx     *ui.Context
	runCancel context.CancelFunc
}

// NewApp constructs the reactive desktop UI state from a booted Backend and
// optional Host.
func NewApp(ctx context.Context, backend *Backend, host Host) (*App, error) {
	if backend == nil {
		return nil, errors.New("desktopui: backend is required")
	}

	if host == nil {
		host = &NoopHost{}
	}

	prefs := backend.Prefs()
	hasUser, err := backend.HasAnyUser(ctx)
	if err != nil {
		return nil, err
	}

	var currentUser models.User
	signedIn := false
	if hasUser {
		if u, ok, restoreErr := backend.RestoredUser(ctx); restoreErr == nil && ok {
			currentUser = u
			signedIn = true
		}
	}

	authMode := AuthSignIn
	if !hasUser {
		authMode = AuthCreateAccount
	}

	writable := backend.Images().WritableFormats()
	formatLabels := make([]string, 0, len(writable))
	for _, f := range writable {
		formatLabels = append(formatLabels, f.Label())
	}

	defaultFormat := "JPEG"
	if len(formatLabels) > 0 {
		defaultFormat = formatLabels[0]
	}

	maxCores, totalCores := DefaultCoreBudget()

	a := &App{
		backend: backend,
		host:    host,
		catalog: LoadCatalog(),

		Dark:       ui.NewSignal(prefs.Dark),
		Rail:       ui.NewSignal(false),
		FullScreen: ui.NewSignal(host.IsFullScreen()),

		SignedIn:         ui.NewSignal(signedIn),
		AuthMode:         ui.NewSignal(authMode),
		UserName:         ui.NewSignal(currentUser.Name),
		UserEmail:        ui.NewSignal(currentUser.Email),
		AuthName:         ui.NewSignal(""),
		AuthEmail:        ui.NewSignal(""),
		AuthPassword:     ui.NewSignal(""),
		AuthConfirm:      ui.NewSignal(""),
		AuthRemember:     ui.NewSignal(true),
		AuthShowPassword: ui.NewSignal(false),
		AuthError:        ui.NewSignal(""),
		AuthBusy:         ui.NewSignal(false),

		ActiveRoute:      ui.NewSignal(RouteHome),
		ActiveNav:        ui.NewSignal("home"),
		ComingSoonTool:   ui.NewSignal(""),
		ComingSoonTitle:  ui.NewSignal(""),
		ComingSoonDetail: ui.NewSignal(""),
		SearchQuery:      ui.NewSignal(""),
		SelectedCategory: ui.NewSignal(""),
		Favorites:        ui.NewSignalFunc(prefs.Favorites, slices.Equal),
		RecentRuns:       ui.NewSignalFunc(prefs.RecentRuns, nil),
		HomeDropHover:    ui.NewSignal(false),

		BatchStatus:   ui.NewSignal(BatchEmpty),
		Files:         ui.NewSignalFunc([]QueuedImage(nil), nil),
		PathDraft:     ui.NewSignal(""),
		AddError:      ui.NewSignal(""),
		DropHover:     ui.NewSignal(false),
		OutputFormat:  ui.NewSignal(defaultFormat),
		Quality:       ui.NewSignal(82.0),
		ResizeModeIdx: ui.NewSignal(0),
		ResizeWidth:   ui.NewSignal("1920"),
		ResizeHeight:  ui.NewSignal("1080"),
		Upscale:       ui.NewSignal(false),
		RotateLabel:   ui.NewSignal("None"),
		FlipLabel:     ui.NewSignal("None"),
		KeepMetadata:  ui.NewSignal(false),
		OutputDir:     ui.NewSignal(prefs.OutputDir),
		ActiveCores:   ui.NewSignal(0),
		BatchProgress: ui.NewSignal(0.0),
		BatchSummary:  ui.NewSignal(""),
		BatchDetail:   ui.NewSignal(""),

		TotalCores:      totalCores,
		MaxCores:        maxCores,
		writableFormats: writable,
		formatLabels:    formatLabels,
	}

	return a, nil
}

// Version returns the version footer string.
func (a *App) Version() string { return a.backend.Version() }

// SetThemeDark switches between Cobalt + Route Dark and Light themes.
func (a *App) SetThemeDark(dark bool) {
	a.Dark.Set(dark)
	_ = a.backend.SetDarkTheme(dark)
}

// ToggleTheme flips dark/light mode.
func (a *App) ToggleTheme() {
	a.SetThemeDark(!a.Dark.Peek())
}

// ToggleCompactRail toggles the compact icon rail / fullscreen workbench mode.
func (a *App) ToggleCompactRail() {
	next := !a.Rail.Peek()
	a.Rail.Set(next)
}

// ToggleFullScreen toggles OS fullscreen and collapses/expands the sidebar rail
// to match design/v1/shell.py.
func (a *App) ToggleFullScreen() {
	fs := a.host.ToggleFullScreen()
	a.FullScreen.Set(fs)
	a.Rail.Set(fs)
}

// SubmitAuth runs CreateAccount or SignIn against the real SQLite database.
func (a *App) SubmitAuth() {
	if a.AuthBusy.Peek() {
		return
	}

	a.AuthError.Set("")
	a.AuthBusy.Set(true)
	defer a.AuthBusy.Set(false)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var (
		user models.User
		err  error
	)

	if a.AuthMode.Peek() == AuthCreateAccount {
		user, err = a.backend.CreateAccount(
			ctx,
			a.AuthName.Peek(),
			a.AuthEmail.Peek(),
			a.AuthPassword.Peek(),
			a.AuthConfirm.Peek(),
		)
	} else {
		user, err = a.backend.SignIn(
			ctx,
			a.AuthEmail.Peek(),
			a.AuthPassword.Peek(),
			a.AuthRemember.Peek(),
		)
	}

	if err != nil {
		a.AuthError.Set(err.Error())
		return
	}

	a.UserName.Set(user.Name)
	a.UserEmail.Set(user.Email)
	a.AuthPassword.Set("")
	a.AuthConfirm.Set("")
	a.AuthError.Set("")
	a.SignedIn.Set(true)
	a.ActiveRoute.Set(RouteHome)
	a.ActiveNav.Set("home")
}

// SignOut returns to the Sign In screen and clears any remembered session.
func (a *App) SignOut() {
	a.CancelBatch()
	_ = a.backend.SignOut()
	a.SignedIn.Set(false)
	a.AuthMode.Set(AuthSignIn)
	a.AuthPassword.Set("")
	a.AuthConfirm.Set("")
	a.AuthError.Set("")
}

// OpenHome navigates to the Home tool index, optionally filtering by category.
func (a *App) OpenHome(categoryGroup, navKey string) {
	a.ActiveRoute.Set(RouteHome)
	if navKey == "" {
		navKey = "home"
	}
	a.ActiveNav.Set(navKey)
	a.SelectedCategory.Set(categoryGroup)
}

// OpenTool opens a catalog tool by slug (Image Convert runs end-to-end; other
// tools open a clear "Coming soon in native UI" view for Slice 2+).
func (a *App) OpenTool(slug string) {
	if slug == "image-convert" {
		a.ActiveRoute.Set(RouteImageConvert)
		a.ActiveNav.Set("images")
		return
	}

	entry, ok := a.FindTool(slug)
	if !ok {
		a.OpenComingSoon(slug, "Tool", "This tool will arrive in the next native desktop slice.", "home")
		return
	}

	detail := entry.Summary + " Full native UI support is planned for the next slice; the web app already runs it today."
	if entry.Online {
		detail = entry.Summary + " This tool requires internet access and will arrive in a future native slice."
	}

	a.OpenComingSoon(entry.Name, entry.Title, detail, navKeyForGroup(entry.Group, entry.Name))
}

// OpenHistory opens the recent conversion history screen.
func (a *App) OpenHistory() {
	a.ActiveRoute.Set(RouteHistory)
	a.ActiveNav.Set("history")
}

// OpenComingSoon opens a clean Slice-2 placeholder screen.
func (a *App) OpenComingSoon(toolSlug, title, detail, navKey string) {
	a.ComingSoonTool.Set(toolSlug)
	a.ComingSoonTitle.Set(title)
	a.ComingSoonDetail.Set(detail)
	a.ActiveRoute.Set(RouteComingSoon)
	a.ActiveNav.Set(navKey)
}

// FindTool looks up a ToolEntry by slug.
func (a *App) FindTool(slug string) (ToolEntry, bool) {
	for _, t := range a.catalog {
		if t.Name == slug {
			return t, true
		}
	}

	return ToolEntry{}, false
}

// ToggleFavorite toggles a tool in the user's favorites and persists it.
func (a *App) ToggleFavorite(slug string) {
	favs, err := a.backend.ToggleFavorite(slug)
	if err == nil {
		a.Favorites.Set(favs)
	}
}

// IsFavorite reports whether slug is currently pinned.
func (a *App) IsFavorite(slug string) bool {
	return slices.Contains(a.Favorites.Get(), slug)
}

// SelectedOutputFormat returns the vipsimage.Format matching the OutputFormat label.
func (a *App) SelectedOutputFormat() vipsimage.Format {
	label := a.OutputFormat.Get()
	for _, f := range a.writableFormats {
		if f.Label() == label || strings.EqualFold(string(f), label) {
			return f
		}
	}

	if len(a.writableFormats) > 0 {
		return a.writableFormats[0]
	}

	return vipsimage.JPEG
}

// PickImagesAsync opens the native OS file dialog off the main thread and adds
// chosen images to the bench.
func (a *App) PickImagesAsync() {
	c := a.currentUIContext()
	go func() {
		paths, err := a.host.PickImages()
		if err != nil {
			a.post(c, func() { a.AddError.Set("Could not open file picker: " + err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.post(c, func() { a.AddImagePaths(paths) })
	}()
}

// PickOutputDirAsync opens the native directory picker off the main thread.
func (a *App) PickOutputDirAsync() {
	initial := a.OutputDir.Peek()
	c := a.currentUIContext()
	go func() {
		dir, err := a.host.PickDirectory(initial)
		if err != nil || strings.TrimSpace(dir) == "" {
			return
		}
		a.post(c, func() {
			a.OutputDir.Set(dir)
			_ = a.backend.SetOutputDir(dir)
		})
	}()
}

// OpenOutputFolder reveals the active output directory in the OS file manager.
func (a *App) OpenOutputFolder() {
	dir := a.OutputDir.Peek()
	if dir == "" {
		return
	}

	go func() {
		_ = a.host.OpenFolder(dir)
	}()
}

// AddPathFromDraft adds a file path typed into the fallback path input.
func (a *App) AddPathFromDraft() {
	raw := strings.TrimSpace(strings.Trim(a.PathDraft.Peek(), `"'`))
	if raw == "" {
		return
	}

	a.PathDraft.Set("")
	a.AddImagePaths([]string{raw})
}

// AddImagePaths probes each file using magic-byte detection and adds it to the
// Image Convert bench. Invalid or unreadable files are still surfaced clearly
// (or reported in AddError if nothing could be added).
func (a *App) AddImagePaths(paths []string) {
	if a.BatchStatus.Peek() == BatchRunning {
		return
	}

	a.AddError.Set("")

	current := slices.Clone(a.Files.Peek())
	// If the previous run finished, starting fresh when adding new files.
	if a.BatchStatus.Peek() == BatchFinished {
		current = nil
	}

	existing := make(map[string]bool, len(current))
	for _, item := range current {
		existing[item.Info.Path] = true
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var firstErr string
	added := 0

	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}

		abs, err := filepath.Abs(p)
		if err == nil {
			p = abs
		}

		if existing[p] {
			continue
		}

		info, err := a.backend.Images().ProbeFile(ctx, p)
		if err != nil {
			if firstErr == "" {
				firstErr = fmt.Sprintf("%s: %s", filepath.Base(p), err.Error())
			}
			continue
		}

		a.mu.Lock()
		a.nextID++
		id := a.nextID
		a.mu.Unlock()

		current = append(current, QueuedImage{
			ID:     id,
			Info:   info,
			Status: FileReady,
		})
		existing[p] = true
		added++
	}

	if firstErr != "" {
		a.AddError.Set(firstErr)
	}

	a.Files.Set(current)
	if len(current) > 0 {
		a.BatchStatus.Set(BatchFiles)
	} else if added == 0 {
		a.BatchStatus.Set(BatchEmpty)
	}
}

// HandleHomeDrop routes files dropped onto the Home drop card directly into
// Image Convert and loads them onto the bench.
func (a *App) HandleHomeDrop(paths []string) {
	if len(paths) == 0 {
		return
	}

	a.OpenTool("image-convert")
	a.AddImagePaths(paths)
}

// RemoveFile removes one item from the files bench by ID.
func (a *App) RemoveFile(id int) {
	if a.BatchStatus.Peek() == BatchRunning {
		return
	}

	current := slices.Clone(a.Files.Peek())
	current = slices.DeleteFunc(current, func(q QueuedImage) bool { return q.ID == id })
	a.Files.Set(current)

	if len(current) == 0 {
		a.BatchStatus.Set(BatchEmpty)
		a.AddError.Set("")
	} else if a.BatchStatus.Peek() == BatchError {
		// Re-check if any failed rows remain.
		hasFailed := slices.ContainsFunc(current, func(q QueuedImage) bool { return q.Status == FileFailed })
		if !hasFailed {
			a.BatchStatus.Set(BatchFinished)
		}
	}
}

// ClearFiles resets the Image Convert bench to empty.
func (a *App) ClearFiles() {
	if a.BatchStatus.Peek() == BatchRunning {
		return
	}

	a.Files.Set(nil)
	a.BatchStatus.Set(BatchEmpty)
	a.BatchProgress.Set(0)
	a.BatchSummary.Set("")
	a.BatchDetail.Set("")
	a.AddError.Set("")
}

// BuildImageConvertOptions translates the UI option signals into Transylo's
// validated tools.ImageConvertOptions struct.
func (a *App) BuildImageConvertOptions() (tools.ImageConvertOptions, error) {
	to := ""
	label := a.OutputFormat.Peek()
	for _, f := range a.writableFormats {
		if f.Label() == label || strings.EqualFold(string(f), label) {
			to = string(f)
			break
		}
	}

	resizeModes := []string{"", string(vipsimage.ResizeFit), string(vipsimage.ResizeFill), string(vipsimage.ResizeExact)}
	resizeIdx := a.ResizeModeIdx.Peek()
	resizeMode := ""
	if resizeIdx >= 0 && resizeIdx < len(resizeModes) {
		resizeMode = resizeModes[resizeIdx]
	}

	var width, height int
	if resizeMode != "" {
		wStr := strings.TrimSpace(a.ResizeWidth.Peek())
		hStr := strings.TrimSpace(a.ResizeHeight.Peek())
		if wStr != "" {
			v, err := strconv.Atoi(wStr)
			if err != nil || v < 0 {
				return tools.ImageConvertOptions{}, errors.New("Width must be a positive number of pixels.")
			}
			width = v
		}
		if hStr != "" {
			v, err := strconv.Atoi(hStr)
			if err != nil || v < 0 {
				return tools.ImageConvertOptions{}, errors.New("Height must be a positive number of pixels.")
			}
			height = v
		}
	}

	rotate := 0
	switch a.RotateLabel.Peek() {
	case "90° clockwise":
		rotate = 90
	case "180°":
		rotate = 180
	case "270° clockwise":
		rotate = 270
	}

	flip := ""
	switch a.FlipLabel.Peek() {
	case "Horizontal":
		flip = string(vipsimage.FlipHorizontal)
	case "Vertical":
		flip = string(vipsimage.FlipVertical)
	}

	opts := tools.ImageConvertOptions{
		To:           to,
		Quality:      int(a.Quality.Peek()),
		Resize:       resizeMode,
		Width:        width,
		Height:       height,
		Upscale:      a.Upscale.Peek(),
		Rotate:       rotate,
		Flip:         flip,
		KeepMetadata: a.KeepMetadata.Peek(),
	}

	norm, err := opts.Normalise(a.writableFormats)
	if err != nil {
		return tools.ImageConvertOptions{}, errors.New(formatAuthError(err))
	}

	return norm, nil
}

// StartBatch launches bounded-concurrency conversion of all queued images
// (or only failed images when retryOnly is true).
func (a *App) StartBatch(retryOnly bool) {
	if a.BatchStatus.Peek() == BatchRunning {
		return
	}

	files := slices.Clone(a.Files.Peek())
	if len(files) == 0 {
		return
	}

	opts, err := a.BuildImageConvertOptions()
	if err != nil {
		a.AddError.Set(err.Error())
		return
	}

	// Select indices to run.
	var indices []int
	var toRun []ImageFileInfo
	for i := range files {
		if retryOnly && files[i].Status != FileFailed {
			continue
		}
		files[i].Status = FileWaiting
		files[i].ErrorText = ""
		indices = append(indices, i)
		toRun = append(toRun, files[i].Info)
	}

	if len(toRun) == 0 {
		return
	}

	a.AddError.Set("")
	a.Files.Set(files)
	a.BatchStatus.Set(BatchRunning)
	a.BatchProgress.Set(0)
	a.ActiveCores.Set(0)

	outputDir := a.OutputDir.Peek()
	if strings.TrimSpace(outputDir) == "" {
		outputDir = defaultOutputDir()
		a.OutputDir.Set(outputDir)
	}

	runCtx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.runCancel = cancel
	c := a.uiCtx
	a.mu.Unlock()

	startedAt := time.Now()
	targetLabel := vipsimage.Format(opts.To).Label()

	go func() {
		defer cancel()

		outcomes := ConvertBatch(runCtx, a.backend.Images(), toRun, opts, outputDir, a.MaxCores, func(ev BatchEvent) {
			a.post(c, func() {
				cur := slices.Clone(a.Files.Peek())
				fileIdx := indices[ev.Index]
				if fileIdx >= 0 && fileIdx < len(cur) {
					if ev.Started {
						cur[fileIdx].Status = FileRunning
					} else if ev.Outcome != nil {
						if ev.Outcome.Err != nil {
							cur[fileIdx].Status = FileFailed
							if errors.Is(ev.Outcome.Err, context.Canceled) {
								cur[fileIdx].ErrorText = "Cancelled."
							} else {
								cur[fileIdx].ErrorText = ev.Outcome.Err.Error()
							}
						} else {
							cur[fileIdx].Status = FileDone
							cur[fileIdx].OutputPath = ev.Outcome.OutputPath
							cur[fileIdx].OutputName = ev.Outcome.OutputName
							cur[fileIdx].BytesOut = ev.Outcome.BytesOut
							cur[fileIdx].SavedPct = ev.Outcome.SavedPercent()
							cur[fileIdx].ErrorText = ""
						}
					}
					a.Files.Set(cur)
				}

				a.ActiveCores.Set(ev.ActiveCores)
				if ev.TotalCount > 0 {
					a.BatchProgress.Set(float64(ev.DoneCount) / float64(ev.TotalCount))
				}
			})
		})

		// Capture cancellation state BEFORE defer cancel() runs as this goroutine returns.
		elapsed := time.Since(startedAt)
		cancelled := errors.Is(runCtx.Err(), context.Canceled)
		a.post(c, func() {
			a.mu.Lock()
			a.runCancel = nil
			a.mu.Unlock()

			a.ActiveCores.Set(0)
			cur := a.Files.Peek()

			var okCount, failCount int
			var totalIn, totalOut int64
			for _, f := range cur {
				switch f.Status {
				case FileDone:
					okCount++
					totalIn += f.Info.SizeBytes
					totalOut += f.BytesOut
				case FileFailed:
					failCount++
				}
			}

			switch {
			case failCount > 0 || cancelled:
				a.BatchStatus.Set(BatchError)
				if cancelled {
					a.BatchSummary.Set(fmt.Sprintf("%d of %d converted before cancellation", okCount, len(cur)))
				} else {
					a.BatchSummary.Set(fmt.Sprintf("%d of %d converted", okCount, len(cur)))
				}
				a.BatchDetail.Set(fmt.Sprintf("%d failed: see the highlighted rows below", failCount))
			default:
				a.BatchStatus.Set(BatchFinished)
				savedPct := 0
				if totalIn > 0 && totalOut < totalIn {
					savedPct = int((totalIn - totalOut) * 100 / totalIn)
				}
				label := "image"
				if okCount != 1 {
					label = "images"
				}
				a.BatchSummary.Set(fmt.Sprintf("%d %s converted", okCount, label))
				a.BatchDetail.Set(fmt.Sprintf("%s to %s, %d%% smaller, in %.1f s",
					FormatBytes(totalIn), FormatBytes(totalOut), savedPct, elapsed.Seconds()))
			}

			// Record a recent run entry for Home & History.
			runName := fmt.Sprintf("%d images", len(outcomes))
			if len(outcomes) == 1 && len(toRun) == 1 {
				runName = toRun[0].Name
			}
			runs, err := a.backend.RecordRun(RecentRun{
				ID:        fmt.Sprintf("run-%d", time.Now().UnixNano()),
				Name:      runName,
				Tool:      "Convert to " + targetLabel,
				ToolName:  "image-convert",
				Detail:    a.BatchDetail.Peek(),
				OutputDir: outputDir,
				Success:   failCount == 0 && !cancelled,
				At:        time.Now(),
			})
			if err == nil {
				a.RecentRuns.Set(runs)
			}
		})
	}()
}

// CancelBatch cancels any running image conversion batch immediately via context.
func (a *App) CancelBatch() {
	a.mu.Lock()
	cancel := a.runCancel
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (a *App) bindUIContext(c *ui.Context) {
	a.mu.Lock()
	a.uiCtx = c
	a.mu.Unlock()
}

func (a *App) currentUIContext() *ui.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.uiCtx
}

func (a *App) post(c *ui.Context, fn func()) {
	if c != nil {
		c.Post(fn)
		return
	}

	fn()
}

func navKeyForGroup(group, toolName string) string {
	if toolName == "video-download" {
		return "download"
	}

	switch group {
	case "Images":
		return "images"
	case "Video and audio":
		return "media"
	case "PDF tools":
		return "pdf"
	case "Archives and data":
		return "archives"
	default:
		return "dev"
	}
}
