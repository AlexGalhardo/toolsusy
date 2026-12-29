package video_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
	"github.com/AlexGalhardo/toolsusy/internal/ffmpeg"
	"github.com/AlexGalhardo/toolsusy/internal/video"
)

// animation writes a GIF of so many frames at so many pixels.
func animation(tb testing.TB, e ffmpeg.Engine, r ffmpeg.Runner, frames, w, h int) string {
	tb.Helper()

	dir := tb.TempDir()
	path := filepath.Join(dir, "animation.gif")

	args := []string{
		"-nostdin", "-hide_banner", "-loglevel", "error", "-nostats", "-y",
		"-f", "lavfi", "-i", fmt.Sprintf("testsrc=size=%dx%d:rate=10", w, h),
		"-frames:v", strconv.Itoa(frames),
		path,
	}

	if _, err := r.Run(context.Background(), engine.Command{Path: e.FFmpeg, Args: args, Dir: dir}); err != nil {
		tb.Fatalf("write a test GIF: %v", err)
	}

	return path
}

// A GIF is whatever size somebody cropped it to, and may hold one frame.
// yuv420p, which every player needs, only has even dimensions.
func TestAGIFBecomesAVideoWhateverItsShape(t *testing.T) {
	e, r, caps := engines(t)

	cases := []struct {
		name              string
		frames, w, h      int
		options           video.Options
		wantW, wantH      int
		wantCodec, pixFmt string
	}{
		{"odd both ways", 10, 101, 75, video.Options{Container: video.MP4}, 102, 76, "h264", ""},
		{"odd in mkv", 10, 101, 75, video.Options{Container: video.MKV}, 102, 76, "h264", ""},
		{"odd in webm", 10, 101, 75, video.Options{Container: video.WebM}, 102, 76, "vp9", ""},
		{"odd in mov", 10, 101, 75, video.Options{Container: video.MOV}, 102, 76, "h264", ""},
		{"one frame", 1, 101, 75, video.Options{Container: video.MP4}, 102, 76, "h264", ""},
		{"one even frame", 1, 64, 64, video.Options{Container: video.WebM}, 64, 64, "vp9", ""},
		{"scaled to an odd height", 10, 100, 100, video.Options{Container: video.MP4, Height: 75}, 76, 76, "h264", ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requireEncoder(t, caps, encoderFor(c.options))

			source := animation(t, e, r, c.frames, c.w, c.h)
			dir := t.TempDir()

			got, err := video.Convert(context.Background(), e, r, caps, dir, copyInto(t, source, dir),
				c.options, nil)
			if err != nil {
				t.Fatalf("convert: %v", err)
			}

			out := got.Output.Video
			if out == nil {
				t.Fatal("the result has no picture")
			}

			if out.Width != c.wantW || out.Height != c.wantH || out.Codec != c.wantCodec {
				t.Errorf("got %s %dx%d, want %s %dx%d",
					out.Codec, out.Width, out.Height, c.wantCodec, c.wantW, c.wantH)
			}

			if got.Output.HasAudio() {
				t.Error("a GIF has no sound to carry")
			}
		})
	}
}
