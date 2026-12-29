package desktopui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// QueuedPDF is one row in the PDF Merge files bench.
type QueuedPDF struct {
	ID        int
	Info      PDFFileInfo
	Status    FileStatus
	ErrorText string
}

// QueuedMedia is one row in the Video & Audio Compress files bench.
type QueuedMedia struct {
	ID         int
	Info       MediaFileInfo
	Status     FileStatus
	Progress   float64
	OutputPath string
	OutputName string
	BytesOut   int64
	SavedPct   int
	Smaller    bool
	Summary    string
	ErrorText  string
}

func firstImageTag(files []ImageFileInfo) string {
	if len(files) > 0 && files[0].FormatTag != "" {
		return files[0].FormatTag
	}
	return "IMG"
}

// ClearHistory clears persisted recent runs and updates the History signal.
func (a *App) ClearHistory() {
	_ = a.backend.ClearRecentRuns()
	a.RecentRuns.Set(nil)
}

// --- Data / JSON / YAML / CSV / XML tool actions ---

// dataKey is everything a data conversion depends on.
type dataKey struct {
	input    string
	from, to DataFormat
	options  dataOptions
}

// dataTaskResult carries the off-thread Data tool conversion result together
// with the key that produced it.
type dataTaskResult struct {
	ready bool
	key   dataKey
	res   DataTransformResult
}

func computeDataTransform(_ context.Context, k dataKey) dataTaskResult {
	return dataTaskResult{
		ready: true,
		key:   k,
		res:   transform(k.input, k.from, k.to, k.options),
	}
}

func (a *App) currentDataKey() dataKey {
	return dataKey{
		input: a.DataInput.Get(),
		from:  DataFormat(a.DataFrom.Get()),
		to:    DataFormat(a.DataTo.Get()),
		options: dataOptions{
			indent:   IndentMode(a.DataIndentIdx.Get()),
			sortKeys: a.DataSortKeys.Get(),
			safeCSV:  a.DataSafeCSV.Get(),
		},
	}
}

func (a *App) peekDataKey() dataKey {
	return dataKey{
		input: a.DataInput.Peek(),
		from:  DataFormat(a.DataFrom.Peek()),
		to:    DataFormat(a.DataTo.Peek()),
		options: dataOptions{
			indent:   IndentMode(a.DataIndentIdx.Peek()),
			sortKeys: a.DataSortKeys.Peek(),
			safeCSV:  a.DataSafeCSV.Peek(),
		},
	}
}

// CurrentDataResult returns the latest off-thread Data tool result signal.
func (a *App) CurrentDataResult() DataTransformResult {
	return a.dataTask.result.Get().res
}

// peekDataResult returns the full Data tool result for an event handler (Copy /
// Save), reusing the off-thread result when it already matches the current key.
func (a *App) peekDataResult() DataTransformResult {
	k := a.peekDataKey()
	if out := a.dataTask.result.Peek(); out.ready && out.key == k {
		return out.res
	}

	return transform(k.input, k.from, k.to, k.options)
}

// SaveDataOutputAsync saves the formatted/converted text output to disk via
// Host.SaveFile (or falls back to an atomic file in OutputDir).
func (a *App) SaveDataOutputAsync() {
	res := a.peekDataResult()
	if !res.Valid || res.Output == "" {
		return
	}

	a.saveText(res.Output, "converted."+strings.ToLower(a.DataTo.Peek()), func(said string, _ bool) {
		a.DataNotice.Set(said)
	})
}

// probeTracker coordinates overlapping asynchronous file probes and
// cancellation across resets and sign-outs.
type probeTracker struct {
	gen     uint64
	nextID  uint64
	cancels map[uint64]context.CancelFunc
}

func (p *probeTracker) register(cancel context.CancelFunc) (gen, id uint64) {
	if p.cancels == nil {
		p.cancels = map[uint64]context.CancelFunc{}
	}

	p.nextID++
	id = p.nextID
	p.cancels[id] = cancel

	return p.gen, id
}

func (p *probeTracker) finish(gen, id uint64) (stale bool, remaining int) {
	if p.gen != gen {
		return true, len(p.cancels)
	}

	delete(p.cancels, id)

	return false, len(p.cancels)
}

func (p *probeTracker) reset() []context.CancelFunc {
	p.gen++
	cancels := make([]context.CancelFunc, 0, len(p.cancels))
	for _, cancel := range p.cancels {
		cancels = append(cancels, cancel)
	}
	clear(p.cancels)

	return cancels
}

func (a *App) cancelPDFProbes() {
	a.mu.Lock()
	cancels := a.pdfProbes.reset()
	a.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (a *App) cancelVideoProbes() {
	a.mu.Lock()
	cancels := a.videoProbes.reset()
	a.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (a *App) pdfProbeFunc() func(context.Context, string) (PDFFileInfo, error) {
	a.mu.Lock()
	fn := a.probePDF
	a.mu.Unlock()
	if fn != nil {
		return fn
	}

	return a.backend.PDFs().ProbePDF
}

func (a *App) mediaProbeFunc() func(context.Context, string) (MediaFileInfo, error) {
	a.mu.Lock()
	fn := a.probeMedia
	a.mu.Unlock()
	if fn != nil {
		return fn
	}

	return a.backend.Media().ProbeMedia
}

func normalizeProbePaths(paths []string, existing map[string]bool) []string {
	seen := make(map[string]bool, len(paths))
	candidates := make([]string, 0, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if existing[p] || seen[p] {
			continue
		}
		seen[p] = true
		candidates = append(candidates, p)
	}

	return candidates
}

// --- PDF Merge actions ---

// PickPDFsAsync opens the native OS file picker for PDF files.
func (a *App) PickPDFsAsync() {
	post := a.sessionPost()
	go func() {
		paths, err := a.host.PickPDFs()
		if err != nil {
			post(func() { a.PDFError.Set(a.t("pdf.picker_failed", err.Error())) })
			return
		}
		if len(paths) == 0 {
			return
		}
		post(func() { a.AddPDFPaths(paths) })
	}()
}

// AddPDFPathFromDraft adds a PDF path typed in the fallback path input.
func (a *App) AddPDFPathFromDraft() {
	raw := strings.TrimSpace(strings.Trim(a.PDFPathDraft.Peek(), `"'`))
	if raw == "" {
		return
	}
	a.PDFPathDraft.Set("")
	a.AddPDFPaths([]string{raw})
}

// AddPDFPaths validates each PDF via magic bytes + %PDF- header off the UI
// thread and appends valid entries to the PDF Merge bench.
func (a *App) AddPDFPaths(paths []string) {
	if a.PDFStatus.Peek() == BatchRunning {
		return
	}

	a.PDFError.Set("")
	current := a.PDFFiles.Peek()
	if a.PDFStatus.Peek() == BatchFinished {
		current = nil
	}

	existing := make(map[string]bool, len(current))
	for _, item := range current {
		existing[item.Info.Path] = true
	}

	candidates := normalizeProbePaths(paths, existing)
	if len(candidates) == 0 {
		if a.PDFStatus.Peek() == BatchFinished {
			a.PDFFiles.Set(nil)
			a.PDFStatus.Set(BatchEmpty)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.mu.Lock()
	gen, probeID := a.pdfProbes.register(cancel)
	a.mu.Unlock()
	a.PDFProbing.Set(true)

	post := a.sessionPost()
	probe := a.pdfProbeFunc()

	a.run(func() {
		defer cancel()

		var (
			probed   []PDFFileInfo
			firstErr string
		)
		for _, p := range candidates {
			if ctx.Err() != nil {
				break
			}
			info, err := probe(ctx, p)
			if err != nil {
				if ctx.Err() != nil {
					break
				}
				if firstErr == "" {
					firstErr = fmt.Sprintf("%s: %s", filepath.Base(p), err.Error())
				}
				continue
			}
			probed = append(probed, info)
		}

		post(func() {
			a.mu.Lock()
			stale, remaining := a.pdfProbes.finish(gen, probeID)
			a.mu.Unlock()
			if stale {
				return
			}
			a.PDFProbing.Set(remaining > 0)

			if a.PDFStatus.Peek() == BatchRunning {
				return
			}

			merged := slices.Clone(a.PDFFiles.Peek())
			if a.PDFStatus.Peek() == BatchFinished {
				merged = nil
			}
			seen := make(map[string]bool, len(merged))
			for _, item := range merged {
				seen[item.Info.Path] = true
			}

			for _, info := range probed {
				if seen[info.Path] {
					continue
				}
				a.mu.Lock()
				a.nextID++
				id := a.nextID
				a.mu.Unlock()
				merged = append(merged, QueuedPDF{
					ID:     id,
					Info:   info,
					Status: FileReady,
				})
				seen[info.Path] = true
			}

			if firstErr != "" {
				a.PDFError.Set(firstErr)
			}

			a.PDFFiles.Set(merged)
			if len(merged) > 0 {
				a.PDFStatus.Set(BatchFiles)
			} else {
				a.PDFStatus.Set(BatchEmpty)
			}
		})
	})
}

// MovePDF reorders the PDF at index by delta (-1 up, +1 down).
func (a *App) MovePDF(index, delta int) {
	if a.PDFStatus.Peek() == BatchRunning {
		return
	}
	cur := slices.Clone(a.PDFFiles.Peek())
	target := index + delta
	if index < 0 || index >= len(cur) || target < 0 || target >= len(cur) {
		return
	}
	cur[index], cur[target] = cur[target], cur[index]
	a.PDFFiles.Set(cur)
}

// RemovePDF removes one PDF from the merge list by ID.
func (a *App) RemovePDF(id int) {
	if a.PDFStatus.Peek() == BatchRunning {
		return
	}
	cur := slices.DeleteFunc(slices.Clone(a.PDFFiles.Peek()), func(q QueuedPDF) bool { return q.ID == id })
	a.PDFFiles.Set(cur)
	if len(cur) == 0 {
		a.PDFStatus.Set(BatchEmpty)
		a.PDFError.Set("")
	} else if a.PDFStatus.Peek() == BatchError {
		a.PDFStatus.Set(BatchFiles)
	}
}

// ClearPDFs resets the PDF Merge bench to empty.
func (a *App) ClearPDFs() {
	if a.PDFStatus.Peek() == BatchRunning {
		return
	}
	a.cancelPDFProbes()
	a.PDFProbing.Set(false)
	a.PDFFiles.Set(nil)
	a.PDFStatus.Set(BatchEmpty)
	a.PDFProgress.Set(0)
	a.PDFError.Set("")
	a.PDFResult.Set(PDFMergeOutcome{})
}

// StartPDFMerge runs internal/pdf.Engines.Merge off the main thread with
// progress updates and context cancellation.
func (a *App) StartPDFMerge() {
	if a.PDFStatus.Peek() == BatchRunning || a.PDFProbing.Peek() {
		return
	}

	if !a.backend.PDFs().Available() {
		a.PDFError.Set(a.t("pdf.engine_missing_reason"))
		return
	}

	files := slices.Clone(a.PDFFiles.Peek())
	if len(files) < 2 {
		a.PDFError.Set(a.t("pdf.err_need_two"))
		return
	}

	infos := make([]PDFFileInfo, len(files))
	for i := range files {
		files[i].Status = FileWaiting
		files[i].ErrorText = ""
		infos[i] = files[i].Info
	}

	a.PDFError.Set("")
	a.PDFFiles.Set(files)
	a.PDFStatus.Set(BatchRunning)
	a.PDFProgress.Set(0)
	a.PDFActiveCore.Set(1)

	outDir := a.OutputDir.Peek()
	if strings.TrimSpace(outDir) == "" {
		outDir = defaultOutputDir()
	}
	baseName := a.PDFOutputName.Peek()

	runCtx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.pdfCancel = cancel
	a.mu.Unlock()
	post := a.sessionPost()

	a.run(func() {
		defer cancel()

		res, err := a.backend.PDFs().MergePDFs(runCtx, infos, outDir, baseName, func(done, total int) {
			post(func() {
				cur := slices.Clone(a.PDFFiles.Peek())
				for i := range cur {
					if i < done {
						cur[i].Status = FileDone
					} else if i == done {
						cur[i].Status = FileRunning
					}
				}
				a.PDFFiles.Set(cur)
				if total > 0 {
					a.PDFProgress.Set(float64(done) / float64(total))
				}
			})
		})

		cancelled := errors.Is(runCtx.Err(), context.Canceled)
		post(func() {
			a.mu.Lock()
			a.pdfCancel = nil
			a.mu.Unlock()
			a.PDFActiveCore.Set(0)

			if err != nil {
				a.PDFStatus.Set(BatchError)
				if cancelled {
					a.PDFError.Set(a.t("pdf.err_cancelled"))
				} else {
					a.PDFError.Set(err.Error())
				}
				runs, rErr := a.backend.RecordRun(RecentRun{
					ID:        fmt.Sprintf("pdf-%d", time.Now().UnixNano()),
					Name:      a.t("pdf.many_pdfs", len(infos)),
					Tool:      a.t("pdf.title"),
					ToolName:  "pdf-merge",
					RouteSrc:  "PDF",
					RouteDst:  "PDF",
					Detail:    a.PDFError.Peek(),
					OutputDir: outDir,
					Success:   false,
					At:        time.Now(),
				})
				if rErr == nil {
					a.RecentRuns.Set(runs)
				}
				return
			}

			cur := slices.Clone(a.PDFFiles.Peek())
			for i := range cur {
				cur[i].Status = FileDone
			}
			a.PDFFiles.Set(cur)
			a.PDFProgress.Set(1)
			a.PDFResult.Set(res)
			a.PDFStatus.Set(BatchFinished)

			detail := a.t("pdf.history_detail_no_pages", FormatBytes(res.BytesOut), res.Elapsed.Seconds())
			if res.Pages > 0 {
				detail = a.t("pdf.history_detail_pages", res.Pages, FormatBytes(res.BytesOut), res.Elapsed.Seconds())
			}
			runs, rErr := a.backend.RecordRun(RecentRun{
				ID:        fmt.Sprintf("pdf-%d", time.Now().UnixNano()),
				Name:      res.OutputName,
				Tool:      a.t("pdf.title"),
				ToolName:  "pdf-merge",
				RouteSrc:  "PDF",
				RouteDst:  "PDF",
				Detail:    detail,
				OutputDir: outDir,
				Success:   true,
				At:        time.Now(),
			})
			if rErr == nil {
				a.RecentRuns.Set(runs)
			}
		})
	})
}

// CancelPDFMerge cancels a running PDF merge immediately.
func (a *App) CancelPDFMerge() {
	a.mu.Lock()
	cancel := a.pdfCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// --- Video & Audio Compress actions ---

// PickMediaAsync opens the native OS file picker for video & audio files.
func (a *App) PickMediaAsync() {
	post := a.sessionPost()
	go func() {
		paths, err := a.host.PickMedia()
		if err != nil {
			post(func() { a.VideoError.Set(a.t("video.picker_failed", err.Error())) })
			return
		}
		if len(paths) == 0 {
			return
		}
		post(func() { a.AddMediaPaths(paths) })
	}()
}

// AddMediaPathFromDraft adds a media file path typed into the fallback input.
func (a *App) AddMediaPathFromDraft() {
	raw := strings.TrimSpace(strings.Trim(a.VideoPathDraft.Peek(), `"'`))
	if raw == "" {
		return
	}
	a.VideoPathDraft.Set("")
	a.AddMediaPaths([]string{raw})
}

// AddMediaPaths probes video/audio files via magic bytes + ffprobe off the UI
// thread and queues valid entries.
func (a *App) AddMediaPaths(paths []string) {
	if a.VideoStatus.Peek() == BatchRunning {
		return
	}

	a.VideoError.Set("")
	current := a.VideoFiles.Peek()
	if a.VideoStatus.Peek() == BatchFinished {
		current = nil
	}

	existing := make(map[string]bool, len(current))
	for i := range current {
		existing[current[i].Info.Path] = true
	}

	candidates := normalizeProbePaths(paths, existing)
	if len(candidates) == 0 {
		if a.VideoStatus.Peek() == BatchFinished {
			a.VideoFiles.Set(nil)
			a.VideoStatus.Set(BatchEmpty)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	a.mu.Lock()
	gen, probeID := a.videoProbes.register(cancel)
	a.mu.Unlock()
	a.VideoProbing.Set(true)

	post := a.sessionPost()
	probe := a.mediaProbeFunc()

	a.run(func() {
		defer cancel()

		var (
			probed   []MediaFileInfo
			firstErr string
		)
		for _, p := range candidates {
			if ctx.Err() != nil {
				break
			}
			info, err := probe(ctx, p)
			if err != nil {
				if ctx.Err() != nil {
					break
				}
				if firstErr == "" {
					firstErr = fmt.Sprintf("%s: %s", filepath.Base(p), err.Error())
				}
				continue
			}
			probed = append(probed, info)
		}

		post(func() {
			a.mu.Lock()
			stale, remaining := a.videoProbes.finish(gen, probeID)
			a.mu.Unlock()
			if stale {
				return
			}
			a.VideoProbing.Set(remaining > 0)

			if a.VideoStatus.Peek() == BatchRunning {
				return
			}

			merged := slices.Clone(a.VideoFiles.Peek())
			if a.VideoStatus.Peek() == BatchFinished {
				merged = nil
			}
			seen := make(map[string]bool, len(merged))
			for i := range merged {
				seen[merged[i].Info.Path] = true
			}

			for i := range probed {
				info := probed[i]
				if seen[info.Path] {
					continue
				}
				a.mu.Lock()
				a.nextID++
				id := a.nextID
				a.mu.Unlock()
				merged = append(merged, QueuedMedia{
					ID:     id,
					Info:   info,
					Status: FileReady,
				})
				seen[info.Path] = true
			}

			if firstErr != "" {
				a.VideoError.Set(firstErr)
			}

			a.VideoFiles.Set(merged)
			if len(merged) > 0 {
				a.VideoStatus.Set(BatchFiles)
			} else {
				a.VideoStatus.Set(BatchEmpty)
			}
		})
	})
}

// RemoveMedia removes one media row by ID.
func (a *App) RemoveMedia(id int) {
	if a.VideoStatus.Peek() == BatchRunning {
		return
	}
	cur := slices.DeleteFunc(slices.Clone(a.VideoFiles.Peek()), func(q QueuedMedia) bool { return q.ID == id })
	a.VideoFiles.Set(cur)
	if len(cur) == 0 {
		a.VideoStatus.Set(BatchEmpty)
		a.VideoError.Set("")
	} else if a.VideoStatus.Peek() == BatchError {
		hasFailed := slices.ContainsFunc(cur, func(q QueuedMedia) bool { return q.Status == FileFailed })
		if !hasFailed {
			a.VideoStatus.Set(BatchFinished)
		}
	}
}

// ClearMedia resets the Video & Audio Compress bench to empty.
func (a *App) ClearMedia() {
	if a.VideoStatus.Peek() == BatchRunning {
		return
	}
	a.cancelVideoProbes()
	a.VideoProbing.Set(false)
	a.VideoFiles.Set(nil)
	a.VideoStatus.Set(BatchEmpty)
	a.VideoProgress.Set(0)
	a.VideoSummary.Set("")
	a.VideoDetail.Set("")
	a.VideoError.Set("")
}

// StartVideoCompress runs bounded concurrent media compression off the main thread.
func (a *App) StartVideoCompress(retryOnly bool) {
	if a.VideoStatus.Peek() == BatchRunning || a.VideoProbing.Peek() {
		return
	}

	if !a.backend.Media().Available() {
		a.VideoError.Set(a.t("video.engine_missing_short"))
		return
	}

	files := slices.Clone(a.VideoFiles.Peek())
	if len(files) == 0 {
		return
	}

	var indices []int
	var toRun []MediaFileInfo
	for i := range files {
		if retryOnly && files[i].Status != FileFailed {
			continue
		}
		files[i].Status = FileWaiting
		files[i].ErrorText = ""
		files[i].Progress = 0
		indices = append(indices, i)
		toRun = append(toRun, files[i].Info)
	}
	if len(toRun) == 0 {
		return
	}

	a.VideoError.Set("")
	a.VideoFiles.Set(files)
	a.VideoStatus.Set(BatchRunning)
	a.VideoProgress.Set(0)
	a.VideoActiveCore.Set(0)

	outputDir := a.OutputDir.Peek()
	if strings.TrimSpace(outputDir) == "" {
		outputDir = defaultOutputDir()
	}

	runCtx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.videoCancel = cancel
	a.mu.Unlock()
	post := a.sessionPost()

	startedAt := time.Now()

	a.run(func() {
		defer cancel()

		outcomes := CompressMediaBatch(
			runCtx,
			a.backend.Media(),
			toRun,
			outputDir,
			a.MaxCores,
			func(ev MediaBatchEvent) {
				post(func() {
					cur := slices.Clone(a.VideoFiles.Peek())
					idx := indices[ev.Index]
					if idx >= 0 && idx < len(cur) {
						if ev.Outcome != nil {
							if ev.Outcome.Err != nil {
								cur[idx].Status = FileFailed
								if errors.Is(ev.Outcome.Err, context.Canceled) {
									cur[idx].ErrorText = a.t("common.cancelled")
								} else {
									cur[idx].ErrorText = ev.Outcome.Err.Error()
								}
							} else {
								cur[idx].Status = FileDone
								cur[idx].Progress = 1
								cur[idx].OutputPath = ev.Outcome.OutputPath
								cur[idx].OutputName = ev.Outcome.OutputName
								cur[idx].BytesOut = ev.Outcome.BytesOut
								cur[idx].Smaller = ev.Outcome.Smaller
								cur[idx].SavedPct = ev.Outcome.SavedPercent()
								cur[idx].Summary = ev.Outcome.Summary
							}
						} else if ev.Started {
							cur[idx].Status = FileRunning
							cur[idx].Progress = ev.Progress
						}
						a.VideoFiles.Set(cur)
					}

					a.VideoActiveCore.Set(ev.ActiveCores)
					if ev.TotalCount > 0 {
						a.VideoProgress.Set(float64(ev.DoneCount) / float64(ev.TotalCount))
					}
				})
			},
		)

		elapsed := time.Since(startedAt)
		cancelled := errors.Is(runCtx.Err(), context.Canceled)

		post(func() {
			a.mu.Lock()
			a.videoCancel = nil
			a.mu.Unlock()
			a.VideoActiveCore.Set(0)

			cur := a.VideoFiles.Peek()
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
				a.VideoStatus.Set(BatchError)
				a.VideoSummary.Set(a.t("common.done_of_total", okCount, len(cur)))
				a.VideoDetail.Set(a.t("common.failed_rows_detail", failCount))
			default:
				a.VideoStatus.Set(BatchFinished)
				savedPct := 0
				if totalIn > 0 && totalOut < totalIn {
					savedPct = int((totalIn - totalOut) * 100 / totalIn)
				}
				if okCount == 1 {
					a.VideoSummary.Set(a.t("video.summary_done_one"))
				} else {
					a.VideoSummary.Set(a.t("video.summary_done_many", okCount))
				}
				a.VideoDetail.Set(a.t("common.size_summary",
					FormatBytes(totalIn), FormatBytes(totalOut), savedPct, elapsed.Seconds()))
			}

			runName := a.t("video.history_many", len(outcomes))
			srcTag := "MEDIA"
			dstTag := "MP4"
			if len(toRun) == 1 {
				runName = toRun[0].Name
				srcTag = toRun[0].FormatTag
				if !toRun[0].IsVideo {
					dstTag = "MP3"
				}
			}

			runs, err := a.backend.RecordRun(RecentRun{
				ID:        fmt.Sprintf("vid-%d", time.Now().UnixNano()),
				Name:      runName,
				Tool:      a.t("video.history_tool"),
				ToolName:  "video-compress",
				RouteSrc:  srcTag,
				RouteDst:  dstTag,
				Detail:    a.VideoDetail.Peek(),
				OutputDir: outputDir,
				Success:   failCount == 0 && !cancelled,
				At:        time.Now(),
			})
			if err == nil {
				a.RecentRuns.Set(runs)
			}
		})
	})
}

// CancelVideoCompress cancels a running video/audio compression batch immediately.
func (a *App) CancelVideoCompress() {
	a.mu.Lock()
	cancel := a.videoCancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}
