package desktopui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) videoCompressView() {
	a.pageHeader(
		a.t("video.crumb"),
		a.t("video.title"),
		a.t("video.subtitle"),
		func() {
			ui.Button("").Label(a.t("video.toggle_favourite")).Style(styleSecondaryBtn).OnClick(func() {
				a.ToggleFavorite("video-compress")
			}).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(func() *ui.SVG {
						if a.IsFavorite("video-compress") {
							return iconStarFilled
						}
						return iconStar
					}).Style(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
						if a.IsFavorite("video-compress") {
							return s.TextColor(colorAccent)
						}
						return s.TextColor(colorMuted)
					}))
					ui.Text(func() string {
						if a.IsFavorite("video-compress") {
							return a.t("common.favourited")
						}
						return a.t("common.favourite")
					}).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				})
			})
		},
	)

	ui.Row().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Gap(16),
		s.Align(s.Stretch),
	).Children(func() {
		a.videoFilesPanel()
		a.videoOptionsPanel()
	})

	a.videoRunBar()
}

func (a *App) videoFilesPanel() {
	ui.Column().Style(
		stylePanel,
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
	).
		OnFileDragOver(a.VideoDropHover.Set).
		OnFileDrop(a.AddMediaPaths).
		Children(func() {
			ui.Show(func() bool { return a.VideoError.Get() != "" }, func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(10, 14),
					s.Gap(8),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Background(colorDangerSoft),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(colorDanger),
				).Role(ui.RoleAlert).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Icon(iconCircleAlert).
							Style(s.Width(15), s.Height(15), s.TextColor(colorDanger), s.NoShrink(true))
						ui.Text(a.VideoError).Style(s.FontSize(12), s.TextColor(colorDanger))
					})
					ui.Button("").Label(a.t("video.dismiss_error")).Style(styleIconBtn, s.Padding(3)).OnClick(func() {
						a.VideoError.Set("")
					}).Children(func() {
						ui.Icon(iconX).Style(s.Width(14), s.Height(14), s.TextColor(colorDanger))
					})
				})
			})

			ui.DynamicOn(a.VideoStatus.Get, func(status BatchStatus) {
				if status == BatchEmpty {
					a.videoEmptyZone()
				} else {
					a.videoListZone(status)
				}
			})
		})
}

func (a *App) videoEmptyZone() {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(16)).Children(func() {
		ui.Column().Style(
			s.Grow(1),
			s.Width(s.Fill),
			s.Radius(10),
			s.Background(colorBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Dashed),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Gap(12),
			s.Padding(24),
			s.Dynamic(func() s.Attr {
				if a.VideoDropHover.Get() {
					return s.Of(s.BorderColor(colorAccent), s.Background(colorAccentSoft))
				}
				return s.BorderColor(colorField)
			}),
		).Children(func() {
			ui.Box().Style(
				s.Width(58),
				s.Height(58),
				s.Radius(14),
				s.Background(colorAccentSoft),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Icon(iconFilm).Style(s.Width(28), s.Height(28), s.TextColor(colorAccent))
			})
			ui.Text(a.t("video.drop_title")).Style(s.FontSize(19), s.FontWeight(s.Bold), s.TextColor(colorText))
			ui.Text(a.t("video.drop_subtitle")).Style(
				s.FontSize(13),
				s.TextColor(colorMuted),
				s.TextAlign(s.Center),
			)
			ActionButton(a.t("video.choose_media"), iconFolderOpen, "secondary", a.PickMediaAsync)

			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(440), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.VideoPathDraft).
					Placeholder(a.t("video.path_placeholder")).
					OnSubmit(a.AddMediaPathFromDraft).
					Label(a.t("video.path_label")).
					Style(
						s.Grow(1),
						s.Padding(7, 10),
						s.Radius(7),
						s.Background(colorSurface),
						s.BorderWidth(1),
						s.BorderColor(colorLine),
						s.TextColor(colorText),
						s.FontSize(12),
					)
				ActionButton(a.t("video.add_path"), iconPlus, "secondary", a.AddMediaPathFromDraft)
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(6, 0, 0, 0)).Children(func() {
				ui.Icon(iconLock).Style(s.Width(13), s.Height(13), s.TextColor(colorDim))
				ui.Text(a.t("common.files_stay_local")).Style(s.FontSize(12), s.TextColor(colorDim))
			})
		})
	})
}

func (a *App) videoListZone(status BatchStatus) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(12, 16),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(colorLine),
		s.Justify(s.SpaceBetween),
		s.Align(s.Center),
		s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
			switch status {
			case BatchFinished:
				ui.Icon(iconCircleCheck).Style(s.Width(18), s.Height(18), s.TextColor(colorOk), s.NoShrink(true))
			case BatchError:
				ui.Icon(iconCircleAlert).Style(s.Width(18), s.Height(18), s.TextColor(colorDanger), s.NoShrink(true))
			case BatchEmpty, BatchFiles, BatchRunning:
			}

			ui.Text(func() string {
				files := a.VideoFiles.Get()
				switch status {
				case BatchRunning:
					return a.t("video.compressing")
				case BatchFinished, BatchError:
					if sum := a.VideoSummary.Get(); sum != "" {
						return sum
					}
				case BatchEmpty, BatchFiles:
				}
				if len(files) == 1 {
					return a.t("video.one_file")
				}
				return a.t("video.many_files", len(files))
			}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))

			ui.Text(func() string {
				files := a.VideoFiles.Get()
				switch status {
				case BatchRunning:
					done := 0
					for i := range files {
						f := files[i]
						if f.Status == FileDone || f.Status == FileFailed {
							done++
						}
					}
					return a.t("common.done_of_total", done, len(files))
				case BatchFinished, BatchError:
					return a.VideoDetail.Get()
				default:
					var total int64
					for i := range files {
						f := files[i]
						total += f.Info.SizeBytes
					}
					return FormatBytes(total)
				}
			}).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if status == BatchFiles || status == BatchError {
				ActionButton(a.t("common.add_files"), iconPlus, "secondary", a.PickMediaAsync)
			}
			if status != BatchRunning {
				ActionButton(a.t("common.clear"), iconTrash, "quiet", a.ClearMedia)
			}
		})
	})

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			files := a.VideoFiles.Get()
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(6)).Children(func() {
				for i := range files {
					item := files[i]
					a.videoFileRow(item, status)
				}
			})
		})
	})
}

func (a *App) videoFileRow(item QueuedMedia, batchStatus BatchStatus) {
	q := item
	failed := q.Status == FileFailed

	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Padding(8, 10),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(12),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(colorLine),
	)
	if failed {
		rowStyle = s.Of(rowStyle, s.Background(colorDangerSoft), s.BorderWidth(1), s.BorderColor(colorDanger))
	}

	ui.Row().Style(rowStyle).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
			tileIcon := iconFilm
			if !q.Info.IsVideo {
				tileIcon = iconAudioLines
			}
			tileColor := colorMuted
			if failed {
				tileIcon = iconTriAlert
				tileColor = colorDanger
			}

			ui.Box().Style(
				s.Width(34),
				s.Height(34),
				s.Radius(7),
				s.Background(colorRaised),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.NoShrink(true),
			).Children(func() {
				ui.Icon(tileIcon).Style(s.Width(16), s.Height(16), s.TextColor(tileColor))
			})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				shown := q.Info.Name
				if q.Status == FileDone && q.OutputName != "" {
					shown = q.OutputName
				}
				ui.Text(shown).
					Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
				switch {
				case failed:
					ui.Text(q.ErrorText).Style(s.FontSize(12), s.TextColor(colorDanger))
				case q.Status == FileDone && !q.Smaller:
					ui.Text(a.t("video.already_optimal")).Style(s.FontSize(12), s.TextColor(colorWarn))
				default:
					ui.Text(q.Info.MediaSummary()).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
				}
			})
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			switch q.Status {
			case FileReady:
				dst := "MP4"
				if !q.Info.IsVideo {
					dst = "MP3"
				}
				RouteBadge(q.Info.FormatTag, dst, true)
				ui.Button("").Label(a.t("common.remove_item", q.Info.Name)).Style(styleIconBtn).OnClick(func() {
					a.RemoveMedia(q.ID)
				}).Children(func() {
					ui.Icon(iconX).Style(s.Width(14), s.Height(14))
				})
			case FileWaiting:
				StateTag(a.t("common.waiting_free_core"), ToneMuted, iconClock)
			case FileRunning:
				StateTag(a.t("video.compressing"), ToneAccent, iconRefresh)
			case FileDone:
				ui.Text(FormatBytes(q.BytesOut)).
					Style(styleMono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorText))
				if q.Smaller && q.SavedPct > 0 {
					StateTag(a.t("common.pct_smaller", q.SavedPct), ToneOk, iconArrowDown)
				} else {
					StateTag(a.t("video.kept_badge"), ToneWarn, iconCheck)
				}
			case FileFailed:
				StateTag(a.t("common.failed"), ToneDanger, iconCircleAlert)
				if batchStatus != BatchRunning {
					ui.Button("").Label(a.t("common.remove_item", q.Info.Name)).Style(styleIconBtn).OnClick(func() {
						a.RemoveMedia(q.ID)
					}).Children(func() {
						ui.Icon(iconX).Style(s.Width(14), s.Height(14))
					})
				}
			}
		})
	})
}

func (a *App) videoOptionsPanel() {
	locked := func() bool { return a.VideoStatus.Get() == BatchRunning }
	media := a.backend.Media()

	ui.Column().Style(
		stylePanel,
		s.Width(350),
		s.NoShrink(true),
		s.Height(s.Fill),
		s.Padding(16),
		s.Gap(14),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("video.options_title")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
			ui.Show(locked, func() {
				StateTag(a.t("common.locked_while_running"), ToneMuted, iconLock)
			})
		})

		if !media.Available() {
			a.engineMissing(a.t("video.engine_missing_reason"))
		}

		for _, card := range []struct {
			icon  *ui.SVG
			title string
			body  string
		}{
			{iconFilm, a.t("video.card_video_title"), a.t("video.card_video_body")},
			{iconAudioLines, a.t("video.card_audio_title"), a.t("video.card_audio_body")},
			{iconShieldCheck, a.t("video.card_never_larger_title"), a.t("video.card_never_larger_body")},
		} {
			c := card
			ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
				ui.Box().Style(
					s.Width(30),
					s.Height(30),
					s.Radius(7),
					s.Background(colorRaised),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
				).Children(func() {
					ui.Icon(c.icon).Style(s.Width(15), s.Height(15), s.TextColor(colorAccent))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(c.title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text(c.body).Style(s.FontSize(12), s.TextColor(colorDim), s.LineHeight(1.35))
				})
			})
		}

		ui.Spacer()

		engineLabel := media.EngineLabel()
		if !media.Available() {
			engineLabel = a.t("video.engine_not_installed")
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(8, 10),
			s.Radius(7),
			s.Background(colorBg),
			s.BorderWidth(1),
			s.BorderColor(colorLine),
			s.Justify(s.SpaceBetween),
			s.Align(s.Center),
		).Children(func() {
			ui.Text(a.t("common.engine")).Style(s.FontSize(12), s.TextColor(colorDim))
			ui.Text(engineLabel).Style(styleMono, s.FontSize(11), s.TextColor(colorMuted))
		})
	})
}

func (a *App) videoRunBar() {
	ui.Row().Style(
		stylePanel,
		s.Width(s.Fill),
		s.Padding(12, 16),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(16),
		s.NoShrink(true),
	).Children(func() {
		ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
			a.coreMeter(a.VideoActiveCore.Get, a.TotalCores)
			ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
				ui.Text(func() string {
					switch a.VideoStatus.Get() {
					case BatchRunning:
						return a.t("common.using_cores", a.VideoActiveCore.Get(), a.TotalCores)
					case BatchFinished, BatchError:
						return a.t("common.all_cores_free")
					default:
						return a.t("common.will_use_cores", a.MaxCores, a.TotalCores)
					}
				}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.Text(func() string {
					return a.t("common.saves_to", shortOutputDir(a.OutputDir.Get()))
				}).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
			})
		})

		ui.Show(func() bool { return a.VideoStatus.Get() == BatchRunning }, func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.ProgressBar(a.VideoProgress).
					Label(a.t("video.progress_label")).
					Style(s.Width(160), s.Height(6), s.Radius(3))
				ui.Text(func() string {
					return fmt.Sprintf("%.0f%%", a.VideoProgress.Get()*100)
				}).Style(styleMono, s.FontSize(12), s.TextColor(colorText))
			})
		})

		ui.DynamicOn(a.VideoStatus.Get, func(status BatchStatus) {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				switch status {
				case BatchEmpty:
					ActionButton(a.t("common.save_to"), iconFolder, "secondary", a.PickOutputDirAsync)
					ActionButton(a.t("video.compress"), iconShrink, "primary", nil).Disabled(true)
				case BatchFiles:
					ActionButton(a.t("common.save_to"), iconFolder, "secondary", a.PickOutputDirAsync)
					ReactiveActionButton(func() string {
						n := len(a.VideoFiles.Get())
						if n == 1 {
							return a.t("video.compress_one")
						}
						return a.t("video.compress_many", n)
					}, a.t("video.compress_btn_label"), iconShrink, "primary", func() {
						a.StartVideoCompress(false)
					}).Disabled(a.VideoProbing.Get)
				case BatchRunning:
					ActionButton(a.t("common.cancel_all"), iconX, "danger", a.CancelVideoCompress)
				case BatchFinished:
					ActionButton(a.t("video.compress_more"), iconPlus, "secondary", a.ClearMedia)
					ActionButton(a.t("common.open_folder"), iconFolderOpen, "primary", a.OpenOutputFolder)
				case BatchError:
					ActionButton(a.t("common.open_folder"), iconFolderOpen, "secondary", a.OpenOutputFolder)
					ActionButton(a.t("common.retry_failed"), iconRefresh, "primary", func() {
						a.StartVideoCompress(true)
					}).Disabled(a.VideoProbing.Get)
				}
			})
		})
	})
}
