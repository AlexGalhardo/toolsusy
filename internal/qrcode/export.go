package qrcode

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"math"
	"net/url"
	"strings"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

// RenderImage renders m into a crisp two-color paletted bitmap suitable for
// both desktop UI previews and raster encoders (PNG, JPEG, GIF, BMP, TIFF).
func RenderImage(m *Matrix, opts RenderOptions) (*image.Paletted, error) {
	if m == nil || m.Size == 0 {
		return nil, errors.New("qrcode: empty matrix")
	}
	sizePx, margin, fgHex, bgHex, err := normalizeRenderOptions(opts)
	if err != nil {
		return nil, err
	}
	fgCol, err := parseHexColor(fgHex)
	if err != nil {
		return nil, err
	}
	bgCol, err := parseHexColor(bgHex)
	if err != nil {
		return nil, err
	}

	total := m.Size + margin*2
	img := image.NewPaletted(image.Rect(0, 0, sizePx, sizePx), color.Palette{bgCol, fgCol})
	for py := range sizePx {
		my := py*total/sizePx - margin
		if my < 0 || my >= m.Size {
			continue
		}
		row := m.Modules[my]
		for px := range sizePx {
			mx := px*total/sizePx - margin
			if mx >= 0 && mx < m.Size && row[mx] {
				img.SetColorIndex(px, py, 1)
			}
		}
	}
	return img, nil
}

// RenderJPEG encodes m as a high-quality JPEG image (.jpg / .jpeg).
func RenderJPEG(m *Matrix, opts RenderOptions, quality int) ([]byte, error) {
	img, err := RenderImage(m, opts)
	if err != nil {
		return nil, err
	}
	if quality <= 0 || quality > 100 {
		quality = 95
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("qrcode: encode jpeg: %w", err)
	}
	return buf.Bytes(), nil
}

// RenderGIF encodes m as a 2-color GIF image (.gif).
func RenderGIF(m *Matrix, opts RenderOptions) ([]byte, error) {
	img, err := RenderImage(m, opts)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, &gif.Options{NumColors: 2}); err != nil {
		return nil, fmt.Errorf("qrcode: encode gif: %w", err)
	}
	return buf.Bytes(), nil
}

// RenderBMP encodes m as a BMP bitmap (.bmp).
func RenderBMP(m *Matrix, opts RenderOptions) ([]byte, error) {
	img, err := RenderImage(m, opts)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := bmp.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("qrcode: encode bmp: %w", err)
	}
	return buf.Bytes(), nil
}

// RenderTIFF encodes m as a lossless TIFF image (.tiff).
func RenderTIFF(m *Matrix, opts RenderOptions) ([]byte, error) {
	img, err := RenderImage(m, opts)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := tiff.Encode(&buf, img, &tiff.Options{Compression: tiff.Deflate}); err != nil {
		return nil, fmt.Errorf("qrcode: encode tiff: %w", err)
	}
	return buf.Bytes(), nil
}

// RenderWebP encodes m as a pure-Go lossless WebP (VP8L) image (.webp) with
// zero external dependencies or cgo. Because QR bitmaps are two-color images,
// VP8L simple 1/2-symbol prefix codes encode each pixel in at most 3 bits.
func RenderWebP(m *Matrix, opts RenderOptions) ([]byte, error) {
	img, err := RenderImage(m, opts)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return nil, fmt.Errorf("qrcode: webp dimensions %dx%d out of range", w, h)
	}
	bg, ok := color.RGBAModel.Convert(img.Palette[0]).(color.RGBA)
	if !ok {
		return nil, errors.New("qrcode: invalid background palette color")
	}
	fg, ok := color.RGBAModel.Convert(img.Palette[1]).(color.RGBA)
	if !ok {
		return nil, errors.New("qrcode: invalid foreground palette color")
	}

	var bw vp8lBitWriter
	bw.write(0x2f, 8) // VP8L signature
	bw.write(uint64(w-1), 14)
	bw.write(uint64(h-1), 14)
	alphaUsed := uint64(0)
	if bg.A != 0xFF || fg.A != 0xFF {
		alphaUsed = 1
	}
	bw.write(alphaUsed, 1)
	bw.write(0, 3) // version 0
	bw.write(0, 1) // no transforms
	bw.write(0, 1) // no color cache
	bw.write(0, 1) // no meta-prefix codes

	// 5 prefix code groups: Green, Red, Blue, Alpha, Distance.
	writeSimpleChannelCode := func(v0, v1 uint8) bool {
		bw.write(1, 1) // simple prefix code flag
		if v0 == v1 {
			bw.write(0, 1) // 1 symbol
			bw.write(1, 1) // 8-bit first symbol
			bw.write(uint64(v0), 8)
			return false
		}
		bw.write(1, 1) // 2 symbols
		bw.write(1, 1) // 8-bit first symbol
		bw.write(uint64(v0), 8)
		bw.write(uint64(v1), 8)
		return true
	}
	hasG := writeSimpleChannelCode(bg.G, fg.G)
	hasR := writeSimpleChannelCode(bg.R, fg.R)
	hasB := writeSimpleChannelCode(bg.B, fg.B)
	hasA := writeSimpleChannelCode(bg.A, fg.A)
	// Distance prefix code (unused; 1-symbol simple code with symbol 0).
	bw.write(1, 1) // simple prefix code flag
	bw.write(0, 1) // 1 symbol
	bw.write(0, 1) // 1-bit first symbol
	bw.write(0, 1) // symbol 0

	for py := range h {
		rowOff := py * img.Stride
		for px := range w {
			bit := uint64(0)
			if img.Pix[rowOff+px] != 0 {
				bit = 1
			}
			if hasG {
				bw.write(bit, 1)
			}
			if hasR {
				bw.write(bit, 1)
			}
			if hasB {
				bw.write(bit, 1)
			}
			if hasA {
				bw.write(bit, 1)
			}
		}
	}
	payload := bw.finish()

	payloadLen := len(payload)
	paddedLen := payloadLen
	if paddedLen%2 == 1 {
		paddedLen++
	}
	riffSize := 4 + 8 + paddedLen
	if payloadLen < 0 || payloadLen > math.MaxUint32 || riffSize < 0 || riffSize > math.MaxUint32 {
		return nil, errors.New("qrcode: webp payload exceeds RIFF size limit")
	}

	out := make([]byte, 0, 8+riffSize)
	out = append(out, "RIFF"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(riffSize))
	out = append(out, "WEBP"...)
	out = append(out, "VP8L"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(payloadLen))
	out = append(out, payload...)
	if len(payload)%2 == 1 {
		out = append(out, 0)
	}
	return out, nil
}

type vp8lBitWriter struct {
	buf  []byte
	bits uint64
	n    uint
}

func (w *vp8lBitWriter) write(val uint64, count uint) {
	w.bits |= (val & ((uint64(1) << count) - 1)) << w.n
	w.n += count
	for w.n >= 8 {
		w.buf = append(w.buf, byte(w.bits&0xFF))
		w.bits >>= 8
		w.n -= 8
	}
}

func (w *vp8lBitWriter) finish() []byte {
	if w.n > 0 {
		w.buf = append(w.buf, byte(w.bits&0xFF))
		w.bits = 0
		w.n = 0
	}
	return w.buf
}

// RenderPDF encodes m as a standalone single-page vector PDF (%PDF-1.4) where
// every dark module is drawn as a crisp resolution-independent rectangle.
func RenderPDF(m *Matrix, opts RenderOptions) ([]byte, error) {
	if m == nil || m.Size == 0 {
		return nil, errors.New("qrcode: empty matrix")
	}
	_, margin, fgHex, bgHex, err := normalizeRenderOptions(opts)
	if err != nil {
		return nil, err
	}
	fgCol, err := parseHexColor(fgHex)
	if err != nil {
		return nil, err
	}
	bgCol, err := parseHexColor(bgHex)
	if err != nil {
		return nil, err
	}

	const pagePt = 360.0
	total := float64(m.Size + margin*2)
	cell := pagePt / total

	var stream strings.Builder
	fmt.Fprintf(&stream, "%.4f %.4f %.4f rg\n0 0 %.2f %.2f re f\n",
		float64(bgCol.R)/255.0, float64(bgCol.G)/255.0, float64(bgCol.B)/255.0, pagePt, pagePt)
	fmt.Fprintf(&stream, "%.4f %.4f %.4f rg\n",
		float64(fgCol.R)/255.0, float64(fgCol.G)/255.0, float64(fgCol.B)/255.0)

	for y := range m.Size {
		row := m.Modules[y]
		// PDF y-axis grows upward from bottom-left.
		py := pagePt - float64(y+margin+1)*cell
		for x := 0; x < m.Size; {
			if !row[x] {
				x++
				continue
			}
			runStart := x
			for x < m.Size && row[x] {
				x++
			}
			px := float64(runStart+margin) * cell
			w := float64(x-runStart) * cell
			fmt.Fprintf(&stream, "%.3f %.3f %.3f %.3f re f\n", px, py, w, cell)
		}
	}

	content := stream.String()
	objects := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n",
		fmt.Sprintf(
			"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Contents 4 0 R >>\nendobj\n",
			pagePt, pagePt,
		),
		fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(content), content),
	}

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	offsets := make([]int, len(objects))
	for i, obj := range objects {
		offsets[i] = pdf.Len()
		pdf.WriteString(obj)
	}
	xrefOffset := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, xrefOffset)
	return pdf.Bytes(), nil
}

// RenderDataURL encodes m as a base64 PNG data URI ready to share or embed.
func RenderDataURL(m *Matrix, opts RenderOptions) (string, error) {
	pngBytes, err := RenderPNG(m, opts)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes), nil
}

// RenderEmbedHTML builds a self-contained HTML snippet embedding the QR code.
func RenderEmbedHTML(m *Matrix, opts RenderOptions, alt string) (string, error) {
	dataURL, err := RenderDataURL(m, opts)
	if err != nil {
		return "", err
	}
	sizePx, _, _, _, err := normalizeRenderOptions(opts)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(alt) == "" {
		alt = "QR Code"
	}
	return fmt.Sprintf(
		`<img src=%q alt=%q width="%d" height="%d" style="image-rendering:pixelated;max-width:100%%;height:auto;" />`,
		dataURL,
		html.EscapeString(alt),
		sizePx,
		sizePx,
	), nil
}

// ShareLink returns a shareable link for the QR code payload: if payload is
// already an http(s) URL it returns it normalized; otherwise it returns a
// Toolsusy QR deep-link query string encoding payload and ECC level.
func ShareLink(payload string, level Level) string {
	trimmed := strings.TrimSpace(payload)
	if parsed, err := url.Parse(trimmed); err == nil &&
		(parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" {
		return parsed.String()
	}
	q := url.Values{}
	q.Set("payload", trimmed)
	q.Set("level", string(level))
	return "https://alexgalhardo.github.io/toolsusy/?tool=qrcode&" + q.Encode()
}
