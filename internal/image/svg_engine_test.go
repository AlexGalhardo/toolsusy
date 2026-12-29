package image_test

import (
	stdimage "image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"testing"

	vipsimage "github.com/AlexGalhardo/toolsusy/internal/image"
)

// TestTheEngineRendersASanitisedSVG draws for real: the other SVG tests stop
// at the command line, which cannot show that librsvg is in this build or that
// a JPEG gets a white background rather than a black one.
func TestTheEngineRendersASanitisedSVG(t *testing.T) {
	e, r := engines(t)

	const drawing = `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40">` +
		`<rect x="0" y="0" width="40" height="40" fill="#ff0000"/></svg>`

	for name, tc := range map[string]struct {
		options vipsimage.EditOptions
		// drawn and empty are a point inside the rectangle and one outside.
		drawn, empty  stdimage.Point
		width, height int
		opaque        bool
	}{
		"png": {
			options: vipsimage.EditOptions{Encode: vipsimage.Options{To: vipsimage.PNG}},
			drawn:   stdimage.Pt(20, 20), empty: stdimage.Pt(60, 20), width: 80, height: 40,
		},
		"jpeg": {
			options: vipsimage.EditOptions{Encode: vipsimage.Options{To: vipsimage.JPEG}},
			drawn:   stdimage.Pt(20, 20), empty: stdimage.Pt(60, 20), width: 80, height: 40, opaque: true,
		},
		"rotated jpeg": {
			options: vipsimage.EditOptions{Rotate: vipsimage.Rotate90, Encode: vipsimage.Options{To: vipsimage.JPEG}},
			drawn:   stdimage.Pt(20, 20), empty: stdimage.Pt(20, 60), width: 40, height: 80, opaque: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "drawing.svg")

			if err := os.WriteFile(input, []byte(drawing), 0o600); err != nil {
				t.Fatal(err)
			}

			result, err := vipsimage.Edit(t.Context(), e, r, dir, input, tc.options)
			if err != nil {
				t.Fatalf("Edit: %v", err)
			}

			f, err := os.Open(result.Path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()

			picture, _, err := stdimage.Decode(f)
			if err != nil {
				t.Fatalf("decode the result: %v", err)
			}

			if got := picture.Bounds().Size(); got != stdimage.Pt(tc.width, tc.height) {
				t.Fatalf("size = %v, want %dx%d", got, tc.width, tc.height)
			}

			red, green, _, _ := picture.At(tc.drawn.X, tc.drawn.Y).RGBA()
			if red < 0xf000 || green > 0x1000 {
				t.Errorf("the rectangle is %v, want red", picture.At(tc.drawn.X, tc.drawn.Y))
			}

			_, green, _, alpha := picture.At(tc.empty.X, tc.empty.Y).RGBA()
			if tc.opaque && green < 0xf000 {
				t.Errorf("the background is %v, want white", picture.At(tc.empty.X, tc.empty.Y))
			}

			if !tc.opaque && alpha != 0 {
				t.Errorf("the background is %v, want transparent", picture.At(tc.empty.X, tc.empty.Y))
			}
		})
	}
}
