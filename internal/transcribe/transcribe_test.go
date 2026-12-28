package transcribe_test

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/AlexGalhardo/transylo/internal/transcribe"
)

const sec = time.Second

func TestJoinOrdersChunksAndMovesTheirTimes(t *testing.T) {
	t.Parallel()

	second := transcribe.Part{
		Chunk: transcribe.Chunk{Offset: 600 * sec},
		Result: transcribe.Result{
			Language: "en",
			Segments: []transcribe.Segment{{Start: sec, End: 2 * sec, Text: " two "}},
		},
	}
	first := transcribe.Part{Result: transcribe.Result{Language: "pt", Segments: []transcribe.Segment{
		{Start: 0, End: sec, Text: "one"},
		{Start: sec, End: 2 * sec, Text: "  "},
	}}}

	got, err := transcribe.Join([]transcribe.Part{second, first})
	if err != nil {
		t.Fatal(err)
	}

	want := transcribe.Result{Language: "pt", Segments: []transcribe.Segment{
		{Start: 0, End: sec, Text: "one"},
		{Start: 601 * sec, End: 602 * sec, Text: "two"},
	}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
}

func TestJoinRefusesImpossibleTimes(t *testing.T) {
	t.Parallel()

	for _, s := range []transcribe.Segment{
		{Start: 2 * sec, End: sec, Text: "backwards"},
		{Start: -sec, End: sec, Text: "before the start"},
	} {
		part := transcribe.Part{Result: transcribe.Result{Segments: []transcribe.Segment{s}}}
		if _, err := transcribe.Join([]transcribe.Part{part}); !errors.Is(err, transcribe.ErrInvalidSegment) {
			t.Errorf("Join(%q) = %v, want ErrInvalidSegment", s.Text, err)
		}
	}
}

func TestWriters(t *testing.T) {
	t.Parallel()

	r := transcribe.Result{Segments: []transcribe.Segment{
		{Start: 1500 * time.Millisecond, End: 3 * sec, Text: "Olá, tudo bem?"},
		{Start: 100*time.Hour + 61*sec, End: 100*time.Hour + 62*sec, Speaker: "Ana", Text: "a < b & c\r\n\r\nx --> y"},
	}}

	tests := []struct {
		name  string
		write func(io.Writer, transcribe.Result) error
		want  string
	}{
		{"txt", transcribe.WriteTXT, "Olá, tudo bem?\nAna: a < b & c x --> y\n"},
		{
			"srt", transcribe.WriteSRT,
			"1\n00:00:01,500 --> 00:00:03,000\nOlá, tudo bem?\n\n" +
				"2\n100:01:01,000 --> 100:01:02,000\nAna: a < b & c\nx → y\n\n",
		},
		{
			"vtt", transcribe.WriteVTT,
			"WEBVTT\n\n00:00:01.500 --> 00:00:03.000\nOlá, tudo bem?\n\n" +
				"100:01:01.000 --> 100:01:02.000\n<v Ana>a &lt; b &amp; c\nx → y\n\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var b strings.Builder
			if err := tt.write(&b, r); err != nil {
				t.Fatal(err)
			}

			if diff := cmp.Diff(tt.want, b.String()); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestWritersReportAFailedWrite(t *testing.T) {
	t.Parallel()

	r := transcribe.Result{Segments: []transcribe.Segment{{End: sec, Text: "x"}}}
	pr, pw := io.Pipe()
	_ = pr.Close()

	if err := transcribe.WriteSRT(pw, r); err == nil {
		t.Error("WriteSRT returned nil on a closed writer")
	}
}
