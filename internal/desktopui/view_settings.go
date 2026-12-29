package desktopui

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	settingsLanguages = []string{"Português (BR)", "English", "Español"}
	settingsThemes    = []ThemeMode{ThemeLight, ThemeDark, ThemeSystem}
	settingsZooms     = []int{ZoomCompact, ZoomDefault, ZoomLarge}
)

func zoomPctIndex(pct int) int {
	switch NormalizeZoomPct(pct) {
	case ZoomCompact:
		return 0
	case ZoomLarge:
		return 2
	default:
		return 1
	}
}

func (a *App) settingsView() {
	a.pageHeader(
		a.t("settings.crumb"),
		a.t("settings.title"),
		a.t("settings.subtitle"),
		nil,
	)

	themeIdx := ui.NewSignal(themeModeIndex(a.ThemeMode.Peek()))
	ui.Watch(themeIdx.Get, func(idx, _ int) {
		if idx >= 0 && idx < len(settingsThemes) {
			if target := settingsThemes[idx]; target != a.ThemeMode.Peek() {
				a.SetThemeMode(target)
			}
		}
	})
	ui.Watch(a.ThemeMode.Get, func(mode, _ ThemeMode) {
		if idx := themeModeIndex(mode); idx != themeIdx.Peek() {
			themeIdx.Set(idx)
		}
	})

	langIdx := ui.NewSignal(languageIndex(a.Language.Peek()))
	ui.Watch(langIdx.Get, func(idx, _ int) {
		if idx >= 0 && idx < len(settingsLanguages) {
			if target := settingsLanguages[idx]; ParseLocale(target) != a.localePeek() {
				a.SetLanguage(target)
			}
		}
	})

	zoomIdx := ui.NewSignal(zoomPctIndex(a.ZoomPct.Peek()))
	ui.Watch(zoomIdx.Get, func(idx, _ int) {
		if idx >= 0 && idx < len(settingsZooms) {
			if target := settingsZooms[idx]; target != a.ZoomPct.Peek() {
				a.SetZoomPct(target)
			}
		}
	})
	ui.Watch(a.ZoomPct.Get, func(pct, _ int) {
		if idx := zoomPctIndex(pct); idx != zoomIdx.Peek() {
			zoomIdx.Set(idx)
		}
	})

	ui.Watch(a.CoreBudgetSig.Get, func(val, _ float64) {
		n := int(math.Round(val))
		if n >= 1 && n <= a.TotalCores && n != a.MaxCores {
			a.MaxCores = n
			_ = a.backend.SetCoreBudget(n)
		}
	})

	ui.Watch(a.CheckUpdatesAtStart.Get, func(on, _ bool) {
		if on != a.backend.Prefs().CheckUpdatesAtStart {
			_ = a.backend.SetCheckUpdatesAtStart(on)
		}
	})

	ui.Watch(a.ErrorReports.Get, func(on, _ bool) {
		if on != a.backend.Prefs().ErrorReports {
			_ = a.backend.SetErrorReports(on)
		}
		if rep := a.currentReporter(); rep != nil && rep.Enabled() != on {
			_ = rep.SetEnabled(on)
		}
	})

	dbName, dbSize := a.backend.DatabaseStats()

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start), s.Wrap(true)).Children(func() {
			// Column 1: Appearance, Language, CPU Cores
			ui.Column().Style(s.Grow(1), s.MinWidth(320), s.Gap(16)).Children(func() {
				settingsCard(iconSun, a.t("settings.theme_title"), func() {
					ui.Segmented(themeIdx, a.t("settings.theme_light"), a.t("settings.theme_dark"), a.t("settings.theme_system")).
						FillEqually().
						Label(a.t("settings.theme_mode_label"))
					ui.Text(a.t("settings.theme_hint")).Style(
						s.FontSize(12),
						s.TextColor(colorDim),
						s.LineHeight(1.4),
					)
				})

				settingsCard(iconMaximize, a.t("settings.zoom_title"), func() {
					ui.Segmented(zoomIdx, "80%", "100%", "120%").
						FillEqually().
						Label(a.t("settings.zoom_label"))
					ui.Text(a.t("settings.zoom_hint")).Style(
						s.FontSize(12),
						s.TextColor(colorDim),
						s.LineHeight(1.4),
					)
				})

				settingsCard(iconLanguages, a.t("settings.language_title"), func() {
					ui.Segmented(langIdx, "Português (BR)", "English", "Español").
						FillEqually().
						Label(a.t("settings.language_label"))
					ui.Text(a.t("settings.language_hint")).Style(
						s.FontSize(12),
						s.TextColor(colorDim),
						s.LineHeight(1.4),
					)
				})

				settingsCard(iconCPU, a.t("settings.cores_title"), func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(func() string {
							n := int(math.Round(a.CoreBudgetSig.Get()))
							return a.t("settings.cores_of_total", n, a.TotalCores)
						}).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(colorText))

						ui.Text(func() string {
							n := int(math.Round(a.CoreBudgetSig.Get()))
							left := max(a.TotalCores-n, 0)
							return a.t("settings.cores_left", left)
						}).Style(s.FontSize(12), s.TextColor(colorMuted))
					})

					if a.TotalCores > 1 {
						ui.StepSlider(a.CoreBudgetSig, 1, float64(a.TotalCores), 1).
							Label(a.t("settings.cores_slider_label")).
							Style(s.Width(s.Fill))
					}

					a.coreMeter(func() int { return int(math.Round(a.CoreBudgetSig.Get())) }, a.TotalCores)
				})

				a.errorReportsSettingsCard()
			})

			// Column 2: Folders, Updates, Account
			ui.Column().Style(s.Grow(1), s.MinWidth(320), s.Gap(16)).Children(func() {
				settingsCard(iconFolder, a.t("settings.folders_title"), func() {
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Text(a.t("settings.output_folder_label")).
							Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(8, 10),
							s.Radius(7),
							s.Background(colorBg),
							s.BorderWidth(1),
							s.BorderColor(colorLine),
							s.Justify(s.SpaceBetween),
							s.Align(s.Center),
							s.Gap(8),
						).Children(func() {
							ui.Text(a.OutputDir).
								Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.SingleLine(true), s.Grow(1))
							ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
								ActionButton(a.t("settings.change"), iconFolder, "secondary", a.PickOutputDirAsync)
								ActionButton(a.t("settings.open"), iconFolderOpen, "quiet", a.OpenOutputFolder)
							})
						})
					})

					ui.Divider().Style(s.Background(colorLine))

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text(a.t("settings.local_db_label")).
								Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
							ui.Text(fmt.Sprintf("%s · SQLite · %s", dbName, FormatBytes(dbSize))).
								Style(styleMono, s.FontSize(12), s.TextColor(colorText))
						})
						StateTag(a.t("settings.local_only"), ToneOk, iconLock)
					})
				})

				settingsCard(iconRefresh, a.t("settings.updates_title"), func() {
					ui.Row().
						Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).
						Children(func() {
							ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text(a.t("settings.version_installed", a.Version())).
									Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
								ui.Text(func() string {
									if a.updates.busy.Get() {
										return a.t("settings.update_checking")
									}
									switch a.updates.status.Get() {
									case UpdateAvailable:
										return a.t("settings.update_available", a.updates.latest.Get())
									case UpdateUpToDate:
										return a.t("settings.update_up_to_date")
									case UpdateError:
										return a.updates.err.Get()
									default:
										return a.t("settings.update_idle")
									}
								}).Style(s.FontSize(12), s.Dynamic(func() s.Attr {
									switch a.updates.status.Get() {
									case UpdateAvailable:
										return s.TextColor(colorAccent)
									case UpdateUpToDate:
										return s.TextColor(colorOk)
									case UpdateError:
										return s.TextColor(colorDanger)
									default:
										return s.TextColor(colorDim)
									}
								}))
							})

							ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
								ui.Show(func() bool { return a.updates.status.Get() == UpdateAvailable }, func() {
									ActionButton(
										a.t("settings.update_download"),
										iconDownload,
										"primary",
										a.OpenUpdateDownload,
									)
								})
								ActionButton(
									a.t("settings.update_check_btn"),
									iconRefresh,
									"secondary",
									a.CheckForUpdates,
								).
									Disabled(a.updates.busy)
								ActionButton(a.t("settings.changelog"), iconSparkles, "quiet", a.OpenChangelog)
							})
						})

					ui.Divider().Style(s.Background(colorLine))

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text(a.t("settings.check_updates_title")).
								Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
							ui.Text(a.t("settings.check_updates_hint")).Style(s.FontSize(12), s.TextColor(colorDim))
						})
						ui.Switch(a.CheckUpdatesAtStart, "").Label(a.t("settings.check_updates_title"))
					})
				})

				settingsCard(iconShieldCheck, a.t("settings.account_title"), func() {
					ui.Row().
						Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(12)).
						Children(func() {
							ui.Row().Style(s.Gap(12), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
								ui.Box().Style(
									s.Width(38),
									s.Height(38),
									s.Radius(19),
									s.Background(colorRaised),
									s.BorderWidth(1),
									s.BorderColor(colorLine),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.NoShrink(true),
								).Children(func() {
									ui.Text(func() string {
										n := strings.TrimSpace(a.UserName.Get())
										if n == "" {
											return "U"
										}
										return initial(n)
									}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
								})
								ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(2)).Children(func() {
									ui.Text(a.UserName).
										Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
									ui.Text(a.UserEmail).
										Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
								})
							})

							ActionButton(a.t("shell.sign_out"), iconLogOut, "danger", a.SignOut)
						})

					ui.Divider().Style(s.Background(colorLine))
					a.twoFactorSettingsSection()
				})
			})
		})
	})
}

func settingsCard(icon *ui.SVG, title string, body func()) {
	ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(colorAccent))
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
		})
		body()
	})
}

func (a *App) errorReportsSettingsCard() {
	settingsCard(iconBug, a.t("settings.error_reports_title"), func() {
		// Toggle row.
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(a.t("settings.error_reports_toggle")).
					Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.Text(a.t("settings.error_reports_hint")).
					Style(s.FontSize(12), s.TextColor(colorDim), s.LineHeight(1.4))
			})
			ui.Switch(a.ErrorReports, "").Label(a.t("settings.error_reports_toggle"))
		})

		ui.Divider().Style(s.Background(colorLine))

		// Recent sanitized errors (up to 5).
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(a.t("settings.error_reports_recent")).
				Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))

			ui.Dynamic(func() {
				reports := a.errReport.recent.Get()
				if len(reports) == 0 {
					ui.Text(a.t("settings.error_reports_empty")).
						Style(s.FontSize(12), s.TextColor(colorDim))
					return
				}

				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for i := range reports {
						rep := reports[i]
						repID := rep.ID
						ui.Column().Style(
							s.Width(s.Fill),
							s.Padding(8, 10),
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

		ui.Divider().Style(s.Background(colorLine))

		// Optional fine-grained GitHub token (stored exclusively in TokenStore 0600 file).
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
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
				ActionButton(a.t("settings.err_report_token_save"), iconSave, "secondary", a.SaveErrorReportToken).
					Disabled(a.errReport.busy)
				ActionButton(a.t("settings.err_report_token_test"), iconRefresh, "quiet", a.TestErrorReportToken).
					Disabled(func() bool { return a.errReport.busy.Get() || !a.errReport.hasToken.Get() })
				ActionButton(a.t("settings.err_report_token_remove"), iconTrash, "danger", a.RemoveErrorReportToken).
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
}

func themeModeIndex(m ThemeMode) int {
	switch m {
	case ThemeLight:
		return 0
	case ThemeSystem:
		return 2
	default:
		return 1
	}
}

func languageIndex(lang string) int {
	switch ParseLocale(lang) {
	case LocalePTBR:
		return 0
	case LocaleES:
		return 2
	default:
		return 1
	}
}
