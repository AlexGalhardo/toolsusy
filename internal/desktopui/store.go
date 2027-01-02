package desktopui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	vukem "github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/auth/hash"
	"github.com/AlexGalhardo/vukem/errs"
	"github.com/AlexGalhardo/vukem/orm"
	"github.com/AlexGalhardo/vukem/ratelimit"
	"github.com/AlexGalhardo/vukem/z"

	"github.com/AlexGalhardo/toolsusy/app/accounts"
	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/app/requests"
	"github.com/AlexGalhardo/toolsusy/app/services"
	"github.com/AlexGalhardo/toolsusy/bootstrap"
	"github.com/AlexGalhardo/toolsusy/internal/desktop"
	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
	"github.com/AlexGalhardo/toolsusy/internal/files"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

const defaultVersion = "v0.14.1"

// BackendOptions configures OpenBackend.
type BackendOptions struct {
	// DataDir is the local mode directory (SQLite DB, keys, desktop prefs).
	// When empty, bootstrap.DataDir() is used.
	DataDir string
	// Version is the build version string shown in the sidebar footer.
	Version string
	// FastHash swaps Argon2id for hash.Fake() in unit tests when true.
	FastHash bool
	// Tools stands in for pipeline tools by name, for a test on a machine
	// without their engines.
	Tools func(*files.Store) []jobs.Tool
	// Secrets keeps the remembered sign-in. Without one nothing is remembered.
	Secrets SecretStore
	// SecretTimeout bounds one call to Secrets; zero means five seconds.
	SecretTimeout time.Duration
	// Now is the clock of the remember tokens; time.Now when nil.
	Now func() time.Time
	// UpdateEndpoint overrides the GitHub Releases API URL in tests.
	UpdateEndpoint string
	// UpdateHTTP overrides the HTTP client for update checks in tests.
	UpdateHTTP *http.Client
	// DisableAutoUpdateCheck skips the startup network check (also skipped when FastHash is true).
	DisableAutoUpdateCheck bool
	// Reporter is an optional errorreport.Reporter injected by the host entry
	// point or test. When nil in non-test runs (FastHash == false and
	// DisableErrorReports == false), OpenBackend lazily constructs one in DataDir.
	Reporter *errorreport.Reporter
	// DisableErrorReports disables lazy Reporter creation in OpenBackend.
	DisableErrorReports bool
	// ActorKind and ActorLabel override the default history actor attribution
	// (defaults to "human" / "Desktop", or "rpa" / "RPA" in RPA builds).
	ActorKind  string
	ActorLabel string
}

// Backend owns Toolsusy's real local SQLite database, vukem auth/accounts
// layer, local preferences, and conversion engines.
type Backend struct {
	app      *vukem.App
	accounts *accounts.Accounts
	dataDir  string
	version  string
	work     *pipeline

	claim   *desktop.Claim
	onFocus atomic.Pointer[func()]

	secrets            SecretStore
	remembers          *auth.RememberStore
	now                func() time.Time
	loginClient        ratelimit.Limiter
	loginAccount       ratelimit.Limiter
	updateEndpoint     string
	updateHTTP         *http.Client
	disableUpdateCheck bool
	reporter           *errorreport.Reporter
	actorKind          string
	actorLabel         string

	mu    sync.RWMutex
	prefs Prefs
	users map[string]userPrefs
	// user is the signed-in account, 0 for none.
	user int64
	// pending2FA holds a password-verified sign-in waiting for a second factor.
	pending2FA *pendingTwoFactor
}

// OpenBackend boots Toolsusy in local SQLite mode (no web pages, no webview),
// runs database migrations, initializes accounts, loads preferences, and probes
// available image conversion engines.
//
// It holds the data directory's instance lock until Close, and returns a
// *desktop.RunningError when another instance of either desktop app has it.
func OpenBackend(ctx context.Context, opts BackendOptions) (_ *Backend, err error) {
	dataDir := strings.TrimSpace(opts.DataDir)
	if dataDir == "" {
		var err error
		dataDir, err = bootstrap.DataDir()
		if err != nil {
			return nil, fmt.Errorf("desktopui: resolve data dir: %w", err)
		}
	}

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("desktopui: create data dir: %w", err)
	}

	// Pick up core engines bundled inside the desktop release (vtracer, qpdf,
	// and libvips on Windows) first, then user-managed engines under <DataDir>/bin
	// so user-installed updates take precedence in PATH before engine probing.
	ensureBundledEnginesPath()
	ensureManagedEnginesPath(dataDir)

	b := &Backend{dataDir: dataDir}

	// Before anything touches the database.
	b.claim, err = desktop.ClaimDataDir(ctx, dataDir, b.focus)
	if err != nil {
		return nil, fmt.Errorf("desktopui: claim the data directory: %w", err)
	}

	defer func() {
		if err != nil {
			b.claim.Release()
		}
	}()

	// Local mode with port 0: opens SQLite, runs migrations, wires accounts
	// without binding a TCP listener.
	serveOpts, err := bootstrap.LocalServeOptions(dataDir, 0)
	if err != nil {
		return nil, fmt.Errorf("desktopui: build local options: %w", err)
	}

	if opts.FastHash {
		// Prevent accounts.New inside bootstrap route registration from running
		// real Argon2id dummy hashing before opts.FastHash swaps in hash.Fake().
		serveOpts = append(serveOpts, vukem.WithKind(vukem.KindTest))
	}

	conversions := services.NewConversions()
	stubbed := map[string]bool{}

	if opts.Tools != nil {
		conversions.SetExtraTools(func(store *files.Store) []jobs.Tool {
			extra := opts.Tools(store)
			for _, t := range extra {
				stubbed[t.Name()] = true
			}

			return extra
		})
	}

	app, err := bootstrap.NewWithConversions(conversions, serveOpts...)
	if err != nil {
		return nil, fmt.Errorf("desktopui: build app: %w", err)
	}

	if err := app.Boot(ctx); err != nil {
		_ = app.Shutdown(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("desktopui: boot app: %w", err)
	}

	m, err := app.Migrator()
	if err != nil {
		_ = app.Shutdown(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("desktopui: open migrator: %w", err)
	}

	if _, err := m.Up(ctx); err != nil {
		_ = app.Shutdown(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("desktopui: run migrations: %w", err)
	}

	acc, err := accounts.New(app)
	if err != nil {
		_ = app.Shutdown(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("desktopui: init accounts: %w", err)
	}

	if opts.FastHash {
		// The guard keeps its own hasher, so it is rebuilt around the fast one.
		acc.Hasher = hash.Fake()
		acc.Web = auth.NewSessionGuard("web", acc.Users, acc.Hasher, auth.NewRememberStore(acc.DB))
	}

	limiters, err := app.RateLimiters()
	if err != nil {
		_ = app.Shutdown(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("desktopui: build the sign-in limits: %w", err)
	}

	version := strings.TrimSpace(opts.Version)
	if version == "" {
		version = defaultVersion
	}

	b.app, b.accounts, b.version = app, acc, version
	if opts.Secrets != nil {
		b.secrets = newBoundedSecrets(opts.Secrets, opts.SecretTimeout)
	}
	b.now = opts.Now
	b.updateEndpoint, b.updateHTTP = opts.UpdateEndpoint, opts.UpdateHTTP
	b.disableUpdateCheck = opts.DisableAutoUpdateCheck || opts.FastHash
	b.actorKind, b.actorLabel = normalizeActor(opts.ActorKind, opts.ActorLabel)
	if b.now == nil {
		b.now = time.Now
	}

	b.remembers = auth.NewRememberStore(acc.DB)
	b.remembers.Now = b.now

	// The names and budgets of routes.Auth.
	b.loginClient = limiters("login", 5, time.Minute)
	b.loginAccount = limiters("login.account", 20, 10*time.Minute)
	b.prefs, b.users = b.loadPrefs()

	if opts.Reporter != nil {
		b.reporter = opts.Reporter
	} else if !opts.FastHash && !opts.DisableErrorReports && dataDir != "" {
		enabled := b.prefs.ErrorReports
		if rep, repErr := errorreport.New(errorreport.Config{
			DataDir:    dataDir,
			AppVersion: version,
			Enabled:    &enabled,
		}); repErr == nil {
			b.reporter = rep
		}
	}
	if b.reporter != nil && b.prefs.ErrorReportsPrefSet {
		_ = b.reporter.SetEnabled(b.prefs.ErrorReports)
	}

	if _, err := acc.DB.ExecContext(ctx, historyTable); err != nil {
		_ = app.Shutdown(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("desktopui: create the history table: %w", err)
	}

	if err := b.migrateHistoryTable(ctx); err != nil {
		_ = app.Shutdown(context.WithoutCancel(ctx))
		return nil, err
	}

	b.work, err = startPipeline(b, app, conversions, stubbed)
	if err != nil {
		_ = app.Shutdown(context.WithoutCancel(ctx))
		return nil, err
	}

	return b, nil
}

// Close shuts down the vukem application cleanly, closing SQLite handles, and
// then frees the data directory.
func (b *Backend) Close(ctx context.Context) error {
	if b == nil || b.app == nil {
		return nil
	}

	// The worker first: it writes to the database the shutdown closes.
	err := errors.Join(b.work.close(ctx), b.app.Shutdown(ctx))
	b.claim.Release()

	return err
}

// OnFocusRequest sets what runs, on a server goroutine, when another start of
// the app asks this one to come to the front.
func (b *Backend) OnFocusRequest(fn func()) { b.onFocus.Store(&fn) }

func (b *Backend) focus() {
	if fn := b.onFocus.Load(); fn != nil {
		(*fn)()
	}
}

// DataDir returns the active local data directory.
func (b *Backend) DataDir() string { return b.dataDir }

// Reporter returns the optional errorreport.Reporter attached to this Backend.
func (b *Backend) Reporter() *errorreport.Reporter { return b.reporter }

// DefaultActor returns the default history actor kind and label for runs
// started in this desktop instance.
func (b *Backend) DefaultActor() (string, string) {
	return normalizeActor(b.actorKind, b.actorLabel)
}

// Version returns the release label displayed in the UI footer.
func (b *Backend) Version() string { return b.version }

// Images converts and probes images through the pipeline.
func (b *Backend) Images() ImageConverter { return pipelineImages{b.work} }

// PDFs merges and probes PDFs through the pipeline.
func (b *Backend) PDFs() PDFMerger { return pipelinePDFs{b.work} }

// HasAnyUser reports whether at least one local account exists in SQLite.
// When false, the app presents the First-Run Create Account screen.
func (b *Backend) HasAnyUser(ctx context.Context) (bool, error) {
	var count int64
	err := b.accounts.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		return false, fmt.Errorf("desktopui: count users: %w", err)
	}

	return count > 0, nil
}

// CreateAccount validates registration fields with Toolsusy's real
// requests.RegisterSchema and creates the account in the local SQLite database.
func (b *Backend) CreateAccount(
	ctx context.Context,
	name, email, password, confirm string,
) (models.User, error) {
	in := requests.Register{
		Name:                 strings.TrimSpace(name),
		Email:                strings.ToLower(strings.TrimSpace(email)),
		Password:             password,
		PasswordConfirmation: confirm,
	}

	if err := requests.RegisterSchema.Check(in); err != nil {
		return models.User{}, errors.New(formatAuthError(err))
	}

	created, err := b.accounts.Register(ctx, in)
	if err != nil {
		if _, exists := errors.AsType[*errs.ValidationError](err); exists {
			return models.User{}, ErrAccountExists
		}

		return models.User{}, fmt.Errorf("desktopui: create the account: %w", err)
	}

	if !created {
		return models.User{}, ErrAccountExists
	}

	user, err := orm.QueryOf[models.User](b.accounts.DB).Where("email", in.Email).First(ctx)
	if err != nil {
		return models.User{}, fmt.Errorf("desktopui: load created user: %w", err)
	}

	// Remembered by default; the caller forgets it when the box is unticked.
	return user, b.startSession(ctx, user, true)
}

func (b *Backend) placeholder(n int) string { return b.accounts.DB.Dialect().Placeholder(n) }

// DatabaseStats returns the SQLite database filename and size on disk.
func (b *Backend) DatabaseStats() (name string, sizeBytes int64) {
	for _, candidate := range []string{"toolsusy.db", "transylo.db", "vukem-tools.db"} {
		p := filepath.Join(b.dataDir, candidate)
		if info, err := os.Stat(p); err == nil {
			return candidate, info.Size()
		}
	}

	return "toolsusy.db", 0
}

// PasswordStrength evaluates a password against Toolsusy's real policy
// (requests.PasswordMinLength + 4 character classes) and returns a 0..4 segment
// score, human-readable guidance in English, and semantic tone.
func PasswordStrength(password string) (score int, label string, tone Tone) {
	return PasswordStrengthForLocale(LocaleEN, password)
}

// PasswordStrengthForLocale evaluates a password against Toolsusy's policy and
// returns guidance localized for loc.
func PasswordStrengthForLocale(loc Locale, password string) (score int, label string, tone Tone) {
	if password == "" {
		return 0, Translate(loc, "auth.strength_hint"), ToneMuted
	}

	var upper, lower, digit, special bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		case !unicode.IsSpace(r) && !unicode.IsLetter(r):
			special = true
		}
	}

	classes := 0
	for _, ok := range []bool{upper, lower, digit, special} {
		if ok {
			classes++
		}
	}

	length := len([]rune(password))
	if length > requests.PasswordMaxLength {
		return 1, Translate(loc, "auth.strength_too_long", requests.PasswordMaxLength), ToneDanger
	}

	if length < requests.PasswordMinLength {
		return min(classes, 2), Translate(loc, "auth.strength_too_short", length, requests.PasswordMinLength), ToneWarn
	}

	if err := requests.ValidatePassword(password); err != nil {
		return max(1, classes-1), formatAuthError(err), ToneWarn
	}

	if length >= 12 {
		return 4, Translate(loc, "auth.strength_strong", length), ToneOk
	}

	return 3, Translate(loc, "auth.strength_good", length), ToneOk
}

func formatAuthError(err error) string {
	if err == nil {
		return ""
	}

	var issues z.Issues
	if errors.As(err, &issues) && len(issues) > 0 {
		return issues[0].Message
	}

	if valErr, ok := errors.AsType[*errs.ValidationError](err); ok {
		for _, msgs := range valErr.Fields {
			if len(msgs) > 0 {
				return msgs[0]
			}
		}
	}

	return err.Error()
}
