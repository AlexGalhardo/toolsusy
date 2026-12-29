package desktopui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/app/tools"
	vipsimage "github.com/AlexGalhardo/toolsusy/internal/image"
)

// QueuedImage is one row in the Image Convert files bench.
type QueuedImage struct {
	ID         int
	Info       ImageFileInfo
	Status     FileStatus
	OutputPath string
	OutputName string
	BytesOut   int64
	SavedPct   int
	ErrorText  string
}

// imageState owns the Image Convert workbench signals and batch cancellation.
type imageState struct {
	BatchStatus   *ui.Signal[BatchStatus]
	Files         *ui.Signal[[]QueuedImage]
	PathDraft     *ui.Signal[string]
	AddError      *ui.Signal[string]
	DropHover     *ui.Signal[bool]
	OutputFormat  *ui.Signal[string]
	Quality       *ui.Signal[float64]
	ResizeModeIdx *ui.Signal[int]
	ResizeWidth   *ui.Signal[string]
	ResizeHeight  *ui.Signal[string]
	Upscale       *ui.Signal[bool]
	RotateLabel   *ui.Signal[string]
	FlipLabel     *ui.Signal[string]
	KeepMetadata  *ui.Signal[bool]
	ActiveCores   *ui.Signal[int]
	BatchProgress *ui.Signal[float64]
	BatchSummary  *ui.Signal[string]
	BatchDetail   *ui.Signal[string]

	imageMu   sync.Mutex
	runCancel context.CancelFunc
}

func newImageState() *imageState {
	return &imageState{
		BatchStatus:   ui.NewSignal(BatchStatus("")),
		Files:         ui.NewSignalFunc([]QueuedImage(nil), nil),
		PathDraft:     ui.NewSignal(""),
		AddError:      ui.NewSignal(""),
		DropHover:     ui.NewSignal(false),
		OutputFormat:  ui.NewSignal(""),
		Quality:       ui.NewSignal(0.0),
		ResizeModeIdx: ui.NewSignal(0),
		ResizeWidth:   ui.NewSignal(""),
		ResizeHeight:  ui.NewSignal(""),
		Upscale:       ui.NewSignal(false),
		RotateLabel:   ui.NewSignal(""),
		FlipLabel:     ui.NewSignal(""),
		KeepMetadata:  ui.NewSignal(false),
		ActiveCores:   ui.NewSignal(0),
		BatchProgress: ui.NewSignal(0.0),
		BatchSummary:  ui.NewSignal(""),
		BatchDetail:   ui.NewSignal(""),
	}
}

func (s *imageState) reset(defaultFormat string) {
	s.BatchStatus.Set(BatchEmpty)
	s.Files.Set(nil)
	s.PathDraft.Set("")
	s.AddError.Set("")
	s.DropHover.Set(false)
	s.OutputFormat.Set(defaultFormat)
	s.Quality.Set(82)
	s.ResizeModeIdx.Set(0)
	s.ResizeWidth.Set("1920")
	s.ResizeHeight.Set("1080")
	s.Upscale.Set(false)
	s.RotateLabel.Set("None")
	s.FlipLabel.Set("None")
	s.KeepMetadata.Set(false)
	s.ActiveCores.Set(0)
	s.BatchProgress.Set(0)
	s.BatchSummary.Set("")
	s.BatchDetail.Set("")
}

func (s *imageState) cancelActive() {
	s.imageMu.Lock()
	cancel := s.runCancel
	s.imageMu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func firstImageTag(files []ImageFileInfo) string {
	if len(files) > 0 && files[0].FormatTag != "" {
		return files[0].FormatTag
	}

	return "IMG"
}

// SelectedOutputFormat returns the vipsimage.Format matching the OutputFormat label.
func (a *App) SelectedOutputFormat() vipsimage.Format {
	label := a.OutputFormat.Get()
	for _, f := range a.writableFormats {
		if f.Label() == label || strings.EqualFold(string(f), label) {
			return f
		}
	}

	if len(a.writableFormats) > 0 {
		return a.writableFormats[0]
	}

	return vipsimage.JPEG
}

// PickImagesAsync opens the native OS file dialog off the main thread and adds
// chosen images to the bench.
func (a *App) PickImagesAsync() {
	post := a.sessionPost()
	go func() {
		paths, err := a.host.PickImages()
		if err != nil {
			post(func() { a.AddError.Set(a.t("image.picker_failed", err.Error())) })
			return
		}
		if len(paths) == 0 {
			return
		}
		post(func() { a.AddImagePaths(paths) })
	}()
}

// AddPathFromDraft adds a file path typed into the fallback path input.
func (a *App) AddPathFromDraft() {
	raw := strings.TrimSpace(strings.Trim(a.PathDraft.Peek(), `"'`))
	if raw == "" {
		return
	}

	a.PathDraft.Set("")
	a.AddImagePaths([]string{raw})
}

// AddImagePaths probes each file using magic-byte detection and adds it to the
// Image Convert bench. Invalid or unreadable files are still surfaced clearly
// (or reported in AddError if nothing could be added).
func (a *App) AddImagePaths(paths []string) {
	if a.BatchStatus.Peek() == BatchRunning {
		return
	}

	a.AddError.Set("")

	current := slices.Clone(a.Files.Peek())
	// If the previous run finished, starting fresh when adding new files.
	if a.BatchStatus.Peek() == BatchFinished {
		current = nil
	}

	existing := make(map[string]bool, len(current))
	for i := range current {
		item := current[i]
		existing[item.Info.Path] = true
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var firstErr string
	added := 0

	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}

		abs, err := filepath.Abs(p)
		if err == nil {
			p = abs
		}

		if existing[p] {
			continue
		}

		info, err := a.backend.Images().ProbeFile(ctx, p)
		if err != nil {
			if firstErr == "" {
				firstErr = fmt.Sprintf("%s: %s", filepath.Base(p), err.Error())
			}
			continue
		}

		a.mu.Lock()
		a.nextID++
		id := a.nextID
		a.mu.Unlock()

		current = append(current, QueuedImage{
			ID:     id,
			Info:   info,
			Status: FileReady,
		})
		existing[p] = true
		added++
	}

	if firstErr != "" {
		a.AddError.Set(firstErr)
	}

	a.Files.Set(current)
	if len(current) > 0 {
		a.BatchStatus.Set(BatchFiles)
	} else if added == 0 {
		a.BatchStatus.Set(BatchEmpty)
	}
}

// RemoveFile removes one item from the files bench by ID.
func (a *App) RemoveFile(id int) {
	if a.BatchStatus.Peek() == BatchRunning {
		return
	}

	current := slices.Clone(a.Files.Peek())
	current = slices.DeleteFunc(current, func(q QueuedImage) bool { return q.ID == id })
	a.Files.Set(current)

	if len(current) == 0 {
		a.BatchStatus.Set(BatchEmpty)
		a.AddError.Set("")
	} else if a.BatchStatus.Peek() == BatchError {
		// Re-check if any failed rows remain.
		hasFailed := slices.ContainsFunc(current, func(q QueuedImage) bool { return q.Status == FileFailed })
		if !hasFailed {
			a.BatchStatus.Set(BatchFinished)
		}
	}
}

// ClearFiles resets the Image Convert bench to empty.
func (a *App) ClearFiles() {
	if a.BatchStatus.Peek() == BatchRunning {
		return
	}

	a.Files.Set(nil)
	a.BatchStatus.Set(BatchEmpty)
	a.BatchProgress.Set(0)
	a.BatchSummary.Set("")
	a.BatchDetail.Set("")
	a.AddError.Set("")
}

// BuildImageConvertOptions translates the UI option signals into Toolsusy's
// validated tools.ImageConvertOptions struct.
func (a *App) BuildImageConvertOptions() (tools.ImageConvertOptions, error) {
	to := ""
	label := a.OutputFormat.Peek()
	for _, f := range a.writableFormats {
		if f.Label() == label || strings.EqualFold(string(f), label) {
			to = string(f)
			break
		}
	}

	resizeModes := []string{
		"",
		string(vipsimage.ResizeFit),
		string(vipsimage.ResizeFill),
		string(vipsimage.ResizeExact),
	}
	resizeIdx := a.ResizeModeIdx.Peek()
	resizeMode := ""
	if resizeIdx >= 0 && resizeIdx < len(resizeModes) {
		resizeMode = resizeModes[resizeIdx]
	}

	var width, height int
	if resizeMode != "" {
		wStr := strings.TrimSpace(a.ResizeWidth.Peek())
		hStr := strings.TrimSpace(a.ResizeHeight.Peek())
		if wStr != "" {
			v, err := strconv.Atoi(wStr)
			if err != nil || v < 0 {
				return tools.ImageConvertOptions{}, errors.New(a.t("image.err_width_positive"))
			}
			width = v
		}
		if hStr != "" {
			v, err := strconv.Atoi(hStr)
			if err != nil || v < 0 {
				return tools.ImageConvertOptions{}, errors.New(a.t("image.err_height_positive"))
			}
			height = v
		}
	}

	rotate := 0
	switch a.RotateLabel.Peek() {
	case "90° clockwise":
		rotate = 90
	case "180°":
		rotate = 180
	case "270° clockwise":
		rotate = 270
	}

	flip := ""
	switch a.FlipLabel.Peek() {
	case "Horizontal":
		flip = string(vipsimage.FlipHorizontal)
	case "Vertical":
		flip = string(vipsimage.FlipVertical)
	}

	opts := tools.ImageConvertOptions{
		To:           to,
		Quality:      int(a.Quality.Peek()),
		Resize:       resizeMode,
		Width:        width,
		Height:       height,
		Upscale:      a.Upscale.Peek(),
		Rotate:       rotate,
		Flip:         flip,
		KeepMetadata: a.KeepMetadata.Peek(),
	}

	norm, err := opts.Normalise(a.writableFormats)
	if err != nil {
		return tools.ImageConvertOptions{}, errors.New(formatAuthError(err))
	}

	return norm, nil
}

// StartBatch launches bounded-concurrency conversion of all queued images
// (or only failed images when retryOnly is true).
func (a *App) StartBatch(retryOnly bool) {
	if a.BatchStatus.Peek() == BatchRunning {
		return
	}

	files := slices.Clone(a.Files.Peek())
	if len(files) == 0 {
		return
	}

	if !a.backend.Images().Available() {
		a.AddError.Set(a.t("image.engine_missing_reason"))
		return
	}

	opts, err := a.BuildImageConvertOptions()
	if err != nil {
		a.AddError.Set(err.Error())
		return
	}

	// Select indices to run.
	var indices []int
	var toRun []ImageFileInfo
	for i := range files {
		if retryOnly && files[i].Status != FileFailed {
			continue
		}
		files[i].Status = FileWaiting
		files[i].ErrorText = ""
		indices = append(indices, i)
		toRun = append(toRun, files[i].Info)
	}

	if len(toRun) == 0 {
		return
	}

	a.AddError.Set("")
	a.Files.Set(files)
	a.BatchStatus.Set(BatchRunning)
	a.BatchProgress.Set(0)
	a.ActiveCores.Set(0)

	outputDir := a.OutputDir.Peek()
	if strings.TrimSpace(outputDir) == "" {
		outputDir = defaultOutputDir()
		a.OutputDir.Set(outputDir)
	}

	runCtx, cancel := context.WithCancel(context.Background())
	a.imageMu.Lock()
	a.runCancel = cancel
	a.imageMu.Unlock()
	post := a.sessionPost()

	startedAt := time.Now()
	targetLabel := vipsimage.Format(opts.To).Label()

	a.run(func() {
		defer cancel()

		outcomes := ConvertBatch(runCtx, a.backend.Images(), toRun, opts, outputDir, a.MaxCores, func(ev BatchEvent) {
			post(func() {
				cur := slices.Clone(a.Files.Peek())
				fileIdx := indices[ev.Index]
				if fileIdx >= 0 && fileIdx < len(cur) {
					if ev.Started {
						cur[fileIdx].Status = FileRunning
					} else if ev.Outcome != nil {
						if ev.Outcome.Err != nil {
							cur[fileIdx].Status = FileFailed
							if errors.Is(ev.Outcome.Err, context.Canceled) {
								cur[fileIdx].ErrorText = a.t("common.cancelled")
							} else {
								cur[fileIdx].ErrorText = ev.Outcome.Err.Error()
							}
						} else {
							cur[fileIdx].Status = FileDone
							cur[fileIdx].OutputPath = ev.Outcome.OutputPath
							cur[fileIdx].OutputName = ev.Outcome.OutputName
							cur[fileIdx].BytesOut = ev.Outcome.BytesOut
							cur[fileIdx].SavedPct = ev.Outcome.SavedPercent()
							cur[fileIdx].ErrorText = ""
						}
					}
					a.Files.Set(cur)
				}

				a.ActiveCores.Set(ev.ActiveCores)
				if ev.TotalCount > 0 {
					a.BatchProgress.Set(float64(ev.DoneCount) / float64(ev.TotalCount))
				}
			})
		})

		// Capture cancellation state BEFORE defer cancel() runs as this goroutine returns.
		elapsed := time.Since(startedAt)
		cancelled := errors.Is(runCtx.Err(), context.Canceled)
		post(func() {
			a.imageMu.Lock()
			a.runCancel = nil
			a.imageMu.Unlock()

			a.ActiveCores.Set(0)
			cur := a.Files.Peek()

			var okCount, failCount int
			var totalIn, totalOut int64
			for i := range cur {
				f := cur[i]
				switch f.Status {
				case FileDone:
					okCount++
					totalIn += f.Info.SizeBytes
					totalOut += f.BytesOut
				case FileFailed:
					failCount++
				case FileReady, FileWaiting, FileRunning:
				}
			}

			switch {
			case failCount > 0 || cancelled:
				a.BatchStatus.Set(BatchError)
				if cancelled {
					a.BatchSummary.Set(a.t("image.summary_cancelled", okCount, len(cur)))
				} else {
					a.BatchSummary.Set(a.t("image.summary_partial", okCount, len(cur)))
				}
				a.BatchDetail.Set(a.t("common.failed_rows_detail", failCount))
			default:
				a.BatchStatus.Set(BatchFinished)
				savedPct := 0
				if totalIn > 0 && totalOut < totalIn {
					savedPct = int((totalIn - totalOut) * 100 / totalIn)
				}
				if okCount == 1 {
					a.BatchSummary.Set(a.t("image.summary_done_one"))
				} else {
					a.BatchSummary.Set(a.t("image.summary_done_many", okCount))
				}
				a.BatchDetail.Set(a.t("common.size_summary",
					FormatBytes(totalIn), FormatBytes(totalOut), savedPct, elapsed.Seconds()))
			}

			// Record a recent run entry for Home & History.
			runName := a.t("image.many_images", len(outcomes))
			if len(outcomes) == 1 && len(toRun) == 1 {
				runName = toRun[0].Name
			}
			runs, err := a.backend.RecordRun(RecentRun{
				ID:         fmt.Sprintf("run-%d", time.Now().UnixNano()),
				Name:       runName,
				Tool:       a.t("image.history_tool", targetLabel),
				ToolName:   "image-convert",
				RouteSrc:   firstImageTag(toRun),
				RouteDst:   strings.ToUpper(targetLabel),
				Detail:     a.BatchDetail.Peek(),
				OutputDir:  outputDir,
				Success:    failCount == 0 && !cancelled,
				At:         time.Now(),
				DurationMS: elapsed.Milliseconds(),
				BytesIn:    totalIn,
				BytesOut:   totalOut,
			})
			if err == nil {
				a.RecentRuns.Set(runs)
			}
		})
	})
}

// CancelBatch cancels any running image conversion batch immediately via context.
func (a *App) CancelBatch() {
	a.imageState.cancelActive()
}
