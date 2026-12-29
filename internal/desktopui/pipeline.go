package desktopui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // header decoding for the file list
	_ "image/jpeg" // header decoding for the file list
	_ "image/png"  // header decoding for the file list
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	vukem "github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/queue"
	"github.com/AlexGalhardo/vukem/upload"
	_ "golang.org/x/image/bmp"  // header decoding for the file list
	_ "golang.org/x/image/tiff" // header decoding for the file list
	_ "golang.org/x/image/webp" // header decoding for the file list

	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/app/services"
	"github.com/AlexGalhardo/toolsusy/app/tools"
	"github.com/AlexGalhardo/toolsusy/internal/cpu"
	"github.com/AlexGalhardo/toolsusy/internal/detect"
	"github.com/AlexGalhardo/toolsusy/internal/editor"
	"github.com/AlexGalhardo/toolsusy/internal/engine"
	vipsimage "github.com/AlexGalhardo/toolsusy/internal/image"
	"github.com/AlexGalhardo/toolsusy/internal/ingest"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
	"github.com/AlexGalhardo/toolsusy/internal/pdf"
)

const (
	toolImageConvert  = "image-convert"
	toolPDFMerge      = "pdf-merge"
	toolVideoCompress = "video-compress"
)

// screenError is a sentence written for the person, shown on the screen as it
// is.
type screenError string

func (e screenError) Error() string { return string(e) }

// ErrEngineMissing means this computer lacks a program the tool runs.
var ErrEngineMissing = errors.New("desktopui: the engine of this tool is not installed")

// pipeline runs the native screens through the web app's pipeline: the same
// ingestion, validation, limits, sandboxed engines, queue and history rows.
type pipeline struct {
	backend *Backend
	conv    *services.Conversions
	ingest  *ingest.Ingester
	// stubbed names the tools a test stands in for.
	stubbed map[string]bool
	// has reports whether this computer can run an engine.
	has func(engine string) bool

	stopWorker context.CancelFunc
	workerDone chan struct{}
}

// workerStopTimeout is how long a shutdown waits for a running engine before it
// is killed.
const workerStopTimeout = 5 * time.Second

// pollEvery is how often a waiting screen reads the conversion's row.
const pollEvery = 50 * time.Millisecond

func startPipeline(b *Backend, app *vukem.App, conv *services.Conversions, stubbed map[string]bool) (*pipeline, error) {
	in, err := ingest.New(ingest.Options{
		Files:    conv.Files(),
		Accepted: detect.Types(),
		MaxBytes: services.MaxUploadBytes(app),
		Log:      app.Log,
	})
	if err != nil {
		return nil, fmt.Errorf("desktopui: build the file intake: %w", err)
	}

	q, err := app.Queue()
	if err != nil {
		return nil, fmt.Errorf("desktopui: open the queue: %w", err)
	}

	ctx, stop := context.WithCancel(context.Background())
	p := &pipeline{
		backend:    b,
		conv:       conv,
		ingest:     in,
		stubbed:    stubbed,
		stopWorker: stop,
		workerDone: make(chan struct{}),
	}
	p.has = p.hasEngine

	// A run cut short by a crash never got to forget its passwords.
	p.forgetSecrets(ctx, "")

	go func() {
		defer close(p.workerDone)

		if err := q.Work(ctx, queue.WorkOptions{
			Concurrency: cpu.Limit(),
			Sleep:       pollEvery,
			StopTimeout: workerStopTimeout,
		}); err != nil {
			slog.Error("desktopui: the conversion worker stopped", "err", err)
		}
	}()

	// Files an earlier run stored and never collected.
	if _, err := conv.Files().Sweep(ctx, 500); err != nil {
		slog.Warn("desktopui: could not remove expired files", "err", err)
	}

	return p, nil
}

// close stops the worker and waits until its jobs have ended.
func (p *pipeline) close(ctx context.Context) error {
	p.stopWorker()

	select {
	case <-p.workerDone:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("desktopui: waiting for the worker: %w", ctx.Err())
	}
}

// tool returns the pipeline tool when this computer can run it.
func (p *pipeline) tool(name string) (jobs.Tool, bool) {
	tool, ok := p.conv.Pipeline().Tool(name)
	if !ok {
		return nil, false
	}

	if len(p.missing(name)) > 0 {
		return nil, false
	}

	return tool, true
}

// hasEngine reports whether the engine was found, and for libvips and FFmpeg
// whether it also passed the probe at boot.
func (p *pipeline) hasEngine(name string) bool {
	if !p.conv.Engines().Has(name) {
		return false
	}

	switch name {
	case engineVips, engineVipsHeader, engineFFmpeg, engineFFprobe:
		return p.conv.Media().Engines.Has(name)
	}

	return true
}

// missing lists the engines a tool needs that this computer cannot run.
func (p *pipeline) missing(name string) []string {
	if p.stubbed[name] {
		return nil
	}

	var out []string

	for _, engine := range enginesOf(name) {
		if !p.has(engine) {
			out = append(out, engine)
		}
	}

	return out
}

// reads reports whether the tool takes files of this kind. A tool that states
// no types takes every one the intake stores, and so does a tool that is not
// registered for want of an engine: its screen says so and does not start.
func (p *pipeline) reads(name string, kind detect.Kind) bool {
	accepter, ok := p.accepter(name)

	return !ok || slices.Contains(accepter.Accepted(), kind.MIME)
}

func (p *pipeline) accepter(name string) (jobs.Accepter, bool) {
	tool, ok := p.conv.Pipeline().Tool(name)
	if !ok {
		return nil, false
	}

	accepter, ok := tool.(jobs.Accepter)

	return accepter, ok
}

// extensionAliases are the other spellings the file dialog has to offer.
var extensionAliases = map[string]string{".jpg": "jpeg", ".tiff": "tif", ".p12": "pfx"}

// extensions are the dialog's filter for a tool, empty for any file.
func (p *pipeline) extensions(name string) []string {
	accepter, ok := p.accepter(name)
	if !ok {
		return nil
	}

	var out []string

	for _, mime := range accepter.Accepted() {
		kind, ok := detect.KindOf(mime)
		if !ok || kind.Extension == "" {
			continue
		}

		for _, ext := range []string{strings.TrimPrefix(kind.Extension, "."), extensionAliases[kind.Extension]} {
			if ext != "" && !slices.Contains(out, ext) {
				out = append(out, ext)
			}
		}
	}

	return out
}

// savedFile is one result written to the output folder.
type savedFile struct {
	Path  string
	Name  string
	Bytes int64
}

// request is one conversion of files on this computer.
type request struct {
	tool      string
	inputs    []string
	options   any
	outputDir string
	// baseName names the results; empty keeps the name the tool gave each one.
	baseName string
	progress func(percent int)
	// secret says the options hold a password, to be forgotten after the run.
	secret bool
}

// run stores the inputs, submits one conversion, waits for it and writes its
// results into the output folder. Cancelling ctx cancels the conversion.
func (p *pipeline) run(ctx context.Context, r request) ([]savedFile, error) {
	userID := p.backend.signedInID()
	if userID == "" {
		return nil, ErrSignedOut
	}

	// Checked after reading the account: a sign-out cancels ctx before the
	// account changes, so a live ctx means userID is the one that asked.
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	tool, ok := p.tool(r.tool)
	if !ok {
		return nil, ErrEngineMissing
	}

	options, err := encodeOptions(r.options)
	if err != nil {
		return nil, err
	}

	var stored []models.File

	// The copies in the app's storage are not the person's files: once the
	// results are in the output folder, or the run failed, they go.
	defer func() { p.discard(context.WithoutCancel(ctx), stored) }()

	ids := make([]string, 0, len(r.inputs))

	for _, path := range r.inputs {
		file, err := p.accept(ctx, userID, path)
		if err != nil {
			return nil, userError(err)
		}

		stored = append(stored, file)
		ids = append(ids, file.ID)
	}

	inputs, bytesIn, err := services.Inputs(ctx, p.conv.Files(), userID, tool, ids)
	if err != nil {
		return nil, userError(err)
	}

	conversion, _, err := p.conv.Pipeline().Submit(ctx, jobs.Submission{
		UserID:  userID,
		Tool:    r.tool,
		Options: options,
		BytesIn: bytesIn,
		Attach:  services.AttachInputs(p.conv.Files(), userID, inputs, tool.Timeout()+30*time.Minute),
	})
	if err != nil {
		return nil, userError(err)
	}

	if r.secret {
		defer p.forgetSecrets(context.WithoutCancel(ctx), conversion.ID)
	}

	if err := p.wait(ctx, userID, conversion.ID, r.progress); err != nil {
		return nil, err
	}

	outputs, err := p.conv.Files().ForConversion(ctx, conversion.ID, models.FileOutput)
	if err != nil {
		return nil, fmt.Errorf("desktopui: list the results: %w", err)
	}

	stored = append(stored, outputs...)

	return p.save(ctx, outputs, r)
}

// forgetSecrets blanks the options of conversions of tools that take a
// password: the row is kept for a day or more, and on this computer the
// database is a plain file. An empty id is called at startup before the worker
// starts, scrubbing every secret-bearing row and cancelling any orphaned
// pending or running ones left behind by a crash.
func (p *pipeline) forgetSecrets(ctx context.Context, id string) {
	var names []string

	for name, spec := range toolSpecs {
		if slices.ContainsFunc(optionFields(spec), func(f optionField) bool { return f.kind == fieldSecret }) {
			names = append(names, name)
		}
	}

	if len(names) == 0 {
		return
	}

	slices.Sort(names)

	var (
		args  []any
		query string
	)

	if id == "" {
		args = []any{"{}", string(jobs.Pending), string(jobs.Running), string(jobs.Cancelled)}
		marks := make([]string, len(names))

		for i, name := range names {
			args = append(args, name)
			marks[i] = p.backend.placeholder(len(args))
		}

		query = "UPDATE conversions SET options = " + p.backend.placeholder(1) +
			", status = CASE WHEN status IN (" + p.backend.placeholder(2) + ", " + p.backend.placeholder(3) +
			") THEN " + p.backend.placeholder(4) + " ELSE status END" +
			" WHERE tool IN (" + strings.Join(marks, ", ") + ")"
	} else {
		args = []any{"{}"}
		marks := make([]string, len(names))

		for i, name := range names {
			args = append(args, name)
			marks[i] = p.backend.placeholder(len(args))
		}

		args = append(args, id)
		query = "UPDATE conversions SET options = " + p.backend.placeholder(1) +
			" WHERE tool IN (" + strings.Join(marks, ", ") + ")" +
			" AND id = " + p.backend.placeholder(len(args))
	}

	if _, err := p.backend.accounts.DB.ExecContext(ctx, query, args...); err != nil {
		slog.WarnContext(ctx, "desktopui: a password was left in the conversion history", "err", err)
	}
}

// accept stores one local file the way an upload is stored: size cap, account
// cap and magic-byte detection included.
func (p *pipeline) accept(ctx context.Context, userID, path string) (models.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return models.File{}, fmt.Errorf("desktopui: read %s: %w", filepath.Base(path), err)
	}

	return p.ingest.Accept(ctx, userID,
		upload.TusInfo{Length: info.Size(), Metadata: map[string]string{"filename": filepath.Base(path)}},
		func() (io.ReadCloser, error) { return os.Open(path) },
	)
}

// wait follows the conversion's row until it ends.
func (p *pipeline) wait(ctx context.Context, userID, id string, progress func(int)) error {
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()

	last := -1

	for {
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), p.cancelConversion(context.WithoutCancel(ctx), userID, id))
		case <-ticker.C:
		}

		c, err := p.conv.Store().Find(ctx, userID, id)
		if err != nil {
			if ctx.Err() != nil {
				continue
			}

			return fmt.Errorf("desktopui: follow the conversion: %w", err)
		}

		if progress != nil && c.Progress != last {
			last = c.Progress
			progress(c.Progress)
		}

		if jobs.Status(c.Status).Final() {
			return outcomeError(c)
		}
	}
}

func (p *pipeline) cancelConversion(ctx context.Context, userID, id string) error {
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()

	_, err := p.conv.Store().Cancel(ctx, userID, id)

	return err
}

func outcomeError(c models.Conversion) error {
	switch jobs.Status(c.Status) {
	case jobs.Finished:
		return nil
	case jobs.Cancelled:
		return context.Canceled
	case jobs.Pending, jobs.Running, jobs.Errored:
	}

	if c.ErrorMessage != nil && *c.ErrorMessage != "" {
		return errors.New(*c.ErrorMessage)
	}

	kind := jobs.Internal
	if c.ErrorType != nil {
		kind = jobs.ErrorType(*c.ErrorType)
	}

	return errors.New(jobs.Describe(kind).Message)
}

// save writes the stored results into the output folder under names that
// replace nothing.
func (p *pipeline) save(ctx context.Context, outputs []models.File, r request) ([]savedFile, error) {
	if len(outputs) == 0 {
		return nil, errors.New("desktopui: the conversion produced no file")
	}

	if err := os.MkdirAll(r.outputDir, 0o750); err != nil {
		return nil, fmt.Errorf("desktopui: create the output folder: %w", err)
	}

	out := make([]savedFile, 0, len(outputs))

	for i := range outputs {
		saved, err := p.saveOne(ctx, outputs[i], r)
		if err != nil {
			return out, err
		}

		out = append(out, saved)
	}

	return out, nil
}

func (p *pipeline) saveOne(ctx context.Context, file models.File, r request) (savedFile, error) {
	body, err := p.conv.Files().Open(ctx, file)
	if err != nil {
		return savedFile{}, fmt.Errorf("desktopui: open the result: %w", err)
	}

	defer func() { _ = body.Close() }()

	name := file.Name
	if r.baseName != "" {
		// Base keeps a typed name from leaving the output folder.
		name = filepath.Base(filepath.Clean("/"+r.baseName)) + filepath.Ext(file.Name)
	}

	target, path, err := createUniqueFile(r.outputDir, name, filepath.Ext(name))
	if err != nil {
		return savedFile{}, fmt.Errorf("desktopui: create the result file: %w", err)
	}

	n, err := io.Copy(target, body)
	if err = errors.Join(err, target.Close()); err != nil {
		return savedFile{}, errors.Join(fmt.Errorf("desktopui: write the result: %w", err), os.Remove(path))
	}

	return savedFile{Path: path, Name: filepath.Base(path), Bytes: n}, nil
}

func (p *pipeline) discard(ctx context.Context, stored []models.File) {
	for i := range stored {
		if err := p.conv.Files().Delete(ctx, stored[i]); err != nil {
			// The file expires and the next start sweeps it.
			slog.WarnContext(ctx, "desktopui: a stored copy was not removed", "file", stored[i].ID, "err", err)
		}
	}
}

// userError keeps the sentence written for the person who asked.
func userError(err error) error {
	if _, ok := errors.AsType[*jobs.ConversionError](err); ok {
		return errors.New(jobs.MessageOf(err))
	}

	if message := formatAuthError(err); message != err.Error() {
		return errors.New(message)
	}

	return err
}

func encodeOptions(options any) (json.RawMessage, error) {
	if options == nil {
		return json.RawMessage("{}"), nil
	}

	raw, err := json.Marshal(options)
	if err != nil {
		return nil, fmt.Errorf("desktopui: encode the options: %w", err)
	}

	return raw, nil
}

// statFile refuses what cannot be an input before reading it.
func statFile(path string) (int64, string, detect.Kind, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, "", detect.Kind{}, fmt.Errorf("%w: %w", screenError("Cannot read file"), err)
	}

	if info.IsDir() {
		return 0, "", detect.Kind{}, screenError("That path is a folder, not a file.")
	}

	if info.Size() == 0 {
		return 0, "", detect.Kind{}, screenError("That file is empty.")
	}

	f, err := os.Open(path)
	if err != nil {
		return 0, "", detect.Kind{}, fmt.Errorf("%w: %w", screenError("Cannot open file"), err)
	}

	defer func() { _ = f.Close() }()

	kind, err := detect.Of(f)
	if err != nil {
		return 0, "", detect.Kind{}, screenError("Unrecognised file type.")
	}

	return info.Size(), filepath.Base(path), kind, nil
}

func (p *pipeline) accepts(tool string, kind detect.Kind) bool {
	t, ok := p.tool(tool)
	if !ok {
		return true // the screen says the engine is missing
	}

	accepter, ok := t.(jobs.Accepter)

	return !ok || slices.Contains(accepter.Accepted(), kind.MIME)
}

// --- images ---

// EngineLabel names the engine of the images screen.
func (p *pipeline) imageEngine() string {
	if _, ok := p.tool(toolImageConvert); !ok {
		return "libvips not installed"
	}

	return "libvips"
}

func (p *pipeline) writableFormats() []vipsimage.Format {
	tool, ok := p.tool(toolImageConvert)
	if !ok {
		return nil
	}

	// A stand-in names its own formats; the real tool writes what libvips can.
	if stub, ok := tool.(interface{ WritableFormats() []vipsimage.Format }); ok {
		return stub.WritableFormats()
	}

	return p.conv.Media().WritableImageFormats()
}

type pipelineImages struct{ *pipeline }

func (p pipelineImages) EngineLabel() string                 { return p.imageEngine() }
func (p pipelineImages) Available() bool                     { _, ok := p.tool(toolImageConvert); return ok }
func (p pipelineImages) WritableFormats() []vipsimage.Format { return p.writableFormats() }

// ProbeFile identifies an image by its bytes. Dimensions are zero for the
// formats only the engine can read.
func (p pipelineImages) ProbeFile(ctx context.Context, path string) (ImageFileInfo, error) {
	if err := ctx.Err(); err != nil {
		return ImageFileInfo{}, err
	}

	size, name, kind, err := statFile(path)
	if err != nil {
		return ImageFileInfo{}, err
	}

	format, ok := vipsimage.FormatOf(kind.MIME)
	if !ok || !p.accepts(toolImageConvert, kind) {
		return ImageFileInfo{}, screenError(
			fmt.Sprintf("That file is %s, which Image Convert cannot read.", kind.Label),
		)
	}

	info := ImageFileInfo{
		Path: path, Name: name, Format: format, FormatTag: strings.ToUpper(format.Label()),
		MIME: kind.MIME, SizeBytes: size,
	}

	f, err := os.Open(path)
	if err != nil {
		return ImageFileInfo{}, fmt.Errorf("%w: %w", screenError("Cannot open file"), err)
	}

	defer func() { _ = f.Close() }()

	if config, _, err := image.DecodeConfig(f); err == nil {
		info.Width, info.Height = config.Width, config.Height
	}

	if int64(info.Width)*int64(info.Height) > vipsimage.MaxPixels {
		return ImageFileInfo{}, &vipsimage.DimensionError{Width: info.Width, Height: info.Height}
	}

	return info, nil
}

// ConvertFile runs one image-convert conversion.
func (p pipelineImages) ConvertFile(
	ctx context.Context,
	input ImageFileInfo,
	opts tools.ImageConvertOptions,
	outputDir string,
) (ConvertOutcome, error) {
	started := time.Now()
	outcome := ConvertOutcome{InputPath: input.Path, BytesIn: input.SizeBytes}

	saved, err := p.run(ctx, request{
		tool: toolImageConvert, inputs: []string{input.Path}, options: opts, outputDir: outputDir,
	})
	outcome.Elapsed = time.Since(started)

	if err != nil {
		outcome.Err = err

		return outcome, err
	}

	outcome.OutputPath, outcome.OutputName, outcome.BytesOut = saved[0].Path, saved[0].Name, saved[0].Bytes

	return outcome, nil
}

// --- video and audio ---

type pipelineMedia struct{ *pipeline }

func (p pipelineMedia) Available() bool { _, ok := p.tool(toolVideoCompress); return ok }

func (p pipelineMedia) EngineLabel() string {
	if !p.Available() {
		return "ffmpeg not installed"
	}

	return "ffmpeg"
}

// ProbeMedia identifies a file by its bytes and reads its streams with ffprobe.
func (p pipelineMedia) ProbeMedia(ctx context.Context, path string) (MediaFileInfo, error) {
	if err := ctx.Err(); err != nil {
		return MediaFileInfo{}, err
	}

	size, name, kind, err := statFile(path)
	if err != nil {
		return MediaFileInfo{}, err
	}

	video := strings.HasPrefix(kind.MIME, "video/")
	if (!video && !strings.HasPrefix(kind.MIME, "audio/")) || !p.accepts(toolVideoCompress, kind) {
		return MediaFileInfo{}, screenError(
			fmt.Sprintf("That file is %s, which Video & Audio Compress cannot read.", kind.Label),
		)
	}

	info := MediaFileInfo{
		Path: path, Name: name, MIME: kind.MIME, SizeBytes: size, IsVideo: video, IsAudio: !video,
		FormatTag: strings.ToUpper(strings.TrimPrefix(kind.Extension, ".")),
	}

	// Without ffprobe the row shows no duration or size in pixels.
	media, err := p.probeStreams(ctx, path, kind.Extension)
	if err != nil {
		slog.DebugContext(ctx, "desktopui: no stream details", "file", name, "err", err)

		return info, nil
	}

	info.IsVideo, info.IsAudio = media.HasVideo(), media.HasAudio()
	info.Width, info.Height, info.Duration = media.Width, media.Height, media.Duration

	return info, nil
}

// scratch copies path under a fixed name into a private directory, so no engine
// ever reads a name the person chose.
func (p *pipeline) scratch(path, name string) (dir, staged string, remove func(), err error) {
	root := filepath.Join(p.backend.dataDir, "work")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", "", nil, err
	}

	dir, err = os.MkdirTemp(root, "probe-")
	if err != nil {
		return "", "", nil, err
	}

	remove = func() { _ = os.RemoveAll(dir) }
	staged = filepath.Join(dir, name)

	if _, err := streamFile(path, staged); err != nil {
		remove()

		return "", "", nil, err
	}

	return dir, staged, remove, nil
}

func (p *pipeline) probeStreams(ctx context.Context, path, ext string) (editor.Media, error) {
	ffmpegPath, ok1 := p.conv.Engines().Path("ffmpeg")
	ffprobePath, ok2 := p.conv.Engines().Path("ffprobe")

	if !ok1 || !ok2 {
		return editor.Media{}, ErrEngineMissing
	}

	ed, err := editor.New(editor.Options{Runner: p.conv.Runner(), FFmpeg: ffmpegPath, FFprobe: ffprobePath})
	if err != nil {
		return editor.Media{}, err
	}

	dir, staged, remove, err := p.scratch(path, "probe"+ext)
	if err != nil {
		return editor.Media{}, err
	}

	defer remove()

	return ed.Probe(ctx, dir, staged)
}

// CompressFile runs one video-compress conversion.
func (p pipelineMedia) CompressFile(
	ctx context.Context,
	input MediaFileInfo,
	outputDir string,
	onProgress func(float64),
) (VideoCompressOutcome, error) {
	started := time.Now()
	outcome := VideoCompressOutcome{InputPath: input.Path, BytesIn: input.SizeBytes}

	saved, err := p.run(ctx, request{
		tool: toolVideoCompress, inputs: []string{input.Path}, outputDir: outputDir,
		progress: func(percent int) {
			if onProgress != nil {
				onProgress(float64(percent) / 100)
			}
		},
	})
	outcome.Elapsed = time.Since(started)

	if err != nil {
		outcome.Err = err

		return outcome, err
	}

	outcome.OutputPath, outcome.OutputName, outcome.BytesOut = saved[0].Path, saved[0].Name, saved[0].Bytes
	outcome.Smaller = outcome.BytesOut < outcome.BytesIn

	return outcome, nil
}

// --- PDF ---

type pipelinePDFs struct{ *pipeline }

func (p pipelinePDFs) Available() bool { _, ok := p.tool(toolPDFMerge); return ok }

func (p pipelinePDFs) EngineLabel() string {
	if !p.Available() {
		return "qpdf not installed"
	}

	return "qpdf"
}

// ProbePDF validates the PDF bytes and counts its real pages using
// qpdf --show-npages when installed or the pure-Go PDF parser otherwise.
func (p pipelinePDFs) ProbePDF(ctx context.Context, path string) (PDFFileInfo, error) {
	if err := ctx.Err(); err != nil {
		return PDFFileInfo{}, err
	}

	size, name, kind, err := statFile(path)
	if err != nil {
		return PDFFileInfo{}, err
	}

	if kind.MIME != "application/pdf" {
		return PDFFileInfo{}, screenError(fmt.Sprintf("That file is %s, not a PDF document.", kind.Label))
	}

	if err := pdf.ValidateHeader(path); err != nil {
		return PDFFileInfo{}, screenError("That file does not have a valid %PDF- header.")
	}

	info := PDFFileInfo{Path: path, Name: name, SizeBytes: size}

	pages, err := p.pageCount(ctx, path)
	switch {
	case errors.Is(err, pdf.ErrEncrypted):
		return PDFFileInfo{}, screenError("This PDF is password protected. Unlock it before merging.")
	case err != nil:
		slog.DebugContext(ctx, "desktopui: no page count", "file", name, "err", err)
	default:
		info.Pages = pages
	}

	return info, nil
}

func (p *pipeline) pageCount(ctx context.Context, path string) (int, error) {
	// A trailer that declares encryption is refused whichever engine is
	// installed: qpdf reads a dangling /Encrypt reference as no encryption.
	goPages, goErr := CountPDFPages(path)
	if errors.Is(goErr, pdf.ErrEncrypted) {
		return 0, goErr
	}

	if qpdfPath, ok := p.conv.Engines().Path("qpdf"); ok {
		dir, staged, remove, err := p.scratch(path, "probe.pdf")
		if err != nil {
			return 0, err
		}
		defer remove()

		return countPDFPagesQPDF(ctx, p.conv.Engines(), p.conv.Runner(), qpdfPath, dir, staged)
	}

	return goPages, goErr
}

func countPDFPagesQPDF(
	ctx context.Context,
	reg pdf.Registry,
	runner pdf.Subprocess,
	qpdfPath, dir, staged string,
) (int, error) {
	engines, err := pdf.NewEngines(reg, runner)
	if err != nil {
		return 0, err
	}

	encrypted, err := engines.IsEncrypted(ctx, dir, staged)
	if err != nil {
		return 0, err
	}
	if encrypted {
		return 0, pdf.ErrEncrypted
	}

	var stdout bytes.Buffer
	res, err := runner.Run(ctx, engine.Command{
		Path:   qpdfPath,
		Args:   []string{"--show-npages", staged},
		Dir:    dir,
		Stdout: &stdout,
	})
	if err != nil {
		// qpdf exit code 3 signals warnings with usable output.
		if exitErr, ok := errors.AsType[*engine.ExitError](err); !ok || exitErr.Code != 3 {
			return 0, fmt.Errorf("desktopui: qpdf --show-npages: %w (%s)", err, strings.TrimSpace(res.Stderr))
		}
	}

	n, err := strconv.Atoi(strings.TrimSpace(stdout.String()))
	if err != nil || n < 1 || n > pdf.MaxPages {
		return 0, fmt.Errorf("desktopui: unexpected qpdf --show-npages output %q", strings.TrimSpace(stdout.String()))
	}

	return n, nil
}

// MergePDFs runs one pdf-merge conversion over the files in the order given.
func (p pipelinePDFs) MergePDFs(
	ctx context.Context,
	files []PDFFileInfo,
	outputDir, baseName string,
	onProgress func(done, total int),
) (PDFMergeOutcome, error) {
	started := time.Now()
	paths := make([]string, len(files))
	pages := 0
	counted := true

	for i, f := range files {
		paths[i] = f.Path
		pages += f.Pages
		counted = counted && f.Pages > 0
	}

	if !counted {
		pages = 0
	}

	if strings.TrimSpace(baseName) == "" {
		baseName = "merged"
	}

	saved, err := p.run(ctx, request{
		tool: toolPDFMerge, inputs: paths, outputDir: outputDir, baseName: strings.TrimSuffix(baseName, ".pdf"),
		progress: func(percent int) {
			if onProgress != nil {
				onProgress(len(files)*percent/100, len(files))
			}
		},
	})
	if err != nil {
		return PDFMergeOutcome{}, err
	}

	return PDFMergeOutcome{
		OutputPath: saved[0].Path, OutputName: saved[0].Name, BytesOut: saved[0].Bytes,
		Pages: pages, Elapsed: time.Since(started),
	}, nil
}
