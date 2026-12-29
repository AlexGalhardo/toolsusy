package desktopui

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/AlexGalhardo/transylo/app/catalog"
)

// pipelineEntries are the catalogue tools the conversion pipeline runs.
func pipelineEntries() []ToolEntry {
	return slices.DeleteFunc(LoadCatalog(), func(e ToolEntry) bool { return e.Client })
}

func TestEveryPipelineToolIsDescribed(t *testing.T) {
	for _, e := range pipelineEntries() {
		if ownScreens[e.Name] != "" {
			if len(enginesOf(e.Name)) == 0 {
				t.Errorf("%s: no engines declared", e.Name)
			}

			continue
		}

		if _, ok := toolSpecs[e.Name]; !ok {
			t.Errorf("%s is in the catalogue and has no desktop screen", e.Name)
		}
	}

	for name := range toolSpecs {
		entry, ok := catalog.Find(name)
		if !ok || entry.Client {
			t.Errorf("%s has a desktop screen and is not a pipeline tool of the catalogue", name)
		}
	}
}

func TestOptionFieldsFollowTheToolDefinitionAndAreLabelled(t *testing.T) {
	for name, spec := range toolSpecs {
		fields := optionFields(spec)

		if spec.options == nil {
			t.Errorf("%s: no option type", name)
			continue
		}

		for key := range spec.choices {
			if !slices.ContainsFunc(fields, func(f optionField) bool { return f.key == key }) {
				t.Errorf("%s: choices for %q, which the option type does not have", name, key)
			}
		}

		for key := range spec.defaults {
			if !slices.ContainsFunc(fields, func(f optionField) bool { return f.key == key }) {
				t.Errorf("%s: a default for %q, which the option type does not have", name, key)
			}
		}

		for _, f := range fields {
			if _, ok := lookupOption(LocaleEN, name, f.key, ""); !ok {
				t.Errorf("%s: option %q has no label", name, f.key)
			}

			seen := map[string]string{}
			for _, choice := range f.choices {
				for _, loc := range SupportedLocales {
					label := choiceLabel(loc, f.key, choice)
					id := string(loc) + label
					if other, dup := seen[id]; dup {
						t.Errorf("%s.%s: choices %q and %q share the label %q", name, f.key, other, choice, label)
					}
					seen[id] = choice
				}
			}
		}
	}
}

func TestDefaultOptionsDecodeIntoTheToolDefinition(t *testing.T) {
	for name, spec := range toolSpecs {
		form := newOptionForm(spec)
		// A field with no sensible default is left for the person to fill.
		raw, err := form.encode(LocaleEN, name, false)
		if err != nil {
			t.Errorf("%s: encode the defaults: %v", name, err)
			continue
		}

		target := reflect.New(reflect.TypeOf(spec.options)).Interface()
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()

		if err := decoder.Decode(target); err != nil {
			t.Errorf("%s: %s does not decode: %v", name, raw, err)
		}
	}
}

func TestOptionFormBuildsTypedJSON(t *testing.T) {
	encode := func(t *testing.T, tool string, set map[string]string, on ...string) (map[string]any, error) {
		t.Helper()

		form := newOptionForm(toolSpecs[tool])
		for key, value := range set {
			form.text[key].Set(value)
		}
		for _, key := range on {
			form.flags[key].Set(true)
		}

		raw, err := form.encode(LocaleEN, tool, true)
		if err != nil {
			return nil, err
		}

		out := map[string]any{}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}

		return out, nil
	}

	got, err := encode(t, "video-clip", map[string]string{
		"crop.width": "640", "crop.height": "360", "start_seconds": "1.5",
	}, "frame_accurate")
	if err != nil {
		t.Fatalf("video-clip: %v", err)
	}
	crop, ok := got["crop"].(map[string]any)
	if !ok || crop["width"] != float64(640) || got["start_seconds"] != 1.5 || got["frame_accurate"] != true {
		t.Errorf("video-clip options = %v", got)
	}

	got, err = encode(t, "pdf-split", map[string]string{"mode": "ranges", "ranges": "1-3\n\n5\n"})
	if err != nil {
		t.Fatalf("pdf-split: %v", err)
	}
	if ranges, _ := got["ranges"].([]any); len(ranges) != 2 || ranges[0] != "1-3" || ranges[1] != "5" {
		t.Errorf("pdf-split ranges = %v", got["ranges"])
	}

	got, err = encode(t, "pdf-forms", map[string]string{"action": "fill", "values": "name=Ada\ncity=a=b"})
	if err != nil {
		t.Fatalf("pdf-forms: %v", err)
	}
	values, _ := got["values"].([]any)
	if len(values) != 2 || values[1].(map[string]any)["value"] != "a=b" {
		t.Errorf("pdf-forms values = %v", got["values"])
	}

	got, err = encode(t, "pdf-ocr", nil, "languages/por")
	if err != nil {
		t.Fatalf("pdf-ocr: %v", err)
	}
	if langs, _ := got["languages"].([]any); len(langs) != 2 {
		t.Errorf("pdf-ocr languages = %v", got["languages"])
	}

	got, err = encode(t, "pdf-rotate", map[string]string{"degrees": "270"})
	if err != nil || got["degrees"] != float64(270) {
		t.Errorf("pdf-rotate = %v, %v", got, err)
	}

	for name, tc := range map[string]struct {
		tool, key, value, want string
	}{
		"not a number":  {"pdf-to-image", "dpi", "abc", "must be a number"},
		"above the max": {"pdf-to-image", "dpi", "5000", "between"},
		"fraction":      {"pdf-to-image", "dpi", "72.5", "whole number"},
		"too long":      {"archive-create", "name", strings.Repeat("a", 65), "too long"},
		"required":      {"pdf-unlock", "password", "", "required"},
		"bad pair":      {"pdf-forms", "values", "no separator", "name=value"},
		"infinite":      {"pdf-crop", "left", "Inf", "must be a number"},
		"not a number!": {"pdf-crop", "left", "NaN", "must be a number"},
	} {
		if _, err := encode(t, tc.tool, map[string]string{tc.key: tc.value}); err == nil ||
			!strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want it to contain %q", name, err, tc.want)
		}
	}
}
