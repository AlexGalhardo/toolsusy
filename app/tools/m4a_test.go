package tools_test

import (
	"slices"
	"testing"

	"github.com/AlexGalhardo/transylo/app/tools"
)

// An M4A used to be read as an MP4, which the compressor takes. Recognising it
// for what it is must not make the compressor refuse it, and the trimmer,
// which needs a picture, still does.
func TestTheCompressorStillReadsAnM4A(t *testing.T) {
	t.Parallel()

	if !slices.Contains(tools.NewVideoCompress(nil, nil, nil).Accepted(), "audio/x-m4a") {
		t.Error("video-compress refuses an M4A")
	}

	if slices.Contains(tools.NewVideoClip(nil, nil).Accepted(), "audio/x-m4a") {
		t.Error("video-clip accepts an M4A, which has no picture to cut")
	}
}
