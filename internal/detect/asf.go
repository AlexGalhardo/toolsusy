package detect

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// MaxHeaderBytes bounds how much of a file detection may read. Every type is
// identified from HeaderBytes except ASF, the container of both WMA and WMV:
// which one it is depends on the streams its header object declares, and the
// metadata of a tagged music file, cover art included, can sit in front of
// them.
const MaxHeaderBytes = 16 << 20

// The ASF identifiers, in their on-the-wire byte order.
var (
	asfHeaderObject = []byte{
		0x30, 0x26, 0xb2, 0x75, 0x8e, 0x66, 0xcf, 0x11, 0xa6, 0xd9, 0x00, 0xaa, 0x00, 0x62, 0xce, 0x6c,
	}
	asfAudioMedia = []byte{
		0x40, 0x9e, 0x69, 0xf8, 0x4d, 0x5b, 0xcf, 0x11, 0xa8, 0xfd, 0x00, 0x80, 0x5f, 0x5c, 0x44, 0x2b,
	}
	asfVideoMedia = []byte{
		0xc0, 0xef, 0x19, 0xbc, 0x4d, 0x5b, 0xcf, 0x11, 0xa8, 0xfd, 0x00, 0x80, 0x5f, 0x5c, 0x44, 0x2b,
	}
)

const (
	// asfObjectPrefix is the identifier and the size every object starts with.
	asfObjectPrefix = 24
	// asfHeaderMin adds the header object's object count and two reserved
	// bytes.
	asfHeaderMin = 30
)

func isASF(head []byte) bool { return bytes.HasPrefix(head, asfHeaderObject) }

// ofASF identifies an ASF file read from its first byte. It answers WMA only
// when the whole header object was seen and declares audio and no picture;
// anything else, WMV included, is ErrUnknown.
//
// The stream types are searched for rather than walked to, because a stream
// may be declared at the top of the header or nested in its extension object,
// and missing the nested form would call a video audio.
func ofASF(r io.Reader) (Kind, error) {
	var prefix [asfObjectPrefix]byte

	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return Kind{}, asfReadError(err)
	}

	size := binary.LittleEndian.Uint64(prefix[16:])
	if size < asfHeaderMin || size > MaxHeaderBytes {
		return Kind{}, ErrUnknown
	}

	left := int64(size) - asfObjectPrefix
	buf := make([]byte, 32<<10)
	overlap := len(asfVideoMedia) - 1
	kept, audio := 0, false

	for left > 0 {
		n, err := io.ReadFull(r, buf[kept:kept+int(min(left, int64(len(buf)-kept)))])
		if err != nil {
			return Kind{}, asfReadError(err)
		}

		left -= int64(n)
		window := buf[:kept+n]

		if bytes.Contains(window, asfVideoMedia) {
			return Kind{}, ErrUnknown
		}

		audio = audio || bytes.Contains(window, asfAudioMedia)
		kept = copy(buf, window[max(0, len(window)-overlap):])
	}

	if !audio {
		return Kind{}, ErrUnknown
	}

	return known[mimeWMA], nil
}

// asfReadError tells a header that ends early, which is a file that cannot be
// identified, from a reader that failed.
func asfReadError(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrUnknown
	}

	return fmt.Errorf("detect: read the header: %w", err)
}
