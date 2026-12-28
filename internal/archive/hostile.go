package archive

// What the 7z and RAR readers share. Both formats are parsed by third-party
// libraries fed attacker-controlled bytes, so each boundary does the same three
// things: cap the memory a decoder may ask for, make cancellation reach inside a
// read, and turn a panic into the refusal the input deserves.

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// MaxDictionaryBytes caps the dictionary, window or model memory one decoder of
// a 7z or RAR may ask for. The default level of 7-Zip and of WinRAR uses 32 MB.
// 7-Zip's "Maximum" and "Ultra" ask for 128 and 256 MB when the data is that
// large, and such an archive is refused.
const MaxDictionaryBytes int64 = 64 << 20

// maxStalledReads bounds how often a decoder may return neither a byte nor an
// error before it is treated as stuck.
const maxStalledReads = 100

// bodyReader reads one member, stopping when ctx is done or the decoder stops
// making progress: io.Copy alone would spin on either forever.
type bodyReader struct {
	ctx     context.Context
	r       io.Reader
	stalled int
}

// Read implements io.Reader.
func (b *bodyReader) Read(p []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}

	n, err := b.r.Read(p)
	if n > 0 || err != nil || len(p) == 0 {
		b.stalled = 0

		return n, err
	}

	b.stalled++
	if b.stalled > maxStalledReads {
		return 0, io.ErrNoProgress
	}

	return 0, nil
}

// cancellableFile is the archive as a library reads it. A decoder can spend
// minutes between two bytes of output, discarding its way through a solid block,
// and failing its input is the only way to stop it there.
type cancellableFile struct {
	ctx context.Context
	f   io.ReaderAt
	s   io.ReadSeeker
}

// Read implements io.Reader.
func (c cancellableFile) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}

	return c.s.Read(p)
}

// Seek implements io.Seeker.
func (c cancellableFile) Seek(offset int64, whence int) (int64, error) {
	return c.s.Seek(offset, whence)
}

// ReadAt implements io.ReaderAt.
func (c cancellableFile) ReadAt(p []byte, off int64) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}

	return c.f.ReadAt(p, off)
}

// recovered runs a third-party parser: input that panics it becomes a
// FormatError instead of taking the worker down.
func recovered(mime string, extract func() (ExtractResult, error)) (result ExtractResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			result = ExtractResult{}
			err = &FormatError{Detected: mime, Cause: fmt.Errorf("the decoder panicked: %v", r)}
		}
	}()

	return extract()
}

// addDeclared adds one member's declared size to the total, refusing the archive
// once the cap is passed. Unsigned, and compared by subtraction, so a size near
// the top of the range cannot wrap the sum back under the cap.
func addDeclared(total, size uint64) (uint64, error) {
	if size > uint64(MaxTotalBytes)-total {
		return 0, &LimitError{Limit: "total size", Cap: MaxTotalBytes, Actual: MaxTotalBytes + 1, Unit: "bytes"}
	}

	return total + size, nil
}

func dictionaryLimit(actual int64) error {
	return &LimitError{Limit: "dictionary size", Cap: MaxDictionaryBytes, Actual: actual, Unit: "bytes of memory"}
}

func encryptedError() error {
	return &MemberError{
		Reason: "it is encrypted",
		Public: "That archive is protected with a password. This tool does not open encrypted archives.",
	}
}

func specialEntryError(name string) error {
	return &MemberError{
		Entry:  name,
		Reason: "it is a link or a device rather than a file",
		Public: fmt.Sprintf(
			"The entry %q is a link or a device rather than a file. This tool extracts files only.", truncate(name)),
	}
}

func noFilesError() error {
	return &MemberError{
		Reason: "it holds no files",
		Public: "That archive holds no files — only folders, or nothing at all.",
	}
}

// contextError reports whether a failure is the caller giving up, which is not
// something to blame on the archive.
func contextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
