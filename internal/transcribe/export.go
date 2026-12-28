package transcribe

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"time"
)

// WriteTXT writes one line per segment, with the speaker when there is one.
func WriteTXT(w io.Writer, r Result) error {
	b := bufio.NewWriter(w)

	for _, s := range r.Segments {
		if name := oneLine(s.Speaker); name != "" {
			fmt.Fprintf(b, "%s: ", name)
		}

		fmt.Fprintln(b, oneLine(s.Text))
	}

	return b.Flush()
}

// WriteSRT writes SubRip subtitles.
func WriteSRT(w io.Writer, r Result) error {
	b := bufio.NewWriter(w)

	for i, s := range r.Segments {
		text := cueText(s.Text)
		if name := oneLine(s.Speaker); name != "" {
			text = name + ": " + text
		}

		fmt.Fprintf(b, "%d\n%s --> %s\n%s\n\n", i+1, stamp(s.Start, ","), stamp(s.End, ","), text)
	}

	return b.Flush()
}

var vttEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// WriteVTT writes WebVTT captions, with the speaker as a voice span.
func WriteVTT(w io.Writer, r Result) error {
	b := bufio.NewWriter(w)

	fmt.Fprint(b, "WEBVTT\n\n")

	for _, s := range r.Segments {
		text := vttEscaper.Replace(cueText(s.Text))
		if name := oneLine(s.Speaker); name != "" {
			text = "<v " + vttEscaper.Replace(name) + ">" + text
		}

		fmt.Fprintf(b, "%s --> %s\n%s\n\n", stamp(s.Start, "."), stamp(s.End, "."), text)
	}

	return b.Flush()
}

// stamp formats d as HH:MM:SS, sep and milliseconds. Hours grow past two digits.
func stamp(d time.Duration, sep string) string {
	ms := max(d, 0).Milliseconds()

	return fmt.Sprintf("%02d:%02d:%02d%s%03d", ms/3_600_000, ms/60_000%60, ms/1000%60, sep, ms%1000)
}

// cueText keeps the line breaks of a cue and drops its empty lines: a blank
// line ends the cue, and what follows would be read as the next one.
func cueText(s string) string {
	var lines []string

	for line := range strings.Lines(strings.ReplaceAll(s, "\r", "\n")) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}

	// The arrow is the syntax of a timing line.
	return strings.ReplaceAll(strings.Join(lines, "\n"), "-->", "→")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
