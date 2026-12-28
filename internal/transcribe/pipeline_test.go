package transcribe_test

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/AlexGalhardo/transylo/internal/engine"
	"github.com/AlexGalhardo/transylo/internal/ffmpeg"
	"github.com/AlexGalhardo/transylo/internal/testenv"
	"github.com/AlexGalhardo/transylo/internal/transcribe"
)

// wav is a 16 kHz mono 16-bit file of d, with a chunk before the data as
// ffmpeg writes.
func wav(d time.Duration) []byte {
	data := int(d.Milliseconds()) * 32

	b := []byte("RIFF\x00\x00\x00\x00WAVE")
	chunk := func(id string, size int) {
		b = append(b, id...)
		b = binary.LittleEndian.AppendUint32(b, uint32(size))
		b = append(b, make([]byte, size+size%2)...)
	}
	chunk("fmt ", 16)
	chunk("LIST", 27)
	chunk("data", data)

	return b
}

// fakeFFmpeg answers ffprobe with media and splits into chunks.
type fakeFFmpeg struct {
	probe  string
	chunks []time.Duration
	panics bool
	args   []string
}

const audioProbe = `{"format":{"duration":"25.0"},"streams":[{"codec_type":"audio","codec_name":"aac"}]}`

func (f *fakeFFmpeg) Run(_ context.Context, cmd engine.Command) (engine.Result, error) {
	if cmd.Path == "ffprobe" {
		_, err := io.WriteString(cmd.Stdout, f.probe)

		return engine.Result{}, err
	}

	if f.panics {
		panic("ffmpeg runner")
	}

	f.args = cmd.Args

	for i, d := range f.chunks {
		if err := os.WriteFile(filepath.Join(cmd.Dir, fmt.Sprintf("chunk-%05d.wav", i)), wav(d), 0o600); err != nil {
			return engine.Result{}, err
		}
	}

	return engine.Result{}, nil
}

type fakeProvider struct {
	info transcribe.Info
	run  func(context.Context, transcribe.Chunk) (transcribe.Result, error)
}

func (p fakeProvider) Info() transcribe.Info { return p.info }

func (p fakeProvider) Transcribe(
	ctx context.Context, c transcribe.Chunk, _ transcribe.Options,
) (transcribe.Result, error) {
	return p.run(ctx, c)
}

func say(_ context.Context, c transcribe.Chunk) (transcribe.Result, error) {
	return transcribe.Result{Language: "en", Segments: []transcribe.Segment{
		{Start: sec, End: 2 * sec, Text: filepath.Base(c.Path)},
	}}, nil
}

func newPipeline(t *testing.T, runner *fakeFFmpeg, provider transcribe.Provider) transcribe.Pipeline {
	t.Helper()

	return transcribe.Pipeline{
		Engine:   ffmpeg.Engine{FFmpeg: "ffmpeg", FFprobe: "ffprobe"},
		Runner:   runner,
		Provider: provider,
		TempDir:  t.TempDir(),
	}
}

func TestPipelineJoinsTheChunksAtTheirOffsets(t *testing.T) {
	t.Parallel()

	runner := &fakeFFmpeg{probe: audioProbe, chunks: []time.Duration{10 * sec, 10500 * time.Millisecond, 4 * sec, 0}}

	var mu sync.Mutex

	var seen []transcribe.Chunk

	p := newPipeline(
		t,
		runner,
		fakeProvider{run: func(ctx context.Context, c transcribe.Chunk) (transcribe.Result, error) {
			mu.Lock()
			seen = append(seen, c)
			mu.Unlock()

			if _, err := os.Stat(c.Path); err != nil {
				return transcribe.Result{}, err
			}

			return say(ctx, c)
		}},
	)

	got, err := p.Run(t.Context(), "talk.mp4", transcribe.Options{})
	if err != nil {
		t.Fatal(err)
	}

	want := transcribe.Result{Language: "en", Segments: []transcribe.Segment{
		{Start: sec, End: 2 * sec, Text: "chunk-00000.wav"},
		{Start: 11 * sec, End: 12 * sec, Text: "chunk-00001.wav"},
		{Start: 21500 * time.Millisecond, End: 22500 * time.Millisecond, Text: "chunk-00002.wav"},
	}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}

	if len(seen) != 3 || seen[0].MIME != "audio/wav" || seen[0].Duration == 0 {
		t.Errorf("chunks = %+v", seen)
	}

	input, err := filepath.Abs("talk.mp4")
	if err != nil {
		t.Fatal(err)
	}

	line := strings.Join(runner.args, " ")
	for _, part := range []string{
		"-protocol_whitelist file", "-i " + input, "-map 0:a:0", "-ac 1", "-ar 16000", "-c:a pcm_s16le",
		"-f segment", "-segment_time 600.000", "-t 21601.000",
	} {
		if !strings.Contains(line, part) {
			t.Errorf("args lack %q: %s", part, line)
		}
	}

	assertEmpty(t, p.TempDir)
}

func TestPipelineKeepsTheChunksWithinTheProvidersLimits(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		info     transcribe.Info
		asked    time.Duration
		want     string
		wantFail bool
	}{
		"asked":        {asked: 90 * sec, want: "90.000"},
		"duration":     {info: transcribe.Info{MaxDuration: 45 * sec}, asked: 90 * sec, want: "45.000"},
		"bytes":        {info: transcribe.Info{MaxBytes: 4096 + 32000*30}, want: "30.000"},
		"too small":    {info: transcribe.Info{MaxBytes: 100}, wantFail: true},
		"negative ask": {asked: -sec, want: "600.000"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runner := &fakeFFmpeg{probe: audioProbe, chunks: []time.Duration{sec}}
			p := newPipeline(t, runner, fakeProvider{info: tt.info, run: say})
			p.ChunkDuration = tt.asked

			_, err := p.Run(t.Context(), "talk.wav", transcribe.Options{})
			if (err != nil) != tt.wantFail {
				t.Fatalf("err = %v", err)
			}

			if tt.wantFail {
				return
			}

			if i := slices.Index(runner.args, "-segment_time"); i < 0 || runner.args[i+1] != tt.want {
				t.Errorf("args = %q", runner.args)
			}
		})
	}
}

func TestPipelineBoundsTheConcurrency(t *testing.T) {
	t.Parallel()

	var running, peak atomic.Int32

	runner := &fakeFFmpeg{probe: audioProbe, chunks: []time.Duration{sec, sec, sec, sec, sec, sec}}
	p := newPipeline(
		t,
		runner,
		fakeProvider{run: func(ctx context.Context, c transcribe.Chunk) (transcribe.Result, error) {
			peak.Store(max(peak.Load(), running.Add(1)))
			time.Sleep(20 * time.Millisecond)
			running.Add(-1)

			return say(ctx, c)
		}},
	)
	p.Workers = 1

	got, err := p.Run(t.Context(), "talk.wav", transcribe.Options{})
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Segments) != 6 || peak.Load() != 1 {
		t.Errorf("segments = %d, peak = %d", len(got.Segments), peak.Load())
	}
}

func TestPipelineRemovesItsDirectoryOnFailure(t *testing.T) {
	t.Parallel()

	broken := errors.New("broken")
	chunks := []time.Duration{sec, sec, sec}

	tests := map[string]struct {
		runner *fakeFFmpeg
		run    func(context.Context, transcribe.Chunk) (transcribe.Result, error)
		limit  time.Duration
		want   error
	}{
		"provider error": {
			runner: &fakeFFmpeg{probe: audioProbe, chunks: chunks},
			run: func(context.Context, transcribe.Chunk) (transcribe.Result, error) {
				return transcribe.Result{}, broken
			},
			want: broken,
		},
		"provider panic": {
			runner: &fakeFFmpeg{probe: audioProbe, chunks: chunks},
			run: func(context.Context, transcribe.Chunk) (transcribe.Result, error) {
				panic("boom")
			},
			want: transcribe.ErrProviderPanic,
		},
		"no audio": {
			runner: &fakeFFmpeg{probe: `{"streams":[{"codec_type":"video"}]}`},
			want:   transcribe.ErrNoAudio,
		},
		"nothing decoded": {
			runner: &fakeFFmpeg{probe: audioProbe, chunks: []time.Duration{0}},
			want:   transcribe.ErrNoAudio,
		},
		"announced too long": {
			runner: &fakeFFmpeg{probe: audioProbe},
			limit:  20 * sec,
			want:   transcribe.ErrTooLong,
		},
		"decoded too long": {
			runner: &fakeFFmpeg{
				probe:  `{"streams":[{"codec_type":"audio"}]}`,
				chunks: []time.Duration{15 * sec, 6 * sec},
			},
			limit: 20 * sec,
			want:  transcribe.ErrTooLong,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			p := newPipeline(t, tt.runner, fakeProvider{run: tt.run})
			p.MaxDuration = tt.limit

			if _, err := p.Run(t.Context(), "talk.wav", transcribe.Options{}); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}

			assertEmpty(t, p.TempDir)
		})
	}
}

func TestPipelineRemovesItsDirectoryWhenItPanics(t *testing.T) {
	t.Parallel()

	p := newPipeline(t, &fakeFFmpeg{probe: audioProbe, panics: true}, fakeProvider{run: say})

	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic was swallowed")
			}
		}()

		_, _ = p.Run(t.Context(), "talk.wav", transcribe.Options{})
	}()

	assertEmpty(t, p.TempDir)
}

func TestPipelineStopsWhenCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())

	var calls atomic.Int32

	p := newPipeline(t, &fakeFFmpeg{probe: audioProbe, chunks: []time.Duration{sec, sec, sec}},
		fakeProvider{run: func(_ context.Context, _ transcribe.Chunk) (transcribe.Result, error) {
			calls.Add(1)
			cancel()

			return transcribe.Result{}, nil
		}})
	p.Workers = 1

	if _, err := p.Run(ctx, "talk.wav", transcribe.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}

	if calls.Load() != 1 {
		t.Errorf("calls = %d", calls.Load())
	}

	assertEmpty(t, p.TempDir)
}

func TestPipelineReportsEachChunkAsItFinishes(t *testing.T) {
	t.Parallel()

	runner := &fakeFFmpeg{probe: audioProbe, chunks: []time.Duration{sec, sec, sec}}
	p := newPipeline(t, runner, fakeProvider{run: say})
	p.Workers = 2

	var seen []string

	// Not locked here: the pipeline promises one call at a time.
	p.Progress = func(done, total int) error {
		seen = append(seen, fmt.Sprintf("%d/%d", done, total))

		return nil
	}

	if _, err := p.Run(t.Context(), "talk.wav", transcribe.Options{}); err != nil {
		t.Fatal(err)
	}

	if diff := cmp.Diff([]string{"0/3", "1/3", "2/3", "3/3"}, seen); diff != "" {
		t.Error(diff)
	}
}

func TestPipelineStopsWhenProgressRefuses(t *testing.T) {
	t.Parallel()

	stop := errors.New("stop")

	for name, at := range map[string]int{"before the first chunk": 0, "after it": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32

			runner := &fakeFFmpeg{probe: audioProbe, chunks: []time.Duration{sec, sec, sec}}
			p := newPipeline(
				t,
				runner,
				fakeProvider{run: func(ctx context.Context, c transcribe.Chunk) (transcribe.Result, error) {
					calls.Add(1)

					return say(ctx, c)
				}},
			)
			p.Workers = 1
			p.Progress = func(done, _ int) error {
				if done == at {
					return stop
				}

				return nil
			}

			if _, err := p.Run(t.Context(), "talk.wav", transcribe.Options{}); !errors.Is(err, stop) {
				t.Errorf("err = %v", err)
			}

			if int(calls.Load()) != at {
				t.Errorf("calls = %d, want %d", calls.Load(), at)
			}

			assertEmpty(t, p.TempDir)
		})
	}
}

func TestPipelineNeedsItsParts(t *testing.T) {
	t.Parallel()

	if _, err := (transcribe.Pipeline{}).Run(t.Context(), "talk.wav", transcribe.Options{}); err == nil {
		t.Error("no error")
	}
}

// realFFmpeg is the engine and runner for the tests that split real media.
func realFFmpeg(t *testing.T) (ffmpeg.Engine, *engine.Runner) {
	t.Helper()

	program, errProgram := exec.LookPath("ffmpeg")
	probe, errProbe := exec.LookPath("ffprobe")

	if err := errors.Join(errProgram, errProbe); err != nil {
		testenv.MissingEnginef(t, "ffmpeg: %v", err)
	}

	r, err := engine.NewRunner(engine.RunnerOptions{Limits: engine.Limits{Timeout: time.Minute}})
	if err != nil {
		t.Fatal(err)
	}

	return ffmpeg.Engine{FFmpeg: program, FFprobe: probe}, r
}

func generate(t *testing.T, e ffmpeg.Engine, r *engine.Runner, args ...string) string {
	t.Helper()

	dir := t.TempDir()
	if _, err := r.Run(t.Context(), engine.Command{
		Path: e.FFmpeg, Dir: dir, Args: append(append([]string{"-nostdin", "-v", "error"}, args...), "out.mkv"),
	}); err != nil {
		t.Fatal(err)
	}

	return filepath.Join(dir, "out.mkv")
}

// End to end with the real ffmpeg and the fake whisper-cli.
func TestPipelineSplitsRealMediaForWhisper(t *testing.T) {
	t.Parallel()

	e, r := realFFmpeg(t)
	input := generate(t, e, r, "-f", "lavfi", "-i", "sine=duration=5:sample_rate=44100", "-ac", "2", "-c:a", "aac")
	f := newWhisper(t, "name", time.Minute)

	p := transcribe.Pipeline{
		Engine: e, Runner: r, Provider: f.whisper, TempDir: t.TempDir(), ChunkDuration: 2 * sec,
	}

	got, err := p.Run(t.Context(), input, transcribe.Options{})
	if err != nil {
		t.Fatal(err)
	}

	var starts []string

	for _, s := range got.Segments {
		starts = append(starts, fmt.Sprintf("%s@%s", s.Text, s.Start.Round(100*time.Millisecond)))
	}

	want := []string{"chunk-00000.wav@100ms", "chunk-00001.wav@2.1s", "chunk-00002.wav@4.1s"}
	if diff := cmp.Diff(want, starts); diff != "" {
		t.Error(diff)
	}

	assertEmpty(t, p.TempDir)
}

// Audio that starts after the video must keep its place in time, or every
// subtitle of the file is early.
func TestPipelineKeepsTheDelayOfALateAudioStream(t *testing.T) {
	t.Parallel()

	e, r := realFFmpeg(t)
	input := generate(t, e, r,
		"-f", "lavfi", "-i", "color=size=32x32:rate=5:duration=5",
		"-itsoffset", "2", "-f", "lavfi", "-i", "sine=duration=3",
		"-c:v", "mpeg4", "-c:a", "pcm_s16le")

	var total atomic.Int64

	p := transcribe.Pipeline{
		Engine: e, Runner: r, TempDir: t.TempDir(),
		Provider: fakeProvider{run: func(_ context.Context, c transcribe.Chunk) (transcribe.Result, error) {
			total.Add(int64(c.Duration))

			return transcribe.Result{}, nil
		}},
	}

	if _, err := p.Run(t.Context(), input, transcribe.Options{}); err != nil {
		t.Fatal(err)
	}

	if got := time.Duration(total.Load()); got < 4900*time.Millisecond || got > 5100*time.Millisecond {
		t.Errorf("audio lasts %s, want the 2s of silence and the 3s of sound", got)
	}
}
