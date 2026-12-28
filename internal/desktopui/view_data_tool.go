package desktopui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) dataToolView() {
	a.pageHeader(
		"Developer tools  /  JSON, YAML, CSV & XML",
		"Format, validate and convert data",
		"Pretty-prints, minifies, validates and converts JSON, YAML, CSV and XML. Nothing leaves this computer.",
		func() {
			OfflineBadge(false)
		},
	)

	// Controls bar: From -> To selectors, Indent, Sort keys, live Validation badge
	ui.Row().Style(
		stylePanel,
		s.Width(s.Fill),
		s.Padding(10, 14),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(12),
		s.Wrap(true),
		s.NoShrink(true),
	).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text("From").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
				ui.Select(a.DataFrom, DataFormats).Label("Source format").Style(s.Width(86))
			})
			ui.Icon(iconArrowRight).Style(s.Width(14), s.Height(14), s.TextColor(colorAccent))
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text("To").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
				ui.Select(a.DataTo, DataFormats).Label("Target format").Style(s.Width(86))
			})

			ui.Segmented(a.DataIndentIdx, "2 spaces", "4 spaces", "Minified").Label("Indent mode")
			ui.Switch(a.DataSortKeys, "Sort keys")
		})

		// Live validation badge (icon + words, never color alone)
		ui.Dynamic(func() {
			res := a.CurrentDataResult()
			if res.Valid {
				StateTag(res.Summary, ToneOk, iconCircleCheck)
			} else {
				StateTag(res.Summary, ToneDanger, iconCircleAlert)
			}
		})
	})

	// Split editor pane: Input on left, Formatted/Converted Result on right
	ui.Row().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Gap(14),
		s.Align(s.Stretch),
	).Children(func() {
		// Left: Input editor
		ui.Column().Style(
			stylePanel,
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Background(colorBg),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(8, 12),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(colorLine),
				s.Justify(s.SpaceBetween),
				s.Align(s.Center),
			).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(a.DataFrom).Style(styleMono, s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text("Input").Style(s.FontSize(12), s.TextColor(colorDim))
				})
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ActionButton("Sample", iconSparkles, "quiet", func() {
						a.DataFrom.Set(string(DataJSON))
						a.DataInput.Set(DefaultSampleJSON)
						a.DataNotice.Set("")
					})
					ActionButton("Paste", iconCopy, "quiet", func() {
						if clip := ui.Current().Clipboard().Text(); clip != "" {
							a.DataInput.Set(clip)
							a.DataNotice.Set("")
						}
					})
					ActionButton("Clear", iconTrash, "quiet", func() {
						a.DataInput.Set("")
						a.DataNotice.Set("")
					})
				})
			})

			ui.TextArea(a.DataInput).
				Placeholder("Paste or type JSON, YAML, CSV, or XML here...").
				Label("Data input").
				Style(
					s.Grow(1),
					s.Width(s.Fill),
					s.MinHeight(180),
					styleMono,
					s.FontSize(13),
					s.Padding(12),
					s.Background(colorBg),
					s.BorderWidth(0),
					s.TextColor(colorText),
				)
		})

		// Right: Result preview
		ui.Column().Style(
			stylePanel,
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Background(colorBg),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(8, 12),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(colorLine),
				s.Justify(s.SpaceBetween),
				s.Align(s.Center),
			).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text("Result").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ReactiveRouteBadge("", func() string { return a.DataTo.Get() }, false)
				})
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return a.DataNotice.Get() != "" }, func() {
						ui.Text(a.DataNotice).Style(s.FontSize(12), s.TextColor(colorOk))
					})
					ActionButton("Copy output", iconCopy, "quiet", func() {
						res := a.peekDataResult()
						if res.Valid && res.Output != "" {
							ui.Current().WriteClipboard(res.Output)
							a.DataNotice.Set("Copied")
						}
					})
					ActionButton("Save", iconDownload, "secondary", a.SaveDataOutputAsync)
				})
			})

			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					res := a.CurrentDataResult()
					if !res.Valid {
						ui.Column().Style(
							s.Width(s.Fill),
							s.Padding(36),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Gap(10),
						).Children(func() {
							ui.Icon(iconBraces).Style(s.Width(28), s.Height(28), s.TextColor(colorDim))
							ui.Text("Nothing to show until the input is valid").Style(s.FontSize(14), s.TextColor(colorMuted))
						})
						return
					}
					if strings.TrimSpace(res.Output) == "" {
						ui.Column().Style(s.Width(s.Fill), s.Padding(36), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text("Type or paste data on the left to format or convert.").Style(s.FontSize(13), s.TextColor(colorDim))
						})
						return
					}

					ui.Text(res.Output).Selectable().Style(
						styleMono,
						s.FontSize(13),
						s.TextColor(colorText),
						s.Padding(12),
						s.LineHeight(1.45),
					)
				})
			})
		})
	})

	// What the output could not keep, and the choice about formulas.
	ui.Dynamic(func() {
		res := a.CurrentDataResult()
		if len(res.Warnings) == 0 && res.Formulas == 0 {
			return
		}

		ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(10, 16), s.Gap(6), s.NoShrink(true)).Children(func() {
			for _, warning := range res.Warnings {
				StateTag(warning, ToneWarn, iconCircleAlert)
			}

			if res.Formulas > 0 {
				StateTag(fmt.Sprintf("Cells that a spreadsheet would run as a formula: %d", res.Formulas),
					ToneWarn, iconCircleAlert)
				ui.Switch(a.DataSafeCSV, "Safe for spreadsheets: add an apostrophe to those cells")
			}
		})
	})

	// Error banner at bottom when invalid (matches design/v1/screens_pages.py screen 42)
	ui.Dynamic(func() {
		res := a.CurrentDataResult()
		if res.Valid {
			return
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(12, 16),
			s.Radius(10),
			s.Background(colorDangerSoft),
			s.BorderWidth(1),
			s.BorderColor(colorDanger),
			s.Align(s.Center),
			s.Gap(12),
			s.NoShrink(true),
		).Role(ui.RoleAlert).Children(func() {
			ui.Icon(iconCircleAlert).Style(s.Width(18), s.Height(18), s.TextColor(colorDanger), s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(res.Summary).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
				detail := res.Detail
				if res.Line > 0 {
					detail = fmt.Sprintf("Line %d, column %d — %s", res.Line, res.Column, res.Detail)
				}
				ui.Text(detail).Style(s.FontSize(12), s.TextColor(colorMuted))
			})
		})
	})
}
