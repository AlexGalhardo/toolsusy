// Package desktop manages the desktop instance lock and release label.
package desktop

import "strings"

// ReleaseLabel is the version printed on the window. An empty build is "dev".
func ReleaseLabel(version string) string {
	version = strings.TrimSpace(version)
	if version == "" || version == "dev" {
		return "dev"
	}

	if strings.HasPrefix(version, "v") {
		return version
	}

	return "v" + version
}
