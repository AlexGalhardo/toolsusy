// Package envvar names the variables a person sets for the CLI, the MCP server
// and the desktop shell, and still reads the names from before the product was
// renamed from vukem-tools.
package envvar

// The variables, by what they hold.
const (
	// URL is the server to talk to.
	URL = "TRANSYLO_URL"
	// APIKey is the key the CLI and the MCP server call it with.
	APIKey = "TRANSYLO_API_KEY" //nolint:gosec // environment variable name, not a credential
	// Tool is the tool page the desktop window opens.
	Tool = "TRANSYLO_TOOL"
)

var legacy = map[string]string{
	URL:    "VUKEM_TOOLS_URL",
	APIKey: "VUKEM_TOOLS_API_KEY", //nolint:gosec // environment variable name, not a credential
	Tool:   "VUKEM_TOOLS_TOOL",
}

// Get reads name through getenv, then the name it had before the rename.
func Get(getenv func(string) string, name string) string {
	if v := getenv(name); v != "" {
		return v
	}

	return getenv(legacy[name])
}
