package imagelab

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// WatermarkOptions configures Watermark.
type WatermarkOptions struct {
	Text     string
	Position string  // "bottom-right" (default), "bottom-left", "top-right", "top-left", "center", "tile"
	Opacity  float64 // 0.05..1.0 (default 0.45)
	Scale    int     // 1..8 (default 3)
	Color    string  // "white" (default), "black", "red", "yellow", "blue", or #RRGGBB
}

// Watermark stamps a semi-transparent text watermark onto src.
func Watermark(src *image.NRGBA, opts WatermarkOptions) (*image.NRGBA, error) {
	text := strings.TrimSpace(opts.Text)
	if text == "" {
		return nil, fmt.Errorf("%w: watermark text is required", ErrInvalidOptions)
	}

	opacity := opts.Opacity
	if opacity <= 0 {
		opacity = 0.45
	}
	opacity = min(max(opacity, 0.05), 1.0)

	scale := opts.Scale
	if scale <= 0 {
		scale = max(2, min(6, src.Bounds().Dx()/260))
	}
	scale = min(max(scale, 1), 8)

	col, err := parseNamedColor(opts.Color, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	if err != nil {
		return nil, err
	}
	col.A = clampByte(opacity * 255)
	shadow := color.NRGBA{R: 0, G: 0, B: 0, A: clampByte(opacity * 160)}

	stamp := renderScaledText(text, scale, col, shadow, false)
	sw, sh := stamp.Bounds().Dx(), stamp.Bounds().Dy()

	dst := toNRGBA(src)
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	pad := max(12, min(w, h)/28)

	pos := strings.ToLower(strings.TrimSpace(opts.Position))
	if pos == "" {
		pos = "bottom-right"
	}

	switch pos {
	case "top-left":
		draw.Draw(dst, image.Rect(pad, pad, pad+sw, pad+sh), stamp, image.Point{}, draw.Over)
	case "top-right":
		x := max(pad, w-sw-pad)
		draw.Draw(dst, image.Rect(x, pad, x+sw, pad+sh), stamp, image.Point{}, draw.Over)
	case "bottom-left":
		y := max(pad, h-sh-pad)
		draw.Draw(dst, image.Rect(pad, y, pad+sw, y+sh), stamp, image.Point{}, draw.Over)
	case "bottom-right":
		x := max(pad, w-sw-pad)
		y := max(pad, h-sh-pad)
		draw.Draw(dst, image.Rect(x, y, x+sw, y+sh), stamp, image.Point{}, draw.Over)
	case "center":
		x := (w - sw) / 2
		y := (h - sh) / 2
		draw.Draw(dst, image.Rect(x, y, x+sw, y+sh), stamp, image.Point{}, draw.Over)
	case "tile":
		stepX := sw + max(48, sw/2)
		stepY := sh + max(48, sh*2)
		for row, y := 0, pad; y < h; row, y = row+1, y+stepY {
			offsetX := 0
			if row%2 == 1 {
				offsetX = stepX / 2
			}
			for x := pad + offsetX - stepX; x < w; x += stepX {
				draw.Draw(dst, image.Rect(x, y, x+sw, y+sh), stamp, image.Point{}, draw.Over)
			}
		}
	default:
		return nil, fmt.Errorf("%w: unknown watermark position %q", ErrInvalidOptions, opts.Position)
	}

	return dst, nil
}

// MemeOptions configures Meme.
type MemeOptions struct {
	TopText    string
	BottomText string
	Scale      int // 1..8 (0 = auto)
	Uppercase  bool
}

// Meme adds classic white-with-black-outline captions at the top and/or bottom
// of src.
func Meme(src *image.NRGBA, opts MemeOptions) (*image.NRGBA, error) {
	top := strings.TrimSpace(opts.TopText)
	bottom := strings.TrimSpace(opts.BottomText)
	if top == "" && bottom == "" {
		return nil, fmt.Errorf("%w: provide top_text or bottom_text", ErrInvalidOptions)
	}

	if opts.Uppercase {
		top = strings.ToUpper(top)
		bottom = strings.ToUpper(bottom)
	}

	dst := toNRGBA(src)
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()

	scale := opts.Scale
	if scale <= 0 {
		scale = max(2, min(6, w/180))
	}
	scale = min(max(scale, 1), 8)

	maxChars := max(8, (w-24)/(7*scale))
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	margin := max(10, h/32)

	if top != "" {
		lines := wrapText(top, maxChars)
		y := margin
		for _, line := range lines {
			stamp := renderScaledText(line, scale, white, black, true)
			sw, sh := stamp.Bounds().Dx(), stamp.Bounds().Dy()
			x := (w - sw) / 2
			draw.Draw(dst, image.Rect(x, y, x+sw, y+sh), stamp, image.Point{}, draw.Over)
			y += sh + max(4, scale*2)
		}
	}

	if bottom != "" {
		lines := wrapText(bottom, maxChars)
		stamps := make([]*image.NRGBA, len(lines))
		totalH := 0
		gap := max(4, scale*2)
		for i, line := range lines {
			stamps[i] = renderScaledText(line, scale, white, black, true)
			totalH += stamps[i].Bounds().Dy()
			if i > 0 {
				totalH += gap
			}
		}
		y := max(margin, h-margin-totalH)
		for _, stamp := range stamps {
			sw, sh := stamp.Bounds().Dx(), stamp.Bounds().Dy()
			x := (w - sw) / 2
			draw.Draw(dst, image.Rect(x, y, x+sw, y+sh), stamp, image.Point{}, draw.Over)
			y += sh + gap
		}
	}

	return dst, nil
}

func wrapText(text string, maxChars int) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}

	var lines []string
	cur := words[0]
	for _, w := range words[1:] {
		if len(cur)+1+len(w) <= maxChars {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			cur = w
		}
	}
	lines = append(lines, cur)

	return lines
}

// renderScaledText rasterizes text using basicfont.Face7x13 with an outline or
// shadow, then scales it cleanly with CatmullRom interpolation.
func renderScaledText(text string, scale int, fg, outline color.NRGBA, fullOutline bool) *image.NRGBA {
	face := basicfont.Face7x13
	textW := font.MeasureString(face, text).Ceil()
	pad := 3
	baseW := max(1, textW+pad*2)
	baseH := 13 + pad*2

	base := image.NewNRGBA(image.Rect(0, 0, baseW, baseH))
	drawAt := func(dx, dy int, c color.NRGBA) {
		d := &font.Drawer{
			Dst:  base,
			Src:  image.NewUniform(c),
			Face: face,
			Dot:  fixed.P(pad+dx, pad+11+dy),
		}
		d.DrawString(text)
	}

	if fullOutline {
		for oy := -1; oy <= 1; oy++ {
			for ox := -1; ox <= 1; ox++ {
				if ox != 0 || oy != 0 {
					drawAt(ox, oy, outline)
				}
			}
		}
	} else {
		drawAt(1, 1, outline)
	}
	drawAt(0, 0, fg)

	if scale <= 1 {
		return base
	}

	out := image.NewNRGBA(image.Rect(0, 0, baseW*scale, baseH*scale))
	xdraw.CatmullRom.Scale(out, out.Bounds(), base, base.Bounds(), xdraw.Over, nil)

	return out
}

// BlurOptions configures Blur (privacy blur or pixelate over the whole image or
// a target rectangle).
type BlurOptions struct {
	Effect   string // "blur" (default) or "pixelate"
	Strength int    // 1..50 (default 12)
	Left     int
	Top      int
	Width    int
	Height   int
}

// Blur applies box blur or mosaic pixelation to the requested region (or whole
// image when Width/Height are zero).
func Blur(src *image.NRGBA, opts BlurOptions) (*image.NRGBA, error) {
	effect := strings.ToLower(strings.TrimSpace(opts.Effect))
	if effect == "" {
		effect = "blur"
	}
	if effect != "blur" && effect != "pixelate" {
		return nil, fmt.Errorf("%w: effect must be blur or pixelate", ErrInvalidOptions)
	}

	strength := opts.Strength
	if strength <= 0 {
		strength = 12
	}
	strength = min(max(strength, 1), 50)

	dst := toNRGBA(src)
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()

	region := image.Rect(0, 0, w, h)
	if opts.Width > 0 && opts.Height > 0 {
		region = image.Rect(opts.Left, opts.Top, opts.Left+opts.Width, opts.Top+opts.Height).Intersect(dst.Bounds())
		if region.Empty() {
			return nil, fmt.Errorf("%w: blur region is outside the image", ErrInvalidCrop)
		}
	}

	if effect == "pixelate" {
		block := max(2, strength)
		for y := region.Min.Y; y < region.Max.Y; y += block {
			yEnd := min(y+block, region.Max.Y)
			for x := region.Min.X; x < region.Max.X; x += block {
				xEnd := min(x+block, region.Max.X)
				var sr, sg, sb, sa, count uint64
				for py := y; py < yEnd; py++ {
					for px := x; px < xEnd; px++ {
						off := dst.PixOffset(px, py)
						sr += uint64(dst.Pix[off])
						sg += uint64(dst.Pix[off+1])
						sb += uint64(dst.Pix[off+2])
						sa += uint64(dst.Pix[off+3])
						count++
					}
				}
				if count == 0 {
					continue
				}
				r, g, b, a := clampU8u64(sr/count), clampU8u64(sg/count), clampU8u64(sb/count), clampU8u64(sa/count)
				for py := y; py < yEnd; py++ {
					for px := x; px < xEnd; px++ {
						off := dst.PixOffset(px, py)
						dst.Pix[off], dst.Pix[off+1], dst.Pix[off+2], dst.Pix[off+3] = r, g, b, a
					}
				}
			}
		}

		return dst, nil
	}

	// Two-pass separable box blur (repeated twice approximates Gaussian smoothly).
	sub := image.NewNRGBA(image.Rect(0, 0, region.Dx(), region.Dy()))
	draw.Draw(sub, sub.Bounds(), dst, region.Min, draw.Src)
	sub = boxBlur(sub, strength)
	sub = boxBlur(sub, max(1, strength/2))
	draw.Draw(dst, region, sub, image.Point{}, draw.Src)

	return dst, nil
}

func boxBlur(src *image.NRGBA, radius int) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	tmp := image.NewNRGBA(image.Rect(0, 0, w, h))
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))

	// Horizontal pass with running window sum.
	for y := range h {
		var sr, sg, sb, sa int
		win := 2*radius + 1
		for dx := -radius; dx <= radius; dx++ {
			sx := min(max(dx, 0), w-1)
			o := src.PixOffset(sx, y)
			sr += int(src.Pix[o])
			sg += int(src.Pix[o+1])
			sb += int(src.Pix[o+2])
			sa += int(src.Pix[o+3])
		}
		for x := range w {
			to := tmp.PixOffset(x, y)
			tmp.Pix[to] = clampU8(sr / win)
			tmp.Pix[to+1] = clampU8(sg / win)
			tmp.Pix[to+2] = clampU8(sb / win)
			tmp.Pix[to+3] = clampU8(sa / win)

			leftX := min(max(x-radius, 0), w-1)
			rightX := min(max(x+radius+1, 0), w-1)
			lo := src.PixOffset(leftX, y)
			ro := src.PixOffset(rightX, y)
			sr += int(src.Pix[ro]) - int(src.Pix[lo])
			sg += int(src.Pix[ro+1]) - int(src.Pix[lo+1])
			sb += int(src.Pix[ro+2]) - int(src.Pix[lo+2])
			sa += int(src.Pix[ro+3]) - int(src.Pix[lo+3])
		}
	}

	// Vertical pass.
	for x := range w {
		var sr, sg, sb, sa int
		win := 2*radius + 1
		for dy := -radius; dy <= radius; dy++ {
			sy := min(max(dy, 0), h-1)
			o := tmp.PixOffset(x, sy)
			sr += int(tmp.Pix[o])
			sg += int(tmp.Pix[o+1])
			sb += int(tmp.Pix[o+2])
			sa += int(tmp.Pix[o+3])
		}
		for y := range h {
			do := dst.PixOffset(x, y)
			dst.Pix[do] = clampU8(sr / win)
			dst.Pix[do+1] = clampU8(sg / win)
			dst.Pix[do+2] = clampU8(sb / win)
			dst.Pix[do+3] = clampU8(sa / win)

			topY := min(max(y-radius, 0), h-1)
			botY := min(max(y+radius+1, 0), h-1)
			to := tmp.PixOffset(x, topY)
			bo := tmp.PixOffset(x, botY)
			sr += int(tmp.Pix[bo]) - int(tmp.Pix[to])
			sg += int(tmp.Pix[bo+1]) - int(tmp.Pix[to+1])
			sb += int(tmp.Pix[bo+2]) - int(tmp.Pix[to+2])
			sa += int(tmp.Pix[bo+3]) - int(tmp.Pix[to+3])
		}
	}

	return dst
}

// AdjustOptions configures Adjust (photo editor filters, tone & frame).
type AdjustOptions struct {
	Filter      string // "none", "grayscale", "sepia", "invert", "warm", "cool", "vintage"
	Brightness  int    // -100..100
	Contrast    int    // -100..100
	Saturation  int    // -100..100
	Sharpen     int    // 0..100
	BorderPx    int    // 0..200
	BorderColor string // "white", "black", "gray", or #RRGGBB
}

// Adjust applies colour filters, brightness/contrast/saturation adjustments,
// sharpening and an optional border frame.
func Adjust(src *image.NRGBA, opts AdjustOptions) (*image.NRGBA, error) {
	filter := strings.ToLower(strings.TrimSpace(opts.Filter))
	switch filter {
	case "", "none", "grayscale", "sepia", "invert", "warm", "cool", "vintage":
	default:
		return nil, fmt.Errorf("%w: unknown filter %q", ErrInvalidOptions, opts.Filter)
	}

	if opts.BorderPx < 0 || opts.BorderPx > 200 {
		return nil, fmt.Errorf("%w: border_px must be between 0 and 200", ErrInvalidOptions)
	}

	bright := float64(min(max(opts.Brightness, -100), 100)) * 2.55
	cVal := float64(min(max(opts.Contrast, -100), 100))
	contrast := (259.0 * (cVal*2.55 + 255.0)) / (255.0 * (259.0 - cVal*2.55))
	sat := 1.0 + float64(min(max(opts.Saturation, -100), 100))/100.0

	dst := toNRGBA(src)
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()

	for y := range h {
		for x := range w {
			o := dst.PixOffset(x, y)
			r := float64(dst.Pix[o])
			g := float64(dst.Pix[o+1])
			b := float64(dst.Pix[o+2])

			// Brightness & contrast
			r = contrast*(r-128.0) + 128.0 + bright
			g = contrast*(g-128.0) + 128.0 + bright
			b = contrast*(b-128.0) + 128.0 + bright

			// Saturation
			if sat != 1.0 {
				luma := 0.299*r + 0.587*g + 0.114*b
				r = luma + (r-luma)*sat
				g = luma + (g-luma)*sat
				b = luma + (b-luma)*sat
			}

			// Preset filter
			switch filter {
			case "grayscale":
				luma := 0.299*r + 0.587*g + 0.114*b
				r, g, b = luma, luma, luma
			case "sepia":
				nr := 0.393*r + 0.769*g + 0.189*b
				ng := 0.349*r + 0.686*g + 0.168*b
				nb := 0.272*r + 0.534*g + 0.131*b
				r, g, b = nr, ng, nb
			case "invert":
				r, g, b = 255.0-r, 255.0-g, 255.0-b
			case "warm":
				r += 18
				g += 6
				b -= 14
			case "cool":
				r -= 14
				g += 4
				b += 18
			case "vintage":
				nr := 0.9*r + 0.1*g + 12
				ng := 0.05*r + 0.88*g + 8
				nb := 0.05*r + 0.1*g + 0.75*b + 14
				r, g, b = nr, ng, nb
			}

			dst.Pix[o] = clampByte(r)
			dst.Pix[o+1] = clampByte(g)
			dst.Pix[o+2] = clampByte(b)
		}
	}

	if opts.Sharpen > 0 {
		dst = applySharpen(dst, float64(min(opts.Sharpen, 100))/100.0)
	}

	if opts.BorderPx > 0 {
		bc, err := parseNamedColor(opts.BorderColor, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		if err != nil {
			return nil, err
		}
		nw, nh := w+opts.BorderPx*2, h+opts.BorderPx*2
		if err := checkOutputPixels(nw, nh); err != nil {
			return nil, err
		}
		framed := image.NewNRGBA(image.Rect(0, 0, nw, nh))
		draw.Draw(framed, framed.Bounds(), image.NewUniform(bc), image.Point{}, draw.Src)
		draw.Draw(
			framed,
			image.Rect(opts.BorderPx, opts.BorderPx, opts.BorderPx+w, opts.BorderPx+h),
			dst,
			image.Point{},
			draw.Over,
		)
		dst = framed
	}

	return dst, nil
}

// applySharpen applies a 3x3 unsharp mask kernel at strength in [0, 1].
func applySharpen(src *image.NRGBA, strength float64) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := toNRGBA(src)
	amount := strength * 1.25

	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			c := src.PixOffset(x, y)
			t := src.PixOffset(x, y-1)
			b := src.PixOffset(x, y+1)
			l := src.PixOffset(x-1, y)
			r := src.PixOffset(x+1, y)

			for ch := range 3 {
				center := float64(src.Pix[c+ch])
				avg := (float64(src.Pix[t+ch]) + float64(src.Pix[b+ch]) +
					float64(src.Pix[l+ch]) + float64(src.Pix[r+ch])) * 0.25
				dst.Pix[c+ch] = clampByte(center + (center-avg)*amount)
			}
		}
	}

	return dst
}

// RemoveBGOptions configures RemoveBG.
type RemoveBGOptions struct {
	Tolerance int    // 1..100 (default 24)
	Mode      string // "edges" (default) or "global"
	Color     string // ""/"auto" (corner-sampled) or hex #RRGGBB / named color
	Feather   int    // 0..10 (default 2)
}

// RemoveBG clears uniform or near-uniform backgrounds to transparent alpha,
// returning an *image.NRGBA ready for PNG encoding.
func RemoveBG(src *image.NRGBA, opts RemoveBGOptions) (*image.NRGBA, error) {
	tol := opts.Tolerance
	if tol <= 0 {
		tol = 24
	}
	tol = min(max(tol, 1), 100)

	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = "edges"
	}
	if mode != "edges" && mode != "global" {
		return nil, fmt.Errorf("%w: mode must be edges or global", ErrInvalidOptions)
	}

	feather := min(max(opts.Feather, 0), 10)

	dst := toNRGBA(src)
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()

	var key color.NRGBA
	colRaw := strings.ToLower(strings.TrimSpace(opts.Color))
	if colRaw == "" || colRaw == "auto" {
		key = sampleCornerColor(dst)
	} else {
		var err error
		key, err = parseNamedColor(colRaw, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		if err != nil {
			return nil, err
		}
	}

	maxDist := float64(tol) * 4.41 // scales 0..100 into Euclidean RGB 0..441
	featherDist := maxDist + float64(feather)*10.0

	distOf := func(off int) float64 {
		dr := float64(dst.Pix[off]) - float64(key.R)
		dg := float64(dst.Pix[off+1]) - float64(key.G)
		db := float64(dst.Pix[off+2]) - float64(key.B)

		return math.Sqrt(dr*dr + dg*dg + db*db)
	}

	if mode == "global" {
		for y := range h {
			for x := range w {
				o := dst.PixOffset(x, y)
				d := distOf(o)
				switch {
				case d <= maxDist:
					dst.Pix[o+3] = 0
				case feather > 0 && d < featherDist:
					ratio := (d - maxDist) / (featherDist - maxDist)
					dst.Pix[o+3] = clampByte(float64(dst.Pix[o+3]) * ratio)
				}
			}
		}

		return dst, nil
	}

	// Edge BFS flood-fill: preserves matching colours inside the subject.
	visited := make([]bool, w*h)
	queue := make([]int, 0, (w+h)*2)
	push := func(x, y int) {
		idx := y*w + x
		if visited[idx] {
			return
		}
		o := dst.PixOffset(x, y)
		if distOf(o) <= featherDist {
			visited[idx] = true
			queue = append(queue, idx)
		}
	}

	for x := range w {
		push(x, 0)
		push(x, h-1)
	}
	for y := range h {
		push(0, y)
		push(w-1, y)
	}

	head := 0
	for head < len(queue) {
		idx := queue[head]
		head++
		x, y := idx%w, idx/w
		o := dst.PixOffset(x, y)
		d := distOf(o)
		if d <= maxDist {
			dst.Pix[o+3] = 0
			if x > 0 {
				push(x-1, y)
			}
			if x+1 < w {
				push(x+1, y)
			}
			if y > 0 {
				push(x, y-1)
			}
			if y+1 < h {
				push(x, y+1)
			}
		} else if feather > 0 {
			ratio := (d - maxDist) / (featherDist - maxDist)
			dst.Pix[o+3] = clampByte(float64(dst.Pix[o+3]) * ratio)
		}
	}

	return dst, nil
}

func sampleCornerColor(img *image.NRGBA) color.NRGBA {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	corners := [][2]int{{0, 0}, {w - 1, 0}, {0, h - 1}, {w - 1, h - 1}}
	var sr, sg, sb int
	for _, pt := range corners {
		o := img.PixOffset(pt[0], pt[1])
		sr += int(img.Pix[o])
		sg += int(img.Pix[o+1])
		sb += int(img.Pix[o+2])
	}

	return color.NRGBA{
		R: uint8(sr / 4),
		G: uint8(sg / 4),
		B: uint8(sb / 4),
		A: 255,
	}
}

func clampU8(v int) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}

	return uint8(v)
}

func clampU8u64(v uint64) uint8 {
	if v >= 255 {
		return 255
	}

	return uint8(v)
}
