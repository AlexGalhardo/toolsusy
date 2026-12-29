package desktopui

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/app/tools"
	brlookup "github.com/AlexGalhardo/toolsusy/internal/devtools/lookup"
	vipsimage "github.com/AlexGalhardo/toolsusy/internal/image"
)

// Host provides OS desktop services (native dialogs, folder reveal, fullscreen)
// so the UI remains decoupled from OS window handles and fully testable in unit
// tests.
type Host interface {
	PickImages() ([]string, error)
	PickPDFs() ([]string, error)
	PickMedia() ([]string, error)
	// PickFiles opens a dialog for the files with these extensions, any file
	// when there are none.
	PickFiles(title string, extensions []string, multiple bool) ([]string, error)
	PickDirectory(initial string) (string, error)
	SaveFile(defaultName string) (string, error)
	OpenFolder(path string) error
	OpenURL(url string) error
	ToggleFullScreen() bool
	IsFullScreen() bool
	SetWindowTitle(title string)
}

// NoopHost is a safe default Host when running without a live desktop window.
type NoopHost struct {
	fullScreen bool
}

// PickImages picks nothing.
func (*NoopHost) PickImages() ([]string, error) { return nil, nil }

// PickPDFs picks nothing.
func (*NoopHost) PickPDFs() ([]string, error) { return nil, nil }

// PickMedia picks nothing.
func (*NoopHost) PickMedia() ([]string, error) { return nil, nil }

// PickFiles picks nothing.
func (*NoopHost) PickFiles(string, []string, bool) ([]string, error) { return nil, nil }

// PickDirectory picks nothing.
func (*NoopHost) PickDirectory(string) (string, error) { return "", nil }

// SaveFile picks nothing.
func (*NoopHost) SaveFile(string) (string, error) { return "", nil }

// OpenFolder does nothing.
func (*NoopHost) OpenFolder(string) error { return nil }

// OpenURL does nothing.
func (*NoopHost) OpenURL(string) error { return nil }

// ToggleFullScreen flips the remembered state.
func (h *NoopHost) ToggleFullScreen() bool { h.fullScreen = !h.fullScreen; return h.fullScreen }

// IsFullScreen reports the remembered state.
func (h *NoopHost) IsFullScreen() bool { return h.fullScreen }

// SetWindowTitle does nothing.
func (*NoopHost) SetWindowTitle(string) {}

// Route identifies the active signed-in screen.
type Route string

// The signed-in screens.
const (
	RouteHome          Route = "home"
	RouteImageConvert  Route = "image-convert"
	RouteDataTool      Route = "data-tool"
	RoutePDFMerge      Route = "pdf-merge"
	RouteVideoCompress Route = "video-compress"
	// RouteTool is the generic screen of the tool in ActiveTool.
	RouteTool Route = "tool"
	// RouteDev is the screen of the developer tool in ActiveTool.
	RouteDev        Route = "dev-tool"
	RouteHistory    Route = "history"
	RouteLearn      Route = "learn"
	RouteAssistants Route = "assistants"
	RouteChangelog  Route = "changelog"
	RouteLicenses   Route = "licenses"
	RouteSettings   Route = "settings"
	RouteComingSoon Route = "coming-soon"
)

// AuthMode chooses between first-run account creation and sign-in.
type AuthMode string

// The forms of the sign-in screen.
const (
	AuthSignIn        AuthMode = "sign-in"
	AuthCreateAccount AuthMode = "create-account"
	AuthTwoFactor     AuthMode = "two-factor"
)

// BatchStatus tracks the five design states of the Image Convert workbench.
type BatchStatus string

// The states of a workbench.
const (
	BatchEmpty    BatchStatus = "empty"
	BatchFiles    BatchStatus = "files"
	BatchRunning  BatchStatus = "running"
	BatchFinished BatchStatus = "finished"
	BatchError    BatchStatus = "error"
)

// FileStatus tracks the state of a single file row in Image Convert.
type FileStatus string

// The states of a file row.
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

// App is the top-level controller and signal container for Toolsusy's native
// desktop UI. All signal reads/writes happen on the UI thread (or via uiCtx.Post).
type App struct {
	backend *Backend
	host    Host
	catalog []ToolEntry

	// Appearance & Shell signals
	Dark                *ui.Signal[bool]
	ThemeMode           *ui.Signal[ThemeMode]
	Language            *ui.Signal[string]
	CoreBudgetSig       *ui.Signal[float64]
	CheckUpdatesAtStart *ui.Signal[bool]
	Rail                *ui.Signal[bool]
	FullScreen          *ui.Signal[bool]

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
	AuthCode         *ui.Signal[string]
	AuthUseRecovery  *ui.Signal[bool]
	AuthError        *ui.Signal[string]
	AuthBusy         *ui.Signal[bool]

	twoFA          *twoFactorState
	updates        *updateState
	speechModels   *speechModelsState
	whisperInstall *whisperInstallState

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

	// ActiveTool is the tool of the generic or the unavailable screen.
	ActiveTool *ui.Signal[string]
	// RunningTools are the generic tools with a run in progress.
	RunningTools *ui.Signal[[]string]
	benches      map[string]*toolBench
	// dev is the state of the developer screens, and lookups their registries.
	dev     *devTools
	lookups *brlookup.Client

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

	// History filter signals
	HistoryFilter *ui.Signal[int]
	HistorySearch *ui.Signal[string]

	// Data / JSON / YAML / CSV / XML tool signals
	DataInput     *ui.Signal[string]
	DataFrom      *ui.Signal[string]
	DataTo        *ui.Signal[string]
	DataIndentIdx *ui.Signal[int]
	DataSortKeys  *ui.Signal[bool]
	DataNotice    *ui.Signal[string]
	DataSafeCSV   *ui.Signal[bool]
	dataTask      *devTask[dataKey, dataTaskResult]

	// PDF Merge workbench signals
	PDFStatus     *ui.Signal[BatchStatus]
	PDFFiles      *ui.Signal[[]QueuedPDF]
	PDFProbing    *ui.Signal[bool]
	PDFPathDraft  *ui.Signal[string]
	PDFError      *ui.Signal[string]
	PDFDropHover  *ui.Signal[bool]
	PDFOutputName *ui.Signal[string]
	PDFProgress   *ui.Signal[float64]
	PDFActiveCore *ui.Signal[int]
	PDFResult     *ui.Signal[PDFMergeOutcome]

	// Video & Audio Compress workbench signals
	VideoStatus     *ui.Signal[BatchStatus]
	VideoFiles      *ui.Signal[[]QueuedMedia]
	VideoProbing    *ui.Signal[bool]
	VideoPathDraft  *ui.Signal[string]
	VideoError      *ui.Signal[string]
	VideoDropHover  *ui.Signal[bool]
	VideoProgress   *ui.Signal[float64]
	VideoActiveCore *ui.Signal[int]
	VideoSummary    *ui.Signal[string]
	VideoDetail     *ui.Signal[string]

	// Learn, Assistants & Changelog signals
	LearnArticleIdx   *ui.Signal[int]
	AssistantsClient  *ui.Signal[int]
	AssistantsKey     *ui.Signal[string]
	AssistantsBusy    *ui.Signal[bool]
	AssistantsCLIPath *ui.Signal[string]
	AssistantsCopied  *ui.Signal[string]
	AssistantsError   *ui.Signal[string]
	ChangelogEntries  []ChangelogRelease

	TotalCores int
	MaxCores   int

	writableFormats []vipsimage.Format
	formatLabels    []string

	// Batch cancellation & UI dispatch synchronization
	mu          sync.Mutex
	nextID      int
	uiCtx       *ui.Context
	runCancel   context.CancelFunc
	pdfCancel   context.CancelFunc
	videoCancel context.CancelFunc
	pdfProbes   probeTracker
	videoProbes probeTracker
	probePDF    func(context.Context, string) (PDFFileInfo, error)
	probeMedia  func(context.Context, string) (MediaFileInfo, error)

	// session changes on every sign-in and sign-out; work started under an
	// earlier one may no longer touch the screen or the account's data.
	session           atomic.Uint64
	updateCheckedOnce atomic.Bool
	// background counts the goroutines Close waits for.
	background sync.WaitGroup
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
		u, ok, restoreErr := backend.RestoredUser(ctx)
		if restoreErr != nil {
			slog.WarnContext(ctx, "desktopui: could not restore the sign-in", "err", restoreErr)
		} else if ok {
			currentUser, signedIn = u, true
			prefs = backend.Prefs()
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
	if prefs.CoreBudget >= 1 && prefs.CoreBudget <= totalCores {
		maxCores = prefs.CoreBudget
	}

	themeMode := prefs.ThemeMode
	if themeMode == "" {
		if prefs.Dark {
			themeMode = ThemeDark
		} else {
			themeMode = ThemeLight
		}
	}

	lang := prefs.Language
	if lang == "" {
		lang = "English"
	}

	a := &App{
		backend: backend,
		host:    host,
		catalog: LoadCatalog(),

		Dark:                ui.NewSignal(prefs.Dark),
		ThemeMode:           ui.NewSignal(themeMode),
		Language:            ui.NewSignal(lang),
		CoreBudgetSig:       ui.NewSignal(float64(maxCores)),
		CheckUpdatesAtStart: ui.NewSignal(prefs.CheckUpdatesAtStart),
		Rail:                ui.NewSignal(false),
		FullScreen:          ui.NewSignal(host.IsFullScreen()),

		SignedIn:         ui.NewSignal(signedIn),
		AuthMode:         ui.NewSignal(authMode),
		UserName:         ui.NewSignal(currentUser.Name),
		UserEmail:        ui.NewSignal(currentUser.Email),
		AuthName:         ui.NewSignal(""),
		AuthEmail:        ui.NewSignal(""),
		AuthPassword:     ui.NewSignal(""),
		AuthConfirm:      ui.NewSignal(""),
		AuthRemember:     ui.NewSignal(false),
		AuthShowPassword: ui.NewSignal(false),
		AuthCode:         ui.NewSignal(""),
		AuthUseRecovery:  ui.NewSignal(false),
		AuthError:        ui.NewSignal(""),
		AuthBusy:         ui.NewSignal(false),
		twoFA:            newTwoFactorState(),
		updates:          newUpdateState(),
		speechModels:     newSpeechModelsState(),
		whisperInstall:   newWhisperInstallState(),

		ActiveRoute:      ui.NewSignal(Route("")),
		ActiveNav:        ui.NewSignal(""),
		ComingSoonTool:   ui.NewSignal(""),
		ComingSoonTitle:  ui.NewSignal(""),
		ComingSoonDetail: ui.NewSignal(""),
		SearchQuery:      ui.NewSignal(""),
		SelectedCategory: ui.NewSignal(""),
		Favorites:        ui.NewSignalFunc([]string(nil), slices.Equal),
		RecentRuns:       ui.NewSignalFunc([]RecentRun(nil), nil),
		HomeDropHover:    ui.NewSignal(false),

		ActiveTool:   ui.NewSignal(""),
		RunningTools: ui.NewSignalFunc([]string(nil), slices.Equal),

		BatchStatus:   ui.NewSignal(BatchStatus("")),
		Files:         ui.NewSignalFunc([]QueuedImage(nil), nil),
		PathDraft:     ui.NewSignal(""),
		AddError:      ui.NewSignal(""),
		DropHover:     ui.NewSignal(false),
		OutputFormat:  ui.NewSignal(""),
		Quality:       ui.NewSignal(0.0),
		ResizeModeIdx: ui.NewSignal(0),
		ResizeWidth:   ui.NewSignal(""),
		ResizeHeight:  ui.NewSignal(""),
		Upscale:       ui.NewSignal(false),
		RotateLabel:   ui.NewSignal(""),
		FlipLabel:     ui.NewSignal(""),
		KeepMetadata:  ui.NewSignal(false),
		OutputDir:     ui.NewSignal(""),
		ActiveCores:   ui.NewSignal(0),
		BatchProgress: ui.NewSignal(0.0),
		BatchSummary:  ui.NewSignal(""),
		BatchDetail:   ui.NewSignal(""),

		HistoryFilter: ui.NewSignal(0),
		HistorySearch: ui.NewSignal(""),

		DataInput:     ui.NewSignal(""),
		DataFrom:      ui.NewSignal(""),
		DataTo:        ui.NewSignal(""),
		DataIndentIdx: ui.NewSignal(0),
		DataSortKeys:  ui.NewSignal(false),
		DataNotice:    ui.NewSignal(""),
		DataSafeCSV:   ui.NewSignal(false),

		PDFStatus:     ui.NewSignal(BatchStatus("")),
		PDFFiles:      ui.NewSignalFunc([]QueuedPDF(nil), nil),
		PDFProbing:    ui.NewSignal(false),
		PDFPathDraft:  ui.NewSignal(""),
		PDFError:      ui.NewSignal(""),
		PDFDropHover:  ui.NewSignal(false),
		PDFOutputName: ui.NewSignal(""),
		PDFProgress:   ui.NewSignal(0.0),
		PDFActiveCore: ui.NewSignal(0),
		PDFResult:     ui.NewSignal(PDFMergeOutcome{}),

		VideoStatus:     ui.NewSignal(BatchStatus("")),
		VideoFiles:      ui.NewSignalFunc([]QueuedMedia(nil), nil),
		VideoProbing:    ui.NewSignal(false),
		VideoPathDraft:  ui.NewSignal(""),
		VideoError:      ui.NewSignal(""),
		VideoDropHover:  ui.NewSignal(false),
		VideoProgress:   ui.NewSignal(0.0),
		VideoActiveCore: ui.NewSignal(0),
		VideoSummary:    ui.NewSignal(""),
		VideoDetail:     ui.NewSignal(""),

		LearnArticleIdx:   ui.NewSignal(0),
		AssistantsClient:  ui.NewSignal(0),
		AssistantsKey:     ui.NewSignal(""),
		AssistantsBusy:    ui.NewSignal(false),
		AssistantsCLIPath: ui.NewSignal(""),
		AssistantsCopied:  ui.NewSignal(""),
		AssistantsError:   ui.NewSignal(""),
		ChangelogEntries:  LoadChangelog(),

		TotalCores:      totalCores,
		MaxCores:        maxCores,
		writableFormats: writable,
		formatLabels:    formatLabels,
		lookups:         brlookup.New(nil),
	}

	a.resetAccountState(defaultFormat)
	if cliPath, ok := DetectMCPBinary(); ok {
		a.AssistantsCLIPath.Set(cliPath)
	}
	if signedIn {
		a.loadTwoFactorState()
	}

	return a, nil
}

// resetAccountState puts everything an account typed, added or produced back to
// its start, then loads the signed-in account's own preferences.
func (a *App) resetAccountState(format string) {
	prefs := a.backend.Prefs()

	a.AuthName.Set("")
	a.AuthEmail.Set("")
	a.AuthPassword.Set("")
	a.AuthConfirm.Set("")
	a.AuthRemember.Set(true)
	a.AuthShowPassword.Set(false)
	a.AuthCode.Set("")
	a.AuthUseRecovery.Set(false)
	a.AuthError.Set("")
	a.resetTwoFactorState()
	a.speechModels.reset()
	a.whisperInstall.reset()
	a.updates.reset()

	a.ActiveRoute.Set(RouteHome)
	a.ActiveNav.Set("home")
	a.ComingSoonTool.Set("")
	a.ComingSoonTitle.Set("")
	a.ComingSoonDetail.Set("")
	a.SearchQuery.Set("")
	a.SelectedCategory.Set("")
	a.HomeDropHover.Set(false)

	a.ActiveTool.Set("")
	a.RunningTools.Set(nil)
	// New state rather than emptied signals: nothing an account typed, a
	// password included, can survive into the next one.
	a.mu.Lock()
	a.benches = map[string]*toolBench{}
	a.mu.Unlock()

	if a.dev != nil {
		a.dev.cancel()
	}

	a.dev = newDevTools()

	a.BatchStatus.Set(BatchEmpty)
	a.Files.Set(nil)
	a.PathDraft.Set("")
	a.AddError.Set("")
	a.DropHover.Set(false)
	a.OutputFormat.Set(format)
	a.Quality.Set(82)
	a.ResizeModeIdx.Set(0)
	a.ResizeWidth.Set("1920")
	a.ResizeHeight.Set("1080")
	a.Upscale.Set(false)
	a.RotateLabel.Set("None")
	a.FlipLabel.Set("None")
	a.KeepMetadata.Set(false)
	a.ActiveCores.Set(0)
	a.BatchProgress.Set(0)
	a.BatchSummary.Set("")
	a.BatchDetail.Set("")

	a.HistoryFilter.Set(0)
	a.HistorySearch.Set("")

	a.DataInput.Set(DefaultSampleJSON)
	a.DataFrom.Set(string(DataJSON))
	a.DataTo.Set(string(DataJSON))
	a.DataIndentIdx.Set(int(Indent2Spaces))
	a.DataSortKeys.Set(false)
	a.DataSafeCSV.Set(false)
	a.dataTask = newDevTask[dataKey, dataTaskResult]()
	a.DataNotice.Set("")

	a.cancelPDFProbes()
	a.PDFStatus.Set(BatchEmpty)
	a.PDFFiles.Set(nil)
	a.PDFProbing.Set(false)
	a.PDFPathDraft.Set("")
	a.PDFError.Set("")
	a.PDFDropHover.Set(false)
	a.PDFOutputName.Set("merged")
	a.PDFProgress.Set(0)
	a.PDFActiveCore.Set(0)
	a.PDFResult.Set(PDFMergeOutcome{})

	a.cancelVideoProbes()
	a.VideoStatus.Set(BatchEmpty)
	a.VideoFiles.Set(nil)
	a.VideoProbing.Set(false)
	a.VideoPathDraft.Set("")
	a.VideoError.Set("")
	a.VideoDropHover.Set(false)
	a.VideoProgress.Set(0)
	a.VideoActiveCore.Set(0)
	a.VideoSummary.Set("")
	a.VideoDetail.Set("")

	a.LearnArticleIdx.Set(0)
	a.AssistantsClient.Set(0)
	a.AssistantsKey.Set("")
	a.AssistantsBusy.Set(false)
	a.AssistantsCopied.Set("")
	a.AssistantsError.Set("")

	a.Favorites.Set(prefs.Favorites)
	a.RecentRuns.Set(a.backend.RecentRuns())
	a.OutputDir.Set(prefs.OutputDir)
	a.ThemeMode.Set(prefs.ThemeMode)
	a.Dark.Set(prefs.Dark)
	a.Language.Set(prefs.Language)
}

// endSession stops the account's running work and forgets what it left on the
// screen. Callbacks of that work are dropped from here on.
func (a *App) endSession() {
	a.CancelBatch()
	a.CancelPDFMerge()
	a.CancelVideoCompress()
	a.cancelPDFProbes()
	a.cancelVideoProbes()
	a.cancelTools()
	a.dev.cancel()
	a.speechModels.cancelActive()
	a.whisperInstall.cancelActive()
	a.updates.cancelActive()
	a.session.Add(1)
}

// sessionPost returns a function that runs fn on the UI thread only while the
// account that asked for it is still the signed-in one.
func (a *App) sessionPost() func(fn func()) {
	c, session := a.currentUIContext(), a.session.Load()

	return func(fn func()) {
		a.post(c, func() {
			if a.session.Load() == session {
				fn()
			}
		})
	}
}

// run starts fn on a goroutine that Close waits for.
func (a *App) run(fn func()) { a.background.Go(fn) }

// Close cancels running work and waits for every goroutine the App started.
// Call it before closing the Backend.
func (a *App) Close(ctx context.Context) error {
	a.endSession()

	done := make(chan struct{})

	go func() {
		a.background.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("desktopui: waiting for running work: %w", ctx.Err())
	}
}

// SetOutputDir changes where the signed-in account's results are written.
func (a *App) SetOutputDir(dir string) {
	if err := a.backend.SetOutputDir(dir); err != nil {
		a.AddError.Set(a.t("common.save_output_dir_failed", err.Error()))
		return
	}

	a.OutputDir.Set(dir)
}

// Version returns the version footer string.
func (a *App) Version() string { return a.backend.Version() }

// SetThemeDark switches between Cobalt + Route Dark and Light themes.
func (a *App) SetThemeDark(dark bool) {
	if dark {
		a.SetThemeMode(ThemeDark)
	} else {
		a.SetThemeMode(ThemeLight)
	}
}

// SetThemeMode switches between Light, Dark, and System appearance modes.
func (a *App) SetThemeMode(mode ThemeMode) {
	a.ThemeMode.Set(mode)
	switch mode {
	case ThemeLight:
		a.Dark.Set(false)
	case ThemeDark:
		a.Dark.Set(true)
	case ThemeSystem:
	}
	_ = a.backend.SetThemeMode(mode)
}

// SetLanguage updates and persists the preferred UI language.
func (a *App) SetLanguage(lang string) {
	a.Language.Set(lang)
	_ = a.backend.SetLanguage(lang)
}

// SetCoreBudget updates and persists the CPU core count for parallel batches.
func (a *App) SetCoreBudget(n int) {
	n = min(max(n, 1), a.TotalCores)
	a.MaxCores = n
	a.CoreBudgetSig.Set(float64(n))
	_ = a.backend.SetCoreBudget(n)
}

// SetCheckUpdatesAtStart updates and persists the startup update check toggle.
func (a *App) SetCheckUpdatesAtStart(on bool) {
	a.CheckUpdatesAtStart.Set(on)
	_ = a.backend.SetCheckUpdatesAtStart(on)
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

// SubmitAuth runs CreateAccount or SignIn against the real SQLite database, off
// the UI thread: password hashing is slow on purpose.
func (a *App) SubmitAuth() {
	if a.AuthBusy.Peek() {
		return
	}

	a.AuthError.Set("")
	a.AuthBusy.Set(true)

	create := a.AuthMode.Peek() == AuthCreateAccount
	name, email := a.AuthName.Peek(), a.AuthEmail.Peek()
	password, confirm := a.AuthPassword.Peek(), a.AuthConfirm.Peek()
	remember := a.AuthRemember.Peek()
	post := a.sessionPost()

	a.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		var (
			user models.User
			err  error
		)

		if create {
			user, err = a.backend.CreateAccount(ctx, name, email, password, confirm)
			if err == nil && !remember {
				err = a.backend.ForgetSignIn(ctx)
			}
		} else {
			user, err = a.backend.SignIn(ctx, email, password, remember)
		}

		post(func() {
			a.AuthBusy.Set(false)

			if err != nil {
				if errors.Is(err, ErrTwoFactorRequired) {
					a.AuthPassword.Set("")
					a.AuthCode.Set("")
					a.AuthUseRecovery.Set(false)
					a.AuthError.Set("")
					a.AuthMode.Set(AuthTwoFactor)
					return
				}

				a.AuthError.Set(a.authMessage(err))
				return
			}

			a.endSession()
			a.resetAccountState(a.defaultFormat())
			a.UserName.Set(user.Name)
			a.UserEmail.Set(user.Email)
			a.SignedIn.Set(true)
			a.loadTwoFactorState()
		})
	})
}

// authMessage is what the sign-in screens say about a refused attempt.
func (a *App) authMessage(err error) string {
	switch {
	case errors.Is(err, ErrBadCredentials):
		return a.t("auth.err_bad_credentials")
	case errors.Is(err, ErrAccountExists):
		return a.t("auth.err_account_exists")
	case errors.Is(err, ErrTwoFactorCode):
		return a.t("twofa.err_code")
	case errors.Is(err, ErrTwoFactorThrottled):
		return a.t("twofa.err_throttled")
	case errors.Is(err, ErrTwoFactorExpired):
		return a.t("twofa.err_expired")
	}

	if throttled, ok := errors.AsType[*ThrottledError](err); ok {
		seconds := int(throttled.RetryAfter.Round(time.Second).Seconds())
		return a.t("auth.err_throttled", max(1, seconds))
	}

	return err.Error()
}

func (a *App) defaultFormat() string {
	if len(a.formatLabels) > 0 {
		return a.formatLabels[0]
	}

	return "JPEG"
}

// SignOut returns to the Sign In screen, stops the account's work, clears what
// it left and revokes the remembered sign-in.
func (a *App) SignOut() {
	a.endSession()
	err := a.backend.SignOut()
	a.resetAccountState(a.defaultFormat())
	a.UserName.Set("")
	a.UserEmail.Set("")
	a.AuthBusy.Set(false)
	a.SignedIn.Set(false)
	a.AuthMode.Set(AuthSignIn)

	if err != nil {
		a.AuthError.Set(a.t("auth.err_sign_out_cleanup", err.Error()))
	}
}

// OpenHome navigates to the Home tool index, optionally filtering by category.
func (a *App) OpenHome(categoryGroup, navKey string) {
	a.ActiveRoute.Set(RouteHome)
	if navKey == "" {
		navKey = "home"
	}
	a.ActiveNav.Set(navKey)
	a.SelectedCategory.Set(categoryGroup)
	a.dev.drop.Set(homeDrop{})
	a.dev.notice.Set(devNotice{})
}

// OpenTool opens a catalog tool by slug: its own screen, the generic one for a
// tool the pipeline runs, or the developer screen of a tool that needs no
// pipeline.
func (a *App) OpenTool(slug string) {
	a.dev.notice.Set(devNotice{})

	switch slug {
	case "image-convert":
		a.ActiveRoute.Set(RouteImageConvert)
		a.ActiveNav.Set("images")
		return
	case "pdf-merge":
		a.ActiveRoute.Set(RoutePDFMerge)
		a.ActiveNav.Set("pdf")
		return
	case "video-compress":
		a.ActiveRoute.Set(RouteVideoCompress)
		a.ActiveNav.Set("media")
		return
	case "json-format":
		a.DataFrom.Set(string(DataJSON))
		a.DataTo.Set(string(DataJSON))
		a.ActiveRoute.Set(RouteDataTool)
		a.ActiveNav.Set("dev")
		return
	case "data-convert":
		a.DataFrom.Set(string(DataJSON))
		a.DataTo.Set(string(DataYAML))
		a.ActiveRoute.Set(RouteDataTool)
		a.ActiveNav.Set("dev")
		return
	}

	entry, ok := a.FindTool(slug)
	if !ok {
		a.OpenComingSoon(slug, a.t("shell.tool_fallback_title"), a.t("shell.tool_fallback_detail"), "home")
		return
	}

	a.ActiveTool.Set(entry.Name)
	a.ActiveNav.Set(navKeyForGroup(entry.Group, entry.Name))

	switch {
	case a.bench(entry.Name) != nil:
		if entry.Name == tools.NameTranscribe {
			a.RefreshSpeechModels()
		}
		a.ActiveRoute.Set(RouteTool)
	case devScreens[entry.Name] != nil:
		a.ActiveRoute.Set(RouteDev)
	default:
		a.OpenComingSoon(slug, a.t("shell.tool_fallback_title"), a.t("shell.tool_fallback_detail"), "home")
	}
}

// OpenHistory opens the Queue & history screen.
func (a *App) OpenHistory() {
	a.ActiveRoute.Set(RouteHistory)
	a.ActiveNav.Set("history")
}

// OpenLearn opens the offline Learn guides screen.
func (a *App) OpenLearn() {
	a.ActiveRoute.Set(RouteLearn)
	a.ActiveNav.Set("learn")
}

// OpenAssistants opens the Assistants (MCP) setup screen.
func (a *App) OpenAssistants() {
	a.ActiveRoute.Set(RouteAssistants)
	a.ActiveNav.Set("assistants")
}

// OpenChangelog opens the Changelog screen.
func (a *App) OpenChangelog() {
	a.ActiveRoute.Set(RouteChangelog)
	a.ActiveNav.Set("changelog")
}

// OpenLicenses opens the Open-Source Licenses & Credits screen.
func (a *App) OpenLicenses() {
	a.ActiveRoute.Set(RouteLicenses)
	a.ActiveNav.Set("licenses")
}

// OpenSettings opens the Settings screen.
func (a *App) OpenSettings() {
	a.ActiveRoute.Set(RouteSettings)
	a.ActiveNav.Set("settings")
	a.loadTwoFactorState()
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
	for i := range a.catalog {
		t := a.catalog[i]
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
	post := a.sessionPost()
	go func() {
		paths, err := a.host.PickImages()
		if err != nil {
			post(func() { a.AddError.Set(a.t("image.picker_failed", err.Error())) })
			return
		}
		if len(paths) == 0 {
			return
		}
		post(func() { a.AddImagePaths(paths) })
	}()
}

// PickOutputDirAsync opens the native directory picker off the main thread.
func (a *App) PickOutputDirAsync() {
	initial := a.OutputDir.Peek()
	post := a.sessionPost()
	go func() {
		dir, err := a.host.PickDirectory(initial)
		if err != nil || strings.TrimSpace(dir) == "" {
			return
		}
		post(func() {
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
	for i := range current {
		item := current[i]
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

// BuildImageConvertOptions translates the UI option signals into Toolsusy's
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

	resizeModes := []string{
		"",
		string(vipsimage.ResizeFit),
		string(vipsimage.ResizeFill),
		string(vipsimage.ResizeExact),
	}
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
				return tools.ImageConvertOptions{}, errors.New(a.t("image.err_width_positive"))
			}
			width = v
		}
		if hStr != "" {
			v, err := strconv.Atoi(hStr)
			if err != nil || v < 0 {
				return tools.ImageConvertOptions{}, errors.New(a.t("image.err_height_positive"))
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

	if !a.backend.Images().Available() {
		a.AddError.Set(a.t("image.engine_missing_reason"))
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
	a.mu.Unlock()
	post := a.sessionPost()

	startedAt := time.Now()
	targetLabel := vipsimage.Format(opts.To).Label()

	a.run(func() {
		defer cancel()

		outcomes := ConvertBatch(runCtx, a.backend.Images(), toRun, opts, outputDir, a.MaxCores, func(ev BatchEvent) {
			post(func() {
				cur := slices.Clone(a.Files.Peek())
				fileIdx := indices[ev.Index]
				if fileIdx >= 0 && fileIdx < len(cur) {
					if ev.Started {
						cur[fileIdx].Status = FileRunning
					} else if ev.Outcome != nil {
						if ev.Outcome.Err != nil {
							cur[fileIdx].Status = FileFailed
							if errors.Is(ev.Outcome.Err, context.Canceled) {
								cur[fileIdx].ErrorText = a.t("common.cancelled")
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
		post(func() {
			a.mu.Lock()
			a.runCancel = nil
			a.mu.Unlock()

			a.ActiveCores.Set(0)
			cur := a.Files.Peek()

			var okCount, failCount int
			var totalIn, totalOut int64
			for i := range cur {
				f := cur[i]
				switch f.Status {
				case FileDone:
					okCount++
					totalIn += f.Info.SizeBytes
					totalOut += f.BytesOut
				case FileFailed:
					failCount++
				case FileReady, FileWaiting, FileRunning:
				}
			}

			switch {
			case failCount > 0 || cancelled:
				a.BatchStatus.Set(BatchError)
				if cancelled {
					a.BatchSummary.Set(a.t("image.summary_cancelled", okCount, len(cur)))
				} else {
					a.BatchSummary.Set(a.t("image.summary_partial", okCount, len(cur)))
				}
				a.BatchDetail.Set(a.t("common.failed_rows_detail", failCount))
			default:
				a.BatchStatus.Set(BatchFinished)
				savedPct := 0
				if totalIn > 0 && totalOut < totalIn {
					savedPct = int((totalIn - totalOut) * 100 / totalIn)
				}
				if okCount == 1 {
					a.BatchSummary.Set(a.t("image.summary_done_one"))
				} else {
					a.BatchSummary.Set(a.t("image.summary_done_many", okCount))
				}
				a.BatchDetail.Set(a.t("common.size_summary",
					FormatBytes(totalIn), FormatBytes(totalOut), savedPct, elapsed.Seconds()))
			}

			// Record a recent run entry for Home & History.
			runName := a.t("image.many_images", len(outcomes))
			if len(outcomes) == 1 && len(toRun) == 1 {
				runName = toRun[0].Name
			}
			runs, err := a.backend.RecordRun(RecentRun{
				ID:        fmt.Sprintf("run-%d", time.Now().UnixNano()),
				Name:      runName,
				Tool:      a.t("image.history_tool", targetLabel),
				ToolName:  "image-convert",
				RouteSrc:  firstImageTag(toRun),
				RouteDst:  strings.ToUpper(targetLabel),
				Detail:    a.BatchDetail.Peek(),
				OutputDir: outputDir,
				Success:   failCount == 0 && !cancelled,
				At:        time.Now(),
			})
			if err == nil {
				a.RecentRuns.Set(runs)
			}
		})
	})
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
