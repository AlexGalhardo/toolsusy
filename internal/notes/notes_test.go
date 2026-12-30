package notes

import (
	"strings"
	"testing"
)

func TestMarkdownRenderingTagsWikilinksAndXSSSafety(t *testing.T) {
	t.Parallel()

	md := "# Architecture\n\nLinked: [[Release checklist]] and [[API|API Spec]] #Work #go-lang\n\n- [x] Done\n- [ ] Pending\n\n<script>alert(1)</script>\n\n[bad](javascript:alert(1)) [ok](https://toolsusy.dev)"
	tags := ExtractTags(md)
	if len(tags) != 2 || tags[0] != "go-lang" || tags[1] != "work" {
		t.Fatalf("unexpected tags: %v", tags)
	}

	links := ExtractWikilinks(md)
	if len(links) != 2 || links[0] != "Release checklist" || links[1] != "API" {
		t.Fatalf("unexpected wikilinks: %v", links)
	}

	rendered := RenderMarkdownHTML(md)
	if strings.Contains(rendered, "<script>") {
		t.Fatalf("XSS script tag leaked: %s", rendered)
	}
	if strings.Contains(rendered, "javascript:") {
		t.Fatalf("XSS javascript: URL leaked: %s", rendered)
	}
	if !strings.Contains(rendered, `data-wikilink="Release checklist"`) {
		t.Fatalf("missing wikilink anchor: %s", rendered)
	}
	if !strings.Contains(rendered, `href="https://toolsusy.dev"`) {
		t.Fatalf("missing safe https link: %s", rendered)
	}
	if !strings.Contains(rendered, `<li class="task done">`) {
		t.Fatalf("missing task checkbox: %s", rendered)
	}

	n1 := Note{ID: "1", Title: "Plan", Content: "See [[Release checklist]]"}.ToView()
	n2 := Note{ID: "2", Title: "Release checklist", Content: "Ready"}.ToView()
	bl := FindBacklinks([]NoteView{n1, n2}, "Release checklist")
	if len(bl) != 1 || bl[0].ID != "1" {
		t.Fatalf("unexpected backlinks: %v", bl)
	}
}
