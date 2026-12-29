package envvar_test

import (
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/envvar"
)

// The product was called vukem-tools before it was Transylo: a shell profile or
// an MCP client configuration written then must keep working.
func TestGetFallsBackToTheNameUsedBeforeTheRename(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, variable string
		env            map[string]string
		want           string
	}{
		{"url", envvar.URL, map[string]string{"VUKEM_TOOLS_URL": "old"}, "old"},
		{"key", envvar.APIKey, map[string]string{"VUKEM_TOOLS_API_KEY": "old"}, "old"},
		{"tool", envvar.Tool, map[string]string{"VUKEM_TOOLS_TOOL": "old"}, "old"},
		{
			"the new name wins", envvar.URL,
			map[string]string{"TRANSYLO_URL": "new", "VUKEM_TOOLS_URL": "old"},
			"new",
		},
		{"neither is set", envvar.APIKey, nil, ""},
	} {
		if got := envvar.Get(func(k string) string { return tc.env[k] }, tc.variable); got != tc.want {
			t.Errorf("%s: Get(%s) = %q, want %q", tc.name, tc.variable, got, tc.want)
		}
	}
}
