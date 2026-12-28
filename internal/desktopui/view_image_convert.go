package desktopui

import (
	"fmt"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	rotateChoices = []string{"None", "90° clockwise", "180°", "270° clockwise"}
	flipChoices   = []string{"None", "Horizontal", "Vertical"}
)

func (a *App) imageConvertView() {
	a.pageHeader(
		"Images  /  Convert an image",
		"Convert an image",
		"Between PNG, JPEG, WebP, TIFF and GIF, with control over quality, resize, orientation and metadata.",
		func() {
			ui.Button("").Label("Toggle favourite").Style(styleSecondaryBtn).OnClick(func() {
				a.ToggleFavorite("image-convert")
			}).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(func() *ui.SVG {
						if a.IsFavorite("image-convert") {
							return iconStarFilled
						}
						return iconStar
					}).Style(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
						if a.IsFavorite("image-convert") {
							return s.TextColor(colorAccent)
						}
						return s.TextColor(colorMuted)
					}))
					ui.Text(func() string {
						if a.IsFavorite("image-convert") {
							return "Favourited"
						}
						return "Favourite"
					}).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				})
			})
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
			// Inline error banner when adding invalid files or bad options.
			ui.Show(func() bool { return a.AddError.Get() != "" }, func() {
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
						ui.Icon(iconCircleAlert).Style(s.Width(15), s.Height(15), s.TextColor(colorDanger), s.NoShrink(true))
						ui.Text(a.AddError).Style(s.FontSize(12), s.TextColor(colorDanger))
					})
					ui.Button("").Label("Dismiss error").Style(styleIconBtn, s.Padding(3)).OnClick(func() {
						a.AddError.Set("")
					}).Children(func() {
						ui.Icon(iconX).Style(s.Width(14), s.Height(14), s.TextColor(colorDanger))
					})
				})
			})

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
	ui.Column().Style(
		s.Grow(1),
		s.Width(s.Fill),
		s.Padding(16),
	).Children(func() {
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
				if a.DropHover.Get() {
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
				ui.Icon(iconImage).Style(s.Width(28), s.Height(28), s.TextColor(colorAccent))
			})

			ui.Text("Drop images here").Style(s.FontSize(19), s.FontWeight(s.Bold), s.TextColor(colorText))
			ui.Text("PNG, JPEG, WebP, GIF, TIFF or BMP — detected by file header, never extension").Style(
				s.FontSize(13),
				s.TextColor(colorMuted),
				s.TextAlign(s.Center),
			)

			ui.Row().Style(s.Gap(10), s.Padding(6, 0)).Children(func() {
				ActionButton("Choose images", iconFolderOpen, "secondary", a.PickImagesAsync)
			})

			// Accessible path entry fallback (works with keyboard or headless workflows).
			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(440), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.PathDraft).
					Placeholder("Or paste an image file path and press Enter").
					OnSubmit(a.AddPathFromDraft).
					Label("Image file path").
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
				ActionButton("Add path", iconPlus, "secondary", a.AddPathFromDraft)
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(8, 0, 0, 0)).Children(func() {
				ui.Icon(iconLock).Style(s.Width(13), s.Height(13), s.TextColor(colorDim))
				ui.Text("Files stay on this computer").Style(s.FontSize(12), s.TextColor(colorDim))
			})
		})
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
			}

			ui.Text(func() string {
				files := a.Files.Get()
				switch status {
				case BatchRunning:
					return "Converting to " + a.OutputFormat.Get()
				case BatchFinished, BatchError:
					if sum := a.BatchSummary.Get(); sum != "" {
						return sum
					}
				}
				if len(files) == 1 {
					return "1 image"
				}
				return fmt.Sprintf("%d images", len(files))
			}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText), s.NoWrap(true))

			ui.Text(func() string {
				files := a.Files.Get()
				switch status {
				case BatchRunning:
					done := 0
					for _, f := range files {
						if f.Status == FileDone || f.Status == FileFailed {
							done++
						}
					}
					return fmt.Sprintf("%d of %d done", done, len(files))
				case BatchFinished, BatchError:
					return a.BatchDetail.Get()
				default:
					var total int64
					for _, f := range files {
						total += f.Info.SizeBytes
					}
					return FormatBytes(total)
				}
			}).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if status == BatchFiles || status == BatchError {
				ActionButton("Add files", iconPlus, "secondary", a.PickImagesAsync)
			}
			if status != BatchRunning {
				ActionButton("Clear", iconTrash, "quiet", a.ClearFiles)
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
				Placeholder("Add another image by file path...").
				OnSubmit(a.AddPathFromDraft).
				Label("Add image path").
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
			ActionButton("Add path", iconPlus, "secondary", a.AddPathFromDraft)
		})
	}

	// Scrollable file rows
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			files := a.Files.Get()
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(4)).Children(func() {
				for _, item := range files {
					a.imageFileRow(item, status)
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
						label := "Drop more images here"
						if status == BatchRunning {
							label = "Conversion in progress…"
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
				ui.Text(shownName).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))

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
				ui.Button("").Label("Remove " + q.Info.Name).Style(styleIconBtn).OnClick(func() {
					a.RemoveFile(q.ID)
				}).Children(func() {
					ui.Icon(iconX).Style(s.Width(14), s.Height(14))
				})

			case FileWaiting:
				StateTag("Waiting for a free core", ToneMuted, iconClock)

			case FileRunning:
				StateTag("Converting", ToneAccent, iconRefresh)

			case FileDone:
				ui.Text(FormatBytes(q.BytesOut)).Style(styleMono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorText))
				if q.SavedPct > 0 {
					StateTag(fmt.Sprintf("%d%% smaller", q.SavedPct), ToneOk, iconArrowDown)
				} else {
					StateTag("Done", ToneOk, iconCheck)
				}
				if batchStatus != BatchRunning {
					ui.Button("").Label("Open output folder").Style(styleIconBtn).OnClick(a.OpenOutputFolder).Children(func() {
						ui.Icon(iconFolderOpen).Style(s.Width(15), s.Height(15))
					})
				}

			case FileFailed:
				StateTag("Failed", ToneDanger, iconCircleAlert)
				if batchStatus != BatchRunning {
					ui.Button("").Label("Remove " + q.Info.Name).Style(styleIconBtn).OnClick(func() {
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
			ui.Text("Options").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
			ui.Show(locked, func() {
				StateTag("Locked while running", ToneMuted, iconLock)
			})
		})

		if !a.backend.Images().Available() {
			EngineMissing("libvips is not installed on this computer, so images cannot be converted.")
		}

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(14), s.Padding(2, 2, 8, 2)).Children(func() {
				// Output format select
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text("Output format").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
					ui.Select(a.OutputFormat, a.formatLabels).
						Label("Output format").
						Disabled(locked).
						Style(s.Width(s.Fill))
				})

				// Quality slider
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text("Quality").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
						ui.Text(func() string {
							return fmt.Sprintf("%.0f of 100", a.Quality.Get())
						}).Style(styleMono, s.FontSize(12), s.TextColor(colorText))
					})
					ui.Slider(a.Quality, 1, 100).Label("Quality").Disabled(locked).Style(s.Width(s.Fill))
				})

				// Resize mode segmented control + Width/Height
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Text("Resize").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
					ui.Segmented(a.ResizeModeIdx, "None", "Fit", "Fill", "Exact").
						FillEqually().
						Label("Resize mode").
						Disabled(locked)

					ui.Show(func() bool { return a.ResizeModeIdx.Get() > 0 }, func() {
						ui.Column().Style(s.Gap(8)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
									ui.Text("Width (px)").Style(s.FontSize(11), s.TextColor(colorDim))
									ui.TextInput(a.ResizeWidth).
										Placeholder("1920").
										Label("Resize width").
										Disabled(locked).
										Style(s.Width(s.Fill), styleMono, s.Padding(7, 10), s.Radius(6))
								})
								ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
									ui.Text("Height (px)").Style(s.FontSize(11), s.TextColor(colorDim))
									ui.TextInput(a.ResizeHeight).
										Placeholder("1080").
										Label("Resize height").
										Disabled(locked).
										Style(s.Width(s.Fill), styleMono, s.Padding(7, 10), s.Radius(6))
								})
							})
							ui.Text(func() string {
								switch a.ResizeModeIdx.Get() {
								case 1:
									return "Fits inside the box. Nothing is cropped."
								case 2:
									return "Fills the box and crops overflow from the centre."
								default:
									return "Stretches to exact dimensions."
								}
							}).Style(s.FontSize(12), s.TextColor(colorDim))

							ui.Checkbox(a.Upscale, "Allow making it larger").Disabled(locked)
						})
					})
				})

				// Rotate & Flip selectors
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
						ui.Text("Rotate").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
						ui.Select(a.RotateLabel, rotateChoices).Label("Rotate").Disabled(locked).Style(s.Width(s.Fill))
					})
					ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
						ui.Text("Flip").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
						ui.Select(a.FlipLabel, flipChoices).Label("Flip").Disabled(locked).Style(s.Width(s.Fill))
					})
				})

				ui.Divider().Style(s.Background(colorLine))

				// Keep EXIF metadata privacy toggle
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text("Keep EXIF metadata").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
						ui.Switch(a.KeepMetadata, "").Label("Keep EXIF metadata").Disabled(locked)
					})
					ui.Text("Off by default: EXIF can carry GPS position, device serial and time.").Style(
						s.FontSize(12),
						s.TextColor(colorDim),
						s.LineHeight(1.4),
					)
				})

				// Honest engine readout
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
					ui.Text("Engine").Style(s.FontSize(12), s.TextColor(colorDim))
					ui.Text(a.backend.Images().EngineLabel()).Style(styleMono, s.FontSize(11), s.TextColor(colorMuted))
				})
			})
		})
	})
}

func (a *App) imageRunBar() {
	ui.Row().Style(
		stylePanel,
		s.Width(s.Fill),
		s.Padding(12, 16),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(16),
		s.NoShrink(true),
	).Children(func() {
		// Left: signature CPU core meter + status text & save path
		ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
			CoreMeter(a.ActiveCores.Get, a.TotalCores)

			ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
				ui.Text(func() string {
					switch a.BatchStatus.Get() {
					case BatchRunning:
						return fmt.Sprintf("Using %d of %d CPU cores", a.ActiveCores.Get(), a.TotalCores)
					case BatchFinished, BatchError:
						return "All cores free"
					case BatchFiles:
						return fmt.Sprintf("Will use up to %d of %d CPU cores", a.MaxCores, a.TotalCores)
					default:
						return fmt.Sprintf("Ready · up to %d of %d CPU cores", a.MaxCores, a.TotalCores)
					}
				}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))

				ui.Text(func() string {
					dir := shortOutputDir(a.OutputDir.Get())
					switch a.BatchStatus.Get() {
					case BatchRunning:
						files := a.Files.Get()
						var running, waiting, done int
						for _, f := range files {
							switch f.Status {
							case FileRunning:
								running++
							case FileWaiting:
								waiting++
							case FileDone, FileFailed:
								done++
							}
						}
						return fmt.Sprintf("%d converting, %d waiting, %d done", running, waiting, done)
					case BatchFinished:
						return "Saved to " + dir
					case BatchError:
						return "Results saved to " + dir
					default:
						return "Saves to " + dir
					}
				}).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
			})
		})

		// Center progress bar while running
		ui.Show(func() bool { return a.BatchStatus.Get() == BatchRunning }, func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.ProgressBar(a.BatchProgress).
					Label("Conversion progress").
					Style(s.Width(180), s.Height(6), s.Radius(3))
				ui.Text(func() string {
					return fmt.Sprintf("%.0f%%", a.BatchProgress.Get()*100)
				}).Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.NoWrap(true))
			})
		})

		// Right: context-sensitive run bar actions
		ui.DynamicOn(a.BatchStatus.Get, func(status BatchStatus) {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				switch status {
				case BatchEmpty:
					ActionButton("Save to…", iconFolder, "secondary", a.PickOutputDirAsync)
					ActionButton("Convert", iconArrowRight, "primary", nil).Disabled(true)

				case BatchFiles:
					ActionButton("Save to…", iconFolder, "secondary", a.PickOutputDirAsync)
					ReactiveActionButton(func() string {
						n := len(a.Files.Get())
						if n == 1 {
							return "Convert 1 image"
						}
						return fmt.Sprintf("Convert %d images", n)
					}, "Convert images", iconArrowRight, "primary", func() {
						a.StartBatch(false)
					})

				case BatchRunning:
					ActionButton("Cancel all", iconX, "danger", a.CancelBatch)

				case BatchFinished:
					ActionButton("Convert more", iconPlus, "secondary", a.ClearFiles)
					ActionButton("Open folder", iconFolderOpen, "primary", a.OpenOutputFolder)

				case BatchError:
					ActionButton("Open folder", iconFolderOpen, "secondary", a.OpenOutputFolder)
					ActionButton("Retry failed", iconRefresh, "primary", func() {
						a.StartBatch(true)
					})
				}
			})
		})
	})
}

func shortOutputDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "Pictures/Transylo"
	}

	parent := filepath.Base(filepath.Dir(dir))
	base := filepath.Base(dir)
	if parent != "" && parent != "." && parent != string(filepath.Separator) {
		return parent + "/" + base
	}

	return base
}
