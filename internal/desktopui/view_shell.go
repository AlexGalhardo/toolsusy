package desktopui

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/transylo/app/catalog"
)

type navItemSpec struct {
	key      string
	label    string
	icon     *ui.SVG
	badge    string
	soon     bool
	onSelect func()
}

func (a *App) shellView() {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(colorBg),
		s.Align(s.Stretch),
	).Children(func() {
		a.sidebarView()

		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Padding(20, 24),
			s.Gap(14),
		).Children(func() {
			ui.DynamicOn(a.ActiveRoute.Get, func(route Route) {
				switch route {
				case RouteImageConvert:
					a.imageConvertView()
				case RouteHistory:
					a.historyView()
				case RouteComingSoon:
					a.comingSoonView()
				default:
					a.homeView()
				}
			})
		})
	})
}

func (a *App) sidebarView() {
	toolNav := []navItemSpec{
		{
			key: "images", label: "Images", icon: iconImage,
			badge:    strconv.Itoa(CountToolsInGroups(a.catalog, catalog.GroupImages)),
			onSelect: func() { a.OpenHome(catalog.GroupImages, "images") },
		},
		{
			key: "media", label: "Video & audio", icon: iconFilm,
			badge:    strconv.Itoa(CountToolsInGroups(a.catalog, catalog.GroupVideo)),
			onSelect: func() { a.OpenHome(catalog.GroupVideo, "media") },
		},
		{
			key: "pdf", label: "PDF tools", icon: iconFileText,
			badge:    strconv.Itoa(CountToolsInGroups(a.catalog, catalog.GroupDocuments)),
			onSelect: func() { a.OpenHome(catalog.GroupDocuments, "pdf") },
		},
		{
			key: "archives", label: "Archives", icon: iconArchive,
			badge:    strconv.Itoa(CountToolsInGroups(a.catalog, catalog.GroupArchives)),
			onSelect: func() { a.OpenHome(catalog.GroupArchives, "archives") },
		},
		{
			key: "download", label: "Download media", icon: iconDownload,
			onSelect: func() { a.OpenTool("video-download") },
		},
		{
			key: "dev", label: "Developer tools", icon: iconCodeXML,
			badge:    strconv.Itoa(CountToolsInGroups(a.catalog, catalog.GroupDeveloper, catalog.GroupBrazil, catalog.GroupLLM)),
			onSelect: func() { a.OpenHome(catalog.GroupDeveloper, "dev") },
		},
		{
			key: "transcribe", label: "Transcription", icon: iconCaptions, soon: true,
			onSelect: func() {
				a.OpenComingSoon("transcribe", "Transcription",
					"Local speech-to-text with whisper.cpp and API providers is planned for a future slice.", "transcribe")
			},
		},
	}

	appNav := []navItemSpec{
		{key: "history", label: "Queue & history", icon: iconHistory, onSelect: a.OpenHistory},
		{
			key: "learn", label: "Learn", icon: iconBookOpen,
			onSelect: func() {
				a.OpenComingSoon("learn", "Learn", "Format guides and tips are planned for Slice 2.", "learn")
			},
		},
		{
			key: "assistants", label: "Assistants", icon: iconBot,
			onSelect: func() {
				a.OpenComingSoon("assistants", "Assistants (MCP)", "Local MCP assistant configuration is planned for Slice 2.", "assistants")
			},
		},
		{
			key: "changelog", label: "Changelog", icon: iconSparkles,
			onSelect: func() {
				a.OpenComingSoon("changelog", "Changelog", "Release notes inside the desktop app are planned for Slice 2.", "changelog")
			},
		},
		{
			key: "settings", label: "Settings", icon: iconSettings,
			onSelect: func() {
				a.OpenComingSoon("settings", "Settings", "Preferences, CPU core budget, and 2FA settings are planned for Slice 2.", "settings")
			},
		},
	}

	ui.Column().Style(
		s.Height(s.Fill),
		s.Background(colorSide),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(colorLine),
		s.NoShrink(true),
		s.Dynamic(func() s.Attr {
			if a.Rail.Get() {
				return s.Width(72)
			}
			return s.Width(248)
		}),
	).Children(func() {
		ui.DynamicOn(a.Rail.Get, func(rail bool) {
			if rail {
				a.compactSidebarContent(toolNav, appNav)
			} else {
				a.fullSidebarContent(toolNav, appNav)
			}
		})
	})
}

func (a *App) fullSidebarContent(toolNav, appNav []navItemSpec) {
	// Brand header + collapse rail toggle.
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(16, 14, 10, 18),
		s.Justify(s.SpaceBetween),
		s.Align(s.Center),
	).Children(func() {
		BrandMark(28, true)
		ui.Button("").Label("Collapse sidebar").Tooltip("Collapse sidebar").Style(styleIconBtn).OnClick(a.ToggleCompactRail).Children(func() {
			ui.Icon(iconPanelClose).Style(s.Width(16), s.Height(16))
		})
	})

	// Quick search button matching design/v1/shell.py.
	ui.Box().Style(s.Padding(0, 12, 10, 12)).Children(func() {
		ui.ButtonBase().Label("Search tools shortcut").Style(
			s.Width(s.Fill),
			s.Padding(7, 10),
			s.Radius(8),
			s.Background(colorBg),
			s.BorderWidth(1),
			s.BorderColor(colorLine),
			s.Hover(s.BorderColor(colorField)),
		).OnClick(func() {
			a.OpenHome("", "home")
		}).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(iconSearch).Style(s.Width(14), s.Height(14), s.TextColor(colorDim))
					ui.Text("Search tools").Style(s.FontSize(13), s.TextColor(colorDim))
				})
				ui.Box().Style(
					s.Padding(2, 6),
					s.Radius(4),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
				).Children(func() {
					ui.Text("Ctrl K").Style(styleMono, s.FontSize(11), s.TextColor(colorDim))
				})
			})
		})
	})

	// Scrollable navigation list.
	ui.ScrollView().Style(s.Grow(1), s.Padding(2, 10)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			a.sidebarNavItem(navItemSpec{
				key: "home", label: "Home", icon: iconHouse,
				onSelect: func() { a.OpenHome("", "home") },
			})

			ui.Text("TOOLS").Style(
				s.FontSize(11),
				s.FontWeight(s.Semibold),
				s.TextColor(colorDim),
				s.Padding(12, 10, 4, 10),
			)

			for _, item := range toolNav {
				a.sidebarNavItem(item)
			}

			ui.Box().Style(s.Padding(8, 6)).Children(func() {
				ui.Divider().Style(s.Background(colorLine))
			})

			for _, item := range appNav {
				a.sidebarNavItem(item)
			}
		})
	})

	// Sidebar footer: Dark/Light segmented toggle + local user + version + sign out.
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(10, 12, 14, 12),
		s.Gap(10),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(colorLine),
	).Children(func() {
		// Light / Dark switcher.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(3),
			s.Radius(8),
			s.Background(colorBg),
			s.BorderWidth(1),
			s.BorderColor(colorLine),
			s.Gap(3),
		).Children(func() {
			a.themeToggleSegment("Light", iconSun, false)
			a.themeToggleSegment("Dark", iconMoon, true)
		})

		// Account + version + Sign out.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
				ui.Box().Style(
					s.Width(32),
					s.Height(32),
					s.Radius(16),
					s.Background(colorRaised),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
				).Children(func() {
					ui.Text(func() string {
						n := strings.TrimSpace(a.UserName.Get())
						if n == "" {
							return "U"
						}
						return strings.ToUpper(string([]rune(n)[0]))
					}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
				})

				ui.Column().Style(s.MinWidth(0), s.Grow(1)).Children(func() {
					ui.Text(func() string {
						if n := a.UserName.Get(); n != "" {
							return n
						}
						return "Local user"
					}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
					ui.Text(a.Version()).Style(styleMono, s.FontSize(11), s.TextColor(colorDim))
				})
			})

			ui.Button("").Label("Sign out").Tooltip("Sign out").Style(styleIconBtn).OnClick(a.SignOut).Children(func() {
				ui.Icon(iconLogOut).Style(s.Width(16), s.Height(16))
			})
		})
	})
}

func (a *App) compactSidebarContent(toolNav, appNav []navItemSpec) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Padding(16, 8), s.Gap(8)).Children(func() {
		BrandMark(30, false)

		ui.Button("").Label("Expand sidebar").Tooltip("Expand sidebar").Style(styleIconBtn).OnClick(a.ToggleCompactRail).Children(func() {
			ui.Icon(iconPanelOpen).Style(s.Width(18), s.Height(18))
		})

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				a.compactNavItem(navItemSpec{
					key: "home", label: "Home", icon: iconHouse,
					onSelect: func() { a.OpenHome("", "home") },
				})
				for _, item := range toolNav {
					a.compactNavItem(item)
				}
				ui.Box().Style(s.Width(36), s.Padding(6, 0)).Children(func() {
					ui.Divider().Style(s.Background(colorLine))
				})
				for _, item := range appNav {
					a.compactNavItem(item)
				}
			})
		})

		ui.Button("").Label("Toggle theme").Tooltip("Switch Light/Dark theme").Style(styleIconBtnBordered).OnClick(a.ToggleTheme).Children(func() {
			ui.Icon(func() *ui.SVG {
				if a.Dark.Get() {
					return iconSun
				}
				return iconMoon
			}).Style(s.Width(18), s.Height(18))
		})

		ui.Text(a.Version()).Style(styleMono, s.FontSize(11), s.TextColor(colorDim), s.SingleLine(true))
	})
}

func (a *App) sidebarNavItem(item navItemSpec) {
	it := item
	ui.ButtonBase().Label(it.label).Style(
		s.Width(s.Fill),
		s.Padding(8, 10),
		s.Radius(8),
		s.Hover(s.Background(colorRaised)),
		s.Dynamic(func() s.Attr {
			if a.ActiveNav.Get() == it.key {
				return s.Of(s.Background(colorAccentSoft), s.Hover(s.Background(colorAccentSoft)))
			}
			return s.Attr{}
		}),
	).OnClick(it.onSelect).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
				ui.Icon(it.icon).Style(
					s.Width(16),
					s.Height(16),
					s.NoShrink(true),
					s.Dynamic(func() s.Attr {
						if a.ActiveNav.Get() == it.key {
							return s.TextColor(colorAccent)
						}
						return s.TextColor(colorMuted)
					}),
				)
				ui.Text(it.label).Style(
					s.FontSize(13),
					s.SingleLine(true),
					s.Dynamic(func() s.Attr {
						if a.ActiveNav.Get() == it.key {
							return s.Of(s.TextColor(colorText), s.FontWeight(s.Semibold))
						}
						return s.Of(s.TextColor(colorMuted), s.FontWeight(s.Regular))
					}),
				)
			})

			if it.soon {
				StateTag("Soon", ToneMuted, nil)
			} else if it.badge != "" {
				ui.Text(it.badge).Style(styleMono, s.FontSize(12), s.TextColor(colorDim))
			}
		})
	})
}

func (a *App) compactNavItem(item navItemSpec) {
	it := item
	ui.ButtonBase().Label(it.label).Tooltip(it.label).Style(
		s.Width(44),
		s.Height(38),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Hover(s.Background(colorRaised)),
		s.Dynamic(func() s.Attr {
			if a.ActiveNav.Get() == it.key {
				return s.Background(colorAccentSoft)
			}
			return s.Attr{}
		}),
	).OnClick(it.onSelect).Children(func() {
		ui.Icon(it.icon).Style(
			s.Width(18),
			s.Height(18),
			s.Dynamic(func() s.Attr {
				if a.ActiveNav.Get() == it.key {
					return s.TextColor(colorAccent)
				}
				return s.TextColor(colorMuted)
			}),
		)
	})
}

func (a *App) themeToggleSegment(label string, ico *ui.SVG, isDark bool) {
	ui.ButtonBase().Label(label+" theme").Style(
		s.Grow(1),
		s.Padding(5, 8),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Dynamic(func() s.Attr {
			if a.Dark.Get() == isDark {
				return s.Of(s.Background(colorRaised), s.BorderWidth(1), s.BorderColor(colorLine))
			}
			return s.Of(s.Background(s.Transparent), s.BorderWidth(0))
		}),
	).OnClick(func() {
		a.SetThemeDark(isDark)
	}).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(ico).Style(
				s.Width(13),
				s.Height(13),
				s.Dynamic(func() s.Attr {
					if a.Dark.Get() == isDark {
						return s.TextColor(colorText)
					}
					return s.TextColor(colorMuted)
				}),
			)
			ui.Text(label).Style(
				s.FontSize(12),
				s.Dynamic(func() s.Attr {
					if a.Dark.Get() == isDark {
						return s.Of(s.TextColor(colorText), s.FontWeight(s.Semibold))
					}
					return s.Of(s.TextColor(colorMuted), s.FontWeight(s.Regular))
				}),
			)
		})
	})
}

// pageHeader renders the standard signed-in header with optional breadcrumb,
// title, subtitle, right-hand actions, and fullscreen/rail toggle.
func (a *App) pageHeader(crumb, title, subtitle string, extraActions func()) {
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Start), s.Gap(16)).Children(func() {
		ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
			if crumb != "" {
				ui.Text(crumb).Style(s.FontSize(12), s.TextColor(colorDim))
			}
			ui.Text(title).Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(colorText))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.FontSize(13), s.TextColor(colorMuted))
			}
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			if extraActions != nil {
				extraActions()
			}
			ui.Button("").Label("Toggle fullscreen").Tooltip("Toggle fullscreen & compact rail").Style(styleIconBtnBordered).OnClick(a.ToggleFullScreen).Children(func() {
				ui.Icon(func() *ui.SVG {
					if a.Rail.Get() || a.FullScreen.Get() {
						return iconMinimize
					}
					return iconMaximize
				}).Style(s.Width(16), s.Height(16))
			})
		})
	})
}

func (a *App) comingSoonView() {
	a.pageHeader(
		"Native desktop · Slice 2",
		a.ComingSoonTitle.Peek(),
		"Planned for the next native UI slice.",
		func() {
			ActionButton("Back to Home", iconChevronLeft, "secondary", func() {
				a.OpenHome("", "home")
			})
		},
	)

	ui.Column().Style(
		stylePanel,
		s.Grow(1),
		s.Width(s.Fill),
		s.Padding(32),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(14),
	).Children(func() {
		StateTag("Coming soon in native UI", ToneAccent, iconSparkles)
		ui.Text(a.ComingSoonTitle).Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colorText))
		ui.Text(a.ComingSoonDetail).Style(
			s.FontSize(14),
			s.TextColor(colorMuted),
			s.MaxWidth(520),
			s.TextAlign(s.Center),
			s.LineHeight(1.5),
		)

		ui.Row().Style(s.Gap(10), s.Padding(8, 0, 0, 0)).Children(func() {
			ActionButton("Open Image Convert", iconImage, "primary", func() {
				a.OpenTool("image-convert")
			})
			ActionButton("Back to Home", iconHouse, "secondary", func() {
				a.OpenHome("", "home")
			})
		})
	})
}

func (a *App) historyView() {
	a.pageHeader(
		"Queue & history",
		"Recent conversions",
		"Completed and failed runs on this computer.",
		func() {
			ActionButton("Open Image Convert", iconImage, "primary", func() {
				a.OpenTool("image-convert")
			})
		},
	)

	ui.Column().Style(stylePanel, s.Grow(1), s.Width(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Dynamic(func() {
			runs := a.RecentRuns.Get()
			if len(runs) == 0 {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(32)).Children(func() {
					ui.Icon(iconHistory).Style(s.Width(28), s.Height(28), s.TextColor(colorDim))
					ui.Text("No runs yet").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Text("Convert an image to see it recorded here.").Style(s.FontSize(13), s.TextColor(colorMuted))
				})
				return
			}

			ui.ScrollView().Style(s.Grow(1)).Children(func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					for _, run := range runs {
						r := run
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(10, 12),
							s.Radius(8),
							s.Background(colorBg),
							s.BorderWidth(1),
							s.BorderColor(colorLine),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(12),
						).Children(func() {
							ui.Row().Style(s.Gap(10), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
								if r.Success {
									ui.Icon(iconCircleCheck).Style(s.Width(16), s.Height(16), s.TextColor(colorOk), s.NoShrink(true))
								} else {
									ui.Icon(iconCircleAlert).Style(s.Width(16), s.Height(16), s.TextColor(colorDanger), s.NoShrink(true))
								}
								ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(2)).Children(func() {
									ui.Text(r.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
									ui.Text(r.Tool+" · "+r.Detail).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
								})
							})

							if r.OutputDir != "" {
								ActionButton("Open folder", iconFolderOpen, "quiet", func() {
									go func() { _ = a.host.OpenFolder(r.OutputDir) }()
								})
							}
						})
					}
				})
			})
		})
	})
}
