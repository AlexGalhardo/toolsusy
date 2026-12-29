package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/AlexGalhardo/vukem/z"

	"github.com/AlexGalhardo/toolsusy/app/abilities"
	"github.com/AlexGalhardo/toolsusy/internal/engine"
	"github.com/AlexGalhardo/toolsusy/internal/files"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
	"github.com/AlexGalhardo/toolsusy/internal/vtracer"
)

// NameImageVectorize is the colour image vectorization tool's name.
const NameImageVectorize = "image-vectorize"

const engineVTracer = "vtracer"

// ImageToSVGOptions is the validated input of an image-to-svg conversion.
type ImageToSVGOptions struct {
	// Preset selects a vtracer preset: poster, photo, bw.
	Preset string `json:"preset" validate:"trim,max=16" doc:"Starting preset: poster, photo or bw. Empty uses vtracer's defaults."`
	// Mode selects the curve-fitting mode: spline, polygon, pixel, lineart.
	Mode string `json:"mode" validate:"trim,max=16" doc:"Curve-fitting mode: spline, polygon, pixel or lineart."`
	// Hierarchical selects region stacking: stacked or cutout.
	Hierarchical string `json:"hierarchical" validate:"trim,max=16" doc:"Layer hierarchy: stacked (default) or cutout."`
	// FilterSpeckle discards patches smaller than X pixels (0..128).
	FilterSpeckle int `json:"filter_speckle" validate:"min=0,max=128" doc:"Discard patches smaller than this size in pixels (0 to 128)."`
	// ColorPrecision sets significant bits per RGB channel (0 = default, 1..8).
	ColorPrecision int `json:"color_precision" validate:"min=0,max=8" doc:"Significant bits per RGB channel (1 to 8). Zero uses the default."`
	// GradientStep sets colour difference between gradient layers (0..255).
	GradientStep int `json:"gradient_step" validate:"min=0,max=255" doc:"Colour difference between gradient layers (0 to 255)."`
	// MaxColors caps the palette size (0 = automatic, 2..256).
	MaxColors int `json:"max_colors" validate:"min=0,max=256" doc:"Auto-quantize to at most N colours (0 for automatic, up to 256)."`
}

// Normalise validates and normalises ImageToSVGOptions.
func (in ImageToSVGOptions) Normalise() (ImageToSVGOptions, error) {
	in.Preset = strings.ToLower(strings.TrimSpace(in.Preset))
	if in.Preset != "" && !slices.Contains(vtracer.Presets(), in.Preset) {
		return ImageToSVGOptions{}, z.FieldError("options.preset",
			"Unknown preset. Use one of: "+strings.Join(vtracer.Presets(), ", ")+".")
	}

	in.Mode = strings.ToLower(strings.TrimSpace(in.Mode))
	if in.Mode != "" && !slices.Contains(vtracer.Modes(), in.Mode) {
		return ImageToSVGOptions{}, z.FieldError("options.mode",
			"Unknown mode. Use one of: "+strings.Join(vtracer.Modes(), ", ")+".")
	}

	in.Hierarchical = strings.ToLower(strings.TrimSpace(in.Hierarchical))
	if in.Hierarchical != "" && !slices.Contains(vtracer.Hierarchicals(), in.Hierarchical) {
		return ImageToSVGOptions{}, z.FieldError("options.hierarchical",
			"Unknown hierarchy mode. Use one of: "+strings.Join(vtracer.Hierarchicals(), ", ")+".")
	}

	if in.FilterSpeckle < 0 || in.FilterSpeckle > 128 {
		return ImageToSVGOptions{}, z.FieldError("options.filter_speckle", "Filter speckle must be between 0 and 128.")
	}

	if in.ColorPrecision < 0 || in.ColorPrecision > 8 {
		return ImageToSVGOptions{}, z.FieldError("options.color_precision", "Colour precision must be between 0 and 8.")
	}

	if in.GradientStep < 0 || in.GradientStep > 255 {
		return ImageToSVGOptions{}, z.FieldError("options.gradient_step", "Gradient step must be between 0 and 255.")
	}

	if in.MaxColors < 0 || in.MaxColors > 256 {
		return ImageToSVGOptions{}, z.FieldError("options.max_colors", "Maximum colours must be between 0 and 256.")
	}

	return in, nil
}

func vtracerTools(f *files.Store, e Engines) []jobs.Tool {
	if !e.available(engineVTracer) || e.Runner == nil {
		return nil
	}

	return []jobs.Tool{NewImageToSVG(f, vtracer.Engine{
		Binary: e.path(engineVTracer),
		Runner: e.Runner,
	})}
}

// ImageToSVG vectorizes colour raster images into SVG using vtracer.
type ImageToSVG struct {
	files  *files.Store
	engine vtracer.Engine
}

// NewImageToSVG returns the tool.
func NewImageToSVG(f *files.Store, eng vtracer.Engine) *ImageToSVG {
	return &ImageToSVG{files: f, engine: eng}
}

// Name implements jobs.Tool.
func (*ImageToSVG) Name() string { return NameImageVectorize }

// Ability implements jobs.Tool.
func (*ImageToSVG) Ability() string { return abilities.ImageConvert }

// Timeout implements jobs.Tool.
func (*ImageToSVG) Timeout() time.Duration { return vtracer.TraceTimeout + 30*time.Second }

// Accepted implements jobs.Accepter.
func (*ImageToSVG) Accepted() []string { return vtracer.AcceptedMIMEs() }

// ValidateOptions implements jobs.OptionsValidator.
func (*ImageToSVG) ValidateOptions(raw json.RawMessage) (json.RawMessage, error) {
	var in ImageToSVGOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, z.FieldError("options", "The options are not a JSON object.")
		}
	}

	norm, err := in.Normalise()
	if err != nil {
		return nil, err
	}

	out, err := json.Marshal(norm)
	if err != nil {
		return nil, fmt.Errorf("tools: encode image-to-svg options: %w", err)
	}

	return out, nil
}

// Run implements jobs.Tool.
func (t *ImageToSVG) Run(ctx context.Context, w jobs.Work) (jobs.Outcome, error) {
	var opts ImageToSVGOptions
	if len(w.Options) > 0 {
		if err := json.Unmarshal(w.Options, &opts); err != nil {
			return jobs.Outcome{}, jobs.Refuse(jobs.UnsupportedInput, err, "Invalid options.", err.Error())
		}
	}

	opts, err := opts.Normalise()
	if err != nil {
		return jobs.Outcome{}, jobs.Refuse(jobs.UnsupportedInput, err, "Invalid options.", err.Error())
	}

	input, err := inputFile(ctx, t.files, w, "the vectorizer", t.Accepted())
	if err != nil {
		return jobs.Outcome{}, err
	}

	if err := w.Report(jobs.Step{Percent: 10, Phase: "reading"}); err != nil {
		return jobs.Outcome{}, err
	}

	local, err := localInput(ctx, t.files, w, input)
	if err != nil {
		return jobs.Outcome{}, err
	}

	if err := w.Report(jobs.Step{Percent: 30, Phase: "tracing"}); err != nil {
		return jobs.Outcome{}, err
	}

	outPath := filepath.Join(w.Dir, "output.svg")
	started := time.Now()

	_, err = t.engine.Trace(ctx, w.Dir, local, outPath, vtracer.Options{
		Preset:         opts.Preset,
		Mode:           opts.Mode,
		Hierarchical:   opts.Hierarchical,
		FilterSpeckle:  opts.FilterSpeckle,
		ColorPrecision: opts.ColorPrecision,
		GradientStep:   opts.GradientStep,
		MaxColors:      opts.MaxColors,
	})
	if err != nil {
		switch {
		case errors.Is(err, engine.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
			return jobs.Outcome{}, jobs.Refuse(jobs.Timeout, err,
				"Vectorizing that image took too long. Try a smaller image or fewer colours.", err.Error())
		case errors.Is(err, vtracer.ErrNoOutput), errors.Is(err, vtracer.ErrInvalidOutput):
			return jobs.Outcome{}, jobs.Refuse(jobs.EngineFailure, err,
				"The vectorizer could not trace that image into SVG.", err.Error())
		}

		if _, ok := errors.AsType[*engine.ExitError](err); ok {
			return jobs.Outcome{}, jobs.Refuse(jobs.EngineFailure, err,
				"The vectorizer could not trace that image.", err.Error())
		}

		return jobs.Outcome{}, jobs.Fail(jobs.Internal, err, "vectorize image")
	}

	if err := w.Report(jobs.Step{Percent: 90, Phase: "storing"}); err != nil {
		return jobs.Outcome{}, err
	}

	stored, err := storeResult(ctx, t.files, w, input, outPath, "image/svg+xml")
	if err != nil {
		return jobs.Outcome{}, err
	}

	return jobs.Outcome{
		BytesOut: stored.BytesOut,
		CPUMs:    max(time.Since(started).Milliseconds(), 1),
	}, nil
}
