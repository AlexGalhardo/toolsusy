package desktopui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/app/catalog"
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
			// The tool is part of the key: two generic screens share a route.
			type screen struct {
				route Route
				tool  string
			}

			ui.DynamicOn(func() screen {
				return screen{route: a.ActiveRoute.Get(), tool: a.ActiveTool.Get()}
			}, func(current screen) {
				switch current.route {
				case RouteTool:
					a.toolView(current.tool)
				case RouteDev:
					a.devView(current.tool)
				case RouteImageConvert:
					a.imageConvertView()
				case RouteDataTool:
					a.dataToolView()
				case RoutePDFMerge:
					a.pdfMergeView()
				case RouteVideoCompress:
					a.videoCompressView()
				case RouteHistory:
					a.historyView()
				case RouteLearn:
					a.learnView()
				case RouteAssistants:
					a.assistantsView()
				case RouteChangelog:
					a.changelogView()
				case RouteLicenses:
					a.licensesView()
				case RouteSettings:
					a.settingsView()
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
			key: "images", label: a.t("shell.nav_images"), icon: iconImage,
			badge:    strconv.Itoa(CountToolsInGroups(a.catalog, catalog.GroupImages)),
			onSelect: func() { a.OpenHome(catalog.GroupImages, "images") },
		},
		{
			key: "media", label: a.t("shell.nav_media"), icon: iconFilm,
			badge:    strconv.Itoa(CountToolsInGroups(a.catalog, catalog.GroupVideo)),
			onSelect: func() { a.OpenHome(catalog.GroupVideo, "media") },
		},
		{
			key: "pdf", label: a.t("shell.nav_pdf"), icon: iconFileText,
			badge:    strconv.Itoa(CountToolsInGroups(a.catalog, catalog.GroupDocuments)),
			onSelect: func() { a.OpenHome(catalog.GroupDocuments, "pdf") },
		},
		{
			key: "archives", label: a.t("shell.nav_archives"), icon: iconArchive,
			badge:    strconv.Itoa(CountToolsInGroups(a.catalog, catalog.GroupArchives)),
			onSelect: func() { a.OpenHome(catalog.GroupArchives, "archives") },
		},
		{
			key: "download", label: a.t("shell.nav_download"), icon: iconDownload,
			onSelect: func() { a.OpenTool("video-download") },
		},
		{
			key:   "dev",
			label: a.t("shell.nav_dev"),
			icon:  iconCodeXML,
			badge: strconv.Itoa(
				CountToolsInGroups(a.catalog, catalog.GroupDeveloper, catalog.GroupBrazil, catalog.GroupLLM),
			),
			onSelect: func() { a.OpenHome(catalog.GroupDeveloper, "dev") },
		},
		{
			key: "transcribe", label: a.t("shell.nav_transcribe"), icon: iconCaptions,
			onSelect: func() { a.OpenTool("transcribe") },
		},
	}

	appNav := []navItemSpec{
		{key: "history", label: a.t("shell.nav_history"), icon: iconHistory, onSelect: a.OpenHistory},
		{key: "learn", label: a.t("shell.nav_learn"), icon: iconBookOpen, onSelect: a.OpenLearn},
		{key: "assistants", label: a.t("shell.nav_assistants"), icon: iconBot, onSelect: a.OpenAssistants},
		{key: "changelog", label: a.t("shell.nav_changelog"), icon: iconSparkles, onSelect: a.OpenChangelog},
		{key: "licenses", label: a.t("shell.nav_licenses"), icon: iconScale, onSelect: a.OpenLicenses},
		{key: "settings", label: a.t("shell.nav_settings"), icon: iconSettings, onSelect: a.OpenSettings},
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
		ui.Button("").
			Label(a.t("shell.collapse_sidebar")).
			Tooltip(a.t("shell.collapse_sidebar")).
			Style(styleIconBtn).
			OnClick(a.ToggleCompactRail).
			Children(func() {
				ui.Icon(iconPanelClose).Style(s.Width(16), s.Height(16))
			})
	})

	// Quick search button matching design/v1/shell.py.
	ui.Box().Style(s.Padding(0, 12, 10, 12)).Children(func() {
		ui.ButtonBase().Label(a.t("shell.search_shortcut_label")).Style(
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
					ui.Text(a.t("shell.search_tools")).Style(s.FontSize(13), s.TextColor(colorDim))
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

	// Scrollable tool navigation list.
	ui.ScrollView().Style(s.Grow(1), s.Padding(2, 10)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			a.sidebarNavItem(navItemSpec{
				key: "home", label: a.t("shell.home"), icon: iconHouse,
				onSelect: func() { a.OpenHome("", "home") },
			})

			ui.Text(a.t("shell.tools_heading")).Style(
				s.FontSize(11),
				s.FontWeight(s.Semibold),
				s.TextColor(colorDim),
				s.Padding(12, 10, 4, 10),
			)

			for _, item := range toolNav {
				a.sidebarNavItem(item)
			}
		})
	})

	// Pinned sidebar footer (DoClip style): utility links below the divider,
	// followed by the Light/Dark switcher and local account controls.
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(8, 10, 14, 10),
		s.Gap(8),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(colorLine),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			for _, item := range appNav {
				a.sidebarNavItem(item)
			}
		})

		ui.Box().Style(s.Padding(2, 2)).Children(func() {
			ui.Divider().Style(s.Background(colorLine))
		})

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
			a.themeToggleSegment(a.t("shell.theme_light"), a.t("auth.light_theme"), iconSun, false)
			a.themeToggleSegment(a.t("shell.theme_dark"), a.t("auth.dark_theme"), iconMoon, true)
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
						return initial(n)
					}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
				})

				ui.Column().Style(s.MinWidth(0), s.Grow(1)).Children(func() {
					ui.Text(func() string {
						if n := a.UserName.Get(); n != "" {
							return n
						}
						return a.t("shell.local_user")
					}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
					ui.Text(a.Version()).Style(styleMono, s.FontSize(11), s.TextColor(colorDim))
				})
			})

			ui.Button("").
				Label(a.t("shell.sign_out")).
				Tooltip(a.t("shell.sign_out")).
				Style(styleIconBtn).
				OnClick(a.SignOut).
				Children(func() {
					ui.Icon(iconLogOut).Style(s.Width(16), s.Height(16))
				})
		})
	})
}

func (a *App) compactSidebarContent(toolNav, appNav []navItemSpec) {
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Padding(16, 8), s.Gap(8)).
		Children(func() {
			BrandMark(30, false)

			ui.Button("").
				Label(a.t("shell.expand_sidebar")).
				Tooltip(a.t("shell.expand_sidebar")).
				Style(styleIconBtn).
				OnClick(a.ToggleCompactRail).
				Children(func() {
					ui.Icon(iconPanelOpen).Style(s.Width(18), s.Height(18))
				})

			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					a.compactNavItem(navItemSpec{
						key: "home", label: a.t("shell.home"), icon: iconHouse,
						onSelect: func() { a.OpenHome("", "home") },
					})
					for _, item := range toolNav {
						a.compactNavItem(item)
					}
				})
			})

			ui.Box().Style(s.Width(36), s.Padding(4, 0)).Children(func() {
				ui.Divider().Style(s.Background(colorLine))
			})

			ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				for _, item := range appNav {
					a.compactNavItem(item)
				}
			})

			ui.Button("").
				Label(a.t("auth.toggle_theme")).
				Tooltip(a.t("shell.theme_switch_tooltip")).
				Style(styleIconBtnBordered).
				OnClick(a.ToggleTheme).
				Children(func() {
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
				StateTag(a.t("shell.soon"), ToneMuted, nil)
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

func (a *App) themeToggleSegment(label, accessibleLabel string, ico *ui.SVG, isDark bool) {
	ui.ButtonBase().Label(accessibleLabel).Style(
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
			ui.Button("").
				Label(a.t("shell.toggle_fullscreen")).
				Tooltip(a.t("shell.toggle_fullscreen_tooltip")).
				Style(styleIconBtnBordered).
				OnClick(a.ToggleFullScreen).
				Children(func() {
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
		a.t("shell.coming_soon_crumb"),
		a.ComingSoonTitle.Peek(),
		a.t("shell.coming_soon_subtitle"),
		func() {
			ActionButton(a.t("shell.back_to_home"), iconChevronLeft, "secondary", func() {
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
		StateTag(a.t("shell.coming_soon_badge"), ToneAccent, iconSparkles)
		ui.Text(a.ComingSoonTitle).Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(colorText))
		ui.Text(a.ComingSoonDetail).Style(
			s.FontSize(14),
			s.TextColor(colorMuted),
			s.MaxWidth(520),
			s.TextAlign(s.Center),
			s.LineHeight(1.5),
		)

		ui.Row().Style(s.Gap(10), s.Padding(8, 0, 0, 0)).Children(func() {
			ActionButton(a.t("shell.open_image_convert"), iconImage, "primary", func() {
				a.OpenTool("image-convert")
			})
			ActionButton(a.t("shell.back_to_home"), iconHouse, "secondary", func() {
				a.OpenHome("", "home")
			})
		})
	})
}

// initial is the first letter of a name, in capitals.
func initial(name string) string {
	first, _ := utf8.DecodeRuneInString(name)

	return strings.ToUpper(string(first))
}
