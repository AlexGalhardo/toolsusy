package desktopui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) localizedDataSummary(out dataTaskResult) string {
	from := string(out.key.from)
	to := string(out.key.to)
	res := out.res
	if res.Valid {
		if res.Summary == "Empty input" {
			return a.t("data.empty_input")
		}
		return a.t("data.valid_format", from)
	}
	if strings.HasPrefix(res.Summary, "Cannot write ") {
		return a.t("data.cannot_write_format", to)
	}
	if res.Line > 0 {
		return a.t("data.invalid_format_pos", from, res.Line, res.Column)
	}
	return a.t("data.invalid_format", from)
}

func (a *App) dataToolView() {
	task := a.dataTask
	follow(a, task, a.currentDataKey, computeDataTransform)

	a.pageHeader(
		a.t("data.crumb"),
		a.t("data.title"),
		a.t("data.subtitle"),
		func() {
			a.offlineBadge(false)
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
				ui.Text(a.t("data.from")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
				ui.Select(a.DataFrom, DataFormats).Label(a.t("data.source_format")).Style(s.Width(86))
			})
			ui.Icon(iconArrowRight).Style(s.Width(14), s.Height(14), s.TextColor(colorAccent))
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(a.t("data.to")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
				ui.Select(a.DataTo, DataFormats).Label(a.t("data.target_format")).Style(s.Width(86))
			})

			ui.Segmented(a.DataIndentIdx, a.t("data.indent_2"), a.t("data.indent_4"), a.t("data.indent_minified")).
				Label(a.t("data.indent_mode_label"))
			ui.Switch(a.DataSortKeys, a.t("data.sort_keys"))
		})

		// Live validation badge (icon + words, never color alone)
		ui.Dynamic(func() {
			out := task.result.Get()
			if !out.ready {
				return
			}
			summary := a.localizedDataSummary(out)
			if out.res.Valid {
				StateTag(summary, ToneOk, iconCircleCheck)
			} else {
				StateTag(summary, ToneDanger, iconCircleAlert)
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
					ui.Text(a.DataFrom).
						Style(styleMono, s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text(a.t("data.input_heading")).Style(s.FontSize(12), s.TextColor(colorDim))
					a.devNoticeText(dataToolNotice)
				})
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ActionButton(a.t("data.sample"), iconSparkles, "quiet", func() {
						a.DataFrom.Set(string(DataJSON))
						a.DataInput.Set(DefaultSampleJSON)
						a.DataNotice.Set("")
					})
					ActionButton(a.t("data.paste"), iconCopy, "quiet", func() {
						if clip := ui.Current().Clipboard().Text(); clip != "" {
							a.DataInput.Set(clip)
							a.DataNotice.Set("")
						}
					})
					ActionButton(a.t("common.clear"), iconTrash, "quiet", func() {
						a.DataInput.Set("")
						a.DataNotice.Set("")
					})
				})
			})

			ui.TextArea(a.DataInput).
				Placeholder(a.t("data.input_placeholder")).
				Label(a.t("data.input_label")).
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
					ui.Text(a.t("data.result_heading")).
						Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ReactiveRouteBadge("", func() string { return a.DataTo.Get() }, false)
				})
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return a.DataNotice.Get() != "" }, func() {
						ui.Text(a.DataNotice).Style(s.FontSize(12), s.TextColor(colorOk))
					})
					ActionButton(a.t("data.copy_output"), iconCopy, "quiet", func() {
						res := a.peekDataResult()
						if res.Valid && res.Output != "" {
							ui.Current().WriteClipboard(res.Output)
							a.DataNotice.Set(a.t("data.copied"))
						}
					})
					ActionButton(a.t("data.save"), iconDownload, "secondary", a.SaveDataOutputAsync)
				})
			})

			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					out := task.result.Get()
					if !out.ready {
						return
					}
					res := out.res
					if !res.Valid {
						ui.Column().Style(
							s.Width(s.Fill),
							s.Padding(36),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Gap(10),
						).Children(func() {
							ui.Icon(iconBraces).Style(s.Width(28), s.Height(28), s.TextColor(colorDim))
							ui.Text(a.t("data.invalid_placeholder")).Style(s.FontSize(14), s.TextColor(colorMuted))
						})
						return
					}
					if strings.TrimSpace(res.Output) == "" {
						ui.Column().Style(s.Width(s.Fill), s.Padding(36), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(a.t("data.empty_placeholder")).Style(s.FontSize(13), s.TextColor(colorDim))
						})
						return
					}

					shown, cut := preview(res.Output)
					ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8)).Children(func() {
						ui.Text(shown).Selectable().Style(
							styleMono,
							s.FontSize(13),
							s.TextColor(colorText),
							s.LineHeight(1.45),
						)
						if cut {
							ui.Text(a.t("dev.preview_cut", maxPreview>>10)).
								Style(s.FontSize(12), s.TextColor(colorWarn))
						}
					})
				})
			})
		})
	})

	// What the output could not keep, and the choice about formulas.
	ui.Dynamic(func() {
		out := task.result.Get()
		if !out.ready {
			return
		}
		res := out.res
		if len(res.Warnings) == 0 && res.Formulas == 0 {
			return
		}

		ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(10, 16), s.Gap(6), s.NoShrink(true)).Children(func() {
			for _, warning := range res.Warnings {
				StateTag(a.devMessage(warning), ToneWarn, iconCircleAlert)
			}

			if res.Formulas > 0 {
				StateTag(a.t("data.formula_warning", res.Formulas),
					ToneWarn, iconCircleAlert)
				ui.Switch(a.DataSafeCSV, a.t("data.safe_csv_switch"))
			}
		})
	})

	// Error banner at bottom when invalid (matches design/v1/screens_pages.py screen 42)
	ui.Dynamic(func() {
		out := task.result.Get()
		if !out.ready || out.res.Valid {
			return
		}
		res := out.res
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
				ui.Text(a.localizedDataSummary(out)).
					Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
				detail := res.Detail
				if res.Line > 0 {
					detail = a.t("data.line_col_detail", res.Line, res.Column, res.Detail)
				}
				ui.Text(detail).Style(s.FontSize(12), s.TextColor(colorMuted))
			})
			reportMsg := a.localizedDataSummary(out)
			if detail := strings.TrimSpace(res.Detail); detail != "" {
				reportMsg = reportMsg + ": " + detail
			}
			a.reportIssueButton("error", a.currentArea(), func() string { return reportMsg })
		})
	})
}
