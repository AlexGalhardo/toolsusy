package desktopui

import (
	"strings"

	"github.com/AlexGalhardo/transylo"
)

// ChangelogNote is one item under a release section (Added, Changed, Fixed, Security).
type ChangelogNote struct {
	Kind string
	Text string
}

// ChangelogRelease is one release block parsed from CHANGELOG.md.
type ChangelogRelease struct {
	Version string
	Date    string
	Notes   []ChangelogNote
}

// LoadChangelog parses the embedded CHANGELOG.md so desktop builds always show
// the real release notes regardless of the process working directory.
func LoadChangelog() []ChangelogRelease {
	return ParseChangelog(transylo.ChangelogMarkdown, 6)
}

// ParseChangelog extracts up to maxReleases versions from Keep-a-Changelog Markdown.
func ParseChangelog(raw string, maxReleases int) []ChangelogRelease {
	var out []ChangelogRelease
	var cur *ChangelogRelease
	curKind := ""

	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "## [") {
			if cur != nil {
				out = append(out, *cur)
				if maxReleases > 0 && len(out) >= maxReleases {
					return out
				}
			}

			rest := strings.TrimPrefix(trimmed, "## [")
			ver, after, ok := strings.Cut(rest, "]")
			if !ok {
				cur = nil
				continue
			}

			date := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(after), "-"))
			cur = &ChangelogRelease{
				Version: "v" + strings.TrimPrefix(ver, "v"),
				Date:    date,
			}
			curKind = ""
			continue
		}

		if cur == nil {
			continue
		}

		if strings.HasPrefix(trimmed, "### ") {
			curKind = strings.TrimSpace(strings.TrimPrefix(trimmed, "### "))
			continue
		}

		if strings.HasPrefix(trimmed, "- ") && curKind != "" {
			text := cleanChangelogBullet(strings.TrimPrefix(trimmed, "- "))
			if text != "" && len(cur.Notes) < 8 {
				cur.Notes = append(cur.Notes, ChangelogNote{Kind: curKind, Text: text})
			}
		}
	}

	if cur != nil && (maxReleases <= 0 || len(out) < maxReleases) {
		out = append(out, *cur)
	}

	return out
}

func cleanChangelogBullet(s string) string {
	// Drop trailing commit link " ([abcdef0](https://...))"
	if idx := strings.LastIndex(s, " (["); idx > 0 {
		s = s[:idx]
	}
	// Strip bold scope prefix "**ui:** "
	if strings.HasPrefix(s, "**") {
		if end := strings.Index(s[2:], "**"); end >= 0 {
			s = strings.TrimSpace(s[2+end+2:])
		}
	}
	return strings.TrimSpace(s)
}
