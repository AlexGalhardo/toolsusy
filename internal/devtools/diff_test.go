package devtools

import (
	"slices"
	"strings"
	"testing"
)

func ops(lines []Line) []Op {
	out := make([]Op, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.Op)
	}

	return out
}

func TestLineDiffMarksOnlyWhatChanged(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		a, b string
		want []Line
	}{
		{"a\nb\nc", "a\nx\nc", []Line{{Same, "a"}, {Del, "b"}, {Add, "x"}, {Same, "c"}}},
		{"", "a", []Line{{Add, "a"}}},
		{"a", "a", []Line{{Same, "a"}}},
		{"one\ntwo\nthree", "one\n2\nthree\nfour", []Line{
			{Same, "one"}, {Del, "two"}, {Add, "2"}, {Same, "three"}, {Add, "four"},
		}},
	} {
		got, err := DiffLines(tc.a, tc.b)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("DiffLines(%q, %q) = %v, %v; want %v", tc.a, tc.b, got, err, tc.want)
		}
	}
}

// Past the table limit everything between the shared head and tail changed.
func TestLineDiffFallsBackInsteadOfBuildingAHugeTable(t *testing.T) {
	t.Parallel()

	a := "head\n" + strings.Repeat("a\nk\n", 1500) + "tail"
	b := "head\n" + strings.Repeat("b\nk\n", 1500) + "tail"

	got, err := DiffLines(a, b)
	if err != nil {
		t.Fatal(err)
	}

	counts := map[Op]int{}
	for _, op := range ops(got) {
		counts[op]++
	}

	// The last "k" is part of the shared tail.
	if counts[Same] != 3 || counts[Del] != 2999 || counts[Add] != 2999 {
		t.Errorf("counts = %v", counts)
	}
}

func TestJSONDiffIgnoresKeyOrder(t *testing.T) {
	t.Parallel()

	diff := func(a, b string) []Change { return DiffJSON(mustParse(t, a), mustParse(t, b)) }

	if got := diff(`{"a":1,"b":[1,2]}`, `{"b":[1,2],"a":1}`); len(got) != 0 {
		t.Errorf("equal documents = %v", got)
	}

	want := []Change{
		{Path: "$.a", Kind: Changed, Before: "1", After: "2"},
		{Path: "$.b", Kind: Removed, Before: "2"},
		{Path: "$.c", Kind: Added, After: "3"},
	}
	if got := diff(`{"a":1,"b":2}`, `{"a":2,"c":3}`); !slices.Equal(got, want) {
		t.Errorf("diff = %v, want %v", got, want)
	}

	want = []Change{{Path: "$[1]", Kind: Added, After: `{"k":[1,"x",null]}`}}
	if got := diff(`[1]`, `[1,{"k":[1,"x",null]}]`); !slices.Equal(got, want) {
		t.Errorf("array = %v, want %v", got, want)
	}
}

// Numbers compare by value, except integers a double cannot hold.
func TestJSONDiffTellsApartIntegersBeyondADouble(t *testing.T) {
	t.Parallel()

	got := DiffJSON(
		mustParse(t, `{"id":12345678901234567890,"n":1.10,"e":1e3,"z":-0,"big":1e21}`),
		mustParse(t, `{"id":12345678901234567891,"n":1.1,"e":1000,"z":0,"big":1E+21}`),
	)
	want := []Change{{Path: "$.id", Kind: Changed, Before: "12345678901234567890", After: "12345678901234567891"}}

	if !slices.Equal(got, want) {
		t.Errorf("diff = %v, want %v", got, want)
	}

	if got := ShowValue(mustParse(t, `[1.10,1e3,-0,1e21,1e-7]`)); got != `[1.1,1000,0,1e+21,1e-7]` {
		t.Errorf("ShowValue = %s", got)
	}
}
