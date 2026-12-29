package errorreport_test

import (
	"regexp"
	"testing"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

func TestFingerprintStabilityAndUniqueness(t *testing.T) {
	t.Parallel()

	fp1 := errorreport.Fingerprint(
		"engine",
		"pdf-to-png",
		`2026-12-29T18:46:25.123Z ptr 0x140001a2b0 job 550e8400-e29b-41d4-a716-446655440000 failed at internal/pdf/render.go:42 in /tmp/job-111/out.png after 152ms`,
	)
	fp2 := errorreport.Fingerprint(
		"engine",
		"pdf-to-png",
		`2026-12-30T09:11:02Z ptr 0x7ff990001234 job 11111111-2222-3333-4444-555555555555 failed at internal/pdf/render.go:99 in /var/folders/ab/cd/T/job-999/out.png after 980ms`,
	)

	if fp1 != fp2 {
		t.Fatalf("fingerprints differed for volatile-only changes: %q vs %q", fp1, fp2)
	}
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(fp1) {
		t.Fatalf("fingerprint %q is not 16 lowercase hex chars", fp1)
	}

	marker := errorreport.FingerprintMarker(fp1)
	wantMarker := "<!-- toolsusy-fp:" + fp1 + " -->"
	if marker != wantMarker {
		t.Fatalf("FingerprintMarker = %q, want %q", marker, wantMarker)
	}

	fpDiffTarget := errorreport.Fingerprint("engine", "png-to-webp", "failed at internal/pdf/render.go:42")
	if fpDiffTarget == fp1 {
		t.Fatalf("different target produced colliding fingerprint %q", fpDiffTarget)
	}

	fpDiffArea := errorreport.Fingerprint("database", "pdf-to-png", "failed at internal/pdf/render.go:42")
	if fpDiffArea == fp1 {
		t.Fatalf("different area produced colliding fingerprint %q", fpDiffArea)
	}
}

func TestThrottleDailyCapsAndRollover(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	th := errorreport.NewThrottle(
		errorreport.DefaultPerFingerprintDailyCap,
		errorreport.DefaultDailyCap,
		errorreport.ThrottleState{},
		clock,
	)

	// Per-fingerprint cap: 1/day.
	if !th.Allow("fp-1") {
		t.Fatal("first fp-1 should be allowed")
	}
	if th.Allow("fp-1") {
		t.Fatal("second fp-1 on same day should be throttled")
	}

	// Installation daily cap: 5/day total across distinct fingerprints.
	for _, fp := range []string{"fp-2", "fp-3", "fp-4", "fp-5"} {
		if !th.Allow(fp) {
			t.Fatalf("%s should be allowed under daily cap", fp)
		}
	}
	if th.Allow("fp-6") {
		t.Fatal("6th distinct fingerprint on same day should be blocked by daily cap")
	}

	// Persisted state round-trip keeps the cap intact on restart.
	restarted := errorreport.NewThrottle(1, 5, th.State(), clock)
	if restarted.Allow("fp-7") {
		t.Fatal("restarted throttle should still enforce daily cap on same day")
	}

	// Next UTC day resets both per-fingerprint and daily caps.
	now = now.Add(24 * time.Hour)
	if !restarted.Allow("fp-1") {
		t.Fatal("fp-1 should be allowed again on next UTC day")
	}
}
