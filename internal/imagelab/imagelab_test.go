package imagelab_test

import (
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/imagelab"
)

func seedImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / max(1, w-1)),
				G: uint8((y * 255) / max(1, h-1)),
				B: 120,
				A: 255,
			})
		}
	}

	return img
}

func TestResizeModesAndPercent(t *testing.T) {
	t.Parallel()

	src := seedImage(200, 100)

	fit, err := imagelab.Resize(src, imagelab.ResizeOptions{Width: 100, Height: 100, Mode: "fit"})
	if err != nil {
		t.Fatalf("fit: %v", err)
	}
	if fit.Bounds().Dx() != 100 || fit.Bounds().Dy() != 50 {
		t.Errorf("fit bounds = %v, want 100x50", fit.Bounds())
	}

	fill, err := imagelab.Resize(src, imagelab.ResizeOptions{Width: 60, Height: 60, Mode: "fill"})
	if err != nil {
		t.Fatalf("fill: %v", err)
	}
	if fill.Bounds().Dx() != 60 || fill.Bounds().Dy() != 60 {
		t.Errorf("fill bounds = %v, want 60x60", fill.Bounds())
	}

	pct, err := imagelab.Resize(src, imagelab.ResizeOptions{Percent: 50})
	if err != nil {
		t.Fatalf("percent: %v", err)
	}
	if pct.Bounds().Dx() != 100 || pct.Bounds().Dy() != 50 {
		t.Errorf("percent bounds = %v, want 100x50", pct.Bounds())
	}
}

func TestCropExplicitAndAspect(t *testing.T) {
	t.Parallel()

	src := seedImage(200, 100)

	sq, err := imagelab.Crop(src, imagelab.CropOptions{Aspect: "1:1", Gravity: "center"})
	if err != nil {
		t.Fatalf("aspect crop: %v", err)
	}
	if sq.Bounds().Dx() != 100 || sq.Bounds().Dy() != 100 {
		t.Errorf("square crop = %v, want 100x100", sq.Bounds())
	}

	if _, err := imagelab.Crop(src, imagelab.CropOptions{Left: 180, Top: 0, Width: 50, Height: 50}); err == nil {
		t.Error("expected out-of-bounds crop to fail")
	}
}

func TestRotateAndFlip(t *testing.T) {
	t.Parallel()

	src := seedImage(120, 60)

	rot, err := imagelab.Rotate(src, imagelab.RotateOptions{Degrees: 90, Flip: "horizontal"})
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if rot.Bounds().Dx() != 60 || rot.Bounds().Dy() != 120 {
		t.Errorf("rotated bounds = %v, want 60x120", rot.Bounds())
	}
}

func TestWatermarkMemeBlurAdjustUpscaleAndRemoveBG(t *testing.T) {
	t.Parallel()

	src := seedImage(160, 120)

	if _, err := imagelab.Watermark(src, imagelab.WatermarkOptions{
		Text: "Toolsusy", Position: "tile", Opacity: 0.5, Scale: 2, Color: "white",
	}); err != nil {
		t.Fatalf("watermark: %v", err)
	}

	if _, err := imagelab.Meme(src, imagelab.MemeOptions{
		TopText: "HELLO", BottomText: "WORLD", Uppercase: true,
	}); err != nil {
		t.Fatalf("meme: %v", err)
	}

	if _, err := imagelab.Blur(src, imagelab.BlurOptions{
		Effect: "pixelate", Strength: 8, Left: 10, Top: 10, Width: 60, Height: 60,
	}); err != nil {
		t.Fatalf("pixelate: %v", err)
	}

	if _, err := imagelab.Blur(src, imagelab.BlurOptions{
		Effect: "blur", Strength: 6,
	}); err != nil {
		t.Fatalf("blur: %v", err)
	}

	adj, err := imagelab.Adjust(src, imagelab.AdjustOptions{
		Filter: "sepia", Brightness: 10, Contrast: 15, Sharpen: 30, BorderPx: 8, BorderColor: "white",
	})
	if err != nil {
		t.Fatalf("adjust: %v", err)
	}
	if adj.Bounds().Dx() != 176 || adj.Bounds().Dy() != 136 {
		t.Errorf("adjusted framed bounds = %v, want 176x136", adj.Bounds())
	}

	up, err := imagelab.Upscale(src, imagelab.UpscaleOptions{Scale: 2, Sharpen: 35})
	if err != nil {
		t.Fatalf("upscale: %v", err)
	}
	if up.Bounds().Dx() != 320 || up.Bounds().Dy() != 240 {
		t.Errorf("upscaled bounds = %v, want 320x240", up.Bounds())
	}

	// White background with red square in centre -> edge removal clears corners, keeps centre opaque.
	bg := image.NewNRGBA(image.Rect(0, 0, 80, 80))
	for y := range 80 {
		for x := range 80 {
			if x >= 25 && x < 55 && y >= 25 && y < 55 {
				bg.SetNRGBA(x, y, color.NRGBA{R: 220, G: 20, B: 20, A: 255})
			} else {
				bg.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	cut, err := imagelab.RemoveBG(bg, imagelab.RemoveBGOptions{Tolerance: 20, Mode: "edges", Color: "auto", Feather: 2})
	if err != nil {
		t.Fatalf("remove-bg: %v", err)
	}
	if cut.NRGBAAt(0, 0).A != 0 {
		t.Errorf("corner alpha = %d, want 0", cut.NRGBAAt(0, 0).A)
	}
	if cut.NRGBAAt(40, 40).A != 255 {
		t.Errorf("subject alpha = %d, want 255", cut.NRGBAAt(40, 40).A)
	}

	// Round-trip encode/decode test.
	dir := t.TempDir()
	outPath, mime, err := imagelab.EncodeFile(filepath.Join(dir, "out"), cut, imagelab.FormatPNG, "png", 0, true)
	if err != nil || mime != "image/png" {
		t.Fatalf("EncodeFile = (%q, %q, %v)", outPath, mime, err)
	}
	dec, fmtName, err := imagelab.DecodeFile(outPath)
	if err != nil || fmtName != "png" || dec.Bounds().Dx() != 80 {
		t.Fatalf("DecodeFile = (%v, %q, %v)", dec, fmtName, err)
	}
}
