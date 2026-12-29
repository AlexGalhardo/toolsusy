package desktopui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/transylo/app/catalog"
)

func (a *App) homeView() {
	subtitle := a.t("home.subtitle", len(a.catalog))
	a.pageHeader("", a.t("home.title"), subtitle, nil)

	// Main two-column Home workspace: searchable tool index on left, drop/favourites/recent rail on right.
	ui.Row().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Gap(18),
		s.Align(s.Stretch),
	).OnFileDrop(a.HandleHomeDrop).Children(func() {
		// Left column: the tool index, or what reads the dropped files.
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(12)).Children(func() {
			ui.Show(func() bool { return len(a.dev.drop.Get().paths) > 0 }, a.homeSuggestions, a.homeIndex)
		})

		// Right rail: Drop target + Favourites + Recent runs (shown when window is wide enough).
		size := ui.Current().Size()
		ui.Show(func() bool { return size.Get().Width >= 980 }, func() {
			a.homeRightRail()
		})
	})
}

// homeIndex is the searchable list of every tool.
func (a *App) homeIndex() {
	// Search field + clear button
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		var searchEl ui.Element
		ui.SearchField(a.SearchQuery).
			Placeholder(a.t("home.search_placeholder")).
			Label(a.t("shell.search_tools")).
			Ref(&searchEl).
			Style(
				s.Grow(1),
				// SearchField paints its magnifier and clear button in the side padding.
				s.Padding(9, 28, 9, 32),
				s.Radius(8),
				s.Background(colorSurface),
				s.BorderWidth(1),
				s.BorderColor(colorField),
				s.TextColor(colorText),
			)

		ui.Shortcut(ui.Cmd, ui.KeyK, func() {
			searchEl.Focus()
		})

		ui.Show(func() bool { return strings.TrimSpace(a.SearchQuery.Get()) != "" }, func() {
			ActionButton(a.t("home.clear_search"), iconX, "quiet", func() {
				a.SearchQuery.Set("")
			})
		})
	})

	// Category filter chips (hidden while searching so match count shows cleanly)
	ui.Show(func() bool { return strings.TrimSpace(a.SearchQuery.Get()) == "" }, func() {
		ui.Row().Style(s.Wrap(true), s.GapX(8), s.GapY(6), s.Align(s.Center)).Children(func() {
			for _, chip := range HomeCategories {
				c := chip
				chipLabel := a.categoryLabel(c.Key)
				ui.ButtonBase().Label(chipLabel).Style(
					s.Padding(5, 13),
					s.Radius(999),
					s.BorderWidth(1),
					s.Dynamic(func() s.Attr {
						if a.SelectedCategory.Get() == c.Group {
							return s.Of(
								s.Background(colorAccentSoft),
								s.BorderColor(colorAccent),
								s.TextColor(colorAccent),
								s.FontWeight(s.Semibold),
							)
						}
						return s.Of(
							s.Background(s.Transparent),
							s.BorderColor(colorLine),
							s.TextColor(colorMuted),
							s.Hover(s.Background(colorRaised), s.TextColor(colorText)),
						)
					}),
				).OnClick(func() {
					a.SelectedCategory.Set(c.Group)
				}).Children(func() {
					ui.Text(chipLabel).Style(s.FontSize(12), s.NoWrap(true))
				})
			}
		})
	}, func() {
		ui.Text(func() string {
			matches := FilterCatalog(a.catalog, a.SelectedCategory.Get(), a.SearchQuery.Get())
			return a.t("home.tools_match", len(matches), strings.TrimSpace(a.SearchQuery.Get()))
		}).Style(s.FontSize(13), s.TextColor(colorMuted))
	})

	// Scrollable tool index panel
	ui.Column().Style(stylePanel, s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(8)).Children(func() {
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Dynamic(func() {
				query := strings.TrimSpace(a.SearchQuery.Get())
				group := a.SelectedCategory.Get()
				filtered := FilterCatalog(a.catalog, group, query)
				groups := GroupCatalog(filtered)

				if len(filtered) == 0 {
					ui.Column().Style(s.Padding(32), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(iconSearch).Style(s.Width(24), s.Height(24), s.TextColor(colorDim))
						ui.Text(a.t("home.no_tools_title")).
							Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
						ui.Text(a.t("home.no_tools_hint")).Style(s.FontSize(13), s.TextColor(colorMuted))
					})
					return
				}

				ui.Column().Style(s.Gap(12), s.Padding(4, 6)).Children(func() {
					for _, grp := range groups {
						g := grp
						ui.Column().Style(s.Gap(4)).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill),
								s.Padding(6, 10, 4, 10),
								s.Justify(s.SpaceBetween),
								s.Align(s.Center),
							).Children(func() {
								ui.Text(strings.ToUpper(a.groupLabel(g.Group))).Style(
									s.FontSize(11),
									s.FontWeight(s.Semibold),
									s.TextColor(colorDim),
								)
								ui.Text(strconv.Itoa(len(g.Tools))).Style(
									styleMono,
									s.FontSize(11),
									s.TextColor(colorDim),
								)
							})

							for i := range g.Tools {
								tool := g.Tools[i]
								a.homeToolRow(tool)
							}
						})
					}
				})
			})
		})
	})
}

func (a *App) homeToolRow(entry ToolEntry) {
	t := entry
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(7, 10),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(10),
		s.Hover(s.Background(colorRaised)),
	).Children(func() {
		// Main clickable tool link area
		ui.ButtonBase().Label(t.Title).Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Align(s.Center),
		).OnClick(func() {
			a.OpenTool(t.Name)
		}).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
					ui.Icon(toolIcon(t.Name, t.Group)).Style(
						s.Width(16),
						s.Height(16),
						s.NoShrink(true),
						s.TextColor(colorAccent),
					)
					ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(1)).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text(t.Title).Style(
								s.FontSize(13),
								s.FontWeight(s.Semibold),
								s.TextColor(colorText),
								s.SingleLine(true),
							)
						})
						ui.Text(t.Summary).Style(s.FontSize(12), s.TextColor(colorDim), s.SingleLine(true))
					})
				})

				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					// Only what needs the internet is marked, as designed.
					if t.Online {
						a.offlineBadge(true)
					}
					RouteBadge(t.RouteSrc, t.RouteDst, false)
				})
			})
		})

		// Favorite star toggle
		ui.ButtonBase().
			Label(a.t("home.favourite_tool", t.Title)).
			Tooltip(a.t("home.pin_to_favourites")).
			Style(styleIconBtn, s.Padding(4)).
			OnClick(func() { a.ToggleFavorite(t.Name) }).
			Children(func() {
				ui.Icon(func() *ui.SVG {
					if a.IsFavorite(t.Name) {
						return iconStarFilled
					}
					return iconStar
				}).Style(
					s.Width(15),
					s.Height(15),
					s.Dynamic(func() s.Attr {
						if a.IsFavorite(t.Name) {
							return s.TextColor(colorAccent)
						}
						return s.TextColor(colorDim)
					}),
				)
			})
	})
}

func (a *App) homeRightRail() {
	ui.Column().Style(
		s.Width(310),
		s.NoShrink(true),
		s.Height(s.Fill),
		s.Gap(14),
	).Children(func() {
		// Drop zone card (dashed border, native OnFileDrop).
		ui.Column().
			Style(
				s.Width(s.Fill),
				s.Padding(18),
				s.Radius(10),
				s.Background(colorSurface),
				s.BorderWidth(1),
				s.BorderStyle(s.Dashed),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(8),
				s.Dynamic(func() s.Attr {
					if a.HomeDropHover.Get() {
						return s.Of(s.BorderColor(colorAccent), s.Background(colorAccentSoft))
					}
					return s.BorderColor(colorField)
				}),
			).
			OnFileDragOver(a.HomeDropHover.Set).
			OnFileDrop(a.HandleHomeDrop).
			Children(func() {
				ui.Box().Style(
					s.Width(38),
					s.Height(38),
					s.Radius(10),
					s.Background(colorAccentSoft),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Children(func() {
					ui.Icon(iconUpload).Style(s.Width(18), s.Height(18), s.TextColor(colorAccent))
				})
				ui.Text(a.t("home.drop_title")).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.Text(a.t("home.drop_subtitle")).Style(
					s.FontSize(12),
					s.TextColor(colorMuted),
					s.TextAlign(s.Center),
				)
				ActionButton(a.t("home.choose_file"), iconFolderOpen, "secondary", a.pickHomeFile)
				a.devNoticeText("")
			})

		// Favourites panel
		ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(14), s.Gap(8)).Children(func() {
			ui.Text(a.t("home.favourites_heading")).
				Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))

			ui.Dynamic(func() {
				favs := a.Favorites.Get()
				if len(favs) == 0 {
					ui.Text(a.t("home.favourites_empty")).Style(s.FontSize(12), s.TextColor(colorDim))
					return
				}

				ui.Column().Style(s.Gap(4)).Children(func() {
					for _, slug := range favs {
						entry, ok := a.FindTool(slug)
						if !ok {
							continue
						}
						t := entry
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(6, 8),
							s.Radius(6),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Hover(s.Background(colorRaised)),
						).Children(func() {
							ui.ButtonBase().
								Label(a.t("home.open_favourite", t.Title)).
								Style(s.Grow(1), s.MinWidth(0)).
								OnClick(func() {
									a.OpenTool(t.Name)
								}).
								Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
										ui.Icon(toolIcon(t.Name, t.Group)).
											Style(s.Width(15), s.Height(15), s.TextColor(colorMuted), s.NoShrink(true))
										ui.Text(t.Title).
											Style(s.FontSize(13), s.TextColor(colorText), s.SingleLine(true))
									})
								})

							ui.ButtonBase().Label(a.t("home.unstar_tool", t.Title)).Style(s.Padding(3)).OnClick(func() {
								a.ToggleFavorite(t.Name)
							}).Children(func() {
								ui.Icon(iconStarFilled).Style(s.Width(14), s.Height(14), s.TextColor(colorAccent))
							})
						})
					}
				})
			})
		})

		// Recent runs panel
		ui.Column().
			Style(stylePanel, s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(14), s.Gap(8)).
			Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					ui.Text(a.t("home.recent_heading")).
						Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.Button(a.t("home.view_history")).
						Style(styleQuietBtn, s.Padding(2, 6), s.TextColor(colorAccent), s.FontSize(12)).
						OnClick(a.OpenHistory)
				})

				ui.ScrollView().Style(s.Grow(1)).Children(func() {
					ui.Dynamic(func() {
						runs := a.RecentRuns.Get()
						if len(runs) == 0 {
							ui.Text(a.t("home.recent_empty")).Style(s.FontSize(12), s.TextColor(colorDim))
							return
						}

						limit := min(len(runs), 6)
						ui.Column().Style(s.Gap(8)).Children(func() {
							for i := range runs[:limit] {
								run := runs[:limit][i]
								r := run
								ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
									if r.Success {
										ui.Icon(iconCircleCheck).
											Style(s.Width(15), s.Height(15), s.TextColor(colorOk), s.NoShrink(true))
									} else {
										ui.Icon(iconCircleAlert).
											Style(s.Width(15), s.Height(15), s.TextColor(colorDanger), s.NoShrink(true))
									}
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										ui.Text(r.Name).
											Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
										ui.Row().
											Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Gap(6)).
											Children(func() {
												lbl := r.Tool
												tone := colorMuted
												if !r.Success {
													lbl = a.t("home.run_failed", r.Tool)
													tone = colorDanger
												}
												ui.Text(lbl).
													Style(s.FontSize(11), s.TextColor(tone), s.SingleLine(true))
												ui.Text(a.relativeAge(r.At)).
													Style(s.FontSize(11), s.TextColor(colorDim), s.NoWrap(true))
											})
									})
								})
							}
						})
					})
				})
			})
	})
}

func (a *App) categoryLabel(key string) string {
	switch key {
	case "all":
		return a.t("home.cat_all")
	case "images":
		return a.t("home.cat_images")
	case "media":
		return a.t("home.cat_media")
	case "pdf":
		return a.t("home.cat_pdf")
	case "archives":
		return a.t("home.cat_archives")
	case "dev":
		return a.t("home.cat_dev")
	case "brazil":
		return a.t("home.cat_brazil")
	case "llm":
		return a.t("home.cat_llm")
	default:
		return key
	}
}

func (a *App) groupLabel(group string) string {
	switch group {
	case catalog.GroupImages:
		return a.t("home.group_images")
	case catalog.GroupVideo:
		return a.t("home.group_media")
	case catalog.GroupArchives:
		return a.t("home.group_archives")
	case catalog.GroupDocuments:
		return a.t("home.group_pdf")
	case catalog.GroupDeveloper:
		return a.t("home.group_dev")
	case catalog.GroupBrazil:
		return a.t("home.group_brazil")
	case catalog.GroupLLM:
		return a.t("home.group_llm")
	default:
		return displayGroupName(group)
	}
}

func (a *App) relativeAge(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	d := time.Since(t)
	switch {
	case d < time.Minute:
		return a.t("common.just_now")
	case d < time.Hour:
		return a.t("common.min_ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return a.t("common.hours_ago", int(d.Hours()))
	default:
		return t.Format("Jan 2")
	}
}

func containsString(list []string, target string) bool {
	return slices.Contains(list, target)
}
