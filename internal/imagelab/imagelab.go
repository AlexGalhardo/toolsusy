// Package imagelab provides pure-Go raster image editing operations (resize,
// crop, rotate/flip, watermark, meme text, privacy blur/pixelate, photo
// adjustments/filters, upscaling and uniform background removal) with zero
// external subprocess dependencies.
package imagelab

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // decode GIF inputs
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	_ "golang.org/x/image/bmp"  // decode BMP inputs
	_ "golang.org/x/image/tiff" // decode TIFF inputs
	_ "golang.org/x/image/webp" // decode WebP inputs
)

// MaxPixels caps decoded and produced images (40 MP) to stop decompression
// bombs before allocating pixel buffers.
const MaxPixels = 40_000_000

// Sentinel errors returned on invalid input geometry or dimensions.
var (
	ErrTooLarge       = errors.New("imagelab: image exceeds the 40 megapixel limit")
	ErrInvalidCrop    = errors.New("imagelab: crop area is outside the image bounds")
	ErrInvalidOptions = errors.New("imagelab: invalid editing options")
)

// OutputFormat selects the encoded output file format.
type OutputFormat string

// Supported output formats.
const (
	FormatSame OutputFormat = ""
	FormatPNG  OutputFormat = "png"
	FormatJPEG OutputFormat = "jpeg"
)

// DecodeFile checks header dimensions against MaxPixels before decoding the
// full image into an *image.NRGBA buffer and reporting the detected format.
func DecodeFile(path string) (*image.NRGBA, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", fmt.Errorf("imagelab: open input: %w", err)
	}
	defer func() { _ = f.Close() }()

	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		return nil, "", fmt.Errorf("imagelab: read image header: %w", err)
	}

	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, "", fmt.Errorf("%w (%dx%d)", ErrTooLarge, cfg.Width, cfg.Height)
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, "", fmt.Errorf("imagelab: rewind input: %w", err)
	}

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, "", fmt.Errorf("imagelab: decode image: %w", err)
	}

	return toNRGBA(src), format, nil
}

// EncodeFile writes img to path in the requested format (PNG or JPEG). When
// forceAlpha is true, PNG is always used so transparency is preserved.
func EncodeFile(
	path string,
	img image.Image,
	format OutputFormat,
	sourceFormat string,
	quality int,
	forceAlpha bool,
) (string, string, error) {
	target := format
	if forceAlpha {
		target = FormatPNG
	} else if target == FormatSame {
		if strings.EqualFold(sourceFormat, "jpeg") || strings.EqualFold(sourceFormat, "jpg") {
			target = FormatJPEG
		} else {
			target = FormatPNG
		}
	}

	ext := ".png"
	mime := "image/png"
	if target == FormatJPEG {
		ext = ".jpg"
		mime = "image/jpeg"
	}

	outPath := path + ext

	f, err := os.Create(outPath)
	if err != nil {
		return "", "", fmt.Errorf("imagelab: create output: %w", err)
	}

	bw := bufio.NewWriter(f)

	switch target {
	case FormatJPEG:
		q := quality
		if q <= 0 {
			q = 88
		}
		q = min(max(q, 1), 100)
		err = jpeg.Encode(bw, flattenWhite(img), &jpeg.Options{Quality: q})
	default:
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		err = enc.Encode(bw, img)
	}

	flushErr := bw.Flush()
	closeErr := f.Close()
	if err := errors.Join(err, flushErr, closeErr); err != nil {
		_ = os.Remove(outPath)
		return "", "", fmt.Errorf("imagelab: encode output: %w", err)
	}

	return outPath, mime, nil
}

// toNRGBA converts any image.Image to an origin-normalized *image.NRGBA.
func toNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)

	return dst
}

// flattenWhite composites img onto an opaque white background for JPEG export.
func flattenWhite(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)

	return dst
}

func checkOutputPixels(w, h int) error {
	if w <= 0 || h <= 0 || int64(w)*int64(h) > MaxPixels {
		return fmt.Errorf("%w (%dx%d)", ErrTooLarge, w, h)
	}

	return nil
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}

	return uint8(math.Round(v))
}

// parseNamedColor resolves a color name or #RRGGBB hex string.
func parseNamedColor(raw string, fallback color.NRGBA) (color.NRGBA, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "":
		return fallback, nil
	case "white":
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}, nil
	case "black":
		return color.NRGBA{R: 0, G: 0, B: 0, A: 255}, nil
	case "gray", "grey":
		return color.NRGBA{R: 128, G: 128, B: 128, A: 255}, nil
	case "red":
		return color.NRGBA{R: 239, G: 68, B: 68, A: 255}, nil
	case "yellow":
		return color.NRGBA{R: 250, G: 204, B: 21, A: 255}, nil
	case "blue":
		return color.NRGBA{R: 59, G: 130, B: 246, A: 255}, nil
	}

	hex := strings.TrimPrefix(s, "#")
	if len(hex) != 6 {
		return color.NRGBA{}, fmt.Errorf("%w: unknown colour %q", ErrInvalidOptions, raw)
	}

	r, err1 := strconv.ParseUint(hex[0:2], 16, 8)
	g, err2 := strconv.ParseUint(hex[2:4], 16, 8)
	b, err3 := strconv.ParseUint(hex[4:6], 16, 8)
	if err := errors.Join(err1, err2, err3); err != nil {
		return color.NRGBA{}, fmt.Errorf("%w: invalid hex colour %q", ErrInvalidOptions, raw)
	}

	return color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}, nil
}

// AcceptedMIMEs lists every raster image MIME type DecodeFile supports.
func AcceptedMIMEs() []string {
	return []string{
		"image/png",
		"image/jpeg",
		"image/gif",
		"image/bmp",
		"image/tiff",
		"image/webp",
	}
}
