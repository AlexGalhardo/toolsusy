package devtools

import (
	"slices"
	"strings"
	"testing"
)

const testSchema = `{
	"type": "object",
	"required": ["name", "age"],
	"additionalProperties": false,
	"properties": {
		"name": {"type": "string", "minLength": 2},
		"age": {"type": "integer", "minimum": 0},
		"tags": {"type": "array", "items": {"$ref": "#/$defs/tag"}}
	},
	"$defs": {"tag": {"type": "string", "pattern": "^[a-z]+$"}}
}`

func issuesOf(t *testing.T, schema, instance string) []string {
	t.Helper()

	issues, err := Validate(mustParse(t, schema), mustParse(t, instance))
	if err != nil {
		t.Fatalf("Validate(%s, %s): %v", schema, instance, err)
	}

	out := make([]string, 0, len(issues))
	for _, i := range issues {
		out = append(out, i.Path+" "+i.Msg.String())
	}

	return out
}

func TestValidateReportsEachFailureWithItsPath(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, schema, instance string
		want                   []string
	}{
		{"valid", testSchema, `{"name":"Al","age":3,"tags":["a"]}`, nil},
		{"each path", testSchema, `{"name":"A","age":1.5,"tags":["OK"],"extra":1}`, []string{
			"$.name shorter than 2 characters",
			"$.age expected integer, got number",
			"$.tags[0] does not match ^[a-z]+$",
			"$.extra is not allowed",
		}},
		{"required", testSchema, `{}`, []string{"$.name is required", "$.age is required"}},
		{"oneOf both", `{"oneOf":[{"type":"integer"},{"type":"number"}]}`, `1`, []string{
			"$ matches 2 of the oneOf options, not exactly one",
		}},
		{"oneOf one", `{"oneOf":[{"type":"integer"},{"type":"number"}]}`, `1.5`, nil},
		{"decimal step 0.1", `{"multipleOf":0.1}`, `0.3`, nil},
		{"decimal step 0.01", `{"multipleOf":0.01}`, `19.99`, nil},
		{"not a multiple", `{"multipleOf":0.1}`, `0.35`, []string{"$ not a multiple of 0.1"}},
		{"not a multiple int", `{"multipleOf":3}`, `10`, []string{"$ not a multiple of 3"}},
		{"integer written with a point", `{"type":"integer"}`, `1.0`, nil},
		{"enum", `{"enum":[1,"a"]}`, `2`, []string{`$ must be one of [1,"a"]`}},
		{"enum equal number", `{"enum":[1]}`, `1.0`, nil},
		{"const", `{"const":{"a":1,"b":2}}`, `{"b":2,"a":1}`, []string{`$ must equal {"a":1,"b":2}`}},
		{"length counts characters", `{"maxLength":2}`, `"😀😀"`, nil},
		{"ranges", `{"minimum":1,"exclusiveMaximum":1}`, `1`, []string{"$ must be below 1"}},
		{"unique", `{"uniqueItems":true}`, `[1,1.0]`, []string{"$ items are not unique"}},
		{"false schema", `{"properties":{"a":false}}`, `{"a":1}`, []string{"$.a no value is allowed here"}},
		{"additional schema", `{"additionalProperties":{"type":"string"}}`, `{"a":1}`, []string{
			"$.a expected string, got integer",
		}},
		{"not", `{"not":{"type":"string"}}`, `"x"`, []string{"$ matches a schema it must not match"}},
		{"anyOf", `{"anyOf":[{"type":"string"},{"type":"null"}]}`, `1`, []string{"$ matches none of the anyOf options"}},
		// The web validator overflows the stack on these two.
		{"anyOf with a ref", `{"anyOf":[{"$ref":"#/$defs/a"}],"$defs":{"a":{"type":"string"}}}`, `"x"`, nil},
		{
			"ref under anyOf",
			`{"$defs":{"t":{"type":"string"}},"anyOf":[{"type":"array","items":{"$ref":"#/$defs/t"}}]}`,
			`["a"]`, nil,
		},
		{"unicode escape pattern", `{"pattern":"^\\u00e9$"}`, `"é"`, nil},
		{"pattern outside RE2", `{"pattern":"(?=a)a"}`, `"a"`, []string{
			"$ the pattern (?=a)a cannot be checked here",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := issuesOf(t, tc.schema, tc.instance); !slices.Equal(got, tc.want) && len(got)+len(tc.want) > 0 {
				t.Errorf("issues = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestASchemaThatCannotBeFollowedIsAnErrorNotAHang(t *testing.T) {
	t.Parallel()

	for name, schema := range map[string]string{
		"self ref":            `{"$ref":"#"}`,
		"self ref in anyOf":   `{"anyOf":[{"$ref":"#"}]}`,
		"exponential anyOf":   `{"anyOf":[{"$ref":"#"},{"$ref":"#"}]}`,
		"remote ref":          `{"$ref":"https://example.com/s.json"}`,
		"ref that is missing": `{"$ref":"#/$defs/none"}`,
	} {
		if _, err := Validate(mustParse(t, schema), mustParse(t, "1")); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestTheIssueListIsBounded(t *testing.T) {
	t.Parallel()

	issues, err := Validate(
		mustParse(t, `{"items":{"type":"string"}}`),
		mustParse(t, "["+strings.Repeat("1,", 5000)+"1]"),
	)
	if err != nil || len(issues) != MaxIssues {
		t.Fatalf("len = %d, err = %v, want %d", len(issues), err, MaxIssues)
	}
}

func TestKeywordsTheValidatorDoesNotCheckAreReported(t *testing.T) {
	t.Parallel()

	got := UnsupportedKeywords(mustParse(t, `{
		"type": "object",
		"properties": {"format": {"type": "string"}, "when": {"type": "string", "format": "email"}},
		"if": {"required": ["when"]},
		"then": {"required": ["format"]},
		"$defs": {"n": {"minProperties": 1}}
	}`))
	if want := []string{"format", "if", "minProperties", "then"}; !slices.Equal(got, want) {
		t.Errorf("UnsupportedKeywords = %q, want %q", got, want)
	}

	if got := UnsupportedKeywords(mustParse(t, `{"type":"string","minLength":1}`)); len(got) != 0 {
		t.Errorf("UnsupportedKeywords = %q, want none", got)
	}
}

func TestToolDefinitionsTheThreeShapesAndWhatIsWrongWithThem(t *testing.T) {
	t.Parallel()

	anthropic := CheckTool(mustParse(t, `{
		"name": "get_weather",
		"description": "Get the current weather for a city. Use when asked about weather.",
		"input_schema": {"type": "object", "properties": {"city": {"type": "string", "description": "City"}},
			"required": ["city"]}
	}`))
	if anthropic.Format != "anthropic" || len(anthropic.Errors) != 0 || len(anthropic.Warnings) != 0 {
		t.Errorf("anthropic = %+v", anthropic)
	}

	openai := CheckTool(mustParse(t,
		`{"type":"function","function":{"name":"bad name!","parameters":{"type":"string"}}}`))
	if openai.Format != "openai" || len(openai.Errors) != 2 {
		t.Errorf("openai = %+v", openai)
	}

	bare := CheckTool(mustParse(t, `{"name":"x","input_schema":{"type":"object","required":["a"]}}`))
	if len(bare.Errors) != 1 {
		t.Errorf("errors = %v", bare.Errors)
	}

	if got := CheckTool(mustParse(t, `[1]`)); got.Format != "unknown" || len(got.Errors) != 1 {
		t.Errorf("not an object = %+v", got)
	}

	if got := CheckTool(mustParse(t, `{"name":"x","description":"short"}`)); got.Format != "bare" ||
		len(got.Errors) != 1 || len(got.Warnings) != 1 {
		t.Errorf("no parameters = %+v", got)
	}
}
