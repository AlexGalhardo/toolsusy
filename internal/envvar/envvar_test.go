package envvar_test

import (
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/envvar"
)

// The product was called transylo and vukem-tools before it was Toolsusy: a
// shell profile or an MCP client configuration written then must keep working.
func TestGetFallsBackToTheNameUsedBeforeTheRename(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, variable string
		env            map[string]string
		want           string
	}{
		{"url transylo", envvar.URL, map[string]string{"TRANSYLO_URL": "mid"}, "mid"},
		{"key transylo", envvar.APIKey, map[string]string{"TRANSYLO_API_KEY": "mid"}, "mid"},
		{"tool transylo", envvar.Tool, map[string]string{"TRANSYLO_TOOL": "mid"}, "mid"},
		{"url vukem-tools", envvar.URL, map[string]string{"VUKEM_TOOLS_URL": "old"}, "old"},
		{"key vukem-tools", envvar.APIKey, map[string]string{"VUKEM_TOOLS_API_KEY": "old"}, "old"},
		{"tool vukem-tools", envvar.Tool, map[string]string{"VUKEM_TOOLS_TOOL": "old"}, "old"},
		{
			"the new name wins over transylo and vukem-tools", envvar.URL,
			map[string]string{"TOOLSUSY_URL": "new", "TRANSYLO_URL": "mid", "VUKEM_TOOLS_URL": "old"},
			"new",
		},
		{
			"transylo wins over vukem-tools", envvar.URL,
			map[string]string{"TRANSYLO_URL": "mid", "VUKEM_TOOLS_URL": "old"},
			"mid",
		},
		{"none is set", envvar.APIKey, nil, ""},
	} {
		if got := envvar.Get(func(k string) string { return tc.env[k] }, tc.variable); got != tc.want {
			t.Errorf("%s: Get(%s) = %q, want %q", tc.name, tc.variable, got, tc.want)
		}
	}
}
