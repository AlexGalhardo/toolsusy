package devtools

import "testing"

func TestEvalRegexGroupsAndReplace(t *testing.T) {
	t.Parallel()

	res, err := EvalRegex(
		`(?P<user>[a-z0-9._-]+)@(?P<domain>[a-z0-9.-]+\.[a-z]{2,})`,
		"Contact alex@toolsusy.dev or support@doclip.app.",
		"gi",
		"${user} [at] ${domain}",
		true,
	)
	if err != nil {
		t.Fatalf("EvalRegex: %v", err)
	}
	if res.MatchCount != 2 {
		t.Fatalf("expected 2 matches, got %d", res.MatchCount)
	}
	if res.Matches[0].Groups[1].Name != "user" || res.Matches[0].Groups[1].Value != "alex" {
		t.Fatalf("unexpected group 1: %+v", res.Matches[0].Groups)
	}
	if res.Replaced != "Contact alex [at] toolsusy.dev or support [at] doclip.app." {
		t.Fatalf("unexpected replacement: %q", res.Replaced)
	}
}
