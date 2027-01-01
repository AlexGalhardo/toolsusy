package desktopui

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

const (
	maxSettingsErrorReports = 5
	tokenTestTimeout        = 15 * time.Second
)

// errorReportState owns the Settings -> Error reports reactive UI state and
// cancels any in-flight GitHub token test on sign-out or window cleanup.
type errorReportState struct {
	mu     sync.Mutex
	cancel context.CancelFunc

	recent     *ui.Signal[[]errorreport.Report]
	hasToken   *ui.Signal[bool]
	tokenDraft *ui.Signal[string]
	busy       *ui.Signal[bool]
	notice     *ui.Signal[string]
	errText    *ui.Signal[string]
}

func newErrorReportState() *errorReportState {
	return &errorReportState{
		recent:     ui.NewSignalFunc([]errorreport.Report(nil), nil),
		hasToken:   ui.NewSignal(false),
		tokenDraft: ui.NewSignal(""),
		busy:       ui.NewSignal(false),
		notice:     ui.NewSignal(""),
		errText:    ui.NewSignal(""),
	}
}

func (e *errorReportState) cancelActive() {
	if e == nil {
		return
	}
	e.mu.Lock()
	cancel := e.cancel
	e.cancel = nil
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (e *errorReportState) reset() {
	if e == nil {
		return
	}
	e.cancelActive()
	e.tokenDraft.Set("")
	e.busy.Set(false)
	e.notice.Set("")
	e.errText.Set("")
}

// SetReporter attaches or replaces the optional errorreport.Reporter on App
// and refreshes the Error reports Settings card signals.
func (a *App) SetReporter(r *errorreport.Reporter) {
	a.mu.Lock()
	a.reporter = r
	a.mu.Unlock()
	if r != nil {
		_ = r.SetEnabled(a.ErrorReports.Peek())
	}
	a.RefreshErrorReports()
}

func (a *App) currentReporter() *errorreport.Reporter {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.reporter
}

// RefreshErrorReports reloads the recent sanitized reports and whether a GitHub
// token is configured (never reading back raw token material).
func (a *App) RefreshErrorReports() {
	rep := a.currentReporter()
	if rep == nil {
		a.errReport.recent.Set(nil)
		a.errReport.hasToken.Set(false)
		return
	}
	a.errReport.recent.Set(rep.Recent(maxSettingsErrorReports))
	a.errReport.hasToken.Set(rep.HasToken())
}

// SetErrorReports toggles error reporting, persists the preference in Prefs
// (never storing tokens there), and updates the attached Reporter if present.
func (a *App) SetErrorReports(on bool) {
	a.ErrorReports.Set(on)
	_ = a.backend.SetErrorReports(on)
	if rep := a.currentReporter(); rep != nil {
		_ = rep.SetEnabled(on)
	}
}

// CopyErrorReport copies the sanitized Markdown report for id to the clipboard.
func (a *App) CopyErrorReport(id string) {
	rep := a.currentReporter()
	if rep == nil {
		return
	}
	md, ok := rep.FormatReport(id)
	if !ok {
		return
	}
	if c := a.currentUIContext(); c != nil {
		c.WriteClipboard(md)
	}
	a.errReport.errText.Set("")
	a.errReport.notice.Set(a.t("settings.err_report_copied"))
}

// OpenErrorReportIssue opens the pre-filled GitHub issue URL (or existing
// submitted issue URL) in the user's browser on explicit user click only.
func (a *App) OpenErrorReportIssue(id string) {
	rep := a.currentReporter()
	if rep == nil {
		return
	}
	issueURL, ok := rep.IssueURL(id)
	if !ok || !IsSafeHTTPURL(issueURL) {
		return
	}
	go func() { _ = a.host.OpenURL(issueURL) }()
}

// SaveErrorReportToken validates and saves the optional fine-grained GitHub
// token into errorreport.TokenStore (0600 file), then clears the UI input.
func (a *App) SaveErrorReportToken() {
	rep := a.currentReporter()
	if rep == nil {
		a.errReport.notice.Set("")
		a.errReport.errText.Set(a.t("settings.err_report_unavailable"))
		return
	}

	tok := strings.TrimSpace(a.errReport.tokenDraft.Peek())
	if tok == "" {
		a.errReport.notice.Set("")
		a.errReport.errText.Set(a.t("settings.err_report_token_empty"))
		return
	}

	if err := rep.SaveToken(tok); err != nil {
		a.errReport.notice.Set("")
		a.errReport.errText.Set(err.Error())
		return
	}

	a.errReport.tokenDraft.Set("")
	a.errReport.hasToken.Set(rep.HasToken())
	a.errReport.errText.Set("")
	a.errReport.notice.Set(a.t("settings.err_report_token_saved"))
}

// TestErrorReportToken verifies the stored GitHub token off the UI thread.
func (a *App) TestErrorReportToken() {
	rep := a.currentReporter()
	if rep == nil || a.errReport.busy.Peek() {
		return
	}
	if !rep.HasToken() {
		a.errReport.notice.Set("")
		a.errReport.errText.Set(a.t("settings.err_report_token_missing"))
		return
	}

	a.errReport.cancelActive()
	ctx, cancel := context.WithTimeout(context.Background(), tokenTestTimeout)
	a.errReport.mu.Lock()
	a.errReport.cancel = cancel
	a.errReport.mu.Unlock()

	a.errReport.busy.Set(true)
	a.errReport.notice.Set("")
	a.errReport.errText.Set("")

	post := a.sessionPost()
	a.run(func() {
		defer cancel()
		err := rep.TestToken(ctx)
		cancelled := errors.Is(ctx.Err(), context.Canceled)

		post(func() {
			a.errReport.mu.Lock()
			a.errReport.cancel = nil
			a.errReport.mu.Unlock()
			a.errReport.busy.Set(false)

			if cancelled {
				return
			}
			if err != nil {
				a.errReport.notice.Set("")
				a.errReport.errText.Set(err.Error())
				return
			}
			a.errReport.errText.Set("")
			a.errReport.notice.Set(a.t("settings.err_report_token_ok"))
		})
	})
}

// RemoveErrorReportToken deletes any stored GitHub token from TokenStore.
func (a *App) RemoveErrorReportToken() {
	rep := a.currentReporter()
	if rep == nil {
		return
	}
	if err := rep.DeleteToken(); err != nil {
		a.errReport.notice.Set("")
		a.errReport.errText.Set(err.Error())
		return
	}
	a.errReport.tokenDraft.Set("")
	a.errReport.hasToken.Set(rep.HasToken())
	a.errReport.errText.Set("")
	a.errReport.notice.Set(a.t("settings.err_report_token_removed"))
}

// RecordUnexpectedError captures an unexpected failure into the attached
// Reporter (if enabled) and refreshes the Settings ledger on the UI thread.
func (a *App) RecordUnexpectedError(area, target string, err error, ctxMap map[string]string) {
	rep := a.currentReporter()
	if rep == nil || err == nil {
		return
	}
	if _, recorded := rep.Record(context.Background(), errorreport.Event{
		Area:    area,
		Target:  target,
		Err:     err,
		Context: ctxMap,
	}); recorded {
		post := a.sessionPost()
		post(func() {
			a.RefreshErrorReports()
		})
	}
}

func (a *App) currentArea() string {
	if tool := strings.TrimSpace(a.ActiveTool.Peek()); tool != "" {
		return tool
	}
	if route := strings.TrimSpace(string(a.ActiveRoute.Peek())); route != "" {
		return route
	}
	return "desktop"
}

// buildBannerIssueURL builds a sanitized, bounded-length GitHub "new issue" URL
// for any error or warning toast/banner shown in the desktop UI.
func (a *App) buildBannerIssueURL(severity, area, message string) string {
	if strings.TrimSpace(area) == "" {
		area = a.currentArea()
	}
	if strings.TrimSpace(severity) == "" {
		severity = "error"
	}
	return errorreport.BuildIssueURL(errorreport.DefaultRepo, errorreport.Report{
		Area:       area,
		Target:     "desktop",
		Message:    strings.TrimSpace(message),
		AppVersion: a.Version(),
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		Context: map[string]string{
			"severity": severity,
		},
		OccurredAt: time.Now().UTC(),
	})
}

// openBannerIssueReport opens a pre-filled sanitized GitHub Issue page in the
// user's browser on explicit click.
func (a *App) openBannerIssueReport(severity, area, message string) {
	if strings.TrimSpace(message) == "" {
		return
	}
	issueURL := a.buildBannerIssueURL(severity, area, message)
	if !IsSafeHTTPURL(issueURL) {
		return
	}
	go func() { _ = a.host.OpenURL(issueURL) }()
}

// reportIssueButton renders a compact "Report" button for error/warning banners.
func (a *App) reportIssueButton(severity, area string, msgFn func() string) {
	ui.Button("").
		Label(a.t("settings.err_report_github")).
		Style(styleSecondaryBtn, s.Padding(3, 9), s.NoShrink(true)).
		OnClick(func() {
			if msgFn == nil {
				return
			}
			a.openBannerIssueReport(severity, area, msgFn())
		}).
		Children(func() {
			ui.Text(a.t("common.report")).Style(s.FontSize(11), s.FontWeight(s.Semibold))
		})
}
