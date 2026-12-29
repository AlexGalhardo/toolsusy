package errorreport_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

func TestStoreAppendCapReloadAndIssueUpdate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := errorreport.NewStore(dir, 50)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	baseTime := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	for i := range 60 {
		rep := errorreport.Report{
			ID:          fmt.Sprintf("rep-%02d", i),
			Fingerprint: fmt.Sprintf("00000000000000%02d", i),
			Area:        "pipeline",
			Target:      "pdf-to-png",
			Title:       fmt.Sprintf("error %d", i),
			Message:     fmt.Sprintf("boom %d", i),
			OS:          runtime.GOOS,
			Arch:        runtime.GOARCH,
			Context:     map[string]string{"step": "render"},
			OccurredAt:  baseTime.Add(time.Duration(i) * time.Minute),
		}
		if err := store.Append(rep, errorreport.ThrottleState{Day: "2026-12-29", Total: 1}); err != nil {
			t.Fatalf("Append(%d): %v", i, err)
		}
	}

	recent := store.Recent(0)
	if len(recent) != 50 {
		t.Fatalf("len(recent) = %d, want 50", len(recent))
	}
	// Newest-first ordering.
	if recent[0].ID != "rep-59" || recent[49].ID != "rep-10" {
		t.Fatalf("unexpected order: first=%s last=%s", recent[0].ID, recent[49].ID)
	}

	// Returned entries must be deep copies.
	recent[0].Context["step"] = "mutated"
	reloaded, err := errorreport.NewStore(dir, 50)
	if err != nil {
		t.Fatalf("reload NewStore: %v", err)
	}
	got, ok := reloaded.FindByID("rep-59")
	if !ok {
		t.Fatal("rep-59 not found after reload")
	}
	if got.Context["step"] != "render" {
		t.Fatalf("store was mutated through Recent copy: %v", got.Context)
	}

	submittedAt := baseTime.Add(2 * time.Hour)
	updated, found, err := reloaded.UpdateIssue(
		"rep-59",
		42,
		"https://github.com/AlexGalhardo/toolsusy/issues/42",
		submittedAt,
	)
	if err != nil || !found {
		t.Fatalf("UpdateIssue: found=%v err=%v", found, err)
	}
	if updated.IssueNumber != 42 || updated.SubmittedAt == nil {
		t.Fatalf("UpdateIssue returned incomplete report: %+v", updated)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, "telemetry_errors.json"))
		if err != nil {
			t.Fatalf("stat ledger: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("ledger perms = %o, want 0600", perm)
		}
	}
}

func TestStoreConcurrentAccess(t *testing.T) {
	t.Parallel()

	store, err := errorreport.NewStore(t.TempDir(), 20)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := range 5 {
				_ = store.Append(errorreport.Report{
					ID:          fmt.Sprintf("r-%d-%d", idx, j),
					Fingerprint: "abcdef0123456789",
					Area:        "http",
					Message:     "concurrent error",
					OccurredAt:  time.Now().UTC(),
				}, errorreport.ThrottleState{Day: "2026-12-29", Total: 1})
				_ = store.Recent(5)
			}
		}(i)
	}
	wg.Wait()

	if len(store.Recent(0)) == 0 {
		t.Fatal("expected stored reports after concurrent appends")
	}
}

func TestPendingCrashWriteAndConsume(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// No crash file initially.
	none, err := errorreport.ConsumePendingCrash(dir)
	if err != nil || none != nil {
		t.Fatalf("initial ConsumePendingCrash = (%v, %v), want (nil, nil)", none, err)
	}

	err = errorreport.WritePendingCrash(dir, errorreport.PendingCrash{
		Area:       "desktop",
		Target:     "ui",
		Recovered:  `panic reading C:\Users\Alice\secret.pdf with token ghp_secretToken123456`,
		Stack:      "goroutine 1:\n/Users/alex/dev/toolsusy/internal/jobs/worker.go:42\nBearer mySecretJWT",
		AppVersion: "0.13.0",
	})
	if err != nil {
		t.Fatalf("WritePendingCrash: %v", err)
	}

	// Verify raw file on disk is already sanitized.
	rawBytes, err := os.ReadFile(filepath.Join(dir, "telemetry_pending_crash.json"))
	if err != nil {
		t.Fatalf("read pending crash file: %v", err)
	}
	raw := string(rawBytes)
	for _, forbidden := range []string{"Alice", "ghp_secretToken123456", "mySecretJWT", "/Users/alex/"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("pending crash file on disk leaked %q:\n%s", forbidden, raw)
		}
	}
	if !strings.Contains(raw, "internal/jobs/worker.go:42") {
		t.Fatalf("pending crash lost relative repo path:\n%s", raw)
	}

	crash, err := errorreport.ConsumePendingCrash(dir)
	if err != nil || crash == nil {
		t.Fatalf("ConsumePendingCrash = (%v, %v), want non-nil crash", crash, err)
	}
	if crash.Area != "desktop" || crash.AppVersion != "0.13.0" {
		t.Fatalf("unexpected crash metadata: %+v", crash)
	}

	// Consuming a second time returns nil because the file was removed.
	again, err := errorreport.ConsumePendingCrash(dir)
	if err != nil || again != nil {
		t.Fatalf("second ConsumePendingCrash = (%v, %v), want (nil, nil)", again, err)
	}
}
