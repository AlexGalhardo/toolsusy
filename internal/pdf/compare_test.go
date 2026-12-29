package pdf

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestPageReaderMatchesFormFeedSemantics(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
		want    [][]string
	}{
		{
			name:    "empty file yields one empty page",
			content: "",
			want:    [][]string{nil},
		},
		{
			name:    "single trailing form feed is trimmed",
			content: "alpha\nbeta\f",
			want:    [][]string{{"alpha", "beta"}},
		},
		{
			name:    "only form feed yields one empty page",
			content: "\f",
			want:    [][]string{nil},
		},
		{
			name:    "trailing blank lines after form feed are ignored",
			content: "alpha\f   \n\t\n",
			want:    [][]string{{"alpha"}},
		},
		{
			name:    "empty middle page is preserved",
			content: "one\f\fthree\f",
			want:    [][]string{{"one"}, nil, {"three"}},
		},
		{
			name:    "two consecutive trailing form feeds keep empty second page",
			content: "one\f\f",
			want:    [][]string{{"one"}, nil},
		},
		{
			name:    "inline form feeds on same line split cleanly",
			content: "  a  \f  b  \fc",
			want:    [][]string{{"a"}, {"b"}, {"c"}},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "doc.txt")
			if err := os.WriteFile(path, []byte(c.content), 0o600); err != nil {
				t.Fatalf("write fixture: %v", err)
			}

			r, err := openPageReader(path)
			if err != nil {
				t.Fatalf("openPageReader: %v", err)
			}

			defer func() { _ = r.close() }()

			var got [][]string

			for {
				page, ok, err := r.next()
				if err != nil {
					t.Fatalf("next: %v", err)
				}

				if !ok {
					break
				}

				got = append(got, page)
			}

			if len(got) != len(c.want) {
				t.Fatalf("got %d pages %q, want %d pages %q", len(got), got, len(c.want), c.want)
			}

			for i := range c.want {
				if !slices.Equal(got[i], c.want[i]) {
					t.Errorf("page %d = %q, want %q", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestDiffLinesReusesFlatUint16BufferWithoutBleed(t *testing.T) {
	t.Parallel()

	var buf []uint16

	// Large page first so buf grows and holds non-zero values across cells.
	largeA := make([]string, 80)
	largeB := make([]string, 80)

	for i := range largeA {
		largeA[i] = "line-" + strconv.Itoa(i)
		largeB[i] = "line-" + strconv.Itoa(i)
	}

	largeB[10] = "changed-10"

	diff, trunc := diffLines(largeA, largeB, &buf)
	if trunc {
		t.Fatal("unexpected truncation on 80-line page")
	}

	wantCap := cap(buf)
	if len(diff) != 2 || diff[0] != (diffLine{text: "line-10"}) ||
		diff[1] != (diffLine{text: "changed-10", added: true}) {
		t.Fatalf("first diff = %+v, want remove line-10 / add changed-10", diff)
	}

	// Smaller page next: must reuse the same backing array without stale cells.
	smallDiff, trunc := diffLines([]string{"a", "b", "c"}, []string{"a", "x", "c", "d"}, &buf)
	if trunc {
		t.Fatal("unexpected truncation on 3-line page")
	}

	if cap(buf) != wantCap {
		t.Errorf("lcs buffer reallocated: cap %d, want %d", cap(buf), wantCap)
	}

	wantSmall := []diffLine{
		{text: "b", added: false},
		{text: "x", added: true},
		{text: "d", added: true},
	}
	if !slices.Equal(smallDiff, wantSmall) {
		t.Errorf("small diff = %+v, want %+v", smallDiff, wantSmall)
	}
}

func TestWriteComparisonFromFilesProducesByteExactMarkdown(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	leftPath := filepath.Join(dir, "left.txt")
	rightPath := filepath.Join(dir, "right.txt")
	outPath := filepath.Join(dir, "report.md")

	if err := os.WriteFile(leftPath, []byte("Clause one\fClause two\f"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(rightPath, []byte("Clause one\fClause two amended\fAppendix\f"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := writeComparisonFromFiles(CompareRequest{
		Dir:       dir,
		LeftName:  "before.pdf",
		RightName: "after.pdf",
		Output:    outPath,
	}, leftPath, rightPath)
	if err != nil {
		t.Fatalf("writeComparisonFromFiles: %v", err)
	}

	wantRes := CompareResult{
		Pages:        3,
		ChangedPages: 2,
		Added:        2,
		Removed:      1,
		Identical:    false,
	}
	if got != wantRes {
		t.Fatalf("result = %+v, want %+v", got, wantRes)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}

	wantMarkdown := strings.Join([]string{
		"# Text comparison",
		"",
		"- Before: `before.pdf` (2 pages)",
		"- After: `after.pdf` (3 pages)",
		"",
		"This compares the **text** of the two documents, page by page. " +
			"A change to a font, a margin or a picture does not change the text, so it does not " +
			"appear here.",
		"",
		"**2 of 3 pages differ**: 1 lines removed, 2 added.",
		"",
		"## Page 2",
		"",
		"```diff",
		"- Clause two",
		"+ Clause two amended",
		"```",
		"",
		"## Page 3",
		"",
		"This page is only in `after.pdf`.",
		"",
		"```diff",
		"+ Appendix",
		"```",
		"",
	}, "\n") + "\n"

	if string(raw) != wantMarkdown {
		t.Errorf("markdown mismatch.\n--- got ---\n%s--- want ---\n%s", string(raw), wantMarkdown)
	}
}

func TestWriteComparisonFromFilesTruncatedPage(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	leftPath := filepath.Join(dir, "left.txt")
	rightPath := filepath.Join(dir, "right.txt")
	outPath := filepath.Join(dir, "report.md")

	var lb, rb strings.Builder
	for i := range maxDiffLines + 5 {
		fmt.Fprintf(&lb, "line-%d\n", i)
		fmt.Fprintf(&rb, "line-%d\n", i)
	}

	rb.WriteString("extra-line\n")

	if err := os.WriteFile(leftPath, []byte(lb.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(rightPath, []byte(rb.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := writeComparisonFromFiles(CompareRequest{
		Dir:       dir,
		LeftName:  "a.pdf",
		RightName: "b.pdf",
		Output:    outPath,
	}, leftPath, rightPath)
	if err != nil {
		t.Fatalf("writeComparisonFromFiles: %v", err)
	}

	if !got.Truncated || got.Added != 1 || got.Removed != 0 {
		t.Fatalf("result = %+v, want Truncated=true Added=1 Removed=0", got)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(raw), "compared as a set") || !strings.Contains(string(raw), "+ extra-line") {
		t.Errorf("unexpected report:\n%s", string(raw))
	}
}
