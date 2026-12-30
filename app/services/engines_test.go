package services

import (
	"testing"
	"time"
)

func TestSharedEngineLimitsAccommodateLongestTools(t *testing.T) {
	t.Parallel()

	if engineTimeout < 30*time.Minute {
		t.Errorf("engineTimeout = %s, want at least 30m", engineTimeout)
	}

	if engineCPU < engineTimeout {
		t.Errorf("engineCPU = %s, want at least engineTimeout (%s)", engineCPU, engineTimeout)
	}
}
