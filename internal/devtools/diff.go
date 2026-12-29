package devtools

import (
	"slices"
	"strconv"
	"strings"
)

// Op says what happened to a line.
type Op string

// The operations of a line diff.
const (
	Same Op = "same"
	Add  Op = "add"
	Del  Op = "del"
)

// Line is one line of a diff.
type Line struct {
	Op   Op
	Text string
}

// maxCells bounds the table of the line diff, which is O(n·m).
const maxCells = 4_000_000

func splitLines(s string) []string {
	if s == "" {
		return nil
	}

	return strings.Split(s, "\n")
}

// DiffLines is a line diff by longest common subsequence. Past the table limit
// everything between the shared head and tail counts as changed.
func DiffLines(a, b string) ([]Line, error) {
	if err := CheckSize(a, b); err != nil {
		return nil, err
	}

	x, y := splitLines(a), splitLines(b)

	// Trimming the shared head and tail keeps the table small for the common
	// case of a few edits in a long text.
	head := 0
	for head < len(x) && head < len(y) && x[head] == y[head] {
		head++
	}

	tail := 0
	for tail < len(x)-head && tail < len(y)-head && x[len(x)-1-tail] == y[len(y)-1-tail] {
		tail++
	}

	xm, ym := x[head:len(x)-tail], y[head:len(y)-tail]
	out := make([]Line, 0, max(len(x), len(y)))

	add := func(op Op, lines ...string) {
		for _, l := range lines {
			out = append(out, Line{Op: op, Text: l})
		}
	}

	add(Same, x[:head]...)

	if (len(xm)+1)*(len(ym)+1) > maxCells {
		add(Del, xm...)
		add(Add, ym...)
		add(Same, x[len(x)-tail:]...)

		return out, nil
	}

	w := len(ym) + 1
	t := make([]uint32, (len(xm)+1)*w)

	for i, left := range slices.Backward(xm) {
		for j, right := range slices.Backward(ym) {
			if left == right {
				t[i*w+j] = t[(i+1)*w+j+1] + 1
			} else {
				t[i*w+j] = max(t[(i+1)*w+j], t[i*w+j+1])
			}
		}
	}

	i, j := 0, 0

	for i < len(xm) && j < len(ym) {
		switch {
		case xm[i] == ym[j]:
			add(Same, xm[i])

			i++
			j++
		case t[(i+1)*w+j] >= t[i*w+j+1]:
			add(Del, xm[i])

			i++
		default:
			add(Add, ym[j])

			j++
		}
	}

	add(Del, xm[i:]...)
	add(Add, ym[j:]...)
	add(Same, x[len(x)-tail:]...)

	return out, nil
}

// ChangeKind says what happened at a path of a document.
type ChangeKind string

// The kinds of change between two documents.
const (
	Added   ChangeKind = "added"
	Removed ChangeKind = "removed"
	Changed ChangeKind = "changed"
)

// Change is one difference between two documents. Before is empty for an added
// value and After for a removed one.
type Change struct {
	Path   string
	Kind   ChangeKind
	Before string
	After  string
}

// ShowValue prints a parsed value as the diff compares it: numbers by value,
// except integers a double cannot hold, which keep their digits.
func ShowValue(value any) string { return Stringify(doubles(value, true), 0) }

// DiffJSON compares two parsed documents key by key, so a reordered object is
// not a change and a moved line is not a rewrite. Arrays compare by index.
func DiffJSON(a, b any) []Change {
	var out []Change

	diffValues(a, b, "$", &out)

	return out
}

func diffValues(a, b any, path string, out *[]Change) {
	x, xObject := a.(*Object)
	y, yObject := b.(*Object)

	if xObject && yObject {
		keys := x.Keys()

		for _, k := range y.keys {
			if _, ok := x.Get(k); !ok {
				keys = append(keys, k)
			}
		}

		for _, k := range keys {
			p := path + "." + k
			before, inA := x.Get(k)
			after, inB := y.Get(k)

			switch {
			case !inA:
				*out = append(*out, Change{Path: p, Kind: Added, After: ShowValue(after)})
			case !inB:
				*out = append(*out, Change{Path: p, Kind: Removed, Before: ShowValue(before)})
			default:
				diffValues(before, after, p, out)
			}
		}

		return
	}

	l, lList := a.([]any)
	r, rList := b.([]any)

	if lList && rList {
		for i := range max(len(l), len(r)) {
			p := path + "[" + strconv.Itoa(i) + "]"

			switch {
			case i >= len(l):
				*out = append(*out, Change{Path: p, Kind: Added, After: ShowValue(r[i])})
			case i >= len(r):
				*out = append(*out, Change{Path: p, Kind: Removed, Before: ShowValue(l[i])})
			default:
				diffValues(l[i], r[i], p, out)
			}
		}

		return
	}

	if before, after := ShowValue(a), ShowValue(b); before != after {
		*out = append(*out, Change{Path: path, Kind: Changed, Before: before, After: after})
	}
}
