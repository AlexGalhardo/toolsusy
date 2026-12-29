package transcribe

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/cpu"
	"github.com/AlexGalhardo/toolsusy/internal/engine"
)

// Errors of the local engine.
var (
	ErrModelMissing        = errors.New("transcribe: the model is not installed")
	ErrUnsupportedLanguage = errors.New("transcribe: unsupported language")
	ErrNoDiarization       = errors.New("transcribe: this engine cannot tell speakers apart")
	ErrNoOutput            = errors.New("transcribe: the engine wrote no result")
)

// Runner runs one engine subprocess under limits; engine.Runner satisfies it.
type Runner interface {
	Run(ctx context.Context, cmd engine.Command) (engine.Result, error)
}

// whisperThreads is the most threads one whisper-cli uses unless asked: its own
// default.
const whisperThreads = 4

// EngineLimits are the limits of the engine.Runner that runs whisper-cli. A
// transcription is much heavier than the conversions the app's shared runner
// is sized for: the model is loaded in memory, and RLIMIT_CPU adds up the time
// of every thread.
func EngineLimits() engine.Limits {
	return engine.Limits{
		Timeout:      time.Hour,
		AddressSpace: 8 << 30,
		CPU:          whisperThreads * time.Hour,
		FileSize:     64 << 20,
		Processes:    128,
		OpenFiles:    256,
	}
}

// WhisperConfig is where the local engine is.
type WhisperConfig struct {
	// Binary is the absolute path of whisper-cli.
	Binary string
	// Model is the path of a ggml model file.
	Model string
	// Runner should be built with [EngineLimits].
	Runner Runner
	// Threads per process; zero means up to four, within the CPU quota.
	Threads int
	// TempDir holds the working directories; empty means the system's.
	TempDir string
}

// Whisper is the [Provider] that runs whisper.cpp's whisper-cli on this
// machine.
type Whisper struct{ c WhisperConfig }

// NewWhisper checks the configuration and returns the provider.
func NewWhisper(c WhisperConfig) (*Whisper, error) {
	switch {
	case !filepath.IsAbs(c.Binary):
		return nil, fmt.Errorf("transcribe: the path of whisper-cli must be absolute, got %q", c.Binary)
	case c.Model == "":
		return nil, errors.New("transcribe: no model file")
	case c.Runner == nil:
		return nil, errors.New("transcribe: no engine runner")
	}

	model, err := filepath.Abs(c.Model)
	if err != nil {
		return nil, fmt.Errorf("transcribe: resolve the model path: %w", err)
	}

	c.Model = model

	if c.Threads <= 0 {
		c.Threads = min(cpu.Limit(), whisperThreads)
	}

	return &Whisper{c: c}, nil
}

// Info implements [Provider].
func (*Whisper) Info() Info { return Info{ID: "whisper.cpp"} }

// Transcribe implements [Provider]. The chunk must be a WAV whisper-cli reads:
// [Pipeline] writes 16 kHz mono 16-bit.
func (w *Whisper) Transcribe(ctx context.Context, c Chunk, o Options) (Result, error) {
	if o.Diarize {
		return Result{}, ErrNoDiarization
	}

	language, err := whisperLanguage(o.Language)
	if err != nil {
		return Result{}, err
	}

	if info, err := os.Stat(w.c.Model); err != nil || !info.Mode().IsRegular() {
		return Result{}, fmt.Errorf("%w: %s", ErrModelMissing, w.c.Model)
	}

	input, err := filepath.Abs(c.Path)
	if err != nil {
		return Result{}, fmt.Errorf("transcribe: resolve the audio path: %w", err)
	}

	dir, err := os.MkdirTemp(w.c.TempDir, "whisper-*")
	if err != nil {
		return Result{}, fmt.Errorf("transcribe: create the working directory: %w", err)
	}
	defer removeDir(ctx, dir)

	// The result is read from the -oj file; -of takes its path without the
	// extension, relative to the working directory.
	run, err := w.c.Runner.Run(ctx, engine.Command{
		Path: w.c.Binary,
		Args: []string{
			"-m", w.c.Model,
			"-f", input,
			"-l", language,
			"-t", strconv.Itoa(w.c.Threads),
			"-np",
			"-oj",
			"-of", "result",
		},
		Dir: dir,
	})
	if err != nil {
		return Result{}, fmt.Errorf("transcribe: run whisper-cli: %w", err)
	}

	result, err := readWhisperResult(filepath.Join(dir, "result.json"), c.Duration)
	// whisper-cli exits 0 on an argument it does not know.
	if errors.Is(err, fs.ErrNotExist) {
		why, _, _ := strings.Cut(run.Stderr, "\n")

		return Result{}, fmt.Errorf("%w: %s", ErrNoOutput, why)
	}

	return result, err
}

// maxResultBytes is far above the JSON of one chunk of speech.
const maxResultBytes = 16 << 20

// whisperOutput is the part of output_json (examples/cli/cli.cpp) read here.
// Offsets are in milliseconds.
type whisperOutput struct {
	Result struct {
		Language string `json:"language"`
	} `json:"result"`
	Transcription []struct {
		Offsets struct {
			From int64 `json:"from"`
			To   int64 `json:"to"`
		} `json:"offsets"`
		Text string `json:"text"`
	} `json:"transcription"`
}

// readWhisperResult reads the JSON file, keeping the times within the chunk
// when its duration is known: whisper.cpp can end a segment past the audio.
func readWhisperResult(path string, duration time.Duration) (Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return Result{}, fmt.Errorf("transcribe: open the result: %w", err)
	}
	defer f.Close()

	var out whisperOutput

	body := &jsonStrings{r: bufio.NewReader(io.LimitReader(f, maxResultBytes))}
	if err := json.NewDecoder(body).Decode(&out); err != nil {
		return Result{}, fmt.Errorf("transcribe: read the result: %w", err)
	}

	if out.Transcription == nil {
		return Result{}, errors.New("transcribe: read the result: there is no transcription in it")
	}

	at := func(ms int64) time.Duration {
		d := time.Duration(ms) * time.Millisecond
		if duration > 0 {
			return min(d, duration)
		}

		return d
	}

	var r Result

	for _, s := range out.Transcription {
		r.Segments = append(r.Segments, Segment{Start: at(s.Offsets.From), End: at(s.Offsets.To), Text: s.Text})
	}

	// With no speech the language is a guess, and Join takes the first one.
	if len(r.Segments) > 0 {
		r.Language = out.Result.Language
	}

	return r, nil
}

// jsonStrings turns the raw control characters inside JSON strings into
// spaces: whisper-cli escapes only quotes and backslashes.
type jsonStrings struct {
	r                io.Reader
	inString, escape bool
}

func (j *jsonStrings) Read(p []byte) (int, error) {
	n, err := j.r.Read(p)

	for i, c := range p[:n] {
		switch {
		case !j.inString:
			j.inString = c == '"'
		case c < ' ':
			p[i], j.escape = ' ', false
		case j.escape:
			j.escape = false
		case c == '\\':
			j.escape = true
		case c == '"':
			j.inString = false
		}
	}

	return n, err
}

// whisperLanguage turns a BCP 47 tag into what -l takes: the primary subtag,
// or "auto". whisper-cli assumes English without it, and exits 0 without a
// result on a code it does not know.
func whisperLanguage(tag string) (string, error) {
	if tag == "" {
		return "auto", nil
	}

	parts := strings.Split(strings.ToLower(tag), "-")
	for _, p := range parts {
		if p == "" || len(p) > 8 || !isASCIIAlphaNum(p) {
			return "", fmt.Errorf("%w: %q", ErrUnsupportedLanguage, tag)
		}
	}

	primary := parts[0]
	// The keys of g_lang in src/whisper.cpp of whisper.cpp v1.9.6.
	const known = " en zh de es ru ko fr ja pt tr pl ca nl ar sv it id hi fi vi he uk el ms cs ro da hu ta no th " +
		"ur hr bg lt la mi ml cy sk te fa lv bn sr az sl kn et mk br eu is hy ne mn bs kk sq sw gl mr pa si km " +
		"sn yo so af oc ka be tg sd gu am yi lo uz fo ht ps tk nn mt sa lb my bo tl mg as tt haw ln ha ba jw su yue "

	if !strings.Contains(known, " "+primary+" ") {
		return "", fmt.Errorf("%w: %q", ErrUnsupportedLanguage, tag)
	}

	return primary, nil
}

func isASCIIAlphaNum(s string) bool {
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}

	return true
}

// CheckLanguage reports whether [Whisper] can be asked for tag: empty, to
// detect the language, or a BCP 47 tag of one it knows. It lets a caller
// refuse a bad choice before any work starts.
func CheckLanguage(tag string) error {
	_, err := whisperLanguage(tag)

	return err
}

// removeDir deletes a working directory, which holds the user's audio or text,
// and reports when it cannot.
func removeDir(ctx context.Context, dir string) {
	if err := os.RemoveAll(dir); err != nil {
		slog.WarnContext(ctx, "transcribe: working directory not removed", "dir", dir, "error", err)
	}
}
