package imagelab

import (
	"fmt"
	"image"
	"math"
	"strings"

	xdraw "golang.org/x/image/draw"
)

// ResizeOptions configures Resize.
type ResizeOptions struct {
	Width   int
	Height  int
	Percent int
	Mode    string // "fit" (default), "fill", "exact"
	Upscale bool
}

// Resize scales src by explicit pixels or percentage using Catmull-Rom
// interpolation.
func Resize(src *image.NRGBA, opts ResizeOptions) (*image.NRGBA, error) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()

	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = "fit"
	}

	tw, th := opts.Width, opts.Height
	if opts.Percent > 0 {
		if opts.Percent > 400 {
			return nil, fmt.Errorf("%w: percent must be between 1 and 400", ErrInvalidOptions)
		}
		tw = max(1, int(math.Round(float64(sw)*float64(opts.Percent)/100.0)))
		th = max(1, int(math.Round(float64(sh)*float64(opts.Percent)/100.0)))
		opts.Upscale = true
	}

	if tw <= 0 && th <= 0 {
		return nil, fmt.Errorf("%w: set width, height or percent", ErrInvalidOptions)
	}

	var dstW, dstH int
	var cropRect image.Rectangle

	switch mode {
	case "exact":
		if tw <= 0 {
			tw = sw
		}
		if th <= 0 {
			th = sh
		}
		dstW, dstH = tw, th
		cropRect = sb
	case "fill":
		if tw <= 0 || th <= 0 {
			return nil, fmt.Errorf("%w: fill mode requires both width and height", ErrInvalidOptions)
		}
		dstW, dstH = tw, th
		srcRatio := float64(sw) / float64(sh)
		dstRatio := float64(dstW) / float64(dstH)
		if srcRatio > dstRatio {
			cw := max(1, int(math.Round(float64(sh)*dstRatio)))
			left := (sw - cw) / 2
			cropRect = image.Rect(left, 0, left+cw, sh)
		} else {
			ch := max(1, int(math.Round(float64(sw)/dstRatio)))
			top := (sh - ch) / 2
			cropRect = image.Rect(0, top, sw, top+ch)
		}
	case "fit":
		var scale float64
		switch {
		case tw > 0 && th > 0:
			scale = min(float64(tw)/float64(sw), float64(th)/float64(sh))
		case tw > 0:
			scale = float64(tw) / float64(sw)
		default:
			scale = float64(th) / float64(sh)
		}
		if !opts.Upscale && scale > 1.0 {
			scale = 1.0
		}
		dstW = max(1, int(math.Round(float64(sw)*scale)))
		dstH = max(1, int(math.Round(float64(sh)*scale)))
		cropRect = sb
	default:
		return nil, fmt.Errorf("%w: unknown resize mode %q", ErrInvalidOptions, opts.Mode)
	}

	if err := checkOutputPixels(dstW, dstH); err != nil {
		return nil, err
	}

	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, cropRect, xdraw.Over, nil)

	return dst, nil
}

// CropOptions configures Crop. Either explicit pixel bounds or an aspect ratio
// preset (such as "1:1", "16:9", "4:3") may be supplied.
type CropOptions struct {
	Left    int
	Top     int
	Width   int
	Height  int
	Aspect  string // "1:1", "16:9", "9:16", "4:3", "3:2", "4:5", "21:9"
	Gravity string // "center" (default), "top", "bottom", "left", "right"
}

// Crop extracts a rectangular sub-image from src.
func Crop(src *image.NRGBA, opts CropOptions) (*image.NRGBA, error) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()

	left, top, width, height := opts.Left, opts.Top, opts.Width, opts.Height

	if aspect := strings.TrimSpace(opts.Aspect); aspect != "" {
		rw, rh, ok := parseAspect(aspect)
		if !ok {
			return nil, fmt.Errorf("%w: unknown aspect ratio %q", ErrInvalidOptions, aspect)
		}

		targetRatio := float64(rw) / float64(rh)
		srcRatio := float64(sw) / float64(sh)
		if srcRatio > targetRatio {
			height = sh
			width = max(1, int(math.Round(float64(sh)*targetRatio)))
		} else {
			width = sw
			height = max(1, int(math.Round(float64(sw)/targetRatio)))
		}

		switch strings.ToLower(strings.TrimSpace(opts.Gravity)) {
		case "top":
			left, top = (sw-width)/2, 0
		case "bottom":
			left, top = (sw-width)/2, sh-height
		case "left":
			left, top = 0, (sh-height)/2
		case "right":
			left, top = sw-width, (sh-height)/2
		default:
			left, top = (sw-width)/2, (sh-height)/2
		}
	}

	if width <= 0 || height <= 0 || left < 0 || top < 0 || left+width > sw || top+height > sh {
		return nil, fmt.Errorf("%w: %dx%d at %d,%d does not fit in %dx%d",
			ErrInvalidCrop, width, height, left, top, sw, sh)
	}

	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		srcOff := src.PixOffset(left, top+y)
		dstOff := dst.PixOffset(0, y)
		copy(dst.Pix[dstOff:dstOff+width*4], src.Pix[srcOff:srcOff+width*4])
	}

	return dst, nil
}

func parseAspect(s string) (int, int, bool) {
	switch s {
	case "1:1":
		return 1, 1, true
	case "16:9":
		return 16, 9, true
	case "9:16":
		return 9, 16, true
	case "4:3":
		return 4, 3, true
	case "3:2":
		return 3, 2, true
	case "4:5":
		return 4, 5, true
	case "21:9":
		return 21, 9, true
	default:
		return 0, 0, false
	}
}

// RotateOptions configures Rotate.
type RotateOptions struct {
	Degrees int    // 0, 90, 180, 270
	Flip    string // "", "horizontal", "vertical", "both"
}

// Rotate applies a lossless quarter-turn clockwise rotation followed by an
// optional horizontal/vertical mirror.
func Rotate(src *image.NRGBA, opts RotateOptions) (*image.NRGBA, error) {
	deg := ((opts.Degrees % 360) + 360) % 360
	if deg != 0 && deg != 90 && deg != 180 && deg != 270 {
		return nil, fmt.Errorf("%w: degrees must be 0, 90, 180 or 270", ErrInvalidOptions)
	}

	flip := strings.ToLower(strings.TrimSpace(opts.Flip))
	if flip != "" && flip != "horizontal" && flip != "vertical" && flip != "both" {
		return nil, fmt.Errorf("%w: unknown flip %q", ErrInvalidOptions, opts.Flip)
	}

	cur := src
	sw, sh := cur.Bounds().Dx(), cur.Bounds().Dy()

	switch deg {
	case 90:
		dst := image.NewNRGBA(image.Rect(0, 0, sh, sw))
		for y := range sh {
			for x := range sw {
				copyPixel(dst, sh-1-y, x, cur, x, y)
			}
		}
		cur = dst
	case 180:
		dst := image.NewNRGBA(image.Rect(0, 0, sw, sh))
		for y := range sh {
			for x := range sw {
				copyPixel(dst, sw-1-x, sh-1-y, cur, x, y)
			}
		}
		cur = dst
	case 270:
		dst := image.NewNRGBA(image.Rect(0, 0, sh, sw))
		for y := range sh {
			for x := range sw {
				copyPixel(dst, y, sw-1-x, cur, x, y)
			}
		}
		cur = dst
	}

	if flip == "" {
		return cur, nil
	}

	fw, fh := cur.Bounds().Dx(), cur.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, fw, fh))
	horiz := flip == "horizontal" || flip == "both"
	vert := flip == "vertical" || flip == "both"

	for y := range fh {
		dy := y
		if vert {
			dy = fh - 1 - y
		}
		for x := range fw {
			dx := x
			if horiz {
				dx = fw - 1 - x
			}
			copyPixel(dst, dx, dy, cur, x, y)
		}
	}

	return dst, nil
}

func copyPixel(dst *image.NRGBA, dx, dy int, src *image.NRGBA, sx, sy int) {
	do := dst.PixOffset(dx, dy)
	so := src.PixOffset(sx, sy)
	dst.Pix[do] = src.Pix[so]
	dst.Pix[do+1] = src.Pix[so+1]
	dst.Pix[do+2] = src.Pix[so+2]
	dst.Pix[do+3] = src.Pix[so+3]
}

// UpscaleOptions configures Upscale.
type UpscaleOptions struct {
	Scale   int // 2, 3 or 4
	Sharpen int // 0..100, default 35
}

// Upscale enlarges src by 2x, 3x or 4x using Catmull-Rom interpolation followed
// by gentle edge sharpening.
func Upscale(src *image.NRGBA, opts UpscaleOptions) (*image.NRGBA, error) {
	scale := opts.Scale
	if scale == 0 {
		scale = 2
	}
	if scale < 2 || scale > 4 {
		return nil, fmt.Errorf("%w: scale must be 2, 3 or 4", ErrInvalidOptions)
	}

	sb := src.Bounds()
	dstW, dstH := sb.Dx()*scale, sb.Dy()*scale
	if err := checkOutputPixels(dstW, dstH); err != nil {
		return nil, err
	}

	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, sb, xdraw.Over, nil)

	sharpen := min(max(opts.Sharpen, 0), 100)
	if sharpen > 0 {
		dst = applySharpen(dst, float64(sharpen)/100.0)
	}

	return dst, nil
}
