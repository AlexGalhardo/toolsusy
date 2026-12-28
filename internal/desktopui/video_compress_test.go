package desktopui

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlexGalhardo/transylo/internal/detect"
)

// writeSeedWAV generates a 1-second 44.1kHz mono PCM WAV file in pure Go.
func writeSeedWAV(t *testing.T, dir, name string) string {
	t.Helper()

	const (
		sampleRate = 44100
		numSamples = sampleRate // 1 second = ~88 KB uncompressed PCM
	)

	dataSize := uint32(numSamples * 2)
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 36+dataSize)
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1) // mono
	binary.LittleEndian.PutUint32(buf[24:28], sampleRate)
	binary.LittleEndian.PutUint32(buf[28:32], sampleRate*2)
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataSize)

	for i := range numSamples {
		s := int16(12000 * math.Sin(2*math.Pi*440*float64(i)/float64(sampleRate)))
		binary.LittleEndian.PutUint16(buf[44+i*2:46+i*2], uint16(s))
	}

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, buf, 0o600); err != nil {
		t.Fatalf("write seed WAV: %v", err)
	}
	return path
}

func TestVideoCompressProbeAudioCompressAndGracefulMissingX264(t *testing.T) {
	ctx := context.Background()
	comp := NewLocalMediaCompressor(ctx, t.TempDir())
	srcDir := t.TempDir()
	outDir := t.TempDir()

	// Non-media file must be refused by magic bytes.
	notMedia := filepath.Join(srcDir, "readme.mp4")
	if err := os.WriteFile(notMedia, []byte("this is plain text not an mp4"), 0o600); err != nil {
		t.Fatalf("write text: %v", err)
	}
	if _, err := comp.ProbeMedia(ctx, notMedia); err == nil {
		t.Fatal("expected plain text file to be rejected by ProbeMedia")
	}

	// Valid generated WAV file probes cleanly.
	wav := writeSeedWAV(t, srcDir, "voice-note.wav")
	info, err := comp.ProbeMedia(ctx, wav)
	if err != nil {
		t.Fatalf("ProbeMedia WAV: %v", err)
	}
	if !info.IsAudio || info.FormatTag != "WAV" {
		t.Fatalf("unexpected WAV probe: %+v", info)
	}

	// Real audio compression on disk when local ffmpeg + libmp3lame exist.
	if comp.HasFFmpeg() && comp.HasMP3() {
		res, err := comp.CompressFile(ctx, info, PresetBalanced, outDir, nil)
		if err != nil {
			t.Fatalf("CompressFile WAV->MP3: %v", err)
		}
		if !res.Smaller || res.BytesOut >= res.BytesIn {
			t.Errorf("expected compressed MP3 smaller than WAV: in=%d out=%d smaller=%v",
				res.BytesIn, res.BytesOut, res.Smaller)
		}

		f, err := os.Open(res.OutputPath)
		if err != nil {
			t.Fatalf("open MP3 output: %v", err)
		}
		kind, detErr := detect.Of(f)
		_ = f.Close()
		if detErr != nil || kind.MIME != "audio/mpeg" {
			t.Errorf("output magic = %+v, err=%v; want audio/mpeg", kind, detErr)
		}
	}

	// When local ffmpeg lacks libx264, compressing a video reports a clear,
	// actionable message rather than crashing or leaking raw stderr.
	if comp.HasFFmpeg() && !comp.HasX264() {
		fakeVideo := MediaFileInfo{
			Path:      wav,
			Name:      "clip.mp4",
			FormatTag: "MP4",
			SizeBytes: 1000,
			IsVideo:   true,
		}
		_, err := comp.CompressFile(ctx, fakeVideo, PresetBalanced, outDir, nil)
		if err == nil || !strings.Contains(err.Error(), "libx264") {
			t.Errorf("expected clear libx264 message, got %v", err)
		}
	}

	// Cancellation via context stops batch immediately.
	cCtx, cancel := context.WithCancel(ctx)
	cancel()
	outcomes := CompressMediaBatch(cCtx, comp, []MediaFileInfo{info}, PresetBalanced, outDir, 2, nil)
	if len(outcomes) != 1 || !errors.Is(outcomes[0].Err, context.Canceled) {
		t.Errorf("expected context.Canceled outcome, got %+v", outcomes)
	}
}
