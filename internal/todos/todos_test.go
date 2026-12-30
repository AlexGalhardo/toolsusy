package todos

import (
	"strings"
	"testing"
)

func TestExportMarkdownAndJSON(t *testing.T) {
	t.Parallel()

	cats := []Category{
		{ID: "c1", Name: "Filmes 2027", Color: "#86abff"},
		{ID: "c2", Name: "Livros para ler", Color: "#58d391"},
	}
	items := []Item{
		{ID: "i1", CategoryID: "c1", Title: "Dune: Messiah", Priority: "high", DueDate: "2027-01-15"},
		{ID: "i2", CategoryID: "c1", Title: "The Odyssey", Priority: "medium", Completed: true},
		{ID: "i3", CategoryID: "", Title: "Buy coffee", Priority: "low"},
	}

	md := ExportMarkdown(cats, items)
	if !strings.Contains(md, "## Filmes 2027") ||
		!strings.Contains(md, "- [ ] Dune: Messiah (high) — due 2027-01-15") ||
		!strings.Contains(md, "- [x] The Odyssey") ||
		!strings.Contains(md, "## Uncategorized") {
		t.Fatalf("unexpected markdown export:\n%s", md)
	}

	raw, err := ExportJSON(cats, items)
	if err != nil || !strings.Contains(raw, "Filmes 2027") {
		t.Fatalf("ExportJSON failed: %v", err)
	}
}
