package devtools

import (
	"errors"
	"strings"
	"testing"
)

func mustParse(t *testing.T, text string) any {
	t.Helper()

	v, err := ParseJSON(text)
	if err != nil {
		t.Fatalf("ParseJSON(%q): %v", text, err)
	}

	return v
}

func TestParsingKeepsNumbersAndKeyOrder(t *testing.T) {
	t.Parallel()

	const doc = `{"id":12345678901234567890,"price":1.10,"zero":-0.0,"plain":1.5,"n":[7,1E3]}`
	if got := Stringify(mustParse(t, doc), 0); got != doc {
		t.Errorf("Stringify = %s, want %s", got, doc)
	}

	want := "{\n  \"b\": [],\n  \"a\": {},\n  \"s\": \"é\\n<>&\u2028\\u0001\"\n}"
	if got := Stringify(mustParse(t, `{"b":[],"a":{},"s":"\u00e9\n<>&\u2028\u0001"}`), 2); got != want {
		t.Errorf("Stringify = %q, want %q", got, want)
	}

	// A repeated key keeps its first place and its last value, as JSON.parse does.
	if got := Stringify(mustParse(t, `{"a":1,"b":2,"a":3}`), 0); got != `{"a":3,"b":2}` {
		t.Errorf("repeated key = %s", got)
	}
}

func TestAParseErrorPointsAtTheOffendingCharacter(t *testing.T) {
	t.Parallel()

	_, err := ParseJSON("{\"a\":1,\n \"b\":}\n" + strings.Repeat("x", 200))

	var syntax *SyntaxError
	if !errors.As(err, &syntax) || syntax.Line != 2 || syntax.Column != 6 {
		t.Fatalf("err = %#v, want line 2 column 6", err)
	}

	if syntax.Msg.String() != "Unexpected token '}'" {
		t.Errorf("message = %q", syntax.Msg)
	}

	for _, bad := range []string{`{"a":1,}`, "{'a':1}", "[01]", `{"a":1} x`, "[1,", `"abc`, "", "nul", `"\ud800"`} {
		if _, err := ParseJSON(bad); err == nil {
			t.Errorf("ParseJSON(%q) accepted it", bad)
		}
	}
}

func TestValidDocumentsOfEveryShapeParse(t *testing.T) {
	t.Parallel()

	for _, good := range []string{
		"0", `"é\u00e9\n\ud83d\ude00"`, "null", "[]", "{}", ` [1, -2.5e-3, true, false, null, {"k": []}] `,
	} {
		mustParse(t, good)
	}
}

func TestAVeryDeepNestIsAnErrorNotACrash(t *testing.T) {
	t.Parallel()

	_, err := ParseJSON(strings.Repeat("[", 100_000))

	var syntax *SyntaxError
	if !errors.As(err, &syntax) || syntax.Msg.Key != "json_deep" {
		t.Fatalf("err = %v, want nested too deeply", err)
	}
}

func TestAnInputOverTheLimitIsRefused(t *testing.T) {
	t.Parallel()

	big := `"` + strings.Repeat("a", MaxInput) + `"`

	var refused *MessageError
	if _, err := ParseJSON(big); !errors.As(err, &refused) || refused.Message.Key != "too_large" {
		t.Fatalf("err = %v, want too_large", err)
	}
}
