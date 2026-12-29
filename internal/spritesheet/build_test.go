package spritesheet

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"testing"
)

// zipWithSizedFrames builds an in-memory ZIP holding solid-colour PNG frames
// with the given sizes.
func zipWithSizedFrames(tb testing.TB, sizes ...image.Point) []byte {
	tb.Helper()

	var buf bytes.Buffer

	zw := zip.NewWriter(&buf)

	for i, sz := range sizes {
		w, err := zw.Create(fmt.Sprintf("frame_%03d.png", i))
		if err != nil {
			tb.Fatalf("create zip entry: %v", err)
		}

		img := image.NewNRGBA(image.Rect(0, 0, sz.X, sz.Y))
		c := color.NRGBA{R: uint8((i*53 + 40) % 256), G: uint8((i*97 + 80) % 256), B: 200, A: 255}

		for y := range sz.Y {
			for x := range sz.X {
				img.SetNRGBA(x, y, c)
			}
		}

		if err := png.Encode(w, img); err != nil {
			tb.Fatalf("encode frame %d: %v", i, err)
		}
	}

	if err := zw.Close(); err != nil {
		tb.Fatalf("close zip: %v", err)
	}

	return buf.Bytes()
}

func TestCompactPackFitsWideSingleFrameWhenPaddingExceedsMargin(t *testing.T) {
	t.Parallel()

	raw := zipWithSizedFrames(t, image.Pt(400, 10))

	res, err := Build(t.Context(), io.Discard, bytes.NewReader(raw), int64(len(raw)), BuildOptions{
		Layout:  LayoutCompact,
		Margin:  0,
		Padding: 4,
	})
	if err != nil {
		t.Fatalf("Build failed on wide single frame: %v", err)
	}

	if res.Sheet != image.Pt(400, 10) {
		t.Errorf("sheet = %v, want (400, 10)", res.Sheet)
	}

	if len(res.Atlas) != 1 || res.Atlas[0].Rect != image.Rect(0, 0, 400, 10) {
		t.Errorf("atlas = %+v, want single frame at (0,0)-(400,10)", res.Atlas)
	}
}

func TestCompactPackPreservesRightMarginAndPadding(t *testing.T) {
	t.Parallel()

	raw := zipWithSizedFrames(t,
		image.Pt(60, 40),
		image.Pt(60, 30),
		image.Pt(50, 30),
		image.Pt(45, 25),
		image.Pt(40, 20),
		image.Pt(35, 20),
	)

	opts := BuildOptions{
		Layout:  LayoutCompact,
		Margin:  8,
		Padding: 2,
	}

	res, err := Build(t.Context(), io.Discard, bytes.NewReader(raw), int64(len(raw)), opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	// Every frame must stay strictly inside [margin, sheet-margin] on all sides.
	for _, fr := range res.Atlas {
		if fr.Rect.Min.X < opts.Margin || fr.Rect.Min.Y < opts.Margin {
			t.Errorf("%s at %v violates left/top margin %d", fr.Name, fr.Rect, opts.Margin)
		}

		if fr.Rect.Max.X > res.Sheet.X-opts.Margin || fr.Rect.Max.Y > res.Sheet.Y-opts.Margin {
			t.Errorf("%s at %v violates right/bottom margin %d on %v sheet",
				fr.Name, fr.Rect, opts.Margin, res.Sheet)
		}
	}

	// No two frames may overlap or come closer than Padding on both axes.
	for i := range res.Atlas {
		for j := i + 1; j < len(res.Atlas); j++ {
			a, b := res.Atlas[i].Rect, res.Atlas[j].Rect
			expanded := image.Rect(a.Min.X-opts.Padding, a.Min.Y-opts.Padding,
				a.Max.X+opts.Padding, a.Max.Y+opts.Padding)

			if expanded.Overlaps(b) {
				t.Errorf("frames %s %v and %s %v violate padding %d",
					res.Atlas[i].Name, a, res.Atlas[j].Name, b, opts.Padding)
			}
		}
	}
}

func TestBuildRefusesExtrudeThatOverlapsNeighbourOrSheetEdge(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		opts   BuildOptions
		wantOK bool
	}{
		{
			name:   "extrude with zero padding rejected",
			opts:   BuildOptions{Margin: 4, Padding: 0, Extrude: 4},
			wantOK: false,
		},
		{
			name:   "extrude exceeding half padding rejected",
			opts:   BuildOptions{Margin: 4, Padding: 4, Extrude: 3},
			wantOK: false,
		},
		{
			name:   "extrude exceeding margin rejected",
			opts:   BuildOptions{Margin: 1, Padding: 4, Extrude: 2},
			wantOK: false,
		},
		{
			name:   "extrude fitting both half padding and margin accepted",
			opts:   BuildOptions{Margin: 2, Padding: 4, Extrude: 2},
			wantOK: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			_, err := c.opts.normalize()
			if (err == nil) != c.wantOK {
				t.Fatalf("normalize(%+v) err = %v, want ok=%v", c.opts, err, c.wantOK)
			}

			if !c.wantOK {
				var optErr *OptionError
				if !errors.As(err, &optErr) || optErr.Field != "extrude" {
					t.Errorf("err = %v, want *OptionError on field extrude", err)
				}
			}
		})
	}
}

func BenchmarkPackCompact4096(b *testing.B) {
	members := make([]member, 256)
	for i := range members {
		w := 64 + (i%7)*32
		h := 64 + ((i*3)%5)*24
		members[i] = member{
			name: fmt.Sprintf("f_%03d", i),
			size: image.Pt(w, h),
		}
	}

	opts := BuildOptions{
		Layout:  LayoutCompact,
		Margin:  4,
		Padding: 4,
		MaxSize: 4096,
	}

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		plan, err := packCompact(members, opts)
		if err != nil {
			b.Fatalf("packCompact: %v", err)
		}

		if len(plan.frames) != len(members) {
			b.Fatalf("packed %d frames, want %d", len(plan.frames), len(members))
		}
	}
}
