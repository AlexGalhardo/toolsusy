package archive

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestRecoveredTurnsADecoderPanicIntoAFormatError(t *testing.T) {
	t.Parallel()

	got, err := recovered(mimeRar, func() (ExtractResult, error) {
		panic("index out of range")
	})

	if _, ok := errors.AsType[*FormatError](err); !ok {
		t.Fatalf("err = %v, want a *FormatError", err)
	}

	if got.Format != "" {
		t.Errorf("result = %+v, want none", got)
	}
}

// stalledReader is a decoder that returns neither bytes nor an error, for ever.
type stalledReader struct{}

func (stalledReader) Read([]byte) (int, error) { return 0, nil }

func TestBodyReaderGivesUpOnAStalledDecoder(t *testing.T) {
	t.Parallel()

	_, err := io.Copy(io.Discard, &bodyReader{ctx: context.Background(), r: stalledReader{}})
	if !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("err = %v, want io.ErrNoProgress", err)
	}
}
