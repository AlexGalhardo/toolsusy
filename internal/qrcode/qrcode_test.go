package qrcode

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func TestEncodeAndRenderSVGAndPNG(t *testing.T) {
	t.Parallel()

	for _, lvl := range []Level{LevelL, LevelM, LevelQ, LevelH} {
		m, err := Encode("https://alexgalhardo.github.io/toolsusy/", lvl)
		if err != nil {
			t.Fatalf("Encode(%s): %v", lvl, err)
		}
		if m.Version < 1 || m.Version > 20 {
			t.Fatalf("unexpected version %d", m.Version)
		}
		if m.Size != m.Version*4+17 {
			t.Fatalf("size mismatch: got %d", m.Size)
		}
		// Top-left finder pattern center (3,3) and corners (0,0), (6,6) must be dark.
		if !m.Modules[0][0] || !m.Modules[3][3] || !m.Modules[6][6] || m.Modules[1][1] {
			t.Fatalf("invalid finder pattern for level %s", lvl)
		}
		// Dark module at (8, size-8).
		if !m.Modules[m.Size-8][8] {
			t.Fatalf("missing dark module for level %s", lvl)
		}

		svg, err := RenderSVG(m, RenderOptions{SizePx: 256, Foreground: "#111215", Background: "#FFFFFF"})
		if err != nil {
			t.Fatalf("RenderSVG(%s): %v", lvl, err)
		}
		if !strings.HasPrefix(svg, "<svg ") || !strings.HasSuffix(svg, "</svg>") {
			t.Fatalf("malformed svg output")
		}

		pngBytes, err := RenderPNG(
			m,
			RenderOptions{SizePx: 256, Margin: 4, Foreground: "#111215", Background: "#FFFFFF"},
		)
		if err != nil {
			t.Fatalf("RenderPNG(%s): %v", lvl, err)
		}
		img, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			t.Fatalf("png.Decode(%s): %v", lvl, err)
		}
		if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
			t.Fatalf("unexpected png size: %v", img.Bounds())
		}
	}
}

func TestPayloadsAndValidation(t *testing.T) {
	t.Parallel()

	wifi := WiFiPayload("Studio;5G", `p@ss:word\1`, "WPA2", true)
	if wifi != `WIFI:T:WPA;S:Studio\;5G;P:p@ss\:word\\1;H:true;;` {
		t.Fatalf("unexpected wifi payload: %s", wifi)
	}

	if _, err := Encode("", LevelM); err == nil {
		t.Fatal("expected error for empty content")
	}

	if _, err := ParseLevel("INVALID"); err == nil {
		t.Fatal("expected error for invalid ECC level")
	}

	m, err := Encode(strings.Repeat("a", 300), LevelM)
	if err != nil {
		t.Fatalf("Encode 300 bytes: %v", err)
	}
	if m.Version < 7 {
		t.Fatalf("expected version >= 7 for 300 bytes at ECC M, got %d", m.Version)
	}
}
