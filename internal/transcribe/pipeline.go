package transcribe

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/AlexGalhardo/transylo/internal/cpu"
	"github.com/AlexGalhardo/transylo/internal/ffmpeg"
)

// Errors of a file.
var (
	ErrNoAudio       = errors.New("transcribe: the file has no audio")
	ErrTooLong       = errors.New("transcribe: the audio is too long")
	ErrProviderPanic = errors.New("transcribe: the provider panicked")
)

// Defaults of a [Pipeline].
const (
	DefaultChunkDuration = 10 * time.Minute
	// DefaultMaxDuration keeps the decoded audio under 700 MB of disk.
	DefaultMaxDuration = 6 * time.Hour
)

// defaultMaxWorkers is low because each local process loads the model again.
const defaultMaxWorkers = 2

// wavBytesPerSecond is 16 kHz, one channel, two bytes a sample. headerRoom is
// more than the header ffmpeg writes before the samples.
const (
	wavBytesPerSecond = 16000 * 2
	headerRoom        = 4096
)

// Pipeline transcribes a whole file: ffmpeg cuts its audio into chunks, the
// provider transcribes them and [Join] puts them together.
//
// Chunks are cut by time, so a word on a boundary can be split.
type Pipeline struct {
	Engine ffmpeg.Engine
	// Runner runs ffmpeg and ffprobe.
	Runner   Runner
	Provider Provider
	// TempDir holds the working directory; empty means the system's.
	TempDir string
	// ChunkDuration is shortened to what the provider accepts.
	ChunkDuration time.Duration
	MaxDuration   time.Duration
	// Workers is how many chunks are transcribed at once, never more than the
	// CPU quota. Zero means one for every four CPUs, at most two.
	Workers int
	// Progress, when set, is told how many of the file's chunks are done: once
	// with zero when the audio has been split and then after each chunk, one
	// call at a time. An error stops the run and is what it returns.
	Progress func(done, total int) error
}

// Run transcribes the audio of the local file at path. The caller checks the
// file's type from its magic bytes first.
func (p Pipeline) Run(ctx context.Context, path string, o Options) (Result, error) {
	if p.Provider == nil || p.Runner == nil || p.Engine.FFmpeg == "" || p.Engine.FFprobe == "" {
		return Result{}, errors.New("transcribe: the pipeline needs ffmpeg, ffprobe, a runner and a provider")
	}

	chunkDuration, err := p.chunkDuration()
	if err != nil {
		return Result{}, err
	}

	path, err = filepath.Abs(path)
	if err != nil {
		return Result{}, fmt.Errorf("transcribe: resolve the file path: %w", err)
	}

	dir, err := os.MkdirTemp(p.TempDir, "transcribe-*")
	if err != nil {
		return Result{}, fmt.Errorf("transcribe: create the working directory: %w", err)
	}
	// Deferred, so a panic removes it too.
	defer removeDir(ctx, dir)

	chunks, err := p.split(ctx, dir, path, chunkDuration)
	if err != nil {
		return Result{}, err
	}

	if err := p.report(0, len(chunks)); err != nil {
		return Result{}, err
	}

	parts, err := p.transcribe(ctx, chunks, o)
	if err != nil {
		return Result{}, err
	}

	return Join(parts)
}

func (p Pipeline) report(done, total int) error {
	if p.Progress == nil {
		return nil
	}

	return p.Progress(done, total)
}

func (p Pipeline) chunkDuration() (time.Duration, error) {
	d := p.ChunkDuration
	if d <= 0 {
		d = DefaultChunkDuration
	}

	info := p.Provider.Info()
	if info.MaxDuration > 0 {
		d = min(d, info.MaxDuration)
	}

	if info.MaxBytes > 0 {
		d = min(d, time.Duration((info.MaxBytes-headerRoom)/wavBytesPerSecond)*time.Second)
	}

	if d < time.Second {
		return 0, fmt.Errorf("transcribe: %s takes too little audio per request", info.ID)
	}

	return d, nil
}

// split decodes the first audio stream into WAV chunks in dir.
func (p Pipeline) split(ctx context.Context, dir, path string, length time.Duration) ([]Chunk, error) {
	limit := p.MaxDuration
	if limit <= 0 {
		limit = DefaultMaxDuration
	}

	media, err := ffmpeg.ProbeMedia(ctx, p.Engine, p.Runner, dir, path)
	if err != nil {
		return nil, fmt.Errorf("transcribe: probe the file: %w", err)
	}

	if !media.HasAudio() {
		return nil, ErrNoAudio
	}

	if media.Duration > limit {
		return nil, fmt.Errorf("%w: %s, at most %s", ErrTooLong, media.Duration.Round(time.Second), limit)
	}

	seconds := func(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'f', 3, 64) }

	args := append(ffmpeg.Base(),
		"-i", path,
		"-map", "0:a:0", "-vn", "-sn", "-dn", "-map_metadata", "-1",
		// Audio that starts after the video is padded from zero, so the times
		// stay those of the file.
		"-af", "aresample=async=1:first_pts=0",
		"-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le",
	)
	args = append(args, ffmpeg.Threads()...)
	args = append(args,
		// One second past the limit tells a longer file from one at it.
		"-t", seconds(limit+time.Second),
		"-f", "segment", "-segment_format", "wav", "-segment_time", seconds(length),
		"chunk-%05d.wav",
	)

	if _, err := ffmpeg.Run(ctx, p.Engine, p.Runner, dir, args, 0, nil); err != nil {
		return nil, fmt.Errorf("transcribe: extract the audio: %w", err)
	}

	var (
		chunks []Chunk
		offset time.Duration
	)

	for i := 0; ; i++ {
		name := filepath.Join(dir, fmt.Sprintf("chunk-%05d.wav", i))

		size, err := wavSamples(name)
		if errors.Is(err, fs.ErrNotExist) {
			break
		}

		if err != nil {
			return nil, err
		}

		d := time.Duration(size) * time.Second / wavBytesPerSecond
		if d == 0 {
			continue
		}

		chunks = append(chunks, Chunk{Path: name, Offset: offset, Duration: d, MIME: "audio/wav"})
		offset += d
	}

	if offset > limit {
		return nil, fmt.Errorf("%w: more than %s", ErrTooLong, limit)
	}

	if len(chunks) == 0 {
		return nil, ErrNoAudio
	}

	return chunks, nil
}

// wavSamples returns how many bytes of samples a WAV file holds.
func wavSamples(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("transcribe: open a chunk: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return 0, fmt.Errorf("transcribe: open a chunk: %w", err)
	}

	// RIFF, the size and WAVE; then chunks of an id, a size and the content.
	at := int64(12)

	var head [8]byte

	for {
		if _, err := f.ReadAt(head[:], at); err != nil {
			return 0, fmt.Errorf("transcribe: %s holds no samples: %w", filepath.Base(path), err)
		}

		at += int64(len(head))
		size := int64(binary.LittleEndian.Uint32(head[4:]))

		if string(head[:4]) == "data" {
			return min(size, info.Size()-at), nil
		}

		// Contents are padded to an even length.
		at += size + size%2
	}
}

// transcribe runs the provider over the chunks, a bounded number at once. The
// first failure cancels the rest.
func (p Pipeline) transcribe(ctx context.Context, chunks []Chunk, o Options) ([]Part, error) {
	workers := p.Workers
	if workers <= 0 {
		workers = min(cpu.Limit()/whisperThreads, defaultMaxWorkers)
	}

	workers = max(1, min(workers, cpu.Limit()))

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	var (
		wg sync.WaitGroup
		// mu orders the progress calls, so their counts never go backwards.
		mu   sync.Mutex
		done int
	)

	parts := make([]Part, len(chunks))
	slots := make(chan struct{}, workers)

	for i, c := range chunks {
		slots <- struct{}{}

		if ctx.Err() != nil {
			break
		}

		wg.Go(func() {
			defer func() { <-slots }()
			// A panic in a goroutine would end the process before the working
			// directory is removed.
			defer func() {
				if v := recover(); v != nil {
					cancel(fmt.Errorf("%w: %v\n%s", ErrProviderPanic, v, debug.Stack()))
				}
			}()

			result, err := p.Provider.Transcribe(ctx, c, o)
			if err != nil {
				cancel(fmt.Errorf("transcribe: the chunk at %s: %w", c.Offset, err))

				return
			}

			parts[i] = Part{Chunk: c, Result: result}

			mu.Lock()
			defer mu.Unlock()

			done++

			if err := p.report(done, len(chunks)); err != nil {
				cancel(err)
			}
		})
	}

	wg.Wait()

	if err := context.Cause(ctx); err != nil {
		return nil, err
	}

	return parts, nil
}
