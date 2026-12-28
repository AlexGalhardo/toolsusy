package desktopui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AlexGalhardo/transylo/internal/compressor"
	"github.com/AlexGalhardo/transylo/internal/cpu"
	"github.com/AlexGalhardo/transylo/internal/detect"
	"github.com/AlexGalhardo/transylo/internal/editor"
	"github.com/AlexGalhardo/transylo/internal/engine"
	"github.com/AlexGalhardo/transylo/internal/ffmpeg"
)

// VideoPreset controls the target CRF / compression trade-off for video files.
type VideoPreset string

const (
	PresetBalanced VideoPreset = "Balanced (CRF 28)"
	PresetSmaller  VideoPreset = "Smaller file (CRF 32)"
	PresetQuality  VideoPreset = "Higher quality (CRF 23)"
)

// VideoPresets lists the selectable quality presets in UI order.
var VideoPresets = []string{
	string(PresetBalanced),
	string(PresetSmaller),
	string(PresetQuality),
}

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
	HasFFmpeg() bool
	HasX264() bool
	HasMP3() bool
	ProbeMedia(ctx context.Context, path string) (MediaFileInfo, error)
	CompressFile(
		ctx context.Context,
		input MediaFileInfo,
		preset VideoPreset,
		outputDir string,
		onProgress func(float64),
	) (VideoCompressOutcome, error)
}

// LocalMediaCompressor wires Transylo's internal/ffmpeg, internal/editor, and
// internal/compressor packages with honest codec probing.
type LocalMediaCompressor struct {
	workRoot   string
	ffmpegPath string
	ffprobe    string
	runner     *engine.Runner
	editor     *editor.Editor
	comp       *compressor.Compressor
	caps       ffmpeg.Capabilities
	hasX264    bool
	hasMP3     bool
}

// NewLocalMediaCompressor resolves ffmpeg/ffprobe on the host, reads real
// encoder capabilities (including whether libx264 is present), and builds
// internal/compressor + internal/editor.
func NewLocalMediaCompressor(ctx context.Context, workRoot string) *LocalMediaCompressor {
	if workRoot != "" {
		_ = os.MkdirAll(workRoot, 0o700)
	}

	c := &LocalMediaCompressor{workRoot: workRoot}

	ffPath := strings.TrimSpace(os.Getenv("FFMPEG_PATH"))
	if ffPath == "" {
		if p, err := exec.LookPath("ffmpeg"); err == nil {
			ffPath = p
		}
	}
	fpPath := strings.TrimSpace(os.Getenv("FFPROBE_PATH"))
	if fpPath == "" {
		if p, err := exec.LookPath("ffprobe"); err == nil {
			fpPath = p
		}
	}
	if ffPath == "" || fpPath == "" {
		return c
	}

	runner, err := engine.NewRunner(engine.RunnerOptions{
		Limits: engine.Limits{
			Timeout:      15 * time.Minute,
			AddressSpace: 3 << 30,
			CPU:          10 * time.Minute,
			FileSize:     2 << 30,
			Processes:    512,
			OpenFiles:    512,
		},
	})
	if err != nil {
		return c
	}

	c.ffmpegPath = ffPath
	c.ffprobe = fpPath
	c.runner = runner

	probeDir, mkErr := os.MkdirTemp(workRoot, "transylo-ff-probe-")
	if mkErr == nil {
		defer func() { _ = os.RemoveAll(probeDir) }()
		pCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		caps, capErr := ffmpeg.ReadCapabilities(pCtx, ffmpeg.Engine{FFmpeg: ffPath, FFprobe: fpPath}, runner, probeDir)
		cancel()
		if capErr == nil {
			c.caps = caps
			c.hasX264 = caps.Has("libx264")
			c.hasMP3 = caps.Has("libmp3lame")
		}
	}

	ed, err := editor.New(editor.Options{
		Runner:  runner,
		FFmpeg:  ffPath,
		FFprobe: fpPath,
	})
	if err == nil {
		c.editor = ed
	}

	comp, err := compressor.New(compressor.Options{
		Runner: runner,
		FFmpeg: ffPath,
		Prober: ed,
	})
	if err == nil {
		c.comp = comp
	}

	return c
}

// HasFFmpeg reports whether ffmpeg and ffprobe are installed.
func (c *LocalMediaCompressor) HasFFmpeg() bool {
	return c != nil && c.ffmpegPath != "" && c.ffprobe != "" && c.runner != nil
}

// HasX264 reports whether the local ffmpeg includes libx264 for H.264 MP4 output.
func (c *LocalMediaCompressor) HasX264() bool { return c != nil && c.hasX264 }

// HasMP3 reports whether the local ffmpeg includes libmp3lame for MP3 audio output.
func (c *LocalMediaCompressor) HasMP3() bool { return c != nil && c.hasMP3 }

// EngineLabel describes the active ffmpeg build truthfully.
func (c *LocalMediaCompressor) EngineLabel() string {
	if !c.HasFFmpeg() {
		return "ffmpeg not found"
	}
	if !c.hasX264 {
		return "ffmpeg (no libx264 · audio MP3 ready)"
	}
	return "ffmpeg (libx264 + libmp3lame)"
}

// ProbeMedia validates a video or audio file via magic bytes (internal/detect)
// and reads real streams/duration through internal/editor.Editor.Probe.
func (c *LocalMediaCompressor) ProbeMedia(ctx context.Context, path string) (MediaFileInfo, error) {
	if err := ctx.Err(); err != nil {
		return MediaFileInfo{}, err
	}

	stat, err := os.Stat(path)
	if err != nil {
		return MediaFileInfo{}, fmt.Errorf("Cannot read file: %w", err)
	}
	if stat.IsDir() {
		return MediaFileInfo{}, errors.New("That path is a folder, not a video or audio file.")
	}
	if stat.Size() == 0 {
		return MediaFileInfo{}, errors.New("That file is empty.")
	}

	f, err := os.Open(path)
	if err != nil {
		return MediaFileInfo{}, fmt.Errorf("Cannot open file: %w", err)
	}
	kind, detErr := detect.Of(f)
	_ = f.Close()
	if detErr != nil {
		return MediaFileInfo{}, errors.New("Not a readable video or audio file: unrecognised format.")
	}

	isVideoMIME := strings.HasPrefix(kind.MIME, "video/")
	isAudioMIME := strings.HasPrefix(kind.MIME, "audio/")
	if !isVideoMIME && !isAudioMIME {
		return MediaFileInfo{}, fmt.Errorf("That file is %s, which Video & Audio Compress cannot read.", kind.Label)
	}

	info := MediaFileInfo{
		Path:      path,
		Name:      filepath.Base(path),
		MIME:      kind.MIME,
		FormatTag: strings.ToUpper(strings.TrimPrefix(kind.Extension, ".")),
		SizeBytes: stat.Size(),
		IsVideo:   isVideoMIME,
		IsAudio:   isAudioMIME,
	}

	if c.editor != nil {
		workDir, err := os.MkdirTemp(c.workRoot, "transylo-media-probe-")
		if err == nil {
			defer func() { _ = os.RemoveAll(workDir) }()
			staged := filepath.Join(workDir, "probe"+kind.Extension)
			if _, copyErr := streamFile(path, staged); copyErr == nil {
				media, probeErr := c.editor.Probe(ctx, workDir, staged)
				if probeErr != nil {
					return MediaFileInfo{}, friendlyMediaError(probeErr)
				}
				info.IsVideo = media.HasVideo()
				info.IsAudio = media.HasAudio()
				info.Width = media.Width
				info.Height = media.Height
				info.Duration = media.Duration
			}
		}
	}

	return info, nil
}

// CompressFile compresses a video (to MP4) or audio file (to MP3) through
// Transylo's internal/compressor / ffmpeg engine, preserving the original if
// re-encoding does not reduce file size.
func (c *LocalMediaCompressor) CompressFile(
	ctx context.Context,
	input MediaFileInfo,
	preset VideoPreset,
	outputDir string,
	onProgress func(float64),
) (VideoCompressOutcome, error) {
	start := time.Now()
	out := VideoCompressOutcome{
		InputPath: input.Path,
		BytesIn:   input.SizeBytes,
	}

	if err := ctx.Err(); err != nil {
		out.Err = err
		return out, err
	}

	if !c.HasFFmpeg() || c.comp == nil {
		out.Err = errors.New("Video and audio compression requires ffmpeg and ffprobe installed in PATH.")
		return out, out.Err
	}

	if input.IsVideo && !c.hasX264 {
		out.Err = errors.New("This local ffmpeg build does not include libx264 (H.264 encoder). Install a GPL ffmpeg build to compress video files; audio files can still be compressed to MP3.")
		return out, out.Err
	}
	if !input.IsVideo && !c.hasMP3 {
		out.Err = errors.New("This local ffmpeg build does not include libmp3lame (MP3 encoder).")
		return out, out.Err
	}

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		out.Err = fmt.Errorf("Cannot create output folder: %w", err)
		return out, out.Err
	}

	workDir, err := os.MkdirTemp(c.workRoot, "transylo-compress-")
	if err != nil {
		out.Err = fmt.Errorf("Cannot create scratch directory: %w", err)
		return out, out.Err
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	ext := filepath.Ext(input.Name)
	if ext == "" {
		ext = ".bin"
	}
	staged := filepath.Join(workDir, "input"+ext)
	if _, err := streamFile(input.Path, staged); err != nil {
		out.Err = fmt.Errorf("Cannot stage input file: %w", err)
		return out, out.Err
	}

	progressFn := func(p editor.Progress) {
		if onProgress != nil && p.Percent > 0 {
			onProgress(min(1.0, float64(p.Percent)/100.0))
		}
	}

	var res compressor.Result
	var targetExt string

	if input.IsVideo {
		targetExt = ".mp4"
		if preset == PresetBalanced || preset == "" {
			res, err = c.comp.Video(ctx, compressor.Request{
				Dir:      workDir,
				Input:    staged,
				Output:   "candidate.mp4",
				Progress: progressFn,
			})
		} else {
			crf := 28
			if preset == PresetSmaller {
				crf = 32
			} else if preset == PresetQuality {
				crf = 23
			}
			res, err = c.customVideoPass(ctx, workDir, staged, "candidate.mp4", crf, input.SizeBytes)
		}
	} else {
		targetExt = ".mp3"
		res, err = c.comp.Audio(ctx, compressor.Request{
			Dir:      workDir,
			Input:    staged,
			Output:   "candidate.mp3",
			Progress: progressFn,
		})
	}

	if err != nil {
		if ctx.Err() != nil {
			out.Err = ctx.Err()
			return out, out.Err
		}
		out.Err = friendlyMediaError(err)
		return out, out.Err
	}

	stem := strings.TrimSuffix(filepath.Base(input.Name), filepath.Ext(input.Name))
	outBase := stem + "-smaller"
	outExt := targetExt
	if !res.Smaller {
		// Original kept: preserve original extension.
		outBase = stem
		outExt = ext
	}

	destPath, written, err := streamToUniqueOutput(res.Path, outputDir, outBase+outExt, outExt)
	if err != nil {
		out.Err = fmt.Errorf("Cannot save output file: %w", err)
		return out, out.Err
	}

	out.OutputPath = destPath
	out.OutputName = filepath.Base(destPath)
	out.BytesOut = written
	out.Smaller = res.Smaller
	out.Summary = res.Summary()
	out.Elapsed = time.Since(start)
	return out, nil
}

func (c *LocalMediaCompressor) customVideoPass(
	ctx context.Context,
	workDir, inputPath, outName string,
	crf int,
	originalBytes int64,
) (compressor.Result, error) {
	candidate := filepath.Join(workDir, outName)
	args := append(ffmpeg.Base(), "-i", inputPath)
	args = append(args, ffmpeg.Threads()...)
	args = append(args,
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", strconv.Itoa(crf),
		"-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-b:a", "128k",
		"-movflags", "+faststart",
		candidate,
	)

	engRes, err := c.runner.Run(ctx, engine.Command{
		Path: c.ffmpegPath,
		Args: args,
		Dir:  workDir,
	})
	if err != nil {
		return compressor.Result{}, compressor.Classify(err)
	}

	st, err := os.Stat(candidate)
	if err != nil {
		return compressor.Result{}, err
	}

	if st.Size() < originalBytes {
		return compressor.Result{
			Path:          candidate,
			Bytes:         st.Size(),
			OriginalBytes: originalBytes,
			Smaller:       true,
			CPUTime:       engRes.CPUTime,
		}, nil
	}

	_ = os.Remove(candidate)
	return compressor.Result{
		Path:          inputPath,
		Bytes:         originalBytes,
		OriginalBytes: originalBytes,
		Smaller:       false,
		CPUTime:       engRes.CPUTime,
	}, nil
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
	preset VideoPreset,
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

				res, _ := comp.CompressFile(ctx, j.info, preset, outputDir, func(p float64) {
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

func friendlyMediaError(err error) error {
	if err == nil {
		return nil
	}
	var carrier interface{ Message() string }
	if errors.As(err, &carrier) {
		return errors.New(carrier.Message())
	}
	return err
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
