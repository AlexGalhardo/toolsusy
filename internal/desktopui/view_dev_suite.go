package desktopui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
	"github.com/AlexGalhardo/toolsusy/internal/netdiag"
	"github.com/AlexGalhardo/toolsusy/internal/notes"
	"github.com/AlexGalhardo/toolsusy/internal/qrcode"
	"github.com/AlexGalhardo/toolsusy/internal/sysinfo"
	"github.com/AlexGalhardo/toolsusy/internal/todos"
	"github.com/AlexGalhardo/toolsusy/internal/wifipass"
)

// --- 1. QR Code Generator ---

var (
	qrLevels = []qrcode.Level{qrcode.LevelL, qrcode.LevelM, qrcode.LevelQ, qrcode.LevelH}
	qrSizes  = []int{256, 512, 1024}
)

type qrScreen struct {
	payload   *ui.Signal[string]
	eccIdx    *ui.Signal[int]
	sizeIdx   *ui.Signal[int]
	bitmap    *ui.Signal[*ui.Bitmap]
	svgOut    *ui.Signal[string]
	embedHTML *ui.Signal[string]
	shareLink *ui.Signal[string]
	meta      *ui.Signal[string]
	errText   *ui.Signal[string]
}

func renderQRBitmap(m *qrcode.Matrix, opts qrcode.RenderOptions) (*ui.Bitmap, error) {
	pal, err := qrcode.RenderImage(m, opts)
	if err != nil {
		return nil, err
	}
	b := pal.Bounds()
	rgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), pal, b.Min, draw.Src)
	return ui.NewBitmap(rgba), nil
}

func newQRScreen() qrScreen {
	initialPayload := "https://alexgalhardo.github.io/toolsusy/"
	scr := qrScreen{
		payload:   ui.NewSignal(initialPayload),
		eccIdx:    ui.NewSignal(1),
		sizeIdx:   ui.NewSignal(1),
		bitmap:    ui.NewSignalFunc[*ui.Bitmap](nil, nil),
		svgOut:    ui.NewSignal(""),
		embedHTML: ui.NewSignal(""),
		shareLink: ui.NewSignal(""),
		meta:      ui.NewSignal(""),
		errText:   ui.NewSignal(""),
	}
	scr.rebuild()
	return scr
}

func (v qrScreen) currentMatrix() (*qrcode.Matrix, qrcode.RenderOptions, error) {
	lvl := qrLevels[v.eccIdx.Peek()%len(qrLevels)]
	sizePx := qrSizes[v.sizeIdx.Peek()%len(qrSizes)]
	m, err := qrcode.Encode(v.payload.Peek(), lvl)
	if err != nil {
		return nil, qrcode.RenderOptions{}, err
	}
	return m, qrcode.RenderOptions{SizePx: sizePx, Margin: 4}, nil
}

func (v qrScreen) rebuild() {
	m, opts, err := v.currentMatrix()
	if err != nil {
		v.errText.Set(err.Error())
		v.bitmap.Set(nil)
		v.svgOut.Set("")
		v.embedHTML.Set("")
		v.shareLink.Set("")
		v.meta.Set("")
		return
	}
	svg, err := qrcode.RenderSVG(m, opts)
	if err != nil {
		v.errText.Set(err.Error())
		return
	}
	bmp, err := renderQRBitmap(m, qrcode.RenderOptions{SizePx: 320, Margin: 4})
	if err != nil {
		v.errText.Set(err.Error())
		return
	}
	embed, _ := qrcode.RenderEmbedHTML(m, opts, "Toolsusy QR Code")
	v.errText.Set("")
	v.bitmap.Set(bmp)
	v.svgOut.Set(svg)
	v.embedHTML.Set(embed)
	v.shareLink.Set(qrcode.ShareLink(v.payload.Peek(), m.Level))
	v.meta.Set(fmt.Sprintf("Version %d · %dx%d · ECC %s · %dpx", m.Version, m.Size, m.Size, m.Level, opts.SizePx))
}

func (a *App) qrView() {
	v := a.dev.qr

	type qrInput struct {
		payload string
		ecc     int
		size    int
	}
	ui.Watch(func() qrInput {
		return qrInput{
			payload: v.payload.Get(),
			ecc:     v.eccIdx.Get(),
			size:    v.sizeIdx.Get(),
		}
	}, func(_, _ qrInput) {
		v.rebuild()
	})

	saveQR := func(filename string, encode func(*qrcode.Matrix, qrcode.RenderOptions) ([]byte, error)) {
		m, opts, err := v.currentMatrix()
		if err != nil {
			a.dev.notice.Set(devNotice{at: "qr", text: err.Error(), failed: true})
			return
		}
		data, err := encode(m, opts)
		if err != nil {
			a.dev.notice.Set(devNotice{at: "qr", text: err.Error(), failed: true})
			return
		}
		a.saveBytes(data, filename, func(said string, failed bool) {
			a.dev.notice.Set(devNotice{at: "qr", text: said, failed: failed})
		})
	}

	copyQR := func(text string) {
		if text == "" {
			return
		}
		ui.Current().WriteClipboard(text)
		a.dev.notice.Set(devNotice{at: "qr", text: a.t("data.copied")})
	}

	devBar(func() {
		devField(a.t("suite.qr.payload"), v.payload, "https://...")
		ui.Segmented(v.eccIdx, "L", "M", "Q", "H").Label("ECC")
		ui.Segmented(v.sizeIdx, "256px", "512px", "1024px").Label(a.t("suite.qr.size"))
		ActionButton(a.t("suite.qr.generate"), iconSparkles, "primary", v.rebuild)
		ActionButton(a.t("suite.qr.print"), iconPrinter, "secondary", func() {
			m, opts, err := v.currentMatrix()
			if err != nil {
				return
			}
			pngBytes, err := qrcode.RenderPNG(m, opts)
			if err != nil {
				return
			}
			tmp := filepath.Join(os.TempDir(), "toolsusy-qr.png")
			if err := os.WriteFile(tmp, pngBytes, 0o600); err == nil {
				a.PrintLocalFile(tmp)
			}
		})
		a.devNoticeText("qr")
	})

	ui.Show(func() bool { return v.errText.Get() != "" }, func() {
		a.devBanner(ToneDanger, func() string { return v.errText.Get() })
	})
	ui.Show(func() bool { return v.meta.Get() != "" }, func() {
		a.devBanner(ToneOk, func() string { return v.meta.Get() })
	})

	// Visual scannable QR code card alongside complete multi-format download & share actions.
	devRow(func() {
		devPanel(a.t("suite.qr.preview"), nil, func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(18),
				s.Gap(10),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Dynamic(func() {
					bmp := v.bitmap.Get()
					if bmp == nil {
						devHint(a.t("suite.qr.scan_hint"))
						return
					}
					ui.Box().Style(
						s.Padding(12),
						s.Radius(12),
						s.Background(s.Hex("#FFFFFF")),
						s.BorderWidth(1),
						s.BorderColor(colorLine),
						s.Align(s.Center),
						s.Justify(s.Center),
					).Children(func() {
						ui.Image(bmp).Fit(ui.Contain).Style(s.Width(224), s.Height(224))
					})
					devHint(a.t("suite.qr.scan_hint"))
				})
			})
		})

		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(12)).Children(func() {
			devPanel(a.t("suite.qr.downloads"), nil, func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Wrap(true)).Children(func() {
					ActionButton("PNG (.png)", iconDownload, "primary", func() {
						saveQR("qrcode.png", qrcode.RenderPNG)
					})
					ActionButton("JPEG (.jpeg)", iconDownload, "secondary", func() {
						saveQR("qrcode.jpeg", func(m *qrcode.Matrix, opts qrcode.RenderOptions) ([]byte, error) {
							return qrcode.RenderJPEG(m, opts, 95)
						})
					})
					ActionButton("JPG (.jpg)", iconDownload, "secondary", func() {
						saveQR("qrcode.jpg", func(m *qrcode.Matrix, opts qrcode.RenderOptions) ([]byte, error) {
							return qrcode.RenderJPEG(m, opts, 95)
						})
					})
					ActionButton("WebP (.webp)", iconDownload, "secondary", func() {
						saveQR("qrcode.webp", qrcode.RenderWebP)
					})
					ActionButton("SVG (.svg)", iconDownload, "secondary", func() {
						saveQR("qrcode.svg", func(m *qrcode.Matrix, opts qrcode.RenderOptions) ([]byte, error) {
							svg, err := qrcode.RenderSVG(m, opts)
							return []byte(svg), err
						})
					})
					ActionButton("GIF (.gif)", iconDownload, "secondary", func() {
						saveQR("qrcode.gif", qrcode.RenderGIF)
					})
					ActionButton("BMP (.bmp)", iconDownload, "secondary", func() {
						saveQR("qrcode.bmp", qrcode.RenderBMP)
					})
					ActionButton("TIFF (.tiff)", iconDownload, "secondary", func() {
						saveQR("qrcode.tiff", qrcode.RenderTIFF)
					})
					ActionButton("PDF (.pdf)", iconFileText, "secondary", func() {
						saveQR("qrcode.pdf", qrcode.RenderPDF)
					})
				})
			})

			devPanel(a.t("suite.qr.embed_share"), nil, func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Wrap(true)).Children(func() {
					ActionButton(a.t("suite.qr.copy_embed"), iconCodeXML, "secondary", func() {
						copyQR(v.embedHTML.Peek())
					})
					ActionButton(a.t("suite.qr.save_embed"), iconDownload, "quiet", func() {
						doc := "<!doctype html>\n<html>\n<head><meta charset=\"utf-8\"><title>QR Code</title></head>\n" +
							"<body style=\"display:grid;place-items:center;min-height:100vh;margin:0;\">\n" +
							v.embedHTML.Peek() + "\n</body>\n</html>\n"
						a.saveText(doc, "qrcode-embed.html", func(said string, failed bool) {
							a.dev.notice.Set(devNotice{at: "qr", text: said, failed: failed})
						})
					})
					ActionButton(a.t("suite.qr.copy_data_url"), iconCopy, "quiet", func() {
						m, opts, err := v.currentMatrix()
						if err != nil {
							return
						}
						if urlStr, derr := qrcode.RenderDataURL(m, opts); derr == nil {
							copyQR(urlStr)
						}
					})
					ActionButton(a.t("suite.qr.copy_svg"), iconCopy, "quiet", func() {
						copyQR(v.svgOut.Peek())
					})
					ActionButton(a.t("suite.qr.copy_link"), iconLink, "secondary", func() {
						copyQR(v.shareLink.Peek())
					})
					ActionButton(a.t("suite.qr.open_link"), iconExternalLink, "quiet", func() {
						if link := v.shareLink.Peek(); link != "" {
							a.OpenSafeURL(link)
						}
					})
				})
			})
		})
	})

	ui.Dynamic(func() {
		link := v.shareLink.Get()
		embed := v.embedHTML.Get()
		if link == "" && embed == "" {
			return
		}
		a.devLines([][2]string{
			{a.t("suite.qr.share_link"), link},
			{a.t("suite.qr.embed_html"), embed},
		})
	})
}

// --- 2. Markdown Notes ---

type notesScreen struct {
	title   *ui.Signal[string]
	content *ui.Signal[string]
	mode    *ui.Signal[int] // 0 = Split, 1 = Editor, 2 = Preview
}

func newNotesScreen() notesScreen {
	return notesScreen{
		title: ui.NewSignal("Architecture Notes"),
		mode:  ui.NewSignal(0),
		content: ui.NewSignal(
			"# Architecture Notes\n\n" +
				"Write **bold**, *italic*, `inline code`, ~~strikethrough~~, and links like [Toolsusy](https://alexgalhardo.github.io/toolsusy/).\n\n" +
				"Linked: [[Release Checklist]] #work #markdown\n\n" +
				"## Checklist\n\n" +
				"- [x] Pure-Go QR encoder with multi-format export\n" +
				"- [ ] Review network diagnostics on macOS\n\n" +
				"> Live rendered Markdown preview — just like markdownlivepreview.com.\n\n" +
				"| Format | Offline | Engine |\n" +
				"| --- | --- | --- |\n" +
				"| PNG / WebP / PDF | Yes | Pure Go |\n" +
				"| Markdown | Yes | Native UI |\n\n" +
				"```go\nfmt.Println(\"Hello, Toolsusy!\")\n```\n",
		),
	}
}

func (a *App) notesView() {
	v := a.dev.notes

	devBar(func() {
		devField(a.t("suite.notes.title"), v.title, "Note title")
		ui.Segmented(
			v.mode,
			a.t("suite.notes.mode_split"),
			a.t("suite.notes.mode_editor"),
			a.t("suite.notes.mode_preview"),
		).Label("View")
		ActionButton(a.t("suite.notes.export_md"), iconDownload, "secondary", func() {
			a.saveText(v.content.Peek(), "note.md", func(said string, failed bool) {
				a.dev.notice.Set(devNotice{at: "notes", text: said, failed: failed})
			})
		})
		ActionButton(a.t("suite.notes.export_html"), iconDownload, "secondary", func() {
			htmlDoc := "<!doctype html><html><head><meta charset=\"utf-8\"></head><body>" +
				notes.RenderMarkdownHTML(v.content.Peek()) + "</body></html>"
			a.saveText(htmlDoc, "note.html", func(said string, failed bool) {
				a.dev.notice.Set(devNotice{at: "notes", text: said, failed: failed})
			})
		})
		ActionButton(a.t("suite.notes.print"), iconPrinter, "quiet", func() {
			htmlDoc := "<!doctype html><html><head><meta charset=\"utf-8\"></head><body>" +
				notes.RenderMarkdownHTML(v.content.Peek()) + "</body></html>"
			tmp := filepath.Join(os.TempDir(), "toolsusy-note.html")
			if err := os.WriteFile(tmp, []byte(htmlDoc), 0o600); err == nil {
				a.PrintLocalFile(tmp)
			}
		})
		a.devNoticeText("notes")
	})

	previewCard := func() {
		devPanel(a.t("suite.notes.live_preview"), func() {
			a.copyButton("notes-md", func() string { return v.content.Peek() })
		}, func() {
			ui.Dynamic(func() {
				ui.Box().Style(s.Width(s.Fill), s.Padding(10)).Children(func() {
					markdownPreviewView(v.content.Get())
				})
			})
		})
	}

	ui.Dynamic(func() {
		switch v.mode.Get() {
		case 1: // Editor only
			a.devInput(a.t("suite.notes.markdown"), v.content, 360)
		case 2: // Preview only
			previewCard()
		default: // Split side-by-side (like markdownlivepreview.com)
			devRow(func() {
				a.devInput(a.t("suite.notes.markdown"), v.content, 380)
				previewCard()
			})
		}
	})

	ui.Dynamic(func() {
		md := v.content.Get()
		words, chars := notes.WordStats(md)
		tags := notes.ExtractTags(md)
		links := notes.ExtractWikilinks(md)
		a.devLines([][2]string{
			{a.t("suite.notes.stats"), fmt.Sprintf("%d words · %d chars", words, chars)},
			{a.t("suite.notes.tags"), strings.Join(tags, ", ")},
			{a.t("suite.notes.wikilinks"), strings.Join(links, ", ")},
		})
	})
}

// --- 3. Connected Wi-Fi Password Viewer (Local-only) ---

type wifiScreen struct {
	loading, revealing, revealed *ui.Signal[bool]
	result                       *ui.Signal[wifipass.Result]
	errText                      *ui.Signal[string]
	// network is the name a passphrase is asked for; secret is what came back.
	network *ui.Signal[string]
	secret  *ui.Signal[wifiSecret]

	inspect  func(context.Context) (wifipass.Result, error)
	password func(context.Context, string) (string, string, error)
}

type wifiSecret struct{ ssid, password string }

func newWifiScreen() wifiScreen {
	return wifiScreen{
		loading:   ui.NewSignal(false),
		revealing: ui.NewSignal(false),
		revealed:  ui.NewSignal(false),
		result:    ui.NewSignalFunc(wifipass.Result{}, nil),
		errText:   ui.NewSignal(""),
		network:   ui.NewSignal(""),
		secret:    ui.NewSignal(wifiSecret{}),
		inspect:   wifipass.Inspect,
		password:  wifipass.ProfilePassword,
	}
}

// inspectWiFi reads the connection and the saved networks off the UI thread.
func (a *App) inspectWiFi() {
	v, ctx := a.dev.wifi, a.dev.ctx
	if v.loading.Peek() {
		return
	}

	v.loading.Set(true)
	v.errText.Set("")

	post := a.sessionPost()

	a.run(func() {
		res, err := v.inspect(ctx)
		post(func() {
			v.loading.Set(false)

			if err != nil {
				v.errText.Set(a.wifiError(err))
				return
			}

			v.result.Set(res)
			v.secret.Set(wifiSecret{})
			v.revealed.Set(false)

			if res.Connected != nil && res.Connected.SSID != "" {
				v.network.Set(res.Connected.SSID)
			}
		})
	})
}

// revealWiFiPassword reads one saved passphrase. The system may ask for an
// administrator, so only a click gets here, and it waits off the UI thread.
func (a *App) revealWiFiPassword(ssid string) {
	v, ctx := a.dev.wifi, a.dev.ctx
	if v.revealing.Peek() {
		return
	}

	v.network.Set(ssid)
	v.revealing.Set(true)
	v.errText.Set("")
	v.secret.Set(wifiSecret{})

	post := a.sessionPost()

	a.run(func() {
		_, password, err := v.password(ctx, ssid)
		post(func() {
			v.revealing.Set(false)

			if err != nil {
				v.errText.Set(a.wifiError(err))
				return
			}

			v.secret.Set(wifiSecret{ssid: ssid, password: password})
			v.revealed.Set(true)
		})
	})
}

func (a *App) wifiError(err error) string {
	for _, known := range []struct {
		target error
		key    string
	}{
		{wifipass.ErrPasswordNotFound, "suite.wifi.not_found"},
		{wifipass.ErrAccessDenied, "suite.wifi.denied"},
		{wifipass.ErrInvalidSSID, "suite.wifi.invalid_name"},
		{context.DeadlineExceeded, "suite.wifi.timeout"},
	} {
		if errors.Is(err, known.target) {
			return a.t(known.key)
		}
	}

	return err.Error()
}

func (a *App) wifiView() {
	v := a.dev.wifi
	inspected := func() bool { return v.result.Get().OS != "" }
	masked := func(password string) string {
		if v.revealed.Get() {
			return password
		}

		return strings.Repeat("•", 12)
	}

	devBar(func() {
		ActionButton(a.t("suite.wifi.inspect"), iconSearch, "primary", a.inspectWiFi).Disabled(v.loading)
		ActionButton(a.t("suite.wifi.toggle_reveal"), iconCopy, "secondary", func() {
			v.revealed.Set(!v.revealed.Peek())
		})
		devHint(a.t("suite.wifi.local_only"))
	})

	ui.Show(func() bool { return v.errText.Get() != "" }, func() {
		a.devBanner(ToneDanger, func() string { return v.errText.Get() })
	})

	ui.Dynamic(func() {
		res := v.result.Get()
		if res.OS == "" {
			devHint(a.t("suite.wifi.empty"))
			return
		}

		for _, warning := range res.Warnings {
			a.devBanner(ToneWarn, func() string { return warning })
		}

		if res.Connected == nil {
			devHint(a.t("suite.wifi.not_connected"))
			return
		}

		name := res.Connected.SSID
		if res.Connected.SSIDHidden {
			name = a.t("suite.wifi.name_hidden")
		}

		lines := [][2]string{{"SSID", name}, {a.t("suite.wifi.security"), res.Connected.Security}}
		if res.Connected.SignalPct > 0 {
			lines = append(lines, [2]string{a.t("suite.wifi.signal"), fmt.Sprintf("%d%%", res.Connected.SignalPct)})
		}

		if res.Connected.Password != "" {
			lines = append(lines, [2]string{a.t("suite.wifi.password"), masked(res.Connected.Password)})
		}

		a.devLines(lines)
	})

	ui.Show(inspected, func() {
		if v.result.Peek().OS == "darwin" {
			devHint(a.t("suite.wifi.admin_prompt"))
		}

		devBar(func() {
			submit := func() { a.revealWiFiPassword(v.network.Peek()) }
			ui.Column().Style(s.Grow(1), s.MinWidth(220)).Children(func() {
				labeledTextInput(
					a.t("suite.wifi.network_name"), a.t("suite.wifi.network_placeholder"), v.network, false, submit,
				)
			})
			ActionButton(a.t("suite.wifi.show_password"), iconEye, "secondary", submit).Disabled(v.revealing)
		})

		ui.Show(v.revealing.Get, func() { devHint(a.t("suite.wifi.waiting")) })

		ui.Dynamic(func() {
			secret := v.secret.Get()
			if secret.ssid == "" {
				return
			}

			a.devLines([][2]string{
				{"SSID", secret.ssid},
				{a.t("suite.wifi.password"), masked(secret.password)},
			})
			devBar(func() {
				a.copyButton(a.t("suite.wifi.password"), func() string { return secret.password })
				a.devNoticeText(a.t("suite.wifi.password"))
			})
		})

		ui.Dynamic(func() {
			profiles := v.result.Get().Profiles
			if len(profiles) == 0 {
				return
			}

			devPanel(a.t("suite.wifi.saved", len(profiles)), nil, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(6)).Children(func() {
					for _, profile := range profiles {
						ui.Row().
							Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Justify(s.SpaceBetween)).
							Children(func() {
								ui.Text(profile.SSID).Style(s.FontSize(13), s.TextColor(colorText))
								ActionButton(a.t("suite.wifi.show_password"), iconEye, "quiet", func() {
									a.revealWiFiPassword(profile.SSID)
								}).Label(a.t("suite.wifi.show_password_of", profile.SSID)).Disabled(v.revealing)
							})
					}
				})
			})
		})
	})
}

// --- 4. Categorized TodoList (Google Tasks-style) ---

var todoListPalette = []string{"#86abff", "#58d391", "#e8b552", "#ff8f86", "#de9bd6", "#4fc9cf"}

type todoScreen struct {
	selectedView  *ui.Signal[string] // "all", "starred", or a category ID
	newListInput  *ui.Signal[string]
	taskInput     *ui.Signal[string]
	detailsInput  *ui.Signal[string]
	dueInput      *ui.Signal[string]
	newStarred    *ui.Signal[bool]
	showCompleted *ui.Signal[bool]
	showMarkdown  *ui.Signal[bool]
	cats          *ui.Signal[[]todos.Category]
	items         *ui.Signal[[]todos.Item]
}

func newTodoScreen() todoScreen {
	today := time.Now().Format("2006-01-02")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	return todoScreen{
		selectedView:  ui.NewSignal("c1"),
		newListInput:  ui.NewSignal(""),
		taskInput:     ui.NewSignal(""),
		detailsInput:  ui.NewSignal(""),
		dueInput:      ui.NewSignal(""),
		newStarred:    ui.NewSignal(false),
		showCompleted: ui.NewSignal(true),
		showMarkdown:  ui.NewSignal(false),
		cats: ui.NewSignalFunc([]todos.Category{
			{ID: "c1", Name: "My Tasks", Color: "#86abff"},
			{ID: "c2", Name: "Filmes 2027", Color: "#58d391"},
			{ID: "c3", Name: "Livros para ler", Color: "#e8b552"},
		}, nil),
		items: ui.NewSignalFunc([]todos.Item{
			{
				ID:         "i1",
				CategoryID: "c1",
				Title:      "Review Toolsusy v0.14.1 release notes",
				Notes:      "Verify macOS RPA, QR multi-format exports and Markdown preview",
				Priority:   "high",
				DueDate:    today,
			},
			{
				ID:         "i2",
				CategoryID: "c1",
				Title:      "Share offline toolbox with the team",
				Notes:      "Include desktop installers and Docker Compose snippet",
				Priority:   "medium",
				DueDate:    tomorrow,
			},
			{
				ID:         "i3",
				CategoryID: "c1",
				Title:      "Configure local SQLite backups",
				Priority:   "medium",
				Completed:  true,
			},
			{
				ID:         "i4",
				CategoryID: "c2",
				Title:      "Dune: Messiah",
				Notes:      "IMAX opening weekend",
				Priority:   "high",
				DueDate:    "2027-01-15",
			},
			{
				ID:         "i5",
				CategoryID: "c3",
				Title:      "Designing Data-Intensive Applications",
				Priority:   "medium",
			},
		}, nil),
	}
}

func (v todoScreen) activeListName(t func(string, ...any) string) string {
	sel := v.selectedView.Get()
	switch sel {
	case "all":
		return t("suite.todo.all_tasks")
	case "starred":
		return t("suite.todo.starred")
	default:
		cats := v.cats.Get()
		for i := range cats {
			if cats[i].ID == sel {
				return cats[i].Name
			}
		}
		return t("suite.todo.all_tasks")
	}
}

func (v todoScreen) addTask() {
	title := strings.TrimSpace(v.taskInput.Peek())
	if title == "" {
		return
	}
	cats := v.cats.Peek()
	sel := v.selectedView.Peek()
	catID := ""
	switch sel {
	case "all", "starred":
		if len(cats) > 0 {
			catID = cats[0].ID
		}
	default:
		catID = sel
	}
	prio := "medium"
	if v.newStarred.Peek() || sel == "starred" {
		prio = "high"
	}
	items := append([]todos.Item(nil), v.items.Peek()...)
	items = append([]todos.Item{{
		ID:         fmt.Sprintf("i%d", len(items)+1),
		CategoryID: catID,
		Title:      title,
		Notes:      strings.TrimSpace(v.detailsInput.Peek()),
		Priority:   prio,
		DueDate:    strings.TrimSpace(v.dueInput.Peek()),
	}}, items...)
	v.items.Set(items)
	v.taskInput.Set("")
	v.detailsInput.Set("")
	v.dueInput.Set("")
	v.newStarred.Set(false)
}

func (v todoScreen) createList() {
	name := strings.TrimSpace(v.newListInput.Peek())
	if name == "" {
		return
	}
	cats := append([]todos.Category(nil), v.cats.Peek()...)
	for i := range cats {
		if strings.EqualFold(cats[i].Name, name) {
			v.selectedView.Set(cats[i].ID)
			v.newListInput.Set("")
			return
		}
	}
	id := fmt.Sprintf("c%d", len(cats)+1)
	color := todoListPalette[len(cats)%len(todoListPalette)]
	cats = append(cats, todos.Category{ID: id, Name: name, Color: color})
	v.cats.Set(cats)
	v.selectedView.Set(id)
	v.newListInput.Set("")
}

func (v todoScreen) toggleComplete(id string) {
	items := append([]todos.Item(nil), v.items.Peek()...)
	for i := range items {
		if items[i].ID == id {
			items[i].Completed = !items[i].Completed
			break
		}
	}
	v.items.Set(items)
}

func (v todoScreen) toggleStar(id string) {
	items := append([]todos.Item(nil), v.items.Peek()...)
	for i := range items {
		if items[i].ID == id {
			if items[i].Priority == "high" {
				items[i].Priority = "medium"
			} else {
				items[i].Priority = "high"
			}
			break
		}
	}
	v.items.Set(items)
}

func (v todoScreen) deleteTask(id string) {
	src := v.items.Peek()
	out := make([]todos.Item, 0, len(src))
	for i := range src {
		if src[i].ID != id {
			out = append(out, src[i])
		}
	}
	v.items.Set(out)
}

func (v todoScreen) clearCompleted() {
	sel := v.selectedView.Peek()
	src := v.items.Peek()
	out := make([]todos.Item, 0, len(src))
	for i := range src {
		it := &src[i]
		inView := sel == "all" ||
			(sel == "starred" && it.Priority == "high") ||
			it.CategoryID == sel
		if it.Completed && inView {
			continue
		}
		out = append(out, *it)
	}
	v.items.Set(out)
}

func (a *App) todoView() {
	v := a.dev.todo

	ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start), s.Wrap(true)).Children(func() {
		// Left Google Tasks rail: All tasks, Starred, My Lists + Create new list
		ui.Column().Style(stylePanel, s.Width(256), s.NoShrink(true), s.Padding(14), s.Gap(10)).Children(func() {
			ui.Dynamic(func() {
				sel := v.selectedView.Get()
				cats := v.cats.Get()
				items := v.items.Get()

				openAll := 0
				openStarred := 0
				catCounts := make(map[string]int, len(cats))
				for i := range items {
					it := &items[i]
					if it.Completed {
						continue
					}
					openAll++
					if it.Priority == "high" {
						openStarred++
					}
					catCounts[it.CategoryID]++
				}

				navRow := func(key, label string, count int, dotColor string, icon *ui.SVG) {
					active := sel == key
					bg := s.Transparent
					fg := colorMuted
					weight := s.Regular
					if active {
						bg = colorAccentSoft
						fg = colorText
						weight = s.Semibold
					}
					ui.ButtonBase().Label(label).OnClick(func() {
						v.selectedView.Set(key)
					}).Style(
						s.Width(s.Fill),
						s.Height(36),
						s.Padding(0, 10),
						s.Radius(18),
						s.Background(bg),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(8),
					).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
							if icon != nil {
								icColor := colorMuted
								if active {
									icColor = colorAccent
								}
								ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(icColor), s.NoShrink(true))
							} else if dotColor != "" {
								ui.Box().Style(
									s.Width(10),
									s.Height(10),
									s.Radius(5),
									s.Background(s.Hex(dotColor)),
									s.NoShrink(true),
								)
							}
							ui.Text(label).Style(s.FontSize(13), s.FontWeight(weight), s.TextColor(fg), s.Grow(1))
						})
						if count > 0 {
							ui.Text(strconv.Itoa(count)).
								Style(styleMono, s.FontSize(11), s.TextColor(colorDim), s.NoShrink(true))
						}
					})
				}

				navRow("all", a.t("suite.todo.all_tasks"), openAll, "", iconCircleCheck)
				navRow("starred", a.t("suite.todo.starred"), openStarred, "", iconStarFilled)

				ui.Divider().Style(s.Background(colorLine))
				ui.Text(strings.ToUpper(a.t("suite.todo.my_lists"))).Style(
					s.FontSize(11),
					s.FontWeight(s.Semibold),
					s.TextColor(colorDim),
					s.Padding(0, 10),
				)

				for i := range cats {
					cat := cats[i]
					navRow(cat.ID, cat.Name, catCounts[cat.ID], cat.Color, nil)
				}
			})

			ui.Divider().Style(s.Background(colorLine))
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.TextInput(v.newListInput).
					Label(a.t("suite.todo.new_list")).
					Placeholder(a.t("suite.todo.new_list_placeholder")).
					Style(styleField, s.Width(s.Fill), s.Height(34))
				ActionButton(a.t("suite.todo.create_list"), iconPlus, "secondary", v.createList)
			})
		})

		// Right main Google Tasks card
		ui.Column().Style(s.Grow(1), s.MinWidth(460), s.Gap(12)).Children(func() {
			ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(18), s.Gap(14)).Children(func() {
				// Header bar: list title + export/print/markdown actions
				ui.Row().
					Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(10)).
					Children(func() {
						ui.Dynamic(func() {
							ui.Text(v.activeListName(a.t)).Style(
								s.FontSize(20),
								s.FontWeight(s.Bold),
								s.TextColor(colorText),
							)
						})
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ActionButton(a.t("suite.todo.show_md"), iconCodeXML, "quiet", func() {
								v.showMarkdown.Set(!v.showMarkdown.Peek())
							})
							ActionButton(a.t("suite.todo.export_md"), iconDownload, "secondary", func() {
								md := todos.ExportMarkdown(v.cats.Peek(), v.items.Peek())
								a.saveText(md, "todolist.md", func(said string, failed bool) {
									a.dev.notice.Set(devNotice{at: "todo", text: said, failed: failed})
								})
							})
							ActionButton(a.t("suite.todo.print"), iconPrinter, "quiet", func() {
								md := todos.ExportMarkdown(v.cats.Peek(), v.items.Peek())
								htmlDoc := "<!doctype html><html><head><meta charset=\"utf-8\"></head><body>" +
									notes.RenderMarkdownHTML(md) + "</body></html>"
								tmp := filepath.Join(os.TempDir(), "toolsusy-todolist.html")
								if err := os.WriteFile(tmp, []byte(htmlDoc), 0o600); err == nil {
									a.PrintLocalFile(tmp)
								}
							})
							a.devNoticeText("todo")
						})
					})

				// Google Tasks "+ Add a task" inline composer
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(12),
					s.Radius(12),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
					s.Gap(8),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(v.taskInput).
							Label(a.t("suite.todo.task")).
							Placeholder(a.t("suite.todo.add_task_placeholder")).
							Style(styleField, s.Grow(1), s.MinWidth(200), s.Height(36))
						ActionButton(a.t("suite.todo.add"), iconPlus, "primary", v.addTask)
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.TextInput(v.detailsInput).
							Label(a.t("suite.todo.details")).
							Placeholder(a.t("suite.todo.details_placeholder")).
							Style(styleField, s.Grow(1), s.MinWidth(180), s.Height(32))
						ui.TextInput(v.dueInput).
							Label(a.t("suite.todo.due_date")).
							Placeholder("YYYY-MM-DD").
							Style(styleField, s.Width(130), s.Height(32))
						ActionButton(a.t("suite.todo.today"), iconClock, "quiet", func() {
							v.dueInput.Set(time.Now().Format("2006-01-02"))
						})
						ActionButton(a.t("suite.todo.tomorrow"), iconClock, "quiet", func() {
							v.dueInput.Set(time.Now().AddDate(0, 0, 1).Format("2006-01-02"))
						})
						ui.Dynamic(func() {
							starred := v.newStarred.Get()
							ic := iconStar
							kind := "quiet"
							if starred {
								ic = iconStarFilled
								kind = "secondary"
							}
							ActionButton(a.t("suite.todo.star"), ic, kind, func() {
								v.newStarred.Set(!v.newStarred.Peek())
							})
						})
					})
				})

				// Active tasks + collapsible Completed drawer (Google Tasks layout)
				ui.Dynamic(func() {
					sel := v.selectedView.Get()
					cats := v.cats.Get()
					items := v.items.Get()
					showDone := v.showCompleted.Get()

					catMap := make(map[string]todos.Category, len(cats))
					for i := range cats {
						catMap[cats[i].ID] = cats[i]
					}

					var activeItems, doneItems []todos.Item
					for i := range items {
						it := &items[i]
						if sel == "starred" && it.Priority != "high" {
							continue
						}
						if sel != "all" && sel != "starred" && it.CategoryID != sel {
							continue
						}
						if it.Completed {
							doneItems = append(doneItems, *it)
						} else {
							activeItems = append(activeItems, *it)
						}
					}

					renderTaskRow := func(it *todos.Item) {
						taskID := it.ID
						isStarred := it.Priority == "high"
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(10, 10),
							s.Radius(10),
							s.Background(colorBg),
							s.BorderWidth(1),
							s.BorderColor(colorLine),
							s.Gap(10),
							s.Align(s.Start),
						).Children(func() {
							// Circular-feel complete button (Google Tasks check ring)
							checkBg := s.Transparent
							checkBorder := colorMuted
							if it.Completed {
								checkBg = colorAccent
								checkBorder = colorAccent
							}
							ui.ButtonBase().Label("Toggle "+it.Title).OnClick(func() {
								v.toggleComplete(taskID)
							}).Style(
								s.Width(22),
								s.Height(22),
								s.Radius(11),
								s.Background(checkBg),
								s.BorderWidth(1.5),
								s.BorderColor(checkBorder),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.NoShrink(true),
							).Children(func() {
								if it.Completed {
									ui.Icon(iconCheck).Style(s.Width(13), s.Height(13), s.TextColor(colorOnAccent))
								}
							})

							// Task body: title + details + date/list pills
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								titleColor := colorText
								if it.Completed {
									titleColor = colorDim
								}
								ui.Text(it.Title).Style(
									s.FontSize(14),
									s.FontWeight(s.Medium),
									s.TextColor(titleColor),
								)
								if it.Notes != "" {
									ui.Text(it.Notes).Style(s.FontSize(12), s.TextColor(colorMuted))
								}
								if it.DueDate != "" || ((sel == "all" || sel == "starred") && it.CategoryID != "") {
									ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
										if it.DueDate != "" {
											StateTag(it.DueDate, ToneAccent, iconClock)
										}
										if (sel == "all" || sel == "starred") && it.CategoryID != "" {
											if cat, ok := catMap[it.CategoryID]; ok {
												StateTag(cat.Name, ToneMuted, nil)
											}
										}
									})
								}
							})

							// Right actions: Star toggle + Delete
							ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
								starIcon := iconStar
								starColor := colorDim
								if isStarred {
									starIcon = iconStarFilled
									starColor = colorAccent
								}
								ui.ButtonBase().Label("Star "+it.Title).OnClick(func() {
									v.toggleStar(taskID)
								}).Style(
									s.Width(28),
									s.Height(28),
									s.Radius(14),
									s.Background(s.Transparent),
									s.Align(s.Center),
									s.Justify(s.Center),
								).Children(func() {
									ui.Icon(starIcon).Style(s.Width(15), s.Height(15), s.TextColor(starColor))
								})

								ui.ButtonBase().Label("Delete "+it.Title).OnClick(func() {
									v.deleteTask(taskID)
								}).Style(
									s.Width(28),
									s.Height(28),
									s.Radius(14),
									s.Background(s.Transparent),
									s.Align(s.Center),
									s.Justify(s.Center),
								).Children(func() {
									ui.Icon(iconTrash).Style(s.Width(14), s.Height(14), s.TextColor(colorDim))
								})
							})
						})
					}

					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						if len(activeItems) == 0 && len(doneItems) == 0 {
							ui.Text(a.t("suite.todo.empty_list")).Style(
								s.FontSize(13),
								s.TextColor(colorMuted),
								s.Padding(16, 0),
							)
						}
						for i := range activeItems {
							renderTaskRow(&activeItems[i])
						}

						if len(doneItems) > 0 {
							ui.Divider().Style(s.Background(colorLine))
							ui.Row().
								Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).
								Children(func() {
									toggleLabel := fmt.Sprintf("%s (%d)", a.t("suite.todo.completed"), len(doneItems))
									chev := iconArrowRight
									if showDone {
										chev = iconArrowDown
									}
									ui.ButtonBase().Label(toggleLabel).OnClick(func() {
										v.showCompleted.Set(!v.showCompleted.Peek())
									}).Style(
										s.Height(30),
										s.Padding(0, 8),
										s.Radius(8),
										s.Background(s.Transparent),
										s.Align(s.Center),
										s.Gap(6),
									).Children(func() {
										ui.Icon(chev).Style(s.Width(13), s.Height(13), s.TextColor(colorMuted))
										ui.Text(toggleLabel).
											Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
									})

									ActionButton(
										a.t("suite.todo.clear_completed"),
										iconTrash,
										"quiet",
										v.clearCompleted,
									)
								})

							if showDone {
								for i := range doneItems {
									renderTaskRow(&doneItems[i])
								}
							}
						}
					})
				})
			})

			ui.Show(func() bool { return v.showMarkdown.Get() }, func() {
				a.devOutput(a.t("suite.todo.export"), "todolist.md", func() string {
					return todos.ExportMarkdown(v.cats.Get(), v.items.Get())
				})
			})
		})
	})
}

// --- 5. Network & Diagnostics ---

type networkScreen struct {
	tab    *ui.Signal[int]
	host   *ui.Signal[string]
	ports  *ui.Signal[string]
	busy   *ui.Signal[bool]
	output *ui.Signal[string]
	errTxt *ui.Signal[string]
}

func newNetworkScreen() networkScreen {
	return networkScreen{
		tab:    ui.NewSignal(0),
		host:   ui.NewSignal("1.1.1.1"),
		ports:  ui.NewSignal("80, 443"),
		busy:   ui.NewSignal(false),
		output: ui.NewSignal(""),
		errTxt: ui.NewSignal(""),
	}
}

func (a *App) networkView() {
	v := a.dev.network

	run := func() {
		if v.busy.Peek() {
			return
		}
		v.busy.Set(true)
		v.errTxt.Set("")
		tab := v.tab.Peek()
		host := v.host.Peek()
		portsRaw := v.ports.Peek()
		post := a.sessionPost()
		a.run(func() {
			ctx := a.dev.ctx
			var out string
			var err error
			switch tab {
			case 0:
				res, derr := netdiag.LookupDNS(ctx, host, nil, true)
				err = derr
				if err == nil {
					var b strings.Builder
					fmt.Fprintf(&b, "Host: %s (%.2f ms)\n", res.Host, res.LatencyMs)
					for _, r := range res.Records {
						fmt.Fprintf(&b, "%-6s %s\n", r.Type, r.Value)
					}
					out = b.String()
				}
			case 1:
				res, perr := netdiag.RunPing(ctx, host, 4, true)
				err = perr
				if err == nil {
					out = fmt.Sprintf("Avg %.2f ms · Min %.2f ms · Max %.2f ms · Jitter %.2f ms · Loss %.1f%%\n\n%s",
						res.AvgMs, res.MinMs, res.MaxMs, res.JitterMs, res.LossPct, res.Raw)
				}
			case 2:
				res, terr := netdiag.RunTraceroute(ctx, host, 15, true)
				err = terr
				if err == nil {
					out = res.Raw
				}
			case 3:
				var list []int
				for tok := range strings.FieldsFuncSeq(portsRaw, func(r rune) bool { return r == ',' || r == ' ' }) {
					if p, pe := strconv.Atoi(tok); pe == nil && p > 0 && p <= 65535 {
						list = append(list, p)
					}
				}
				res, cerr := netdiag.CheckPorts(ctx, host, list, "tcp", true)
				err = cerr
				if err == nil {
					var b strings.Builder
					for _, p := range res {
						fmt.Fprintf(
							&b,
							"%s :%d -> %s (%.2f ms)\n",
							strings.ToUpper(p.Protocol),
							p.Port,
							p.Status,
							p.LatencyMs,
						)
					}
					out = b.String()
				}
			default:
				res, lerr := netdiag.ListLocalPorts(ctx)
				err = lerr
				if err == nil {
					var b strings.Builder
					for _, p := range res {
						fmt.Fprintf(
							&b,
							"%-4s %-18s :%-6d %-8s PID %-7d %s\n",
							p.Protocol,
							p.Address,
							p.Port,
							p.State,
							p.PID,
							p.Process,
						)
					}
					out = b.String()
				}
			}
			post(func() {
				v.busy.Set(false)
				if err != nil {
					v.errTxt.Set(err.Error())
					return
				}
				v.output.Set(out)
			})
		})
	}

	devBar(func() {
		ui.Segmented(v.tab, "DNS", "Ping", "Trace", "Ports", "Local").Label("Mode")
		devField(a.t("suite.net.host"), v.host, "1.1.1.1")
		devField(a.t("suite.net.ports"), v.ports, "80, 443")
		ActionButton(a.t("suite.net.run"), iconSearch, "primary", run)
	})

	ui.Show(func() bool { return v.errTxt.Get() != "" }, func() {
		a.devBanner(ToneDanger, func() string { return v.errTxt.Get() })
	})

	a.devOutput(a.t("suite.net.output"), "network-report.txt", func() string { return v.output.Get() })
}

// --- 6. System Information ---

type sysinfoScreen struct {
	busy   *ui.Signal[bool]
	report *ui.Signal[string]
}

func newSysinfoScreen() sysinfoScreen {
	return sysinfoScreen{
		busy:   ui.NewSignal(false),
		report: ui.NewSignal(""),
	}
}

func (a *App) sysinfoView() {
	v := a.dev.sysinfo

	refresh := func() {
		if v.busy.Peek() {
			return
		}
		v.busy.Set(true)
		post := a.sessionPost()
		a.run(func() {
			snap := sysinfo.Collect(a.dev.ctx)
			md := sysinfo.FormatMarkdown(snap)
			post(func() {
				v.busy.Set(false)
				v.report.Set(md)
			})
		})
	}

	devBar(func() {
		ActionButton(a.t("suite.sysinfo.refresh"), iconSparkles, "primary", refresh)
		devHint(a.t("suite.sysinfo.hint"))
	})

	a.devOutput(a.t("suite.sysinfo.report"), "system-info.md", func() string { return v.report.Get() })
}

// --- 7. Regex Playground (Go RE2) ---

type regexScreen struct {
	pattern *ui.Signal[string]
	flags   *ui.Signal[string]
	text    *ui.Signal[string]
	replace *ui.Signal[string]
}

func newRegexScreen() regexScreen {
	return regexScreen{
		pattern: ui.NewSignal(`(?P<user>[a-z0-9._-]+)@(?P<domain>[a-z0-9.-]+\.[a-z]{2,})`),
		flags:   ui.NewSignal("gi"),
		text:    ui.NewSignal("Contact alex@toolsusy.dev or support@doclip.app."),
		replace: ui.NewSignal("${user} [at] ${domain}"),
	}
}

func (a *App) regexView() {
	v := a.dev.regex

	devBar(func() {
		devField(a.t("suite.regex.pattern"), v.pattern, `(?P<name>...)`)
		devField(a.t("suite.regex.flags"), v.flags, "gi")
		devField(a.t("suite.regex.replace"), v.replace, "${user}")
	})

	a.devInput(a.t("suite.regex.text"), v.text, 140)

	ui.Dynamic(func() {
		res, err := devtools.EvalRegex(v.pattern.Get(), v.text.Get(), v.flags.Get(), v.replace.Get(), true)
		if err != nil {
			errMsg := err.Error()
			a.devBanner(ToneDanger, func() string { return errMsg })
			return
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Engine: Go RE2 · %d matches (%.2f ms)\n\n", res.MatchCount, res.ElapsedMs)
		for i, m := range res.Matches {
			fmt.Fprintf(&b, "Match #%d [%d..%d]: %s\n", i+1, m.Start, m.End, m.Full)
			for _, g := range m.Groups[1:] {
				fmt.Fprintf(&b, "  $%d (%s): %s\n", g.Index, g.Name, g.Value)
			}
		}
		fmt.Fprintf(&b, "\nReplacement preview:\n%s\n", res.Replaced)
		summary := b.String()
		a.devOutput(a.t("suite.regex.matches"), "regex-matches.txt", func() string { return summary })
	})
}
