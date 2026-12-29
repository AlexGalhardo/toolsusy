package tools_test

import (
	"slices"
	"testing"

	"github.com/AlexGalhardo/toolsusy/app/catalog"
	"github.com/AlexGalhardo/toolsusy/app/tools"
	"github.com/AlexGalhardo/toolsusy/internal/detect"
)

// A GIF becomes a video with the video converter. The GIF maker does not read
// one back: turning a GIF into a GIF is what image-compress is for.
func TestOnlyTheVideoConverterReadsAGIF(t *testing.T) {
	t.Parallel()

	convert := tools.NewVideoConvert(nil, &tools.Media{}).Accepted()
	if !slices.Contains(convert, "image/gif") {
		t.Errorf("video-convert does not accept a GIF: %v", convert)
	}

	for _, mime := range convert {
		if !detect.Known(mime) {
			t.Errorf("%s is accepted and the upload gate refuses it", mime)
		}
	}

	if gif := tools.NewVideoToGIF(nil, &tools.Media{}).Accepted(); slices.Contains(gif, "image/gif") {
		t.Errorf("video-to-gif accepts a GIF: %v", gif)
	}

	entry, ok := catalog.Find("video-convert")
	if !ok || !slices.Contains(entry.In, "GIF") {
		t.Errorf("the catalogue does not say video-convert reads a GIF: %v", entry.In)
	}
}
