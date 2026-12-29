package errorreport_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

func TestDefaultReporterIsNilAndInstallable(t *testing.T) {
	if errorreport.Default() != nil {
		t.Fatal("Default() must be nil unless explicitly installed")
	}

	rep, err := errorreport.New(errorreport.Config{DataDir: t.TempDir()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	errorreport.Install(rep)
	defer errorreport.Install(nil)

	if errorreport.Default() != rep {
		t.Fatal("Default() did not return installed reporter")
	}
}

func TestReporterRecordFilterThrottleToggleAndSubmit(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/AlexGalhardo/toolsusy":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"full_name":"AlexGalhardo/toolsusy"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/search/issues":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/AlexGalhardo/toolsusy/issues":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"number":55,"html_url":"https://github.com/AlexGalhardo/toolsusy/issues/55"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	now := time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)

	r, err := errorreport.New(errorreport.Config{
		DataDir:       dir,
		AppVersion:    "0.13.0",
		GitHubBaseURL: srv.URL,
		HTTPClient:    srv.Client(),
		Now:           func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Enabled by default.
	if !r.Enabled() {
		t.Fatal("Enabled() = false by default, want true")
	}

	// Expected errors are ignored.
	if rep, ok := r.Record(context.Background(), errorreport.Event{
		Area: "pipeline",
		Err:  context.Canceled,
	}); ok || rep != nil {
		t.Fatalf("expected error should not be recorded: rep=%+v ok=%v", rep, ok)
	}

	// Unexpected error is sanitized and recorded.
	rep, ok := r.Record(context.Background(), errorreport.Event{
		Area:        "engine",
		Target:      "pdf-to-png",
		Err:         errors.New(`failed reading C:\Users\Alice\doc.pdf with key vk_secret_123`),
		WhereToLook: []string{"internal/pdf/render.go:42"},
	})
	if !ok || rep == nil {
		t.Fatal("unexpected error was not recorded")
	}
	if strings.Contains(rep.Message, "Alice") || strings.Contains(rep.Message, "vk_secret_123") {
		t.Fatalf("recorded message leaked sensitive data: %q", rep.Message)
	}
	if !strings.HasPrefix(rep.IssueURL, "https://github.com/AlexGalhardo/toolsusy/issues/new?") {
		t.Fatalf("unexpected pre-filled IssueURL: %q", rep.IssueURL)
	}

	// Duplicate fingerprint on the same day is throttled.
	if dup, ok := r.Record(context.Background(), errorreport.Event{
		Area:   "engine",
		Target: "pdf-to-png",
		Err:    errors.New(`failed reading C:\Users\Bob\other.pdf with key vk_secret_999`),
	}); ok || dup != nil {
		t.Fatalf("duplicate fingerprint on same day should be throttled: dup=%+v ok=%v", dup, ok)
	}

	// Token management + TestToken + Submit.
	if r.HasToken() {
		t.Fatal("HasToken() = true before SaveToken")
	}
	if err := r.SaveToken("github_pat_valid_test_token"); err != nil {
		t.Fatalf("SaveToken: %v", err)
	}
	if !r.HasToken() {
		t.Fatal("HasToken() = false after SaveToken")
	}
	if err := r.TestToken(context.Background()); err != nil {
		t.Fatalf("TestToken: %v", err)
	}

	res, err := r.Submit(context.Background(), rep.ID)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if !res.Created || res.IssueNumber != 55 {
		t.Fatalf("unexpected Submit result: %+v", res)
	}

	// Stored report now points to the created issue.
	recent := r.Recent(5)
	if len(recent) != 1 || recent[0].IssueNumber != 55 ||
		recent[0].IssueURL != "https://github.com/AlexGalhardo/toolsusy/issues/55" {
		t.Fatalf("Recent after Submit = %+v", recent)
	}

	// Disabling persists across restart and suppresses capture.
	if err := r.SetEnabled(false); err != nil {
		t.Fatalf("SetEnabled(false): %v", err)
	}
	if r.Enabled() {
		t.Fatal("Enabled() = true after SetEnabled(false)")
	}
	if skipped, ok := r.Record(context.Background(), errorreport.Event{
		Area:    "http",
		Message: "should be ignored while disabled",
	}); ok || skipped != nil {
		t.Fatal("Record should not capture while disabled")
	}

	reloaded, err := errorreport.New(errorreport.Config{DataDir: dir})
	if err != nil {
		t.Fatalf("reload New: %v", err)
	}
	if reloaded.Enabled() {
		t.Fatal("disabled preference did not persist across reload")
	}

	if err := r.DeleteToken(); err != nil {
		t.Fatalf("DeleteToken: %v", err)
	}
	if r.HasToken() {
		t.Fatal("HasToken() = true after DeleteToken")
	}
}

func TestReporterPanicAndPendingCrashConsumption(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := errorreport.WritePendingCrash(dir, errorreport.PendingCrash{
		Area:       "desktop",
		Target:     "render",
		Recovered:  "index out of range [3] with length 2",
		Stack:      "goroutine 1:\n/Users/alex/dev/toolsusy/internal/desktopui/app.go:88",
		AppVersion: "0.13.0",
	}); err != nil {
		t.Fatalf("WritePendingCrash: %v", err)
	}

	r, err := errorreport.New(errorreport.Config{DataDir: dir, AppVersion: "0.13.0"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	consumed, ok, err := r.ConsumePendingCrash(context.Background())
	if err != nil || !ok || consumed == nil {
		t.Fatalf("ConsumePendingCrash = (%+v, %v, %v), want recorded report", consumed, ok, err)
	}
	if !strings.Contains(consumed.Stack, "internal/desktopui/app.go:88") {
		t.Fatalf("consumed stack missing repo path: %q", consumed.Stack)
	}

	panicRep, ok := r.RecordPanic("nil pointer dereference", []byte("goroutine 2:\ninternal/jobs/worker.go:19"))
	if !ok || panicRep == nil {
		t.Fatal("RecordPanic did not record panic")
	}
	if panicRep.Area != "panic" {
		t.Fatalf("panicRep.Area = %q, want panic", panicRep.Area)
	}
}
