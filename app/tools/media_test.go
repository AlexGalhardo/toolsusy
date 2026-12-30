package tools_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/app/tools"
	vipsimage "github.com/AlexGalhardo/toolsusy/internal/image"
)

var writableImages = []vipsimage.Format{
	vipsimage.JPEG,
	vipsimage.PNG,
	vipsimage.WebP,
	vipsimage.JXL,
	vipsimage.GIF,
	vipsimage.TIFF,
}

func TestAnUnwritableImageFormatIsRefusedWithWhatIsAvailable(t *testing.T) {
	_, err := tools.ParseImageConvertOptions(json.RawMessage(`{"to":"avif"}`), writableImages)
	if err == nil {
		t.Fatal("a format this build cannot write was accepted")
	}

	message := err.Error()

	for _, want := range []string{"avif", "jpeg", "webp"} {
		if !strings.Contains(message, want) {
			t.Errorf("the refusal should mention %q, got %q", want, message)
		}
	}
}

func TestAnImageConversionNeedsAnOutputFormat(t *testing.T) {
	if _, err := tools.ParseImageConvertOptions(nil, writableImages); err == nil {
		t.Error("an image conversion with no output format was accepted")
	}
}

func TestEveryImageEnumIsCheckedAtSubmission(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"unknown resize mode", `{"to":"png","resize":"squish","width":10,"height":10}`},
		{"unknown flip", `{"to":"png","flip":"diagonal"}`},
		{"rotation that is not a quarter turn", `{"to":"png","rotate":45}`},
		{"resize with no dimensions", `{"to":"png","resize":"fit"}`},
		{"fill with only a width", `{"to":"png","resize":"fill","width":100}`},
		{"exact with only a height", `{"to":"png","resize":"exact","height":100}`},
		{"a crop with no height", `{"to":"png","crop_width":10}`},
		{"a crop with no width", `{"to":"png","crop_height":10}`},
		{"quality past the top", `{"to":"jpeg","quality":101}`},
		{"negative effort", `{"to":"png","effort":-1}`},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := tools.ParseImageConvertOptions(json.RawMessage(c.body), writableImages); err == nil {
				t.Errorf("%s was accepted", c.name)
			}
		})
	}
}

func TestAValidImageConversionSurvivesNormalisation(t *testing.T) {
	got, err := tools.ParseImageConvertOptions(json.RawMessage(
		`{"to":"WebP","resize":"Fit","width":800,"quality":90,"rotate":90,"flip":"Horizontal"}`),
		writableImages)
	if err != nil {
		t.Fatalf("a valid conversion was refused: %v", err)
	}

	if got.To != "webp" || got.Resize != "fit" || got.Flip != "horizontal" {
		t.Errorf("the enums were not normalised: %+v", got)
	}

	if got.Width != 800 || got.Quality != 90 || got.Rotate != 90 {
		t.Errorf("a value was lost: %+v", got)
	}
}

func TestACropOriginWithoutACropIsCleared(t *testing.T) {
	got, err := tools.ParseImageConvertOptions(json.RawMessage(
		`{"to":"png","crop_left":40,"crop_top":40}`), writableImages)
	if err != nil {
		t.Fatalf("normalise: %v", err)
	}

	if got.CropLeft != 0 || got.CropTop != 0 {
		t.Errorf("a crop origin survived with no crop: %+v", got)
	}
}

func TestOptionsThatAreNotAnObjectAreRefusedOnTheRightField(t *testing.T) {
	for _, body := range []string{`"png"`, `[1,2]`, `5`} {
		if _, err := tools.ParseImageConvertOptions(json.RawMessage(body), writableImages); err == nil {
			t.Errorf("%s was accepted as an options object", body)
		}
	}
}

func TestTheMediaToolsAreUnavailableWithoutTheirEngine(t *testing.T) {
	none := &tools.Media{Engines: noEngines{}}

	if got := tools.ImageTools(nil, none); len(got) != 0 {
		t.Errorf("ImageTools returned %d tools with no libvips", len(got))
	}

	all := &tools.Media{Engines: everyEngine{}}

	if got := tools.ImageTools(nil, all); len(got) == 0 {
		t.Error("ImageTools returned nothing with libvips present")
	}
}

type noEngines struct{}

func (noEngines) Path(string) (string, bool) { return "", false }
func (noEngines) Has(string) bool            { return false }

type everyEngine struct{}

func (everyEngine) Path(name string) (string, bool) { return "/usr/bin/" + name, true }
func (everyEngine) Has(string) bool                 { return true }

func TestEveryMediaToolHasAnAbilityAndATimeout(t *testing.T) {
	all := &tools.Media{Engines: everyEngine{}}

	registered := tools.ImageTools(nil, all)
	if len(registered) == 0 {
		t.Fatal("no media tools were built, so this test proved nothing")
	}

	for _, tool := range registered {
		if tool.Name() == "" {
			t.Error("a tool has no name")
		}

		if tool.Ability() == "" {
			t.Errorf("%s has no ability, so any key could use it", tool.Name())
		}

		if tool.Timeout() <= 0 {
			t.Errorf("%s has no timeout", tool.Name())
		}
	}
}
