package desktop_test

import (
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/desktop"
)

func TestReleaseLabel(t *testing.T) {
	t.Parallel()

	if got := desktop.ReleaseLabel("0.7.0"); got != "v0.7.0" {
		t.Fatalf("ReleaseLabel = %s", got)
	}

	if got := desktop.ReleaseLabel("v0.7.0"); got != "v0.7.0" {
		t.Fatalf("ReleaseLabel = %s", got)
	}

	if got := desktop.ReleaseLabel(""); got != "dev" {
		t.Fatalf("ReleaseLabel = %s", got)
	}
}
