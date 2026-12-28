package desktopui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/AlexGalhardo/transylo/app/tools"
	"github.com/AlexGalhardo/transylo/internal/cpu"
	vipsimage "github.com/AlexGalhardo/transylo/internal/image"
)

// ImageFileInfo is the magic-byte-verified metadata of a queued input image.
type ImageFileInfo struct {
	Path      string
	Name      string
	Format    vipsimage.Format
	FormatTag string
	MIME      string
	SizeBytes int64
	Width     int
	Height    int
}

// ConvertOutcome is the per-file result of a batch image conversion.
type ConvertOutcome struct {
	InputPath  string
	OutputPath string
	OutputName string
	BytesIn    int64
	BytesOut   int64
	Width      int
	Height     int
	Elapsed    time.Duration
	Err        error
}

// SavedPercent returns the percentage size reduction (0 when output is larger).
func (o ConvertOutcome) SavedPercent() int {
	if o.BytesIn <= 0 || o.BytesOut <= 0 || o.BytesOut >= o.BytesIn {
		return 0
	}

	return int(math.Round(float64(o.BytesIn-o.BytesOut) * 100 / float64(o.BytesIn)))
}

// ImageConverter probes and converts raster images on disk.
type ImageConverter interface {
	EngineLabel() string
	Available() bool
	WritableFormats() []vipsimage.Format
	ProbeFile(ctx context.Context, path string) (ImageFileInfo, error)
	ConvertFile(ctx context.Context, input ImageFileInfo, opts tools.ImageConvertOptions, outputDir string) (ConvertOutcome, error)
}

// streamFile copies src to dst with io.Copy (never buffering whole files in RAM).
func streamFile(srcPath, dstPath string) (int64, error) {
	in, err := os.Open(srcPath)
	if err != nil {
		return 0, err
	}
	defer func() { _ = in.Close() }()

	out, err := os.Create(dstPath)
	if err != nil {
		return 0, err
	}

	n, err := io.Copy(out, in)
	if err != nil {
		_ = out.Close()
		_ = os.Remove(dstPath)
		return 0, err
	}

	if err := out.Close(); err != nil {
		_ = os.Remove(dstPath)
		return 0, err
	}

	return n, nil
}

// createUniqueFile atomically creates <stem><ext> (or <stem>-2<ext>, ...) in
// dir using O_CREATE|O_EXCL so concurrent callers never clobber each other.
func createUniqueFile(dir, inputName, ext string) (*os.File, string, error) {
	base := strings.TrimSuffix(filepath.Base(inputName), filepath.Ext(inputName))
	if base == "" {
		base = "image"
	}

	tryCreate := func(name string) (*os.File, string, error) {
		candidate := filepath.Join(dir, name)
		f, err := os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		return f, candidate, err
	}

	if f, p, err := tryCreate(base + ext); err == nil {
		return f, p, nil
	} else if !errors.Is(err, os.ErrExist) {
		return nil, "", err
	}

	for n := 2; n < 10_000; n++ {
		if f, p, err := tryCreate(fmt.Sprintf("%s-%d%s", base, n, ext)); err == nil {
			return f, p, nil
		} else if !errors.Is(err, os.ErrExist) {
			return nil, "", err
		}
	}

	return tryCreate(fmt.Sprintf("%s-%d%s", base, time.Now().UnixNano(), ext))
}

// BatchEvent reports per-file lifecycle transitions during ConvertBatch.
type BatchEvent struct {
	Index       int
	ActiveCores int
	DoneCount   int
	TotalCount  int
	Started     bool
	Outcome     *ConvertOutcome
}

// DefaultCoreBudget returns the default worker concurrency: all but 2 cores
// when the host has more than 2 CPUs (matching the design's 6 of 8 default),
// always bounded by internal/cpu.Limit().
func DefaultCoreBudget() (used, total int) {
	total = cpu.Limit()
	if total <= 2 {
		return total, total
	}

	return total - 2, total
}

// ConvertBatch converts files concurrently using a bounded worker pool sized to
// min(concurrency, cpu.Limit()). Context cancellation halts queued items and
// propagates into running conversions immediately.
func ConvertBatch(
	ctx context.Context,
	conv ImageConverter,
	files []ImageFileInfo,
	opts tools.ImageConvertOptions,
	outputDir string,
	concurrency int,
	onEvent func(BatchEvent),
) []ConvertOutcome {
	total := len(files)
	results := make([]ConvertOutcome, total)
	if total == 0 {
		return results
	}

	workers := min(max(concurrency, 1), cpu.Limit(), total)

	type job struct {
		index int
		info  ImageFileInfo
	}

	jobsCh := make(chan job, total)
	for i, f := range files {
		jobsCh <- job{index: i, info: f}
	}
	close(jobsCh)

	var (
		mu          sync.Mutex
		activeCores int
		doneCount   int
		wg          sync.WaitGroup
	)

	emit := func(ev BatchEvent) {
		if onEvent != nil {
			onEvent(ev)
		}
	}

	for range workers {
		wg.Go(func() {
			for j := range jobsCh {
				if err := ctx.Err(); err != nil {
					res := ConvertOutcome{
						InputPath: j.info.Path,
						BytesIn:   j.info.SizeBytes,
						Err:       err,
					}
					mu.Lock()
					results[j.index] = res
					doneCount++
					ev := BatchEvent{
						Index:       j.index,
						ActiveCores: activeCores,
						DoneCount:   doneCount,
						TotalCount:  total,
						Outcome:     &res,
					}
					mu.Unlock()
					emit(ev)
					continue
				}

				mu.Lock()
				activeCores++
				startEv := BatchEvent{
					Index:       j.index,
					ActiveCores: activeCores,
					DoneCount:   doneCount,
					TotalCount:  total,
					Started:     true,
				}
				mu.Unlock()
				emit(startEv)

				res, _ := conv.ConvertFile(ctx, j.info, opts, outputDir)

				mu.Lock()
				activeCores--
				doneCount++
				results[j.index] = res
				doneEv := BatchEvent{
					Index:       j.index,
					ActiveCores: activeCores,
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

// FormatBytes formats a byte count concisely (e.g. "742 KB", "8.4 MB").
func FormatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
	}
}
