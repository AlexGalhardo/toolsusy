package tools_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/AlexGalhardo/transylo/app/tools"
	"github.com/AlexGalhardo/transylo/internal/detect"
)

// The submission gate reads Accepted, so a format the library reads and this
// list omits is refused before a worker ever sees it.
func TestArchiveExtractAcceptsWhatTheLibraryReads(t *testing.T) {
	t.Parallel()

	accepted := tools.NewArchiveExtract(nil).Accepted()

	for _, path := range []string{"7z/lzma.7z", "rar/rar5_stored.rar"} {
		f, err := os.Open(filepath.Join("..", "..", "internal", "archive", "testdata", path))
		if err != nil {
			t.Fatal(err)
		}

		kind, err := detect.Of(f)
		_ = f.Close()

		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}

		if !slices.Contains(accepted, kind.MIME) {
			t.Errorf("%s is %s, which Accepted does not list", path, kind.MIME)
		}
	}
}
