package desktopui

import (
	"fmt"
	"strings"
	"testing"
)

func TestTransformDataJSONFormatValidateAndSort(t *testing.T) {
	res := TransformData(DefaultSampleJSON, DataJSON, DataJSON, Indent2Spaces, true)
	if !res.Valid {
		t.Fatalf("expected valid JSON, got error: %s (%s)", res.Summary, res.Detail)
	}

	// Sorted keys puts "files" before "options" before "parallel" before "tool".
	idxFiles := strings.Index(res.Output, `"files"`)
	idxTool := strings.Index(res.Output, `"tool"`)
	if idxFiles < 0 || idxTool < 0 || idxFiles > idxTool {
		t.Errorf("expected sorted keys (files before tool), got:\n%s", res.Output)
	}

	// Minified output has no newlines.
	mini := TransformData(DefaultSampleJSON, DataJSON, DataJSON, IndentMinified, false)
	if !mini.Valid || strings.Contains(mini.Output, "\n") {
		t.Errorf("expected single-line minified JSON, got valid=%v out=%q", mini.Valid, mini.Output)
	}

	// Invalid JSON reports exact line and column of the offending token.
	bad := "{\n  \"a\": 1,\n  \"b\": 2,\n}"
	errRes := TransformData(bad, DataJSON, DataJSON, Indent2Spaces, false)
	if errRes.Valid {
		t.Fatal("expected trailing-comma JSON to fail validation")
	}
	if errRes.Line != 3 || errRes.Column != 9 {
		t.Errorf("expected error at line 3 col 9 (trailing comma), got line=%d col=%d (%s)", errRes.Line, errRes.Column, errRes.Summary)
	}
}

func TestTransformDataJSONYAMLCsvXMLRoundTrips(t *testing.T) {
	// JSON -> YAML -> JSON
	asYAML := TransformData(DefaultSampleJSON, DataJSON, DataYAML, Indent2Spaces, false)
	if !asYAML.Valid || !strings.Contains(asYAML.Output, "tool: image-convert") {
		t.Fatalf("JSON->YAML failed: %+v", asYAML)
	}
	// Reading YAML waits for an approved library: a hand-written reader
	// converted some documents wrongly without saying so.
	backJSON := TransformData(asYAML.Output, DataYAML, DataJSON, Indent2Spaces, true)
	if backJSON.Valid || backJSON.Output != "" || !strings.Contains(backJSON.Detail, "not available") {
		t.Fatalf("YAML input must be refused: %+v", backJSON)
	}

	// CSV -> JSON -> CSV
	csvIn := "name,format,quality\nharbor.png,webp,82\nsky.jpg,avif,60"
	csvToJSON := TransformData(csvIn, DataCSV, DataJSON, Indent2Spaces, false)
	if !csvToJSON.Valid || !strings.Contains(csvToJSON.Output, `"harbor.png"`) {
		t.Fatalf("CSV->JSON failed: %+v", csvToJSON)
	}
	jsonToCSV := TransformData(csvToJSON.Output, DataJSON, DataCSV, Indent2Spaces, false)
	if !jsonToCSV.Valid || !strings.Contains(jsonToCSV.Output, "harbor.png,webp,82") {
		t.Fatalf("JSON->CSV failed: %+v", jsonToCSV)
	}

	// JSON -> XML -> JSON
	asXML := TransformData(DefaultSampleJSON, DataJSON, DataXML, Indent2Spaces, false)
	if !asXML.Valid || !strings.Contains(asXML.Output, "<tool>image-convert</tool>") {
		t.Fatalf("JSON->XML failed: %+v", asXML)
	}
	xmlToJSON := TransformData(asXML.Output, DataXML, DataJSON, Indent2Spaces, false)
	if !xmlToJSON.Valid || !strings.Contains(xmlToJSON.Output, `"image-convert"`) {
		t.Fatalf("XML->JSON failed: %+v", xmlToJSON)
	}

	// XML DOCTYPE is refused for security.
	doctype := `<!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><root>&xxe;</root>`
	if r := TransformData(doctype, DataXML, DataJSON, Indent2Spaces, false); r.Valid {
		t.Fatal("expected XML DOCTYPE to be rejected")
	}
}

func converted(t *testing.T, input string, from, to DataFormat) DataTransformResult {
	t.Helper()

	r := TransformData(input, from, to, Indent2Spaces, false)
	if !r.Valid {
		t.Fatalf("%s to %s of %q: %s (%s)", from, to, input, r.Summary, r.Detail)
	}

	return r
}

func minified(t *testing.T, input string, from DataFormat) string {
	t.Helper()

	r := TransformData(input, from, DataJSON, IndentMinified, false)
	if !r.Valid {
		t.Fatalf("%s of %q: %s (%s)", from, input, r.Summary, r.Detail)
	}

	return r.Output
}

// The cases of resources/js/lib/dev/exact.test.ts: no digit may change.
func TestNumbersKeepEveryDigit(t *testing.T) {
	const doc = `{"id":12345678901234567890,"price":1.10,"zero":-0.0,"plain":1.5,"n":[7,1E3]}`

	for _, sorted := range []bool{false, true} {
		r := TransformData(doc, DataJSON, DataJSON, IndentMinified, sorted)
		if !r.Valid || !strings.Contains(r.Output, "12345678901234567890") || !strings.Contains(r.Output, "1.10") {
			t.Errorf("sorted=%v: %q", sorted, r.Output)
		}
	}

	yaml := converted(t, doc, DataJSON, DataYAML).Output
	for _, want := range []string{"id: 12345678901234567890\n", "price: 1.10\n", "zero: -0.0\n"} {
		if !strings.Contains(yaml, want) {
			t.Errorf("YAML lacks %q:\n%s", want, yaml)
		}
	}

	csv := converted(t, `[{"id":12345678901234567890,"price":1.10,"zero":-0.0}]`, DataJSON, DataCSV)
	if csv.Output != "id,price,zero\n12345678901234567890,1.10,-0.0" || csv.Formulas != 0 {
		t.Errorf("CSV = %q, formulas %d", csv.Output, csv.Formulas)
	}
}

// Formatting copies what was written: escapes, dates and even repeated keys.
func TestFormattingJSONChangesNothingButSpace(t *testing.T) {
	const doc = `{"k":"a\u00e9\n\"q<>&","d":"2026-10-18T09:00:00Z","x":1,"x":2,"s":"\ud800"}`

	r := TransformData(doc, DataJSON, DataJSON, IndentMinified, false)
	if !r.Valid || r.Output != doc {
		t.Fatalf("got %q (%s)", r.Output, r.Detail)
	}
}

func TestDataThatCannotBeConvertedFaithfullyIsRefused(t *testing.T) {
	cases := []struct {
		name, input string
		from, to    DataFormat
		detail      string
	}{
		{"repeated key", `{"a":1,"a":2}`, DataJSON, DataYAML, "twice"},
		{"half a surrogate", `{"a":"\ud800"}`, DataJSON, DataYAML, "surrogate"},
		{"invalid UTF-8", "{\"a\":\"\xff\"}", DataJSON, DataYAML, "UTF-8"},
		{"YAML anchors", "a: &x 1\nb: *x", DataYAML, DataJSON, "not available"},
		{"YAML block scalar", "a: |\n  text", DataYAML, DataJSON, "not available"},
		{"ragged CSV row", "a,b\n1,2,3", DataCSV, DataJSON, "3 values"},
		{"repeated CSV column", "a,a\n1,2", DataCSV, DataJSON, "twice"},
		{"unclosed CSV quote", "a,b\n\"1,2", DataCSV, DataJSON, "never closed"},
		{"quote inside a CSV field", "a,b\nx\"y,2", DataCSV, DataJSON, "quote"},
		{"text after a CSV quote", "a,b\n\"x\"y,2", DataCSV, DataJSON, "closing quote"},
		{"DOCTYPE", `<!DOCTYPE a [<!ENTITY x "y">]><a/>`, DataXML, DataJSON, "DOCTYPE"},
		{"unknown entity", "<a>&nbsp;</a>", DataXML, DataJSON, "entity"},
		{"mismatched tags", "<a><b></a></b>", DataXML, DataJSON, "closes no open"},
		{"two roots", "<a/><b/>", DataXML, DataJSON, "one root"},
		{"text after the root", "<a/>tail", DataXML, DataJSON, "outside"},
		{"repeated attribute", `<a x="1" x="2"/>`, DataXML, DataJSON, "twice"},
		{"mixed content", "<p>a <b>b</b> c</p>", DataXML, DataJSON, "mixes"},
		{"interleaved elements", "<a><x/><y/><x/></a>", DataXML, DataJSON, "order"},
		{"deep XML", strings.Repeat("<a>", 200) + strings.Repeat("</a>", 200), DataXML, DataJSON, "levels"},
		{"deep JSON", strings.Repeat("[", 100_000), DataJSON, DataYAML, "levels"},
		{"key that is no XML name", `{"a b":1}`, DataJSON, DataXML, "element name"},
		{"list inside a list", `{"a":[[1],[2]]}`, DataJSON, DataXML, "list inside a list"},
		{"object in an attribute", `{"a":{"@x":{}}}`, DataJSON, DataXML, "single value"},
		{"character XML lacks", `{"a":"\u0000"}`, DataJSON, DataXML, "U+0000"},
		{"merge key", `{"<<":{"a":1}}`, DataJSON, DataYAML, "merge key"},
		{"CSV of a scalar", `7`, DataJSON, DataCSV, "list of objects"},
		{"oversized input", strings.Repeat("a", maxDataInput+1), DataCSV, DataJSON, "over"},
	}

	for _, c := range cases {
		r := TransformData(c.input, c.from, c.to, Indent2Spaces, false)
		if r.Valid || r.Output != "" || !strings.Contains(r.Detail, c.detail) {
			t.Errorf("%s: valid=%v detail=%q output=%.80q", c.name, r.Valid, r.Detail, r.Output)
		}
	}

	if r := TransformData("{\n \"a\": {\"b\":1,\"b\":2}}", DataJSON, DataXML, Indent2Spaces, false); r.Line != 2 {
		t.Errorf("repeated key reported at line %d", r.Line)
	}
}

// Depth and repetition multiply the output; none of it may be built past the limit.
func TestTheOutputIsBounded(t *testing.T) {
	deep := strings.Repeat("[", maxDataDepth) + strings.Repeat("1,", 60_000) + "1" + strings.Repeat("]", maxDataDepth)
	long := `{"r":{"` + strings.Repeat("k", 100_000) + `":[` + strings.Repeat("1,", 1000) + `1]}}`

	var wide strings.Builder
	wide.WriteString("[")
	for i := range 2000 {
		fmt.Fprintf(&wide, `{"k%d":1},`, i)
	}
	wide.WriteString("{}]")

	for name, c := range map[string]struct {
		input string
		to    DataFormat
	}{
		"deep JSON":  {deep, DataJSON},
		"deep YAML":  {deep, DataYAML},
		"long names": {long, DataXML},
		"wide table": {wide.String(), DataCSV},
	} {
		r := TransformData(c.input, DataJSON, c.to, Indent4Spaces, false)
		if r.Valid || r.Output != "" {
			t.Errorf("%s: valid with %d bytes", name, len(r.Output))
		}
	}
}

func TestCSVKeepsQuotesBreaksAndEmptyCells(t *testing.T) {
	const doc = `[{"a":"x,y","b":"say \"hi\"","c":"line\r\nbreak"},{"a":" padded ","b":"","c":"z"}]`

	csv := converted(t, doc, DataJSON, DataCSV).Output
	if got := minified(t, csv, DataCSV); got != doc {
		t.Errorf("round trip = %s", got)
	}

	one := converted(t, `[{"a":""},{"a":"x"},{"a":""}]`, DataJSON, DataCSV).Output
	if got := minified(t, one, DataCSV); got != `[{"a":""},{"a":"x"},{"a":""}]` {
		t.Errorf("one column = %s from %q", got, one)
	}

	if got := minified(t, "\ufeffa,b\r\n1,2\r\n\r\n", DataCSV); got != `[{"a":"1","b":"2"}]` {
		t.Errorf("BOM and trailing blank line = %s", got)
	}

	r := converted(t, `[{"a":null},{"b":{"c":1}}]`, DataJSON, DataCSV)
	if len(r.Warnings) != 3 {
		t.Errorf("warnings = %q", r.Warnings)
	}
}

func TestSpreadsheetFormulasAreReportedAndPrefixedOnlyOnRequest(t *testing.T) {
	const doc = `[{"=h":"=1+1","plus":"+SUM(A1)","minus":"-2+3","at":"@x","tab":"\tx","num":"-5","dec":"+3.5"}]`

	plain := converted(t, doc, DataJSON, DataCSV)
	if plain.Formulas != 6 || strings.Contains(plain.Output, "'") {
		t.Errorf("formulas = %d, output %q", plain.Formulas, plain.Output)
	}

	safe := transform(doc, DataJSON, DataCSV, dataOptions{safeCSV: true})
	want := "'=h,plus,minus,at,tab,num,dec\n'=1+1,'+SUM(A1),'-2+3,'@x,'\tx,-5,+3.5"

	if !safe.Valid || safe.Output != want {
		t.Errorf("safe = %q, want %q (%s)", safe.Output, want, safe.Detail)
	}
}

func TestXMLKeepsAttributesTextPrefixesAndWhitespace(t *testing.T) {
	const doc = `{"a:root":{"@xmlns:a":"urn:x","@id":"7 \"q\"\n","item":[{"@k":"a","#text":"one"},"two"],` +
		`"other":"x & <y>","space":"  keep\r\n  ","empty":""}}`

	xml := converted(t, doc, DataJSON, DataXML).Output
	if got := minified(t, xml, DataXML); got != doc {
		t.Errorf("round trip:\n%s\nfrom\n%s", got, xml)
	}

	if got := minified(t, `<?xml version="1.0"?><a><!-- c --><b><![CDATA[<x>]]></b></a>`, DataXML); got != `{"a":{"b":"<x>"}}` {
		t.Errorf("got %s", got)
	}

	if r := converted(t, `{"a":{"n":1,"list":[]}}`, DataJSON, DataXML); len(r.Warnings) != 1 || !strings.Contains(r.Output, "<list/>") {
		t.Errorf("warnings = %q, output %q", r.Warnings, r.Output)
	}
}

func TestYAMLQuotesWhatAReaderWouldTakeForSomethingElse(t *testing.T) {
	got := converted(t,
		`{"yes":"no","d":"2026-10-18","v":"1.0","t":"a: b # c","k k":["true",null,"x",{}],"c":"\u0085"}`,
		DataJSON, DataYAML).Output
	want := `"yes": "no"
d: "2026-10-18"
v: "1.0"
t: "a: b # c"
"k k":
  - "true"
  - null
  - x
  - {}
c: "\u0085"`

	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
