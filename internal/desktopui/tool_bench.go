package desktopui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/app/tools"
	"github.com/AlexGalhardo/toolsusy/internal/detect"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

// benchFile is one input of a generic tool screen.
type benchFile struct {
	ID   int
	Path string
	Name string
	MIME string
	Tag  string
	Size int64
}

// toolBench is the state of one generic tool screen. It outlives the screen, so
// a run goes on while the person is somewhere else.
type toolBench struct {
	name string
	spec toolSpec
	form *optionForm

	status    *ui.Signal[BatchStatus]
	files     *ui.Signal[[]benchFile]
	pathDraft *ui.Signal[string]
	errText   *ui.Signal[string]
	dropHover *ui.Signal[bool]
	progress  *ui.Signal[float64]
	results   *ui.Signal[[]savedFile]

	cancel context.CancelFunc
}

func newToolBench(name string) *toolBench {
	spec := toolSpecs[name]

	return &toolBench{
		name:      name,
		spec:      spec,
		form:      newOptionForm(spec),
		status:    ui.NewSignal(BatchEmpty),
		files:     ui.NewSignalFunc([]benchFile(nil), nil),
		pathDraft: ui.NewSignal(""),
		errText:   ui.NewSignal(""),
		dropHover: ui.NewSignal(false),
		progress:  ui.NewSignal(0.0),
		results:   ui.NewSignalFunc([]savedFile(nil), nil),
	}
}

// bench returns the state of a tool's screen, nil for a tool without one.
func (a *App) bench(name string) *toolBench {
	if _, ok := toolSpecs[name]; !ok {
		return nil
	}

	a.mu.Lock()
	b := a.benches[name]
	a.mu.Unlock()

	if b != nil {
		return b
	}

	created := newToolBench(name)

	a.mu.Lock()
	if existing := a.benches[name]; existing != nil {
		b = existing
	} else {
		a.benches[name] = created
		b = created
	}
	a.mu.Unlock()

	return b
}

// cancelTools stops every run of the generic screens.
func (a *App) cancelTools() {
	a.mu.Lock()
	var cancels []context.CancelFunc
	for _, b := range a.benches {
		if b.cancel != nil {
			cancels = append(cancels, b.cancel)
			b.cancel = nil
		}
	}
	a.mu.Unlock()

	for _, cancel := range cancels {
		cancel()
	}
}

// CancelTool stops the run of one tool.
func (a *App) CancelTool(name string) {
	a.mu.Lock()
	var cancel context.CancelFunc
	if b := a.benches[name]; b != nil {
		cancel = b.cancel
		b.cancel = nil
	}
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

// PickToolFilesAsync opens the file dialog with the types the tool reads.
func (a *App) PickToolFilesAsync(name string) {
	b := a.bench(name)
	if b == nil {
		return
	}

	title := a.t("tool.pick_title")
	extensions := a.backend.work.extensions(name)
	multiple := b.spec.max > 1
	post := a.sessionPost()

	// Not one Close waits for: the dialog stays until the person answers it.
	go func() {
		paths, err := a.host.PickFiles(title, extensions, multiple)
		post(func() {
			if err != nil {
				b.errText.Set(a.t("image.picker_failed", err.Error()))
				return
			}

			a.AddToolPaths(name, paths)
		})
	}()
}

// AddToolPathFromDraft adds the path typed under the drop zone.
func (a *App) AddToolPathFromDraft(name string) {
	b := a.bench(name)
	if b == nil {
		return
	}

	raw := strings.TrimSpace(strings.Trim(b.pathDraft.Peek(), `"'`))
	if raw == "" {
		return
	}

	b.pathDraft.Set("")
	a.AddToolPaths(name, []string{raw})
}

// AddToolPaths identifies each file by its bytes and adds the ones the tool
// reads. A tool that takes one file replaces it with the last one given.
func (a *App) AddToolPaths(name string, paths []string) {
	b := a.bench(name)
	if b == nil || b.spec.max == 0 || b.status.Peek() == BatchRunning || len(paths) == 0 {
		return
	}

	list := slices.Clone(b.files.Peek())
	if b.status.Peek() == BatchFinished {
		list = nil
	}

	var problem string

	for _, raw := range paths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}

		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}

		if slices.ContainsFunc(list, func(f benchFile) bool { return f.Path == path }) {
			continue
		}

		file, err := a.probeToolFile(name, path)
		if err != nil {
			problem = cmpFirst(problem, err.Error())
			continue
		}

		switch {
		case b.spec.max == 1:
			list = []benchFile{file}
		case len(list) >= b.spec.max:
			problem = cmpFirst(problem, a.t("tool.too_many_files", b.spec.max))
		default:
			list = append(list, file)
		}
	}

	b.errText.Set(problem)
	b.results.Set(nil)
	b.progress.Set(0)
	b.files.Set(list)
	b.status.Set(filledStatus(list))
}

func cmpFirst(first, next string) string {
	if first != "" {
		return first
	}

	return next
}

func filledStatus(list []benchFile) BatchStatus {
	if len(list) == 0 {
		return BatchEmpty
	}

	return BatchFiles
}

func (a *App) probeToolFile(name, path string) (benchFile, error) {
	size, base, kind, err := statFile(path)
	if err != nil {
		return benchFile{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}

	if !a.backend.work.reads(name, kind) {
		return benchFile{}, errors.New(a.t("tool.wrong_type", base, kind.Label))
	}

	a.mu.Lock()
	a.nextID++
	id := a.nextID
	a.mu.Unlock()

	return benchFile{
		ID: id, Path: path, Name: base, MIME: kind.MIME, Size: size,
		Tag: strings.ToUpper(strings.TrimPrefix(kind.Extension, ".")),
	}, nil
}

// MoveToolFile changes the order of the inputs, which some tools follow.
func (a *App) MoveToolFile(name string, index, delta int) {
	b := a.bench(name)
	if b == nil || b.status.Peek() == BatchRunning {
		return
	}

	list := slices.Clone(b.files.Peek())

	to := index + delta
	if index < 0 || index >= len(list) || to < 0 || to >= len(list) {
		return
	}

	list[index], list[to] = list[to], list[index]
	b.files.Set(list)
}

// RemoveToolFile takes one input off the list.
func (a *App) RemoveToolFile(name string, id int) {
	b := a.bench(name)
	if b == nil || b.status.Peek() == BatchRunning {
		return
	}

	list := slices.DeleteFunc(slices.Clone(b.files.Peek()), func(f benchFile) bool { return f.ID == id })
	b.errText.Set("")
	b.results.Set(nil)
	b.files.Set(list)
	b.status.Set(filledStatus(list))
}

// ClearTool empties the files and the results, and keeps the options.
func (a *App) ClearTool(name string) {
	b := a.bench(name)
	if b == nil || b.status.Peek() == BatchRunning {
		return
	}

	b.errText.Set("")
	b.results.Set(nil)
	b.files.Set(nil)
	b.progress.Set(0)
	b.status.Set(BatchEmpty)
}

// toolOptions checks the input and builds the options, with the tool's own
// validation so a mistake is told before a conversion is spent on it.
func (a *App) toolOptions(b *toolBench, list []benchFile) (json.RawMessage, error) {
	switch {
	case b.spec.max > 0 && len(list) < b.spec.min:
		return nil, errors.New(a.t("tool.needs_files", b.spec.min))
	case b.name == tools.NamePDFSign && !hasPDFAndCertificate(list):
		return nil, errors.New(a.t("tool.sign_needs"))
	}

	raw, err := b.form.encode(a.localePeek(), b.name, true)
	if err != nil {
		return nil, err
	}

	if tool, ok := a.backend.work.tool(b.name); ok {
		if validator, ok := tool.(jobs.OptionsValidator); ok {
			if raw, err = validator.ValidateOptions(raw); err != nil {
				return nil, errors.New(formatAuthError(err))
			}
		}
	}

	if b.name == "archive-create" {
		options, err := tools.ParseArchiveCreateOptions(raw)
		if err == nil {
			err = tools.CheckArchiveCreateFiles(options, len(list))
		}

		if err != nil {
			return nil, errors.New(formatAuthError(err))
		}
	}

	return raw, nil
}

// optionString extracts a trimmed top-level string field from a JSON options blob.
func optionString(raw json.RawMessage, key string) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	v, _ := m[key].(string)
	return strings.TrimSpace(v)
}

func hasPDFAndCertificate(list []benchFile) bool {
	has := func(mime string) bool {
		return slices.ContainsFunc(list, func(f benchFile) bool { return f.MIME == mime })
	}

	return len(list) == 2 && has("application/pdf") && has(detect.MIMEPKCS12)
}

// RunTool starts one conversion of the tool's screen.
func (a *App) RunTool(name string) {
	b := a.bench(name)
	if b == nil || b.status.Peek() == BatchRunning {
		return
	}

	// The screen already says which engine is missing.
	if _, ok := a.backend.work.tool(name); !ok {
		return
	}

	list := slices.Clone(b.files.Peek())

	options, err := a.toolOptions(b, list)
	if err != nil {
		b.errText.Set(err.Error())
		return
	}

	outputDir := a.OutputDir.Peek()
	if strings.TrimSpace(outputDir) == "" {
		outputDir = defaultOutputDir()
		a.OutputDir.Set(outputDir)
	}

	paths := make([]string, len(list))
	for i, f := range list {
		paths[i] = f.Path
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	b.cancel = cancel
	a.mu.Unlock()

	b.errText.Set("")
	b.results.Set(nil)
	b.progress.Set(0)
	b.status.Set(BatchRunning)
	a.RunningTools.Set(append(slices.Clone(a.RunningTools.Peek()), name))

	post := a.sessionPost()
	startedAt := time.Now()
	sourceURL := optionString(options, "url")
	record := a.runRecord(b, list, outputDir, sourceURL, startedAt)
	secret := slices.ContainsFunc(b.form.fields, func(f optionField) bool { return f.kind == fieldSecret })

	a.run(func() {
		defer cancel()

		saved, err := a.backend.work.run(ctx, request{
			tool: name, inputs: paths, options: options, outputDir: outputDir, secret: secret,
			progress: func(percent int) {
				post(func() { b.progress.Set(float64(percent) / 100) })
			},
		})

		cancelled := errors.Is(ctx.Err(), context.Canceled)

		post(func() {
			a.mu.Lock()
			b.cancel = nil
			a.mu.Unlock()
			a.RunningTools.Set(slices.DeleteFunc(slices.Clone(a.RunningTools.Peek()), func(s string) bool {
				return s == name
			}))
			b.results.Set(saved)

			switch {
			case cancelled:
				b.errText.Set(a.t("common.cancelled"))
				b.status.Set(BatchError)
			case err != nil:
				b.errText.Set(err.Error())
				b.status.Set(BatchError)
			default:
				b.progress.Set(1)
				b.status.Set(BatchFinished)
			}

			record(saved, b.errText.Peek())
		})
	})
}

// runRecord captures what the history says about this run while its inputs are
// still the ones on screen.
func (a *App) runRecord(
	b *toolBench,
	list []benchFile,
	outputDir string,
	sourceURL string,
	startedAt time.Time,
) func([]savedFile, string) {
	entry, _ := a.FindTool(b.name)
	runName := entry.Title
	source := entry.RouteSrc

	var totalIn int64
	for _, f := range list {
		totalIn += f.Size
	}

	switch {
	case len(list) == 1:
		runName, source = list[0].Name, list[0].Tag
	case len(list) > 1:
		runName = a.t("tool.many_files", len(list))
	}

	return func(saved []savedFile, failure string) {
		detail := failure
		target := entry.RouteDst
		var totalOut int64
		for _, sf := range saved {
			totalOut += sf.Bytes
		}

		if failure == "" {
			detail = a.resultSummary(saved)

			if len(saved) == 1 {
				target = strings.ToUpper(strings.TrimPrefix(filepath.Ext(saved[0].Name), "."))
			}
		}

		runs, err := a.backend.RecordRun(RecentRun{
			ID:         fmt.Sprintf("run-%d", time.Now().UnixNano()),
			Name:       runName,
			Tool:       entry.Title,
			ToolName:   b.name,
			RouteSrc:   source,
			RouteDst:   target,
			Detail:     detail,
			OutputDir:  outputDir,
			Success:    failure == "",
			At:         time.Now(),
			SourceURL:  strings.TrimSpace(sourceURL),
			DurationMS: time.Since(startedAt).Milliseconds(),
			BytesIn:    totalIn,
			BytesOut:   totalOut,
		})
		if err == nil {
			a.RecentRuns.Set(runs)
		}
	}
}

// openableExtensions are the results a default application only shows. Anything
// that can run code (a script, a page, a shortcut, an SVG) is left out.
var openableExtensions = map[string]bool{
	".pdf": true, ".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".avif": true, ".gif": true,
	".bmp": true, ".tif": true, ".tiff": true, ".mp4": true, ".webm": true, ".mkv": true, ".mov": true,
	".mp3": true, ".wav": true, ".flac": true, ".ogg": true, ".opus": true, ".m4a": true, ".aac": true,
	".txt": true, ".md": true, ".json": true,
}

// canOpenResult reports whether a result may be handed to its default
// application. What comes out of an archive never is: its names and bytes are
// whatever somebody packed.
func canOpenResult(tool, name string) bool {
	return tool != "archive-extract" && openableExtensions[strings.ToLower(filepath.Ext(name))]
}

// OpenResult opens one result of a tool in its default application.
func (a *App) OpenResult(tool, path string) {
	if !canOpenResult(tool, path) {
		return
	}

	a.run(func() { _ = a.host.OpenFolder(path) })
}
