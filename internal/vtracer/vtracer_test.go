package vtracer_test

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/engine"
	"github.com/AlexGalhardo/toolsusy/internal/vtracer"
)

func TestOptionsArgsValidation(t *testing.T) {
	t.Parallel()

	args, err := (vtracer.Options{
		Preset:         "poster",
		Mode:           "spline",
		Hierarchical:   "stacked",
		FilterSpeckle:  4,
		ColorPrecision: 6,
		GradientStep:   16,
		MaxColors:      32,
	}).Args("in.png", "out.svg")
	if err != nil {
		t.Fatalf("Args: %v", err)
	}

	want := []string{
		"--input", "in.png",
		"--output", "out.svg",
		"--preset", "poster",
		"--mode", "spline",
		"--hierarchical", "stacked",
		"--filter-speckle", "4",
		"--color-precision", "6",
		"--gradient-step", "16",
		"--max-colors", "32",
	}
	if !slices.Equal(args, want) {
		t.Fatalf("Args = %v, want %v", args, want)
	}

	for name, bad := range map[string]vtracer.Options{
		"preset":          {Preset: "unknown"},
		"mode":            {Mode: "cubic"},
		"hierarchical":    {Hierarchical: "flat"},
		"filter_speckle":  {FilterSpeckle: 200},
		"color_precision": {ColorPrecision: 9},
		"gradient_step":   {GradientStep: 300},
		"max_colors":      {MaxColors: 500},
	} {
		if _, err := bad.Args("in.png", "out.svg"); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}

func TestTraceWithRealBinaryIfPresent(t *testing.T) {
	t.Parallel()

	bin := os.Getenv("VTRACER_PATH")
	if bin == "" {
		var err error
		bin, err = exec.LookPath("vtracer")
		if err != nil {
			if os.Getenv("REQUIRE_ENGINES") != "" {
				t.Fatal("REQUIRE_ENGINES is set but vtracer is not installed")
			}

			t.Skip("vtracer not installed")
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "sample.png")
	outPath := filepath.Join(dir, "sample.svg")

	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			c := color.RGBA{R: 36, G: 80, B: 196, A: 255}
			if x > 15 {
				c = color.RGBA{R: 134, G: 171, B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}

	f, err := os.Create(inPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	runner, err := engine.NewRunner(engine.RunnerOptions{
		Limits: engine.Limits{Timeout: vtracer.TraceTimeout},
	})
	if err != nil {
		t.Fatal(err)
	}

	size, err := (vtracer.Engine{Binary: bin, Runner: runner}).Trace(
		t.Context(),
		dir,
		inPath,
		outPath,
		vtracer.Options{Preset: "poster"},
	)
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}

	if size == 0 {
		t.Fatal("expected non-empty SVG output")
	}
}
