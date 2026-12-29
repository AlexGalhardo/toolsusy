package tools

import (
	"errors"
	"slices"
	"testing"

	"github.com/AlexGalhardo/toolsusy/app/catalog"
	"github.com/AlexGalhardo/toolsusy/app/licenses"
	vipsimage "github.com/AlexGalhardo/toolsusy/internal/image"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

func TestTheImageConverterReadsSVGWhenTheBuildHasLibrsvg(t *testing.T) {
	t.Parallel()

	with := &Media{Image: []vipsimage.Capability{{Format: vipsimage.SVG, MIME: "image/svg+xml", Read: true}}}

	if !slices.Contains(NewImageConvert(nil, with).Accepted(), "image/svg+xml") {
		t.Error("image-convert does not accept SVG")
	}

	if slices.Contains(NewImageCompress(nil, with).Accepted(), "image/svg+xml") {
		t.Error("image-compress accepts SVG, which it cannot write back")
	}

	if slices.Contains(imageInputTypes, "image/svg+xml") {
		t.Error("an SVG reaches libvips without passing through the sanitiser")
	}

	entry, ok := catalog.Find("image-convert")
	if !ok || !slices.Contains(entry.In, "SVG") || slices.Contains(entry.Out, "SVG") {
		t.Errorf("the catalogue says image-convert turns %v into %v", entry.In, entry.Out)
	}

	listed := slices.ContainsFunc(licenses.Components(), func(c licenses.Component) bool {
		return c.Name == "librsvg"
	})
	if !listed {
		t.Error("librsvg renders user files and is not on /licenses")
	}
}

func TestARefusedSVGIsTheFilesProblemAndSaysWhy(t *testing.T) {
	t.Parallel()

	cases := map[jobs.ErrorType]*vipsimage.SVGError{
		jobs.UnsupportedInput: {Reason: "it refers to something outside the file"},
		jobs.InputTooLarge:    {Reason: "it has too many elements", TooLarge: true},
	}

	for want, refusal := range cases {
		got, ok := errors.AsType[*jobs.ConversionError](classifyImage(refusal))
		if !ok || got.Type != want || got.Public != refusal.Message() {
			t.Errorf("%+v, want %s with the reason", got, want)
		}
	}
}
