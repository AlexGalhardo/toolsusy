package desktopui

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/desktop"
)

func closeBackend(t *testing.T, b *Backend) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := b.Close(ctx); err != nil {
		t.Errorf("close: %v", err)
	}
}

// One database, one process: a second desktop app instance must not open the
// same data directory beside an active one.
func TestTheNativeBackendHoldsTheInstanceLock(t *testing.T) {
	dir := dataDirFor(t)
	opts := BackendOptions{DataDir: dir, FastHash: true}

	first, err := OpenBackend(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}

	focused := make(chan struct{}, 1)
	first.OnFocusRequest(func() { focused <- struct{}{} })

	_, err = OpenBackend(t.Context(), opts)

	running, ok := errors.AsType[*desktop.RunningError](err)
	if !ok {
		t.Fatalf("second native start: err = %v, want *desktop.RunningError", err)
	}

	if !desktop.FocusRunning(t.Context(), running.Origin) {
		t.Fatal("the running native app did not accept the focus request")
	}

	select {
	case <-focused:
	case <-time.After(5 * time.Second):
		t.Fatal("the focus handler never ran")
	}

	if _, err := desktop.ClaimDataDir(t.Context(), dir, nil); !errors.As(err, new(*desktop.RunningError)) {
		t.Errorf("direct ClaimDataDir while open: err = %v, want *desktop.RunningError", err)
	}

	closeBackend(t, first)

	again, err := OpenBackend(t.Context(), opts)
	if err != nil {
		t.Fatalf("open after close: %v", err)
	}

	closeBackend(t, again)
}

func TestTheNativeBackendRefusesAClaimedDirectory(t *testing.T) {
	dir := dataDirFor(t)

	holder, err := desktop.ClaimDataDir(t.Context(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := OpenBackend(
		t.Context(),
		BackendOptions{DataDir: dir, FastHash: true},
	); !errors.As(
		err,
		new(*desktop.RunningError),
	) {
		holder.Release()
		t.Fatalf("err = %v, want *desktop.RunningError", err)
	}

	holder.Release()

	opened, err := OpenBackend(t.Context(), BackendOptions{DataDir: dir, FastHash: true})
	if err != nil {
		t.Fatalf("open after claim release: %v", err)
	}

	closeBackend(t, opened)
}
