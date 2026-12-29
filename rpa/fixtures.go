package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

// seedPDF builds a one-page document with a cross-reference table: the tools
// refuse one that qpdf has to repair.
func seedPDF() []byte {
	var out bytes.Buffer

	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << >> >>",
	}

	offsets := make([]int, len(objects))

	out.WriteString("%PDF-1.4\n")

	for i, object := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}

	xref := out.Len()

	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)

	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}

	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)

	return out.Bytes()
}

// writeSeeds writes the files the scenarios convert into dir.
func writeSeeds(dir string) error {
	img := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			if (x/6+y/6)%2 == 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: 0x86, G: 0xab, B: 0xff, A: 0xff})
			}
		}
	}

	var sprite bytes.Buffer
	if err := png.Encode(&sprite, img); err != nil {
		return err
	}

	for name, body := range map[string][]byte{
		"sprite.png": sprite.Bytes(), "cover.pdf": seedPDF(), "annex.pdf": seedPDF(),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			return err
		}
	}

	return nil
}
