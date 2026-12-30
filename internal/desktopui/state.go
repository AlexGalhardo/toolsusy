package desktopui

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/app/models"
	brlookup "github.com/AlexGalhardo/toolsusy/internal/devtools/lookup"
	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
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
	PrintFile(path string) error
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

// PrintFile does nothing.
func (*NoopHost) PrintFile(string) error { return nil }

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
	RouteHome         Route = "home"
	RouteImageConvert Route = "image-convert"
	RouteDataTool     Route = "data-tool"
	RoutePDFMerge     Route = "pdf-merge"
	// RouteTool is the generic screen of the tool in ActiveTool.
	RouteTool Route = "tool"
	// RouteDev is the screen of the developer tool in ActiveTool.
	RouteDev        Route = "dev-tool"
	RouteAPIClient  Route = "api-client"
	RouteHistory    Route = "history"
	RouteLearn      Route = "learn"
	RouteAssistants Route = "assistants"
	RouteChangelog  Route = "changelog"
	RouteLicenses   Route = "licenses"
	RouteReportBug  Route = "report-bug"
	RouteSettings   Route = "settings"
)

type navEntry struct {
	route    Route
	nav      string
	tool     string
	category string
}

// AuthMode chooses between first-run account creation and sign-in.
type AuthMode string

// The forms of the sign-in screen.
const (
	AuthSignIn        AuthMode = "sign-in"
	AuthCreateAccount AuthMode = "create-account"
	AuthTwoFactor     AuthMode = "two-factor"
)

// BatchStatus tracks the five design states of a workbench.
type BatchStatus string

// The states of a workbench.
const (
	BatchEmpty    BatchStatus = "empty"
	BatchFiles    BatchStatus = "files"
	BatchRunning  BatchStatus = "running"
	BatchFinished BatchStatus = "finished"
	BatchError    BatchStatus = "error"
)

// FileStatus tracks the state of a single file row in a workbench.
type FileStatus string

// The states of a file row.
const (
	FileReady   FileStatus = "ready"
	FileWaiting FileStatus = "waiting"
	FileRunning FileStatus = "running"
	FileDone    FileStatus = "done"
	FileFailed  FileStatus = "failed"
)

// App is the top-level controller and signal container for Toolsusy's native
// desktop UI. All signal reads/writes happen on the UI thread (or via uiCtx.Post).
type App struct {
	backend *Backend
	host    Host
	catalog []ToolEntry

	// Appearance & Shell signals
	Dark                *ui.Signal[bool]
	ThemeMode           *ui.Signal[ThemeMode]
	ZoomPct             *ui.Signal[int]
	Language            *ui.Signal[string]
	CoreBudgetSig       *ui.Signal[float64]
	CheckUpdatesAtStart *ui.Signal[bool]
	ErrorReports        *ui.Signal[bool]
	Rail                *ui.Signal[bool]
	FullScreen          *ui.Signal[bool]
	OutputDir           *ui.Signal[string]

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

	twoFA         *twoFactorState
	updates       *updateState
	engineInstall *engineInstallState
	errReport     *errorReportState
	reporter      *errorreport.Reporter

	// Navigation & Home signals
	ActiveRoute      *ui.Signal[Route]
	ActiveNav        *ui.Signal[string]
	CanGoBack        *ui.Signal[bool]
	SearchQuery      *ui.Signal[string]
	SelectedCategory *ui.Signal[string]
	Favorites        *ui.Signal[[]string]
	RecentRuns       *ui.Signal[[]RecentRun]
	HomeDropHover    *ui.Signal[bool]

	navHistory []navEntry
	previews   *previewCache

	// ActiveTool is the tool of the generic or developer screen.
	ActiveTool *ui.Signal[string]
	// RunningTools are the generic tools with a run in progress.
	RunningTools *ui.Signal[[]string]
	benches      map[string]*toolBench
	// dev is the state of the developer screens, and lookups their registries.
	dev     *devTools
	lookups *brlookup.Client

	// Per-domain workbench sub-states
	*imageState
	*dataState
	*pdfState
	*apiClientState

	// History filter signals
	HistoryFilter      *ui.Signal[int]
	HistoryActorFilter *ui.Signal[int]
	HistorySearch      *ui.Signal[string]
	HistoryNotice      *ui.Signal[string]

	// Learn, Assistants & Changelog signals
	LearnArticleIdx   *ui.Signal[int]
	AssistantsClient  *ui.Signal[int]
	AssistantsKey     *ui.Signal[string]
	AssistantsBusy    *ui.Signal[bool]
	AssistantsCLIPath *ui.Signal[string]
	AssistantsCopied  *ui.Signal[string]
	AssistantsError   *ui.Signal[string]
	AssistantsScopes  map[string]*ui.Signal[bool]
	ChangelogEntries  []ChangelogRelease

	TotalCores int
	MaxCores   int

	writableFormats []vipsimage.Format
	formatLabels    []string

	// UI dispatch & shared row ID synchronization
	mu     sync.Mutex
	nextID int
	uiCtx  *ui.Context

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
		ZoomPct:             ui.NewSignal(NormalizeZoomPct(prefs.ZoomPct)),
		Language:            ui.NewSignal(lang),
		CoreBudgetSig:       ui.NewSignal(float64(maxCores)),
		CheckUpdatesAtStart: ui.NewSignal(prefs.CheckUpdatesAtStart),
		ErrorReports:        ui.NewSignal(prefs.ErrorReports),
		Rail:                ui.NewSignal(false),
		FullScreen:          ui.NewSignal(host.IsFullScreen()),
		OutputDir:           ui.NewSignal(""),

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
		engineInstall:    newEngineInstallState(),
		errReport:        newErrorReportState(),
		reporter:         backend.Reporter(),

		ActiveRoute:      ui.NewSignal(Route("")),
		ActiveNav:        ui.NewSignal(""),
		CanGoBack:        ui.NewSignal(false),
		SearchQuery:      ui.NewSignal(""),
		SelectedCategory: ui.NewSignal(""),
		Favorites:        ui.NewSignalFunc([]string(nil), slices.Equal),
		RecentRuns:       ui.NewSignalFunc([]RecentRun(nil), nil),
		HomeDropHover:    ui.NewSignal(false),
		previews:         newPreviewCache(),

		ActiveTool:   ui.NewSignal(""),
		RunningTools: ui.NewSignalFunc([]string(nil), slices.Equal),

		imageState:     newImageState(),
		dataState:      newDataState(),
		pdfState:       newPDFState(),
		apiClientState: newAPIClientState(),

		HistoryFilter:      ui.NewSignal(0),
		HistoryActorFilter: ui.NewSignal(0),
		HistorySearch:      ui.NewSignal(""),
		HistoryNotice:      ui.NewSignal(""),

		LearnArticleIdx:   ui.NewSignal(0),
		AssistantsClient:  ui.NewSignal(0),
		AssistantsKey:     ui.NewSignal(""),
		AssistantsBusy:    ui.NewSignal(false),
		AssistantsCLIPath: ui.NewSignal(""),
		AssistantsCopied:  ui.NewSignal(""),
		AssistantsError:   ui.NewSignal(""),
		AssistantsScopes:  newAssistantsScopes(),
		ChangelogEntries:  LoadChangelog(),

		TotalCores:      totalCores,
		MaxCores:        maxCores,
		writableFormats: writable,
		formatLabels:    formatLabels,
		lookups:         brlookup.New(nil),
	}

	a.resetAccountState(defaultFormat)
	a.RefreshErrorReports()
	if cliPath, ok := DetectMCPBinary(); ok {
		a.AssistantsCLIPath.Set(cliPath)
	}
	if signedIn {
		a.loadTwoFactorState()
		a.loadAPIClientStore()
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
	a.engineInstall.reset()
	a.updates.reset()
	a.errReport.reset()

	a.ActiveRoute.Set(RouteHome)
	a.ActiveNav.Set("home")
	a.navHistory = nil
	a.CanGoBack.Set(false)
	a.previews.reset()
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

	a.imageState.reset(format)
	a.HistoryFilter.Set(0)
	a.HistoryActorFilter.Set(0)
	a.HistorySearch.Set("")
	a.HistoryNotice.Set("")
	a.dataState.reset()
	a.pdfState.reset()
	a.apiClientState.reset()

	a.LearnArticleIdx.Set(0)
	a.AssistantsClient.Set(0)
	a.AssistantsKey.Set("")
	a.AssistantsBusy.Set(false)
	a.AssistantsCopied.Set("")
	a.AssistantsError.Set("")
	for _, fam := range MCPAbilityFamilies {
		if sig := a.AssistantsScopes[fam.ID]; sig != nil {
			sig.Set(fam.DefaultOn)
		}
	}

	a.Favorites.Set(prefs.Favorites)
	a.RecentRuns.Set(a.backend.RecentRuns())
	a.OutputDir.Set(prefs.OutputDir)
	a.ThemeMode.Set(prefs.ThemeMode)
	a.Dark.Set(prefs.Dark)
	a.ZoomPct.Set(NormalizeZoomPct(prefs.ZoomPct))
	a.Language.Set(prefs.Language)
	a.ErrorReports.Set(prefs.ErrorReports)
	a.RefreshErrorReports()
}

// endSession stops the account's running work and forgets what it left on the
// screen. Callbacks of that work are dropped from here on.
func (a *App) endSession() {
	a.imageState.cancelActive()
	a.pdfState.cancelActive()
	a.cancelTools()
	a.dev.cancel()
	a.engineInstall.cancelActive()
	a.updates.cancelActive()
	a.errReport.cancelActive()
	a.apiClientState.cancelActive()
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

// ClearHistory clears persisted recent runs and updates the History signal.
func (a *App) ClearHistory() {
	_ = a.backend.ClearRecentRuns()
	a.RecentRuns.Set(nil)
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

// SetZoomPct updates and persists the interface zoom percentage (80, 100, or 120).
func (a *App) SetZoomPct(pct int) {
	pct = NormalizeZoomPct(pct)
	a.ZoomPct.Set(pct)
	_ = a.backend.SetZoomPct(pct)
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
			a.loadAPIClientStore()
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

func (a *App) pushHistory() {
	cur := navEntry{
		route:    a.ActiveRoute.Peek(),
		nav:      a.ActiveNav.Peek(),
		tool:     a.ActiveTool.Peek(),
		category: a.SelectedCategory.Peek(),
	}
	if cur.route == "" {
		return
	}
	if n := len(a.navHistory); n > 0 && a.navHistory[n-1] == cur {
		return
	}
	if len(a.navHistory) >= 50 {
		a.navHistory = a.navHistory[1:]
	}
	a.navHistory = append(a.navHistory, cur)
	a.CanGoBack.Set(true)
}

// GoBack returns to the previously visited page.
func (a *App) GoBack() {
	if len(a.navHistory) == 0 {
		return
	}
	last := a.navHistory[len(a.navHistory)-1]
	a.navHistory = a.navHistory[:len(a.navHistory)-1]
	a.CanGoBack.Set(len(a.navHistory) > 0)

	a.SelectedCategory.Set(last.category)
	a.ActiveTool.Set(last.tool)
	a.ActiveNav.Set(last.nav)
	a.ActiveRoute.Set(last.route)
}

// OpenHome navigates to the Home tool index, optionally filtering by category.
func (a *App) OpenHome(categoryGroup, navKey string) {
	if navKey == "" {
		navKey = "home"
	}
	if a.ActiveRoute.Peek() != RouteHome || a.SelectedCategory.Peek() != categoryGroup || a.ActiveNav.Peek() != navKey {
		a.pushHistory()
	}
	a.ActiveRoute.Set(RouteHome)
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
		if a.ActiveRoute.Peek() != RouteImageConvert {
			a.pushHistory()
		}
		a.ActiveRoute.Set(RouteImageConvert)
		a.ActiveNav.Set("images")
		return
	case "pdf-merge":
		if a.ActiveRoute.Peek() != RoutePDFMerge {
			a.pushHistory()
		}
		a.ActiveRoute.Set(RoutePDFMerge)
		a.ActiveNav.Set("pdf")
		return
	case "json-format":
		a.pushHistory()
		a.DataFrom.Set(string(DataJSON))
		a.DataTo.Set(string(DataJSON))
		a.ActiveRoute.Set(RouteDataTool)
		a.ActiveNav.Set("dev")
		return
	case "data-convert":
		a.pushHistory()
		a.DataFrom.Set(string(DataJSON))
		a.DataTo.Set(string(DataYAML))
		a.ActiveRoute.Set(RouteDataTool)
		a.ActiveNav.Set("dev")
		return
	case "api-client":
		a.OpenAPIClient()
		return
	}

	entry, ok := a.FindTool(slug)
	if !ok {
		a.OpenHome("", "home")
		return
	}

	a.pushHistory()
	a.ActiveTool.Set(entry.Name)
	a.ActiveNav.Set(navKeyForGroup(entry.Group, entry.Name))

	switch {
	case a.bench(entry.Name) != nil:
		a.ActiveRoute.Set(RouteTool)
	case devScreens[entry.Name] != nil:
		a.ActiveRoute.Set(RouteDev)
	default:
		a.OpenHome("", "home")
	}
}

// OpenAPIClient opens the native API Client workbench screen.
func (a *App) OpenAPIClient() {
	if a.ActiveRoute.Peek() != RouteAPIClient {
		a.pushHistory()
	}
	a.ActiveRoute.Set(RouteAPIClient)
	a.ActiveNav.Set("api-client")
}

// OpenSafeURL opens raw in the OS browser only when it passes IsSafeHTTPURL.
func (a *App) OpenSafeURL(raw string) bool {
	if !IsSafeHTTPURL(raw) {
		return false
	}
	trimmed := strings.TrimSpace(raw)
	go func() { _ = a.host.OpenURL(trimmed) }()
	return true
}

// OpenHistory opens the Queue & history screen.
func (a *App) OpenHistory() {
	if a.ActiveRoute.Peek() != RouteHistory {
		a.pushHistory()
	}
	a.ActiveRoute.Set(RouteHistory)
	a.ActiveNav.Set("history")
	a.HistoryNotice.Set("")
}

// OpenLearn opens the offline Learn guides screen.
func (a *App) OpenLearn() {
	if a.ActiveRoute.Peek() != RouteLearn {
		a.pushHistory()
	}
	a.ActiveRoute.Set(RouteLearn)
	a.ActiveNav.Set("learn")
}

// OpenAssistants opens the Assistants (MCP) setup screen.
func (a *App) OpenAssistants() {
	if a.ActiveRoute.Peek() != RouteAssistants {
		a.pushHistory()
	}
	a.ActiveRoute.Set(RouteAssistants)
	a.ActiveNav.Set("assistants")
}

// OpenChangelog opens the Changelog screen.
func (a *App) OpenChangelog() {
	if a.ActiveRoute.Peek() != RouteChangelog {
		a.pushHistory()
	}
	a.ActiveRoute.Set(RouteChangelog)
	a.ActiveNav.Set("changelog")
}

// OpenLicenses opens the Open-Source Licenses & Credits screen.
func (a *App) OpenLicenses() {
	if a.ActiveRoute.Peek() != RouteLicenses {
		a.pushHistory()
	}
	a.ActiveRoute.Set(RouteLicenses)
	a.ActiveNav.Set("licenses")
}

// OpenReportBug opens the dedicated Report Bug & Error Logs screen.
func (a *App) OpenReportBug() {
	if a.ActiveRoute.Peek() != RouteReportBug {
		a.pushHistory()
	}
	a.ActiveRoute.Set(RouteReportBug)
	a.ActiveNav.Set("report-bug")
	a.RefreshErrorReports()
}

// OpenSettings opens the Settings screen.
func (a *App) OpenSettings() {
	if a.ActiveRoute.Peek() != RouteSettings {
		a.pushHistory()
	}
	a.ActiveRoute.Set(RouteSettings)
	a.ActiveNav.Set("settings")
	a.loadTwoFactorState()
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

func navKeyForGroup(group, _ string) string {
	switch group {
	case "Images":
		return "images"
	case "PDF tools":
		return "pdf"
	case "Archives and data":
		return "archives"
	default:
		return "dev"
	}
}
