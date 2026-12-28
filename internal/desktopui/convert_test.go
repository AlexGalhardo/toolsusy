package desktopui

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AlexGalhardo/transylo/app/tools"
	"github.com/AlexGalhardo/transylo/internal/detect"
	vipsimage "github.com/AlexGalhardo/transylo/internal/image"
)

func writeSeedPNG(t *testing.T, dir, name string, w, h int) string {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 255 / max(w-1, 1)),
				G: uint8(y * 255 / max(h-1, 1)),
				B: uint8((x/8 + y/8) % 256),
				A: 255,
			})
		}
	}

	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create seed PNG: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode seed PNG: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close seed PNG: %v", err)
	}

	return path
}

func TestImageConvertPNGToJPEGAndWebP(t *testing.T) {
	ctx := context.Background()
	workDir := t.TempDir()
	srcDir := t.TempDir()
	outDir := t.TempDir()

	conv := NewLocalImageConverter(ctx, workDir)
	writable := conv.WritableFormats()
	if !slices.Contains(writable, vipsimage.JPEG) || !slices.Contains(writable, vipsimage.PNG) {
		t.Fatalf("expected JPEG and PNG writable, got %v", writable)
	}

	seed := writeSeedPNG(t, srcDir, "harbor-sunrise.png", 320, 200)
	info, err := conv.ProbeFile(ctx, seed)
	if err != nil {
		t.Fatalf("ProbeFile: %v", err)
	}
	if info.Format != vipsimage.PNG || info.Width != 320 || info.Height != 200 {
		t.Fatalf("unexpected probed info: %+v", info)
	}

	// 1. Convert PNG -> JPEG with quality & Fit resize
	res, err := conv.ConvertFile(ctx, info, tools.ImageConvertOptions{
		To:      "jpeg",
		Quality: 85,
		Resize:  "fit",
		Width:   160,
		Height:  160,
	}, outDir)
	if err != nil {
		t.Fatalf("ConvertFile PNG->JPEG: %v", err)
	}
	if res.Width != 160 || res.Height != 100 {
		t.Errorf("resized dimensions = %dx%d, want 160x100", res.Width, res.Height)
	}

	// Verify real magic bytes of output file on disk
	f, err := os.Open(res.OutputPath)
	if err != nil {
		t.Fatalf("open JPEG output: %v", err)
	}
	kind, err := detect.Of(f)
	_ = f.Close()
	if err != nil || kind.MIME != "image/jpeg" {
		t.Fatalf("output magic bytes = %+v, err=%v; want image/jpeg", kind, err)
	}

	// Second conversion to same outputDir does not clobber existing file.
	res2, err := conv.ConvertFile(ctx, info, tools.ImageConvertOptions{To: "jpeg", Quality: 70}, outDir)
	if err != nil {
		t.Fatalf("second ConvertFile: %v", err)
	}
	if res2.OutputPath == res.OutputPath {
		t.Errorf("expected collision-safe filename, both wrote %q", res.OutputPath)
	}

	// 2. Rotate 90° swaps dimensions (320x200 -> 200x320)
	rotRes, err := conv.ConvertFile(ctx, info, tools.ImageConvertOptions{
		To:     "png",
		Rotate: 90,
		Flip:   "horizontal",
	}, outDir)
	if err != nil {
		t.Fatalf("ConvertFile rotate/flip: %v", err)
	}
	if rotRes.Width != 200 || rotRes.Height != 320 {
		t.Errorf("rotated dimensions = %dx%d, want 200x320", rotRes.Width, rotRes.Height)
	}

	// 3. Convert PNG -> WebP when engine supports WebP (libvips or ffmpeg libwebp)
	if slices.Contains(writable, vipsimage.WebP) {
		webpRes, err := conv.ConvertFile(ctx, info, tools.ImageConvertOptions{
			To:      "webp",
			Quality: 80,
		}, outDir)
		if err != nil {
			t.Fatalf("ConvertFile PNG->WebP: %v", err)
		}

		wf, err := os.Open(webpRes.OutputPath)
		if err != nil {
			t.Fatalf("open WebP output: %v", err)
		}
		wKind, err := detect.Of(wf)
		_ = wf.Close()
		if err != nil || wKind.MIME != "image/webp" {
			t.Fatalf("WebP output magic bytes = %+v, err=%v; want image/webp", wKind, err)
		}
	}
}

func TestProbeDetectsMagicBytesOverExtensionAndRejectsCorruptFiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conv := NewLocalImageConverter(ctx, t.TempDir())

	// Write real JPEG bytes into a file named ".png" — magic bytes must win.
	img := image.NewNRGBA(image.Rect(0, 0, 48, 32))
	mislabelled := filepath.Join(dir, "actually-jpeg.png")
	f, err := os.Create(mislabelled)
	if err != nil {
		t.Fatalf("create mislabelled file: %v", err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 80}); err != nil {
		_ = f.Close()
		t.Fatalf("encode jpeg: %v", err)
	}
	_ = f.Close()

	info, err := conv.ProbeFile(ctx, mislabelled)
	if err != nil {
		t.Fatalf("ProbeFile mislabelled JPEG: %v", err)
	}
	if info.Format != vipsimage.JPEG {
		t.Errorf("detected format = %q, want jpeg (magic bytes, not .png extension)", info.Format)
	}

	// Plain text file named ".png" must be refused cleanly.
	fake := filepath.Join(dir, "not-an-image.png")
	if err := os.WriteFile(fake, []byte("hello world, definitely not a png"), 0o600); err != nil {
		t.Fatalf("write fake file: %v", err)
	}
	if _, err := conv.ProbeFile(ctx, fake); err == nil {
		t.Fatal("expected text file to be rejected")
	}

	// Empty file must be refused cleanly.
	empty := filepath.Join(dir, "empty.png")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatalf("write empty file: %v", err)
	}
	if _, err := conv.ProbeFile(ctx, empty); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("expected empty-file error, got %v", err)
	}
}

func TestConvertBatchCancellationAndErrorHandling(t *testing.T) {
	ctx := context.Background()
	srcDir := t.TempDir()
	outDir := t.TempDir()
	conv := NewLocalImageConverter(ctx, t.TempDir())

	p1 := writeSeedPNG(t, srcDir, "one.png", 64, 64)
	p2 := writeSeedPNG(t, srcDir, "two.png", 64, 64)
	info1, err := conv.ProbeFile(ctx, p1)
	if err != nil {
		t.Fatalf("probe p1: %v", err)
	}
	info2, err := conv.ProbeFile(ctx, p2)
	if err != nil {
		t.Fatalf("probe p2: %v", err)
	}

	// Cancelled context stops batch immediately.
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()

	outcomes := ConvertBatch(cancelCtx, conv, []ImageFileInfo{info1, info2}, tools.ImageConvertOptions{
		To: "jpeg",
	}, outDir, 2, nil)

	if len(outcomes) != 2 {
		t.Fatalf("got %d outcomes, want 2", len(outcomes))
	}
	for i, o := range outcomes {
		if !errors.Is(o.Err, context.Canceled) {
			t.Errorf("outcome[%d].Err = %v, want context.Canceled", i, o.Err)
		}
	}

	// Mixed valid + missing file isolates errors per row.
	missing := ImageFileInfo{
		Path:      filepath.Join(srcDir, "gone.png"),
		Name:      "gone.png",
		Format:    vipsimage.PNG,
		FormatTag: "PNG",
		SizeBytes: 123,
	}

	var events int
	mixed := ConvertBatch(ctx, conv, []ImageFileInfo{info1, missing}, tools.ImageConvertOptions{
		To:      "jpeg",
		Quality: 80,
	}, outDir, 2, func(BatchEvent) { events++ })

	if mixed[0].Err != nil {
		t.Errorf("expected valid file to succeed, got %v", mixed[0].Err)
	}
	if mixed[1].Err == nil {
		t.Error("expected missing file to fail")
	}
	if events < 4 {
		t.Errorf("expected start+done events for both files, got %d", events)
	}

	// Verify file exists on disk.
	if st, err := os.Stat(mixed[0].OutputPath); err != nil || st.Size() == 0 {
		t.Errorf("expected non-empty output file %q: %v", mixed[0].OutputPath, err)
	}
	_ = time.Second
}

func TestConvertBatchConcurrentSameBasenameNoOverwrite(t *testing.T) {
	ctx := context.Background()
	outDir := t.TempDir()
	conv := NewLocalImageConverter(ctx, t.TempDir())

	const n = 6
	inputs := make([]ImageFileInfo, 0, n)
	for i := range n {
		subDir := t.TempDir()
		// Same basename "photo.png" across separate folders, distinct sizes.
		p := writeSeedPNG(t, subDir, "photo.png", 64+i*16, 48+i*8)
		info, err := conv.ProbeFile(ctx, p)
		if err != nil {
			t.Fatalf("probe input %d: %v", i, err)
		}
		inputs = append(inputs, info)
	}

	outcomes := ConvertBatch(ctx, conv, inputs, tools.ImageConvertOptions{
		To:      "jpeg",
		Quality: 85,
	}, outDir, n, nil)

	seen := make(map[string]bool, n)
	for i, o := range outcomes {
		if o.Err != nil {
			t.Fatalf("outcome[%d] failed: %v", i, o.Err)
		}
		if seen[o.OutputPath] {
			t.Fatalf("duplicate output path %q — concurrent overwrite occurred", o.OutputPath)
		}
		seen[o.OutputPath] = true

		f, err := os.Open(o.OutputPath)
		if err != nil {
			t.Fatalf("open output[%d] %q: %v", i, o.OutputPath, err)
		}
		kind, detErr := detect.Of(f)
		_ = f.Close()
		if detErr != nil || kind.MIME != "image/jpeg" {
			t.Errorf("output[%d] magic = %+v, err=%v; want image/jpeg", i, kind, detErr)
		}
	}
}
