package qrcode

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/image/webp"
)

func TestMultiFormatExports(t *testing.T) {
	t.Parallel()

	m, err := Encode("https://alexgalhardo.github.io/toolsusy/", LevelM)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	opts := RenderOptions{SizePx: 256, Margin: 4}

	jpg, err := RenderJPEG(m, opts, 92)
	if err != nil || !bytes.HasPrefix(jpg, []byte{0xFF, 0xD8, 0xFF}) {
		t.Fatalf("RenderJPEG failed: err=%v len=%d", err, len(jpg))
	}

	wp, err := RenderWebP(m, opts)
	if err != nil || !bytes.HasPrefix(wp, []byte("RIFF")) || !bytes.Contains(wp[:16], []byte("WEBPVP8L")) {
		t.Fatalf("RenderWebP failed: err=%v len=%d", err, len(wp))
	}
	decodedWebP, err := webp.Decode(bytes.NewReader(wp))
	if err != nil {
		t.Fatalf("webp.Decode failed: %v", err)
	}
	wantImg, err := RenderImage(m, opts)
	if err != nil {
		t.Fatalf("RenderImage: %v", err)
	}
	if decodedWebP.Bounds() != wantImg.Bounds() {
		t.Fatalf("webp bounds = %v, want %v", decodedWebP.Bounds(), wantImg.Bounds())
	}
	for y := range wantImg.Bounds().Dy() {
		for x := range wantImg.Bounds().Dx() {
			r1, g1, b1, a1 := decodedWebP.At(x, y).RGBA()
			r2, g2, b2, a2 := wantImg.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				t.Fatalf("webp pixel mismatch at (%d,%d): got (%d,%d,%d,%d) want (%d,%d,%d,%d)",
					x, y, r1, g1, b1, a1, r2, g2, b2, a2)
			}
		}
	}

	g, err := RenderGIF(m, opts)
	if err != nil || !bytes.HasPrefix(g, []byte("GIF89a")) {
		t.Fatalf("RenderGIF failed: err=%v len=%d", err, len(g))
	}

	b, err := RenderBMP(m, opts)
	if err != nil || !bytes.HasPrefix(b, []byte("BM")) {
		t.Fatalf("RenderBMP failed: err=%v len=%d", err, len(b))
	}

	tf, err := RenderTIFF(m, opts)
	if err != nil || len(tf) < 16 {
		t.Fatalf("RenderTIFF failed: err=%v len=%d", err, len(tf))
	}

	pdf, err := RenderPDF(m, opts)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) || !bytes.Contains(pdf, []byte("%%EOF")) {
		t.Fatalf("RenderPDF failed: err=%v len=%d", err, len(pdf))
	}

	embed, err := RenderEmbedHTML(m, opts, "Toolsusy QR")
	if err != nil || !strings.Contains(embed, "data:image/png;base64,") ||
		!strings.Contains(embed, `alt="Toolsusy QR"`) {
		t.Fatalf("RenderEmbedHTML failed: err=%v out=%q", err, embed)
	}

	if got := ShareLink("https://example.com/a", LevelH); got != "https://example.com/a" {
		t.Fatalf("ShareLink URL = %q", got)
	}
	if got := ShareLink(
		"hello world",
		LevelQ,
	); !strings.Contains(got, "payload=hello+world") ||
		!strings.Contains(got, "level=Q") {
		t.Fatalf("ShareLink text = %q", got)
	}
}
