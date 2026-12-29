package desktopui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Tone is the semantic state tone of a badge or message.
// State is always paired with words and an icon — never color alone.
type Tone string

// The tones a badge can take.
const (
	ToneMuted  Tone = "muted"
	ToneAccent Tone = "accent"
	ToneOk     Tone = "ok"
	ToneWarn   Tone = "warn"
	ToneDanger Tone = "danger"
)

var (
	stylePanel = s.Of(
		s.Background(colorSurface),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.Radius(10),
	)
	styleMono = s.Of(
		s.Font("Liberation Mono, Consolas, monospace"),
		s.FontFeatures("tnum"),
	)
	styleRouteBox = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(3, 8),
		s.Radius(5),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.NoShrink(true),
	)
	styleRouteInline = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(5),
		s.NoShrink(true),
	)
	styleIconBtn = s.Of(
		s.Padding(6),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.TextColor(colorMuted),
		s.Hover(s.Background(colorRaised), s.TextColor(colorText)),
	)
	styleIconBtnBordered = s.Of(
		styleIconBtn,
		s.BorderWidth(1),
		s.BorderColor(colorLine),
	)
	styleQuietBtn = s.Of(
		s.Padding(6, 12),
		s.Radius(7),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.TextColor(colorMuted),
		s.FontWeight(s.Semibold),
		s.Hover(s.Background(colorRaised), s.TextColor(colorText)),
	)
	styleSecondaryBtn = s.Of(
		s.Padding(7, 14),
		s.Radius(7),
		s.Background(colorRaised),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.TextColor(colorText),
		s.FontWeight(s.Semibold),
		s.Hover(s.BorderColor(colorField)),
	)
	styleDangerBtn = s.Of(
		s.Padding(7, 14),
		s.Radius(7),
		s.Background(colorDangerSoft),
		s.BorderWidth(1),
		s.BorderColor(colorDanger),
		s.TextColor(colorDanger),
		s.FontWeight(s.Semibold),
	)
	stylePrimaryBtn = s.Of(
		s.Padding(8, 16),
		s.Radius(7),
		s.Background(colorAccent),
		s.TextColor(colorOnAccent),
		s.FontWeight(s.Semibold),
	)
)

func toneColors(t Tone) (fg, bg s.Color) {
	switch t {
	case ToneAccent:
		return colorAccent, colorAccentSoft
	case ToneOk:
		return colorOk, colorOkSoft
	case ToneWarn:
		return colorWarn, colorWarnSoft
	case ToneDanger:
		return colorDanger, colorDangerSoft
	default:
		return colorMuted, colorRaised
	}
}

// BrandMark renders the Cobalt + Route logo tile and optional "Toolsusy" title.
func BrandMark(size float32, showLabel bool) {
	radius := size * (7.5 / 32.0)
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Box().Style(
			s.Width(size),
			s.Height(size),
			s.Radius(radius),
			s.Background(colorAccent),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
		).Children(func() {
			ui.Icon(SuzyLogoSVG).Style(
				s.Width(size*0.92),
				s.Height(size*0.92),
				s.TextColor(colorOnAccent),
			)
		})
		if showLabel {
			ui.Text("Toolsusy").Style(
				s.FontSize(max(14, size*0.64)),
				s.FontWeight(s.Bold),
				s.TextColor(colorText),
				s.NoWrap(true),
			)
		}
	})
}

// RouteBadge renders the signature format route element (e.g. PNG → WEBP).
func RouteBadge(src, dst string, boxed bool) {
	st := styleRouteInline
	if boxed {
		st = styleRouteBox
	}

	ui.Row().Style(st).Children(func() {
		if src != "" {
			ui.Text(src).Style(styleMono, s.FontSize(12), s.TextColor(colorMuted), s.NoWrap(true))
		}
		ui.Icon(iconArrowRight).Style(s.Width(12), s.Height(12), s.TextColor(colorAccent))
		ui.Text(dst).Style(styleMono, s.FontSize(12), s.TextColor(colorMuted), s.NoWrap(true))
	})
}

// ReactiveRouteBadge renders a RouteBadge whose destination updates reactively.
func ReactiveRouteBadge(src string, dst func() string, boxed bool) {
	st := styleRouteInline
	if boxed {
		st = styleRouteBox
	}

	ui.Row().Style(st).Children(func() {
		if src != "" {
			ui.Text(src).Style(styleMono, s.FontSize(12), s.TextColor(colorMuted), s.NoWrap(true))
		}
		ui.Icon(iconArrowRight).Style(s.Width(12), s.Height(12), s.TextColor(colorAccent))
		ui.Text(dst).Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.FontWeight(s.Semibold), s.NoWrap(true))
	})
}

// CoreMeter renders the second signature element: one block per CPU core, lit
// in Cobalt while working and neutral when idle.
func CoreMeter(used func() int, total int) {
	CoreMeterLabeled(used, total, Translate(LocaleEN, "common.cpu_core_meter"))
}

// CoreMeterLabeled renders CoreMeter with a localized accessible label.
func CoreMeterLabeled(used func() int, total int, label string) {
	if total < 1 {
		total = 1
	}

	// Cap visual blocks at 16 so ultra-high-core machines stay compact in the run bar.
	blocks := min(total, 16)

	ui.Row().Style(s.Gap(3), s.Align(s.Center), s.NoShrink(true)).Label(label).Children(func() {
		for i := range blocks {
			idx := i
			ui.Box().Style(
				s.Width(8),
				s.Height(16),
				s.Radius(2),
				s.Dynamic(func() s.Attr {
					u := used()
					lit := u > 0 && idx < u
					if total > blocks {
						// Scale proportionally when total > 16.
						lit = idx*total < u*blocks
					}
					if lit {
						return s.Of(s.Background(colorAccent), s.BorderWidth(0))
					}

					return s.Of(s.Background(colorRaised), s.BorderWidth(1), s.BorderColor(colorLine))
				}),
			)
		}
	})
}

// StateTag renders a semantic badge with an optional icon and text.
func StateTag(label string, tone Tone, icon *ui.SVG) {
	fg, bg := toneColors(tone)
	ui.Row().Style(
		s.Gap(5),
		s.Align(s.Center),
		s.Padding(3, 8),
		s.Radius(5),
		s.Background(bg),
		s.NoShrink(true),
	).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(12), s.Height(12), s.TextColor(fg))
		}
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fg), s.NoWrap(true))
	})
}

// EngineMissing says that a tool cannot run here, and why.
func EngineMissing(reason string) {
	EngineMissingLabeled(Translate(LocaleEN, "common.engine_missing"), reason)
}

// EngineMissingLabeled renders an EngineMissing notice with a localized badge label.
func EngineMissingLabeled(badgeLabel, reason string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), s.Radius(8), s.Background(colorRaised),
		s.BorderWidth(1), s.BorderColor(colorLine)).Children(func() {
		StateTag(badgeLabel, ToneWarn, iconLock)
		ui.Text(reason).Style(s.FontSize(12), s.TextColor(colorMuted))
	})
}

// OfflineBadge visibly indicates whether a tool runs locally offline or needs
// the internet (never color alone: icon + text).
func OfflineBadge(online bool) {
	OfflineBadgeFor(LocaleEN, online)
}

// OfflineBadgeFor renders OfflineBadge in the given locale.
func OfflineBadgeFor(loc Locale, online bool) {
	if online {
		StateTag(Translate(loc, "common.online"), ToneWarn, iconGlobe)
		return
	}

	StateTag(Translate(loc, "common.offline"), ToneMuted, iconLock)
}

func (a *App) coreMeter(used func() int, total int) {
	CoreMeterLabeled(used, total, a.t("common.cpu_core_meter"))
}

func (a *App) engineMissingFor(reason string, missing []string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), s.Radius(8), s.Background(colorRaised),
		s.BorderWidth(1), s.BorderColor(colorLine)).Children(func() {
		StateTag(a.t("common.engine_missing"), ToneWarn, iconLock)
		ui.Text(reason).Style(s.FontSize(12), s.TextColor(colorMuted))
		a.engineInstallControls(missing)
	})
}

func (a *App) offlineBadge(online bool) {
	OfflineBadgeFor(a.localePeek(), online)
}

// ActionButton renders an icon+label button matching Toolsusy's button kinds.
func ActionButton(label string, icon *ui.SVG, kind string, onClick func()) ui.Element {
	var el ui.Element

	switch kind {
	case "primary":
		el = ui.PrimaryButton("").Label(label).Style(stylePrimaryBtn)
	case "danger":
		el = ui.Button("").Label(label).Style(styleDangerBtn)
	case "quiet":
		el = ui.Button("").Label(label).Style(styleQuietBtn)
	default:
		el = ui.Button("").Label(label).Style(styleSecondaryBtn)
	}

	el.Children(func() {
		ui.Row().Style(s.Gap(7), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(15), s.Height(15))
			}
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.NoWrap(true))
		})
	})

	if onClick != nil {
		el.OnClick(onClick)
	}

	return el
}

// ReactiveActionButton renders an icon+reactive-label button.
func ReactiveActionButton(
	label func() string,
	accessibleName string,
	icon *ui.SVG,
	kind string,
	onClick func(),
) ui.Element {
	var el ui.Element

	switch kind {
	case "primary":
		el = ui.PrimaryButton("").Label(accessibleName).Style(stylePrimaryBtn)
	case "danger":
		el = ui.Button("").Label(accessibleName).Style(styleDangerBtn)
	case "quiet":
		el = ui.Button("").Label(accessibleName).Style(styleQuietBtn)
	default:
		el = ui.Button("").Label(accessibleName).Style(styleSecondaryBtn)
	}

	el.Children(func() {
		ui.Row().Style(s.Gap(7), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(15), s.Height(15))
			}
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.NoWrap(true))
		})
	})

	if onClick != nil {
		el.OnClick(onClick)
	}

	return el
}
