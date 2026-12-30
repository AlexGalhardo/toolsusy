package catalog_test

import (
	"testing"

	"github.com/AlexGalhardo/toolsusy/app/catalog"
)

func TestVideoAudioDownloadAndTranscribeAreRemovedFromCatalog(t *testing.T) {
	t.Parallel()

	removed := []string{
		"video-convert",
		"video-to-gif",
		"video-download",
		"video-clip",
		"video-compress",
		"audio-convert",
		"transcribe",
	}

	for _, name := range removed {
		if _, ok := catalog.Find(name); ok {
			t.Errorf("removed tool %q is still present in catalog", name)
		}
	}
}
