package desktopui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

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

// videoState owns the Video & Audio Compress workbench signals, async probe
// tracker, and compression cancellation.
type videoState struct {
	VideoStatus     *ui.Signal[BatchStatus]
	VideoFiles      *ui.Signal[[]QueuedMedia]
	VideoProbing    *ui.Signal[bool]
	VideoPathDraft  *ui.Signal[string]
	VideoError      *ui.Signal[string]
	VideoDropHover  *ui.Signal[bool]
	VideoProgress   *ui.Signal[float64]
	VideoActiveCore *ui.Signal[int]
	VideoSummary    *ui.Signal[string]
	VideoDetail     *ui.Signal[string]

	videoMu     sync.Mutex
	videoCancel context.CancelFunc
	videoProbes probeTracker
	probeMedia  func(context.Context, string) (MediaFileInfo, error)
}

func newVideoState() *videoState {
	return &videoState{
		VideoStatus:     ui.NewSignal(BatchStatus("")),
		VideoFiles:      ui.NewSignalFunc([]QueuedMedia(nil), nil),
		VideoProbing:    ui.NewSignal(false),
		VideoPathDraft:  ui.NewSignal(""),
		VideoError:      ui.NewSignal(""),
		VideoDropHover:  ui.NewSignal(false),
		VideoProgress:   ui.NewSignal(0.0),
		VideoActiveCore: ui.NewSignal(0),
		VideoSummary:    ui.NewSignal(""),
		VideoDetail:     ui.NewSignal(""),
	}
}

func (s *videoState) cancelProbes() {
	s.videoMu.Lock()
	cancels := s.videoProbes.reset()
	s.videoMu.Unlock()

	for _, cancel := range cancels {
		cancel()
	}
}

func (s *videoState) cancelCompression() {
	s.videoMu.Lock()
	cancel := s.videoCancel
	s.videoMu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (s *videoState) cancelActive() {
	s.cancelCompression()
	s.cancelProbes()
}

func (s *videoState) reset() {
	s.cancelProbes()
	s.VideoStatus.Set(BatchEmpty)
	s.VideoFiles.Set(nil)
	s.VideoProbing.Set(false)
	s.VideoPathDraft.Set("")
	s.VideoError.Set("")
	s.VideoDropHover.Set(false)
	s.VideoProgress.Set(0)
	s.VideoActiveCore.Set(0)
	s.VideoSummary.Set("")
	s.VideoDetail.Set("")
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
	a.videoMu.Lock()
	gen, probeID := a.videoProbes.register(cancel)
	a.videoMu.Unlock()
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
			a.videoMu.Lock()
			stale, remaining := a.videoProbes.finish(gen, probeID)
			a.videoMu.Unlock()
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
	a.videoState.cancelProbes()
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
	a.videoMu.Lock()
	a.videoCancel = cancel
	a.videoMu.Unlock()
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
			a.videoMu.Lock()
			a.videoCancel = nil
			a.videoMu.Unlock()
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
				ID:         fmt.Sprintf("vid-%d", time.Now().UnixNano()),
				Name:       runName,
				Tool:       a.t("video.history_tool"),
				ToolName:   "video-compress",
				RouteSrc:   srcTag,
				RouteDst:   dstTag,
				Detail:     a.VideoDetail.Peek(),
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

// CancelVideoCompress cancels a running video/audio compression batch immediately.
func (a *App) CancelVideoCompress() {
	a.cancelCompression()
}
