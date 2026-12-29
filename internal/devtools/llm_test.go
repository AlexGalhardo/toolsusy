package devtools

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestTheTokenEstimate(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]int{
		"": 0, "日本語": 3, "1234567": 3, "abc日本": 2, "hello, world!\n  x_y 3.14": 13, "😀 ação": 2,
	} {
		if got := EstimateTokens(text); got != want {
			t.Errorf("EstimateTokens(%q) = %d, want %d", text, got, want)
		}
	}

	if EstimateTokens("hello world") != EstimateTokens("hello")+EstimateTokens("world") {
		t.Error("the estimate is not additive over words")
	}

	stats := Stats("  one two\nthree 😀 ")
	if stats.Characters != 18 || stats.Words != 4 || stats.UpperBound != int(math.Ceil(float64(stats.Tokens)*1.3)) {
		t.Errorf("stats = %+v", stats)
	}
}

func TestCostIsPerMillionTokens(t *testing.T) {
	t.Parallel()

	p := Price{Model: "m", Input: 2, Output: 10}
	if got := Cost(p, 1_000_000, 500_000, 1); got != 7 {
		t.Errorf("cost = %v", got)
	}

	if got := Cost(p, 1000, 0, 10); math.Abs(got-0.02) > 1e-12 {
		t.Errorf("cost = %v", got)
	}

	for _, price := range DefaultPrices() {
		if price.Input <= 0 || price.Output < price.Input {
			t.Errorf("price = %+v", price)
		}
	}

	for in, want := range map[float64]string{
		0: "$0.00", 7: "$7.00", 0.0095: "$0.0095", 1.2: "$1.20", 1234567.5: "$1,234,567.50", 0.00001: "$0.00",
	} {
		if got := FormatUSD(in); got != want {
			t.Errorf("FormatUSD(%v) = %s, want %s", in, got, want)
		}
	}
}

func extracted(t *testing.T, reply string) []string {
	t.Helper()

	found, err := ExtractJSON(reply)
	if err != nil {
		t.Fatal(err)
	}

	out := []string{}
	for _, f := range found {
		out = append(out, Stringify(f.Value, 0))
	}

	return out
}

func TestJSONIsFoundInFencesInProseAndWithATrailingComma(t *testing.T) {
	t.Parallel()

	reply := "Sure! Here you go:\n```json\n{\"a\": [1, 2,],}\n```\nand also {\"b\": \"}\"} inline."
	if got, want := extracted(t, reply), []string{`{"a":[1,2]}`, `{"b":"}"}`}; !slices.Equal(got, want) {
		t.Errorf("found = %q, want %q", got, want)
	}

	found, err := ExtractJSON(reply)
	if err != nil || !found[0].Repaired || found[1].Repaired {
		t.Errorf("repaired = %+v, %v", found, err)
	}

	if got := extracted(t, "no json here {oops"); len(got) != 0 {
		t.Errorf("found = %q", got)
	}

	// Repairing a trailing comma never edits the text inside a string.
	if got := extracted(t, `{"a":"x, }","b":[1,2,],}`); !slices.Equal(got, []string{`{"a":"x, }","b":[1,2]}`}) {
		t.Errorf("found = %q", got)
	}

	const doc = `{"id":12345678901234567890,"price":1.10,"zero":-0.0}`
	if got := extracted(t, "Here: "+doc+" done"); !slices.Equal(got, []string{doc}) {
		t.Errorf("digits = %q", got)
	}
}

func TestExtractingFromUnbalancedBracketsStops(t *testing.T) {
	t.Parallel()

	var refused *MessageError
	if _, err := ExtractJSON(strings.Repeat("{", 200_000)); !errors.As(err, &refused) ||
		refused.Message.Key != "brackets" {
		t.Fatalf("err = %v, want brackets", err)
	}
}

func TestMarkdownLosesItsWrapperAndKeepsItsContent(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"Here is the file:\n\n```md\n# Title\n\ntext\n```\nLet me know if you need more!": "# Title\n\ntext",
		"Sure!\n\nA\n\n\n\nB": "A\n\nB",
		"Here's the code you wanted:\r\n\r\n```js\r\nx\r\n```\r\n\r\nI hope this helps!": "x",
	} {
		if got := CleanMarkdown(in); got != want {
			t.Errorf("CleanMarkdown(%q) = %q, want %q", in, got, want)
		}
	}

	if got := CleanMarkdown("```js\nlet a\n```\ntext\n```js\nlet b\n```"); !strings.Contains(got, "text") {
		t.Errorf("two fences = %q", got)
	}
}

const openAIChat = `[{"role":"system","content":"Be brief."},{"role":"user","content":"Weather in Rio?"},` +
	`{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function",` +
	`"function":{"name":"weather","arguments":"{\"city\":\"Rio\"}"}}]},` +
	`{"role":"tool","tool_call_id":"c1","content":"28C"},{"role":"assistant","content":"It is 28C."}]`

func TestOpenAIMessagesBecomeAnthropicMessagesAndBack(t *testing.T) {
	t.Parallel()

	a, err := OpenAIToAnthropic(mustParse(t, openAIChat))
	if err != nil {
		t.Fatal(err)
	}

	const want = `{"system":"Be brief.","messages":[` +
		`{"role":"user","content":[{"type":"text","text":"Weather in Rio?"}]},` +
		`{"role":"assistant","content":[{"type":"tool_use","id":"c1","name":"weather","input":{"city":"Rio"}}]},` +
		`{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":"28C"}]},` +
		`{"role":"assistant","content":[{"type":"text","text":"It is 28C."}]}]}`
	if got := Stringify(a, 0); got != want {
		t.Errorf("anthropic = %s", got)
	}

	back, err := AnthropicToOpenAI(a)
	if err != nil {
		t.Fatal(err)
	}

	if got := Stringify(back, 0); got != openAIChat {
		t.Errorf("back = %s", got)
	}
}

func TestToolArgumentsKeepTheirDigits(t *testing.T) {
	t.Parallel()

	const args = `{"id":12345678901234567890,"p":1.10,"z":-0.0}`

	in := []any{newObject("role", "assistant", "content", nil, "tool_calls", []any{
		newObject("id", "c1", "type", "function", "function", newObject("name", "f", "arguments", args)),
	})}

	a, err := OpenAIToAnthropic(in)
	if err != nil {
		t.Fatal(err)
	}

	if got := Stringify(a, 0); !strings.Contains(got, `"input":`+args) {
		t.Errorf("anthropic = %s", got)
	}

	back, err := AnthropicToOpenAI(a)
	if err != nil {
		t.Fatal(err)
	}

	if got := Stringify(back, 0); got != Stringify(in, 0) {
		t.Errorf("back = %s", got)
	}
}

func TestBadChatInputIsReportedNotSwallowed(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		`[{"role":"assistant","tool_calls":[{"id":"x","function":{"name":"f","arguments":"{"}}]}]`: "the arguments of tool call x are not valid JSON",
		`{"a":1}`:   "expected an array of messages, or an object with a messages array",
		`[{"a":1}]`: "every message needs a role",
	} {
		if _, err := OpenAIToAnthropic(mustParse(t, in)); err == nil || err.Error() != want {
			t.Errorf("OpenAIToAnthropic(%s): %v, want %s", in, err, want)
		}
	}

	if _, err := AnthropicToOpenAI(mustParse(t, `[1]`)); err == nil ||
		err.Error() != "expected an object with a messages array" {
		t.Errorf("err = %v", err)
	}
}
