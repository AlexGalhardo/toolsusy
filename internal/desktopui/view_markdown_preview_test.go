package desktopui

import "testing"

func TestMarkdownPreviewParsers(t *testing.T) {
	t.Parallel()

	if lvl, txt := parseMarkdownHeading("### Section 3"); lvl != 3 || txt != "Section 3" {
		t.Fatalf("parseMarkdownHeading = (%d, %q)", lvl, txt)
	}
	if lvl, _ := parseMarkdownHeading("#tag-not-heading"); lvl != 0 {
		t.Fatalf("expected #tag not to be heading, got level %d", lvl)
	}

	if !isMarkdownHR("---") || !isMarkdownHR("* * *") || isMarkdownHR("--") {
		t.Fatal("unexpected isMarkdownHR result")
	}

	if k, _, txt := parseMarkdownListLine("- [x] Done task"); k != "check-done" || txt != "Done task" {
		t.Fatalf("check-done parse = (%q, %q)", k, txt)
	}
	if k, _, txt := parseMarkdownListLine("- [ ] Open task"); k != "check-open" || txt != "Open task" {
		t.Fatalf("check-open parse = (%q, %q)", k, txt)
	}
	if k, m, txt := parseMarkdownListLine("2. Second item"); k != "ol" || m != "2." || txt != "Second item" {
		t.Fatalf("ol parse = (%q, %q, %q)", k, m, txt)
	}

	spans := parseMarkdownInlineSpans(
		"See **bold**, *italic*, ***both***, `code`, ~~old~~, [site](https://example.com), [[Wiki]] and #work snake_case",
	)
	kinds := map[mdSpanKind]string{}
	for _, sp := range spans {
		kinds[sp.kind] = sp.text
	}
	for wantKind, wantText := range map[mdSpanKind]string{
		mdBold:       "bold",
		mdItalic:     "italic",
		mdBoldItalic: "both",
		mdCode:       "code",
		mdStrike:     "old",
		mdLink:       "site",
		mdWikilink:   "Wiki",
		mdTag:        "#work",
	} {
		if kinds[wantKind] != wantText {
			t.Errorf("span kind %d = %q, want %q (all=%+v)", wantKind, kinds[wantKind], wantText, spans)
		}
	}
}
