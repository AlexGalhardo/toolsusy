package desktopui

import (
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
	backJSON := TransformData(asYAML.Output, DataYAML, DataJSON, Indent2Spaces, true)
	if !backJSON.Valid || !strings.Contains(backJSON.Output, `"quality": 82`) {
		t.Fatalf("YAML->JSON failed: %+v", backJSON)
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
