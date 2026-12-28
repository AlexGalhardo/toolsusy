package desktopui

import (
	"errors"
	"testing"
	"testing/fstest"

	"github.com/egoist/mygo/ui"
)

func TestRegisterFontsSafeFallback(t *testing.T) {
	_, err := RegisterFonts()
	if err != nil {
		t.Fatalf("RegisterFonts returned unexpected error: %v", err)
	}
}

func TestRegisterFontsFromFSFiltersAndMapsFamilies(t *testing.T) {
	fsys := fstest.MapFS{
		"fonts/README.txt":              &fstest.MapFile{Data: []byte("readme")},
		"fonts/OFL-inter.txt":           &fstest.MapFile{Data: []byte("OFL")},
		"fonts/Inter-Regular.ttf":       &fstest.MapFile{Data: []byte("fake-inter")},
		"fonts/LiberationMono-Bold.otf": &fstest.MapFile{Data: []byte("fake-libmono")},
		"fonts/CustomFont.ttf":          &fstest.MapFile{Data: []byte("fake-custom")},
	}

	got := map[string]int{}
	n, err := registerFontsFromFS(fsys, func(data []byte, family string) error {
		if len(data) == 0 {
			return errors.New("empty data")
		}
		got[family]++
		return nil
	})
	if err != nil {
		t.Fatalf("registerFontsFromFS: %v", err)
	}
	if n != 3 {
		t.Fatalf("registered %d fonts, want 3", n)
	}
	if got["Inter"] != 1 || got["Liberation Mono"] != 1 || got[""] != 1 {
		t.Errorf("unexpected family mapping: %+v", got)
	}
}

func TestRegisterFontsRejectsCorruptFontData(t *testing.T) {
	if err := ui.RegisterFont([]byte("not a valid font"), "InvalidTestFont"); err == nil {
		t.Fatal("expected ui.RegisterFont to reject invalid font bytes")
	}
}
