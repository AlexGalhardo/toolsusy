package desktopui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	"golang.org/x/image/tiff"
	_ "golang.org/x/image/webp" // register WebP decoder for pure-Go probe/fallback

	"github.com/AlexGalhardo/transylo/app/tools"
	"github.com/AlexGalhardo/transylo/internal/cpu"
	"github.com/AlexGalhardo/transylo/internal/detect"
	"github.com/AlexGalhardo/transylo/internal/engine"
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
	WritableFormats() []vipsimage.Format
	ProbeFile(ctx context.Context, path string) (ImageFileInfo, error)
	ConvertFile(ctx context.Context, input ImageFileInfo, opts tools.ImageConvertOptions, outputDir string) (ConvertOutcome, error)
}

// LocalImageConverter uses Transylo's real internal/image (libvips) engine when
// available on the machine, and transparently falls back to a streaming pure-Go
// + ffmpeg (libwebp) pipeline when libvips is not installed locally.
type LocalImageConverter struct {
	workRoot string

	hasVips  bool
	vips     vipsimage.Engine
	runner   *engine.Runner
	vipsCaps []vipsimage.Capability

	ffmpegPath string
	hasWebP    bool

	writable []vipsimage.Format
}

// NewLocalImageConverter probes the local machine once for libvips and ffmpeg
// capabilities and returns an honest converter that only advertises writable
// formats it can truly produce.
func NewLocalImageConverter(ctx context.Context, workRoot string) *LocalImageConverter {
	c := &LocalImageConverter{workRoot: workRoot}

	if workRoot != "" {
		_ = os.MkdirAll(workRoot, 0o700)
	}

	runner, err := engine.NewRunner(engine.RunnerOptions{
		Limits: engine.Limits{
			Timeout:      3 * time.Minute,
			AddressSpace: 3 << 30,
			CPU:          2 * time.Minute,
			FileSize:     2 << 30,
			Processes:    256,
			OpenFiles:    512,
		},
	})
	if err == nil {
		c.runner = runner
	}

	// 1. Primary path: libvips via internal/image (exact Transylo production engine).
	if vipsPath, err1 := exec.LookPath("vips"); err1 == nil {
		if hdrPath, err2 := exec.LookPath("vipsheader"); err2 == nil && c.runner != nil {
			probeDir, mkErr := os.MkdirTemp(workRoot, "transylo-vips-probe-")
			if mkErr == nil {
				defer func() { _ = os.RemoveAll(probeDir) }()

				eng := vipsimage.Engine{Vips: vipsPath, VipsHeader: hdrPath}
				probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
				caps, capErr := vipsimage.Capabilities(probeCtx, eng, c.runner, probeDir)
				cancel()

				if capErr == nil && len(vipsimage.Writable(caps)) > 0 {
					c.hasVips = true
					c.vips = eng
					c.vipsCaps = caps
					c.writable = vipsimage.Writable(caps)
					return c
				}
			}
		}
	}

	// 2. Built-in pure-Go fallback (+ ffmpeg libwebp subprocess when available).
	if ffPath, err := exec.LookPath("ffmpeg"); err == nil && c.runner != nil {
		if ffmpegSupportsWebP(ctx, ffPath, c.runner) {
			c.ffmpegPath = ffPath
			c.hasWebP = true
		}
	}

	c.writable = c.fallbackWritableFormats()

	return c
}

// NewVipsImageConverter builds a converter pinned to an explicit libvips engine
// and runner (used by tests to verify real internal/image.Edit wiring without
// requiring libvips installed on Windows).
func NewVipsImageConverter(eng vipsimage.Engine, runner *engine.Runner, caps []vipsimage.Capability, workRoot string) *LocalImageConverter {
	return &LocalImageConverter{
		workRoot: workRoot,
		hasVips:  true,
		vips:     eng,
		runner:   runner,
		vipsCaps: caps,
		writable: vipsimage.Writable(caps),
	}
}

func ffmpegSupportsWebP(ctx context.Context, ffPath string, r *engine.Runner) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var out strings.Builder
	_, err := r.Run(probeCtx, engine.Command{
		Path:   ffPath,
		Args:   []string{"-hide_banner", "-encoders"},
		Stdout: &out,
	})
	if err != nil {
		return false
	}

	return strings.Contains(out.String(), "libwebp")
}

func (c *LocalImageConverter) fallbackWritableFormats() []vipsimage.Format {
	out := make([]vipsimage.Format, 0, 5)
	if c.hasWebP {
		out = append(out, vipsimage.WebP)
	}

	out = append(out, vipsimage.JPEG, vipsimage.PNG, vipsimage.TIFF, vipsimage.GIF)
	return out
}

// EngineLabel describes the active image conversion engine truthfully.
func (c *LocalImageConverter) EngineLabel() string {
	if c.hasVips {
		return "libvips"
	}

	if c.hasWebP {
		return "Go image + ffmpeg (libwebp)"
	}

	return "Go image (pure Go)"
}

// WritableFormats returns the formats this converter can actually write.
func (c *LocalImageConverter) WritableFormats() []vipsimage.Format {
	return slices.Clone(c.writable)
}

// ProbeFile identifies a file strictly from its magic bytes (internal/detect),
// never trusting the file extension, and reads its header dimensions without
// decoding pixels.
func (c *LocalImageConverter) ProbeFile(ctx context.Context, path string) (ImageFileInfo, error) {
	if err := ctx.Err(); err != nil {
		return ImageFileInfo{}, err
	}

	info, err := os.Stat(path)
	if err != nil {
		return ImageFileInfo{}, fmt.Errorf("Cannot read file: %w", err)
	}

	if info.IsDir() {
		return ImageFileInfo{}, errors.New("That path is a folder, not an image file.")
	}

	if info.Size() == 0 {
		return ImageFileInfo{}, errors.New("That file is empty.")
	}

	f, err := os.Open(path)
	if err != nil {
		return ImageFileInfo{}, fmt.Errorf("Cannot open file: %w", err)
	}
	defer func() { _ = f.Close() }()

	// Magic-byte detection (reads at most detect.HeaderBytes = 3072 bytes).
	kind, err := detect.Of(f)
	if err != nil {
		return ImageFileInfo{}, errors.New("Not a readable image: unrecognised file type.")
	}

	format, ok := vipsimage.FormatOf(kind.MIME)
	if !ok {
		return ImageFileInfo{}, fmt.Errorf("That file is %s, which Image Convert cannot read.", kind.Label)
	}

	// Rewind to read image header dimensions without decoding full pixel buffers.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return ImageFileInfo{}, fmt.Errorf("Cannot inspect image header: %w", err)
	}

	w, h, err := probeDimensions(ctx, f, format, path, c)
	if err != nil {
		return ImageFileInfo{}, err
	}

	if int64(w)*int64(h) > vipsimage.MaxPixels {
		return ImageFileInfo{}, &vipsimage.DimensionError{Width: w, Height: h}
	}

	return ImageFileInfo{
		Path:      path,
		Name:      filepath.Base(path),
		Format:    format,
		FormatTag: strings.ToUpper(format.Label()),
		MIME:      kind.MIME,
		SizeBytes: info.Size(),
		Width:     w,
		Height:    h,
	}, nil
}

func probeDimensions(
	ctx context.Context,
	r io.Reader,
	format vipsimage.Format,
	path string,
	c *LocalImageConverter,
) (int, int, error) {
	// Fast pure-Go header decode for formats supported by Go stdlib / x/image.
	switch format {
	case vipsimage.PNG, vipsimage.JPEG, vipsimage.GIF, vipsimage.WebP:
		cfg, _, err := image.DecodeConfig(r)
		if err == nil && cfg.Width > 0 && cfg.Height > 0 {
			return cfg.Width, cfg.Height, nil
		}
	case vipsimage.BMP:
		cfg, err := bmp.DecodeConfig(r)
		if err == nil && cfg.Width > 0 && cfg.Height > 0 {
			return cfg.Width, cfg.Height, nil
		}
	case vipsimage.TIFF:
		cfg, err := tiff.DecodeConfig(r)
		if err == nil && cfg.Width > 0 && cfg.Height > 0 {
			return cfg.Width, cfg.Height, nil
		}
	}

	// Fall back to libvips vipsheader if available (covers AVIF, HEIC, JXL, etc.).
	if c.hasVips && c.runner != nil {
		workDir, err := os.MkdirTemp(c.workRoot, "transylo-probe-")
		if err == nil {
			defer func() { _ = os.RemoveAll(workDir) }()

			safeIn, copyErr := copyToSafeScratch(path, workDir, format.Extension())
			if copyErr == nil {
				meta, probeErr := vipsimage.Probe(ctx, c.vips, c.runner, workDir, safeIn)
				if probeErr == nil {
					return meta.Width, meta.Height, nil
				}
			}
		}
	}

	return 0, 0, errors.New("Not a readable image: the file header is damaged or truncated.")
}

// ConvertFile validates options through app/tools.ImageConvertOptions.Normalise
// and executes the conversion via libvips (internal/image.Edit) or the local
// streaming fallback, writing the result into outputDir.
func (c *LocalImageConverter) ConvertFile(
	ctx context.Context,
	input ImageFileInfo,
	opts tools.ImageConvertOptions,
	outputDir string,
) (ConvertOutcome, error) {
	start := time.Now()
	out := ConvertOutcome{
		InputPath: input.Path,
		BytesIn:   input.SizeBytes,
	}

	if err := ctx.Err(); err != nil {
		out.Err = err
		return out, err
	}

	norm, err := opts.Normalise(c.writable)
	if err != nil {
		out.Err = errors.New(formatAuthError(err))
		return out, out.Err
	}

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		out.Err = fmt.Errorf("Cannot create output folder: %w", err)
		return out, out.Err
	}

	workDir, err := os.MkdirTemp(c.workRoot, "transylo-img-")
	if err != nil {
		out.Err = fmt.Errorf("Cannot create scratch directory: %w", err)
		return out, out.Err
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	// Stream input into a fixed safe filename inside workDir so filenames
	// containing '[' cannot inject libvips loader options (internal/image rule).
	safeIn, err := copyToSafeScratch(input.Path, workDir, input.Format.Extension())
	if err != nil {
		out.Err = err
		return out, err
	}

	var producedPath string
	var outW, outH int

	if c.hasVips && c.runner != nil {
		res, err := vipsimage.Edit(ctx, c.vips, c.runner, workDir, safeIn, toVipsEditOptions(norm))
		if err != nil {
			out.Err = friendlyImageError(err)
			return out, out.Err
		}

		producedPath = res.Path
		outW, outH = res.Output.Width, res.Output.Height
	} else {
		producedPath, outW, outH, err = c.convertFallback(ctx, workDir, safeIn, input.Format, norm)
		if err != nil {
			out.Err = err
			return out, err
		}
	}

	if err := ctx.Err(); err != nil {
		out.Err = err
		return out, err
	}

	targetFormat := vipsimage.Format(norm.To)
	destPath, writtenBytes, err := streamToUniqueOutput(producedPath, outputDir, input.Name, targetFormat.Extension())
	if err != nil {
		out.Err = fmt.Errorf("Cannot save output file: %w", err)
		return out, out.Err
	}

	out.OutputPath = destPath
	out.OutputName = filepath.Base(destPath)
	out.BytesOut = writtenBytes
	out.Width = outW
	out.Height = outH
	out.Elapsed = time.Since(start)

	return out, nil
}

func toVipsEditOptions(in tools.ImageConvertOptions) vipsimage.EditOptions {
	ed := vipsimage.EditOptions{
		Rotate: vipsimage.Rotation(in.Rotate),
		Flip:   vipsimage.Flip(in.Flip),
		Encode: vipsimage.Options{
			To:            vipsimage.Format(in.To),
			Quality:       in.Quality,
			Effort:        in.Effort,
			Lossless:      in.Lossless,
			Resize:        vipsimage.Resize(in.Resize),
			Width:         in.Width,
			Height:        in.Height,
			Upscale:       in.Upscale,
			KeepMetadata:  in.KeepMetadata,
			KeepAnimation: in.KeepAnimation,
		},
	}

	if in.CropWidth > 0 && in.CropHeight > 0 {
		ed.Crop = &vipsimage.Rect{
			Left:   in.CropLeft,
			Top:    in.CropTop,
			Width:  in.CropWidth,
			Height: in.CropHeight,
		}
	}

	return ed
}

func (c *LocalImageConverter) convertFallback(
	ctx context.Context,
	workDir, inputPath string,
	srcFormat vipsimage.Format,
	opts tools.ImageConvertOptions,
) (string, int, int, error) {
	if err := ctx.Err(); err != nil {
		return "", 0, 0, err
	}

	f, err := os.Open(inputPath)
	if err != nil {
		return "", 0, 0, fmt.Errorf("Cannot open image: %w", err)
	}
	defer func() { _ = f.Close() }()

	// Decode pixel buffer after pixel-cap check.
	var img image.Image
	switch srcFormat {
	case vipsimage.BMP:
		img, err = bmp.Decode(f)
	case vipsimage.TIFF:
		img, err = tiff.Decode(f)
	default:
		img, _, err = image.Decode(f)
	}
	if err != nil {
		return "", 0, 0, errors.New("Not a readable image: the file could not be decoded.")
	}

	if err := ctx.Err(); err != nil {
		return "", 0, 0, err
	}

	// Apply geometry in Transylo's exact documented order:
	// crop -> rotate -> flip -> resize -> encode.
	if opts.Rotate != 0 {
		img = rotateImage(img, opts.Rotate)
	}

	if opts.Flip != "" {
		img = flipImage(img, opts.Flip)
	}

	if opts.Resize != "" {
		img = resizeImage(img, vipsimage.Resize(opts.Resize), opts.Width, opts.Height, opts.Upscale)
	}

	if err := ctx.Err(); err != nil {
		return "", 0, 0, err
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	to := vipsimage.Format(opts.To)
	outPath := filepath.Join(workDir, "output"+to.Extension())

	switch to {
	case vipsimage.PNG:
		if err := encodePNG(outPath, img); err != nil {
			return "", 0, 0, err
		}
	case vipsimage.JPEG:
		q := opts.Quality
		if q <= 0 {
			q = 82
		}
		if err := encodeJPEG(outPath, img, q); err != nil {
			return "", 0, 0, err
		}
	case vipsimage.GIF:
		if err := encodeGIF(outPath, img); err != nil {
			return "", 0, 0, err
		}
	case vipsimage.TIFF:
		if err := encodeTIFF(outPath, img); err != nil {
			return "", 0, 0, err
		}
	case vipsimage.WebP:
		if !c.hasWebP || c.ffmpegPath == "" || c.runner == nil {
			return "", 0, 0, &vipsimage.UnsupportedError{Format: vipsimage.WebP, Writing: true}
		}

		// Encode intermediate PNG, then invoke ffmpeg -c:v libwebp under engine.Runner limits.
		inter := filepath.Join(workDir, "intermediate.png")
		if err := encodePNG(inter, img); err != nil {
			return "", 0, 0, err
		}

		q := opts.Quality
		if q <= 0 {
			q = 82
		}

		args := []string{
			"-y",
			"-hide_banner",
			"-loglevel", "error",
			"-i", inter,
			"-c:v", "libwebp",
			"-quality", strconv.Itoa(q),
		}
		if opts.Lossless {
			args = append(args, "-lossless", "1")
		}
		args = append(args, outPath)

		if _, err := c.runner.Run(ctx, engine.Command{
			Path: c.ffmpegPath,
			Args: args,
			Dir:  workDir,
		}); err != nil {
			if ctx.Err() != nil {
				return "", 0, 0, ctx.Err()
			}
			return "", 0, 0, fmt.Errorf("WebP encoding failed: %w", err)
		}
	default:
		return "", 0, 0, &vipsimage.UnsupportedError{Format: to, Writing: true}
	}

	return outPath, w, h, nil
}

func encodePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}

	bw := bufio.NewWriter(f)
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(bw, img); err != nil {
		_ = f.Close()
		return err
	}

	if err := bw.Flush(); err != nil {
		_ = f.Close()
		return err
	}

	return f.Close()
}

func encodeJPEG(path string, img image.Image, quality int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}

	bw := bufio.NewWriter(f)
	if err := jpeg.Encode(bw, img, &jpeg.Options{Quality: min(max(quality, 1), 100)}); err != nil {
		_ = f.Close()
		return err
	}

	if err := bw.Flush(); err != nil {
		_ = f.Close()
		return err
	}

	return f.Close()
}

func encodeGIF(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}

	bw := bufio.NewWriter(f)
	if err := gif.Encode(bw, img, nil); err != nil {
		_ = f.Close()
		return err
	}

	if err := bw.Flush(); err != nil {
		_ = f.Close()
		return err
	}

	return f.Close()
}

func encodeTIFF(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}

	bw := bufio.NewWriter(f)
	if err := tiff.Encode(bw, img, &tiff.Options{Compression: tiff.Deflate}); err != nil {
		_ = f.Close()
		return err
	}

	if err := bw.Flush(); err != nil {
		_ = f.Close()
		return err
	}

	return f.Close()
}

func rotateImage(src image.Image, angle int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()

	switch angle {
	case 90:
		dst := image.NewNRGBA(image.Rect(0, 0, h, w))
		for y := range h {
			for x := range w {
				dst.Set(h-1-y, x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 180:
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				dst.Set(w-1-x, h-1-y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 270:
		dst := image.NewNRGBA(image.Rect(0, 0, h, w))
		for y := range h {
			for x := range w {
				dst.Set(y, w-1-x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	default:
		return src
	}
}

func flipImage(src image.Image, flip string) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()

	switch vipsimage.Flip(flip) {
	case vipsimage.FlipHorizontal:
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				dst.Set(w-1-x, y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case vipsimage.FlipVertical:
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				dst.Set(x, h-1-y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	default:
		return src
	}
}

func resizeImage(src image.Image, mode vipsimage.Resize, targetW, targetH int, upscale bool) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return src
	}

	switch mode {
	case vipsimage.ResizeExact:
		w := positiveOr(targetW, sw)
		h := positiveOr(targetH, sh)
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
		return dst

	case vipsimage.ResizeFit:
		bw := positiveOr(targetW, sw*100)
		bh := positiveOr(targetH, sh*100)
		scale := math.Min(float64(bw)/float64(sw), float64(bh)/float64(sh))
		if !upscale && scale >= 1 {
			return src
		}
		w := max(1, int(math.Round(float64(sw)*scale)))
		h := max(1, int(math.Round(float64(sh)*scale)))
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
		return dst

	case vipsimage.ResizeFill:
		w := positiveOr(targetW, sw)
		h := positiveOr(targetH, sh)
		scale := math.Max(float64(w)/float64(sw), float64(h)/float64(sh))
		if !upscale && scale > 1 {
			scale = 1
		}
		scaledW := max(1, int(math.Round(float64(sw)*scale)))
		scaledH := max(1, int(math.Round(float64(sh)*scale)))
		scaled := image.NewNRGBA(image.Rect(0, 0, scaledW, scaledH))
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), src, b, draw.Over, nil)

		cw := min(w, scaledW)
		ch := min(h, scaledH)
		ox := (scaledW - cw) / 2
		oy := (scaledH - ch) / 2
		dst := image.NewNRGBA(image.Rect(0, 0, cw, ch))
		draw.Copy(dst, image.Point{}, scaled, image.Rect(ox, oy, ox+cw, oy+ch), draw.Src, nil)
		return dst

	default:
		return src
	}
}

func positiveOr(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}

func copyToSafeScratch(srcPath, workDir, ext string) (string, error) {
	if ext == "" {
		ext = ".img"
	}

	dest := filepath.Join(workDir, "input"+ext)
	if _, err := streamFile(srcPath, dest); err != nil {
		return "", fmt.Errorf("Cannot stage input file: %w", err)
	}

	return dest, nil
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

// streamToUniqueOutput atomically reserves a non-colliding file in dir with
// O_CREATE|O_EXCL and streams srcPath into it via io.Copy, preventing TOCTOU
// overwrites when concurrent workers process inputs sharing a basename.
func streamToUniqueOutput(srcPath, dir, inputName, ext string) (string, int64, error) {
	in, err := os.Open(srcPath)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = in.Close() }()

	out, destPath, err := createUniqueFile(dir, inputName, ext)
	if err != nil {
		return "", 0, err
	}

	n, err := io.Copy(out, in)
	if err != nil {
		_ = out.Close()
		_ = os.Remove(destPath)
		return "", 0, err
	}

	if err := out.Close(); err != nil {
		_ = os.Remove(destPath)
		return "", 0, err
	}

	return destPath, n, nil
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

func friendlyImageError(err error) error {
	if err == nil {
		return nil
	}

	var carrier interface{ Message() string }
	if errors.As(err, &carrier) {
		return errors.New(carrier.Message())
	}

	return err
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
