package dataconvert

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
)

func yamlToJSON(t *testing.T, in string) Result {
	t.Helper()

	r := Transform(in, YAML, JSON, IndentMinified, false)
	if !r.Valid {
		t.Fatalf("YAML %q refused: %s", in, r.Detail)
	}

	return r
}

func warningKeys(msgs []devtools.Message) []string {
	keys := make([]string, len(msgs))
	for i, m := range msgs {
		keys[i] = m.Key
	}

	return keys
}

func TestReadingYAML(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{
			"comments, quotes, flow values and a sequence at its key's indent",
			"# top\nname: demo  # trailing\nitems:\n- 1\n- \"two\"\nflow: [1, 2]\nobj: {\"a\": 1}\n",
			`{"name":"demo","items":[1,"two"],"flow":[1,2],"obj":{"a":1}}`,
		},
		{
			"numbers keep their digits",
			"id: 12345678901234567890\nbig: 123456789012345678901234567890\nprice: 1.10\nzero: -0.0\ne: 1E+3\n",
			`{"id":12345678901234567890,"big":123456789012345678901234567890,"price":1.10,"zero":-0.0,"e":1E+3}`,
		},
		{
			"spellings JSON lacks keep their value",
			"[+5, .5, -.5, 5., +.5e2, 0x1F, 0o17, 0b11, 0xFFFFFFFFFFFFFFFF]",
			`[5,0.5,-0.5,5,0.5e2,31,15,3,18446744073709551615]`,
		},
		{"block scalars", "a: |\n  one\n  two\nb: >-\n  three\n  four\n", `{"a":"one\ntwo\n","b":"three four"}`},
		{"scalar keys", "1: a\ntrue: b\n2024-01-01: c\n", `{"1":"a","true":"b","2024-01-01":"c"}`},
		{"a quoted merge key is a key", `"<<": x`, `{"<<":"x"}`},
		{"a document marker", "---\na: 1\n---\n", `{"a":1}`},
		{"empty", "# nothing here\n", `null`},
		{"a scalar", "just text", `"just text"`},
		{"an empty value", "a:\nb: []\nc: {}\n", `{"a":null,"b":[],"c":{}}`},
	} {
		if got := yamlToJSON(t, tc.in).Output; got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}

	got := yamlToJSON(t, "[true, False, null, ~, '', \"1\", yes, on, 2024-01-01, 1:30, 1.2.3]").Output
	if want := `[true,false,null,null,"","1","yes","on","2024-01-01","1:30","1.2.3"]`; got != want {
		t.Errorf("types = %s, want %s", got, want)
	}
}

func TestAliasesAreWrittenOutAndCommentsReported(t *testing.T) {
	r := yamlToJSON(t, "base: &b {a: 1}\ncopy: *b\nlist: [*b, *b]\n")
	if want := `{"base":{"a":1},"copy":{"a":1},"list":[{"a":1},{"a":1}]}`; r.Output != want {
		t.Errorf("output = %s", r.Output)
	}

	if want := []string{WarnYAMLAliases}; !slices.Equal(warningKeys(r.Warnings), want) {
		t.Errorf("warnings = %v", r.Warnings)
	}

	if r := yamlToJSON(t, "a: 1 # why\n"); !slices.Equal(warningKeys(r.Warnings), []string{WarnYAMLComments}) {
		t.Errorf("warnings = %v", r.Warnings)
	}
}

// An alias bomb is a few lines that name a billion values.
func aliasBomb() string {
	var b strings.Builder

	b.WriteString("a0: &a0 [x,x,x,x,x,x,x,x,x,x]\n")

	for i := 1; i < 10; i++ {
		prev := "*a" + strconv.Itoa(i-1)
		name := "a" + strconv.Itoa(i)
		b.WriteString(name + ": &" + name + " [" + strings.Repeat(prev+",", 9) + prev + "]\n")
	}

	return b.String()
}

func TestYAMLThatCannotBeReadFaithfullyIsRefused(t *testing.T) {
	deepAlias := "a: &a " + strings.Repeat("[", 60) + strings.Repeat("]", 60) + "\nb: " +
		strings.Repeat("[", 60) + "*a" + strings.Repeat("]", 60)

	for _, c := range []struct{ name, in, detail string }{
		{"alias bomb", aliasBomb(), "aliases"},
		{"repeated long alias", "a: &a " + strings.Repeat("x", 100_000) + "\nb: [" + strings.Repeat("*a,", 200) + "]", "aliases"},
		{"alias to itself", "a: &x [*x]", "itself"},
		{"unknown alias", "a: *nope", "nope"},
		{"deep block", strings.Repeat("- ", 200) + "1", "levels"},
		{"deep flow", strings.Repeat("[", 20_000), "levels"},
		{"deep through an alias", deepAlias, "levels"},
		{"merge key", "b: &b {a: 1}\nc:\n  <<: *b\n", "merge"},
		{"custom tag", "a: !Ref name", "tag"},
		{"explicit tag", "a: !!binary aGk=", "tag"},
		{"tagged map", "a: !Foo {b: 1}", "tag"},
		{"two documents", "a: 1\n---\nb: 2\n", "one document"},
		{"repeated key", "a: 1\na: 2\n", "twice"},
		{"keys that become one", "1: a\n\"1\": b\n", "twice"},
		{"list as a key", "? [a]\n: b\n", "key"},
		{"null key", "~: b\n", "key"},
		{"infinity", "a: .inf", "JSON"},
		{"not a number", "a: .nan", "JSON"},
		{"leading zero", "zip: 007", "leading zero"},
		{"leading zero float", "v: 00.5", "leading zero"},
		{"digit separators", "n: 1_000", "quote"},
		{"bad indentation", "a: b\n c: d", "mapping values"},
		{"oversized", strings.Repeat("a", maxDataInput+1), "over"},
	} {
		r := Transform(c.in, YAML, JSON, Indent2Spaces, false)
		if r.Valid || r.Output != "" || !strings.Contains(r.Detail, c.detail) {
			t.Errorf("%s: valid=%v detail=%q output=%.80q", c.name, r.Valid, r.Detail, r.Output)
		}
	}

	if r := Transform("a: 1\nb: 2\nb: 3\n", YAML, JSON, Indent2Spaces, false); r.Line != 3 {
		t.Errorf("repeated key reported at line %d", r.Line)
	}

	if r := Transform("a: b\n c: d", YAML, JSON, Indent2Spaces, false); r.Line != 2 {
		t.Errorf("syntax error reported at line %d", r.Line)
	}
}

// Whatever the writer writes, the reader reads back unchanged.
func TestYAMLRoundTrip(t *testing.T) {
	texts := []string{
		"", " ", "a", "a b", "true", "No", "off", "null", "~", "<<", "007", "1", "1.10", "1e3", "+5", ".5", "0x1F",
		"1_000", ".inf", "-.Inf", ".nan", "2024-01-01", "1:30", "- x", "x: y", "a #b", "[1]", "{a: 1}", "&a", "*a",
		"!t", "|", ">", "%", "@", "`", "\"", "'", "\\", "a\nb", "a\tb", "a\r\nb", "é 😀", "\u0085\u2028\ufeff",
		"\x00\x1f\x7f",
	}

	items := make([]string, 0, len(texts))
	for _, s := range texts {
		items = append(items, "{"+jsonString(s)+":"+jsonString(s)+"}")
	}

	doc := `{"texts":[` + strings.Join(items, ",") +
		`],"n":[12345678901234567890,1.10,-0.0,1E3,0],"b":[true,false,null],"e":[[],{}]}`

	asYAML := converted(t, doc, YAML).Output
	if got := yamlToJSON(t, asYAML).Output; got != doc {
		t.Errorf("round trip through:\n%s\ngot  %s\nwant %s", asYAML, got, doc)
	}

	if r := yamlToJSON(
		t,
		converted(t, DefaultSampleJSON, YAML).Output,
	); !strings.Contains(
		r.Output,
		`"parallel":6`,
	) {
		t.Errorf("sample = %s", r.Output)
	}
}
