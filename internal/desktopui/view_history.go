package desktopui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) historyView() {
	a.pageHeader(
		a.t("history.crumb"),
		a.t("history.title"),
		a.t("history.subtitle"),
		nil,
	)

	// Running now strip (shown whenever any tool batch is active).
	ui.Show(func() bool {
		return len(a.RunningTools.Get()) > 0 ||
			a.BatchStatus.Get() == BatchRunning ||
			a.PDFStatus.Get() == BatchRunning ||
			a.VideoStatus.Get() == BatchRunning
	}, func() {
		ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(14, 16), s.Gap(10), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(a.t("history.running_now")).
					Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					used := func() int {
						return a.ActiveCores.Get() + a.PDFActiveCore.Get() + a.VideoActiveCore.Get() +
							len(a.RunningTools.Get())
					}
					a.coreMeter(used, a.TotalCores)
					ui.Text(func() string {
						return a.t("common.using_cores", used(), a.TotalCores)
					}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorText))
				})
			})

			ui.Show(func() bool { return a.BatchStatus.Get() == BatchRunning }, func() {
				a.runningJobRow(
					a.t("history.job_images"),
					"IMG",
					a.OutputFormat.Peek(),
					a.BatchProgress.Get,
					a.CancelBatch,
				)
			})
			ui.Show(func() bool { return a.PDFStatus.Get() == BatchRunning }, func() {
				a.runningJobRow(a.t("history.job_pdf"), "PDF", "PDF", a.PDFProgress.Get, a.CancelPDFMerge)
			})
			ui.Show(func() bool { return a.VideoStatus.Get() == BatchRunning }, func() {
				a.runningJobRow(a.t("history.job_media"), "MEDIA", "MP4", a.VideoProgress.Get, a.CancelVideoCompress)
			})
			ui.Dynamic(func() {
				for _, name := range a.RunningTools.Get() {
					entry, ok := a.FindTool(name)
					b := a.benches[name]

					if !ok || b == nil {
						continue
					}

					a.runningJobRow(entry.Title, entry.RouteSrc, entry.RouteDst, b.progress.Get, func() {
						a.CancelTool(name)
					})
				}
			})
		})
	})

	// Filter + Search + Clear history bar & persistent runs table.
	ui.Column().
		Style(stylePanel, s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(14), s.Gap(12)).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(12), s.Wrap(true)).
				Children(func() {
					ui.Segmented(a.HistoryFilter, a.t("history.filter_all"), a.t("history.filter_finished"), a.t("history.filter_failed")).
						Label(a.t("history.filter_label"))

					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.SearchField(a.HistorySearch).
							Placeholder(a.t("history.search_placeholder")).
							Label(a.t("history.search_label")).
							Style(s.Width(240), s.Padding(6, 10), s.Radius(7))

						ActionButton(a.t("history.clear_history"), iconTrash, "quiet", a.ClearHistory).
							Disabled(func() bool { return len(a.RecentRuns.Get()) == 0 })
					})
				})

			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					runs := a.RecentRuns.Get()
					filter := a.HistoryFilter.Get()
					query := strings.ToLower(strings.TrimSpace(a.HistorySearch.Get()))

					var shown []RecentRun
					for i := range runs {
						r := runs[i]
						if filter == 1 && !r.Success {
							continue
						}
						if filter == 2 && r.Success {
							continue
						}
						if query != "" {
							hay := strings.ToLower(
								r.Name + " " + r.Tool + " " + r.Detail + " " + r.RouteSrc + " " + r.RouteDst,
							)
							if !strings.Contains(hay, query) {
								continue
							}
						}
						shown = append(shown, r)
					}

					if len(shown) == 0 {
						ui.Column().
							Style(s.Width(s.Fill), s.Padding(36), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).
							Children(func() {
								ui.Icon(iconHistory).Style(s.Width(26), s.Height(26), s.TextColor(colorDim))
								if len(runs) == 0 {
									ui.Text(a.t("history.empty_title")).
										Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
									ui.Text(a.t("history.empty_hint")).Style(
										s.FontSize(13),
										s.TextColor(colorMuted),
									)
								} else {
									ui.Text(a.t("history.no_match")).
										Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
								}
							})
						return
					}

					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						for i := range shown {
							run := shown[i]
							r := run
							ui.Row().Style(
								s.Width(s.Fill),
								s.Padding(10, 12),
								s.Radius(8),
								s.Background(colorBg),
								s.BorderWidth(1),
								s.BorderColor(colorLine),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
								s.Gap(12),
							).Children(func() {
								ui.Row().Style(s.Gap(10), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
									if r.Success {
										StateTag(a.t("common.done"), ToneOk, iconCircleCheck)
									} else {
										StateTag(a.t("common.failed"), ToneDanger, iconCircleAlert)
									}
									ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(2)).Children(func() {
										ui.Text(r.Name).
											Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
										ui.Text(r.Tool+" · "+r.Detail).
											Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
									})
								})

								ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
									if r.RouteSrc != "" || r.RouteDst != "" {
										RouteBadge(r.RouteSrc, r.RouteDst, true)
									}
									ui.Text(a.relativeAge(r.At)).
										Style(s.FontSize(12), s.TextColor(colorDim), s.NoWrap(true))
									if r.OutputDir != "" {
										ui.Button("").
											Label(a.t("history.open_folder_for", r.Name)).
											Style(styleIconBtn).
											OnClick(func() {
												go func() { _ = a.host.OpenFolder(r.OutputDir) }()
											}).
											Children(func() {
												ui.Icon(iconFolderOpen).Style(s.Width(15), s.Height(15))
											})
									}
								})
							})
						}

						ui.Text(a.t("history.showing_count", len(shown), len(runs))).Style(
							s.FontSize(12),
							s.TextColor(colorDim),
							s.Padding(6, 4),
						)
					})
				})
			})
		})
}

func (a *App) runningJobRow(name, src, dst string, progressFn func() float64, onCancel func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(8, 10),
		s.Radius(8),
		s.Background(colorBg),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
			RouteBadge(src, dst, true)
		})
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.ProgressBar(progressFn).
				Label(a.t("history.job_progress_label", name)).
				Style(s.Width(150), s.Height(6), s.Radius(3))
			ui.Text(func() string { return fmt.Sprintf("%.0f%%", progressFn()*100) }).
				Style(styleMono, s.FontSize(12), s.TextColor(colorText))
			ui.Button("").Label(a.t("history.cancel_job", name)).Style(styleIconBtn).OnClick(onCancel).Children(func() {
				ui.Icon(iconX).Style(s.Width(14), s.Height(14))
			})
		})
	})
}
