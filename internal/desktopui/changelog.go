package desktopui

import (
	"os"
	"path/filepath"
	"strings"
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

// LoadChangelog parses CHANGELOG.md when readable from the workspace or app
// directory, falling back to the embedded release notes matching CHANGELOG.md.
func LoadChangelog() []ChangelogRelease {
	for _, candidate := range []string{"CHANGELOG.md", filepath.Join("..", "..", "CHANGELOG.md")} {
		if raw, err := os.ReadFile(candidate); err == nil {
			if parsed := ParseChangelog(string(raw), 6); len(parsed) > 0 {
				return parsed
			}
		}
	}

	return builtinChangelog()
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

func builtinChangelog() []ChangelogRelease {
	return []ChangelogRelease{
		{
			Version: "v0.10.0",
			Date:    "2026-11-22",
			Notes: []ChangelogNote{
				{Kind: "Added", Text: "Use the new logo and icon in the app and the readme"},
				{Kind: "Added", Text: "Give the desktop builds the new icon"},
				{Kind: "Fixed", Text: "Run the engines on Windows without a console of their own"},
				{Kind: "Fixed", Text: "Keep the local app running when an engine fails its probe"},
			},
		},
		{
			Version: "v0.9.0",
			Date:    "2026-11-22",
			Notes: []ChangelogNote{
				{Kind: "Added", Text: "Run the whole app in one process on SQLite in local mode"},
				{Kind: "Added", Text: "Drive every tool from the CLI and MCP through the HTTP API"},
				{Kind: "Fixed", Text: "Keep large numbers exact and report JSON errors at the bad character"},
			},
		},
		{
			Version: "v0.8.0",
			Date:    "2026-11-18",
			Notes: []ChangelogNote{
				{Kind: "Added", Text: "Document this toolbox on the static site"},
				{Kind: "Fixed", Text: "Correct the release label, auth copy, dates, and buttons"},
			},
		},
	}
}
