package desktopui

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed fonts/*
var embeddedFontsFS embed.FS

var (
	fontsOnce  sync.Once
	fontsCount int
	fontsErr   error
)

// RegisterFonts loads any TrueType/OpenType font files bundled in
// internal/desktopui/fonts into MyGo via ui.RegisterFont. It is safe to call
// repeatedly; when no font binaries are bundled, MyGo cleanly falls back to
// the platform font stack configured in theme.go and components.go.
func RegisterFonts() (int, error) {
	fontsOnce.Do(func() {
		fontsCount, fontsErr = registerFontsFromFS(embeddedFontsFS, ui.RegisterFont)
	})

	return fontsCount, fontsErr
}

func registerFontsFromFS(fsys fs.FS, register func(data []byte, family string) error) (int, error) {
	if register == nil {
		return 0, errors.New("desktopui: font register function is nil")
	}

	var paths []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		switch strings.ToLower(path.Ext(p)) {
		case ".ttf", ".otf", ".ttc":
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("desktopui: scan embedded fonts: %w", err)
	}

	slices.Sort(paths)

	var (
		loaded int
		errs   []error
	)

	for _, p := range paths {
		raw, readErr := fs.ReadFile(fsys, p)
		if readErr != nil {
			errs = append(errs, fmt.Errorf("desktopui: read font %s: %w", p, readErr))
			continue
		}
		family := fontFamilyForFilename(path.Base(p))
		if regErr := register(raw, family); regErr != nil {
			errs = append(errs, fmt.Errorf("desktopui: register font %s: %w", p, regErr))
			continue
		}
		loaded++
	}

	return loaded, errors.Join(errs...)
}

// fontFamilyForFilename maps standard OFL Inter and Liberation Mono filenames
// onto the family names used by theme.go and components.go. Unknown filenames
// pass "" so MyGo uses the font's embedded family name.
func fontFamilyForFilename(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasPrefix(lower, "inter"):
		return "Inter"
	case strings.Contains(lower, "liberation") && strings.Contains(lower, "mono"):
		return "Liberation Mono"
	default:
		return ""
	}
}
