package desktopui

import (
	"fmt"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) rotateChoicesLocalized() []string {
	return []string{
		a.t("image.rotate_none"),
		a.t("image.rotate_90"),
		a.t("image.rotate_180"),
		a.t("image.rotate_270"),
	}
}

func (a *App) flipChoicesLocalized() []string {
	return []string{
		a.t("image.flip_none"),
		a.t("image.flip_horizontal"),
		a.t("image.flip_vertical"),
	}
}

func (a *App) localizedRotate(canonical string) string {
	switch canonical {
	case "90° clockwise":
		return a.t("image.rotate_90")
	case "180°":
		return a.t("image.rotate_180")
	case "270° clockwise":
		return a.t("image.rotate_270")
	default:
		return a.t("image.rotate_none")
	}
}

func (a *App) canonicalRotate(localized string) string {
	switch localized {
	case a.t("image.rotate_90"):
		return "90° clockwise"
	case a.t("image.rotate_180"):
		return "180°"
	case a.t("image.rotate_270"):
		return "270° clockwise"
	default:
		return "None"
	}
}

func (a *App) localizedFlip(canonical string) string {
	switch canonical {
	case "Horizontal":
		return a.t("image.flip_horizontal")
	case "Vertical":
		return a.t("image.flip_vertical")
	default:
		return a.t("image.flip_none")
	}
}

func (a *App) canonicalFlip(localized string) string {
	switch localized {
	case a.t("image.flip_horizontal"):
		return "Horizontal"
	case a.t("image.flip_vertical"):
		return "Vertical"
	default:
		return "None"
	}
}

func (a *App) imageConvertView() {
	a.pageHeader(
		a.t("image.crumb"),
		a.t("image.title"),
		a.t("image.subtitle"),
		func() {
			a.benchFavouriteButton("image-convert", a.t("common.toggle_favourite"))
		},
	)

	// Top 2 zones: Files bench on left, Options inspector on right.
	ui.Row().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Gap(16),
		s.Align(s.Stretch),
	).Children(func() {
		a.imageFilesPanel()
		a.imageOptionsPanel()
	})

	// Zone 3: Bottom Run Bar with CPU core meter, output path, progress & actions.
	a.imageRunBar()
}

func (a *App) imageFilesPanel() {
	ui.Column().Style(
		stylePanel,
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
	).
		OnFileDragOver(a.DropHover.Set).
		OnFileDrop(a.AddImagePaths).
		Children(func() {
			a.benchErrorBanner(a.AddError, a.t("common.dismiss_error"))

			ui.DynamicOn(a.BatchStatus.Get, func(status BatchStatus) {
				if status == BatchEmpty {
					a.imageEmptyDropZone()
				} else {
					a.imageFilesListZone(status)
				}
			})
		})
}

func (a *App) imageEmptyDropZone() {
	a.benchDropZone(benchDropZoneSpec{
		hover:           a.DropHover,
		icon:            iconImage,
		title:           a.t("image.drop_title"),
		subtitle:        a.t("image.drop_subtitle"),
		chooseLabel:     a.t("image.choose_images"),
		onChoose:        a.PickImagesAsync,
		pathDraft:       a.PathDraft,
		pathPlaceholder: a.t("image.path_placeholder"),
		pathLabel:       a.t("image.path_label"),
		addPathLabel:    a.t("common.add_path"),
		onAddPath:       a.AddPathFromDraft,
	})
}

func (a *App) imageFilesListZone(status BatchStatus) {
	// Panel header bar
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
				files := a.Files.Get()
				switch status {
				case BatchRunning:
					return a.t("image.converting_to", a.OutputFormat.Get())
				case BatchFinished, BatchError:
					if sum := a.BatchSummary.Get(); sum != "" {
						return sum
					}
				case BatchEmpty, BatchFiles:
				}
				if len(files) == 1 {
					return a.t("image.one_image")
				}
				return a.t("image.many_images", len(files))
			}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText), s.NoWrap(true))

			ui.Text(func() string {
				files := a.Files.Get()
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
					return a.BatchDetail.Get()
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
				ActionButton(a.t("common.add_files"), iconPlus, "secondary", a.PickImagesAsync)
			}
			if status != BatchRunning {
				ActionButton(a.t("common.clear"), iconTrash, "quiet", a.ClearFiles)
			}
		})
	})

	// Optional inline path-add strip while in ready state
	if status == BatchFiles {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(8, 16),
			s.Gap(8),
			s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(colorLine),
		).Children(func() {
			ui.TextInput(a.PathDraft).
				Placeholder(a.t("image.add_another_placeholder")).
				OnSubmit(a.AddPathFromDraft).
				Label(a.t("image.add_another_label")).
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
			ActionButton(a.t("common.add_path"), iconPlus, "secondary", a.AddPathFromDraft)
		})
	}

	// Scrollable file rows
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			files := a.Files.Get()
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(4)).Children(func() {
				for i := range files {
					item := files[i]
					a.imageFileRow(item, status)
				}

				if len(files) > 0 {
					first := files[0]
					if first.Info.Path != "" {
						a.mediaPreviewStrip(a.t("preview.input"), first.Info.Path)
					}
					if first.Status == FileDone && first.OutputPath != "" {
						a.mediaPreviewStrip(a.t("preview.output"), first.OutputPath)
					}
				}

				if status != BatchFinished {
					ui.Box().Style(
						s.Width(s.Fill),
						s.Padding(14),
						s.Margin(8, 4, 4, 4),
						s.Radius(8),
						s.BorderWidth(1),
						s.BorderStyle(s.Dashed),
						s.BorderColor(colorLine),
						s.Align(s.Center),
					).Children(func() {
						label := a.t("image.drop_more")
						if status == BatchRunning {
							label = a.t("image.in_progress")
						}
						ui.Text(label).Style(s.FontSize(12), s.TextColor(colorDim))
					})
				}
			})
		})
	})
}

func (a *App) imageFileRow(item QueuedImage, batchStatus BatchStatus) {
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
		// Left: icon tile + filename + detected metadata or error
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
			tileIcon := iconImage
			tileTone := colorMuted
			if failed {
				tileIcon = iconTriAlert
				tileTone = colorDanger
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
				ui.Icon(tileIcon).Style(s.Width(16), s.Height(16), s.TextColor(tileTone))
			})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				shownName := q.Info.Name
				if q.Status == FileDone && q.OutputName != "" {
					shownName = q.OutputName
				}
				ui.Text(shownName).
					Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))

				if failed {
					ui.Text(q.ErrorText).Style(s.FontSize(12), s.TextColor(colorDanger))
				} else {
					meta := q.Info.FormatTag
					// Only the engine can measure some formats.
					if q.Info.Width > 0 {
						meta += fmt.Sprintf(" · %d × %d", q.Info.Width, q.Info.Height)
					}
					meta += " · " + FormatBytes(q.Info.SizeBytes)
					ui.Text(meta).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
				}
			})
		})

		// Right: route preview + per-row state + action button
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			switch q.Status {
			case FileReady:
				ReactiveRouteBadge(q.Info.FormatTag, func() string {
					return strings.ToUpper(a.OutputFormat.Get())
				}, true)
				ui.Button("").Label(a.t("common.remove_item", q.Info.Name)).Style(styleIconBtn).OnClick(func() {
					a.RemoveFile(q.ID)
				}).Children(func() {
					ui.Icon(iconX).Style(s.Width(14), s.Height(14))
				})

			case FileWaiting:
				StateTag(a.t("common.waiting_free_core"), ToneMuted, iconClock)

			case FileRunning:
				StateTag(a.t("image.status_converting"), ToneAccent, iconRefresh)

			case FileDone:
				ui.Text(FormatBytes(q.BytesOut)).
					Style(styleMono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorText))
				if q.SavedPct > 0 {
					StateTag(a.t("common.pct_smaller", q.SavedPct), ToneOk, iconArrowDown)
				} else {
					StateTag(a.t("common.done"), ToneOk, iconCheck)
				}
				if batchStatus != BatchRunning {
					ui.Button("").
						Label(a.t("common.open_output_folder")).
						Style(styleIconBtn).
						OnClick(a.OpenOutputFolder).
						Children(func() {
							ui.Icon(iconFolderOpen).Style(s.Width(15), s.Height(15))
						})
				}

			case FileFailed:
				StateTag(a.t("common.failed"), ToneDanger, iconCircleAlert)
				if batchStatus != BatchRunning {
					ui.Button("").Label(a.t("common.remove_item", q.Info.Name)).Style(styleIconBtn).OnClick(func() {
						a.RemoveFile(q.ID)
					}).Children(func() {
						ui.Icon(iconX).Style(s.Width(14), s.Height(14))
					})
				}
			}
		})
	})
}

func (a *App) imageOptionsPanel() {
	locked := func() bool { return a.BatchStatus.Get() == BatchRunning }

	rotChoice := ui.NewSignal(a.localizedRotate(a.RotateLabel.Peek()))
	ui.Watch(rotChoice.Get, func(val, _ string) {
		if canon := a.canonicalRotate(val); canon != a.RotateLabel.Peek() {
			a.RotateLabel.Set(canon)
		}
	})

	flipChoice := ui.NewSignal(a.localizedFlip(a.FlipLabel.Peek()))
	ui.Watch(flipChoice.Get, func(val, _ string) {
		if canon := a.canonicalFlip(val); canon != a.FlipLabel.Peek() {
			a.FlipLabel.Set(canon)
		}
	})

	ui.Column().Style(
		stylePanel,
		s.Width(350),
		s.NoShrink(true),
		s.Height(s.Fill),
		s.Padding(16),
		s.Gap(12),
	).Children(func() {
		// Options header + locked badge while running
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("common.options")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
			ui.Show(locked, func() {
				StateTag(a.t("common.locked_while_running"), ToneMuted, iconLock)
			})
		})

		if !a.backend.Images().Available() {
			a.engineMissingFor(a.t("image.engine_missing_reason"), []string{engineVips})
		}

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(14), s.Padding(2, 2, 8, 2)).Children(func() {
				// Output format select
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text(a.t("image.output_format")).
						Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
					ui.Select(a.OutputFormat, a.formatLabels).
						Label(a.t("image.output_format")).
						Disabled(locked).
						Style(s.Width(s.Fill))
				})

				// Quality slider
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(a.t("image.quality")).
							Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
						ui.Text(func() string {
							return a.t("image.quality_of_100", a.Quality.Get())
						}).Style(styleMono, s.FontSize(12), s.TextColor(colorText))
					})
					ui.Slider(a.Quality, 1, 100).Label(a.t("image.quality")).Disabled(locked).Style(s.Width(s.Fill))
				})

				// Resize mode segmented control + Width/Height
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Text(a.t("image.resize")).
						Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
					ui.Segmented(a.ResizeModeIdx, a.t("image.resize_none"), a.t("image.resize_fit"), a.t("image.resize_fill"), a.t("image.resize_exact")).
						FillEqually().
						Label(a.t("image.resize_mode_label")).
						Disabled(locked)

					ui.Show(func() bool { return a.ResizeModeIdx.Get() > 0 }, func() {
						ui.Column().Style(s.Gap(8)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
									ui.Text(a.t("image.width_px")).Style(s.FontSize(11), s.TextColor(colorDim))
									ui.TextInput(a.ResizeWidth).
										Placeholder("1920").
										Label(a.t("image.resize_width_label")).
										Disabled(locked).
										Style(s.Width(s.Fill), styleMono, s.Padding(7, 10), s.Radius(6))
								})
								ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
									ui.Text(a.t("image.height_px")).Style(s.FontSize(11), s.TextColor(colorDim))
									ui.TextInput(a.ResizeHeight).
										Placeholder("1080").
										Label(a.t("image.resize_height_label")).
										Disabled(locked).
										Style(s.Width(s.Fill), styleMono, s.Padding(7, 10), s.Radius(6))
								})
							})
							ui.Text(func() string {
								switch a.ResizeModeIdx.Get() {
								case 1:
									return a.t("image.resize_hint_fit")
								case 2:
									return a.t("image.resize_hint_fill")
								default:
									return a.t("image.resize_hint_exact")
								}
							}).Style(s.FontSize(12), s.TextColor(colorDim))

							ui.Checkbox(a.Upscale, a.t("image.allow_upscale")).Disabled(locked)
						})
					})
				})

				// Rotate & Flip selectors
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
						ui.Text(a.t("image.rotate")).
							Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
						ui.Select(rotChoice, a.rotateChoicesLocalized()).
							Label(a.t("image.rotate")).
							Disabled(locked).
							Style(s.Width(s.Fill))
					})
					ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
						ui.Text(a.t("image.flip")).
							Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
						ui.Select(flipChoice, a.flipChoicesLocalized()).
							Label(a.t("image.flip")).
							Disabled(locked).
							Style(s.Width(s.Fill))
					})
				})

				ui.Divider().Style(s.Background(colorLine))

				// Keep EXIF metadata privacy toggle
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(a.t("image.keep_exif")).
							Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
						ui.Switch(a.KeepMetadata, "").Label(a.t("image.keep_exif")).Disabled(locked)
					})
					ui.Text(a.t("image.keep_exif_hint")).Style(
						s.FontSize(12),
						s.TextColor(colorDim),
						s.LineHeight(1.4),
					)
				})

				// Honest engine readout
				engineLabel := a.backend.Images().EngineLabel()
				if !a.backend.Images().Available() {
					engineLabel = a.t("image.engine_not_installed")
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
		})
	})
}

func (a *App) imageRunBar() {
	a.benchRunBar(benchRunBarSpec{
		status:      a.BatchStatus,
		activeCores: a.ActiveCores.Get,
		coreTitle: func() string {
			switch a.BatchStatus.Get() {
			case BatchRunning:
				return a.t("common.using_cores", a.ActiveCores.Get(), a.TotalCores)
			case BatchFinished, BatchError:
				return a.t("common.all_cores_free")
			case BatchFiles:
				return a.t("common.will_use_cores", a.MaxCores, a.TotalCores)
			default:
				return a.t("common.ready_cores", a.MaxCores, a.TotalCores)
			}
		},
		coreSubtitle: func() string {
			dir := shortOutputDir(a.OutputDir.Get())
			switch a.BatchStatus.Get() {
			case BatchRunning:
				files := a.Files.Get()
				var running, waiting, done int
				for i := range files {
					f := files[i]
					switch f.Status {
					case FileRunning:
						running++
					case FileWaiting:
						waiting++
					case FileDone, FileFailed:
						done++
					case FileReady:
					}
				}
				return a.t("image.progress_counts", running, waiting, done)
			case BatchFinished:
				return a.t("common.saved_to", dir)
			case BatchError:
				return a.t("common.results_saved_to", dir)
			default:
				return a.t("common.saves_to", dir)
			}
		},
		progress:      a.BatchProgress,
		progressLabel: a.t("image.progress_label"),
		progressWidth: 180,
		engineReady:   a.backend.Images().Available(),
		emptyLabel:    a.t("image.convert"),
		emptyIcon:     iconArrowRight,
		startText: func() string {
			n := len(a.Files.Get())
			if n == 1 {
				return a.t("image.convert_one")
			}
			return a.t("image.convert_many", n)
		},
		startLabel:          a.t("image.convert_btn_label"),
		startIcon:           iconArrowRight,
		onStart:             func() { a.StartBatch(false) },
		cancelLabel:         a.t("common.cancel_all"),
		onCancel:            a.CancelBatch,
		againLabel:          a.t("image.convert_more"),
		onAgain:             a.ClearFiles,
		errorSecondaryLabel: a.t("common.open_folder"),
		errorSecondaryIcon:  iconFolderOpen,
		onErrorSecondary:    a.OpenOutputFolder,
		retryLabel:          a.t("common.retry_failed"),
		onRetry:             func() { a.StartBatch(true) },
	})
}

func shortOutputDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "Pictures/Toolsusy"
	}

	parent := filepath.Base(filepath.Dir(dir))
	base := filepath.Base(dir)
	if parent != "" && parent != "." && parent != string(filepath.Separator) {
		return parent + "/" + base
	}

	return base
}
