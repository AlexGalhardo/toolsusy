package desktopui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/AlexGalhardo/transylo/internal/cpu"
)

// MediaFileInfo is the magic-byte- and ffprobe-verified metadata of a video or
// audio file queued for compression.
type MediaFileInfo struct {
	Path      string
	Name      string
	MIME      string
	FormatTag string
	SizeBytes int64
	IsVideo   bool
	IsAudio   bool
	Width     int
	Height    int
	Duration  time.Duration
}

// MediaSummary formats a concise row subtitle (e.g. "MP4 · 1920 × 1080 · 01:24").
func (m MediaFileInfo) MediaSummary() string {
	parts := []string{m.FormatTag}
	if m.IsVideo && m.Width > 0 && m.Height > 0 {
		parts = append(parts, fmt.Sprintf("%d × %d", m.Width, m.Height))
	}
	if m.Duration > 0 {
		parts = append(parts, formatDurationShort(m.Duration))
	}
	parts = append(parts, FormatBytes(m.SizeBytes))
	return strings.Join(parts, " · ")
}

// VideoCompressOutcome is the per-file result of a video/audio compression run.
type VideoCompressOutcome struct {
	InputPath  string
	OutputPath string
	OutputName string
	BytesIn    int64
	BytesOut   int64
	Smaller    bool
	Summary    string
	Elapsed    time.Duration
	Err        error
}

// SavedPercent returns the percentage reduction (0 when the original was kept).
func (o VideoCompressOutcome) SavedPercent() int {
	if !o.Smaller || o.BytesIn <= 0 || o.BytesOut <= 0 || o.BytesOut >= o.BytesIn {
		return 0
	}

	return int(math.Round(float64(o.BytesIn-o.BytesOut) * 100 / float64(o.BytesIn)))
}

// MediaCompressor probes and compresses video and audio files.
type MediaCompressor interface {
	EngineLabel() string
	Available() bool
	ProbeMedia(ctx context.Context, path string) (MediaFileInfo, error)
	CompressFile(
		ctx context.Context,
		input MediaFileInfo,
		outputDir string,
		onProgress func(float64),
	) (VideoCompressOutcome, error)
}

// MediaBatchEvent reports lifecycle transitions for Video/Audio Compress batches.
type MediaBatchEvent struct {
	Index       int
	ActiveCores int
	DoneCount   int
	TotalCount  int
	Started     bool
	Progress    float64
	Outcome     *VideoCompressOutcome
}

// CompressMediaBatch runs bounded concurrent media compression sized from the
// CPU budget (2 cores per ffmpeg worker when available, capped by cpu.Limit()).
func CompressMediaBatch(
	ctx context.Context,
	comp MediaCompressor,
	files []MediaFileInfo,
	outputDir string,
	coreBudget int,
	onEvent func(MediaBatchEvent),
) []VideoCompressOutcome {
	total := len(files)
	results := make([]VideoCompressOutcome, total)
	if total == 0 {
		return results
	}

	// Videos use 2 cores per worker (design/v1/screens_tools.py: 3 files at a time on 6 cores).
	coresPerJob := 2
	budget := min(max(coreBudget, 1), cpu.Limit())
	workers := min(max(budget/coresPerJob, 1), total)

	type job struct {
		index int
		info  MediaFileInfo
	}

	jobsCh := make(chan job, total)
	for i, f := range files {
		jobsCh <- job{index: i, info: f}
	}
	close(jobsCh)

	var (
		mu         sync.Mutex
		activeJobs int
		doneCount  int
		wg         sync.WaitGroup
	)

	emit := func(ev MediaBatchEvent) {
		if onEvent != nil {
			onEvent(ev)
		}
	}

	for range workers {
		wg.Go(func() {
			for j := range jobsCh {
				if err := ctx.Err(); err != nil {
					res := VideoCompressOutcome{
						InputPath: j.info.Path,
						BytesIn:   j.info.SizeBytes,
						Err:       err,
					}
					mu.Lock()
					results[j.index] = res
					doneCount++
					ev := MediaBatchEvent{
						Index:       j.index,
						ActiveCores: min(activeJobs*coresPerJob, budget),
						DoneCount:   doneCount,
						TotalCount:  total,
						Outcome:     &res,
					}
					mu.Unlock()
					emit(ev)
					continue
				}

				mu.Lock()
				activeJobs++
				startEv := MediaBatchEvent{
					Index:       j.index,
					ActiveCores: min(activeJobs*coresPerJob, budget),
					DoneCount:   doneCount,
					TotalCount:  total,
					Started:     true,
				}
				mu.Unlock()
				emit(startEv)

				res, _ := comp.CompressFile(ctx, j.info, outputDir, func(p float64) {
					mu.Lock()
					ev := MediaBatchEvent{
						Index:       j.index,
						ActiveCores: min(activeJobs*coresPerJob, budget),
						DoneCount:   doneCount,
						TotalCount:  total,
						Started:     true,
						Progress:    p,
					}
					mu.Unlock()
					emit(ev)
				})

				mu.Lock()
				activeJobs--
				doneCount++
				results[j.index] = res
				doneEv := MediaBatchEvent{
					Index:       j.index,
					ActiveCores: min(activeJobs*coresPerJob, budget),
					DoneCount:   doneCount,
					TotalCount:  total,
					Outcome:     &res,
				}
				mu.Unlock()
				emit(doneEv)
			}
		})
	}

	wg.Wait()
	return results
}

func formatDurationShort(d time.Duration) string {
	secs := int(d.Round(time.Second).Seconds())
	if secs < 0 {
		secs = 0
	}
	h := secs / 3600
	m := (secs % 3600) / 60
	s := secs % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}
