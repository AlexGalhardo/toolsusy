// Package toolsusy embeds root-level release metadata (such as CHANGELOG.md)
// so desktop binaries can display it regardless of the current working
// directory.
package toolsusy

import _ "embed"

// ChangelogMarkdown is the repository's CHANGELOG.md embedded at build time.
//
//go:embed CHANGELOG.md
var ChangelogMarkdown string
