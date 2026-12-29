package catalog_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/app/catalog"
	"github.com/AlexGalhardo/toolsusy/internal/audio"
)

// audioNames is what the index calls each media type the audio converter
// reads.
var audioNames = map[string]string{
	"audio/mpeg":       "MP3",
	"audio/wav":        "WAV",
	"audio/flac":       "FLAC",
	"audio/ogg":        "OGG",
	"audio/aac":        "AAC",
	"audio/x-m4a":      "M4A",
	"audio/aiff":       "AIFF",
	"audio/amr":        "AMR",
	"audio/x-ms-wma":   "WMA",
	"video/mp4":        "MP4",
	"video/webm":       "WebM",
	"video/x-matroska": "MKV",
	"video/quicktime":  "MOV",
	"video/x-msvideo":  "AVI",
}

func entry(t *testing.T, name string) catalog.Tool {
	t.Helper()

	tool, ok := catalog.Find(name)
	if !ok {
		t.Fatalf("no catalogue entry for %s", name)
	}

	return tool
}

// Somebody with a video in hand has to learn from the index that the audio
// converter is the tool that takes its sound out.
func TestTheAudioConverterSaysItExtractsAudioFromVideo(t *testing.T) {
	t.Parallel()

	tool := entry(t, "audio-convert")

	if !strings.Contains(strings.ToLower(tool.Summary), "video") {
		t.Errorf("the summary does not mention video: %q", tool.Summary)
	}

	for _, mime := range audio.MIMETypes() {
		name, ok := audioNames[mime]
		if !ok {
			t.Errorf("%s is read and has no name here", mime)

			continue
		}

		if !slices.Contains(tool.In, name) {
			t.Errorf("audio-convert reads %s and the catalogue does not list %s", mime, name)
		}
	}
}

// A server without the engine or a model still lists transcription, and says
// why it cannot be used; one that has them shows no such sentence.
func TestAnUnavailableTranscriptionSaysWhy(t *testing.T) {
	t.Parallel()

	find := func(live []string) catalog.Tool {
		all := catalog.All(live)

		i := slices.IndexFunc(all, func(x catalog.Tool) bool { return x.Name == "transcribe" })
		if i < 0 {
			t.Fatal("transcribe is not in the catalogue")
		}

		return all[i]
	}

	off := find(nil)
	if off.Status != catalog.Planned || !strings.Contains(off.Reason, "model") {
		t.Errorf("without the engine: status %q, reason %q", off.Status, off.Reason)
	}

	on := find([]string{"transcribe"})
	if on.Status != catalog.Live || on.Reason != "" {
		t.Errorf("with the engine: status %q, reason %q", on.Status, on.Reason)
	}

	for _, mime := range audio.MIMETypes() {
		if !slices.Contains(on.In, audioNames[mime]) {
			t.Errorf("transcribe reads %s and the catalogue does not list %s", mime, audioNames[mime])
		}
	}
}
