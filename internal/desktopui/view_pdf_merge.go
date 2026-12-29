package desktopui

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) pdfMergeView() {
	a.pageHeader(
		a.t("pdf.crumb"),
		a.t("pdf.title"),
		a.t("pdf.subtitle"),
		func() {
			ui.Button("").Label(a.t("pdf.toggle_favourite")).Style(styleSecondaryBtn).OnClick(func() {
				a.ToggleFavorite("pdf-merge")
			}).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(func() *ui.SVG {
						if a.IsFavorite("pdf-merge") {
							return iconStarFilled
						}
						return iconStar
					}).Style(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
						if a.IsFavorite("pdf-merge") {
							return s.TextColor(colorAccent)
						}
						return s.TextColor(colorMuted)
					}))
					ui.Text(func() string {
						if a.IsFavorite("pdf-merge") {
							return a.t("common.favourited")
						}
						return a.t("common.favourite")
					}).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				})
			})
		},
	)

	// 2 upper zones: PDF bench on left, Options on right.
	ui.Row().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Gap(16),
		s.Align(s.Stretch),
	).Children(func() {
		a.pdfFilesPanel()
		a.pdfOptionsPanel()
	})

	// Zone 3: Run bar with CPU core meter (1 core) and Merge actions.
	a.pdfRunBar()
}

func (a *App) pdfFilesPanel() {
	ui.Column().Style(
		stylePanel,
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
	).
		OnFileDragOver(a.PDFDropHover.Set).
		OnFileDrop(a.AddPDFPaths).
		Children(func() {
			ui.Show(func() bool { return a.PDFError.Get() != "" }, func() {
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
						ui.Text(a.PDFError).Style(s.FontSize(12), s.TextColor(colorDanger))
					})
					ui.Button("").Label(a.t("pdf.dismiss_error")).Style(styleIconBtn, s.Padding(3)).OnClick(func() {
						a.PDFError.Set("")
					}).Children(func() {
						ui.Icon(iconX).Style(s.Width(14), s.Height(14), s.TextColor(colorDanger))
					})
				})
			})

			ui.DynamicOn(a.PDFStatus.Get, func(status BatchStatus) {
				if status == BatchEmpty {
					a.pdfEmptyZone()
				} else {
					a.pdfListZone(status)
				}
			})
		})
}

func (a *App) pdfEmptyZone() {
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
				if a.PDFDropHover.Get() {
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
				ui.Icon(iconCombine).Style(s.Width(28), s.Height(28), s.TextColor(colorAccent))
			})
			ui.Text(a.t("pdf.drop_title")).Style(s.FontSize(19), s.FontWeight(s.Bold), s.TextColor(colorText))
			ui.Text(a.t("pdf.drop_subtitle")).Style(
				s.FontSize(13),
				s.TextColor(colorMuted),
				s.TextAlign(s.Center),
			)
			ActionButton(a.t("pdf.choose_pdfs"), iconFolderOpen, "secondary", a.PickPDFsAsync)

			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(440), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.PDFPathDraft).
					Placeholder(a.t("pdf.path_placeholder")).
					OnSubmit(a.AddPDFPathFromDraft).
					Label(a.t("pdf.path_label")).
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
				ActionButton(a.t("pdf.add_path"), iconPlus, "secondary", a.AddPDFPathFromDraft)
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(6, 0, 0, 0)).Children(func() {
				ui.Icon(iconLock).Style(s.Width(13), s.Height(13), s.TextColor(colorDim))
				ui.Text(a.t("common.files_stay_local")).Style(s.FontSize(12), s.TextColor(colorDim))
			})
		})
	})
}

func (a *App) pdfListZone(status BatchStatus) {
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
				files := a.PDFFiles.Get()
				switch status {
				case BatchRunning:
					return a.t("pdf.merging")
				case BatchFinished:
					return a.t("pdf.merged_title")
				case BatchError:
					return a.t("pdf.merge_failed_title")
				default:
					if len(files) == 1 {
						return a.t("pdf.one_pdf")
					}
					return a.t("pdf.many_pdfs", len(files))
				}
			}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))

			ui.Text(func() string {
				files := a.PDFFiles.Get()
				var totalBytes int64
				var totalPages int
				for _, f := range files {
					totalBytes += f.Info.SizeBytes
					totalPages += f.Info.Pages
				}
				if totalPages == 1 {
					return a.t("pdf.one_page_bytes", FormatBytes(totalBytes))
				}
				if totalPages > 1 {
					return a.t("pdf.many_pages_bytes", totalPages, FormatBytes(totalBytes))
				}
				return FormatBytes(totalBytes)
			}).Style(s.FontSize(12), s.TextColor(colorMuted))
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if status == BatchFiles || status == BatchError {
				ActionButton(a.t("pdf.add_pdfs"), iconPlus, "secondary", a.PickPDFsAsync)
			}
			if status != BatchRunning {
				ActionButton(a.t("common.clear"), iconTrash, "quiet", a.ClearPDFs)
			}
		})
	})

	if status == BatchFiles {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(8, 16),
			s.Gap(8),
			s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(colorLine),
		).Children(func() {
			ui.TextInput(a.PDFPathDraft).
				Placeholder(a.t("pdf.add_another_placeholder")).
				OnSubmit(a.AddPDFPathFromDraft).
				Label(a.t("pdf.add_another_label")).
				Style(
					s.Grow(1),
					s.Padding(6, 10),
					s.Radius(6),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
					s.TextColor(colorText),
					s.FontSize(12),
				)
			ActionButton(a.t("pdf.add_path"), iconPlus, "secondary", a.AddPDFPathFromDraft)
		})
	}

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			files := a.PDFFiles.Get()
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(6)).Children(func() {
				for i, item := range files {
					a.pdfFileRow(i, len(files), item, status)
				}

				if status == BatchFiles {
					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(8, 6)).Children(func() {
						ui.Icon(iconInfo).Style(s.Width(14), s.Height(14), s.TextColor(colorDim))
						ui.Text(a.t("pdf.reorder_hint")).Style(
							s.FontSize(12),
							s.TextColor(colorDim),
						)
					})
				}

				if status == BatchFinished {
					res := a.PDFResult.Get()
					if res.OutputName != "" {
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(14, 16),
							s.Margin(8, 0, 0, 0),
							s.Radius(10),
							s.Background(colorOkSoft),
							s.BorderWidth(1),
							s.BorderColor(colorOk),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(12),
						).Children(func() {
							ui.Row().Style(s.Gap(12), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
								ui.Box().Style(
									s.Width(38),
									s.Height(38),
									s.Radius(8),
									s.Background(colorBg),
									s.Align(s.Center),
									s.Justify(s.Center),
								).Children(func() {
									ui.Icon(iconFileText).Style(s.Width(18), s.Height(18), s.TextColor(colorOk))
								})
								ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
									ui.Text(res.OutputName).
										Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colorText))
									detail := a.t(
										"pdf.result_detail_no_pages",
										FormatBytes(res.BytesOut),
										shortOutputDir(a.OutputDir.Get()),
									)
									if res.Pages > 0 {
										detail = a.t(
											"pdf.result_detail_pages",
											res.Pages,
											FormatBytes(res.BytesOut),
											shortOutputDir(a.OutputDir.Get()),
										)
									}
									ui.Text(detail).Style(
										s.FontSize(12),
										s.TextColor(colorMuted),
									)
								})
							})
							ActionButton(a.t("common.open_folder"), iconFolderOpen, "secondary", a.OpenOutputFolder)
						})
					}
				}
			})
		})
	})
}

func (a *App) pdfFileRow(index, total int, item QueuedPDF, status BatchStatus) {
	q := item
	idx := index
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(8, 10),
		s.Radius(7),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(colorLine),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(strconv.Itoa(idx+1)).
				Style(styleMono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted), s.Width(20))
			ui.Box().Style(
				s.Width(32),
				s.Height(32),
				s.Radius(7),
				s.Background(colorRaised),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.NoShrink(true),
			).Children(func() {
				ui.Icon(iconFileText).Style(s.Width(15), s.Height(15), s.TextColor(colorMuted))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(q.Info.Name).
					Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
				pageTxt := "PDF"
				if q.Info.Pages == 1 {
					pageTxt = a.t("pdf.row_one_page")
				} else if q.Info.Pages > 1 {
					pageTxt = a.t("pdf.row_many_pages", q.Info.Pages)
				}
				ui.Text(pageTxt+" · "+FormatBytes(q.Info.SizeBytes)).Style(s.FontSize(12), s.TextColor(colorMuted))
			})
		})

		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			switch status {
			case BatchFiles, BatchError:
				ui.Button("").
					Label(a.t("pdf.move_up", q.Info.Name)).
					Style(styleIconBtn).
					Disabled(idx == 0).
					OnClick(func() {
						a.MovePDF(idx, -1)
					}).
					Children(func() {
						ui.Icon(iconArrowUp).Style(s.Width(14), s.Height(14))
					})
				ui.Button("").
					Label(a.t("pdf.move_down", q.Info.Name)).
					Style(styleIconBtn).
					Disabled(idx == total-1).
					OnClick(func() {
						a.MovePDF(idx, 1)
					}).
					Children(func() {
						ui.Icon(iconArrowDown).Style(s.Width(14), s.Height(14))
					})
				ui.Button("").Label(a.t("common.remove_item", q.Info.Name)).Style(styleIconBtn).OnClick(func() {
					a.RemovePDF(q.ID)
				}).Children(func() {
					ui.Icon(iconX).Style(s.Width(14), s.Height(14))
				})
			case BatchRunning:
				switch q.Status {
				case FileDone:
					StateTag(a.t("pdf.status_added"), ToneOk, iconCheck)
				case FileRunning:
					StateTag(a.t("pdf.status_merging"), ToneAccent, iconRefresh)
				default:
					StateTag(a.t("common.waiting"), ToneMuted, iconClock)
				}
			case BatchFinished:
				StateTag(a.t("pdf.status_merged"), ToneOk, iconCheck)
			case BatchEmpty:
			}
		})
	})
}

func (a *App) pdfOptionsPanel() {
	locked := func() bool { return a.PDFStatus.Get() == BatchRunning }

	ui.Column().Style(
		stylePanel,
		s.Width(350),
		s.NoShrink(true),
		s.Height(s.Fill),
		s.Padding(16),
		s.Gap(14),
	).Children(func() {
		if !a.backend.PDFs().Available() {
			a.engineMissing(a.t("pdf.engine_missing_reason"))
		}

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("common.options")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
			ui.Show(locked, func() {
				StateTag(a.t("common.locked_while_running"), ToneMuted, iconLock)
			})
		})

		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text(a.t("pdf.output_name_label")).
				Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.PDFOutputName).
					Placeholder("merged").
					Label(a.t("pdf.output_name_field")).
					Disabled(locked).
					Style(s.Grow(1), styleMono, s.Padding(7, 10), s.Radius(6))
				ui.Text(".pdf").Style(styleMono, s.FontSize(12), s.TextColor(colorDim))
			})
		})

		ui.Divider().Style(s.Background(colorLine))

		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Text(a.t("pdf.what_is_kept")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
			for _, item := range []struct {
				ok   bool
				text string
			}{
				{true, a.t("pdf.kept_pages")},
				{true, a.t("pdf.kept_links")},
				{true, a.t("pdf.kept_first_bookmarks")},
				{false, a.t("pdf.dropped_other_bookmarks")},
			} {
				it := item
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					if it.ok {
						ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(colorOk), s.NoShrink(true))
					} else {
						ui.Icon(iconX).Style(s.Width(14), s.Height(14), s.TextColor(colorWarn), s.NoShrink(true))
					}
					ui.Text(it.text).Style(s.FontSize(12), s.TextColor(colorText))
				})
			}
		})

		ui.Spacer()

		// Honest engine status readout
		engineLabel := a.backend.PDFs().EngineLabel()
		if !a.backend.PDFs().Available() {
			engineLabel = a.t("pdf.engine_not_installed")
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

func (a *App) pdfRunBar() {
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
			a.coreMeter(a.PDFActiveCore.Get, a.TotalCores)
			ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
				ui.Text(func() string {
					switch a.PDFStatus.Get() {
					case BatchRunning:
						return a.t("pdf.using_one_core", a.TotalCores)
					case BatchFinished, BatchError:
						return a.t("common.all_cores_free")
					default:
						return a.t("pdf.will_use_one_core", a.TotalCores)
					}
				}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))

				ui.Text(func() string {
					return a.t("common.saves_to", shortOutputDir(a.OutputDir.Get()))
				}).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
			})
		})

		ui.Show(func() bool { return a.PDFStatus.Get() == BatchRunning }, func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.ProgressBar(a.PDFProgress).
					Label(a.t("pdf.progress_label")).
					Style(s.Width(160), s.Height(6), s.Radius(3))
				ui.Text(func() string {
					return fmt.Sprintf("%.0f%%", a.PDFProgress.Get()*100)
				}).Style(styleMono, s.FontSize(12), s.TextColor(colorText))
			})
		})

		ui.DynamicOn(a.PDFStatus.Get, func(status BatchStatus) {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				switch status {
				case BatchEmpty:
					ActionButton(a.t("common.save_to"), iconFolder, "secondary", a.PickOutputDirAsync)
					ActionButton(a.t("pdf.merge_action"), iconCombine, "primary", nil).Disabled(true)
				case BatchFiles:
					ActionButton(a.t("common.save_to"), iconFolder, "secondary", a.PickOutputDirAsync)
					ReactiveActionButton(func() string {
						n := len(a.PDFFiles.Get())
						return a.t("pdf.merge_count", n)
					}, a.t("pdf.merge_action"), iconCombine, "primary", a.StartPDFMerge).Disabled(func() bool {
						return a.PDFProbing.Get() || len(a.PDFFiles.Get()) < 2
					})
				case BatchRunning:
					ActionButton(a.t("common.cancel"), iconX, "danger", a.CancelPDFMerge)
				case BatchFinished:
					ActionButton(a.t("pdf.merge_more"), iconPlus, "secondary", a.ClearPDFs)
					ActionButton(a.t("common.open_folder"), iconFolderOpen, "primary", a.OpenOutputFolder)
				case BatchError:
					ActionButton(a.t("common.try_again"), iconRefresh, "primary", a.StartPDFMerge).
						Disabled(a.PDFProbing.Get)
				}
			})
		})
	})
}
