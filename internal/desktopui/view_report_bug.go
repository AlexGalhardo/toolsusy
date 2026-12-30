package desktopui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

const toolsusyIssuesURL = "https://github.com/AlexGalhardo/toolsusy/issues"

// CopyAllErrorLogs copies all recent sanitized error reports to the clipboard
// as a combined Markdown diagnostic log.
func (a *App) CopyAllErrorLogs() {
	reports := a.errReport.recent.Peek()
	if len(reports) == 0 {
		a.errReport.notice.Set(a.t("report_bug.no_logs"))
		return
	}

	var sb strings.Builder
	for i := range reports {
		if i > 0 {
			sb.WriteString("\n---\n\n")
		}
		sb.WriteString(errorreport.FormatMarkdown(reports[i]))
		sb.WriteString("\n")
	}

	if c := a.currentUIContext(); c != nil {
		c.WriteClipboard(sb.String())
	}
	a.errReport.errText.Set("")
	a.errReport.notice.Set(a.t("report_bug.logs_copied"))
}

func (a *App) reportBugView() {
	a.pageHeader(
		a.t("report_bug.crumb"),
		a.t("report_bug.title"),
		a.t("report_bug.subtitle"),
		func() {
			ActionButton(a.t("report_bug.open_github_issues"), iconExternalLink, "primary", func() {
				a.OpenSafeURL(toolsusyIssuesURL)
			})
		},
	)

	ui.Watch(a.ErrorReports.Get, func(on, _ bool) {
		if on != a.backend.Prefs().ErrorReports {
			_ = a.backend.SetErrorReports(on)
		}
		if rep := a.currentReporter(); rep != nil && rep.Enabled() != on {
			_ = rep.SetEnabled(on)
		}
	})

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start), s.Wrap(true)).Children(func() {
			// Left column: automatic reporting toggle + GitHub PAT + direct GitHub Issues CTA
			ui.Column().Style(s.Grow(1), s.MinWidth(320), s.Gap(16)).Children(func() {
				settingsCard(iconBug, a.t("settings.error_reports_title"), func() {
					ui.Row().
						Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)).
						Children(func() {
							ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text(a.t("settings.error_reports_toggle")).
									Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
								ui.Text(a.t("settings.error_reports_hint")).
									Style(s.FontSize(12), s.TextColor(colorDim), s.LineHeight(1.4))
							})
							ui.Switch(a.ErrorReports, "").Label(a.t("settings.error_reports_toggle"))
						})

					ui.Divider().Style(s.Background(colorLine))

					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						ui.Row().
							Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).
							Children(func() {
								ui.Text(a.t("settings.err_report_token_title")).
									Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
								ui.DynamicOn(a.errReport.hasToken.Get, func(has bool) {
									if has {
										StateTag(a.t("settings.err_report_token_set"), ToneOk, iconLock)
									} else {
										StateTag(a.t("settings.err_report_token_unset"), ToneMuted, iconLock)
									}
								})
							})

						ui.Text(a.t("settings.err_report_token_hint")).
							Style(s.FontSize(12), s.TextColor(colorDim), s.LineHeight(1.4))

						ui.TextInput(a.errReport.tokenDraft).
							Placeholder(a.t("settings.err_report_token_placeholder")).
							Password(true).
							Label(a.t("settings.err_report_token_title")).
							Style(
								s.Width(s.Fill),
								s.Padding(8, 10),
								s.Radius(7),
								s.Background(colorBg),
								s.BorderWidth(1),
								s.BorderColor(colorField),
								s.TextColor(colorText),
								styleMono,
							)

						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ActionButton(
								a.t("settings.err_report_token_save"),
								iconSave,
								"secondary",
								a.SaveErrorReportToken,
							).
								Disabled(a.errReport.busy)
							ActionButton(
								a.t("settings.err_report_token_test"),
								iconRefresh,
								"quiet",
								a.TestErrorReportToken,
							).
								Disabled(func() bool { return a.errReport.busy.Get() || !a.errReport.hasToken.Get() })
							ActionButton(
								a.t("settings.err_report_token_remove"),
								iconTrash,
								"danger",
								a.RemoveErrorReportToken,
							).
								Disabled(func() bool { return a.errReport.busy.Get() || !a.errReport.hasToken.Get() })
						})

						ui.Show(func() bool { return a.errReport.notice.Get() != "" }, func() {
							ui.Dynamic(func() {
								StateTag(a.errReport.notice.Get(), ToneOk, iconCircleCheck)
							})
						})

						ui.Show(func() bool { return a.errReport.errText.Get() != "" }, func() {
							ui.Dynamic(func() {
								StateTag(a.errReport.errText.Get(), ToneDanger, iconCircleAlert)
							})
						})
					})
				})
			})

			// Right column: sanitized error logs viewer & copy actions
			ui.Column().Style(s.Grow(1), s.MinWidth(320), s.Gap(16)).Children(func() {
				settingsCard(iconTerminal, a.t("settings.error_reports_recent"), func() {
					ui.Row().
						Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).
						Children(func() {
							ActionButton(a.t("report_bug.copy_all_logs"), iconCopy, "secondary", a.CopyAllErrorLogs)
							ActionButton(a.t("report_bug.open_github_issues"), iconExternalLink, "quiet", func() {
								a.OpenSafeURL(toolsusyIssuesURL)
							})
						})

					ui.Dynamic(func() {
						reports := a.errReport.recent.Get()
						if len(reports) == 0 {
							ui.Text(a.t("report_bug.no_logs")).
								Style(s.FontSize(12), s.TextColor(colorDim))
							return
						}

						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							for i := range reports {
								rep := reports[i]
								repID := rep.ID
								ui.Column().Style(
									s.Width(s.Fill),
									s.Padding(10, 12),
									s.Radius(7),
									s.Background(colorBg),
									s.BorderWidth(1),
									s.BorderColor(colorLine),
									s.Gap(6),
								).Children(func() {
									ui.Row().
										Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).
										Children(func() {
											ui.Row().
												Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).
												Children(func() {
													StateTag(rep.Area, ToneDanger, iconCircleAlert)
													ui.Text(rep.Title).
														Style(
															s.FontSize(12),
															s.FontWeight(s.Semibold),
															s.TextColor(colorText),
															s.SingleLine(true),
															s.Grow(1),
														)
												})
											if !rep.OccurredAt.IsZero() {
												ui.Text(rep.OccurredAt.Local().Format("2006-01-02 15:04")).
													Style(styleMono, s.FontSize(11), s.TextColor(colorDim), s.NoWrap(true))
											}
										})

									if rep.Message != "" {
										ui.Text(rep.Message).
											Style(styleMono, s.FontSize(11), s.TextColor(colorMuted), s.LineHeight(1.4))
									}

									ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
										ActionButton(a.t("settings.err_report_copy"), iconCopy, "quiet", func() {
											a.CopyErrorReport(repID)
										})
										ghLabel := a.t("settings.err_report_github")
										if rep.SubmittedAt != nil {
											ghLabel = a.t("settings.err_report_view_issue")
										}
										ActionButton(ghLabel, iconExternalLink, "secondary", func() {
											a.OpenErrorReportIssue(repID)
										})
									})
								})
							}
						})
					})
				})
			})
		})
	})
}
