package desktopui

import (
	"strings"
	"testing"
)

func TestLoadChangelogWorksFromAnyWorkingDirectory(t *testing.T) {
	// Switch into an empty temporary directory where no CHANGELOG.md exists on disk.
	t.Chdir(t.TempDir())

	releases := LoadChangelog()
	if len(releases) < 6 {
		t.Fatalf(
			"LoadChangelog() returned %d releases from temp working dir, want 6 real releases from embedded CHANGELOG.md",
			len(releases),
		)
	}

	seen := make(map[string]bool, len(releases))
	for _, r := range releases {
		if !strings.HasPrefix(r.Version, "v") || r.Date == "" || len(r.Notes) == 0 {
			t.Errorf("incomplete embedded release entry: %+v", r)
		}
		seen[r.Version] = true
	}

	if len(seen) < 6 {
		t.Errorf("expected at least 6 distinct releases from embedded CHANGELOG.md, got %+v", releases)
	}
}
