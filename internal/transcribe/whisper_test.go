package transcribe_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/AlexGalhardo/transylo/internal/engine"
	"github.com/AlexGalhardo/transylo/internal/transcribe"
)

func newRunner(t *testing.T, timeout time.Duration) *engine.Runner {
	t.Helper()

	limits := transcribe.EngineLimits()
	limits.Timeout = timeout
	// The fake is this test binary, and the race detector maps far more
	// address space than whisper-cli does.
	limits.AddressSpace = 0

	r, err := engine.NewRunner(engine.RunnerOptions{Limits: limits})
	if err != nil {
		t.Fatal(err)
	}

	return r
}

type whisperFixture struct {
	whisper *transcribe.Whisper
	model   string
	chunk   transcribe.Chunk
	temp    string
}

func newWhisper(t *testing.T, scenario string, timeout time.Duration) whisperFixture {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	f := whisperFixture{
		model: filepath.Join(dir, "ggml-fake.bin"),
		chunk: transcribe.Chunk{Path: filepath.Join(dir, "in.wav"), Duration: 10 * sec},
		temp:  t.TempDir(),
	}

	for path, content := range map[string]string{f.model: scenario, f.chunk.Path: "RIFF"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	f.whisper, err = transcribe.NewWhisper(transcribe.WhisperConfig{
		Binary: self, Model: f.model, Runner: newRunner(t, timeout), Threads: 3, TempDir: f.temp,
	})
	if err != nil {
		t.Fatal(err)
	}

	return f
}

func assertEmpty(t *testing.T, dir string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Errorf("%s still holds %d entries, first %q", dir, len(entries), entries[0].Name())
	}
}

func TestWhisperReadsTheJSONResult(t *testing.T) {
	t.Parallel()

	f := newWhisper(t, "ok", time.Minute)

	got, err := f.whisper.Transcribe(t.Context(), f.chunk, transcribe.Options{Language: "pt-BR"})
	if err != nil {
		t.Fatal(err)
	}

	// The second segment runs past the audio, as whisper.cpp may report.
	want := transcribe.Result{Language: "pt", Segments: []transcribe.Segment{
		{End: 1500 * time.Millisecond, Text: ` Olá, "mundo".`},
		{Start: 1500 * time.Millisecond, End: 10 * sec, Text: " Tchau."},
	}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}

	args, err := os.ReadFile(f.model + ".args")
	if err != nil {
		t.Fatal(err)
	}

	wantArgs := []string{
		"-m", f.model, "-f", f.chunk.Path, "-l", "pt", "-t", "3", "-np", "-oj", "-of", "result",
	}
	if diff := cmp.Diff(wantArgs, strings.Split(string(args), "\n")); diff != "" {
		t.Error(diff)
	}

	assertEmpty(t, f.temp)
}

// whisper-cli assumes English when -l is absent.
func TestWhisperAsksToDetectTheLanguage(t *testing.T) {
	t.Parallel()

	f := newWhisper(t, "silence", time.Minute)

	got, err := f.whisper.Transcribe(t.Context(), f.chunk, transcribe.Options{})
	if err != nil {
		t.Fatal(err)
	}

	// Without speech the reported language means nothing.
	if got.Language != "" || len(got.Segments) != 0 {
		t.Errorf("result = %+v", got)
	}

	args, err := os.ReadFile(f.model + ".args")
	if err != nil {
		t.Fatal(err)
	}

	list := strings.Split(string(args), "\n")
	if i := slices.Index(list, "-l"); i < 0 || list[i+1] != "auto" {
		t.Errorf("args = %q", list)
	}
}

func TestWhisperAcceptsTheControlCharactersTheCLIDoesNotEscape(t *testing.T) {
	t.Parallel()

	f := newWhisper(t, "control", time.Minute)

	got, err := f.whisper.Transcribe(t.Context(), f.chunk, transcribe.Options{})
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Segments) != 1 || got.Segments[0].Text != " a b c \\ d \ufffd" {
		t.Errorf("segments = %q", got.Segments)
	}
}

func TestWhisperFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		scenario string
		options  transcribe.Options
		timeout  time.Duration
		want     error
		message  string
	}{
		{scenario: "nothing", want: transcribe.ErrNoOutput, message: "unknown argument"},
		{scenario: "truncated", message: "read the result"},
		{scenario: "fail", message: "failed to initialize whisper context"},
		{scenario: "sleep", timeout: 2 * sec, want: engine.ErrTimeout},
		{scenario: "ok", options: transcribe.Options{Language: "xx-YY"}, want: transcribe.ErrUnsupportedLanguage},
		{scenario: "ok", options: transcribe.Options{Diarize: true}, want: transcribe.ErrNoDiarization},
	}

	for _, tt := range tests {
		t.Run(tt.scenario+"/"+tt.options.Language, func(t *testing.T) {
			t.Parallel()

			timeout := tt.timeout
			if timeout == 0 {
				timeout = time.Minute
			}

			f := newWhisper(t, tt.scenario, timeout)

			_, err := f.whisper.Transcribe(t.Context(), f.chunk, tt.options)
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) ||
				!strings.Contains(err.Error(), tt.message) {
				t.Errorf("err = %v, want %v holding %q", err, tt.want, tt.message)
			}

			assertEmpty(t, f.temp)
		})
	}
}

func TestWhisperStopsWhenCancelled(t *testing.T) {
	t.Parallel()

	f := newWhisper(t, "sleep", time.Minute)

	// A cancel, not a deadline: the runner reports any deadline as its timeout.
	ctx, cancel := context.WithCancel(t.Context())
	defer time.AfterFunc(sec, cancel).Stop()

	if _, err := f.whisper.Transcribe(ctx, f.chunk, transcribe.Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestWhisperNeedsItsModel(t *testing.T) {
	t.Parallel()

	f := newWhisper(t, "ok", time.Minute)
	if err := os.Remove(f.model); err != nil {
		t.Fatal(err)
	}

	if _, err := f.whisper.Transcribe(
		t.Context(),
		f.chunk,
		transcribe.Options{},
	); !errors.Is(
		err,
		transcribe.ErrModelMissing,
	) {
		t.Errorf("err = %v", err)
	}
}

func TestNewWhisperRefusesAnIncompleteConfiguration(t *testing.T) {
	t.Parallel()

	runner := newRunner(t, time.Minute)
	abs := filepath.Join(t.TempDir(), "whisper-cli")

	for name, c := range map[string]transcribe.WhisperConfig{
		"no binary":       {Model: "m", Runner: runner},
		"relative binary": {Binary: "whisper-cli", Model: "m", Runner: runner},
		"no model":        {Binary: abs, Runner: runner},
		"no runner":       {Binary: abs, Model: "m"},
	} {
		if _, err := transcribe.NewWhisper(c); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestCheckLanguageAcceptsWhatTheEngineTakes(t *testing.T) {
	t.Parallel()

	for _, tag := range []string{"", "en", "pt-BR", "haw"} {
		if err := transcribe.CheckLanguage(tag); err != nil {
			t.Errorf("CheckLanguage(%q) = %v", tag, err)
		}
	}

	for _, tag := range []string{"auto", "xx", "en pt", "english", "en-invalid!", "en--US", "en-123456789"} {
		if err := transcribe.CheckLanguage(tag); !errors.Is(err, transcribe.ErrUnsupportedLanguage) {
			t.Errorf("CheckLanguage(%q) = %v", tag, err)
		}
	}
}
