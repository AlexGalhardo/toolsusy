package desktop_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/desktop"
)

func claim(t *testing.T, dir string, onFocus func()) *desktop.Claim {
	t.Helper()

	c, err := desktop.ClaimDataDir(t.Context(), dir, onFocus)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func runningOrigin(t *testing.T, err error) string {
	t.Helper()

	running, ok := errors.AsType[*desktop.RunningError](err)
	if !ok {
		t.Fatalf("err = %v, want a *desktop.RunningError", err)
	}

	return running.Origin
}

// The native app and the web-view app share one database, so neither may start
// while the other holds it.
func TestAClaimedDirectoryIsClosedToBothApps(t *testing.T) {
	t.Parallel()

	dir := dataDir(t)

	var focused atomic.Int32

	c := claim(t, dir, func() { focused.Add(1) })
	t.Cleanup(c.Release)

	_, err := desktop.StartLocal(t.Context(), dir)
	origin := runningOrigin(t, err)

	if _, err := desktop.ClaimDataDir(t.Context(), dir, nil); runningOrigin(t, err) != origin {
		t.Errorf("a second claim saw another origin than %s", origin)
	}

	if !desktop.FocusRunning(t.Context(), origin) || focused.Load() != 1 {
		t.Errorf("focus request: focused %d times, want 1", focused.Load())
	}
}

// The web-view app attaches its window to whoever holds the directory, so that
// window has to say what happened.
func TestTheWebViewAppShowsThatTheNativeAppIsOpen(t *testing.T) {
	t.Parallel()

	dir := dataDir(t)
	c := claim(t, dir, nil)
	t.Cleanup(c.Release)

	session, err := desktop.Open(t.Context(), func(string) string { return "" }, desktop.OpenOptions{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}

	if session.Mode != desktop.ModeAttached {
		t.Fatalf("mode = %s, want attached", session.Mode)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, session.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(body), "already open in another window") {
		t.Errorf("page = %q", body)
	}
}

func TestANativeStartSeesARunningWebViewApp(t *testing.T) {
	t.Parallel()

	dir := dataDir(t)

	l, err := desktop.StartLocal(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { stop(t, l) })

	_, err = desktop.ClaimDataDir(t.Context(), dir, nil)
	if origin := runningOrigin(t, err); origin != l.Origin {
		t.Errorf("origin = %s, want %s", origin, l.Origin)
	}

	if desktop.FocusRunning(t.Context(), l.Origin) {
		t.Error("the web-view app has no focus request, so the caller must tell the person itself")
	}
}

// A page in a browser can reach loopback; it must not be able to raise the window.
func TestAFocusRequestNeedsTheHeader(t *testing.T) {
	t.Parallel()

	dir := dataDir(t)

	var focused atomic.Int32

	c := claim(t, dir, func() { focused.Add(1) })
	t.Cleanup(c.Release)

	_, err := desktop.ClaimDataDir(t.Context(), dir, nil)
	origin := runningOrigin(t, err)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, origin+"/focus", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden || focused.Load() != 0 {
		t.Errorf("status = %d, focused %d times", resp.StatusCode, focused.Load())
	}
}

func TestReleasingAClaimFreesTheDirectoryAndClearsDeadScratch(t *testing.T) {
	t.Parallel()

	dir := dataDir(t)

	leftover := filepath.Join(dir, "work", "job-1", "half.bin")
	if err := os.MkdirAll(filepath.Dir(leftover), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(leftover, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	first := claim(t, dir, nil)

	if _, err := os.Stat(leftover); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("scratch of an earlier run is still there: %v", err)
	}

	first.Release()

	if _, err := os.Stat(filepath.Join(dir, "desktop.lock")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("lock file left after release: %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	second, err := desktop.ClaimDataDir(ctx, dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	second.Release()
}
