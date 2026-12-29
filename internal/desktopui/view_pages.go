package desktopui

import (
	"strings"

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

func (a *App) localizedLearnArticles() []learnArticle {
	return []learnArticle{
		{
			group:    a.t("learn.art1_group"),
			title:    a.t("learn.art1_title"),
			readTime: a.t("learn.art1_read_time"),
			intro:    a.t("learn.art1_intro"),
			tip:      a.t("learn.art1_tip"),
			ctaLabel: a.t("learn.art1_cta"),
			ctaTool:  "image-convert",
			table: [][]string{
				{
					a.t("learn.tbl_format"),
					a.t("learn.tbl_compression"),
					a.t("learn.tbl_transparency"),
					a.t("learn.tbl_animation"),
					a.t("learn.tbl_best_for"),
				},
				{
					"PNG",
					a.t("learn.tbl_lossless"),
					a.t("learn.tbl_yes"),
					a.t("learn.tbl_apng_yes"),
					a.t("learn.tbl_png_best"),
				},
				{"JPEG", a.t("learn.tbl_lossy"), a.t("learn.tbl_no"), a.t("learn.tbl_no"), a.t("learn.tbl_jpeg_best")},
				{"WebP", a.t("learn.tbl_both"), a.t("learn.tbl_yes"), a.t("learn.tbl_yes"), a.t("learn.tbl_webp_best")},
				{"AVIF", a.t("learn.tbl_both"), a.t("learn.tbl_yes"), a.t("learn.tbl_yes"), a.t("learn.tbl_avif_best")},
				{
					"GIF",
					a.t("learn.tbl_gif_comp"),
					a.t("learn.tbl_1bit"),
					a.t("learn.tbl_yes"),
					a.t("learn.tbl_gif_best"),
				},
			},
		},
		{
			group:    a.t("learn.art2_group"),
			title:    a.t("learn.art2_title"),
			readTime: a.t("learn.art2_read_time"),
			intro:    a.t("learn.art2_intro"),
			tip:      a.t("learn.art2_tip"),
			ctaLabel: a.t("learn.art2_cta"),
			ctaTool:  "image-convert",
		},
		{
			group:    a.t("learn.art3_group"),
			title:    a.t("learn.art3_title"),
			readTime: a.t("learn.art3_read_time"),
			intro:    a.t("learn.art3_intro"),
			tip:      a.t("learn.art3_tip"),
			ctaLabel: a.t("learn.art3_cta"),
			ctaTool:  "video-compress",
		},
		{
			group:    a.t("learn.art4_group"),
			title:    a.t("learn.art4_title"),
			readTime: a.t("learn.art4_read_time"),
			intro:    a.t("learn.art4_intro"),
			tip:      a.t("learn.art4_tip"),
			ctaLabel: a.t("learn.art4_cta"),
			ctaTool:  "pdf-merge",
		},
		{
			group:    a.t("learn.art5_group"),
			title:    a.t("learn.art5_title"),
			readTime: a.t("learn.art5_read_time"),
			intro:    a.t("learn.art5_intro"),
			tip:      a.t("learn.art5_tip"),
			ctaLabel: a.t("learn.art5_cta"),
			ctaTool:  "json-format",
		},
	}
}

func (a *App) learnView() {
	articles := a.localizedLearnArticles()

	a.pageHeader(
		a.t("learn.crumb"),
		a.t("learn.title"),
		a.t("learn.subtitle"),
		func() { a.offlineBadge(false) },
	)

	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(16), s.Align(s.Stretch)).Children(func() {
		// Left article index
		ui.Column().
			Style(stylePanel, s.Width(280), s.NoShrink(true), s.Height(s.Fill), s.Padding(12), s.Gap(4)).
			Children(func() {
				ui.Text(a.t("learn.guides_heading")).
					Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorDim), s.Padding(4, 8, 6, 8))
				for i := range articles {
					art := articles[i]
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
					if idx < 0 || idx >= len(articles) {
						idx = 0
					}
					art := articles[idx]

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
											switch {
											case isHeader:
												st = s.Of(st, s.FontWeight(s.Semibold), s.TextColor(colorDim))
											case c == 0:
												st = s.Of(
													st,
													styleMono,
													s.FontWeight(s.Semibold),
													s.TextColor(colorText),
												)
											default:
												st = s.Of(st, s.TextColor(colorMuted))
											}
											ui.Text(cell).Style(st)
										}
									})
								}
							})
						}

						ui.Column().Style(s.Gap(6)).Children(func() {
							ui.Text(a.t("learn.when_in_doubt")).
								Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(colorText))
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
								ui.Text(a.t("learn.try_cta")).
									Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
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

func (a *App) assistantsView() {
	exampleAsks := []string{
		a.t("assistants.ask1"),
		a.t("assistants.ask2"),
		a.t("assistants.ask3"),
		a.t("assistants.ask4"),
	}

	a.pageHeader(
		a.t("assistants.crumb"),
		a.t("assistants.title"),
		a.t("assistants.subtitle"),
		nil,
	)

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start), s.Wrap(true)).Children(func() {
			// Left setup guide & copyable toolsusy mcp config
			ui.Column().Style(stylePanel, s.Grow(1), s.MinWidth(420), s.Padding(20), s.Gap(18)).Children(func() {
				mcpStep("1", a.t("assistants.step1_title"), a.t("assistants.step1_subtitle"))

				ui.Column().Style(
					s.Width(s.Fill),
					s.Radius(8),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
					s.Padding(12, 14),
					s.Gap(8),
				).Children(func() {
					ui.Text(a.t("assistants.scopes_heading")).
						Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true), s.Align(s.Center)).Children(func() {
						for _, fam := range MCPAbilityFamilies {
							if sig := a.AssistantsScopes[fam.ID]; sig != nil {
								ui.Checkbox(sig, a.t(fam.LabelKey)).Disabled(a.AssistantsBusy)
							}
						}
					})
				})

				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ActionButton(a.t("assistants.generate_key"), iconLock, "primary", a.GenerateMCPKey).
						Disabled(a.AssistantsBusy)
					ui.Show(func() bool { return a.AssistantsKey.Get() != "" }, func() {
						ActionButton(a.t("assistants.clear_key"), nil, "quiet", func() {
							a.AssistantsKey.Set("")
							a.AssistantsError.Set("")
						})
					})
				})

				mcpStep("2", a.t("assistants.step2_title"), a.t("assistants.step2_subtitle"))

				ui.Segmented(a.AssistantsClient, "Claude Desktop", "Claude Code", "Cursor", "Gemini CLI").
					Label(a.t("assistants.client_label"))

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
						ui.Text(func() string {
							name, _ := mcpSnippetFor(MCPClient(a.AssistantsClient.Get()), a.AssistantsKey.Get())
							return name
						}).Style(styleMono, s.FontSize(12), s.TextColor(colorDim))
						ActionButton(a.t("assistants.copy_config"), iconCopy, "secondary", func() {
							_, snippet := mcpSnippetFor(MCPClient(a.AssistantsClient.Peek()), a.AssistantsKey.Peek())
							ui.Current().WriteClipboard(snippet)
							a.AssistantsError.Set("")
							a.AssistantsCopied.Set(a.t("assistants.config_copied"))
						})
					})
					ui.Text(func() string {
						_, snippet := mcpSnippetFor(MCPClient(a.AssistantsClient.Get()), a.AssistantsKey.Get())
						return snippet
					}).
						Selectable().
						Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.LineHeight(1.5))
				})

				ui.Show(func() bool { return a.AssistantsError.Get() != "" }, func() {
					ui.Dynamic(func() {
						StateTag(a.AssistantsError.Get(), ToneDanger, iconCircleAlert)
					})
				})

				ui.Show(func() bool { return a.AssistantsCopied.Get() != "" }, func() {
					ui.Dynamic(func() {
						StateTag(a.AssistantsCopied.Get(), ToneOk, iconCircleCheck)
					})
				})

				mcpStep("3", a.t("assistants.step3_title"), a.t("assistants.step3_subtitle"))
			})

			// Right server status & copyable prompts
			ui.Column().Style(s.Width(360), s.MinWidth(300), s.Gap(16)).Children(func() {
				ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(16), s.Gap(10)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(a.t("assistants.server_heading")).
							Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
						ui.DynamicOn(func() bool { return a.AssistantsCLIPath.Get() != "" }, func(found bool) {
							if found {
								StateTag(a.t("assistants.server_ready"), ToneOk, iconCircleCheck)
							} else {
								StateTag(a.t("assistants.cli_missing"), ToneWarn, iconCircleAlert)
							}
						})
					})
					ui.Show(func() bool { return a.AssistantsCLIPath.Get() != "" }, func() {
						ui.Text(a.AssistantsCLIPath).
							Style(styleMono, s.FontSize(11), s.TextColor(colorDim), s.SingleLine(true))
					})
					ui.Show(func() bool { return a.AssistantsCLIPath.Get() == "" }, func() {
						ui.Text(a.t("assistants.cli_missing_hint")).
							Style(s.FontSize(12), s.TextColor(colorMuted), s.LineHeight(1.45))
					})
					ui.Text(a.t("assistants.server_transport")).
						Style(s.FontSize(12), s.TextColor(colorMuted), s.LineHeight(1.45))
					ui.Text(a.t("assistants.server_local_note")).
						Style(s.FontSize(12), s.TextColor(colorDim), s.LineHeight(1.45))
				})

				ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(16), s.Gap(10)).Children(func() {
					ui.Text(a.t("assistants.asks_heading")).
						Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
					for i, prompt := range exampleAsks {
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
								ui.Icon(iconMsgSquare).
									Style(s.Width(14), s.Height(14), s.TextColor(colorDim), s.NoShrink(true))
								ui.Text(p).Style(s.FontSize(12), s.TextColor(colorMuted))
							})
							ui.Button("").
								Label(a.t("assistants.copy_example", i+1)).
								Style(styleIconBtn).
								OnClick(func() {
									ui.Current().WriteClipboard(p)
									a.AssistantsError.Set("")
									a.AssistantsCopied.Set(a.t("assistants.example_copied"))
								}).
								Children(func() {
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
		a.t("changelog.crumb"),
		a.t("changelog.title"),
		a.t("changelog.subtitle"),
		func() {
			ActionButton(a.t("shell.nav_settings"), iconSettings, "secondary", a.OpenSettings)
		},
	)

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start), s.Wrap(true)).Children(func() {
			// Left release list
			ui.Column().Style(s.Grow(1), s.MinWidth(440), s.Gap(14)).Children(func() {
				installedVersion := strings.TrimPrefix(strings.TrimSpace(a.Version()), "v")
				for _, rel := range a.ChangelogEntries {
					r := rel
					isInstalled := installedVersion != "" &&
						strings.TrimPrefix(strings.TrimSpace(r.Version), "v") == installedVersion
					ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(18), s.Gap(12)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
							ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Text(r.Version).
									Style(styleMono, s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(colorText))
								if r.Date != "" {
									ui.Text(r.Date).Style(s.FontSize(12), s.TextColor(colorDim))
								}
							})
							if isInstalled {
								StateTag(a.t("changelog.installed"), ToneOk, iconCircleCheck)
							}
						})

						ui.Column().Style(s.Gap(8)).Children(func() {
							for _, note := range r.Notes {
								n := note
								tone := ToneMuted
								kindLabel := n.Kind
								switch n.Kind {
								case "Added":
									tone = ToneAccent
									kindLabel = a.t("changelog.kind_added")
								case "Fixed":
									tone = ToneOk
									kindLabel = a.t("changelog.kind_fixed")
								case "Changed":
									tone = ToneWarn
									kindLabel = a.t("changelog.kind_changed")
								case "Security":
									tone = ToneDanger
									kindLabel = a.t("changelog.kind_security")
								}
								ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
									StateTag(kindLabel, tone, nil)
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
						ui.Text("Toolsusy").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(colorText))
						ui.Text(a.t("changelog.about_license", a.Version())).
							Style(s.FontSize(12), s.TextColor(colorMuted))
					})
				})

				ui.Divider().Style(s.Background(colorLine))

				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Text(a.t("changelog.about_body")).Style(
						s.FontSize(12),
						s.TextColor(colorMuted),
						s.LineHeight(1.5),
					)
				})
			})
		})
	})
}
