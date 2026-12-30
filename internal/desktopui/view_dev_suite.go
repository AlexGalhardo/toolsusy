package desktopui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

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

type qrScreen struct {
	payload *ui.Signal[string]
	eccIdx  *ui.Signal[int]
	svgOut  *ui.Signal[string]
	meta    *ui.Signal[string]
	errText *ui.Signal[string]
}

func newQRScreen() qrScreen {
	initialPayload := "https://alexgalhardo.github.io/toolsusy/"
	initialSVG := ""
	initialMeta := ""
	if m, err := qrcode.Encode(initialPayload, qrcode.LevelM); err == nil {
		if svg, serr := qrcode.RenderSVG(m, qrcode.RenderOptions{SizePx: 512, Margin: 4}); serr == nil {
			initialSVG = svg
			initialMeta = fmt.Sprintf("Version %d · %dx%d · ECC %s", m.Version, m.Size, m.Size, m.Level)
		}
	}
	return qrScreen{
		payload: ui.NewSignal(initialPayload),
		eccIdx:  ui.NewSignal(1),
		svgOut:  ui.NewSignal(initialSVG),
		meta:    ui.NewSignal(initialMeta),
		errText: ui.NewSignal(""),
	}
}

func (a *App) qrView() {
	v := a.dev.qr
	levels := []qrcode.Level{qrcode.LevelL, qrcode.LevelM, qrcode.LevelQ, qrcode.LevelH}

	regenerate := func() {
		lvl := levels[v.eccIdx.Peek()%len(levels)]
		m, err := qrcode.Encode(v.payload.Peek(), lvl)
		if err != nil {
			v.errText.Set(err.Error())
			v.svgOut.Set("")
			v.meta.Set("")
			return
		}
		svg, err := qrcode.RenderSVG(m, qrcode.RenderOptions{SizePx: 512, Margin: 4})
		if err != nil {
			v.errText.Set(err.Error())
			return
		}
		v.errText.Set("")
		v.svgOut.Set(svg)
		v.meta.Set(fmt.Sprintf("Version %d · %dx%d · ECC %s", m.Version, m.Size, m.Size, m.Level))
	}

	devBar(func() {
		devField(a.t("suite.qr.payload"), v.payload, "https://...")
		ui.Segmented(v.eccIdx, "L", "M", "Q", "H").Label("ECC")
		ActionButton(a.t("suite.qr.generate"), iconSparkles, "primary", regenerate)
		ActionButton(a.t("suite.qr.print"), iconPrinter, "secondary", func() {
			lvl := levels[v.eccIdx.Peek()%len(levels)]
			m, err := qrcode.Encode(v.payload.Peek(), lvl)
			if err != nil {
				return
			}
			pngBytes, err := qrcode.RenderPNG(m, qrcode.RenderOptions{SizePx: 512, Margin: 4})
			if err != nil {
				return
			}
			tmp := filepath.Join(os.TempDir(), "toolsusy-qr.png")
			if err := os.WriteFile(tmp, pngBytes, 0o600); err == nil {
				a.PrintLocalFile(tmp)
			}
		})
	})

	ui.Show(func() bool { return v.errText.Get() != "" }, func() {
		devBanner(ToneDanger, func() string { return v.errText.Get() })
	})
	ui.Show(func() bool { return v.meta.Get() != "" }, func() {
		devBanner(ToneOk, func() string { return v.meta.Get() })
	})

	a.devOutput(a.t("suite.qr.svg_output"), "qrcode.svg", func() string { return v.svgOut.Get() })
}

// --- 2. Markdown Notes ---

type notesScreen struct {
	title   *ui.Signal[string]
	content *ui.Signal[string]
}

func newNotesScreen() notesScreen {
	return notesScreen{
		title: ui.NewSignal("Architecture Notes"),
		content: ui.NewSignal(
			"# Architecture Notes\n\nLinked: [[Release Checklist]] #work\n\n- [x] Pure-Go QR encoder\n- [ ] Review network diagnostics\n",
		),
	}
}

func (a *App) notesView() {
	v := a.dev.notes

	devBar(func() {
		devField(a.t("suite.notes.title"), v.title, "Note title")
		ActionButton(a.t("suite.notes.export_md"), iconDownload, "secondary", func() {
			a.saveText(v.content.Peek(), "note.md", func(said string, failed bool) {
				a.dev.notice.Set(devNotice{at: "notes", text: said, failed: failed})
			})
		})
		ActionButton(a.t("suite.notes.export_html"), iconDownload, "secondary", func() {
			htmlDoc := "<!doctype html><html><body>" + notes.RenderMarkdownHTML(v.content.Peek()) + "</body></html>"
			a.saveText(htmlDoc, "note.html", func(said string, failed bool) {
				a.dev.notice.Set(devNotice{at: "notes", text: said, failed: failed})
			})
		})
		a.devNoticeText("notes")
	})

	a.devInput(a.t("suite.notes.markdown"), v.content, 240)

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

	a.devOutput(a.t("suite.notes.html_preview"), "note.html", func() string {
		return notes.RenderMarkdownHTML(v.content.Get())
	})
}

// --- 3. Connected Wi-Fi Password Viewer (Local-only) ---

type wifiScreen struct {
	loading  *ui.Signal[bool]
	revealed *ui.Signal[bool]
	result   *ui.Signal[wifipass.Result]
	errText  *ui.Signal[string]
}

func newWifiScreen() wifiScreen {
	return wifiScreen{
		loading:  ui.NewSignal(false),
		revealed: ui.NewSignal(false),
		result:   ui.NewSignalFunc(wifipass.Result{}, nil),
		errText:  ui.NewSignal(""),
	}
}

func (a *App) wifiView() {
	v := a.dev.wifi

	refresh := func() {
		if v.loading.Peek() {
			return
		}
		v.loading.Set(true)
		v.errText.Set("")
		post := a.sessionPost()
		a.run(func() {
			res, err := wifipass.Inspect(a.dev.ctx)
			post(func() {
				v.loading.Set(false)
				if err != nil {
					v.errText.Set(err.Error())
					return
				}
				v.result.Set(res)
			})
		})
	}

	devBar(func() {
		ActionButton(a.t("suite.wifi.inspect"), iconSearch, "primary", refresh)
		ActionButton(a.t("suite.wifi.toggle_reveal"), iconCopy, "secondary", func() {
			v.revealed.Set(!v.revealed.Peek())
		})
		devHint(a.t("suite.wifi.local_only"))
	})

	ui.Show(func() bool { return v.errText.Get() != "" }, func() {
		devBanner(ToneDanger, func() string { return v.errText.Get() })
	})

	ui.Dynamic(func() {
		res := v.result.Get()
		if res.Connected == nil {
			devHint(a.t("suite.wifi.empty"))
			return
		}
		masked := strings.Repeat("•", 12)
		if v.revealed.Get() {
			masked = res.Connected.Password
		}
		a.devLines([][2]string{
			{"SSID", res.Connected.SSID},
			{a.t("suite.wifi.security"), res.Connected.Security},
			{a.t("suite.wifi.signal"), fmt.Sprintf("%d%%", res.Connected.SignalPct)},
			{a.t("suite.wifi.password"), masked},
		})
	})
}

// --- 4. Categorized TodoList ---

type todoScreen struct {
	catInput  *ui.Signal[string]
	taskInput *ui.Signal[string]
	cats      *ui.Signal[[]todos.Category]
	items     *ui.Signal[[]todos.Item]
}

func newTodoScreen() todoScreen {
	return todoScreen{
		catInput:  ui.NewSignal("Filmes 2027"),
		taskInput: ui.NewSignal(""),
		cats: ui.NewSignalFunc([]todos.Category{
			{ID: "c1", Name: "Filmes 2027", Color: "#86abff"},
			{ID: "c2", Name: "Livros para ler", Color: "#58d391"},
		}, nil),
		items: ui.NewSignalFunc([]todos.Item{
			{ID: "i1", CategoryID: "c1", Title: "Dune: Messiah", Priority: "high"},
		}, nil),
	}
}

func (a *App) todoView() {
	v := a.dev.todo

	devBar(func() {
		devField(a.t("suite.todo.category"), v.catInput, "Filmes 2027")
		devField(a.t("suite.todo.task"), v.taskInput, "Add a task...")
		ActionButton(a.t("suite.todo.add"), iconSparkles, "primary", func() {
			title := strings.TrimSpace(v.taskInput.Peek())
			if title == "" {
				return
			}
			catName := strings.TrimSpace(v.catInput.Peek())
			cats := append([]todos.Category(nil), v.cats.Peek()...)
			catID := ""
			for i := range cats {
				if strings.EqualFold(cats[i].Name, catName) {
					catID = cats[i].ID
					break
				}
			}
			if catID == "" && catName != "" {
				catID = fmt.Sprintf("c%d", len(cats)+1)
				cats = append(cats, todos.Category{ID: catID, Name: catName, Color: "#86abff"})
				v.cats.Set(cats)
			}
			items := append([]todos.Item(nil), v.items.Peek()...)
			items = append(items, todos.Item{
				ID:         fmt.Sprintf("i%d", len(items)+1),
				CategoryID: catID,
				Title:      title,
				Priority:   "medium",
			})
			v.items.Set(items)
			v.taskInput.Set("")
		})
	})

	a.devOutput(a.t("suite.todo.export"), "todolist.md", func() string {
		return todos.ExportMarkdown(v.cats.Get(), v.items.Get())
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
		devBanner(ToneDanger, func() string { return v.errTxt.Get() })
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
			devBanner(ToneDanger, func() string { return errMsg })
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
