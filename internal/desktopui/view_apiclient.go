package desktopui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/AlexGalhardo/toolsusy/internal/apiclientlab"
)

func (a *App) apiClientView() {
	a.pageHeader(
		a.t("api.crumb"),
		a.t("api.title"),
		a.t("api.subtitle"),
		func() {
			ActionButton(a.t("api.import_btn"), iconUpload, "secondary", func() {
				a.APIShowImport.Set(!a.APIShowImport.Peek())
				a.APIImportError.Set("")
			})
			ActionButton(a.t("api.copy_curl"), iconCopy, "quiet", a.CopyAPIAsCURL)
		},
	)

	// Optional inline Import drawer (cURL / Postman / OpenAPI).
	ui.Show(a.APIShowImport.Get, func() {
		a.apiImportDrawer()
	})

	// Optional inline Environment editor drawer.
	ui.Show(a.APIShowEnvEditor.Get, func() {
		a.apiEnvEditorDrawer()
	})

	// 3-pane minimalist workbench: Left drawer + Right stacked Composer/Inspector.
	ui.Row().Style(
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Gap(14),
		s.Align(s.Stretch),
	).Children(func() {
		ui.Show(func() bool { return !a.APILeftCollapsed.Get() }, func() {
			a.apiLeftPane()
		})

		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Gap(12),
		).Children(func() {
			// Protocol switcher + drawer toggle + notice/error strip.
			ui.Row().Style(
				stylePanel,
				s.Width(s.Fill),
				s.Padding(8, 12),
				s.Justify(s.SpaceBetween),
				s.Align(s.Center),
				s.Gap(10),
				s.Wrap(true),
				s.NoShrink(true),
			).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Button("").
						Label(a.t("api.toggle_drawer")).
						Style(styleIconBtnBordered).
						OnClick(func() {
							a.APILeftCollapsed.Set(!a.APILeftCollapsed.Peek())
						}).
						Children(func() {
							ui.Icon(func() *ui.SVG {
								if a.APILeftCollapsed.Get() {
									return iconPanelOpen
								}
								return iconPanelClose
							}).Style(s.Width(15), s.Height(15))
						})

					ui.Segmented(
						a.APIProtocol,
						a.t("api.proto_rest"),
						a.t("api.proto_graphql"),
						a.t("api.proto_jsonrpc"),
						a.t("api.proto_grpc"),
						a.t("api.proto_stream"),
					).Label(a.t("api.protocol_label"))
				})

				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return a.APINotice.Get() != "" }, func() {
						ui.Dynamic(func() {
							StateTag(a.APINotice.Get(), ToneOk, iconCircleCheck)
						})
					})
					ui.Show(func() bool { return a.APIError.Get() != "" }, func() {
						ui.Dynamic(func() {
							StateTag(a.APIError.Get(), ToneDanger, iconCircleAlert)
						})
					})
				})
			})

			// Top-right Request Composer.
			a.apiComposerPane()

			// Bottom-right Response Inspector (or Live Stream Log for WS/SSE).
			ui.DynamicOn(a.APIProtocol.Get, func(proto int) {
				if proto == apiProtoStream {
					a.apiStreamLogPane()
					return
				}
				a.apiResponseInspectorPane()
			})
		})
	})
}

func (a *App) apiLeftPane() {
	ui.Column().Style(
		stylePanel,
		s.Width(270),
		s.NoShrink(true),
		s.Height(s.Fill),
		s.Padding(12),
		s.Gap(10),
	).Children(func() {
		// Environment selector bar.
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text(a.t("api.env_heading")).
					Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorDim))
				ActionButton(a.t("api.env_edit"), nil, "quiet", func() {
					a.APIShowEnvEditor.Set(!a.APIShowEnvEditor.Peek())
				})
			})

			ui.Dynamic(func() {
				envs := a.APIEnvironments.Get()
				activeIdx := a.APIActiveEnvIdx.Get()
				ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
					a.apiEnvPill(a.t("api.env_none"), 0, activeIdx == 0)
					for i := range envs {
						envIdx := i + 1
						a.apiEnvPill(envs[i].Name, envIdx, activeIdx == envIdx)
					}
				})
			})
		})

		ui.Divider().Style(s.Background(colorLine))

		// Collections / History tab switcher.
		ui.Segmented(a.APILeftTab, a.t("api.tab_collections"), a.t("api.tab_history")).
			FillEqually().
			Label(a.t("api.drawer_tabs_label"))

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.DynamicOn(a.APILeftTab.Get, func(tab int) {
				if tab == 1 {
					a.apiHistoryList()
					return
				}
				a.apiCollectionsList()
			})
		})
	})
}

func (a *App) apiEnvPill(label string, idx int, active bool) {
	st := s.Of(
		s.Padding(4, 8),
		s.Radius(6),
		s.BorderWidth(1),
		s.BorderColor(colorLine),
		s.Background(colorBg),
	)
	txtColor := colorMuted
	if active {
		st = s.Of(
			s.Padding(4, 8),
			s.Radius(6),
			s.BorderWidth(1),
			s.BorderColor(colorAccent),
			s.Background(colorAccentSoft),
		)
		txtColor = colorAccent
	}
	ui.ButtonBase().Label(label).Style(st).OnClick(func() {
		a.APIActiveEnvIdx.Set(idx)
		a.saveAPIClientStore()
	}).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(txtColor), s.NoWrap(true))
	})
}

func (a *App) apiCollectionsList() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		// Quick save current request to collection.
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.APISaveName).
				Placeholder(a.t("api.save_name_placeholder")).
				Label(a.t("api.save_name_placeholder")).
				Style(
					s.Grow(1),
					s.Padding(6, 8),
					s.Radius(6),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorField),
					s.TextColor(colorText),
					s.FontSize(12),
				)
			ActionButton(a.t("api.save_req"), iconSave, "secondary", a.SaveCurrentAPIRequestToCollection)
		})

		ui.Dynamic(func() {
			cols := a.APICollections.Get()
			if len(cols) == 0 {
				ui.Text(a.t("api.collections_empty")).Style(s.FontSize(12), s.TextColor(colorDim))
				return
			}

			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				for ci := range cols {
					col := cols[ci]
					colIdx := ci
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Text(col.Name).
							Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
						for ii := range col.Items {
							item := col.Items[ii]
							itemIdx := ii
							req := item.Request
							ui.Row().Style(
								s.Width(s.Fill),
								s.Padding(6, 8),
								s.Radius(6),
								s.Background(colorBg),
								s.BorderWidth(1),
								s.BorderColor(colorLine),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
								s.Gap(6),
							).Children(func() {
								ui.ButtonBase().Label(item.Name).Style(s.Grow(1), s.MinWidth(0)).OnClick(func() {
									a.LoadAPIRequest(req)
								}).Children(func() {
									ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
										ui.Text(shortProtoTag(req)).
											Style(styleMono, s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colorAccent), s.NoWrap(true))
										ui.Text(item.Name).
											Style(s.FontSize(12), s.TextColor(colorText), s.SingleLine(true), s.Grow(1))
									})
								})
								ui.Button("").
									Label(a.t("api.delete_item", item.Name)).
									Style(styleIconBtn).
									OnClick(func() { a.DeleteCollectionItem(colIdx, itemIdx) }).
									Children(func() {
										ui.Icon(iconX).Style(s.Width(12), s.Height(12))
									})
							})
						}
					})
				}
			})
		})
	})
}

func (a *App) apiHistoryList() {
	ui.Dynamic(func() {
		hist := a.APIHistory.Get()
		if len(hist) == 0 {
			ui.Text(a.t("api.history_empty")).Style(s.FontSize(12), s.TextColor(colorDim))
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			for i := range hist {
				h := hist[i]
				req := h.Request
				ui.ButtonBase().Label(h.Name).Style(
					s.Width(s.Fill),
					s.Padding(7, 8),
					s.Radius(6),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
					s.Hover(s.BorderColor(colorField)),
				).OnClick(func() {
					a.LoadAPIRequest(req)
				}).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
							ui.Text(h.Method).
								Style(styleMono, s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colorAccent))
							statusColor := colorOk
							if !h.Success {
								statusColor = colorDanger
							}
							ui.Text(h.StatusText).Style(styleMono, s.FontSize(11), s.TextColor(statusColor))
						})
						ui.Text(h.URL).Style(s.FontSize(11), s.TextColor(colorMuted), s.SingleLine(true))
					})
				})
			}
		})
	})
}

func (a *App) apiImportDrawer() {
	ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text(a.t("api.import_title")).
				Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
			ui.Segmented(a.APIImportMode, "cURL", "Postman v2.1", "OpenAPI 3.x").
				Label(a.t("api.import_mode_label"))
		})

		ui.TextArea(a.APIImportDraft).
			Placeholder(a.t("api.import_placeholder")).
			Label(a.t("api.import_title")).
			Style(
				s.Width(s.Fill),
				s.Height(90),
				styleMono,
				s.FontSize(12),
				s.Padding(8),
				s.Background(colorBg),
				s.BorderWidth(1),
				s.BorderColor(colorField),
				s.Radius(6),
				s.TextColor(colorText),
			)

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return a.APIImportError.Get() != "" }, func() {
				ui.Dynamic(func() {
					StateTag(a.APIImportError.Get(), ToneDanger, iconCircleAlert)
				})
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ActionButton(a.t("common.cancel"), nil, "quiet", func() {
					a.APIShowImport.Set(false)
					a.APIImportError.Set("")
				})
				ActionButton(a.t("api.import_apply"), iconUpload, "primary", a.ImportAPIDraft)
			})
		})
	})
}

func (a *App) apiEnvEditorDrawer() {
	ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Text(a.t("api.env_editor_title")).
				Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))

			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.APIEnvNewName).
					Placeholder(a.t("api.env_new_placeholder")).
					Label(a.t("api.env_new_placeholder")).
					Style(s.Width(140), s.Padding(5, 8), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText))
				ActionButton(a.t("api.env_create"), iconPlus, "secondary", a.CreateAPIEnvironment)
				ActionButton(a.t("api.close"), iconX, "quiet", func() { a.APIShowEnvEditor.Set(false) })
			})
		})

		// Add variable row.
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.TextInput(a.APIEnvVarKey).
				Placeholder(a.t("api.var_key_placeholder")).
				Label(a.t("api.var_key_placeholder")).
				Style(s.Width(160), s.Padding(6, 8), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
			ui.TextInput(a.APIEnvVarVal).
				Placeholder(a.t("api.var_val_placeholder")).
				Password(a.APIEnvVarSecret.Get).
				Label(a.t("api.var_val_placeholder")).
				Style(s.Grow(1), s.MinWidth(180), s.Padding(6, 8), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
			ui.Checkbox(a.APIEnvVarSecret, a.t("api.var_secret"))
			ActionButton(a.t("api.add_var"), iconPlus, "primary", a.AddAPIEnvVar)
		})

		// Variables list of active environment.
		ui.Dynamic(func() {
			envs := a.APIEnvironments.Get()
			idx := a.APIActiveEnvIdx.Get()
			if idx <= 0 || idx > len(envs) {
				ui.Text(a.t("api.env_select_hint")).Style(s.FontSize(12), s.TextColor(colorDim))
				return
			}
			vars := envs[idx-1].Variables
			if len(vars) == 0 {
				ui.Text(a.t("api.env_vars_empty")).Style(s.FontSize(12), s.TextColor(colorDim))
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for i := range vars {
					v := vars[i]
					vi := i
					shownVal := v.Value
					if v.Secret {
						shownVal = "••••••••"
					}
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(5, 8),
						s.Radius(6),
						s.Background(colorBg),
						s.BorderWidth(1),
						s.BorderColor(colorLine),
						s.Justify(s.SpaceBetween),
						s.Align(s.Center),
						s.Gap(8),
					).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text("{{"+v.Key+"}}").
								Style(styleMono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorAccent))
							ui.Text(shownVal).
								Style(styleMono, s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true), s.Grow(1))
							if !v.Enabled {
								StateTag(a.t("api.disabled"), ToneMuted, nil)
							}
						})
						ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
							ActionButton(a.t("api.toggle"), nil, "quiet", func() { a.ToggleAPIEnvVar(vi) })
							ui.Button("").
								Label(a.t("api.remove_var", v.Key)).
								Style(styleIconBtn).
								OnClick(func() { a.RemoveAPIEnvVar(vi) }).
								Children(func() { ui.Icon(iconTrash).Style(s.Width(13), s.Height(13)) })
						})
					})
				}
			})
		})
	})
}

func (a *App) apiComposerPane() {
	ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.DynamicOn(a.APIProtocol.Get, func(proto int) {
			switch proto {
			case apiProtoGraphQL:
				a.apiGraphQLComposer()
			case apiProtoJSONRPC:
				a.apiJSONRPCComposer()
			case apiProtoGRPC:
				a.apiGRPCComposer()
			case apiProtoStream:
				a.apiStreamComposer()
			default:
				a.apiRESTComposer()
			}
		})
	})
}

func (a *App) apiURLActionBar(showMethod bool) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		if showMethod {
			ui.Select(a.APIMethod, apiHTTPMethods).Label(a.t("api.method_label")).Style(s.Width(104))
		}

		ui.TextInput(a.APIURL).
			Placeholder(a.t("api.url_placeholder")).
			OnSubmit(a.SendAPIRequest).
			Label(a.t("api.url_label")).
			Style(
				s.Grow(1),
				s.Padding(8, 10),
				s.Radius(7),
				s.Background(colorBg),
				s.BorderWidth(1),
				s.BorderColor(colorField),
				s.TextColor(colorText),
				styleMono,
			)

		ui.Show(a.APIBusy.Get, func() {
			ActionButton(a.t("common.cancel"), iconX, "danger", a.CancelAPIRequest)
		}, func() {
			ActionButton(a.t("api.send"), iconSend, "primary", a.SendAPIRequest)
		})
	})
}

func (a *App) apiRESTComposer() {
	a.apiURLActionBar(true)

	ui.Segmented(
		a.APIComposerTab,
		a.t("api.tab_params"),
		a.t("api.tab_headers"),
		a.t("api.tab_auth"),
		a.t("api.tab_body"),
	).Label(a.t("api.composer_tabs_label"))

	ui.DynamicOn(a.APIComposerTab.Get, func(tab int) {
		switch tab {
		case 0:
			a.apiKVEditor(a.APIParams, a.APIParamKey, a.APIParamVal, nil, a.t("api.param_key"), a.t("api.param_val"))
		case 1:
			a.apiKVEditor(
				a.APIHeaders,
				a.APIHeaderKey,
				a.APIHeaderVal,
				a.APIHeaderSec,
				a.t("api.header_key"),
				a.t("api.header_val"),
			)
		case 2:
			a.apiAuthEditor()
		default:
			a.apiBodyEditor()
		}
	})
}

func (a *App) apiGraphQLComposer() {
	a.apiURLActionBar(false)

	ui.Row().
		Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).
		Children(func() {
			ui.Segmented(
				a.APIGQLTab,
				a.t("api.gql_query"),
				a.t("api.gql_variables"),
				a.t("api.gql_schema"),
				a.t("api.tab_headers"),
			).Label(a.t("api.gql_tabs_label"))

			ActionButton(a.t("api.gql_introspect"), iconRefresh, "secondary", a.IntrospectGraphQL).
				Disabled(a.APIGQLSchemaBusy)
		})

	ui.DynamicOn(a.APIGQLTab.Get, func(tab int) {
		switch tab {
		case 1:
			ui.TextArea(a.APIGQLVariables).
				Placeholder(`{"id": "1"}`).
				Label(a.t("api.gql_variables")).
				Style(s.Width(s.Fill), s.Height(110), styleMono, s.FontSize(12), s.Padding(8), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.Radius(6), s.TextColor(colorText))
		case 2:
			a.apiGraphQLSchemaView()
		case 3:
			a.apiKVEditor(
				a.APIHeaders,
				a.APIHeaderKey,
				a.APIHeaderVal,
				a.APIHeaderSec,
				a.t("api.header_key"),
				a.t("api.header_val"),
			)
		default:
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.TextInput(a.APIGQLOperation).
					Placeholder(a.t("api.gql_operation_placeholder")).
					Label(a.t("api.gql_operation_placeholder")).
					Style(s.Width(260), s.Padding(6, 8), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
				ui.TextArea(a.APIGQLQuery).
					Placeholder("query { viewer { id } }").
					Label(a.t("api.gql_query")).
					Style(s.Width(s.Fill), s.Height(110), styleMono, s.FontSize(12), s.Padding(8), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.Radius(6), s.TextColor(colorText))
			})
		}
	})
}

func (a *App) apiGraphQLSchemaView() {
	ui.Dynamic(func() {
		if a.APIGQLSchemaBusy.Get() {
			ui.Text(a.t("api.gql_introspecting")).Style(s.FontSize(12), s.TextColor(colorMuted))
			return
		}
		if errTxt := a.APIGQLSchemaErr.Get(); errTxt != "" {
			StateTag(errTxt, ToneDanger, iconCircleAlert)
			return
		}
		schema := a.APIGQLSchema.Get()
		if schema == nil {
			ui.Text(a.t("api.gql_schema_empty")).Style(s.FontSize(12), s.TextColor(colorDim))
			return
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(120)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				if len(schema.Queries) > 0 {
					ui.Text(a.t("api.gql_queries_heading", len(schema.Queries))).
						Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorAccent))
					for _, q := range schema.Queries {
						qName := q.Name
						ui.ButtonBase().
							Label(qName).
							Style(s.Padding(3, 6), s.Radius(4), s.Hover(s.Background(colorRaised))).
							OnClick(func() {
								a.APIGQLQuery.Set(fmt.Sprintf("query {\n  %s\n}", qName))
								a.APIGQLTab.Set(0)
							}).
							Children(func() {
								ui.Text(q.Name+": "+q.Type.String()).
									Style(styleMono, s.FontSize(12), s.TextColor(colorText))
							})
					}
				}
				if len(schema.Mutations) > 0 {
					ui.Text(a.t("api.gql_mutations_heading", len(schema.Mutations))).
						Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorWarn))
					for _, m := range schema.Mutations {
						mName := m.Name
						ui.ButtonBase().
							Label(mName).
							Style(s.Padding(3, 6), s.Radius(4), s.Hover(s.Background(colorRaised))).
							OnClick(func() {
								a.APIGQLQuery.Set(fmt.Sprintf("mutation {\n  %s\n}", mName))
								a.APIGQLTab.Set(0)
							}).
							Children(func() {
								ui.Text(m.Name+": "+m.Type.String()).
									Style(styleMono, s.FontSize(12), s.TextColor(colorText))
							})
					}
				}
				ui.Text(a.t("api.gql_types_count", len(schema.Types))).Style(s.FontSize(11), s.TextColor(colorDim))
			})
		})
	})
}

func (a *App) apiJSONRPCComposer() {
	a.apiURLActionBar(false)

	ui.Row().
		Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Wrap(true), s.Gap(8)).
		Children(func() {
			ui.Segmented(a.APIRPCMode, a.t("api.rpc_single"), a.t("api.rpc_batch")).
				Label(a.t("api.rpc_mode_label"))

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ActionButton("MCP initialize", iconSparkles, "quiet", func() {
					a.LoadAPIRequest(apiclientlab.NewMCPInitializeRequest(a.APIURL.Peek()))
				})
				ActionButton("MCP tools/list", iconSparkles, "quiet", func() {
					a.LoadAPIRequest(apiclientlab.NewMCPToolsListRequest(a.APIURL.Peek()))
				})
				ActionButton("MCP tools/call", iconSparkles, "quiet", func() {
					a.LoadAPIRequest(
						apiclientlab.NewMCPToolsCallRequest(a.APIURL.Peek(), "example_tool", map[string]any{}),
					)
				})
			})
		})

	ui.DynamicOn(a.APIRPCMode.Get, func(mode int) {
		if mode == 1 {
			ui.TextArea(a.APIRPCBatch).
				Placeholder(`[{"method":"ping","params":"{}","id":"1"}]`).
				Label(a.t("api.rpc_batch")).
				Style(s.Width(s.Fill), s.Height(110), styleMono, s.FontSize(12), s.Padding(8), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.Radius(6), s.TextColor(colorText))
			return
		}

		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.TextInput(a.APIRPCMethod).
					Placeholder(a.t("api.rpc_method_placeholder")).
					Label(a.t("api.rpc_method_placeholder")).
					Style(s.Grow(1), s.MinWidth(180), s.Padding(6, 8), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
				ui.TextInput(a.APIRPCID).
					Placeholder("id").
					Label("JSON-RPC ID").
					Style(s.Width(90), s.Padding(6, 8), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
				ui.Checkbox(a.APIRPCNotification, a.t("api.rpc_notification"))
			})
			ui.TextArea(a.APIRPCParams).
				Placeholder(`{}`).
				Label(a.t("api.rpc_params_label")).
				Style(s.Width(s.Fill), s.Height(90), styleMono, s.FontSize(12), s.Padding(8), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.Radius(6), s.TextColor(colorText))
		})
	})
}

func (a *App) apiGRPCComposer() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ui.TextInput(a.APIGRPCTarget).
			Placeholder("127.0.0.1:50051").
			Label(a.t("api.grpc_target_label")).
			Style(s.Grow(1), s.MinWidth(200), s.Padding(8, 10), s.Radius(7), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)

		ui.Checkbox(a.APIGRPCPlaintext, a.t("api.grpc_plaintext"))
		ActionButton(a.t("api.grpc_reflect"), iconRefresh, "secondary", a.DiscoverGRPCServices).
			Disabled(a.APIGRPCDiscoverBusy)
		ActionButton(a.t("api.grpc_load_proto"), iconFolderOpen, "quiet", a.LoadGRPCProtoFilesAsync)

		ui.Show(a.APIBusy.Get, func() {
			ActionButton(a.t("common.cancel"), iconX, "danger", a.CancelAPIRequest)
		}, func() {
			ActionButton(a.t("api.send"), iconSend, "primary", a.SendAPIRequest)
		})
	})

	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ui.TextInput(a.APIGRPCService).
			Placeholder(a.t("api.grpc_service_placeholder")).
			Label(a.t("api.grpc_service_placeholder")).
			Style(s.Grow(1), s.MinWidth(180), s.Padding(6, 8), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
		ui.TextInput(a.APIGRPCMethod).
			Placeholder(a.t("api.grpc_method_placeholder")).
			Label(a.t("api.grpc_method_placeholder")).
			Style(s.Grow(1), s.MinWidth(160), s.Padding(6, 8), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
	})

	ui.Segmented(
		a.APIGRPCTab,
		a.t("api.grpc_tab_message"),
		a.t("api.grpc_tab_metadata"),
		a.t("api.grpc_tab_services"),
	).Label(a.t("api.grpc_tabs_label"))

	ui.DynamicOn(a.APIGRPCTab.Get, func(tab int) {
		switch tab {
		case 1:
			a.apiKVEditor(
				a.APIGRPCMetadata,
				a.APIGRPCMetaKey,
				a.APIGRPCMetaVal,
				nil,
				a.t("api.header_key"),
				a.t("api.header_val"),
			)
		case 2:
			a.apiGRPCServicesView()
		default:
			ui.TextArea(a.APIGRPCPayload).
				Placeholder(`{}`).
				Label(a.t("api.grpc_tab_message")).
				Style(s.Width(s.Fill), s.Height(100), styleMono, s.FontSize(12), s.Padding(8), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.Radius(6), s.TextColor(colorText))
		}
	})
}

func (a *App) apiGRPCServicesView() {
	ui.Dynamic(func() {
		if errTxt := a.APIGRPCDiscoverErr.Get(); errTxt != "" {
			StateTag(errTxt, ToneDanger, iconCircleAlert)
		}
		services := a.APIGRPCServices.Get()
		if len(services) == 0 {
			ui.Text(a.t("api.grpc_services_empty")).Style(s.FontSize(12), s.TextColor(colorDim))
			return
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(110)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for _, svc := range services {
					svcName := svc.Name
					ui.Text(svcName).
						Style(styleMono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorAccent))
					for _, m := range svc.Methods {
						method := m
						ui.ButtonBase().
							Label(method.FullName).
							Style(s.Padding(4, 8), s.Radius(5), s.Hover(s.Background(colorRaised))).
							OnClick(func() {
								a.SelectGRPCMethod(svcName, method)
							}).
							Children(func() {
								ui.Text(method.Name+" ("+method.InputType+" -> "+method.OutputType+")").
									Style(styleMono, s.FontSize(11), s.TextColor(colorText))
							})
					}
				}
			})
		})
	})
}

func (a *App) apiKVEditor(
	list *ui.Signal[[]apiclientlab.KeyValue],
	keySig, valSig *ui.Signal[string],
	secSig *ui.Signal[bool],
	keyPh, valPh string,
) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.TextInput(keySig).
				Placeholder(keyPh).
				Label(keyPh).
				Style(s.Width(170), s.Padding(6, 8), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
			ui.TextInput(valSig).
				Placeholder(valPh).
				Label(valPh).
				Style(s.Grow(1), s.MinWidth(180), s.Padding(6, 8), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
			if secSig != nil {
				ui.Checkbox(secSig, a.t("api.var_secret"))
			}
			ActionButton(a.t("api.add_row"), iconPlus, "secondary", func() {
				addKVRow(list, keySig, valSig, secSig)
			})
		})

		ui.Dynamic(func() {
			rows := list.Get()
			if len(rows) == 0 {
				ui.Text(a.t("api.kv_empty")).Style(s.FontSize(12), s.TextColor(colorDim))
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for i := range rows {
					row := rows[i]
					idx := i
					shownVal := row.Value
					if row.Secret {
						shownVal = "••••••••"
					}
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(5, 8),
						s.Radius(6),
						s.Background(colorBg),
						s.BorderWidth(1),
						s.BorderColor(colorLine),
						s.Justify(s.SpaceBetween),
						s.Align(s.Center),
						s.Gap(8),
					).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(row.Key).
								Style(styleMono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorText))
							ui.Text(shownVal).
								Style(styleMono, s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true), s.Grow(1))
							if !row.Enabled {
								StateTag(a.t("api.disabled"), ToneMuted, nil)
							}
						})
						ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
							ActionButton(a.t("api.toggle"), nil, "quiet", func() { toggleKVRow(list, idx) })
							ui.Button("").
								Label(a.t("api.remove_row", row.Key)).
								Style(styleIconBtn).
								OnClick(func() { removeKVRow(list, idx) }).
								Children(func() { ui.Icon(iconTrash).Style(s.Width(13), s.Height(13)) })
						})
					})
				}
			})
		})
	})
}

func (a *App) apiAuthEditor() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Segmented(a.APIAuthType, a.t("api.auth_none"), "Bearer", "Basic", "API Key").
			Label(a.t("api.tab_auth"))

		ui.DynamicOn(a.APIAuthType.Get, func(authType int) {
			switch authType {
			case 1:
				ui.TextInput(a.APIAuthToken).
					Placeholder(a.t("api.auth_bearer_placeholder")).
					Password(true).
					Label(a.t("api.auth_bearer_placeholder")).
					Style(s.Width(s.Fill), s.Padding(7, 10), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
			case 2:
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.TextInput(a.APIAuthUser).
						Placeholder(a.t("api.auth_user")).
						Label(a.t("api.auth_user")).
						Style(s.Grow(1), s.Padding(7, 10), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText))
					ui.TextInput(a.APIAuthPass).
						Placeholder(a.t("api.auth_pass")).
						Password(true).
						Label(a.t("api.auth_pass")).
						Style(s.Grow(1), s.Padding(7, 10), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText))
				})
			case 3:
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.TextInput(a.APIAuthKeyName).
						Placeholder("X-API-Key").
						Label(a.t("api.auth_key_name")).
						Style(s.Width(160), s.Padding(7, 10), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
					ui.TextInput(a.APIAuthKeyVal).
						Placeholder(a.t("api.auth_key_value")).
						Password(true).
						Label(a.t("api.auth_key_value")).
						Style(s.Grow(1), s.MinWidth(180), s.Padding(7, 10), s.Radius(6), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.TextColor(colorText), styleMono)
					ui.Segmented(a.APIAuthKeyIn, a.t("api.auth_in_header"), a.t("api.auth_in_query")).
						Label(a.t("api.auth_in_label"))
				})
			default:
				ui.Text(a.t("api.auth_none_hint")).Style(s.FontSize(12), s.TextColor(colorDim))
			}
		})
	})
}

func (a *App) apiBodyEditor() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Segmented(a.APIBodyMode, a.t("api.body_none"), "JSON", "Text", "Form", "Raw").
			Label(a.t("api.tab_body"))

		ui.DynamicOn(a.APIBodyMode.Get, func(mode int) {
			switch mode {
			case 0:
				ui.Text(a.t("api.body_none_hint")).Style(s.FontSize(12), s.TextColor(colorDim))
			case 3:
				a.apiKVEditor(
					a.APIBodyForm,
					a.APIFormKey,
					a.APIFormVal,
					nil,
					a.t("api.param_key"),
					a.t("api.param_val"),
				)
			default:
				ui.TextArea(a.APIBodyRaw).
					Placeholder(`{"hello": "world"}`).
					Label(a.t("api.tab_body")).
					Style(s.Width(s.Fill), s.Height(100), styleMono, s.FontSize(12), s.Padding(8), s.Background(colorBg), s.BorderWidth(1), s.BorderColor(colorField), s.Radius(6), s.TextColor(colorText))
			}
		})
	})
}

func (a *App) apiResponseInspectorPane() {
	ui.Column().Style(
		stylePanel,
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Gap(10),
	).Children(func() {
		// Header bar: status badge, timing telemetry, tabs, Copy / Save.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Justify(s.SpaceBetween),
			s.Align(s.Center),
			s.Gap(8),
			s.Wrap(true),
			s.NoShrink(true),
		).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Dynamic(func() {
					resp := a.APIResp.Get()
					if !resp.Ready {
						ui.Text(a.t("api.response_heading")).
							Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
						return
					}
					tone := ToneOk
					ico := iconCircleCheck
					if !resp.Success {
						tone = ToneDanger
						ico = iconCircleAlert
					}
					StateTag(resp.StatusText, tone, ico)
					ui.Text(fmt.Sprintf("%.0f ms · %s", resp.ElapsedMS, FormatBytes(resp.SizeBytes))).
						Style(styleMono, s.FontSize(12), s.TextColor(colorMuted))
					if len(resp.UnresolvedVars) > 0 {
						StateTag(
							a.t("api.unresolved_vars", strings.Join(resp.UnresolvedVars, ", ")),
							ToneWarn,
							iconTriAlert,
						)
					}
				})

				ui.Segmented(
					a.APIRespTab,
					a.t("api.resp_pretty"),
					a.t("api.resp_raw"),
					a.t("api.resp_headers"),
					a.t("api.resp_trailers"),
					a.t("api.resp_timings"),
				).Label(a.t("api.resp_tabs_label"))
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ActionButton(a.t("dev.copy"), iconCopy, "quiet", a.CopyAPIResponseBody).
					Disabled(func() bool { return !a.APIResp.Get().Ready })
				ActionButton(a.t("data.save"), iconDownload, "secondary", a.SaveAPIResponseBodyAsync).
					Disabled(func() bool { return !a.APIResp.Get().Ready })
			})
		})

		// Body / Headers / Trailers / Timings viewer.
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				resp := a.APIResp.Get()
				tab := a.APIRespTab.Get()
				if !resp.Ready {
					ui.Column().
						Style(s.Width(s.Fill), s.Padding(32), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).
						Children(func() {
							ui.Icon(iconSend).Style(s.Width(24), s.Height(24), s.TextColor(colorDim))
							ui.Text(a.t("api.response_empty")).Style(s.FontSize(13), s.TextColor(colorMuted))
						})
					return
				}

				switch tab {
				case 1:
					a.apiPreviewBodyBlock(resp.RawBody)
				case 2:
					a.apiHeaderMapTable(resp.Headers, a.t("api.no_headers"))
				case 3:
					a.apiHeaderMapTable(resp.Trailers, a.t("api.no_trailers"))
				case 4:
					a.apiTimingsView(resp.Timing)
				default:
					body := resp.PrettyBody
					if body == "" {
						body = resp.RawBody
					}
					a.apiPreviewBodyBlock(body)
				}
			})
		})
	})
}

func (a *App) apiPreviewBodyBlock(full string) {
	if full == "" {
		ui.Text(a.t("api.empty_body")).Style(s.FontSize(12), s.TextColor(colorDim))
		return
	}
	shown, cut := preview(full)
	ui.Column().Style(s.Width(s.Fill), s.Padding(8), s.Gap(8), s.Radius(6), s.Background(colorBg)).Children(func() {
		ui.Text(shown).Selectable().Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.LineHeight(1.45))
		if cut {
			ui.Text(a.t("dev.preview_cut", maxPreview>>10)).Style(s.FontSize(12), s.TextColor(colorWarn))
		}
	})
}

func (a *App) apiHeaderMapTable(m map[string][]string, emptyText string) {
	if len(m) == 0 {
		ui.Text(emptyText).Style(s.FontSize(12), s.TextColor(colorDim))
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for _, k := range keys {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(5, 8),
				s.Radius(5),
				s.Background(colorBg),
				s.Gap(12),
			).Children(func() {
				ui.Text(k).
					Style(styleMono, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorAccent), s.Width(200), s.NoShrink(true))
				ui.Text(strings.Join(m[k], ", ")).
					Selectable().
					Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.Grow(1))
			})
		}
	})
}

func (a *App) apiTimingsView(tm apiclientlab.Timing) {
	rows := []struct {
		label string
		ms    float64
	}{
		{"DNS", tm.DNSMS},
		{"TCP", tm.TCPMS},
		{"TLS", tm.TLSMS},
		{"TTFB", tm.TTFBMS},
		{a.t("api.timing_total"), tm.TotalMS},
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for _, r := range rows {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(6, 10),
				s.Radius(6),
				s.Background(colorBg),
				s.Justify(s.SpaceBetween),
			).Children(func() {
				ui.Text(r.label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
				ui.Text(strconv.FormatFloat(r.ms, 'f', 2, 64)+" ms").
					Style(styleMono, s.FontSize(12), s.TextColor(colorText))
			})
		}
	})
}

func shortProtoTag(req apiclientlab.Request) string {
	switch req.Protocol {
	case apiclientlab.ProtocolGraphQL:
		return "GQL"
	case apiclientlab.ProtocolJSONRPC:
		return "RPC"
	case apiclientlab.ProtocolGRPC:
		return "gRPC"
	case apiclientlab.ProtocolWebSocket:
		return "WS"
	case apiclientlab.ProtocolSSE:
		return "SSE"
	default:
		if req.Method != "" {
			return strings.ToUpper(req.Method)
		}
		return "GET"
	}
}
