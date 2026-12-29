package services

import (
	"testing"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/ffmpeg"
)

// The shared runner must not cut off the longest tool wired to it (30m video
// conversions) or kill a multi-threaded ffmpeg encode via RLIMIT_CPU before its
// wall-clock deadline elapses.
func TestSharedEngineLimitsAccommodateLongestTools(t *testing.T) {
	t.Parallel()

	if engineTimeout < 30*time.Minute {
		t.Errorf("engineTimeout = %s, want at least 30m", engineTimeout)
	}

	if engineCPU < engineTimeout {
		t.Errorf("engineCPU = %s, want at least engineTimeout (%s)", engineCPU, engineTimeout)
	}

	if want := ffmpeg.MaxThreads * engineTimeout; engineCPU < want {
		t.Errorf("engineCPU = %s, want at least %s (%d threads * %s)",
			engineCPU, want, ffmpeg.MaxThreads, engineTimeout)
	}
}
