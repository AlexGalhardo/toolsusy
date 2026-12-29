package desktopui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/app/licenses"
)

func (a *App) licensesView() {
	project := licenses.Project()
	copyleft := licenses.Copyleft()
	all := licenses.Components()

	a.pageHeader(
		a.t("licenses.crumb"),
		a.t("licenses.title"),
		a.t("licenses.subtitle"),
		nil,
	)

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(880), s.Gap(16), s.Padding(0, 0, 24, 0)).Children(func() {
			// Transylo's own licence + copyleft notice card.
			ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(18, 20), s.Gap(10)).Children(func() {
				ui.Row().
					Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)).
					Children(func() {
						ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
							ui.Text(project.Name).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(colorText))
							StateTag(project.SPDX, ToneAccent, nil)
						})
						ActionButton(a.t("licenses.open_source"), iconGlobe, "secondary", func() {
							_ = a.host.OpenURL(project.URL)
						})
					})
				ui.Text(a.t("licenses.app_note")).Style(s.FontSize(13), s.LineHeight(1.55), s.TextColor(colorMuted))

				if len(copyleft) > 0 {
					names := make([]string, 0, len(copyleft))
					for _, c := range copyleft {
						names = append(names, c.Name+" ("+c.SPDX+")")
					}

					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(10, 12),
						s.Radius(8),
						s.Background(colorWarnSoft),
						s.BorderWidth(1),
						s.BorderColor(colorWarn),
						s.Gap(10),
						s.Align(s.Start),
					).Children(func() {
						ui.Icon(iconTriAlert).Style(s.Width(16), s.Height(16), s.TextColor(colorWarn), s.NoShrink(true))
						ui.Text(a.t("licenses.copyleft_notice", strings.Join(names, ", "))).
							Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(colorText), s.Grow(1))
					})
				}
			})

			// Open-source components, engines, libraries and fonts list.
			ui.Column().Style(stylePanel, s.Width(s.Fill)).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(12, 18),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(colorLine),
					s.Justify(s.SpaceBetween),
					s.Align(s.Center),
				).Children(func() {
					ui.Text(a.t("licenses.components_heading")).
						Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text(a.t("licenses.components_count", len(all))).
						Style(styleMono, s.FontSize(11), s.TextColor(colorDim))
				})

				for i, comp := range all {
					c := comp
					rowStyle := s.Of(
						s.Width(s.Fill),
						s.Padding(12, 18),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(14),
					)
					if i > 0 {
						rowStyle = s.Of(rowStyle, s.BorderWidth(1, 0, 0, 0), s.BorderColor(colorLine))
					}

					ui.Row().Style(rowStyle).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
								ui.Text(c.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
								tone := ToneMuted
								if c.Copyleft {
									tone = ToneWarn
								}
								StateTag(c.SPDX, tone, nil)
							})
							ui.Text(c.Role).Style(s.FontSize(12), s.LineHeight(1.45), s.TextColor(colorMuted))
						})

						ui.Button("").
							Label(a.t("licenses.visit", c.Name)).
							Style(styleSecondaryBtn, s.Padding(5, 10), s.NoShrink(true)).
							OnClick(func() {
								_ = a.host.OpenURL(c.URL)
							}).
							Children(func() {
								ui.Text(a.t("licenses.website")).Style(s.FontSize(12), s.FontWeight(s.Semibold))
							})
					})
				}
			})
		})
	})
}
