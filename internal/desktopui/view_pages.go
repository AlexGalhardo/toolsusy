package desktopui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// --- Learn (screen 51) ---

type learnArticle struct {
	group    string
	title    string
	readTime string
	intro    string
	tip      string
	ctaLabel string
	ctaTool  string
	table    [][]string
}

var learnArticles = []learnArticle{
	{
		group:    "Images",
		title:    "PNG, JPEG, WebP or AVIF?",
		readTime: "Images · 3 minute read",
		intro: "A lossless format keeps every pixel exactly as it was. A lossy one throws away detail the eye " +
			"rarely notices, and the file gets much smaller. Which one to use depends on what the picture is and who has to open it.",
		tip:      "Keep the original. Export WebP for the web, JPEG when the other side is old software, and PNG when text or sharp edges must stay crisp.",
		ctaLabel: "Convert an image",
		ctaTool:  "image-convert",
		table: [][]string{
			{"Format", "Compression", "Transparency", "Animation", "Best for"},
			{"PNG", "Lossless", "Yes", "No (APNG: yes)", "Screenshots, line art, logos"},
			{"JPEG", "Lossy", "No", "No", "Photographs, wide support"},
			{"WebP", "Both", "Yes", "Yes", "The web, smaller than PNG and JPEG"},
			{"AVIF", "Both", "Yes", "Yes", "Smallest photos, newer software"},
			{"GIF", "Lossless, 256 colours", "1 bit", "Yes", "Short simple animations"},
		},
	},
	{
		group:    "Images",
		title:    "Why EXIF can reveal where you were",
		readTime: "Images · 2 minute read",
		intro: "Phones and cameras embed EXIF metadata inside photographs: GPS latitude and longitude, camera serial number, lens model and exact capture time. " +
			"Transylo strips EXIF by default when converting images so you never publish private metadata by accident.",
		tip:      "Only turn on 'Keep EXIF metadata' when archiving originals for yourself or when a workflow specifically requires camera tags.",
		ctaLabel: "Convert an image",
		ctaTool:  "image-convert",
	},
	{
		group:    "Video and audio",
		title:    "What CRF means in video compression",
		readTime: "Video & audio · 2 minute read",
		intro: "Constant Rate Factor (CRF) targets a consistent visual quality instead of a fixed bitrate. Lower numbers keep more detail and make larger files; " +
			"higher numbers compress harder. CRF 28 is Transylo's balanced default for shrinking videos without obvious artefacts.",
		tip:      "If a file is already heavily compressed, re-encoding can make it bigger. Transylo checks the result and keeps your original whenever it cannot improve it.",
		ctaLabel: "Compress a video or audio file",
		ctaTool:  "video-compress",
	},
	{
		group:    "PDF",
		title:    "Merging PDFs without re-rendering pages",
		readTime: "PDF · 2 minute read",
		intro: "Structural PDF tools edit the PDF object graph directly instead of rasterising pages into images. " +
			"That keeps vector text sharp, preserves hyperlinks, and retains the first document's bookmarks.",
		tip:      "Arrange your files in the exact order you want pages to appear before clicking Merge.",
		ctaLabel: "Merge PDFs",
		ctaTool:  "pdf-merge",
	},
	{
		group:    "Data",
		title:    "JSON, YAML, CSV and XML",
		readTime: "Developer · 2 minute read",
		intro:    "JSON is strict and unambiguous for APIs, YAML is concise for configuration files, CSV represents flat tables for spreadsheets, and XML supports attributes and nested documents.",
		tip:      "Everything in Transylo's developer data workbench runs offline with exact line and column error reporting.",
		ctaLabel: "Open Data tool",
		ctaTool:  "json-format",
	},
}

func (a *App) learnView() {
	a.pageHeader(
		"Learn",
		"Learn",
		"Short, plain explanations of the formats behind each tool. All of it works offline.",
		func() { OfflineBadge(false) },
	)

	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(16), s.Align(s.Stretch)).Children(func() {
		// Left article index
		ui.Column().Style(stylePanel, s.Width(280), s.NoShrink(true), s.Height(s.Fill), s.Padding(12), s.Gap(4)).Children(func() {
			ui.Text("GUIDES").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorDim), s.Padding(4, 8, 6, 8))
			for i, art := range learnArticles {
				idx := i
				ar := art
				ui.ButtonBase().Label(ar.title).Style(
					s.Width(s.Fill),
					s.Padding(8, 10),
					s.Radius(7),
					s.Hover(s.Background(colorRaised)),
					s.Dynamic(func() s.Attr {
						if a.LearnArticleIdx.Get() == idx {
							return s.Of(s.Background(colorAccentSoft), s.Hover(s.Background(colorAccentSoft)))
						}
						return s.Attr{}
					}),
				).OnClick(func() {
					a.LearnArticleIdx.Set(idx)
				}).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(ar.title).Style(
							s.FontSize(13),
							s.Dynamic(func() s.Attr {
								if a.LearnArticleIdx.Get() == idx {
									return s.Of(s.TextColor(colorText), s.FontWeight(s.Semibold))
								}
								return s.TextColor(colorMuted)
							}),
						)
						ui.Text(ar.group).Style(s.FontSize(11), s.TextColor(colorDim))
					})
				})
			}
		})

		// Right article reader
		ui.Column().Style(stylePanel, s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(24)).Children(func() {
			ui.ScrollView().Style(s.Grow(1)).Children(func() {
				ui.Dynamic(func() {
					idx := a.LearnArticleIdx.Get()
					if idx < 0 || idx >= len(learnArticles) {
						idx = 0
					}
					art := learnArticles[idx]

					ui.Column().Style(s.MaxWidth(760), s.Gap(16)).Children(func() {
						ui.Column().Style(s.Gap(4)).Children(func() {
							ui.Text(art.title).Style(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(colorText))
							ui.Text(art.readTime).Style(s.FontSize(12), s.TextColor(colorDim))
						})

						ui.Text(art.intro).Style(s.FontSize(14), s.LineHeight(1.6), s.TextColor(colorMuted))

						if len(art.table) > 0 {
							ui.Column().Style(
								s.Width(s.Fill),
								s.Radius(10),
								s.Background(colorBg),
								s.BorderWidth(1),
								s.BorderColor(colorLine),
							).Children(func() {
								for r, row := range art.table {
									isHeader := r == 0
									rowStyle := s.Of(s.Width(s.Fill), s.Padding(9, 14), s.Gap(10), s.Align(s.Center))
									if !isHeader {
										rowStyle = s.Of(rowStyle, s.BorderWidth(1, 0, 0, 0), s.BorderColor(colorLine))
									}
									ui.Row().Style(rowStyle).Children(func() {
										widths := []float32{70, 140, 95, 110}
										for c, cell := range row {
											st := s.Of(s.FontSize(12))
											if c < len(widths) {
												st = s.Of(st, s.Width(widths[c]), s.NoShrink(true))
											} else {
												st = s.Of(st, s.Grow(1))
											}
											if isHeader {
												st = s.Of(st, s.FontWeight(s.Semibold), s.TextColor(colorDim))
											} else if c == 0 {
												st = s.Of(st, styleMono, s.FontWeight(s.Semibold), s.TextColor(colorText))
											} else {
												st = s.Of(st, s.TextColor(colorMuted))
											}
											ui.Text(cell).Style(st)
										}
									})
								}
							})
						}

						ui.Column().Style(s.Gap(6)).Children(func() {
							ui.Text("When in doubt").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(colorText))
							ui.Text(art.tip).Style(s.FontSize(14), s.LineHeight(1.55), s.TextColor(colorMuted))
						})

						// Call to action
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(14, 16),
							s.Radius(10),
							s.Background(colorAccentSoft),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(12),
						).Children(func() {
							ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Icon(iconSparkles).Style(s.Width(18), s.Height(18), s.TextColor(colorAccent))
								ui.Text("Try it on your own files").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
							})
							ActionButton(art.ctaLabel, iconArrowRight, "primary", func() {
								a.OpenTool(art.ctaTool)
							})
						})
					})
				})
			})
		})
	})
}

// --- Assistants / MCP (screen 52) ---

const mcpConfigSnippet = `{
  "mcpServers": {
    "transylo": {
      "command": "transylo",
      "args": ["mcp"],
      "env": {
        "TRANSYLO_API_KEY": "paste-your-key-here"
      }
    }
  }
}`

var mcpExampleAsks = []string{
	"Convert every PNG in this folder to WebP at quality 82.",
	"Merge these PDFs and then compress the result.",
	"Format this JSON file with sorted keys and 2-space indentation.",
	"Compress all recordings in this folder and keep any file that is already optimal.",
}

func (a *App) assistantsView() {
	a.pageHeader(
		"Assistants",
		"Assistants (MCP)",
		"Let an AI assistant use the same local tools you do, through the Model Context Protocol (MCP).",
		nil,
	)

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start), s.Wrap(true)).Children(func() {
			// Left setup guide & copyable transylo mcp config
			ui.Column().Style(stylePanel, s.Grow(1), s.MinWidth(420), s.Padding(20), s.Gap(18)).Children(func() {
				mcpStep("1", "Create an API key for your assistant", "Keys carry explicit tool abilities so an assistant only accesses the tools you allow.")
				mcpStep("2", "Add Transylo to your assistant's MCP config", "Paste this snippet into Claude Desktop, Cursor, or any MCP-compatible client.")

				// Copyable config block
				ui.Column().Style(
					s.Width(s.Fill),
					s.Radius(8),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
					s.Padding(12, 14),
					s.Gap(8),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text("mcp.json").Style(styleMono, s.FontSize(12), s.TextColor(colorDim))
						ActionButton("Copy MCP config", iconCopy, "secondary", func() {
							ui.Current().WriteClipboard(mcpConfigSnippet)
							a.AssistantsCopied.Set("MCP config copied to clipboard")
						})
					})
					ui.Text(mcpConfigSnippet).Selectable().Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.LineHeight(1.5))
				})

				ui.Show(func() bool { return a.AssistantsCopied.Get() != "" }, func() {
					StateTag(a.AssistantsCopied.Peek(), ToneOk, iconCircleCheck)
				})

				mcpStep("3", "Ask for a conversion", "Your assistant starts `transylo mcp` over stdio on demand using your local database.")
			})

			// Right server status & copyable prompts
			ui.Column().Style(s.Width(360), s.MinWidth(300), s.Gap(16)).Children(func() {
				ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(16), s.Gap(10)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text("Server").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
						StateTag("Ready", ToneOk, iconCircleCheck)
					})
					ui.Text("Transport: stdio (`transylo mcp`), started by your assistant when needed.").Style(s.FontSize(12), s.TextColor(colorMuted), s.LineHeight(1.45))
					ui.Text("Runs locally against your own files and respects API key abilities.").Style(s.FontSize(12), s.TextColor(colorDim), s.LineHeight(1.45))
				})

				ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(16), s.Gap(10)).Children(func() {
					ui.Text("Things you can ask").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
					for i, prompt := range mcpExampleAsks {
						p := prompt
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(9, 10),
							s.Radius(8),
							s.Background(colorBg),
							s.BorderWidth(1),
							s.BorderColor(colorLine),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(8),
						).Children(func() {
							ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Icon(iconMsgSquare).Style(s.Width(14), s.Height(14), s.TextColor(colorDim), s.NoShrink(true))
								ui.Text(p).Style(s.FontSize(12), s.TextColor(colorMuted))
							})
							ui.Button("").Label(fmt.Sprintf("Copy example %d", i+1)).Style(styleIconBtn).OnClick(func() {
								ui.Current().WriteClipboard(p)
								a.AssistantsCopied.Set("Example prompt copied")
							}).Children(func() {
								ui.Icon(iconCopy).Style(s.Width(14), s.Height(14))
							})
						})
					}
				})
			})
		})
	})
}

func mcpStep(num, title, subtitle string) {
	ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
		ui.Box().Style(
			s.Width(26),
			s.Height(26),
			s.Radius(13),
			s.Background(colorAccentSoft),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.NoShrink(true),
		).Children(func() {
			ui.Text(num).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colorAccent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
			ui.Text(subtitle).Style(s.FontSize(12), s.TextColor(colorMuted), s.LineHeight(1.4))
		})
	})
}

// --- Changelog (screen 53) ---

func (a *App) changelogView() {
	a.pageHeader(
		"Changelog",
		"Changelog",
		"What changed in each release, newest first.",
		func() {
			ActionButton("Settings", iconSettings, "secondary", a.OpenSettings)
		},
	)

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start), s.Wrap(true)).Children(func() {
			// Left release list
			ui.Column().Style(s.Grow(1), s.MinWidth(440), s.Gap(14)).Children(func() {
				for i, rel := range a.ChangelogEntries {
					r := rel
					isInstalled := i == 0
					ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(18), s.Gap(12)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
							ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Text(r.Version).Style(styleMono, s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(colorText))
								if r.Date != "" {
									ui.Text(r.Date).Style(s.FontSize(12), s.TextColor(colorDim))
								}
							})
							if isInstalled {
								StateTag("Installed", ToneOk, iconCircleCheck)
							}
						})

						ui.Column().Style(s.Gap(8)).Children(func() {
							for _, note := range r.Notes {
								n := note
								tone := ToneMuted
								switch n.Kind {
								case "Added":
									tone = ToneAccent
								case "Fixed":
									tone = ToneOk
								case "Changed":
									tone = ToneWarn
								case "Security":
									tone = ToneDanger
								}
								ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
									StateTag(n.Kind, tone, nil)
									ui.Text(n.Text).Style(s.FontSize(13), s.TextColor(colorMuted), s.Grow(1))
								})
							}
						})
					})
				}
			})

			// Right about card
			ui.Column().Style(stylePanel, s.Width(300), s.NoShrink(true), s.Padding(18), s.Gap(14)).Children(func() {
				ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					BrandMark(36, false)
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text("Transylo").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(colorText))
						ui.Text(a.Version()+" · open source, MIT").Style(s.FontSize(12), s.TextColor(colorMuted))
					})
				})

				ui.Divider().Style(s.Background(colorLine))

				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Text("Open-source file conversion toolbox for desktop and web. Built in Go with MyGo native UI and SQLite.").Style(
						s.FontSize(12),
						s.TextColor(colorMuted),
						s.LineHeight(1.5),
					)
				})
			})
		})
	})
}
