package sysinfo

import (
	"context"
	"strings"
	"testing"
)

func TestCollectAndFormatMarkdown(t *testing.T) {
	t.Parallel()

	snap := Collect(context.Background())
	if snap.OS == "" || snap.Arch == "" || snap.CPUCores <= 0 {
		t.Fatalf("incomplete system snapshot: %+v", snap)
	}
	md := FormatMarkdown(snap)
	if !strings.Contains(md, "# System Information") || !strings.Contains(md, snap.Arch) {
		t.Fatalf("unexpected markdown report:\n%s", md)
	}
}
