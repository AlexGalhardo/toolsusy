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

	// Filter + Actor Filter + Search + Clear history bar & persistent runs table.
	ui.Column().
		Style(stylePanel, s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(14), s.Gap(12)).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10), s.Wrap(true)).
				Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Segmented(
							a.HistoryFilter,
							a.t("history.filter_all"),
							a.t("history.filter_finished"),
							a.t("history.filter_failed"),
						).Label(a.t("history.filter_label"))

						ui.Segmented(
							a.HistoryActorFilter,
							a.t("history.actor_all"),
							a.t("history.actor_human"),
							a.t("history.actor_agent"),
							a.t("history.actor_rpa"),
							a.t("history.actor_cli"),
						).Label(a.t("history.actor_filter_label"))
					})

					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Show(func() bool { return a.HistoryNotice.Get() != "" }, func() {
							ui.Dynamic(func() {
								StateTag(a.HistoryNotice.Get(), ToneOk, iconCircleCheck)
							})
						})

						ui.SearchField(a.HistorySearch).
							Placeholder(a.t("history.search_placeholder")).
							Label(a.t("history.search_label")).
							Style(s.Width(220), s.Radius(7))

						ActionButton(a.t("history.clear_history"), iconTrash, "quiet", a.ClearHistory).
							Disabled(func() bool { return len(a.RecentRuns.Get()) == 0 })
					})
				})

			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					runs := a.RecentRuns.Get()
					filter := a.HistoryFilter.Get()
					actorFilter := a.HistoryActorFilter.Get()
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
						if !matchesActorFilter(r.ActorKind, actorFilter) {
							continue
						}
						if query != "" {
							hay := strings.ToLower(
								r.Name + " " + r.Tool + " " + r.Detail + " " +
									r.RouteSrc + " " + r.RouteDst + " " +
									r.ActorKind + " " + r.ActorLabel + " " + r.SourceURL,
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
							a.historyRunRow(shown[i])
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

func (a *App) historyRunRow(r RecentRun) {
	actorKind, actorLabel := normalizeActor(r.ActorKind, r.ActorLabel)
	safeURL := IsSafeHTTPURL(r.SourceURL)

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

			a.actorBadge(actorKind, actorLabel)

			ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(r.Name).
					Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))

				meta := r.Tool
				if r.Detail != "" {
					meta += " · " + r.Detail
				}
				if dur := formatHistoryDuration(r.DurationMS); dur != "" && !strings.Contains(meta, dur) {
					meta += " · " + dur
				}
				if delta := formatHistorySizeDelta(
					r.BytesIn,
					r.BytesOut,
				); delta != "" &&
					!strings.Contains(meta, delta) {
					meta += " · " + delta
				}
				ui.Text(meta).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
			})
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if r.RouteSrc != "" || r.RouteDst != "" {
				RouteBadge(r.RouteSrc, r.RouteDst, true)
			}

			if !r.At.IsZero() {
				ui.Column().Style(s.Align(s.End), s.Gap(1), s.NoShrink(true)).Children(func() {
					ui.Text(r.At.Local().Format("2006-01-02 15:04:05")).
						Style(styleMono, s.FontSize(11), s.TextColor(colorText), s.NoWrap(true))
					ui.Text(a.relativeAge(r.At)).
						Style(s.FontSize(11), s.TextColor(colorDim), s.NoWrap(true))
				})
			}

			if safeURL {
				linkURL := strings.TrimSpace(r.SourceURL)
				ActionButton(a.t("history.copy_link"), iconLink, "quiet", func() {
					if c := a.currentUIContext(); c != nil {
						c.WriteClipboard(linkURL)
					}
					a.HistoryNotice.Set(a.t("history.link_copied"))
				})
				ActionButton(a.t("history.open_site"), iconExternalLink, "quiet", func() {
					a.OpenSafeURL(linkURL)
				})
			}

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

func (a *App) actorBadge(kind, label string) {
	switch kind {
	case ActorAgent:
		txt := a.t("history.actor_agent")
		if label != "" && !strings.EqualFold(label, "Agent") {
			txt = label
		}
		StateTag(txt, ToneAccent, iconBot)
	case ActorRPA:
		StateTag(a.t("history.actor_rpa"), ToneWarn, iconCPU)
	case ActorCLI:
		StateTag(a.t("history.actor_cli"), ToneMuted, iconTerminal)
	case ActorBot:
		StateTag(a.t("history.actor_bot"), ToneAccent, iconBot)
	default:
		StateTag(a.t("history.actor_human"), ToneMuted, iconUser)
	}
}

func matchesActorFilter(kind string, filterIdx int) bool {
	if filterIdx == 0 {
		return true
	}
	norm, _ := normalizeActor(kind, "")
	switch filterIdx {
	case 1:
		return norm == ActorHuman
	case 2:
		return norm == ActorAgent || norm == ActorBot
	case 3:
		return norm == ActorRPA
	case 4:
		return norm == ActorCLI
	default:
		return true
	}
}

func formatHistoryDuration(ms int64) string {
	if ms <= 0 {
		return ""
	}
	if ms < 1000 {
		return fmt.Sprintf("%d ms", ms)
	}
	return fmt.Sprintf("%.1f s", float64(ms)/1000.0)
}

func formatHistorySizeDelta(inBytes, outBytes int64) string {
	switch {
	case inBytes > 0 && outBytes > 0:
		pct := int((outBytes - inBytes) * 100 / inBytes)
		sign := ""
		if pct > 0 {
			sign = "+"
		}
		return fmt.Sprintf("%s -> %s (%s%d%%)", FormatBytes(inBytes), FormatBytes(outBytes), sign, pct)
	case outBytes > 0:
		return FormatBytes(outBytes)
	case inBytes > 0:
		return FormatBytes(inBytes)
	default:
		return ""
	}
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
