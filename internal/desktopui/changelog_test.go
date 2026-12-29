package desktopui

import (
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

	if releases[0].Version == "" || len(releases[0].Notes) == 0 {
		t.Fatalf("first embedded release is empty: %+v", releases[0])
	}

	// Verify real versions beyond the old 3-entry hardcoded fallback are present.
	foundOld := false
	for _, r := range releases {
		if r.Version == "v0.7.0" || r.Version == "v0.6.0" || r.Version == "v0.5.0" {
			foundOld = true
			break
		}
	}
	if !foundOld {
		t.Errorf("expected real historical releases from embedded CHANGELOG.md, got %+v", releases)
	}
}
