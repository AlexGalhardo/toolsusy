// Package transcribe turns speech into timed text.
//
// It holds the parts every engine shares: the provider contract, the timed
// segments, how the chunks of a long file join, and the TXT, SRT and VTT
// writers. An engine (a local whisper.cpp, or an API the user chose) implements
// [Provider]; [Whisper] is the local one, [Pipeline] runs a whole file through
// a provider and [Store] keeps the local models. Nothing here is registered in
// the app.
package transcribe

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ErrInvalidSegment is returned for a segment that ends before it starts or
// starts before the beginning of its chunk.
var ErrInvalidSegment = errors.New("transcribe: invalid segment")

// Provider transcribes one chunk of audio.
type Provider interface {
	Info() Info
	// Transcribe returns segments timed from the start of the chunk.
	Transcribe(ctx context.Context, c Chunk, o Options) (Result, error)
}

// Info describes a provider, so that a caller can split the file and ask for
// consent before anything is sent.
type Info struct {
	ID string
	// Remote says that the audio leaves this machine.
	Remote bool
	// MaxBytes and MaxDuration bound one request; zero means no known limit.
	MaxBytes    int64
	MaxDuration time.Duration
	// Diarization says that the provider can tell speakers apart.
	Diarization bool
}

// Chunk is a piece of the source audio, on disk.
type Chunk struct {
	Path string
	// Offset is where the chunk starts in the source.
	Offset   time.Duration
	Duration time.Duration
	MIME     string
}

// Options are the choices of the user.
type Options struct {
	// Language is a BCP 47 tag; empty asks the provider to detect it.
	Language string
	Diarize  bool
}

// Segment is a stretch of speech.
type Segment struct {
	Start, End time.Duration
	// Speaker is empty when the provider does not tell speakers apart.
	Speaker string
	Text    string
}

// Result is what a provider heard.
type Result struct {
	Language string
	Segments []Segment
}

// Part is the result of one chunk.
type Part struct {
	Chunk  Chunk
	Result Result
}

// Join puts the parts of one file together, in the order of their offsets, with
// segments timed from the start of the file. Segments without text are left
// out. The language is the first one a part reports.
//
// Speaker labels are kept as they are: a provider numbers them per request, so
// "1" in two chunks may be two people.
func Join(parts []Part) (Result, error) {
	ordered := slices.Clone(parts)
	slices.SortStableFunc(ordered, func(a, b Part) int { return cmp.Compare(a.Chunk.Offset, b.Chunk.Offset) })

	var out Result

	for _, p := range ordered {
		if out.Language == "" {
			out.Language = p.Result.Language
		}

		for i, s := range p.Result.Segments {
			if s.Start < 0 || s.End < s.Start {
				return Result{}, fmt.Errorf("%w: segment %d of the chunk at %s runs from %s to %s",
					ErrInvalidSegment, i, p.Chunk.Offset, s.Start, s.End)
			}

			s.Text = strings.TrimSpace(s.Text)
			if s.Text == "" {
				continue
			}

			s.Start += p.Chunk.Offset
			s.End += p.Chunk.Offset
			out.Segments = append(out.Segments, s)
		}
	}

	return out, nil
}
