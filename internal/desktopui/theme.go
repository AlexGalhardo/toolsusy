// Package desktopui implements Transylo's native Go desktop UI with MyGo
// (github.com/egoist/mygo/ui), following the approved Cobalt + Route design
// system (design/v1).
package desktopui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Palette holds the concrete Cobalt + Route hex tokens for one appearance mode
// (dark or light), matching design/v1/ds.py.
type Palette struct {
	Name       string
	Dark       bool
	Bg         string
	Side       string
	Surface    string
	Raised     string
	Line       string
	Field      string
	Text       string
	Muted      string
	Dim        string
	Accent     string
	AccentSoft string
	OnAccent   string
	Ok         string
	OkSoft     string
	Warn       string
	WarnSoft   string
	Danger     string
	DangerSoft string
}

// DarkPalette is the approved A. Cobalt + Route dark theme (design/v1/ds.py).
var DarkPalette = Palette{
	Name:       "dark",
	Dark:       true,
	Bg:         "#111215",
	Side:       "#0c0d0f",
	Surface:    "#181a1f",
	Raised:     "#22252c",
	Line:       "#2c3038",
	Field:      "#6e7686",
	Text:       "#f1f2f4",
	Muted:      "#abb2be",
	Dim:        "#919aa9",
	Accent:     "#86abff",
	AccentSoft: "#1a2644",
	OnAccent:   "#0a1430",
	Ok:         "#58d391",
	OkSoft:     "#122a1e",
	Warn:       "#e8b552",
	WarnSoft:   "#2d2411",
	Danger:     "#ff8f86",
	DangerSoft: "#351b1b",
}

// LightPalette is the approved A. Cobalt + Route light theme (design/v1/ds.py).
var LightPalette = Palette{
	Name:       "light",
	Dark:       false,
	Bg:         "#f6f5f1",
	Side:       "#eeece6",
	Surface:    "#ffffff",
	Raised:     "#ecebe5",
	Line:       "#dcdad2",
	Field:      "#85827a",
	Text:       "#17181c",
	Muted:      "#4d515a",
	Dim:        "#5c6069",
	Accent:     "#2450c4",
	AccentSoft: "#e3eafb",
	OnAccent:   "#ffffff",
	Ok:         "#166b39",
	OkSoft:     "#e2f1e7",
	Warn:       "#7f5100",
	WarnSoft:   "#f9efd6",
	Danger:     "#b3231d",
	DangerSoft: "#fbe8e6",
}

// PaletteFor returns the dark or light Cobalt + Route token set.
func PaletteFor(dark bool) Palette {
	if dark {
		return DarkPalette
	}

	return LightPalette
}

// Adaptive colors resolve automatically against the window's active MyGo theme
// (LightTheme vs DarkTheme), so toggling appearance repaints cleanly with zero
// widget rebuilds.
var (
	colorBg         = s.LightDark(s.Hex(LightPalette.Bg), s.Hex(DarkPalette.Bg))
	colorSide       = s.LightDark(s.Hex(LightPalette.Side), s.Hex(DarkPalette.Side))
	colorSurface    = s.LightDark(s.Hex(LightPalette.Surface), s.Hex(DarkPalette.Surface))
	colorRaised     = s.LightDark(s.Hex(LightPalette.Raised), s.Hex(DarkPalette.Raised))
	colorLine       = s.LightDark(s.Hex(LightPalette.Line), s.Hex(DarkPalette.Line))
	colorField      = s.LightDark(s.Hex(LightPalette.Field), s.Hex(DarkPalette.Field))
	colorText       = s.LightDark(s.Hex(LightPalette.Text), s.Hex(DarkPalette.Text))
	colorMuted      = s.LightDark(s.Hex(LightPalette.Muted), s.Hex(DarkPalette.Muted))
	colorDim        = s.LightDark(s.Hex(LightPalette.Dim), s.Hex(DarkPalette.Dim))
	colorAccent     = s.LightDark(s.Hex(LightPalette.Accent), s.Hex(DarkPalette.Accent))
	colorAccentSoft = s.LightDark(s.Hex(LightPalette.AccentSoft), s.Hex(DarkPalette.AccentSoft))
	colorOnAccent   = s.LightDark(s.Hex(LightPalette.OnAccent), s.Hex(DarkPalette.OnAccent))
	colorOk         = s.LightDark(s.Hex(LightPalette.Ok), s.Hex(DarkPalette.Ok))
	colorOkSoft     = s.LightDark(s.Hex(LightPalette.OkSoft), s.Hex(DarkPalette.OkSoft))
	colorWarn       = s.LightDark(s.Hex(LightPalette.Warn), s.Hex(DarkPalette.Warn))
	colorWarnSoft   = s.LightDark(s.Hex(LightPalette.WarnSoft), s.Hex(DarkPalette.WarnSoft))
	colorDanger     = s.LightDark(s.Hex(LightPalette.Danger), s.Hex(DarkPalette.Danger))
	colorDangerSoft = s.LightDark(s.Hex(LightPalette.DangerSoft), s.Hex(DarkPalette.DangerSoft))
)

// ThemeFor returns the MyGo *ui.Theme for dark or light Cobalt + Route mode.
func ThemeFor(dark bool) *ui.Theme {
	if dark {
		return DarkTheme()
	}

	return LightTheme()
}

// DarkTheme builds the Cobalt + Route dark MyGo theme.
func DarkTheme() *ui.Theme {
	return buildTheme(DarkPalette)
}

// LightTheme builds the Cobalt + Route light MyGo theme.
func LightTheme() *ui.Theme {
	return buildTheme(LightPalette)
}

func buildTheme(p Palette) *ui.Theme {
	acc := s.Hex(p.Accent)
	raised := s.Hex(p.Raised)

	var accHover, accPressed, surfHover, surfPressed s.Color
	if p.Dark {
		accHover = acc.Mix(s.Hex("#ffffff"), 0.12)
		accPressed = acc.Mix(s.Hex("#000000"), 0.14)
		surfHover = raised.Mix(s.Hex("#ffffff"), 0.06)
		surfPressed = raised.Mix(s.Hex("#ffffff"), 0.12)
	} else {
		accHover = acc.Mix(s.Hex("#000000"), 0.10)
		accPressed = acc.Mix(s.Hex("#000000"), 0.20)
		surfHover = raised.Mix(s.Hex("#000000"), 0.05)
		surfPressed = raised.Mix(s.Hex("#000000"), 0.10)
	}

	return &ui.Theme{
		Dark:              p.Dark,
		Background:        s.Hex(p.Bg),
		Surface:           s.Hex(p.Surface),
		SurfaceHover:      surfHover,
		SurfacePressed:    surfPressed,
		Border:            s.Hex(p.Line),
		BorderStrong:      s.Hex(p.Field),
		Text:              s.Hex(p.Text),
		TextMuted:         s.Hex(p.Muted),
		Accent:            acc,
		AccentHover:       accHover,
		AccentPressed:     accPressed,
		AccentText:        s.Hex(p.OnAccent),
		InactiveAccent:    s.Hex(p.Dim),
		Danger:            s.Hex(p.Danger),
		Warning:           s.Hex(p.Warn),
		Success:           s.Hex(p.Ok),
		Selection:         s.Hex(p.AccentSoft),
		Focus:             acc,
		FocusRingWidth:    2,
		FocusRingOffset:   1,
		Scrollbar:         s.Hex(p.Field),
		ScrollbarWidth:    6,
		Inverse:           s.Hex(p.Text),
		InverseText:       s.Hex(p.Bg),
		MenuHighlight:     s.Hex(p.AccentSoft),
		MenuHighlightText: s.Hex(p.Text),
		Radius:            7,
		FontSize:          14,
		Font:              "Inter, Segoe UI, sans-serif",
		Spacing:           4,
	}
}

// ContrastRatio returns the WCAG 2.2 contrast ratio between two #RRGGBB hex colors.
func ContrastRatio(hexA, hexB string) (float64, error) {
	l1, err := relativeLuminance(hexA)
	if err != nil {
		return 0, err
	}

	l2, err := relativeLuminance(hexB)
	if err != nil {
		return 0, err
	}

	if l1 < l2 {
		l1, l2 = l2, l1
	}

	return (l1 + 0.05) / (l2 + 0.05), nil
}

func relativeLuminance(hex string) (float64, error) {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return 0, fmt.Errorf("desktopui: invalid hex color %q", hex)
	}

	r, err := strconv.ParseUint(h[0:2], 16, 8)
	if err != nil {
		return 0, fmt.Errorf("desktopui: parse red channel %q: %w", hex, err)
	}

	g, err := strconv.ParseUint(h[2:4], 16, 8)
	if err != nil {
		return 0, fmt.Errorf("desktopui: parse green channel %q: %w", hex, err)
	}

	b, err := strconv.ParseUint(h[4:6], 16, 8)
	if err != nil {
		return 0, fmt.Errorf("desktopui: parse blue channel %q: %w", hex, err)
	}

	return 0.2126*linearize(float64(r)/255.0) +
		0.7152*linearize(float64(g)/255.0) +
		0.0722*linearize(float64(b)/255.0), nil
}

func linearize(c float64) float64 {
	if c <= 0.03928 {
		return c / 12.92
	}

	return math.Pow((c+0.055)/1.055, 2.4)
}
