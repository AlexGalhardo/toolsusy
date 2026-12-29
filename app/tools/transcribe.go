package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/AlexGalhardo/vukem/z"

	"github.com/AlexGalhardo/transylo/app/abilities"
	"github.com/AlexGalhardo/transylo/app/models"
	"github.com/AlexGalhardo/transylo/internal/audio"
	"github.com/AlexGalhardo/transylo/internal/cpu"
	"github.com/AlexGalhardo/transylo/internal/engine"
	"github.com/AlexGalhardo/transylo/internal/ffmpeg"
	"github.com/AlexGalhardo/transylo/internal/files"
	"github.com/AlexGalhardo/transylo/internal/jobs"
	"github.com/AlexGalhardo/transylo/internal/transcribe"
)

// NameTranscribe is the tool's name in the catalogue, the URL and the API.
const NameTranscribe = "transcribe"

// engineWhisper is whisper.cpp's program, as app/services/engines.go registers
// it.
const engineWhisper = "whisper-cli"

// TranscribeMaxDuration is the longest recording the server transcribes. On
// one CPU the base model took 73 seconds for five minutes of speech, so two
// hours is about half an hour of work, and the small model about three times
// that.
const TranscribeMaxDuration = 2 * time.Hour

const (
	// transcribeTimeout covers the longest recording with a slow model, and
	// the wait for another transcription to end.
	transcribeTimeout = 3 * time.Hour
	// transcribeChunk is how much audio each run of the engine takes. It is
	// what the progress bar advances by; a word on a boundary can be split.
	transcribeChunk = 5 * time.Minute
	// transcribeHeartbeat is how often the last progress is reported again,
	// which is how a cancellation is noticed in the middle of a chunk.
	transcribeHeartbeat = 10 * time.Second
	// transcribePreferredModel is used when nothing was chosen and it is
	// installed: tiny is noticeably worse, and larger ones much slower.
	transcribePreferredModel = "base"
)

// TranscribeFormats returns the files a transcription can write, in the order
// they are written.
func TranscribeFormats() []string { return []string{"txt", "srt", "vtt"} }

// SpeechModels are the speech models installed on this server.
// *transcribe.Store satisfies it.
type SpeechModels interface {
	// Installed returns the names of the installed models, smallest first.
	Installed() ([]string, error)
	// Path returns the file of an installed model.
	Path(name string) (string, error)
}

// Speech is what the transcription tool runs on.
type Speech struct {
	// FFmpeg and Runner take the audio out of the file.
	FFmpeg ffmpeg.Engine
	Runner MediaRunner
	Models SpeechModels
	// Provider returns the engine that transcribes with the model in file,
	// writing any temporary working files inside tempDir.
	Provider func(file, tempDir string) (transcribe.Provider, error)
	// Slots is how many transcriptions run at once in this process; zero means
	// one for every four CPUs of the quota, and at least one.
	Slots int
	// Heartbeat is how often progress is repeated; zero means ten seconds.
	Heartbeat time.Duration
}

// transcribeTools is the transcription domain. It registers nothing, so the
// tool is listed as unavailable, without whisper.cpp, ffmpeg or a model.
func transcribeTools(f *files.Store, e Engines, m *Media) []jobs.Tool {
	if !m.HasFFmpeg() || !e.available(engineWhisper) || e.SpeechRunner == nil {
		return nil
	}

	programs, _ := ffmpegEngine(m.Engines)

	// NewStore only refuses an empty directory, which ModelDir never gives.
	store, err := transcribe.NewStore(transcribe.ModelDir(e.setting))
	if err != nil {
		return nil
	}

	// A directory that cannot be read offers no model: services logs why.
	if installed, err := store.Installed(); err != nil || len(installed) == 0 {
		return nil
	}

	binary, speechRunner := e.path(engineWhisper), e.SpeechRunner

	return []jobs.Tool{NewTranscribe(f, Speech{
		FFmpeg: programs,
		Runner: m.Runner,
		Models: store,
		Provider: func(file, tempDir string) (transcribe.Provider, error) {
			return transcribe.NewWhisper(transcribe.WhisperConfig{
				Binary: binary, Model: file, Runner: speechRunner, TempDir: tempDir,
			})
		},
	})}
}

// Transcribe writes down what is said in an audio or video file.
type Transcribe struct {
	files  *files.Store
	speech Speech
	// slots bounds the transcriptions of this process: each loads its own copy
	// of the model and takes every thread it is given.
	slots chan struct{}
}

// NewTranscribe returns the tool.
func NewTranscribe(f *files.Store, s Speech) *Transcribe {
	if s.Slots <= 0 {
		s.Slots = max(cpu.Limit()/4, 1)
	}

	if s.Heartbeat <= 0 {
		s.Heartbeat = transcribeHeartbeat
	}

	return &Transcribe{files: f, speech: s, slots: make(chan struct{}, s.Slots)}
}

// Name implements jobs.Tool.
func (*Transcribe) Name() string { return NameTranscribe }

// Ability implements jobs.Tool.
func (*Transcribe) Ability() string { return abilities.VideoTranscribe }

// Timeout implements jobs.Tool.
func (*Transcribe) Timeout() time.Duration { return transcribeTimeout }

// Accepted implements jobs.Accepter: every audio and video type the service
// knows.
func (*Transcribe) Accepted() []string { return audio.MIMETypes() }

// Models returns the installed models and the one used when none is chosen.
func (t *Transcribe) Models() (installed []string, preferred string, err error) {
	installed, err = t.speech.Models.Installed()
	if err != nil {
		return nil, "", fmt.Errorf("tools: list the speech models: %w", err)
	}

	return installed, preferredModel(installed), nil
}

func preferredModel(installed []string) string {
	switch {
	case slices.Contains(installed, transcribePreferredModel):
		return transcribePreferredModel
	case len(installed) > 0:
		return installed[0]
	default:
		return ""
	}
}

// TranscribeOptions is the validated input of a transcribe conversion.
type TranscribeOptions struct {
	// Language is the spoken language.
	Language string `json:"language" validate:"trim,max=16" doc:"The spoken language as a BCP 47 tag, such as en or pt-BR. Empty detects it."`
	// Model is the speech model.
	Model string `json:"model" validate:"trim,max=32" doc:"One of the models of GET /api/v1/tools/transcribe/models. Empty uses the server's default. A larger model is more accurate and slower."`
	// Formats are the files to write.
	Formats []string `json:"formats" validate:"max=3,dive,trim,max=8" doc:"Any of txt, srt and vtt. Empty writes all three."`
}

// Normalise fills in what was left out and refuses what this server cannot
// do. installed is the models it has, smallest first.
func (in TranscribeOptions) Normalise(installed []string) (TranscribeOptions, error) {
	in.Language = strings.TrimSpace(in.Language)
	if err := transcribe.CheckLanguage(in.Language); err != nil {
		return TranscribeOptions{}, z.FieldError("options.language",
			"Unknown language. Use a code such as en, pt or es, or leave it empty to detect it.")
	}

	if len(installed) == 0 {
		return TranscribeOptions{}, z.FieldError("options.model", "This server has no speech model installed.")
	}

	in.Model = strings.ToLower(strings.TrimSpace(in.Model))
	if in.Model == "" {
		in.Model = preferredModel(installed)
	}

	if !slices.Contains(installed, in.Model) {
		return TranscribeOptions{}, z.FieldError("options.model",
			"This server does not have that model. It has: "+strings.Join(installed, ", ")+".")
	}

	asked := make([]string, 0, len(in.Formats))
	for _, f := range in.Formats {
		f = strings.ToLower(strings.TrimSpace(f))
		if !slices.Contains(TranscribeFormats(), f) {
			return TranscribeOptions{}, z.FieldError("options.formats",
				"Unknown format. Use any of: "+strings.Join(TranscribeFormats(), ", ")+".")
		}

		asked = append(asked, f)
	}

	in.Formats = TranscribeFormats()
	if len(asked) > 0 {
		in.Formats = slices.DeleteFunc(in.Formats, func(f string) bool { return !slices.Contains(asked, f) })
	}

	return in, nil
}

func (t *Transcribe) parse(raw json.RawMessage) (TranscribeOptions, error) {
	var in TranscribeOptions

	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return TranscribeOptions{}, z.FieldError("options", "The options are not a JSON object.")
		}
	}

	installed, _, err := t.Models()
	if err != nil {
		return TranscribeOptions{}, err
	}

	return in.Normalise(installed)
}

// ValidateOptions implements jobs.OptionsValidator.
func (t *Transcribe) ValidateOptions(raw json.RawMessage) (json.RawMessage, error) {
	opts, err := t.parse(raw)
	if err != nil {
		return nil, err
	}

	out, err := json.Marshal(opts)
	if err != nil {
		return nil, fmt.Errorf("tools: encode the normalised options: %w", err)
	}

	return out, nil
}

// Run implements jobs.Tool.
func (t *Transcribe) Run(ctx context.Context, w jobs.Work) (jobs.Outcome, error) {
	opts, err := t.parse(w.Options)
	if err != nil {
		return jobs.Outcome{}, jobs.Refuse(jobs.UnsupportedInput, err,
			"The speech model chosen for this conversion is not available any more. Submit it again.",
			err.Error())
	}

	input, err := inputFile(ctx, t.files, w, "the transcriber", t.Accepted())
	if err != nil {
		return jobs.Outcome{}, err
	}

	ctx, cancel := context.WithCancel(ctx)

	pulse := &heartbeat{report: w.Report, keepAlive: w.KeepAlive, stop: cancel}

	var beating sync.WaitGroup

	// Waited for after the cancel, so nothing is reported once Run returned.
	defer beating.Wait()
	defer cancel()

	if err := pulse.send(jobs.Step{Percent: 1, Phase: "waiting"}); err != nil {
		return jobs.Outcome{}, err
	}

	beating.Go(func() { pulse.beat(ctx, t.speech.Heartbeat) })

	select {
	case t.slots <- struct{}{}:
		defer func() { <-t.slots }()
	case <-ctx.Done():
		return jobs.Outcome{}, pulse.cause(ctx.Err())
	}

	// The wait for a slot is not charged to the owner's budget.
	started := time.Now()

	result, err := t.hear(ctx, w, pulse, input, opts)
	if err != nil {
		return jobs.Outcome{}, pulse.cause(err)
	}

	outcome := jobs.Outcome{
		Note:  transcriptionNote(result, opts.Model),
		CPUMs: max(time.Since(started).Milliseconds(), 1),
	}

	for _, format := range opts.Formats {
		path, mime, err := writeTranscript(w.Dir, format, result)
		if err != nil {
			return jobs.Outcome{}, jobs.Fail(jobs.DiskFull, err, "write the "+format+" file")
		}

		stored, err := storeResult(ctx, t.files, w, input, path, mime)
		if err != nil {
			return jobs.Outcome{}, pulse.cause(err)
		}

		outcome.BytesOut += stored.BytesOut
	}

	return outcome, nil
}

// transcriptionNote is what the owner is told beside the files.
func transcriptionNote(result transcribe.Result, model string) string {
	note := fmt.Sprintf("%s model, %d segments.", model, len(result.Segments))
	if result.Language != "" {
		note = fmt.Sprintf("Language %q, %s", result.Language, note)
	}

	return note
}

// hear takes the audio out of the file and returns what was said in it.
func (t *Transcribe) hear(
	ctx context.Context,
	w jobs.Work,
	pulse *heartbeat,
	input models.File,
	opts TranscribeOptions,
) (transcribe.Result, error) {
	if err := pulse.send(jobs.Step{Percent: 2, Phase: "reading"}); err != nil {
		return transcribe.Result{}, err
	}

	local, err := localInput(ctx, t.files, w, input)
	if err != nil {
		return transcribe.Result{}, err
	}

	model, err := t.speech.Models.Path(opts.Model)
	if err != nil {
		return transcribe.Result{}, classifyTranscription(err)
	}

	provider, err := t.speech.Provider(model, w.Dir)
	if err != nil {
		return transcribe.Result{}, jobs.Fail(jobs.Internal, err, "configure the speech engine")
	}

	if err := pulse.send(jobs.Step{Percent: 3, Phase: "extracting audio"}); err != nil {
		return transcribe.Result{}, err
	}

	result, err := transcribe.Pipeline{
		Engine:        t.speech.FFmpeg,
		Runner:        t.speech.Runner,
		Provider:      provider,
		TempDir:       w.Dir,
		ChunkDuration: transcribeChunk,
		MaxDuration:   TranscribeMaxDuration,
		Workers:       1,
		Progress: func(done, total int) error {
			return pulse.send(jobs.Step{
				Percent: 5 + 90*done/total,
				Phase:   "transcribing",
				Message: fmt.Sprintf("Transcribed %d of %d parts of %s.", done, total, input.Name),
			})
		},
	}.Run(ctx, local, transcribe.Options{Language: opts.Language})
	if err != nil {
		return transcribe.Result{}, classifyTranscription(err)
	}

	if len(result.Segments) == 0 {
		return transcribe.Result{}, jobs.Refuse(jobs.UnsupportedInput, nil,
			"No speech was recognised in that recording.", "the engine returned no segments")
	}

	if err := pulse.send(jobs.Step{Percent: 96, Phase: "storing"}); err != nil {
		return transcribe.Result{}, err
	}

	return result, nil
}

// writeTranscript writes result in format into dir and returns the file and
// its media type.
func writeTranscript(dir, format string, result transcribe.Result) (path, mime string, err error) {
	writers := map[string]struct {
		mime  string
		write func(io.Writer, transcribe.Result) error
	}{
		"txt": {"text/plain", transcribe.WriteTXT},
		"srt": {"application/x-subrip", transcribe.WriteSRT},
		"vtt": {"text/vtt", transcribe.WriteVTT},
	}

	writer, ok := writers[format]
	if !ok {
		return "", "", fmt.Errorf("tools: unknown transcript format %q", format)
	}

	path = filepath.Join(dir, "transcript."+format)

	f, err := os.Create(path)
	if err != nil {
		return "", "", fmt.Errorf("tools: create the transcript: %w", err)
	}

	if err := errors.Join(writer.write(f, result), f.Close()); err != nil {
		return "", "", fmt.Errorf("tools: write the transcript: %w", err)
	}

	return path, writer.mime, nil
}

// classifyTranscription maps the errors of a transcription onto the taxonomy.
func classifyTranscription(err error) error {
	switch {
	case errors.Is(err, transcribe.ErrNoAudio), errors.Is(err, ffmpeg.ErrNoStreams):
		return jobs.Refuse(jobs.UnsupportedInput, err, "That file has no audio to transcribe.", err.Error())
	case errors.Is(err, transcribe.ErrTooLong):
		return jobs.Refuse(jobs.InputTooLarge, err,
			fmt.Sprintf("That recording is too long. The limit is %g hours.", TranscribeMaxDuration.Hours()),
			err.Error())
	case errors.Is(err, transcribe.ErrModelMissing):
		return jobs.Refuse(jobs.EngineFailure, err, "The speech model is not installed on this server.", err.Error())
	case errors.Is(err, engine.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return jobs.Refuse(jobs.Timeout, err,
			"The transcription took too long. Try a shorter recording or a smaller model.", err.Error())
	}

	if failed, ok := errors.AsType[*ffmpeg.EngineError](err); ok {
		return engineFailure(err, string(failed.Kind), failed.Error())
	}

	if _, ok := errors.AsType[*engine.ExitError](err); ok ||
		errors.Is(err, transcribe.ErrNoOutput) ||
		errors.Is(err, transcribe.ErrInvalidSegment) {
		return jobs.Refuse(jobs.EngineFailure, err, "The speech engine could not transcribe that file.", err.Error())
	}

	return jobs.Fail(jobs.Internal, err, "the transcription failed")
}

// heartbeat reports progress and refreshes liveness while a long chunk runs,
// so that the owner's cancellation is noticed without flooding the event trail
// and the reaper does not take a slow chunk for abandoned.
type heartbeat struct {
	report    func(jobs.Step) error
	keepAlive func() error
	stop      context.CancelFunc

	mu   sync.Mutex
	step jobs.Step
	err  error
}

// send reports step. Once a report was refused the run is over, and every
// later call returns that refusal.
func (h *heartbeat) send(step jobs.Step) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.step = step

	if h.err == nil {
		h.err = h.report(h.step)
		if h.err != nil {
			h.stop()
		}
	}

	return h.err
}

// ping checks liveness without recording a new progress event. A transient
// store error on a heartbeat tick does not kill an in-flight transcription;
// only an explicit cancellation does.
func (h *heartbeat) ping() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.err != nil {
		return h.err
	}

	var err error
	if h.keepAlive != nil {
		err = h.keepAlive()
	} else {
		err = h.report(h.step)
	}

	if err == nil {
		return nil
	}

	if convErr, ok := errors.AsType[*jobs.ConversionError](err); ok && convErr.Type == jobs.CancelledByUser {
		h.err = err
		h.stop()

		return h.err
	}

	return nil
}

// beat refreshes liveness until ctx ends.
func (h *heartbeat) beat(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := h.ping(); err != nil {
				return
			}
		}
	}
}

// cause returns the refusal of a report when there was one, since it is why
// the run stopped, and err otherwise.
func (h *heartbeat) cause(err error) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.err != nil {
		return h.err
	}

	return err
}
