package desktopui

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

func TestIsSafeHTTPURLBlocksDangerousSchemes(t *testing.T) {
	t.Parallel()

	safe := []string{
		"https://example.com/watch?v=123",
		"http://localhost:8080/api/items",
		"  HTTPS://Toolsusy.dev/docs  ",
	}
	for _, u := range safe {
		if !IsSafeHTTPURL(u) {
			t.Errorf("IsSafeHTTPURL(%q) = false, want true", u)
		}
	}

	unsafe := []string{
		"",
		"   ",
		"javascript:alert(1)",
		"JAVASCRIPT:void(0)",
		"file:///etc/passwd",
		"file://C:/Windows/win.ini",
		"data:text/html,<script>alert(1)</script>",
		"ftp://example.com/file.zip",
		"vbscript:msgbox(1)",
		"https://",
		"https://example.com/\r\nInjected: 1",
		"relative/path",
	}
	for _, u := range unsafe {
		if IsSafeHTTPURL(u) {
			t.Errorf("IsSafeHTTPURL(%q) = true, want false", u)
		}
	}
}

func TestHistoryMigrationAndRichHistoryUI(t *testing.T) {
	ctx := t.Context()
	dataDir := dataDirFor(t)

	b := openWith(t, BackendOptions{
		DataDir: dataDir,
		Secrets: newMemorySecrets(),
	})
	signUp(t, b, "rich-hist@example.com")

	// Simulate an older 4-column desktop_history table and re-run idempotent migration.
	if _, err := b.accounts.DB.ExecContext(ctx, "DROP TABLE desktop_history"); err != nil {
		t.Fatalf("drop desktop_history: %v", err)
	}
	if _, err := b.accounts.DB.ExecContext(ctx, `CREATE TABLE desktop_history (
		id TEXT PRIMARY KEY,
		user_id INTEGER NOT NULL,
		at INTEGER NOT NULL,
		run TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("create legacy desktop_history: %v", err)
	}
	if _, err := b.accounts.DB.ExecContext(
		ctx,
		`INSERT INTO desktop_history (id, user_id, at, run) VALUES ('legacy-1', ?, ?, ?)`,
		b.signedIn(),
		time.Date(2026, 12, 20, 10, 30, 0, 0, time.UTC).UnixNano(),
		`{"id":"legacy-1","name":"legacy.png","tool":"Image Convert","tool_name":"image-convert","detail":"ok","success":true,"at":"2026-12-20T10:30:00Z"}`,
	); err != nil {
		t.Fatalf("insert legacy row: %v", err)
	}

	// Run migration twice to confirm idempotency.
	if err := b.migrateHistoryTable(ctx); err != nil {
		t.Fatalf("migrateHistoryTable #1: %v", err)
	}
	if err := b.migrateHistoryTable(ctx); err != nil {
		t.Fatalf("migrateHistoryTable #2: %v", err)
	}

	// Record rich runs with different actors, safe and unsafe URLs, durations, and byte deltas.
	fixedTime := time.Date(2026, 12, 29, 15, 28, 14, 0, time.Local)
	if _, err := b.RecordRun(RecentRun{
		ID:         "human-safe",
		Name:       "clip.mp4",
		Tool:       "Video download",
		ToolName:   "video-download",
		RouteSrc:   "URL",
		RouteDst:   "MP4",
		Detail:     "Downloaded",
		Success:    true,
		At:         fixedTime,
		ActorKind:  ActorHuman,
		ActorLabel: "Desktop",
		SourceURL:  "https://example.com/videos/42",
		DurationMS: 1400,
		BytesIn:    12 * 1024 * 1024,
		BytesOut:   3 * 1024 * 1024,
	}); err != nil {
		t.Fatalf("RecordRun human: %v", err)
	}

	if _, err := b.RecordRun(RecentRun{
		ID:         "agent-js",
		Name:       "malicious-js-run",
		Tool:       "API Client",
		ToolName:   "api-client",
		RouteSrc:   "GET",
		RouteDst:   "200",
		Detail:     "MCP call",
		Success:    true,
		At:         fixedTime.Add(time.Second),
		ActorKind:  ActorAgent,
		ActorLabel: "MCP",
		SourceURL:  "javascript:alert(1)",
		DurationMS: 142,
		BytesOut:   2048,
	}); err != nil {
		t.Fatalf("RecordRun agent: %v", err)
	}

	if _, err := b.RecordRun(RecentRun{
		ID:         "rpa-file",
		Name:       "rpa-file-run",
		Tool:       "Video download",
		ToolName:   "video-download",
		Detail:     "RPA test",
		Success:    true,
		At:         fixedTime.Add(2 * time.Second),
		ActorKind:  ActorRPA,
		ActorLabel: "RPA",
		SourceURL:  "file:///etc/passwd",
		DurationMS: 250,
	}); err != nil {
		t.Fatalf("RecordRun rpa: %v", err)
	}

	host := &fakeHost{}
	app, err := NewApp(ctx, b, host)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	// Defense-in-depth: OpenSafeURL refuses dangerous schemes and permits https.
	if app.OpenSafeURL("javascript:alert(1)") {
		t.Fatal("OpenSafeURL must refuse javascript: URL")
	}
	if app.OpenSafeURL("file:///etc/passwd") {
		t.Fatal("OpenSafeURL must refuse file:// URL")
	}

	tt := ui.NewTester(app.View, 1366, 900)
	t.Cleanup(tt.Close)

	app.OpenHistory()
	tt.Frame()

	// Exact date/time, duration, size delta, and legacy row must appear.
	if !tt.HasText(fixedTime.Format("2006-01-02 15:04:05")) {
		t.Fatalf("expected exact date/time %q, texts=%q", fixedTime.Format("2006-01-02 15:04:05"), tt.Texts())
	}
	if !tt.HasText("1.4 s") || !tt.HasText("-75%") || !tt.HasText("legacy.png") {
		t.Fatalf("expected duration, size delta, and legacy row, texts=%q", tt.Texts())
	}

	// Filter to Agent only: unsafe javascript: URL must NOT render Copy link or Open site.
	app.HistoryActorFilter.Set(2) // Agent
	tt.Frame()
	if !tt.HasText("malicious-js-run") {
		t.Fatalf("expected Agent run when filtered by Agent, texts=%q", tt.Texts())
	}
	if tt.HasText("clip.mp4") || tt.HasText("Copy link") || tt.HasText("Open site") {
		t.Fatalf("unsafe javascript: URL must not render link actions, texts=%q", tt.Texts())
	}

	// Filter to RPA only: unsafe file:// URL must NOT render Copy link or Open site.
	app.HistoryActorFilter.Set(3) // RPA
	tt.Frame()
	if !tt.HasText("rpa-file-run") {
		t.Fatalf("expected RPA run when filtered by RPA, texts=%q", tt.Texts())
	}
	if tt.HasText("Copy link") || tt.HasText("Open site") {
		t.Fatalf("unsafe file:// URL must not render link actions, texts=%q", tt.Texts())
	}

	// Filter to Human: safe https:// URL renders Copy link and Open site.
	app.HistoryActorFilter.Set(1) // Human
	tt.Frame()
	if !tt.HasText("clip.mp4") || !tt.HasText("Copy link") || !tt.HasText("Open site") {
		t.Fatalf("expected Human run with safe link actions, texts=%q", tt.Texts())
	}

	if err := tt.Click("Copy link"); err != nil {
		t.Fatalf("click Copy link: %v", err)
	}
	if got := tt.Clipboard(); got != "https://example.com/videos/42" {
		t.Fatalf("clipboard = %q, want https://example.com/videos/42", got)
	}

	if err := tt.Click("Open site"); err != nil {
		t.Fatalf("click Open site: %v", err)
	}
	waitFor(t, tt, "OpenURL called for safe site", func() bool {
		return len(host.opened()) == 1 && host.opened()[0] == "https://example.com/videos/42"
	})

	checkHygiene(t, tt)
}

func TestSettingsErrorReportsCardAndTokenLifecycle(t *testing.T) {
	ctx := t.Context()
	dataDir := dataDirFor(t)

	var testHits atomic.Int32
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/AlexGalhardo/toolsusy" {
			testHits.Add(1)
			if r.Header.Get("Authorization") != "Bearer github_pat_test_secret_12345" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"full_name":"AlexGalhardo/toolsusy"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer ghSrv.Close()

	rep, err := errorreport.New(errorreport.Config{
		DataDir:       dataDir,
		AppVersion:    "v0.13.0-test",
		GitHubBaseURL: ghSrv.URL,
		HTTPClient:    ghSrv.Client(),
	})
	if err != nil {
		t.Fatalf("errorreport.New: %v", err)
	}

	// Record an unexpected error containing a fake secret that must be sanitized.
	recorded, ok := rep.Record(ctx, errorreport.Event{
		Area:    "pipeline",
		Target:  "image-convert",
		Err:     errors.New("codec failure with token vk_supersecret12345 and user@example.com"),
		Context: map[string]string{"format": "avif"},
	})
	if !ok || recorded == nil {
		t.Fatal("expected errorreport.Record to persist report")
	}

	b := openWith(t, BackendOptions{
		DataDir:  dataDir,
		Secrets:  newMemorySecrets(),
		Reporter: rep,
	})
	signUp(t, b, "errrep@example.com")

	if !b.Prefs().ErrorReports {
		t.Fatal("expected ErrorReports preference to default to true")
	}

	host := &fakeHost{}
	app, err := NewApp(ctx, b, host)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	tt := ui.NewTester(app.View, 1366, 1600)
	t.Cleanup(tt.Close)

	app.OpenSettings()
	tt.Frame()

	if tt.HasText("Error reports") {
		t.Fatalf("Error reports must no longer be inside Settings, texts=%q", tt.Texts())
	}

	app.OpenReportBug()
	tt.Frame()

	if !tt.HasText("Error reports") || !tt.HasText("Not configured") || !tt.HasText("Open GitHub Issues") {
		t.Fatalf("expected Report Bug screen with Error reports & GitHub Issues link, texts=%q", tt.Texts())
	}

	// Verify GoBack returns to Settings.
	if !app.CanGoBack.Peek() {
		t.Fatal("expected CanGoBack to be true after navigating to Report Bug")
	}
	app.GoBack()
	tt.Frame()
	if app.ActiveRoute.Peek() != RouteSettings {
		t.Fatalf("GoBack route = %q, want %q", app.ActiveRoute.Peek(), RouteSettings)
	}

	app.OpenReportBug()
	tt.Frame()

	// 1. Copy report copies sanitized Markdown without leaking raw secrets.
	if err := tt.Click("Copy report"); err != nil {
		t.Fatalf("click Copy report: %v", err)
	}
	copied := tt.Clipboard()
	if !strings.Contains(copied, "## Summary") || !strings.Contains(copied, "toolsusy-fp:") {
		t.Fatalf("unexpected copied Markdown report: %q", copied)
	}
	if strings.Contains(copied, "vk_supersecret12345") || strings.Contains(copied, "user@example.com") {
		t.Fatalf("copied report leaked unsanitized data: %q", copied)
	}

	// 2. Report on GitHub opens pre-filled issue URL only on explicit click.
	if len(host.opened()) != 0 {
		t.Fatalf("OpenURL should not be called before clicking Report on GitHub, got %v", host.opened())
	}
	if err := tt.Click("Report on GitHub"); err != nil {
		t.Fatalf("click Report on GitHub: %v", err)
	}
	waitFor(t, tt, "GitHub issue URL opened", func() bool {
		opened := host.opened()
		return len(opened) == 1 && strings.HasPrefix(opened[0], "https://github.com/AlexGalhardo/toolsusy/issues/new?")
	})

	// 3. Save token -> input cleared, HasToken becomes true, token NEVER in desktop-prefs.json!
	app.errReport.tokenDraft.Set("github_pat_test_secret_12345")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	tt.Frame()
	if app.errReport.tokenDraft.Peek() != "" {
		t.Fatal("expected tokenDraft to be cleared immediately after Save")
	}
	if !app.errReport.hasToken.Peek() || !tt.HasText("Token saved") {
		t.Fatalf("expected Token saved status, hasToken=%v texts=%q", app.errReport.hasToken.Peek(), tt.Texts())
	}

	prefsRaw, err := os.ReadFile(filepath.Join(dataDir, prefsFileName))
	if err == nil && strings.Contains(string(prefsRaw), "github_pat_test_secret_12345") {
		t.Fatal("GitHub token MUST NEVER be persisted in desktop-prefs.json")
	}

	// 4. Test token runs off-thread and verifies against mock GitHub server.
	if err := tt.Click("Test"); err != nil {
		t.Fatalf("click Test: %v", err)
	}
	waitFor(t, tt, "token test completion", func() bool {
		return !app.errReport.busy.Peek() && tt.HasText("GitHub token verified.")
	})
	if testHits.Load() != 1 {
		t.Fatalf("expected 1 GitHub token test request, got %d", testHits.Load())
	}

	// 5. Remove token clears TokenStore and updates status.
	if err := tt.Click("Remove"); err != nil {
		t.Fatalf("click Remove: %v", err)
	}
	tt.Frame()
	if app.errReport.hasToken.Peek() || rep.HasToken() {
		t.Fatal("expected token to be removed")
	}

	// 6. Toggle ErrorReports off persists to Prefs and disables Reporter.
	app.SetErrorReports(false)
	tt.Frame()
	if b.Prefs().ErrorReports || rep.Enabled() {
		t.Fatalf("expected ErrorReports disabled, prefs=%v rep=%v", b.Prefs().ErrorReports, rep.Enabled())
	}

	checkHygiene(t, tt)
}

func TestSettingsErrorReportsNilSafeWithoutReporter(t *testing.T) {
	b := openWith(t, BackendOptions{
		DataDir:             dataDirFor(t),
		Secrets:             newMemorySecrets(),
		DisableErrorReports: true,
	})
	signUp(t, b, "nilrep@example.com")

	app, err := NewApp(t.Context(), b, &fakeHost{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	tt := ui.NewTester(app.View, 1366, 1200)
	t.Cleanup(tt.Close)

	app.OpenSettings()
	tt.Frame()

	// All nil-reporter operations must be safe no-ops / clean errors without panic.
	app.CopyErrorReport("missing")
	app.OpenErrorReportIssue("missing")
	app.RemoveErrorReportToken()
	app.TestErrorReportToken()
	app.SaveErrorReportToken()
	tt.Frame()

	checkHygiene(t, tt)
}

func TestBannerReportOpensSanitizedGitHubIssue(t *testing.T) {
	b := openWith(t, BackendOptions{
		DataDir: dataDirFor(t),
		Secrets: newMemorySecrets(),
	})
	signUp(t, b, "banner@example.com")

	host := &fakeHost{}
	app, err := NewApp(t.Context(), b, host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	tt := ui.NewTester(app.View, 1366, 900)
	t.Cleanup(tt.Close)

	app.OpenTool("image-convert")
	app.AddError.Set("Engine failed on /Users/alice/secret.png with github_pat_11ABCDEF_secret for alice@example.com")
	tt.Frame()

	if err := tt.Click("Report on GitHub"); err != nil {
		t.Fatalf("click Report on GitHub on error banner: %v (texts=%q)", err, tt.Texts())
	}
	waitFor(t, tt, "sanitized banner GitHub issue opened", func() bool {
		opened := host.opened()
		return len(opened) == 1 &&
			strings.HasPrefix(opened[0], "https://github.com/AlexGalhardo/toolsusy/issues/new?") &&
			len(opened[0]) <= errorreport.MaxIssueURLLength
	})

	openedURL := host.opened()[0]
	if strings.Contains(openedURL, "alice") || strings.Contains(openedURL, "11ABCDEF_secret") {
		t.Fatalf("banner GitHub issue URL leaked private data: %q", openedURL)
	}

	warnURL := app.buildBannerIssueURL("warning", "json-yaml", "Warning with /Users/bob/file.json")
	if !strings.Contains(warnURL, "warning") || strings.Contains(warnURL, "bob") {
		t.Fatalf("unexpected warning banner issue URL: %q", warnURL)
	}
}
