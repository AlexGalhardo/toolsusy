package pdf

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

// CompareRequest is one comparison.
type CompareRequest struct {
	Dir string
	// Left and Right are the two documents, "before" and "after".
	Left, Right string
	// LeftName and RightName are what to call them in the report. They are
	// the uploads' own names, so the report says "contract-v1.pdf" rather
	// than "the left document".
	LeftName, RightName string
	// Output is the Markdown report.
	Output string
}

// CompareResult is the summary of a comparison.
type CompareResult struct {
	// Pages is how many pages were compared, which is the longer document's
	// page count.
	Pages int
	// ChangedPages is how many pages differ.
	ChangedPages int
	// Added and Removed are line counts across the whole document.
	Added, Removed int
	// Identical reports whether the two documents' text is the same
	// everywhere.
	Identical bool
	// Truncated reports whether a page was too long to align line by line
	// and was compared as a set of lines instead. The report says so on the
	// page it happened to, because a reader has to know the diff on that
	// page is coarser.
	Truncated bool
}

// maxDiffLines is how many lines a page may have and still be aligned line by
// line.
//
// The alignment is a longest-common-subsequence walk, which costs one uint16
// cell per pair of lines: 2000 by 2000 is four million cells (~8 MiB, reused
// across pages), which is the most this service will spend on one page. Past
// that the page is compared as two sets of lines, which still finds every
// addition and removal and only loses the ability to say a line moved.
const maxDiffLines = 2000

// maxComparePages caps a comparison. Two thousand pages of text diff is a
// report nobody reads, and the pair of documents is streamed a page at a time
// either way.
const maxComparePages = 2000

// Compare writes a page-aligned text difference between two documents.
//
// It is a text comparison and the report says so in its first line. The
// honest limit is that two documents whose text is identical and whose layout
// differs — a different font, a different margin, an image replaced — come
// out as identical here, because `pdftotext` reports text. ROADMAP S6.5 took
// this deliberately as the part worth having: a text diff answers "what
// changed in the contract", which is the question people actually ask, and a
// pixel diff is a later addition rather than a prerequisite.
func (e *Engines) Compare(ctx context.Context, req CompareRequest) (CompareResult, error) {
	leftPath, err := e.extractCompareText(ctx, req.Dir, req.Left, "left")
	if err != nil {
		return CompareResult{}, err
	}

	defer func() { _ = os.Remove(leftPath) }()

	rightPath, err := e.extractCompareText(ctx, req.Dir, req.Right, "right")
	if err != nil {
		return CompareResult{}, err
	}

	defer func() { _ = os.Remove(rightPath) }()

	return writeComparisonFromFiles(req, leftPath, rightPath)
}

// extractCompareText validates one document and extracts its text to a
// temporary file in dir. The caller is responsible for removing the returned
// file.
func (e *Engines) extractCompareText(ctx context.Context, dir, path, side string) (string, error) {
	doc, err := e.Inspect(ctx, dir, path)
	if err != nil {
		return "", fmt.Errorf("pdf: the %s document: %w", side, err)
	}

	if doc.Count > maxComparePages {
		return "", &TooManyPagesError{Pages: doc.Count, Limit: maxComparePages}
	}

	text, err := os.CreateTemp(dir, "compare-"+side+"-*.txt")
	if err != nil {
		return "", fmt.Errorf("pdf: create a text file: %w", err)
	}

	name := text.Name()
	// Close before pdftotext runs. On Windows a file this process still holds
	// open cannot be replaced or removed by the subprocess.
	if err := text.Close(); err != nil {
		_ = os.Remove(name)

		return "", fmt.Errorf("pdf: close a text file: %w", err)
	}

	err = e.ExtractText(ctx, TextRequest{
		Dir:         dir,
		Input:       path,
		Output:      name,
		Layout:      true,
		SourcePages: doc.Count,
	})
	if err != nil {
		_ = os.Remove(name)

		return "", err
	}

	return name, nil
}

// pageReader streams one page of trimmed non-blank lines at a time from a
// pdftotext output file, splitting on form-feed (\f) boundaries.
type pageReader struct {
	file    *os.File
	scanner *bufio.Scanner
	pending string
	hasPend bool
	done    bool
	emitted int
}

// openPageReader opens path for page-by-page streaming.
func openPageReader(path string) (*pageReader, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("pdf: open the extracted text: %w", err)
	}

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64<<10), maxTextLine)

	return &pageReader{file: file, scanner: scanner}, nil
}

// close closes the underlying file.
func (r *pageReader) close() error {
	if r.file == nil {
		return nil
	}

	err := r.file.Close()
	r.file = nil

	return err
}

// next returns the next page's meaningful lines, or ok=false at EOF.
//
// pdftotext terminates the final page with a form feed, so an empty segment
// after a trailing form feed is suppressed when at least one page has already
// been emitted; a completely empty document still yields one empty page.
func (r *pageReader) next() ([]string, bool, error) {
	if r.done {
		return nil, false, nil
	}

	var (
		lines    []string
		sawBreak bool
	)

	if r.hasPend {
		before, after, found := strings.Cut(r.pending, string(pageBreak))
		lines = appendMeaningful(lines, before)

		if found {
			r.pending = after
			sawBreak = true
		} else {
			r.pending = ""
			r.hasPend = false
		}
	}

	for !sawBreak && r.scanner.Scan() {
		line := r.scanner.Text()
		before, after, found := strings.Cut(line, string(pageBreak))
		lines = appendMeaningful(lines, before)

		if found {
			r.pending = after
			r.hasPend = true
			sawBreak = true
		}
	}

	if err := r.scanner.Err(); err != nil {
		r.done = true

		return nil, false, &DamagedError{Detail: "could not read the extracted text: " + err.Error()}
	}

	if sawBreak {
		r.emitted++

		return lines, true, nil
	}

	r.done = true

	if r.emitted > 0 && len(lines) == 0 {
		return nil, false, nil
	}

	r.emitted++

	return lines, true, nil
}

// appendMeaningful adds a line unless it is blank.
//
// Blank lines are dropped because `-layout` emits them to represent vertical
// space, and a comparison that reported "a blank line moved" would bury the
// changes that matter under the ones that do not.
func appendMeaningful(lines []string, raw string) []string {
	if trimmed := strings.TrimSpace(raw); trimmed != "" {
		return append(lines, trimmed)
	}

	return lines
}

// writeComparisonFromFiles streams both extracted text files page by page,
// writes the per-page diff body to a temporary file inside req.Dir, and then
// assembles the final Markdown report at req.Output with its summary header.
func writeComparisonFromFiles(req CompareRequest, leftPath, rightPath string) (CompareResult, error) {
	left, err := openPageReader(leftPath)
	if err != nil {
		return CompareResult{}, err
	}

	defer func() { _ = left.close() }()

	right, err := openPageReader(rightPath)
	if err != nil {
		return CompareResult{}, err
	}

	defer func() { _ = right.close() }()

	bodyFile, err := os.CreateTemp(req.Dir, "compare-body-*.md")
	if err != nil {
		return CompareResult{}, fmt.Errorf("pdf: create a diff body file: %w", err)
	}

	bodyPath := bodyFile.Name()

	defer func() {
		_ = bodyFile.Close()
		_ = os.Remove(bodyPath)
	}()

	bodyOut := bufio.NewWriter(bodyFile)

	var (
		result     CompareResult
		leftPages  int
		rightPages int
		lcsBuf     []uint16
	)

	for page := 0; ; page++ {
		before, leftOK, err := left.next()
		if err != nil {
			return CompareResult{}, err
		}

		after, rightOK, err := right.next()
		if err != nil {
			return CompareResult{}, err
		}

		if !leftOK && !rightOK {
			break
		}

		if leftOK {
			leftPages++
		}

		if rightOK {
			rightPages++
		}

		result.Pages++

		diff, truncated := diffLines(before, after, &lcsBuf)
		if len(diff) == 0 {
			continue
		}

		result.ChangedPages++
		result.Truncated = result.Truncated || truncated

		_, _ = fmt.Fprintf(bodyOut, "## Page %d\n\n", page+1)

		if truncated {
			_, _ = fmt.Fprintf(bodyOut, "This page has more than %d lines, so its lines are "+
				"compared as a set: a line that only moved is reported as removed and added.\n\n",
				maxDiffLines)
		}

		switch {
		case !leftOK:
			_, _ = fmt.Fprintf(bodyOut, "This page is only in `%s`.\n\n", req.RightName)
		case !rightOK:
			_, _ = fmt.Fprintf(bodyOut, "This page is only in `%s`.\n\n", req.LeftName)
		}

		_, _ = bodyOut.WriteString("```diff\n")

		for _, line := range diff {
			if line.added {
				result.Added++
				_, _ = bodyOut.WriteString("+ " + line.text + "\n")

				continue
			}

			result.Removed++
			_, _ = bodyOut.WriteString("- " + line.text + "\n")
		}

		_, _ = bodyOut.WriteString("```\n\n")
	}

	if err := bodyOut.Flush(); err != nil {
		return CompareResult{}, fmt.Errorf("pdf: write the diff body: %w", err)
	}

	if _, err := bodyFile.Seek(0, io.SeekStart); err != nil {
		return CompareResult{}, fmt.Errorf("pdf: rewind the diff body: %w", err)
	}

	result.Identical = result.ChangedPages == 0

	file, err := os.Create(req.Output)
	if err != nil {
		return CompareResult{}, fmt.Errorf("pdf: create the report: %w", err)
	}

	out := bufio.NewWriter(file)

	_, _ = fmt.Fprintf(out, "# Text comparison\n\n")
	_, _ = fmt.Fprintf(out, "- Before: `%s` (%d pages)\n", req.LeftName, leftPages)
	_, _ = fmt.Fprintf(out, "- After: `%s` (%d pages)\n\n", req.RightName, rightPages)
	_, _ = fmt.Fprintf(out, "This compares the **text** of the two documents, page by page. "+
		"A change to a font, a margin or a picture does not change the text, so it does not "+
		"appear here.\n\n")

	var copyErr error

	if result.Identical {
		_, _ = fmt.Fprintf(out, "**The text of these two documents is identical.**\n")
	} else {
		_, _ = fmt.Fprintf(out, "**%d of %d pages differ**: %d lines removed, %d added.\n\n",
			result.ChangedPages, result.Pages, result.Removed, result.Added)
		_, copyErr = io.Copy(out, bodyFile)
	}

	flushErr := out.Flush()
	if copyErr != nil && flushErr == nil {
		flushErr = copyErr
	}

	if err := file.Close(); err != nil && flushErr == nil {
		flushErr = err
	}

	if flushErr != nil {
		return CompareResult{}, fmt.Errorf("pdf: write the report: %w", flushErr)
	}

	return result, nil
}

// diffLine is one line of a difference.
type diffLine struct {
	text  string
	added bool
}

// diffLines returns the lines that differ between two pages, and whether the
// comparison had to fall back to a set comparison.
//
// The alignment is a longest common subsequence, which is what makes the
// report readable: without it, inserting one line at the top of a page
// reports every line below it as changed. lcsBuf is reused across pages to
// avoid allocating a fresh table per page.
func diffLines(before, after []string, lcsBuf *[]uint16) ([]diffLine, bool) {
	if len(before) > maxDiffLines || len(after) > maxDiffLines {
		return diffSets(before, after), true
	}

	table, cols := lcsTable(before, after, lcsBuf)

	var out []diffLine

	i, j := 0, 0

	for i < len(before) && j < len(after) {
		switch {
		case before[i] == after[j]:
			i++
			j++
		case table[(i+1)*cols+j] >= table[i*cols+j+1]:
			out = append(out, diffLine{text: before[i]})
			i++
		default:
			out = append(out, diffLine{text: after[j], added: true})
			j++
		}
	}

	for ; i < len(before); i++ {
		out = append(out, diffLine{text: before[i]})
	}

	for ; j < len(after); j++ {
		out = append(out, diffLine{text: after[j], added: true})
	}

	return out, false
}

// lcsTable builds the longest-common-subsequence lengths for two pages into a
// flat reusable uint16 buffer.
func lcsTable(before, after []string, buf *[]uint16) ([]uint16, int) {
	rows := len(before) + 1
	cols := len(after) + 1
	need := rows * cols

	if cap(*buf) < need {
		*buf = make([]uint16, need)
	} else {
		*buf = (*buf)[:need]
	}

	table := *buf

	// Zero the sentinel bottom row; each row's sentinel right column is zeroed
	// as we fill upward, and every interior cell is overwritten below.
	clear(table[len(before)*cols : need])

	// Filled from the end, because each cell is defined in terms of the ones
	// below and to the right of it.
	for i, left := range slices.Backward(before) {
		row := i * cols
		nextRow := (i + 1) * cols
		table[row+len(after)] = 0

		for j, right := range slices.Backward(after) {
			if left == right {
				table[row+j] = table[nextRow+j+1] + 1

				continue
			}

			table[row+j] = max(table[nextRow+j], table[row+j+1])
		}
	}

	return table, cols
}

// diffSets compares two pages as multisets of lines, for a page too long to
// align.
//
// It finds every line that was added and every line that was removed; what it
// cannot tell is that a line moved, which it reports as one of each. That is
// the honest degradation, and the report says it happened.
func diffSets(before, after []string) []diffLine {
	counts := make(map[string]int, len(before))
	for _, line := range before {
		counts[line]++
	}

	var out []diffLine

	for _, line := range after {
		if counts[line] > 0 {
			counts[line]--

			continue
		}

		out = append(out, diffLine{text: line, added: true})
	}

	for _, line := range before {
		if counts[line] > 0 {
			counts[line]--

			out = append(out, diffLine{text: line})
		}
	}

	return out
}

// ComparisonSummary is the one-line sentence to show next to the download,
// so a user learns the answer without opening the report.
func (r CompareResult) ComparisonSummary() string {
	if r.Identical {
		return "The text of the two documents is identical."
	}

	return strconv.Itoa(r.ChangedPages) + " of " + strconv.Itoa(r.Pages) +
		" pages differ: " + strconv.Itoa(r.Removed) + " lines removed, " +
		strconv.Itoa(r.Added) + " added."
}
