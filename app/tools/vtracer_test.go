package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AlexGalhardo/vukem/database"
	"github.com/AlexGalhardo/vukem/schema"
	"github.com/AlexGalhardo/vukem/signed"
	"github.com/AlexGalhardo/vukem/storage"
	"github.com/AlexGalhardo/vukem/ulid"

	"github.com/AlexGalhardo/toolsusy/app/abilities"
	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/database/migrations"
	"github.com/AlexGalhardo/toolsusy/internal/detect"
	"github.com/AlexGalhardo/toolsusy/internal/engine"
	"github.com/AlexGalhardo/toolsusy/internal/files"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
	"github.com/AlexGalhardo/toolsusy/internal/vtracer"
)

func TestImageToSVGOptionsNormaliseValidAndInvalidValues(t *testing.T) {
	t.Parallel()

	// Zero value uses defaults and is valid.
	got, err := (ImageToSVGOptions{}).Normalise()
	if err != nil {
		t.Fatalf("empty options refused: %v", err)
	}

	if got != (ImageToSVGOptions{}) {
		t.Errorf("empty options changed: %+v", got)
	}

	// Mixed case and surrounding whitespace are normalised.
	got, err = (ImageToSVGOptions{
		Preset:         "  Photo ",
		Mode:           " Spline ",
		Hierarchical:   " Cutout ",
		FilterSpeckle:  128,
		ColorPrecision: 8,
		GradientStep:   255,
		MaxColors:      256,
	}).Normalise()
	if err != nil {
		t.Fatalf("valid options refused: %v", err)
	}

	if got.Preset != "photo" || got.Mode != "spline" || got.Hierarchical != "cutout" {
		t.Errorf("strings not normalised: %+v", got)
	}

	invalid := []struct {
		name string
		opts ImageToSVGOptions
	}{
		{"unknown preset", ImageToSVGOptions{Preset: "watercolor"}},
		{"unknown mode", ImageToSVGOptions{Mode: "bezier"}},
		{"unknown hierarchical", ImageToSVGOptions{Hierarchical: "nested"}},
		{"negative filter_speckle", ImageToSVGOptions{FilterSpeckle: -1}},
		{"filter_speckle above max", ImageToSVGOptions{FilterSpeckle: 129}},
		{"negative color_precision", ImageToSVGOptions{ColorPrecision: -1}},
		{"color_precision above max", ImageToSVGOptions{ColorPrecision: 9}},
		{"negative gradient_step", ImageToSVGOptions{GradientStep: -1}},
		{"gradient_step above max", ImageToSVGOptions{GradientStep: 256}},
		{"negative max_colors", ImageToSVGOptions{MaxColors: -1}},
		{"max_colors above max", ImageToSVGOptions{MaxColors: 257}},
	}

	for _, c := range invalid {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if _, err := c.opts.Normalise(); err == nil {
				t.Errorf("%s (%+v) was accepted", c.name, c.opts)
			}
		})
	}
}

func TestImageToSVGValidateOptionsAndMetadata(t *testing.T) {
	t.Parallel()

	tool := NewImageToSVG(nil, vtracer.Engine{})

	if tool.Name() != NameImageVectorize {
		t.Errorf("Name() = %q, want %q", tool.Name(), NameImageVectorize)
	}

	if tool.Ability() != abilities.ImageConvert {
		t.Errorf("Ability() = %q, want %q", tool.Ability(), abilities.ImageConvert)
	}

	if tool.Timeout() <= vtracer.TraceTimeout {
		t.Errorf("Timeout() = %v, want > %v", tool.Timeout(), vtracer.TraceTimeout)
	}

	if !slices.Equal(tool.Accepted(), vtracer.AcceptedMIMEs()) {
		t.Errorf("Accepted() = %v, want %v", tool.Accepted(), vtracer.AcceptedMIMEs())
	}

	// Empty payload is accepted.
	if _, err := tool.ValidateOptions(nil); err != nil {
		t.Fatalf("empty options rejected: %v", err)
	}

	// Normalised JSON round-trips.
	raw, err := tool.ValidateOptions(json.RawMessage(`{"preset":"POSTER","mode":"POLYGON","filter_speckle":4}`))
	if err != nil {
		t.Fatalf("valid options rejected: %v", err)
	}

	var decoded ImageToSVGOptions
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal normalised options: %v", err)
	}

	if decoded.Preset != "poster" || decoded.Mode != "polygon" || decoded.FilterSpeckle != 4 {
		t.Errorf("decoded = %+v", decoded)
	}

	// Non-object JSON and out-of-range fields are refused.
	for _, bad := range []string{`"not an object"`, `{"preset":"nope"}`, `{"max_colors":999}`} {
		if _, err := tool.ValidateOptions(json.RawMessage(bad)); err == nil {
			t.Errorf("ValidateOptions(%s) succeeded, want error", bad)
		}
	}
}

func TestImageToSVGValidateTagsMatchInternalVTracerBounds(t *testing.T) {
	t.Parallel()

	typ := reflect.TypeFor[ImageToSVGOptions]()

	cases := []struct {
		jsonField string
		wantMax   int
		makeOpt   func(v int) vtracer.Options
	}{
		{"filter_speckle", 128, func(v int) vtracer.Options { return vtracer.Options{FilterSpeckle: v} }},
		{"color_precision", 8, func(v int) vtracer.Options { return vtracer.Options{ColorPrecision: v} }},
		{"gradient_step", 255, func(v int) vtracer.Options { return vtracer.Options{GradientStep: v} }},
		{"max_colors", 256, func(v int) vtracer.Options { return vtracer.Options{MaxColors: v} }},
	}

	for _, c := range cases {
		t.Run(c.jsonField, func(t *testing.T) {
			t.Parallel()

			gotMax, ok := readValidateInt(typ, c.jsonField, "max")
			if !ok {
				t.Fatalf("field %s has no max= validate tag", c.jsonField)
			}

			if gotMax != c.wantMax {
				t.Errorf("field %s validate max=%d, want %d", c.jsonField, gotMax, c.wantMax)
			}

			if _, err := c.makeOpt(gotMax).Args("in.png", "out.svg"); err != nil {
				t.Errorf("vtracer.Options rejected tag max %d: %v", gotMax, err)
			}

			if _, err := c.makeOpt(gotMax+1).Args("in.png", "out.svg"); err == nil {
				t.Errorf("vtracer.Options accepted %d (above tag max %d)", gotMax+1, gotMax)
			}
		})
	}
}

func readValidateInt(structure reflect.Type, jsonName, rule string) (int, bool) {
	for field := range structure.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name != jsonName {
			continue
		}

		for part := range strings.SplitSeq(field.Tag.Get("validate"), ",") {
			value, found := strings.CutPrefix(strings.TrimSpace(part), rule+"=")
			if !found {
				continue
			}

			n, err := strconv.Atoi(value)
			if err != nil {
				return 0, false
			}

			return n, true
		}

		return 0, false
	}

	return 0, false
}

type fakeVTracerRunner struct {
	run func(ctx context.Context, cmd engine.Command) (engine.Result, error)
}

func (f fakeVTracerRunner) Run(ctx context.Context, cmd engine.Command) (engine.Result, error) {
	return f.run(ctx, cmd)
}

func newVTracerFileStore(t *testing.T) (*files.Store, string) {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "vtracer.db")

	db, err := database.Open(t.Context(), "sqlite:"+dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	t.Cleanup(func() { _ = db.Close() })

	m, err := schema.NewMigrator(db, migrations.All())
	if err != nil {
		t.Fatalf("migrator: %v", err)
	}

	if _, err := m.Up(t.Context()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	store, err := files.New(files.Options{
		DB:      db,
		Disk:    storage.NewMemory(""),
		IDs:     ulid.NewGenerator(),
		Signer:  signed.New(bytes.Repeat([]byte{0x42}, 32)),
		BaseURL: "https://tools.example.com",
		TTL:     time.Hour,
		Now:     func() time.Time { return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("files.New: %v", err)
	}

	convID := ulid.NewGenerator().New()

	_, err = store.Put(t.Context(), files.Incoming{
		UserID:       "user-1",
		ConversionID: convID,
		Role:         models.FileInput,
		Name:         "logo.png",
		Kind:         detect.Kind{MIME: "image/png", Extension: ".png", Label: "a PNG image"},
	}, bytes.NewReader([]byte("\x89PNG\r\n\x1a\nfakepng")))
	if err != nil {
		t.Fatalf("store input: %v", err)
	}

	return store, convID
}

func TestImageToSVGRunClassifiesEngineErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		runner    func(ctx context.Context, cmd engine.Command) (engine.Result, error)
		wantType  jobs.ErrorType
		wantRetry bool
	}{
		{
			name: "engine timeout",
			runner: func(context.Context, engine.Command) (engine.Result, error) {
				return engine.Result{}, engine.ErrTimeout
			},
			wantType:  jobs.Timeout,
			wantRetry: true,
		},
		{
			name: "no output file produced",
			runner: func(context.Context, engine.Command) (engine.Result, error) {
				// Succeeds without creating the output SVG -> vtracer.ErrNoOutput.
				return engine.Result{}, nil
			},
			wantType:  jobs.EngineFailure,
			wantRetry: false,
		},
		{
			name: "invalid svg output",
			runner: func(_ context.Context, cmd engine.Command) (engine.Result, error) {
				outPath := outputArg(cmd.Args)
				if err := os.WriteFile(outPath, []byte("not an svg"), 0o600); err != nil {
					return engine.Result{}, err
				}

				return engine.Result{}, nil
			},
			wantType:  jobs.EngineFailure,
			wantRetry: false,
		},
		{
			name: "non-zero exit error",
			runner: func(context.Context, engine.Command) (engine.Result, error) {
				return engine.Result{}, &engine.ExitError{Code: 2, Stderr: "decode failed"}
			},
			wantType:  jobs.EngineFailure,
			wantRetry: false,
		},
		{
			name: "unexpected internal error",
			runner: func(context.Context, engine.Command) (engine.Result, error) {
				return engine.Result{}, errors.New("unexpected launcher failure")
			},
			wantType:  jobs.Internal,
			wantRetry: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			store, convID := newVTracerFileStore(t)
			dir := t.TempDir()
			bin := filepath.Join(dir, "vtracer")

			tool := NewImageToSVG(store, vtracer.Engine{
				Binary: bin,
				Runner: fakeVTracerRunner{run: c.runner},
			})

			_, err := tool.Run(t.Context(), jobs.Work{
				ConversionID: convID,
				UserID:       "user-1",
				Dir:          dir,
				Options:      json.RawMessage(`{"preset":"poster"}`),
				Report:       func(jobs.Step) error { return nil },
			})
			if err == nil {
				t.Fatal("Run succeeded, want error")
			}

			if got := jobs.Classify(err); got != c.wantType {
				t.Errorf("classified as %q, want %q (err=%v)", got, c.wantType, err)
			}

			if got := jobs.Retryable(err); got != c.wantRetry {
				t.Errorf("retryable = %v, want %v", got, c.wantRetry)
			}
		})
	}
}

func TestImageToSVGRunStoresSVGOutput(t *testing.T) {
	t.Parallel()

	store, convID := newVTracerFileStore(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "vtracer")

	const svgDoc = `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"></svg>`

	tool := NewImageToSVG(store, vtracer.Engine{
		Binary: bin,
		Runner: fakeVTracerRunner{run: func(_ context.Context, cmd engine.Command) (engine.Result, error) {
			return engine.Result{}, os.WriteFile(outputArg(cmd.Args), []byte(svgDoc), 0o600)
		}},
	})

	outcome, err := tool.Run(t.Context(), jobs.Work{
		ConversionID: convID,
		UserID:       "user-1",
		Dir:          dir,
		Options:      json.RawMessage(`{"preset":"photo","mode":"spline"}`),
		Report:       func(jobs.Step) error { return nil },
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if outcome.BytesOut != int64(len(svgDoc)) {
		t.Errorf("BytesOut = %d, want %d", outcome.BytesOut, len(svgDoc))
	}

	outputs, err := store.ForConversion(t.Context(), convID, models.FileOutput)
	if err != nil {
		t.Fatalf("ForConversion: %v", err)
	}

	if len(outputs) != 1 || outputs[0].MIME != "image/svg+xml" || outputs[0].Name != "logo.svg" {
		t.Errorf("outputs = %+v, want single logo.svg with image/svg+xml", outputs)
	}
}

func outputArg(args []string) string {
	for i := range len(args) - 1 {
		if args[i] == "--output" {
			return args[i+1]
		}
	}

	return ""
}
