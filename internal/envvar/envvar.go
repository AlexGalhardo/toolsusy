// Package envvar names the variables a person sets for the CLI, the MCP server
// and the desktop shell, and still reads the names from before the product was
// renamed from transylo and vukem-tools.
package envvar

// The variables, by what they hold.
const (
	// URL is the server to talk to.
	URL = "TOOLSUSY_URL"
	// APIKey is the key the CLI and the MCP server call it with.
	APIKey = "TOOLSUSY_API_KEY" //nolint:gosec // environment variable name, not a credential
	// Tool is the tool page the desktop window opens.
	Tool = "TOOLSUSY_TOOL"
)

var legacy = map[string][]string{ //nolint:gosec // environment variable names, not credentials
	URL:    {"TRANSYLO_URL", "VUKEM_TOOLS_URL"},
	APIKey: {"TRANSYLO_API_KEY", "VUKEM_TOOLS_API_KEY"},
	Tool:   {"TRANSYLO_TOOL", "VUKEM_TOOLS_TOOL"},
}

// Get reads name through getenv, then the names it had before the renames.
func Get(getenv func(string) string, name string) string {
	if v := getenv(name); v != "" {
		return v
	}

	for _, old := range legacy[name] {
		if v := getenv(old); v != "" {
			return v
		}
	}

	return ""
}
