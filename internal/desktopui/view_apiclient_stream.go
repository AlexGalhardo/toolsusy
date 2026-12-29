package desktopui

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) apiStreamComposer() {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ui.Segmented(a.APIStreamKind, "WebSocket", "SSE").Label(a.t("api.stream_kind_label"))

		ui.TextInput(a.APIURL).
			Placeholder(a.t("api.stream_url_placeholder")).
			Label(a.t("api.url_label")).
			Style(
				s.Grow(1),
				s.MinWidth(220),
				s.Padding(8, 10),
				s.Radius(7),
				s.Background(colorBg),
				s.BorderWidth(1),
				s.BorderColor(colorField),
				s.TextColor(colorText),
				styleMono,
			)

		ui.Show(a.APIStreamConnected.Get, func() {
			ActionButton(a.t("api.stream_disconnect"), iconX, "danger", a.DisconnectAPIStream)
		}, func() {
			ActionButton(a.t("api.stream_connect"), iconPlug, "primary", a.ConnectAPIStream).
				Disabled(a.APIStreamBusy)
		})
	})

	// Outbound WebSocket send bar (only for WebSocket mode).
	ui.Show(func() bool { return a.APIStreamKind.Get() == 0 }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.APIStreamDraft).
				Placeholder(a.t("api.stream_message_placeholder")).
				OnSubmit(a.SendWSMessage).
				Label(a.t("api.stream_message_placeholder")).
				Style(
					s.Grow(1),
					s.Padding(7, 10),
					s.Radius(7),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorField),
					s.TextColor(colorText),
					styleMono,
				)
			ActionButton(a.t("api.send"), iconSend, "secondary", a.SendWSMessage).
				Disabled(func() bool { return !a.APIStreamConnected.Get() })
			ActionButton(a.t("api.stream_ping"), iconRefresh, "quiet", a.SendWSPing).
				Disabled(func() bool { return !a.APIStreamConnected.Get() })
		})
	})
}

func (a *App) apiStreamLogPane() {
	ui.Column().Style(
		stylePanel,
		s.Grow(1),
		s.MinHeight(0),
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Gap(10),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Justify(s.SpaceBetween),
			s.Align(s.Center),
			s.Gap(8),
			s.Wrap(true),
			s.NoShrink(true),
		).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(a.t("api.stream_log_heading")).
					Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))

				ui.Dynamic(func() {
					if a.APIStreamConnected.Get() {
						StateTag(a.t("api.stream_connected"), ToneOk, iconCircleCheck)
					} else {
						status := a.APIStreamStatus.Get()
						if status == "" {
							status = a.t("api.stream_disconnected")
						}
						StateTag(status, ToneMuted, iconPlug)
					}
				})
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.SearchField(a.APIStreamFilter).
					Placeholder(a.t("api.stream_filter_placeholder")).
					Label(a.t("api.stream_filter_placeholder")).
					Style(s.Width(180), s.Radius(6))

				ReactiveActionButton(
					func() string {
						if a.APIStreamPaused.Get() {
							return a.t("api.stream_resume")
						}
						return a.t("api.stream_pause")
					},
					a.t("api.stream_pause"),
					iconPause,
					"quiet",
					func() {
						a.APIStreamPaused.Set(!a.APIStreamPaused.Peek())
					},
				)

				ActionButton(a.t("common.clear"), iconTrash, "quiet", func() {
					a.APIStreamLog.Set(nil)
				})
			})
		})

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				entries := a.APIStreamLog.Get()
				filter := strings.ToLower(strings.TrimSpace(a.APIStreamFilter.Get()))

				var shown []apiStreamEntry
				for i := range entries {
					e := entries[i]
					if filter != "" {
						hay := strings.ToLower(e.Event + " " + e.Payload + " " + e.Direction + " " + e.Kind)
						if !strings.Contains(hay, filter) {
							continue
						}
					}
					shown = append(shown, e)
				}

				if len(shown) == 0 {
					ui.Column().
						Style(s.Width(s.Fill), s.Padding(32), s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).
						Children(func() {
							ui.Icon(iconPlug).Style(s.Width(24), s.Height(24), s.TextColor(colorDim))
							ui.Text(a.t("api.stream_log_empty")).Style(s.FontSize(13), s.TextColor(colorMuted))
						})
					return
				}

				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					for _, e := range slices.Backward(shown) {
						tone := ToneOk
						dirLabel := "IN"
						if e.Direction == "out" {
							tone = ToneAccent
							dirLabel = "OUT"
						}
						bodyShown, _ := preview(e.Payload)
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(6, 10),
							s.Radius(6),
							s.Background(colorBg),
							s.BorderWidth(1),
							s.BorderColor(colorLine),
							s.Align(s.Start),
							s.Gap(8),
						).Children(func() {
							StateTag(dirLabel, tone, nil)
							ui.Text(e.At.Local().Format("15:04:05")).
								Style(styleMono, s.FontSize(11), s.TextColor(colorDim), s.NoWrap(true))
							if e.Event != "" {
								ui.Text(e.Event).
									Style(styleMono, s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(colorMuted), s.NoWrap(true))
							}
							ui.Text(bodyShown).Selectable().
								Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.Grow(1))
						})
					}
				})
			})
		})
	})
}
