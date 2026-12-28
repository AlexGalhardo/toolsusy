package archive

// RAR, read through github.com/nwaples/rardecode.
//
// Only RAR 5, which RAR 7 still writes. The older format's compressor includes a
// PPMd model that takes up to 340 MB from inside the compressed data, where no
// option of the library reaches it, and a filter machine whose loops the data
// sets; so the whole format is refused from its signature.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/nwaples/rardecode/v2"
)

const mimeRar = "application/vnd.rar"

var rar5Signature = []byte("Rar!\x1a\x07\x01\x00")

const (
	unixTypeMask    = 0xf000
	unixTypeRegular = 0x8000
	unixTypeDir     = 0x4000
)

// isSpecialRarEntry reports a member that is not a plain file or folder.
func isSpecialRarEntry(h *rardecode.FileHeader) bool {
	// A redirection record: symlink, hard link, junction or file reference.
	if h.LinkType != rardecode.LinkTypeNone {
		return true
	}

	if h.HostOS == rardecode.HostOSUnix {
		kind := h.Attributes & unixTypeMask

		return kind != 0 && kind != unixTypeRegular && kind != unixTypeDir
	}

	return h.Attributes&reparsePointFlag != 0
}

// rarError turns a library failure into the refusal that describes it.
func rarError(err error) error {
	switch {
	case contextError(err):
		return err
	case errors.Is(err, rardecode.ErrMultiVolume), errors.Is(err, rardecode.ErrBadVolumeNumber):
		return &MemberError{
			Reason: "it is one volume of a split archive",
			Public: "That is one part of a split RAR archive. This tool reads whole archives only.",
			Cause:  err,
		}
	case errors.Is(err, rardecode.ErrArchiveEncrypted),
		errors.Is(err, rardecode.ErrArchivedFileEncrypted),
		errors.Is(err, rardecode.ErrBadPassword):
		return encryptedError()
	case errors.Is(err, rardecode.ErrDictionaryTooLarge):
		return dictionaryLimit(0)
	default:
		return &FormatError{Detected: mimeRar, Cause: err}
	}
}

// extractRar writes every file member of a RAR 5 archive into destDir.
//
// The archive is read front to back, which is the only order a solid one can be
// read in, so every cap is applied member by member as its header arrives.
func extractRar(ctx context.Context, destDir string, f *os.File) (ExtractResult, error) {
	signature := make([]byte, len(rar5Signature))
	if _, err := f.ReadAt(signature, 0); err != nil || !bytes.Equal(signature, rar5Signature) {
		return ExtractResult{}, &MemberError{
			Reason: "it is not RAR 5",
			Public: "That is a RAR 4 or older archive, which this tool does not read. " +
				"Compress it again as RAR 5, ZIP or 7z.",
		}
	}

	rr, err := rardecode.NewReader(
		cancellableFile{ctx: ctx, f: f, s: f},
		rardecode.MaxDictionarySize(MaxDictionaryBytes),
	)
	if err != nil {
		return ExtractResult{}, rarError(err)
	}

	w := &extractor{dir: destDir, taken: map[string]bool{}}

	var (
		declared uint64
		skipped  int
	)

	for {
		if err := ctx.Err(); err != nil {
			return ExtractResult{}, err
		}

		h, err := rr.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return ExtractResult{}, rarError(err)
		}

		switch {
		case isSpecialRarEntry(h):
			return ExtractResult{}, specialEntryError(h.Name)
		case h.Encrypted:
			return ExtractResult{}, encryptedError()
		case h.IsDir:
			// A folder holding data would have it decompressed and thrown away
			// on the way to the next member.
			if h.PackedSize != 0 {
				return ExtractResult{}, &MemberError{Entry: h.Name, Reason: "it is a folder that holds data"}
			}

			skipped++

			continue
		}

		// -1 when the archive does not say, which leaves the cap on its own.
		size := int64(-1)

		if !h.UnKnownSize {
			size = h.UnPackedSize
			// Negative is a header number past the top of int64, which is over
			// the cap by any reading.
			if size < 0 {
				return ExtractResult{}, &LimitError{
					Limit: "total size", Cap: MaxTotalBytes, Actual: MaxTotalBytes + 1, Unit: "bytes",
				}
			}

			if declared, err = addDeclared(declared, uint64(size)); err != nil {
				return ExtractResult{}, err
			}
		}

		if len(w.entries) == MaxEntries {
			return ExtractResult{}, &LimitError{
				Limit: "entries", Cap: MaxEntries, Actual: MaxEntries + 1, Unit: "entries",
			}
		}

		if err := w.writeRar(ctx, h, rr, size); err != nil {
			return ExtractResult{}, err
		}
	}

	if len(w.entries) == 0 {
		return ExtractResult{}, noFilesError()
	}

	return ExtractResult{Format: FormatRar, Entries: w.entries, Skipped: skipped}, nil
}

// writeRar puts one member on disk, naming the reason when it cannot be read.
func (e *extractor) writeRar(ctx context.Context, h *rardecode.FileHeader, body io.Reader, size int64) error {
	err := e.write(ctx, h.Name, body, size)

	// The library reports these only once the data is read.
	if errors.Is(err, rardecode.ErrMultiVolume) || errors.Is(err, rardecode.ErrArchivedFileEncrypted) {
		return rarError(err)
	}

	if err != nil {
		return err
	}

	if got := e.entries[len(e.entries)-1].Size; size >= 0 && got != size {
		return &MemberError{
			Entry:  h.Name,
			Reason: fmt.Sprintf("%d bytes where %d were declared", got, size),
			Public: fmt.Sprintf("The entry %q cannot be read: the archive is damaged.", truncate(h.Name)),
		}
	}

	return nil
}
