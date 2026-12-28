package archive

// 7z, read through github.com/bodgit/sevenzip.
//
// The library builds a decoder with whatever memory the archive states, for the
// files and for the index of the archive itself, which is normally compressed
// too. So the statements are checked in two places: the index's coders from the
// raw bytes before the library opens anything, and the files' coders from the
// library's parsed header before a file is opened. Only the codecs listed in
// decoderMemory run at all; the rest are refused, because nothing bounds what
// they allocate and Zstandard decodes on goroutines a recover cannot reach.

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"os"
	"reflect"

	"github.com/bodgit/sevenzip"
)

const mimeSevenZip = "application/x-7z-compressed"

const (
	// maxSevenZipIndexBytes bounds the index of a 7z, compressed or not. The
	// library would decode up to 256 MB of it into memory.
	maxSevenZipIndexBytes = 1 << 20
	// maxFolderCoders bounds the chain of decoders one block runs through; BCJ2,
	// the longest 7-Zip writes on its own, uses four.
	maxFolderCoders = 8
	// maxFolderMemory bounds what that whole chain may hold at once.
	maxFolderMemory = 2 * MaxDictionaryBytes

	sevenZipSignatureLen = 32
	reparsePointFlag     = 0x400
)

// sevenZipCoder is one decoder of a block, as the archive describes it.
type sevenZipCoder struct {
	id    []byte
	props []byte
}

// decoderMemory returns the dictionary or model memory a coder asks for, and
// refuses a codec this tool does not run.
func decoderMemory(c sevenZipCoder) (int64, error) {
	damaged := &FormatError{Detected: mimeSevenZip, Cause: errors.New("unreadable coder properties")}

	switch hex.EncodeToString(c.id) {
	case "030101": // LZMA: one byte of parameters, then the dictionary size
		if len(c.props) != 5 {
			return 0, damaged
		}

		return int64(binary.LittleEndian.Uint32(c.props[1:])), nil
	case "21": // LZMA2: the dictionary size as a mantissa and an exponent
		if len(c.props) != 1 || c.props[0] > 40 {
			return 0, damaged
		}

		return int64(2|c.props[0]&1) << (c.props[0]/2 + 11), nil
	case "030401": // PPMd: the order, then the model memory
		if len(c.props) != 5 {
			return 0, damaged
		}

		return int64(binary.LittleEndian.Uint32(c.props[1:])), nil
	case "00", // copy
		"03",               // delta
		"040108", "040202", // deflate, bzip2
		"03030103", "0303011b", // x86 BCJ and BCJ2
		"03030205", "03030501", "03030805", "0a": // PowerPC, ARM, SPARC, ARM64
		return 0, nil
	case "06f10701":
		return 0, encryptedError()
	default:
		return 0, &MemberError{
			Reason: fmt.Sprintf("unsupported 7z coder %x", c.id),
			Public: "That 7z archive uses a compression method this tool does not read. " +
				"Compress it again with LZMA2, LZMA, PPMd, BZip2 or Deflate.",
		}
	}
}

// checkFolder refuses a chain of decoders that asks for too much.
func checkFolder(coders []sevenZipCoder) error {
	if len(coders) > maxFolderCoders {
		return &LimitError{Limit: "coders", Cap: maxFolderCoders, Actual: int64(len(coders)), Unit: "coders"}
	}

	var total int64

	for _, c := range coders {
		memory, err := decoderMemory(c)
		if err != nil {
			return err
		}

		if memory > MaxDictionaryBytes {
			return dictionaryLimit(memory)
		}

		if total += memory; total > maxFolderMemory {
			return dictionaryLimit(total)
		}
	}

	return nil
}

// headerCursor walks the few structures of a 7z header this package reads for
// itself. Running past the end latches bad rather than panicking.
type headerCursor struct {
	b   []byte
	bad bool
}

func (h *headerCursor) take(n uint64) []byte {
	if h.bad || n > uint64(len(h.b)) {
		h.bad = true

		return nil
	}

	out := h.b[:n]
	h.b = h.b[n:]

	return out
}

func (h *headerCursor) byte() byte {
	if b := h.take(1); b != nil {
		return b[0]
	}

	return 0
}

// number is 7z's variable-length integer: the leading one bits of the first byte
// count the bytes that follow, and its remaining bits are the high part.
func (h *headerCursor) number() uint64 {
	first := h.byte()

	var value uint64

	for i := range 8 {
		mask := byte(0x80) >> i
		if first&mask == 0 {
			return value | uint64(first&(mask-1))<<(8*i)
		}

		value |= uint64(h.byte()) << (8 * i)
	}

	return value
}

// indexCoders reads the decoders of a compressed index: a StreamsInfo with one
// block. It accepts no more than 7-Zip writes there, so anything the library
// might read differently is refused. oversized reports an index that would
// decode to more than maxSevenZipIndexBytes.
func indexCoders(h *headerCursor) (coders []sevenZipCoder, oversized, ok bool) {
	const (
		idEnd, idPackInfo, idUnpackInfo = 0x00, 0x06, 0x07
		idSize, idCRC, idFolder         = 0x09, 0x0a, 0x0b
		idCodersUnpackSize              = 0x0c
	)

	id := h.byte()
	if id == idPackInfo {
		h.number() // the position of the packed stream

		streams := h.number()
		if streams != 1 {
			return nil, false, false
		}

		id = h.byte()
		if id == idSize {
			h.number()
			id = h.byte()
		}

		if id == idCRC {
			if allDefined := h.byte(); allDefined != 0 || h.byte()&0x80 != 0 {
				h.take(4)
			}

			id = h.byte()
		}

		if id != idEnd {
			return nil, false, false
		}

		id = h.byte()
	}

	if id != idUnpackInfo || h.byte() != idFolder || h.number() != 1 || h.byte() != 0 {
		return nil, false, false
	}

	count := h.number()
	if count == 0 || count > maxFolderCoders {
		return nil, false, false
	}

	coders = make([]sevenZipCoder, 0, count)

	for range count {
		flags := h.byte()
		c := sevenZipCoder{id: h.take(uint64(flags & 0x0f))}

		if flags&0x10 != 0 {
			in := h.number()
			if out := h.number(); in != 1 || out != 1 {
				return nil, false, false
			}
		}

		if flags&0x20 != 0 {
			c.props = h.take(h.number())
		}

		coders = append(coders, c)
	}

	// The bind pairs that chain the coders, then each coder's output size.
	for range 2 * (count - 1) {
		h.number()
	}

	if h.byte() != idCodersUnpackSize {
		return nil, false, false
	}

	for range count {
		if h.number() > maxSevenZipIndexBytes {
			oversized = true
		}
	}

	return coders, oversized, !h.bad
}

// checkSevenZipIndex reads the archive's index from its raw bytes and refuses
// one the library could not open within the limits.
func checkSevenZipIndex(r io.ReaderAt, size int64) error {
	const idHeader, idEncodedHeader = 0x01, 0x17

	damaged := &FormatError{Detected: mimeSevenZip, Cause: errors.New("unreadable 7z index")}
	tooLarge := &MemberError{
		Reason: "its index is too large",
		Public: "That 7z archive has an index over 1 MB, which is more than this tool will read.",
	}

	var start [sevenZipSignatureLen]byte
	if _, err := r.ReadAt(start[:], 0); err != nil {
		if contextError(err) {
			return err
		}

		return damaged
	}

	offset := binary.LittleEndian.Uint64(start[12:20])
	length := binary.LittleEndian.Uint64(start[20:28])
	// The bytes after the signature header, which was just read in full.
	body := max(size-sevenZipSignatureLen, 0)
	if offset > math.MaxInt64 {
		offset = math.MaxInt64
	}

	at := int64(offset)

	switch {
	case at > body || length > uint64(max(body-at, 0)):
		return &MemberError{
			Reason: "the index lies past the end of the file",
			Public: "That 7z archive is incomplete: it is one part of a split archive, " +
				"or the file was cut short. This tool reads whole archives only.",
		}
	case length == 0:
		return noFilesError()
	case length > maxSevenZipIndexBytes:
		return tooLarge
	}

	index := make([]byte, length)
	if _, err := r.ReadAt(index, sevenZipSignatureLen+at); err != nil {
		if contextError(err) {
			return err
		}

		return damaged
	}

	h := &headerCursor{b: index}

	switch h.byte() {
	case idHeader:
		// Not compressed: nothing is decoded to open it.
		return nil
	case idEncodedHeader:
		coders, oversized, ok := indexCoders(h)
		if !ok {
			return damaged
		}

		// The coders first, so that a greedy one is named even when the size
		// that follows it is also wrong.
		if err := checkFolder(coders); err != nil {
			return err
		}

		if oversized {
			return tooLarge
		}

		return nil
	default:
		return damaged
	}
}

// sevenZipFolders returns the decoders of every block, out of the library's
// parsed header. The library exports none of them and they have to be checked
// before File.Open builds them. A version that lays the header out differently
// makes this fail, and with it every extraction, rather than skip the check.
func sevenZipFolders(zr *sevenzip.Reader) ([][]sevenZipCoder, error) {
	layout := errors.New("archive: github.com/bodgit/sevenzip no longer has the header layout this check reads")

	field := func(v reflect.Value, name string) (reflect.Value, bool) {
		if v.Kind() == reflect.Pointer {
			v = v.Elem()
		}

		if v.Kind() != reflect.Struct {
			return reflect.Value{}, false
		}

		f := v.FieldByName(name)

		return f, f.IsValid()
	}

	info, ok := field(reflect.ValueOf(zr), "si")
	if !ok {
		return nil, layout
	}

	if info.IsNil() {
		return nil, nil
	}

	unpack, ok := field(info, "unpackInfo")
	if !ok {
		return nil, layout
	}

	if unpack.IsNil() {
		return nil, nil
	}

	folders, ok := field(unpack, "folder")
	if !ok || folders.Kind() != reflect.Slice {
		return nil, layout
	}

	out := make([][]sevenZipCoder, 0, folders.Len())

	for i := range folders.Len() {
		coders, ok := field(folders.Index(i), "coder")
		if !ok || coders.Kind() != reflect.Slice {
			return nil, layout
		}

		chain := make([]sevenZipCoder, 0, coders.Len())

		for j := range coders.Len() {
			id, hasID := field(coders.Index(j), "id")

			props, hasProps := field(coders.Index(j), "properties")
			if !hasID || !hasProps {
				return nil, layout
			}

			chain = append(chain, sevenZipCoder{id: id.Bytes(), props: props.Bytes()})
		}

		out = append(out, chain)
	}

	return out, nil
}

// openSevenZip opens the archive with every decoder it holds already checked.
func openSevenZip(r io.ReaderAt, size int64) (*sevenzip.Reader, error) {
	if err := checkSevenZipIndex(r, size); err != nil {
		return nil, err
	}

	zr, err := sevenzip.NewReader(r, size)
	if err != nil {
		if contextError(err) {
			return nil, err
		}

		return nil, &FormatError{Detected: mimeSevenZip, Cause: err}
	}

	folders, err := sevenZipFolders(zr)
	if err != nil {
		return nil, err
	}

	for _, coders := range folders {
		if err := checkFolder(coders); err != nil {
			return nil, err
		}
	}

	return zr, nil
}

// extractSevenZip writes every file member of a 7z into destDir.
func extractSevenZip(ctx context.Context, destDir string, f *os.File, size int64) (ExtractResult, error) {
	zr, err := openSevenZip(cancellableFile{ctx: ctx, f: f}, size)
	if err != nil {
		return ExtractResult{}, err
	}

	var (
		files    []*sevenzip.File
		declared uint64
		skipped  int
	)

	for _, m := range zr.File {
		mode := m.Mode()

		switch {
		case m.Attributes&reparsePointFlag != 0:
			return ExtractResult{}, specialEntryError(m.Name)
		case mode.IsDir() && m.UncompressedSize == 0:
			skipped++

			continue
		case !mode.IsRegular():
			return ExtractResult{}, specialEntryError(m.Name)
		}

		if declared, err = addDeclared(declared, m.UncompressedSize); err != nil {
			return ExtractResult{}, err
		}

		if len(files) == MaxEntries {
			return ExtractResult{}, &LimitError{
				Limit: "entries", Cap: MaxEntries, Actual: MaxEntries + 1, Unit: "entries",
			}
		}

		files = append(files, m)
	}

	if len(files) == 0 {
		return ExtractResult{}, noFilesError()
	}

	w := &extractor{dir: destDir, taken: map[string]bool{}}

	// In the archive's order, closing each before the next: the library then
	// carries a solid block's decoder forward instead of starting it again.
	for _, m := range files {
		if err := w.writeSevenZip(ctx, m); err != nil {
			return ExtractResult{}, err
		}
	}

	return ExtractResult{Format: FormatSevenZip, Entries: w.entries, Skipped: skipped}, nil
}

// writeSevenZip puts one member on disk and checks it against the archive's
// checksum, which the library stores and does not verify.
func (e *extractor) writeSevenZip(ctx context.Context, m *sevenzip.File) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	unreadable := func(cause error) error {
		return &MemberError{
			Entry:  m.Name,
			Reason: "its contents cannot be read",
			Public: fmt.Sprintf("The entry %q cannot be read: the archive is damaged.", truncate(m.Name)),
			Cause:  cause,
		}
	}

	body, err := m.Open()
	if err != nil {
		if contextError(err) {
			return err
		}

		return unreadable(err)
	}

	sum := crc32.NewIEEE()

	// The declared size passed addDeclared, so it is at most MaxTotalBytes.
	declared := int64(min(m.UncompressedSize, uint64(MaxTotalBytes)))
	writeErr := e.write(ctx, m.Name, io.TeeReader(body, sum), declared)

	closeErr := body.Close()

	switch {
	case writeErr != nil:
		return writeErr
	case closeErr != nil:
		return unreadable(closeErr)
	// Zero is how the library reports a member with no checksum.
	case m.CRC32 != 0 && sum.Sum32() != m.CRC32:
		return unreadable(errors.New("checksum mismatch"))
	}

	// A body that ends early with a clean EOF would otherwise pass for the file.
	if got := e.entries[len(e.entries)-1].Size; got != declared {
		return unreadable(fmt.Errorf("%d bytes where %d were declared", got, declared))
	}

	return nil
}
