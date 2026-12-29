// Package vtracer drives the vtracer CLI (https://github.com/visioncortex/vtracer)
// as a sandboxed subprocess to trace colour raster images into SVG paths.
package vtracer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
)

// Errors returned by the vtracer subprocess wrapper.
var (
	ErrNoOutput      = errors.New("vtracer: no SVG output was written")
	ErrInvalidOutput = errors.New("vtracer: output is not a valid SVG document")
)

// Runner executes the vtracer subprocess under resource limits.
type Runner interface {
	Run(ctx context.Context, cmd engine.Command) (engine.Result, error)
}

// Presets returns the built-in vtracer presets.
func Presets() []string { return []string{"poster", "photo", "bw"} }

// Modes returns the curve-fitting modes vtracer accepts.
func Modes() []string { return []string{"spline", "polygon", "pixel", "lineart"} }

// Hierarchicals returns the hierarchical clustering modes vtracer accepts.
func Hierarchicals() []string { return []string{"stacked", "cutout"} }

// AcceptedMIMEs returns the raster image formats vtracer decodes.
func AcceptedMIMEs() []string {
	return []string{
		"image/png",
		"image/jpeg",
		"image/webp",
		"image/gif",
		"image/bmp",
		"image/tiff",
	}
}

// Options tunes a single vtracer run. Zero values leave the flag unset so
// vtracer uses its own defaults (or the chosen preset's defaults).
type Options struct {
	Preset         string
	Mode           string
	Hierarchical   string
	FilterSpeckle  int
	ColorPrecision int
	GradientStep   int
	MaxColors      int
}

// Args returns the validated CLI arguments for vtracer.
func (o Options) Args(inPath, outPath string) ([]string, error) {
	args := []string{"--input", inPath, "--output", outPath}

	if o.Preset != "" {
		if !slices.Contains(Presets(), o.Preset) {
			return nil, fmt.Errorf("vtracer: unknown preset %q", o.Preset)
		}
		args = append(args, "--preset", o.Preset)
	}

	if o.Mode != "" {
		if !slices.Contains(Modes(), o.Mode) {
			return nil, fmt.Errorf("vtracer: unknown mode %q", o.Mode)
		}
		args = append(args, "--mode", o.Mode)
	}

	if o.Hierarchical != "" {
		if !slices.Contains(Hierarchicals(), o.Hierarchical) {
			return nil, fmt.Errorf("vtracer: unknown hierarchical mode %q", o.Hierarchical)
		}
		args = append(args, "--hierarchical", o.Hierarchical)
	}

	if o.FilterSpeckle > 0 {
		if o.FilterSpeckle > 128 {
			return nil, fmt.Errorf("vtracer: filter_speckle %d out of range", o.FilterSpeckle)
		}
		args = append(args, "--filter-speckle", strconv.Itoa(o.FilterSpeckle))
	}

	if o.ColorPrecision > 0 {
		if o.ColorPrecision > 8 {
			return nil, fmt.Errorf("vtracer: color_precision %d out of range", o.ColorPrecision)
		}
		args = append(args, "--color-precision", strconv.Itoa(o.ColorPrecision))
	}

	if o.GradientStep > 0 {
		if o.GradientStep > 255 {
			return nil, fmt.Errorf("vtracer: gradient_step %d out of range", o.GradientStep)
		}
		args = append(args, "--gradient-step", strconv.Itoa(o.GradientStep))
	}

	if o.MaxColors > 0 {
		if o.MaxColors > 256 {
			return nil, fmt.Errorf("vtracer: max_colors %d out of range", o.MaxColors)
		}
		args = append(args, "--max-colors", strconv.Itoa(o.MaxColors))
	}

	return args, nil
}

// Engine runs the pinned vtracer binary via a sandboxed Runner.
type Engine struct {
	Binary string
	Runner Runner
}

// TraceTimeout bounds a single vectorization run.
const TraceTimeout = 3 * time.Minute

// Trace converts the raster image at inPath into an SVG at outPath inside workDir.
func (e Engine) Trace(ctx context.Context, workDir, inPath, outPath string, opts Options) (int64, error) {
	if e.Binary == "" || !filepath.IsAbs(e.Binary) {
		return 0, errors.New("vtracer: binary must be an absolute path")
	}

	if e.Runner == nil {
		return 0, errors.New("vtracer: runner is required")
	}

	args, err := opts.Args(inPath, outPath)
	if err != nil {
		return 0, err
	}

	runCtx, cancel := context.WithTimeout(ctx, TraceTimeout)
	defer cancel()

	_, err = e.Runner.Run(runCtx, engine.Command{
		Path: e.Binary,
		Args: args,
		Dir:  workDir,
	})
	if err != nil {
		return 0, err
	}

	info, err := os.Stat(outPath)
	if err != nil || info.Size() == 0 {
		return 0, ErrNoOutput
	}

	head, err := readHead(outPath, 256)
	if err != nil {
		return 0, err
	}

	trimmed := strings.ToLower(string(bytes.TrimSpace(head)))
	if !strings.HasPrefix(trimmed, "<svg") && !strings.HasPrefix(trimmed, "<?xml") {
		return 0, ErrInvalidOutput
	}

	return info.Size(), nil
}

func readHead(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	buf := make([]byte, n)
	k, err := f.Read(buf)
	if k == 0 && err != nil {
		return nil, err
	}

	return buf[:k], nil
}
