package desktopui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) twoFactorSettingsSection() {
	tf := a.twoFA

	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(a.t("twofa.heading")).
						Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
					ui.DynamicOn(tf.enabled.Get, func(on bool) {
						if on {
							StateTag(a.t("twofa.status_on"), ToneOk, iconShieldCheck)
						} else {
							StateTag(a.t("twofa.status_off"), ToneMuted, nil)
						}
					})
				})
				ui.Text(func() string {
					if tf.enabled.Get() {
						return a.t("twofa.codes_left", tf.codesLeft.Get())
					}
					return a.t("twofa.off_hint")
				}).Style(s.FontSize(12), s.TextColor(colorDim))
			})

			ui.DynamicOn(func() struct {
				on     bool
				action string
			} {
				return struct {
					on     bool
					action string
				}{on: tf.enabled.Get(), action: tf.action.Get()}
			}, func(st struct {
				on     bool
				action string
			},
			) {
				if st.action != "" {
					ActionButton(a.t("common.cancel"), nil, "quiet", func() {
						tf.action.Set("")
						tf.password.Set("")
						tf.code.Set("")
						tf.err.Set("")
					})
					return
				}

				if !st.on {
					ActionButton(a.t("twofa.setup_btn"), iconShieldCheck, "secondary", func() {
						tf.err.Set("")
						tf.notice.Set("")
						tf.password.Set("")
						tf.action.Set("setup")
					})
					return
				}

				ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
					ActionButton(a.t("twofa.regen_btn"), iconRefresh, "secondary", func() {
						tf.err.Set("")
						tf.notice.Set("")
						tf.password.Set("")
						tf.code.Set("")
						tf.newCodes.Set(nil)
						tf.action.Set("regen")
					})
					ActionButton(a.t("twofa.disable_btn"), nil, "danger", func() {
						tf.err.Set("")
						tf.notice.Set("")
						tf.password.Set("")
						tf.code.Set("")
						tf.newCodes.Set(nil)
						tf.action.Set("disable")
					})
				})
			})
		})

		ui.Show(func() bool { return tf.err.Get() != "" }, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Gap(8),
				s.Align(s.Center),
				s.Padding(8, 10),
				s.Radius(7),
				s.Background(colorDangerSoft),
				s.BorderWidth(1),
				s.BorderColor(colorDanger),
			).Role(ui.RoleAlert).Children(func() {
				ui.Icon(iconCircleAlert).Style(s.Width(15), s.Height(15), s.TextColor(colorDanger), s.NoShrink(true))
				ui.Text(tf.err).Style(s.FontSize(12), s.TextColor(colorDanger), s.Grow(1))
				a.reportIssueButton("error", "two_factor", tf.err.Peek)
			})
		})

		ui.Show(func() bool { return tf.notice.Get() != "" }, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Gap(8),
				s.Align(s.Center),
				s.Padding(8, 10),
				s.Radius(7),
				s.Background(colorOkSoft),
				s.BorderWidth(1),
				s.BorderColor(colorOk),
			).Children(func() {
				ui.Icon(iconCircleCheck).Style(s.Width(15), s.Height(15), s.TextColor(colorOk), s.NoShrink(true))
				ui.Text(tf.notice).Style(s.FontSize(12), s.TextColor(colorOk), s.Grow(1))
			})
		})

		// One-time recovery codes display.
		ui.DynamicOn(func() string { return strings.Join(tf.newCodes.Get(), "\n") }, func(joined string) {
			if joined == "" {
				return
			}

			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(12),
				s.Radius(8),
				s.Background(colorBg),
				s.BorderWidth(1),
				s.BorderColor(colorLine),
				s.Gap(8),
			).Children(func() {
				ui.Text(a.t("twofa.codes_save_title")).
					Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
				ui.Text(a.t("twofa.codes_save_hint")).
					Style(s.FontSize(12), s.TextColor(colorMuted), s.LineHeight(1.4))
				ui.Text(joined).Selectable().Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.LineHeight(1.6))
				ui.Row().Style(s.Gap(8)).Children(func() {
					ActionButton(a.t("twofa.copy_codes"), iconCopy, "secondary", func() {
						ui.Current().WriteClipboard(joined)
						tf.notice.Set(a.t("twofa.codes_copied"))
					})
					ActionButton(a.t("twofa.codes_saved"), iconCheck, "primary", func() {
						tf.newCodes.Set(nil)
					})
				})
			})
		})

		// Inline action panels: setup, confirm, regen, disable.
		ui.DynamicOn(tf.action.Get, func(action string) {
			switch action {
			case "setup":
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(12),
					s.Radius(8),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
					s.Gap(10),
				).Children(func() {
					ui.Text(a.t("twofa.setup_password_hint")).Style(s.FontSize(12), s.TextColor(colorMuted))
					a.passwordField(
						a.t("auth.password_label"),
						a.t("auth.password_signin_placeholder"),
						tf.password,
						a.beginTwoFactorSetup,
					)
					ActionButton(a.t("twofa.continue_btn"), nil, "primary", a.beginTwoFactorSetup).
						Disabled(tf.busy)
				})

			case "confirm":
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(12),
					s.Radius(8),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
					s.Gap(10),
				).Children(func() {
					ui.Text(a.t("twofa.scan_hint")).Style(s.FontSize(12), s.TextColor(colorMuted), s.LineHeight(1.4))

					if qr := tf.setupQR.Peek(); qr != nil {
						ui.Box().Style(
							s.Padding(10),
							s.Radius(8),
							s.Background(s.Hex("#ffffff")),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
							ui.Icon(qr).Style(s.Width(160), s.Height(160), s.TextColor(s.Hex("#000000")))
						})
					}

					ui.Row().
						Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).
						Children(func() {
							ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Text(a.t("twofa.manual_key")).Style(s.FontSize(11), s.TextColor(colorDim))
								ui.Text(tf.setupSecret).Selectable().
									Style(styleMono, s.FontSize(12), s.TextColor(colorText))
							})
							ActionButton(a.t("twofa.copy_secret"), iconCopy, "secondary", func() {
								ui.Current().WriteClipboard(tf.setupSecret.Peek())
								tf.notice.Set(a.t("twofa.secret_copied"))
							})
						})

					labeledTextInput(
						a.t("twofa.code_label"),
						a.t("twofa.code_placeholder"),
						tf.code,
						true,
						a.confirmTwoFactorSetup,
					)
					ActionButton(a.t("twofa.confirm_btn"), iconShieldCheck, "primary", a.confirmTwoFactorSetup).
						Disabled(tf.busy)
				})

			case "regen":
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(12),
					s.Radius(8),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
					s.Gap(10),
				).Children(func() {
					ui.Text(a.t("twofa.regen_hint")).Style(s.FontSize(12), s.TextColor(colorMuted))
					a.passwordField(
						a.t("auth.password_label"),
						a.t("auth.password_signin_placeholder"),
						tf.password,
						nil,
					)
					labeledTextInput(
						a.t("twofa.code_or_recovery_label"),
						a.t("twofa.code_placeholder"),
						tf.code,
						true,
						a.regenerateTwoFactorCodes,
					)
					ActionButton(a.t("twofa.regen_confirm_btn"), iconRefresh, "primary", a.regenerateTwoFactorCodes).
						Disabled(tf.busy)
				})

			case "disable":
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(12),
					s.Radius(8),
					s.Background(colorBg),
					s.BorderWidth(1),
					s.BorderColor(colorLine),
					s.Gap(10),
				).Children(func() {
					ui.Text(a.t("twofa.disable_hint")).Style(s.FontSize(12), s.TextColor(colorMuted))
					a.passwordField(
						a.t("auth.password_label"),
						a.t("auth.password_signin_placeholder"),
						tf.password,
						nil,
					)
					labeledTextInput(
						a.t("twofa.code_or_recovery_label"),
						a.t("twofa.code_placeholder"),
						tf.code,
						true,
						a.disableTwoFactor,
					)
					ActionButton(a.t("twofa.disable_confirm_btn"), nil, "danger", a.disableTwoFactor).
						Disabled(tf.busy)
				})
			}
		})
	})
}
