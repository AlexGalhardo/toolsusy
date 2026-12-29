package detect_test

import (
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/detect"
)

func TestSevenZipAndRarAreRecognisedFromTheirSignatures(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]struct {
		head string
		mime string
		ext  string
	}{
		"7z":    {"7z\xbc\xaf\x27\x1c\x00\x04", "application/x-7z-compressed", ".7z"},
		"rar 5": {"Rar!\x1a\x07\x01\x00", "application/vnd.rar", ".rar"},
		// RAR 4 is recognised so that archive-extract can say why it refuses it.
		"rar 4": {"Rar!\x1a\x07\x00", "application/vnd.rar", ".rar"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			head := append([]byte(want.head), make([]byte, 64)...)

			kind, err := detect.OfBytes(head)
			if err != nil {
				t.Fatal(err)
			}

			if kind.MIME != want.mime || kind.Extension != want.ext {
				t.Errorf("kind = %+v, want %s %s", kind, want.mime, want.ext)
			}
		})
	}
}
