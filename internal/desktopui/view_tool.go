package desktopui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/app/tools"
)

// urlField is the option that takes the place of the file zone.
const urlField = "url"

var (
	styleLabel = s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
	styleHint  = s.Of(s.FontSize(11), s.TextColor(colorDim), s.LineHeight(1.4))
	styleField = s.Of(
		s.Width(s.Fill),
		s.Padding(7, 10),
		s.Radius(6),
		s.Background(colorBg),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.TextColor(colorText),
		s.FontSize(12),
	)
)

// toolView is the generic screen of a pipeline tool: its input on the left, its
// options on the right and the run bar below, like the tools with a screen of
// their own.
func (a *App) toolView(name string) {
	entry, ok := a.FindTool(name)
	b := a.bench(name)

	if !ok || b == nil {
		return
	}

	// What this computer can run does not change while the screen is open.
	_, ready := a.backend.work.tool(name)
	missing := a.backend.work.missing(name)

	a.pageHeader(a.groupLabel(entry.Group)+"  /  "+entry.Title, entry.Title, entry.Summary, func() {
		if entry.Online {
			a.offlineBadge(true)
		}

		a.favouriteButton(name)
	})

	ui.Row().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Gap(16),
		s.Align(s.Stretch),
	).Children(func() {
		a.toolInputPanel(b, entry)
		a.toolOptionsPanel(b, ready, missing)
	})

	a.toolRunBar(b, ready)
}

func (a *App) favouriteButton(name string) {
	label := func() string {
		if a.IsFavorite(name) {
			return a.t("common.favourited")
		}

		return a.t("common.favourite")
	}

	ui.Button("").Label(a.t("common.toggle_favourite")).Style(styleSecondaryBtn).OnClick(func() {
		a.ToggleFavorite(name)
	}).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(func() *ui.SVG {
				if a.IsFavorite(name) {
					return iconStarFilled
				}

				return iconStar
			}).Style(s.Width(14), s.Height(14), s.TextColor(colorAccent))
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold))
		})
	})
}

func (a *App) toolInputPanel(b *toolBench, entry ToolEntry) {
	panel := ui.Column().Style(stylePanel, s.Grow(1), s.MinWidth(0), s.Height(s.Fill))
	if b.spec.max > 0 {
		panel.OnFileDragOver(b.dropHover.Set).OnFileDrop(func(paths []string) { a.AddToolPaths(b.name, paths) })
	}

	panel.Children(func() {
		ui.Show(func() bool { return b.errText.Get() != "" }, func() {
			a.errorBanner(b.errText)
		})

		ui.DynamicOn(b.status.Get, func(status BatchStatus) {
			switch {
			case b.spec.max == 0:
				a.toolURLZone(b, status)
			case status == BatchEmpty:
				a.toolDropZone(b, entry)
			default:
				a.toolFileList(b, status)
			}
		})
	})
}

func (a *App) errorBanner(message *ui.Signal[string]) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(10, 14),
		s.Gap(8),
		s.Align(s.Center),
		s.Background(colorDangerSoft),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(colorDanger),
		s.NoShrink(true),
	).Role(ui.RoleAlert).Children(func() {
		ui.Icon(iconCircleAlert).Style(s.Width(15), s.Height(15), s.TextColor(colorDanger), s.NoShrink(true))
		ui.Text(message).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(colorDanger))
		ui.Button("").Label(a.t("common.dismiss_error")).Style(styleIconBtn, s.Padding(3)).OnClick(func() {
			message.Set("")
		}).Children(func() {
			ui.Icon(iconX).Style(s.Width(14), s.Height(14), s.TextColor(colorDanger))
		})
	})
}

func (a *App) toolDropZone(b *toolBench, entry ToolEntry) {
	title, choose := a.t("tool.drop_one"), a.t("tool.choose_one")
	if b.spec.max > 1 {
		title, choose = a.t("tool.drop_many"), a.t("tool.choose_many")
	}

	accepts := strings.Join(entry.In, ", ")
	if slices.Equal(entry.In, []string{"Any file"}) {
		accepts = a.t("tool.any_file")
	}

	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(16)).Children(func() {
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
				if b.dropHover.Get() {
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
				ui.Icon(toolIcon(b.name, entry.Group)).Style(s.Width(28), s.Height(28), s.TextColor(colorAccent))
			})
			ui.Text(title).Style(s.FontSize(19), s.FontWeight(s.Bold), s.TextColor(colorText))
			ui.Text(a.t("tool.accepts", accepts)).Style(s.FontSize(13), s.TextColor(colorMuted), s.TextAlign(s.Center))

			if hint, ok := lookup(a.localePeek(), "tool.input_hint."+b.name); ok {
				ui.Text(hint).Style(s.FontSize(13), s.TextColor(colorMuted), s.TextAlign(s.Center))
			}

			ActionButton(choose, iconFolderOpen, "secondary", func() { a.PickToolFilesAsync(b.name) })

			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(440), s.Gap(8), s.Align(s.Center)).Children(func() {
				add := func() { a.AddToolPathFromDraft(b.name) }
				ui.TextInput(b.pathDraft).
					Placeholder(a.t("tool.path_placeholder")).
					OnSubmit(add).
					Label(a.t("tool.path_label")).
					Style(styleField, s.Grow(1), s.Background(colorSurface))
				ActionButton(a.t("common.add_path"), iconPlus, "secondary", add)
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Icon(iconLock).Style(s.Width(13), s.Height(13), s.TextColor(colorDim))
				ui.Text(a.t("common.files_stay_local")).Style(s.FontSize(12), s.TextColor(colorDim))
			})
		})
	})
}

func (a *App) toolFileList(b *toolBench, status BatchStatus) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(12, 16),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(colorLine),
		s.Justify(s.SpaceBetween),
		s.Align(s.Center),
		s.Gap(12),
		s.NoShrink(true),
	).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
			a.statusIcon(status)
			ui.Text(func() string {
				switch status {
				case BatchRunning:
					return a.t("tool.working")
				case BatchFinished:
					return a.t("tool.finished")
				case BatchError:
					return a.t("tool.failed")
				case BatchEmpty, BatchFiles:
				}

				if n := len(b.files.Get()); n != 1 {
					return a.t("tool.many_files", n)
				}

				return a.t("tool.one_file")
			}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
			ui.Text(func() string {
				var total int64
				for _, f := range b.files.Get() {
					total += f.Size
				}

				if results := b.results.Get(); len(results) > 0 {
					return FormatBytes(total) + " → " + a.resultSummary(results)
				}

				return FormatBytes(total)
			}).Style(s.FontSize(12), s.TextColor(colorMuted))
		})

		if status != BatchRunning {
			ui.Row().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
				if b.spec.max > 1 {
					ActionButton(
						a.t("common.add_files"),
						iconPlus,
						"secondary",
						func() { a.PickToolFilesAsync(b.name) },
					)
				}

				ActionButton(a.t("common.clear"), iconTrash, "quiet", func() { a.ClearTool(b.name) })
			})
		}
	})

	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			list := b.files.Get()
			results := b.results.Get()

			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(6)).Children(func() {
				for i, f := range list {
					a.toolFileRow(b, status, i, len(list), f)
				}

				if len(results) > 0 {
					a.toolResults(b.name, results)
				} else if b.spec.max > 1 && status != BatchRunning && len(list) < b.spec.max {
					dropMore(a.t("tool.drop_more"))
				}
			})
		})
	})
}

func (a *App) statusIcon(status BatchStatus) {
	switch status {
	case BatchFinished:
		ui.Icon(iconCircleCheck).Style(s.Width(18), s.Height(18), s.TextColor(colorOk), s.NoShrink(true))
	case BatchError:
		ui.Icon(iconCircleAlert).Style(s.Width(18), s.Height(18), s.TextColor(colorDanger), s.NoShrink(true))
	case BatchRunning:
		ui.Icon(iconRefresh).Style(s.Width(18), s.Height(18), s.TextColor(colorAccent), s.NoShrink(true))
	case BatchEmpty, BatchFiles:
	}
}

func (a *App) toolFileRow(b *toolBench, status BatchStatus, index, total int, f benchFile) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(8, 10),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(colorLine),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
			if b.spec.max > 1 {
				ui.Text(strconv.Itoa(index+1)).Style(styleMono, s.FontSize(12), s.TextColor(colorMuted), s.Width(22))
			}

			fileTile(iconFileText, colorMuted)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(f.Name).
					Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
				ui.Text(f.Tag+" · "+FormatBytes(f.Size)).Style(s.FontSize(12), s.TextColor(colorMuted))
			})
		})

		if status == BatchRunning {
			return
		}

		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if b.spec.max > 1 {
				ui.Button("").
					Label(a.t("pdf.move_up", f.Name)).
					Style(styleIconBtn).
					Disabled(index == 0).
					OnClick(func() {
						a.MoveToolFile(b.name, index, -1)
					}).
					Children(func() {
						ui.Icon(iconArrowUp).Style(s.Width(14), s.Height(14))
					})
				ui.Button("").Label(a.t("pdf.move_down", f.Name)).Style(styleIconBtn).Disabled(index == total-1).
					OnClick(func() { a.MoveToolFile(b.name, index, 1) }).
					Children(func() {
						ui.Icon(iconArrowDown).Style(s.Width(14), s.Height(14))
					})
			}

			ui.Button("").Label(a.t("common.remove_item", f.Name)).Style(styleIconBtn).OnClick(func() {
				a.RemoveToolFile(b.name, f.ID)
			}).Children(func() {
				ui.Icon(iconX).Style(s.Width(14), s.Height(14))
			})
		})
	})
}

func fileTile(icon *ui.SVG, tone s.Color) {
	ui.Box().Style(
		s.Width(34),
		s.Height(34),
		s.Radius(7),
		s.Background(colorRaised),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	).Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(tone))
	})
}

func (a *App) toolResults(tool string, results []savedFile) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Margin(8, 0, 0, 0),
		s.Padding(12, 14),
		s.Gap(8),
		s.Radius(10),
		s.Background(colorOkSoft),
		s.BorderWidth(1),
		s.BorderColor(colorOk),
	).Children(func() {
		ui.Text(a.t("tool.results")).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
		ui.Text(a.t("common.results_saved_to", shortOutputDir(a.OutputDir.Peek()))).
			Style(s.FontSize(12), s.TextColor(colorMuted))

		for _, r := range results {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
					fileTile(iconFileText, colorOk)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(r.Name).
							Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
						ui.Text(FormatBytes(r.Bytes)).Style(styleMono, s.FontSize(12), s.TextColor(colorMuted))
					})
				})

				if canOpenResult(tool, r.Name) {
					ui.Button("").Label(a.t("tool.open_file", r.Name)).Style(styleSecondaryBtn, s.NoShrink(true)).
						OnClick(func() { a.OpenResult(tool, r.Path) }).
						Children(func() {
							ui.Text(a.t("tool.open")).Style(s.FontSize(13), s.FontWeight(s.Semibold))
						})
				}
			})
		}
	})
}

// dropMore says that what is left of the file panel is still a drop target.
func dropMore(label string) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Padding(14),
		s.Margin(8, 0, 0, 0),
		s.Radius(8),
		s.BorderWidth(1),
		s.BorderStyle(s.Dashed),
		s.BorderColor(colorLine),
		s.Align(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(colorDim))
	})
}

// resultSummary is how many files a run wrote and their size.
func (a *App) resultSummary(results []savedFile) string {
	var total int64
	for _, r := range results {
		total += r.Bytes
	}

	count := a.t("tool.one_file")
	if len(results) != 1 {
		count = a.t("tool.many_files", len(results))
	}

	return count + " · " + FormatBytes(total)
}

// toolURLZone stands where the files would be for a tool that takes a link.
func (a *App) toolURLZone(b *toolBench, status BatchStatus) {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(10)).Children(func() {
			if value, ok := b.form.text[urlField]; ok {
				label, _ := lookupOption(a.localePeek(), b.name, urlField, "")
				ui.Text(label).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.TextInput(value).
					Placeholder("https://").
					OnSubmit(func() { a.RunTool(b.name) }).
					Label(label).
					Disabled(status == BatchRunning).
					Style(styleField, s.FontSize(13), s.Padding(10, 12))

				if hint, ok := lookupOption(a.localePeek(), b.name, urlField, ".hint"); ok {
					ui.Text(hint).Style(s.FontSize(12), s.TextColor(colorMuted))
				}
			}

			ui.Dynamic(func() {
				if results := b.results.Get(); len(results) > 0 {
					a.toolResults(b.name, results)
				}
			})
		})
	})
}

func (a *App) toolOptionsPanel(b *toolBench, ready bool, missing []string) {
	locked := func() bool { return b.status.Get() == BatchRunning }

	ui.Column().Style(
		stylePanel,
		s.Width(350),
		s.NoShrink(true),
		s.Height(s.Fill),
		s.Padding(16),
		s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("common.options")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
			ui.Show(locked, func() {
				StateTag(a.t("common.locked_while_running"), ToneMuted, iconLock)
			})
		})

		if !ready {
			reason := a.missingEngineReason(missing)
			// whisper.cpp alone is not enough: the tool also needs a model.
			if len(missing) == 0 && b.name == tools.NameTranscribe {
				reason = a.t("tool.no_speech_model")
			}

			a.engineMissing(reason)
		}

		fields := slices.DeleteFunc(slices.Clone(b.form.fields), func(f optionField) bool {
			return b.spec.max == 0 && f.key == urlField
		})

		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(2, 2, 8, 2)).Children(func() {
				if b.name == tools.NameTranscribe {
					if slices.Contains(missing, "whisper-cli") {
						a.whisperEnginePanel()
					}
					a.speechModelsPanel()
				}

				if len(fields) == 0 {
					ui.Text(a.t("tool.no_options")).Style(s.FontSize(12), s.TextColor(colorDim))
				}

				for _, f := range fields {
					a.toolField(b, f, locked)
				}
			})
		})
	})
}

func (a *App) missingEngineReason(missing []string) string {
	if len(missing) == 0 {
		return a.t("tool.engine_broken")
	}

	// Two programs of one project read as one thing to install.
	var names []string

	for _, engine := range missing {
		if title := engineTitles[engine]; !slices.Contains(names, title) {
			names = append(names, title)
		}
	}

	return a.t("tool.engine_missing", strings.Join(names, ", "))
}

func (a *App) toolField(b *toolBench, f optionField, locked func() bool) {
	loc := a.localePeek()
	label, _ := lookupOption(loc, b.name, f.key, "")
	hint, hasHint := lookupOption(loc, b.name, f.key, ".hint")

	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		switch f.kind {
		case fieldFlag:
			ui.Switch(b.form.flags[f.key], label).Disabled(locked)
		case fieldMulti:
			ui.Text(label).Style(styleLabel)

			for _, value := range f.choices {
				ui.Checkbox(b.form.flags[f.key+"/"+value], choiceLabel(loc, f.key, value)).Disabled(locked)
			}
		case fieldChoice:
			ui.Text(label).Style(styleLabel)
			a.choiceSelect(b.form.text[f.key], f, label, locked)
		case fieldList, fieldPairs:
			ui.Text(label).Style(styleLabel)
			ui.TextArea(b.form.text[f.key]).
				Label(label).
				Disabled(locked).
				Style(styleField, styleMono, s.Height(84))
		default:
			ui.Text(label).Style(styleLabel)
			input := ui.TextInput(b.form.text[f.key]).Placeholder(numberRange(f))
			if f.kind == fieldSecret {
				input.Password(true)
			}

			input.Label(label).Disabled(locked).Style(styleField)
		}

		if hasHint {
			ui.Text(hint).Style(styleHint)
		}
	})
}

// choiceSelect shows translated labels over the values the tool takes.
func (a *App) choiceSelect(value *ui.Signal[string], f optionField, label string, locked func() bool) {
	loc := a.localePeek()

	labels := make([]string, len(f.choices))
	for i, choice := range f.choices {
		labels[i] = choiceLabel(loc, f.key, choice)
	}

	shown := ui.NewSignal(choiceLabel(loc, f.key, value.Peek()))
	ui.Watch(shown.Get, func(picked, _ string) {
		if i := slices.Index(labels, picked); i >= 0 && f.choices[i] != value.Peek() {
			value.Set(f.choices[i])
		}
	})

	ui.Select(shown, labels).Label(label).Disabled(locked).Style(s.Width(s.Fill))
}

// numberRange is the placeholder of a bounded number.
func numberRange(f optionField) string {
	if f.kind != fieldNumber || !f.hasMin || !f.hasMax {
		return ""
	}

	return strconv.FormatFloat(f.min, 'f', -1, 64) + " – " + strconv.FormatFloat(f.max, 'f', -1, 64)
}

func (a *App) toolRunBar(b *toolBench, ready bool) {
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
			a.coreMeter(func() int {
				if b.status.Get() == BatchRunning {
					return 1
				}

				return 0
			}, a.TotalCores)
			ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
				ui.Text(func() string {
					if b.status.Get() == BatchRunning {
						return a.t("tool.using_one_core", a.TotalCores)
					}

					return a.t("tool.will_use_one_core", a.TotalCores)
				}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.Text(func() string {
					return a.t("common.saves_to", shortOutputDir(a.OutputDir.Get()))
				}).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
			})
		})

		ui.Show(func() bool { return b.status.Get() == BatchRunning }, func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.ProgressBar(b.progress).
					Label(a.t("tool.progress_label")).
					Style(s.Width(160), s.Height(6), s.Radius(3))
				ui.Text(func() string {
					return fmt.Sprintf("%.0f%%", b.progress.Get()*100)
				}).Style(styleMono, s.FontSize(12), s.TextColor(colorText))
			})
		})

		ui.DynamicOn(b.status.Get, func(status BatchStatus) {
			run := func() { a.RunTool(b.name) }
			idle := func() bool {
				if !ready {
					return true
				}

				if b.spec.max == 0 {
					return strings.TrimSpace(b.form.text[urlField].Get()) == ""
				}

				return len(b.files.Get()) < b.spec.min
			}

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				switch status {
				case BatchEmpty, BatchFiles:
					ActionButton(a.t("common.save_to"), iconFolder, "secondary", a.PickOutputDirAsync)
					ActionButton(a.t("tool.start"), iconArrowRight, "primary", run).Disabled(idle)
				case BatchRunning:
					ActionButton(a.t("common.cancel"), iconX, "danger", func() { a.CancelTool(b.name) })
				case BatchFinished:
					if b.spec.max > 0 {
						ActionButton(a.t("tool.start_over"), iconPlus, "secondary", func() { a.ClearTool(b.name) })
					} else {
						ActionButton(a.t("tool.start"), iconRefresh, "secondary", run).Disabled(idle)
					}

					ActionButton(a.t("common.open_output_folder"), iconFolderOpen, "primary", a.OpenOutputFolder)
				case BatchError:
					ActionButton(a.t("common.save_to"), iconFolder, "secondary", a.PickOutputDirAsync)
					ActionButton(a.t("common.try_again"), iconRefresh, "primary", run).Disabled(idle)
				}
			})
		})
	})
}
