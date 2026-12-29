package detect_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/detect"
)

// The first bytes ffmpeg writes for each of these, with the sizes a muxer
// produces rather than invented magic numbers.
var audioHeaders = map[string]struct {
	head []byte
	mime string
	ext  string
}{
	"m4a": {[]byte("\x00\x00\x00\x1cftypM4A \x00\x00\x02\x00M4A isomiso2"), "audio/x-m4a", ".m4a"},
	"aiff": {
		[]byte("FORM\x00\x00>\xaeAIFFCOMM\x00\x00\x00\x12\x00\x01\x00\x00\x1f@\x00\x10@\x0b\xfa\x00\x00\x00"),
		"audio/aiff", ".aiff",
	},
	"amr": {[]byte("#!AMR\n<$\x02\x07H \x4b\xe7\xd8\xcc"), "audio/amr", ".amr"},
}

func TestPhoneAndDesktopRecordingsAreRecognised(t *testing.T) {
	t.Parallel()

	for name, tc := range audioHeaders {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := detect.Of(bytes.NewReader(tc.head))
			if err != nil {
				t.Fatalf("Of: %v", err)
			}

			if got.MIME != tc.mime || got.Extension != tc.ext {
				t.Fatalf("got %q %q, want %q %q", got.MIME, got.Extension, tc.mime, tc.ext)
			}

			if _, err := detect.Check(bytes.NewReader(tc.head), "note"+tc.ext, []string{tc.mime}); err != nil {
				t.Fatalf("Check: %v", err)
			}
		})
	}
}

func TestAnAIFFFileMayBeNamedAif(t *testing.T) {
	t.Parallel()

	_, err := detect.Check(bytes.NewReader(audioHeaders["aiff"].head), "take.aif", []string{"audio/aiff"})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
}

// Android's recorder writes a generic MP4 brand into an .m4a. The bytes cannot
// say whether there is a picture, so it stays an MP4 and the .m4a spelling is
// not a disagreement.
func TestAnMP4WithAGenericBrandMayBeNamedM4A(t *testing.T) {
	t.Parallel()

	for _, brand := range []string{"isom", "mp42", "3gp4"} {
		head := []byte("\x00\x00\x00\x1cftyp" + brand + "\x00\x00\x02\x00isomiso2mp41")

		kind, err := detect.Check(bytes.NewReader(head), "recording.m4a", []string{"video/mp4"})
		if err != nil {
			t.Errorf("%s: %v", brand, err)

			continue
		}

		if kind.MIME != "video/mp4" {
			t.Errorf("%s: MIME = %q, want video/mp4", brand, kind.MIME)
		}
	}
}

func TestAnMP4VideoIsStillAVideo(t *testing.T) {
	t.Parallel()

	for _, brand := range []string{"isom", "mp42", "avc1", "M4V ", "MSNV"} {
		head := []byte("\x00\x00\x00\x1cftyp" + brand + "\x00\x00\x02\x00isomiso2mp41")

		kind, err := detect.Of(bytes.NewReader(head))
		if err != nil || kind.MIME != "video/mp4" {
			t.Errorf("%s: got %q, %v; want video/mp4", brand, kind.MIME, err)
		}
	}
}

// The alias is for the generic MP4 container only, in one direction.
func TestTheM4ASpellingIsNotAcceptedForOtherTypes(t *testing.T) {
	t.Parallel()

	for name, head := range map[string][]byte{
		"png":  samples["png"].head,
		"amr":  audioHeaders["amr"].head,
		"m4a":  []byte("\x00\x00\x00\x1cftypM4A \x00\x00\x02\x00M4A isomiso2"),
		"aiff": audioHeaders["aiff"].head,
	} {
		ext := ".m4a"
		if name == "m4a" {
			ext = ".mp4"
		}

		_, err := detect.Check(bytes.NewReader(head), "x"+ext, nil)
		if _, ok := errors.AsType[*detect.MismatchError](err); !ok {
			t.Errorf("%s named %s: err = %v, want a mismatch", name, ext, err)
		}
	}
}

// The ASF object and stream-type identifiers, as the specification writes
// them on the wire.
var (
	asfHeader     = guid(0x75b22630, 0x668e, 0xa6d900aa0062ce6c)
	asfStream     = guid(0xb7dc0791, 0xa9b7, 0x8ee600c00c205365)
	asfAudioMedia = guid(0xf8699e40, 0x5b4d, 0xa8fd00805f5c442b)
	asfVideoMedia = guid(0xbc19efc0, 0x5b4d, 0xa8fd00805f5c442b)
)

func guid(a uint32, b uint16, d uint64) []byte {
	out := binary.LittleEndian.AppendUint32(nil, a)
	out = binary.LittleEndian.AppendUint16(out, b)
	out = binary.LittleEndian.AppendUint16(out, 0x11cf)

	return binary.BigEndian.AppendUint64(out, d)
}

// asf builds an ASF file: a header object holding a metadata object of the
// given size followed by one stream object per type, then some data.
func asf(metadata int, streams ...[]byte) []byte {
	object := func(id []byte, body []byte) []byte {
		out := append([]byte(nil), id...)
		out = binary.LittleEndian.AppendUint64(out, uint64(24+len(body)))

		return append(out, body...)
	}

	body := []byte{byte(len(streams) + 1), 0, 0, 0, 1, 2}
	body = append(body, object(guid(0x75b22633, 0x668e, 0xa6d900aa0062ce6c), make([]byte, metadata))...)

	for _, kind := range streams {
		body = append(body, object(asfStream, append(append([]byte(nil), kind...), make([]byte, 62)...))...)
	}

	return append(object(asfHeader, body), make([]byte, 128)...)
}

func TestAnASFFileIsAWMAOnlyWhenItHasAudioAndNoPicture(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		file []byte
		want string
	}{
		{"wma", asf(32, asfAudioMedia), "audio/x-ms-wma"},
		// A tagged music file: cover art and comments push the stream
		// objects far past the few kilobytes every other type needs.
		{"wma with a large header", asf(200_000, asfAudioMedia), "audio/x-ms-wma"},
		{"wmv", asf(32, asfVideoMedia, asfAudioMedia), ""},
		{"wmv with the picture declared last", asf(200_000, asfAudioMedia, asfVideoMedia), ""},
		{"silent wmv", asf(32, asfVideoMedia), ""},
		{"no streams", asf(32), ""},
		{"truncated header", asf(200_000, asfAudioMedia)[:4096], ""},
		// Past the bound the header is never walked, so a picture that could
		// hide there cannot be ruled out.
		{"header past the bound", asf(17<<20, asfAudioMedia), ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			kind, err := detect.Of(bytes.NewReader(tc.file))
			if tc.want == "" {
				if !errors.Is(err, detect.ErrUnknown) {
					t.Fatalf("got %q, %v; want ErrUnknown", kind.MIME, err)
				}

				return
			}

			if err != nil || kind.MIME != tc.want || kind.Extension != ".wma" {
				t.Fatalf("got %+v, %v; want %s", kind, err, tc.want)
			}

			if _, err := detect.Check(bytes.NewReader(tc.file), "song.wma", []string{tc.want}); err != nil {
				t.Fatalf("Check: %v", err)
			}

			result, err := detect.OfResult(bytes.NewReader(tc.file))
			if err != nil || result.MIME != tc.want {
				t.Fatalf("OfResult = %+v, %v", result, err)
			}
		})
	}
}

// A header object that claims more than the file holds, or less than its own
// fixed part, is refused rather than trusted.
func TestAnASFHeaderThatLiesAboutItsSizeIsRefused(t *testing.T) {
	t.Parallel()

	for _, size := range []uint64{0, 10, 1 << 62, ^uint64(0)} {
		file := asf(32, asfAudioMedia)
		binary.LittleEndian.PutUint64(file[16:24], size)

		if _, err := detect.Of(bytes.NewReader(file)); !errors.Is(err, detect.ErrUnknown) {
			t.Errorf("size %d: err = %v, want ErrUnknown", size, err)
		}
	}
}

// Walking a long header is streaming work bounded by the header, never the
// whole file.
func TestAnASFHeaderIsReadNoFurtherThanItself(t *testing.T) {
	t.Parallel()

	file := append(asf(200_000, asfAudioMedia), make([]byte, 1<<20)...)
	counter := &countingReader{r: bytes.NewReader(file)}

	if _, err := detect.Of(counter); err != nil {
		t.Fatalf("Of: %v", err)
	}

	if counter.n > 210_000 {
		t.Fatalf("read %d bytes of a 1 MiB file with a 200 kB header", counter.n)
	}
}

// UploadHead is what an ingester may hand Check: it must be long enough for a
// tagged WMA.
func TestTheUploadBoundFitsATaggedWMA(t *testing.T) {
	t.Parallel()

	file := asf(200_000, asfAudioMedia)

	if _, err := detect.Of(io.LimitReader(bytes.NewReader(file), detect.MaxHeaderBytes)); err != nil {
		t.Fatalf("Of: %v", err)
	}
}
