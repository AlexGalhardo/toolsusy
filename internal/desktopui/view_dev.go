package desktopui

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// devScreens are the screens of the developer, Brazil and LLM tools.
var devScreens = map[string]func(*App){
	"qr-generate":      (*App).qrView,
	"markdown-notes":   (*App).notesView,
	"wifi-password":    (*App).wifiView,
	"todo-list":        (*App).todoView,
	"network-tools":    (*App).networkView,
	"system-info":      (*App).sysinfoView,
	"regex-playground": (*App).regexView,
	"json-schema":      (*App).schemaView,
	"diff":             (*App).diffView,
	"hash":             (*App).hashView,
	"password":         (*App).passwordView,
	"uuid":             (*App).uuidView,
	"base64":           (*App).base64View,
	"jwt-decode":       (*App).jwtView,
	"cpf-cnpj":         (*App).documentsView,
	"cep-lookup":       (*App).cepView,
	"cnpj-lookup":      (*App).cnpjView,
	"fake-person":      (*App).peopleView,
	"token-count":      (*App).tokensView,
	"llm-clean":        (*App).cleanView,
	"llm-cost":         (*App).costView,
	"chat-template":    (*App).chatView,
}

// maxPreview is how much of a result is drawn; Copy and Save take all of it.
const maxPreview = 16 << 10

// preview cuts a result at a character for drawing.
func preview(text string) (shown string, cut bool) {
	if len(text) <= maxPreview {
		return text, false
	}

	end := maxPreview
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}

	return text[:end], true
}

// devView draws the header of a developer tool and its screen, which scrolls
// when the window is short.
func (a *App) devView(name string) {
	entry, ok := a.FindTool(name)
	screen, known := devScreens[name]

	if !ok || !known {
		return
	}

	a.pageHeader(
		a.groupLabel(entry.Group)+"  /  "+entry.Title,
		entry.Title,
		a.t("dev.subtitle."+name),
		func() {
			a.offlineBadge(entry.Online)
			a.benchFavouriteButton(name, a.t("common.toggle_favourite"))
		},
	)

	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(14), s.Padding(0, 2, 8, 0)).Children(func() {
			screen(a)

			ui.Show(func() bool { return a.dev.notice.Get().at == "" && a.dev.notice.Get().text != "" }, func() {
				a.devBanner(ToneDanger, func() string { return a.dev.notice.Get().text })
			})
		})
	})
}

// devRow lays its children side by side with the same width.
func devRow(children func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Stretch)).Children(children)
}

// devBar is a panel holding a screen's controls.
func devBar(children func()) {
	ui.Row().Style(
		stylePanel,
		s.Width(s.Fill),
		s.Padding(10, 14),
		s.Gap(12),
		s.Wrap(true),
		s.Align(s.Center),
	).Children(children)
}

// devPanel is a titled card with actions beside the title.
func devPanel(title string, actions, body func()) {
	ui.Column().Style(stylePanel, s.Grow(1), s.MinWidth(0), s.Background(colorBg)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(8, 12),
			s.Gap(8),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(colorLine),
		).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				if actions != nil {
					actions()
				}
			})
		})
		body()
	})
}

// devNoticeText shows what the last action of the control named at did.
func (a *App) devNoticeText(at string) {
	ui.Show(func() bool { return a.dev.notice.Get().at == at && a.dev.notice.Get().text != "" }, func() {
		ui.Text(func() string { return a.dev.notice.Get().text }).Style(s.FontSize(12), s.Dynamic(func() s.Attr {
			if a.dev.notice.Get().failed {
				return s.TextColor(colorDanger)
			}

			return s.TextColor(colorOk)
		}))
	})
}

// devInput is a field for text or code that also takes a dropped or picked
// file. name is what a screen reader calls it, and is not repeated on a screen.
func (a *App) devInput(name string, value *ui.Signal[string], height float32) {
	load := func(path string) { a.loadDevText(name, path, value) }

	devPanel(name, func() {
		a.devNoticeText(name)
		ActionButton(a.t("data.paste"), iconCopy, "quiet", func() {
			if clip := ui.Current().Clipboard().Text(); clip != "" {
				value.Set(clip)
			}
		}).Label(a.t("dev.paste_into", name))
		ActionButton(a.t("dev.open_file"), iconFolderOpen, "quiet", func() { a.pickDevFile(load) }).
			Label(a.t("dev.open_file_into", name))
		ActionButton(a.t("common.clear"), iconTrash, "quiet", func() {
			value.Set("")
			a.dev.notice.Set(devNotice{})
		}).Label(a.t("dev.clear_field", name))
	}, func() {
		area := ui.TextArea(value).Label(name).Placeholder(a.t("dev.input_placeholder")).Style(
			s.Width(s.Fill),
			s.Height(height),
			styleMono,
			s.FontSize(13),
			s.Padding(12),
			s.Background(colorBg),
			s.BorderWidth(0),
			s.TextColor(colorText),
		)
		area.OnFileDrop(func(paths []string) {
			if len(paths) > 0 {
				load(paths[0])
			}
		})
	})
}

// copyButton writes text to the clipboard. name is what it copies.
func (a *App) copyButton(name string, text func() string) {
	ActionButton(a.t("dev.copy"), iconCopy, "quiet", func() {
		if v := text(); v != "" {
			ui.Current().WriteClipboard(v)
			a.dev.notice.Set(devNotice{at: name, text: a.t("data.copied")})
		}
	}).Label(a.t("dev.copy_named", name))
}

// devOutput is a read-only result with Copy and Save. file is the name it is
// saved under.
func (a *App) devOutput(name, file string, text func() string) {
	devPanel(name, func() {
		a.devNoticeText(name)
		a.copyButton(name, text)
		ActionButton(a.t("data.save"), iconDownload, "secondary", func() {
			if v := text(); v != "" {
				a.saveText(v, file, func(said string, failed bool) {
					a.dev.notice.Set(devNotice{at: name, text: said, failed: failed})
				})
			}
		}).Label(a.t("dev.save_named", name))
	}, func() {
		ui.Dynamic(func() {
			shown, cut := preview(text())

			ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8), s.MinHeight(60)).Children(func() {
				ui.Text(shown).Selectable().Style(styleMono, s.FontSize(13), s.TextColor(colorText), s.LineHeight(1.45))

				if cut {
					ui.Text(a.t("dev.preview_cut", maxPreview>>10)).Style(s.FontSize(12), s.TextColor(colorWarn))
				}
			})
		})
	})
}

// devBanner is a full-width message, read out when it is an error.
// Error and warning banners also include a one-click "Report" button opening a
// pre-filled, sanitized GitHub issue.
func (a *App) devBanner(tone Tone, text func() string) {
	fg, bg := toneColors(tone)
	icon := iconCircleAlert

	if tone == ToneOk {
		icon = iconCircleCheck
	}

	row := ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(10, 14),
		s.Radius(8),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(fg),
		s.Gap(10),
		s.Align(s.Center),
	)
	if tone == ToneDanger {
		row.Role(ui.RoleAlert)
	}

	row.Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(fg), s.NoShrink(true))
		ui.Text(text).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(colorText))
		if tone == ToneDanger || tone == ToneWarn {
			severity := "warning"
			if tone == ToneDanger {
				severity = "error"
			}
			a.reportIssueButton(severity, a.currentArea(), text)
		}
	})
}

// devHint is the fine print under a screen.
func devHint(text string) {
	ui.Text(text).Style(s.FontSize(12), s.TextColor(colorDim), s.LineHeight(1.5))
}

// devField is a one-line field under its label.
func devField(label string, value *ui.Signal[string], placeholder string) *ui.TextInputElement {
	var input *ui.TextInputElement

	ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(6)).Children(func() {
		ui.Text(label).Style(styleLabel)
		input = ui.TextInput(value).Placeholder(strings.TrimSpace(placeholder))
		input.Label(label).Style(styleField, styleMono, s.FontSize(13))
	})

	return input
}

// devLines is a list of label and value rows, each with its copy button.
func (a *App) devLines(rows [][2]string) {
	ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(4, 14)).Children(func() {
		for i, row := range rows {
			line := ui.Row().Style(s.Width(s.Fill), s.Padding(8, 0), s.Gap(12), s.Align(s.Center))
			if i > 0 {
				line.Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(colorLine))
			}

			line.Children(func() {
				ui.Text(row[0]).Style(s.Width(150), s.NoShrink(true), s.FontSize(13), s.TextColor(colorMuted))
				ui.Text(row[1]).Selectable().
					Style(s.Grow(1), s.MinWidth(0), styleMono, s.FontSize(13), s.TextColor(colorText))
				a.devNoticeText(row[0])
				a.copyButton(row[0], func() string { return row[1] })
			})
		}
	})
}
