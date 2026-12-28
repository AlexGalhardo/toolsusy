package desktopui

import (
	"testing"
)

func TestCobaltRoutePaletteTokens(t *testing.T) {
	if DarkPalette.Accent != "#86abff" {
		t.Fatalf("dark accent = %q, want #86abff", DarkPalette.Accent)
	}

	if LightPalette.Accent != "#2450c4" {
		t.Fatalf("light accent = %q, want #2450c4", LightPalette.Accent)
	}

	if !PaletteFor(true).Dark {
		t.Fatal("PaletteFor(true) should be dark")
	}

	if PaletteFor(false).Dark {
		t.Fatal("PaletteFor(false) should be light")
	}

	dt := ThemeFor(true)
	lt := ThemeFor(false)
	if !dt.Dark || lt.Dark {
		t.Fatalf("ThemeFor dark flags wrong: dark=%v light=%v", dt.Dark, lt.Dark)
	}
}

func TestPaletteContrastMeetsWCAGAA(t *testing.T) {
	palettes := []Palette{DarkPalette, LightPalette}

	for _, p := range palettes {
		t.Run(p.Name, func(t *testing.T) {
			pairs := []struct {
				name   string
				fg, bg string
				min    float64
			}{
				{"text_on_bg", p.Text, p.Bg, 4.5},
				{"text_on_surface", p.Text, p.Surface, 4.5},
				{"text_on_side", p.Text, p.Side, 4.5},
				{"muted_on_bg", p.Muted, p.Bg, 4.5},
				{"muted_on_surface", p.Muted, p.Surface, 4.5},
				{"dim_on_bg", p.Dim, p.Bg, 4.5},
				{"onacc_on_acc", p.OnAccent, p.Accent, 4.5},
				{"acc_on_bg", p.Accent, p.Bg, 4.5},
				{"acc_on_soft", p.Accent, p.AccentSoft, 4.5},
				{"ok_on_oksoft", p.Ok, p.OkSoft, 4.5},
				{"warn_on_warnsoft", p.Warn, p.WarnSoft, 4.5},
				{"danger_on_dangersoft", p.Danger, p.DangerSoft, 4.5},
			}

			for _, tc := range pairs {
				ratio, err := ContrastRatio(tc.fg, tc.bg)
				if err != nil {
					t.Fatalf("%s: %v", tc.name, err)
				}

				if ratio < tc.min {
					t.Errorf("%s (%s on %s): contrast %.2f < %.1f", tc.name, tc.fg, tc.bg, ratio, tc.min)
				}
			}
		})
	}
}
