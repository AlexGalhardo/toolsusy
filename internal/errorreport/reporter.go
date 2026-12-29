package errorreport

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// ErrReportNotFound is returned when Submit is called with an unknown report ID.
var ErrReportNotFound = errors.New("errorreport: report not found")

var defaultReporter atomic.Pointer[Reporter]

// Install sets the process-wide default Reporter returned by Default.
// Entry points (cmd/desktop, cmd/app, cmd/toolsusy) call Install explicitly;
// tests leave Default nil so telemetry is never active by accident.
func Install(r *Reporter) {
	defaultReporter.Store(r)
}

// Default returns the installed process-wide Reporter, or nil if none has been
// installed.
func Default() *Reporter {
	return defaultReporter.Load()
}

// Config configures a Reporter instance.
type Config struct {
	DataDir                string
	AppVersion             string
	Repo                   string
	Enabled                *bool
	MaxReports             int
	DailyCap               int
	PerFingerprintDailyCap int
	Sealer                 Sealer
	GitHubBaseURL          string
	HTTPClient             *http.Client
	Now                    func() time.Time
	Private                []string
}

// Event describes an unexpected failure captured by an application area.
type Event struct {
	Area        string
	Target      string
	Title       string
	Err         error
	Message     string
	Context     map[string]string
	WhereToLook []string
	LogTail     []string
	Stack       string
	Private     []string
}

// Reporter captures, sanitizes, deduplicates, persists, and optionally submits
// unexpected error reports.
type Reporter struct {
	dataDir    string
	appVersion string
	repo       string
	private    []string
	now        func() time.Time

	enabled  atomic.Bool
	store    *Store
	throttle *Throttle
	tokens   *TokenStore
	github   *GitHubClient
}

// New creates a new Reporter backed by local storage in cfg.DataDir.
func New(cfg Config) (*Reporter, error) {
	store, err := NewStore(cfg.DataDir, cfg.MaxReports)
	if err != nil {
		return nil, err
	}

	tokens, err := NewTokenStore(cfg.DataDir, cfg.Sealer)
	if err != nil {
		return nil, err
	}

	repo := strings.Trim(strings.TrimSpace(cfg.Repo), "/")
	if repo == "" {
		repo = DefaultRepo
	}

	gh, err := NewGitHubClient(GitHubConfig{
		Repo:          repo,
		BaseURL:       cfg.GitHubBaseURL,
		HTTPClient:    cfg.HTTPClient,
		TokenProvider: tokens.loadToken,
	})
	if err != nil {
		return nil, err
	}

	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	private := slices.Clone(cfg.Private)
	if home, homeErr := os.UserHomeDir(); homeErr == nil && len(home) > 3 {
		private = append(private, home)
	}

	r := &Reporter{
		dataDir:    cfg.DataDir,
		appVersion: strings.TrimSpace(cfg.AppVersion),
		repo:       repo,
		private:    private,
		now:        nowFn,
		store:      store,
		throttle: NewThrottle(
			cfg.PerFingerprintDailyCap,
			cfg.DailyCap,
			store.ThrottleState(),
			nowFn,
		),
		tokens: tokens,
		github: gh,
	}

	// Enabled by default unless overridden by persisted preference or explicit config.
	enabled := true
	if persisted, ok := store.EnabledPreference(); ok {
		enabled = persisted
	} else if cfg.Enabled != nil {
		enabled = *cfg.Enabled
	}
	r.enabled.Store(enabled)

	return r, nil
}

// Record sanitizes, filters, throttles, and persists ev into the local ledger.
// It returns (nil, false) when reporting is disabled, ev represents an expected
// error, ev has no error content, or daily throttle caps have been reached.
func (r *Reporter) Record(_ context.Context, ev Event) (*Report, bool) {
	if r == nil || !r.enabled.Load() {
		return nil, false
	}
	if ev.Err != nil && IsExpected(ev.Err) {
		return nil, false
	}

	rawMsg := strings.TrimSpace(ev.Message)
	if rawMsg == "" && ev.Err != nil {
		rawMsg = strings.TrimSpace(ev.Err.Error())
	}
	if rawMsg == "" {
		return nil, false
	}

	private := r.mergedPrivate(ev.Private)
	area := Sanitize(strings.TrimSpace(ev.Area), private...)
	if area == "" {
		area = "app"
	}
	target := Sanitize(strings.TrimSpace(ev.Target), private...)
	cleanMsg := Sanitize(rawMsg, private...)
	fp := Fingerprint(area, target, cleanMsg)

	if !r.throttle.Allow(fp) {
		return nil, false
	}

	logTail := SanitizeLines(ev.LogTail, private...)
	if len(logTail) > maxLogTailLines {
		logTail = logTail[len(logTail)-maxLogTailLines:]
	}

	rep := Report{
		ID:          newReportID(),
		Fingerprint: fp,
		Area:        area,
		Target:      target,
		Title:       Sanitize(strings.TrimSpace(ev.Title), private...),
		Message:     cleanMsg,
		AppVersion:  Sanitize(r.appVersion, private...),
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		Context:     SanitizeMap(ev.Context, private...),
		WhereToLook: SanitizeLines(ev.WhereToLook, private...),
		LogTail:     logTail,
		Stack:       truncateString(Sanitize(ev.Stack, private...), maxStackLength),
		OccurredAt:  r.now().UTC(),
	}
	if rep.Title == "" {
		rep.Title = issueTitle(rep)
	}
	rep.IssueURL = BuildIssueURL(r.repo, rep)

	if err := r.store.Append(rep, r.throttle.State()); err != nil {
		return nil, false
	}
	cp := cloneReport(rep)
	return &cp, true
}

// RecordPanic captures a recovered panic value and stack trace into the local
// ledger, also writing a sanitized pending crash dump to disk if persistence
// succeeds.
func (r *Reporter) RecordPanic(recovered any, stack []byte) (*Report, bool) {
	if r == nil || recovered == nil {
		return nil, false
	}

	var errVal error
	var msg string
	if err, ok := recovered.(error); ok {
		errVal = err
		msg = "panic: " + err.Error()
	} else {
		msg = fmt.Sprintf("panic: %v", recovered)
	}

	return r.Record(context.Background(), Event{
		Area:    "panic",
		Target:  "runtime",
		Err:     errVal,
		Message: msg,
		Stack:   string(stack),
	})
}

// ConsumePendingCrash reads any pending crash file left by a prior panic and
// records it into the local error ledger.
func (r *Reporter) ConsumePendingCrash(ctx context.Context) (*Report, bool, error) {
	if r == nil {
		return nil, false, nil
	}

	crash, err := ConsumePendingCrash(r.dataDir)
	if err != nil || crash == nil {
		return nil, false, err
	}

	rep, ok := r.Record(ctx, Event{
		Area:    crash.Area,
		Target:  crash.Target,
		Message: "panic: " + crash.Recovered,
		Stack:   crash.Stack,
		Context: map[string]string{
			"source": "pending_crash",
		},
	})
	return rep, ok, nil
}

// Recent returns up to limit most recent sanitized error reports (newest first).
func (r *Reporter) Recent(limit int) []Report {
	if r == nil {
		return nil
	}
	return r.store.Recent(limit)
}

// Enabled reports whether error capturing is currently enabled.
func (r *Reporter) Enabled() bool {
	if r == nil {
		return false
	}
	return r.enabled.Load()
}

// SetEnabled enables or disables error capturing and persists the preference.
func (r *Reporter) SetEnabled(enabled bool) error {
	if r == nil {
		return nil
	}
	if err := r.store.SetEnabledPreference(enabled); err != nil {
		return err
	}
	r.enabled.Store(enabled)
	return nil
}

// HasToken reports whether an optional fine-grained GitHub token is stored.
func (r *Reporter) HasToken() bool {
	if r == nil {
		return false
	}
	return r.tokens.HasToken()
}

// SaveToken validates and stores an optional fine-grained GitHub token.
func (r *Reporter) SaveToken(token string) error {
	if r == nil {
		return errors.New("errorreport: reporter is nil")
	}
	return r.tokens.SaveToken(token)
}

// DeleteToken deletes any stored GitHub token.
func (r *Reporter) DeleteToken() error {
	if r == nil {
		return nil
	}
	return r.tokens.DeleteToken()
}

// TestToken verifies that the stored GitHub token has repository read access
// without creating an issue.
func (r *Reporter) TestToken(ctx context.Context) error {
	if r == nil {
		return errors.New("errorreport: reporter is nil")
	}
	return r.github.TestToken(ctx)
}

// Submit submits the stored report identified by id to GitHub using the saved
// token, commenting on an existing open auto-report issue with the same
// fingerprint or opening a new issue, and persists the resulting issue URL.
func (r *Reporter) Submit(ctx context.Context, id string) (SubmitResult, error) {
	if r == nil {
		return SubmitResult{}, errors.New("errorreport: reporter is nil")
	}

	rep, ok := r.store.FindByID(id)
	if !ok {
		return SubmitResult{}, ErrReportNotFound
	}

	res, err := r.github.SubmitReport(ctx, rep)
	if err != nil {
		return SubmitResult{}, err
	}

	if _, _, err := r.store.UpdateIssue(id, res.IssueNumber, res.IssueURL, r.now().UTC()); err != nil {
		return res, err
	}
	return res, nil
}

// FormatReport renders the stored report id as sanitized Markdown for copying.
func (r *Reporter) FormatReport(id string) (string, bool) {
	if r == nil {
		return "", false
	}
	rep, ok := r.store.FindByID(id)
	if !ok {
		return "", false
	}
	return FormatMarkdown(rep), true
}

// IssueURL returns the pre-filled or submitted GitHub issue URL for report id.
func (r *Reporter) IssueURL(id string) (string, bool) {
	if r == nil {
		return "", false
	}
	rep, ok := r.store.FindByID(id)
	if !ok {
		return "", false
	}
	if rep.IssueURL != "" {
		return rep.IssueURL, true
	}
	return BuildIssueURL(r.repo, rep), true
}

func (r *Reporter) mergedPrivate(extra []string) []string {
	if len(r.private) == 0 {
		return extra
	}
	if len(extra) == 0 {
		return r.private
	}
	merged := make([]string, 0, len(r.private)+len(extra))
	merged = append(merged, r.private...)
	merged = append(merged, extra...)
	return merged
}
