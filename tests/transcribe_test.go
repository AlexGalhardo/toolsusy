package tests

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	vukem "github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/vukemtest"

	"github.com/AlexGalhardo/transylo/app/services"
	"github.com/AlexGalhardo/transylo/app/tools"
	"github.com/AlexGalhardo/transylo/bootstrap"
	"github.com/AlexGalhardo/transylo/internal/engine"
	"github.com/AlexGalhardo/transylo/internal/ffmpeg"
	"github.com/AlexGalhardo/transylo/internal/files"
	"github.com/AlexGalhardo/transylo/internal/jobs"
	"github.com/AlexGalhardo/transylo/internal/transcribe"
)

// The transcription tool through HTTP: the submission, the worker, the three
// files and the refusals. ffmpeg and whisper.cpp are stood in for, so this
// runs on any machine; internal/transcribe covers both against the real ones.

// wavOf is a silent 16 kHz mono 16-bit WAV of the given length.
func wavOf(d time.Duration) []byte {
	data := int(d.Milliseconds()) * 32

	b := []byte("RIFF")
	b = binary.LittleEndian.AppendUint32(b, uint32(36+data))
	b = append(b, "WAVEfmt "...)
	b = binary.LittleEndian.AppendUint32(b, 16)

	for _, v := range []uint16{1, 1} {
		b = binary.LittleEndian.AppendUint16(b, v)
	}

	b = binary.LittleEndian.AppendUint32(b, 16000)
	b = binary.LittleEndian.AppendUint32(b, 32000)
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(data))

	return append(b, make([]byte, data)...)
}

// splitter answers ffprobe for a recording with sound and cuts it into the
// given number of one-second chunks.
type splitter struct{ chunks int }

func (s splitter) Run(_ context.Context, cmd engine.Command) (engine.Result, error) {
	if cmd.Path == "ffprobe" {
		_, err := io.WriteString(cmd.Stdout,
			`{"format":{"duration":"2.0"},"streams":[{"codec_type":"audio","codec_name":"pcm_s16le"}]}`)

		return engine.Result{}, err
	}

	for i := range s.chunks {
		name := filepath.Join(cmd.Dir, fmt.Sprintf("chunk-%05d.wav", i))
		if err := os.WriteFile(name, wavOf(time.Second), 0o600); err != nil {
			return engine.Result{}, err
		}
	}

	return engine.Result{}, nil
}

type installed []string

func (m installed) Installed() ([]string, error) { return m, nil }

func (m installed) Path(name string) (string, error) {
	if !slices.Contains(m, name) {
		return "", transcribe.ErrModelMissing
	}

	return name, nil
}

type voice func(context.Context, transcribe.Chunk, transcribe.Options) (transcribe.Result, error)

func (voice) Info() transcribe.Info { return transcribe.Info{ID: "fake"} }

func (v voice) Transcribe(ctx context.Context, c transcribe.Chunk, o transcribe.Options) (transcribe.Result, error) {
	return v(ctx, c, o)
}

// hello says one sentence in every chunk.
func hello(_ context.Context, c transcribe.Chunk, _ transcribe.Options) (transcribe.Result, error) {
	return transcribe.Result{Language: "en", Segments: []transcribe.Segment{
		{Start: 0, End: 500 * time.Millisecond, Text: "Hello at " + strconv.Itoa(int(c.Offset/time.Second)) + "."},
	}}, nil
}

// speechApp is the app with a transcription tool that runs speak.
func speechApp(t *testing.T, speak voice) *vukemtest.App {
	t.Helper()

	conversions := services.NewConversions()
	conversions.SetExtraTools(func(f *files.Store) []jobs.Tool {
		return []jobs.Tool{tools.NewTranscribe(f, tools.Speech{
			FFmpeg:    ffmpeg.Engine{FFmpeg: "ffmpeg", FFprobe: "ffprobe"},
			Runner:    splitter{chunks: 2},
			Models:    installed{"tiny", "base"},
			Provider:  func(_, _ string) (transcribe.Provider, error) { return speak, nil },
			Heartbeat: 20 * time.Millisecond,
		})}
	})

	// The queue of a deploy, so a submission returns before the work runs.
	env := sandbox(t)
	env["QUEUE_CONNECTION"] = "database"

	return vukemtest.New(t, func(opts ...vukem.Option) (*vukem.App, error) {
		return bootstrap.NewWithConversions(conversions, opts...)
	}, vukemtest.Options{Env: env})
}

func submitTranscription(
	t *testing.T,
	app *vukemtest.App,
	key, fileID string,
	options map[string]any,
) *vukemtest.Response {
	t.Helper()

	return app.Client(t).WithHeader("Authorization", "Bearer "+key).
		PostJSON("/api/v1/tools/transcribe", map[string]any{"file_id": fileID, "options": options})
}

func idOf(t *testing.T, r *vukemtest.Response) string {
	t.Helper()

	id, _ := r.JSONPath("id")

	s, _ := id.(string)
	if s == "" {
		t.Fatalf("no conversion id:\n%s", r.Body())
	}

	return s
}

func showConversion(t *testing.T, app *vukemtest.App, key, id string) *vukemtest.Response {
	t.Helper()

	return app.Client(t).WithHeader("Authorization", "Bearer "+key).Get("/api/v1/conversions/" + id).AssertOK()
}

func TestATranscriptionRunsFromUploadToThreeDownloads(t *testing.T) {
	t.Parallel()

	app := speechApp(t, hello)
	key := issueKey(t, app, "speech@example.com", "video:transcribe")
	fileID := upload(t, app, key, "talk.wav", wavOf(2*time.Second))

	id := idOf(t, submitTranscription(t, app, key, fileID, map[string]any{}).AssertCreated())
	drain(t, app)

	done := showConversion(t, app, key, id)
	if status, _ := done.JSONPath("status"); status != string(jobs.Finished) {
		t.Fatalf("status = %v:\n%s", status, done.Body())
	}

	if note, _ := done.JSONPath("note"); note != `Language "en", base model, 2 segments.` {
		t.Errorf("note = %v", note)
	}

	want := map[string]string{
		"talk.txt": "Hello at 0.\nHello at 1.\n",
		"talk.srt": "1\n00:00:00,000 --> 00:00:00,500\nHello at 0.\n\n" +
			"2\n00:00:01,000 --> 00:00:01,500\nHello at 1.\n\n",
		"talk.vtt": "WEBVTT\n\n00:00:00.000 --> 00:00:00.500\nHello at 0.\n\n" +
			"00:00:01.000 --> 00:00:01.500\nHello at 1.\n\n",
	}

	outputs := outputsOf(t, app, id)
	if len(outputs) != len(want) {
		t.Fatalf("outputs = %d, want %d", len(outputs), len(want))
	}

	for _, f := range outputs {
		if got := fetch(t, app, f); got != want[f.Name] {
			t.Errorf("%s holds %q, want %q", f.Name, got, want[f.Name])
		}
	}

	events := stream(t, app, key, id, "0", time.Second)
	if trail := strings.Join(events, "\n"); !strings.Contains(trail, "Transcribed 1 of 2 parts") {
		t.Errorf("the trail does not show the progress of each part:\n%s", trail)
	}
}

func TestOnlyTheFormatsAskedForAreWritten(t *testing.T) {
	t.Parallel()

	var asked transcribe.Options

	app := speechApp(t, func(ctx context.Context, c transcribe.Chunk, o transcribe.Options) (transcribe.Result, error) {
		asked = o

		return hello(ctx, c, o)
	})
	key := issueKey(t, app, "srt@example.com", "video:transcribe")
	fileID := upload(t, app, key, "talk.wav", wavOf(2*time.Second))

	id := idOf(t, submitTranscription(t, app, key, fileID,
		map[string]any{"formats": []string{"SRT"}, "language": "pt-BR", "model": "tiny"}).AssertCreated())
	drain(t, app)

	outputs := outputsOf(t, app, id)
	if len(outputs) != 1 || outputs[0].Name != "talk.srt" {
		t.Errorf("outputs = %+v", outputs)
	}

	if asked.Language != "pt-BR" {
		t.Errorf("language = %q", asked.Language)
	}
}

func TestTranscriptionOptionsAreRefusedAtSubmission(t *testing.T) {
	t.Parallel()

	app := speechApp(t, hello)
	key := issueKey(t, app, "refused@example.com", "video:transcribe")
	fileID := upload(t, app, key, "talk.wav", wavOf(time.Second))

	tests := map[string]struct {
		options map[string]any
		field   string
		says    string
	}{
		"model":    {map[string]any{"model": "large-v3-turbo"}, "options.model", "tiny, base"},
		"language": {map[string]any{"language": "xx"}, "options.language", "Unknown language"},
		"format":   {map[string]any{"formats": []string{"pdf"}}, "options.formats", "txt, srt, vtt"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := submitTranscription(t, app, key, fileID, tt.options).AssertStatus(http.StatusUnprocessableEntity)

			if body := r.Body(); !strings.Contains(body, tt.field) || !strings.Contains(body, tt.says) {
				t.Errorf("want %s saying %q:\n%s", tt.field, tt.says, body)
			}
		})
	}
}

func TestTranscriptionNeedsItsAbility(t *testing.T) {
	t.Parallel()

	app := speechApp(t, hello)
	key := issueKey(t, app, "audio-only@example.com", "audio:convert")
	fileID := upload(t, app, key, "talk.wav", wavOf(time.Second))

	submitTranscription(t, app, key, fileID, map[string]any{}).AssertStatus(http.StatusForbidden)
}

func TestARecordingWithNoSpeechSaysSo(t *testing.T) {
	t.Parallel()

	app := speechApp(t, func(context.Context, transcribe.Chunk, transcribe.Options) (transcribe.Result, error) {
		return transcribe.Result{}, nil
	})
	key := issueKey(t, app, "silence@example.com", "video:transcribe")
	fileID := upload(t, app, key, "quiet.wav", wavOf(time.Second))

	id := idOf(t, submitTranscription(t, app, key, fileID, map[string]any{}).AssertCreated())
	drain(t, app)

	r := showConversion(t, app, key, id)
	if status, _ := r.JSONPath("status"); status != string(jobs.Errored) {
		t.Fatalf("status = %v:\n%s", status, r.Body())
	}

	if message, _ := r.JSONPath("error_message"); message != "No speech was recognised in that recording." {
		t.Errorf("error_message = %v", message)
	}
}

// Cancelling while the engine is in the middle of a chunk stops it: the next
// progress report is what notices.
func TestCancellingStopsTheEngineInTheMiddleOfAChunk(t *testing.T) {
	t.Parallel()

	started, stopped := make(chan struct{}), make(chan error, 1)

	app := speechApp(t, func(ctx context.Context, _ transcribe.Chunk, _ transcribe.Options) (transcribe.Result, error) {
		close(started)

		select {
		case <-ctx.Done():
			stopped <- ctx.Err()
		case <-time.After(30 * time.Second):
			stopped <- errors.New("the engine was never stopped")
		}

		return transcribe.Result{}, ctx.Err()
	})
	key := issueKey(t, app, "cancel@example.com", "video:transcribe")
	fileID := upload(t, app, key, "long.wav", wavOf(2*time.Second))
	id := idOf(t, submitTranscription(t, app, key, fileID, map[string]any{}).AssertCreated())

	worked := make(chan struct{})

	go func() {
		defer close(worked)

		drain(t, app)
	}()

	select {
	case <-started:
	case <-worked:
		t.Fatalf("the worker ended before the engine ran:\n%s", showConversion(t, app, key, id).Body())
	}

	app.Client(t).WithHeader("Authorization", "Bearer "+key).Delete("/api/v1/conversions/" + id).AssertOK()

	if err := <-stopped; !errors.Is(err, context.Canceled) {
		t.Error(err)
	}

	<-worked

	if status, _ := showConversion(t, app, key, id).JSONPath("status"); status != string(jobs.Cancelled) {
		t.Errorf("status = %v", status)
	}

	if outputs := outputsOf(t, app, id); len(outputs) != 0 {
		t.Errorf("a cancelled transcription left %d files", len(outputs))
	}
}

func TestTheSpeechModelsAreListedAndThePageRenders(t *testing.T) {
	t.Parallel()

	app := speechApp(t, hello)

	r := app.Client(t).Get("/api/v1/tools/transcribe/models").AssertOK()

	if available, _ := r.JSONPath("available"); available != true {
		t.Errorf("available = %v:\n%s", available, r.Body())
	}

	if preferred, _ := r.JSONPath("default_model"); preferred != "base" {
		t.Errorf("default_model = %v", preferred)
	}

	app.Client(t).ActingAs("web", verifiedUser(t, app)).Get("/tools/transcribe").AssertOK().
		AssertInertia("Tools/ToolForm")
}

// Without whisper.cpp the tool is not registered: it cannot be submitted, the
// capabilities say so and it has no page.
func TestAServerWithoutASpeechEngineDoesNotOfferTranscription(t *testing.T) {
	t.Parallel()

	env := sandbox(t)
	env["WHISPER_PATH"] = filepath.Join(t.TempDir(), "no-whisper-here")

	app := vukemtest.New(t, bootstrap.New, vukemtest.Options{Env: env})
	key := issueKey(t, app, "nowhisper@example.com", "video:transcribe")
	fileID := upload(t, app, key, "talk.wav", wavOf(time.Second))

	submitTranscription(t, app, key, fileID, map[string]any{}).AssertStatus(http.StatusServiceUnavailable)

	r := app.Client(t).Get("/api/v1/tools/transcribe/models").AssertOK()
	if available, _ := r.JSONPath("available"); available != false {
		t.Errorf("available = %v:\n%s", available, r.Body())
	}

	// A page that does not exist sends the visitor home.
	page := app.Client(t).ActingAs("web", verifiedUser(t, app)).Get("/tools/transcribe")
	if page.Status() != http.StatusFound || page.Header("Location") != "/" {
		t.Errorf("GET /tools/transcribe = %d to %q", page.Status(), page.Header("Location"))
	}
}

// The page's picker and the tool have to agree about what can be transcribed.
func TestTheTranscriptionFormAcceptsWhatTheToolReads(t *testing.T) {
	t.Parallel()

	src := readFile(t, "../resources/js/lib/forms/transcribe.ts")

	_, rest, found := strings.Cut(src, "const media = [")
	list, _, closed := strings.Cut(rest, "]")

	if !found || !closed {
		t.Fatal("the form table has no media list")
	}

	var offered []string

	for part := range strings.SplitSeq(list, ",") {
		if quoted := strings.TrimSpace(part); quoted != "" {
			value, err := strconv.Unquote(quoted)
			if err != nil {
				t.Fatalf("%s is not a quoted string: %v", quoted, err)
			}

			offered = append(offered, value)
		}
	}

	accepted := tools.NewTranscribe(nil, tools.Speech{}).Accepted()

	slices.Sort(offered)
	slices.Sort(accepted)

	if !slices.Equal(offered, accepted) {
		t.Errorf("the form offers %v, the tool reads %v", offered, accepted)
	}
}
