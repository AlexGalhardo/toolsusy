package audio_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/audio"
	"github.com/AlexGalhardo/toolsusy/internal/detect"
	"github.com/AlexGalhardo/toolsusy/internal/engine"
	"github.com/AlexGalhardo/toolsusy/internal/ffmpeg"
)

// recording writes one second of sound in the given encoding.
func recording(tb testing.TB, e ffmpeg.Engine, r ffmpeg.Runner, name string, codec ...string) string {
	tb.Helper()

	dir := tb.TempDir()
	path := filepath.Join(dir, name)

	args := []string{
		"-nostdin", "-hide_banner", "-loglevel", "error", "-nostats", "-y",
		"-f", "lavfi", "-i", "sine=duration=1:sample_rate=8000", "-ac", "1",
	}
	args = append(args, codec...)

	if _, err := r.Run(context.Background(), engine.Command{
		Path: e.FFmpeg, Args: append(args, path), Dir: dir,
	}); err != nil {
		tb.Fatalf("write %s: %v", name, err)
	}

	return path
}

// detected is the type internal/detect reports for a file, checked against
// its name the way an upload is.
func detected(tb testing.TB, path string) string {
	tb.Helper()

	f, err := os.Open(path)
	if err != nil {
		tb.Fatalf("open: %v", err)
	}

	defer func() { _ = f.Close() }()

	kind, err := detect.Check(f, filepath.Base(path), audio.MIMETypes())
	if err != nil {
		tb.Fatalf("an upload of %s would be refused: %v", filepath.Base(path), err)
	}

	return kind.MIME
}

// The recordings people actually have: a phone's voice memo, an Android
// recording whose MP4 brand is generic, a call recording, a studio take and an
// old Windows file. Each is written by ffmpeg, identified from its bytes and
// converted.
func TestEveryNewInputIsIdentifiedAndConverted(t *testing.T) {
	e, r, caps := engines(t)

	cases := []struct {
		file  string
		codec []string
		mime  string
	}{
		{"memo.m4a", []string{"-c:a", "aac", "-f", "ipod"}, "audio/x-m4a"},
		{"android.m4a", []string{"-c:a", "aac", "-f", "mp4"}, "video/mp4"},
		{"take.aiff", []string{"-c:a", "pcm_s16be"}, "audio/aiff"},
		{"call.amr", []string{"-c:a", "libopencore_amrnb"}, "audio/amr"},
		{"old.wma", []string{"-c:a", "wmav2"}, "audio/x-ms-wma"},
	}

	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			if i := slices.Index(c.codec, "libopencore_amrnb"); i >= 0 && !caps.Has(c.codec[i]) {
				t.Skip("this build cannot write the AMR fixture")
			}

			source := recording(t, e, r, c.file, c.codec...)

			if got := detected(t, source); got != c.mime {
				t.Fatalf("detected %q, want %q", got, c.mime)
			}

			for _, format := range audio.Available(caps) {
				dir := t.TempDir()

				got, err := audio.Convert(context.Background(), e, r, caps, dir, copyInto(t, source, dir),
					audio.Options{To: format}, nil)
				if err != nil {
					t.Fatalf("convert to %s: %v", format, err)
				}

				if !got.Output.HasAudio() {
					t.Fatalf("the %s result has no audio stream", format)
				}
			}
		})
	}
}

// An AAC result is an M4A file. Naming it anything else makes the download
// misleading, and a second conversion refuses it as a mismatch.
func TestAnAACResultIsNamedAndTypedAsTheM4AItIs(t *testing.T) {
	e, r, caps := engines(t)
	source := recording(t, e, r, "take.wav")
	dir := t.TempDir()

	got, err := audio.Convert(context.Background(), e, r, caps, dir, copyInto(t, source, dir),
		audio.Options{To: audio.AAC}, nil)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}

	if mime := detected(t, got.Path); mime != audio.AAC.MIME() {
		t.Errorf("the result is %q and is recorded as %q", mime, audio.AAC.MIME())
	}

	kind, ok := detect.KindOf(audio.AAC.MIME())
	if !ok || kind.Extension != audio.AAC.Extension() {
		t.Errorf("the stored file would be named %q, want %q", kind.Extension, audio.AAC.Extension())
	}
}

func TestEveryAcceptedTypeIsOneTheUploadGateKnows(t *testing.T) {
	for _, mime := range []string{"audio/x-m4a", "audio/aiff", "audio/amr", "audio/x-ms-wma"} {
		if !slices.Contains(audio.MIMETypes(), mime) {
			t.Errorf("%s is not accepted", mime)
		}
	}

	for _, mime := range audio.MIMETypes() {
		if !detect.Known(mime) {
			t.Errorf("%s is accepted but the upload gate refuses it", mime)
		}
	}
}
