package desktopui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var authShowcaseRoutes = [][2]string{
	{"PNG", "WEBP"},
	{"MOV", "MP4"},
	{"DOCX", "PDF"},
	{"WAV", "MP3"},
	{"GIF", "SVG"},
	{"JSON", "YAML"},
	{"PDF", "TXT"},
	{"ZIP", "FILES"},
	{"JPEG", "AVIF"},
	{"MP4", "GIF"},
	{"CSV", "JSON"},
	{"FLAC", "OGG"},
}

func (a *App) authView() {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(colorBg),
		s.Align(s.Stretch),
	).Children(func() {
		a.authBrandPanel()
		a.authFormPane()
	})
}

func (a *App) authBrandPanel() {
	ui.Column().Style(
		s.Width(s.Percent(44)),
		s.MinWidth(320),
		s.MaxWidth(560),
		s.Height(s.Fill),
		s.Background(colorSide),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(colorLine),
		s.Padding(40),
		s.Justify(s.SpaceBetween),
	).Children(func() {
		BrandMark(34, true)

		ui.Column().Style(s.Gap(18), s.MaxWidth(440)).Children(func() {
			ui.Text(a.t("auth.brand_headline")).Style(
				s.FontSize(30),
				s.FontWeight(s.Bold),
				s.LineHeight(1.2),
				s.TextColor(colorText),
			)
			ui.Text(a.t("auth.brand_body")).Style(
				s.FontSize(14),
				s.LineHeight(1.5),
				s.TextColor(colorMuted),
			)

			ui.Row().Style(s.Wrap(true), s.GapX(8), s.GapY(8), s.Padding(8, 0, 0, 0)).Children(func() {
				for _, pair := range authShowcaseRoutes {
					RouteBadge(pair[0], pair[1], true)
				}
			})
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(iconLock).Style(s.Width(14), s.Height(14), s.TextColor(colorDim))
			ui.Text(a.t("auth.open_source_version", a.Version())).Style(
				s.FontSize(13),
				s.TextColor(colorDim),
			)
		})
	})
}

func (a *App) authFormPane() {
	ui.Column().Style(
		s.Grow(1),
		s.Height(s.Fill),
		s.Padding(28, 36),
	).Children(func() {
		// Top-right theme switcher button matching design/v1/screens_auth.py.
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button("").Label(a.t("auth.toggle_theme")).Style(styleQuietBtn).OnClick(a.ToggleTheme).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Icon(func() *ui.SVG {
						if a.Dark.Get() {
							return iconSun
						}
						return iconMoon
					}).Style(s.Width(15), s.Height(15))
					ui.Text(func() string {
						if a.Dark.Get() {
							return a.t("auth.light_theme")
						}
						return a.t("auth.dark_theme")
					}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.NoWrap(true))
				})
			})
		})

		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(
				s.MinHeight(s.Fill),
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Padding(16, 0),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(390), s.Gap(16)).Children(func() {
					ui.DynamicOn(a.AuthMode.Get, func(mode AuthMode) {
						switch mode {
						case AuthCreateAccount:
							a.createAccountForm()
						case AuthTwoFactor:
							a.twoFactorForm()
						default:
							a.signInForm()
						}
					})
				})
			})
		})
	})
}

func (a *App) createAccountForm() {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(a.t("auth.create_title")).Style(
			s.FontSize(26),
			s.FontWeight(s.Bold),
			s.TextColor(colorText),
		)
		ui.Text(a.t("auth.create_subtitle")).Style(
			s.FontSize(13),
			s.LineHeight(1.45),
			s.TextColor(colorMuted),
		)
	})

	a.authErrorBanner()

	labeledTextInput(a.t("auth.name_label"), a.t("auth.name_placeholder"), a.AuthName, false, nil)
	labeledTextInput(a.t("auth.email_label"), a.t("auth.email_placeholder"), a.AuthEmail, false, nil)
	a.passwordField(a.t("auth.password_label"), a.t("auth.password_create_placeholder"), a.AuthPassword, nil)

	// Live 4-segment strength bar & guidance matching design/v1/screens_auth.py.
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
			for i := range 4 {
				idx := i
				ui.Box().Style(
					s.Grow(1),
					s.Height(4),
					s.Radius(2),
					s.Dynamic(func() s.Attr {
						score, _, tone := PasswordStrengthForLocale(a.localePeek(), a.AuthPassword.Get())
						if idx >= score {
							return s.Background(colorRaised)
						}
						fg, _ := toneColors(tone)
						return s.Background(fg)
					}),
				)
			}
		})
		ui.Text(func() string {
			_, msg, _ := PasswordStrengthForLocale(a.localePeek(), a.AuthPassword.Get())
			return msg
		}).Style(s.FontSize(12), s.Dynamic(func() s.Attr {
			_, _, tone := PasswordStrengthForLocale(a.localePeek(), a.AuthPassword.Get())
			fg, _ := toneColors(tone)
			return s.TextColor(fg)
		}))
	})

	a.passwordField(a.t("auth.confirm_label"), a.t("auth.confirm_placeholder"), a.AuthConfirm, a.SubmitAuth)

	// Live password match indicator.
	ui.Show(func() bool { return a.AuthConfirm.Get() != "" }, func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(func() *ui.SVG {
				if a.AuthPassword.Get() == a.AuthConfirm.Get() {
					return iconCheck
				}
				return iconCircleAlert
			}).Style(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
				if a.AuthPassword.Get() == a.AuthConfirm.Get() {
					return s.TextColor(colorOk)
				}
				return s.TextColor(colorDanger)
			}))
			ui.Text(func() string {
				if a.AuthPassword.Get() == a.AuthConfirm.Get() {
					return a.t("auth.passwords_match")
				}
				return a.t("auth.passwords_mismatch")
			}).Style(s.FontSize(12), s.Dynamic(func() s.Attr {
				if a.AuthPassword.Get() == a.AuthConfirm.Get() {
					return s.TextColor(colorOk)
				}
				return s.TextColor(colorDanger)
			}))
		})
	})

	ActionButton(a.t("auth.create_submit"), nil, "primary", a.SubmitAuth).
		Style(s.Width(s.Fill), s.Padding(11, 16)).
		Disabled(a.AuthBusy)

	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
		ui.Text(a.t("auth.have_account")).Style(s.FontSize(12), s.TextColor(colorDim))
		ui.Button(a.t("auth.sign_in_instead")).
			Style(styleQuietBtn, s.TextColor(colorAccent), s.FontSize(12)).
			OnClick(func() {
				a.AuthError.Set("")
				a.AuthMode.Set(AuthSignIn)
			})
	})
}

func (a *App) signInForm() {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(a.t("auth.sign_in_title")).Style(
			s.FontSize(26),
			s.FontWeight(s.Bold),
			s.TextColor(colorText),
		)
		ui.Text(a.t("auth.sign_in_subtitle")).Style(
			s.FontSize(13),
			s.TextColor(colorMuted),
		)
	})

	a.authErrorBanner()

	labeledTextInput(a.t("auth.email_label"), a.t("auth.email_placeholder"), a.AuthEmail, false, nil)
	a.passwordField(a.t("auth.password_label"), a.t("auth.password_signin_placeholder"), a.AuthPassword, a.SubmitAuth)

	ui.Checkbox(a.AuthRemember, a.t("auth.remember_me")).Style(s.FontSize(13))

	ActionButton(a.t("auth.sign_in_submit"), nil, "primary", a.SubmitAuth).
		Style(s.Width(s.Fill), s.Padding(11, 16)).
		Disabled(a.AuthBusy)

	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
		ui.Text(a.t("auth.need_account")).Style(s.FontSize(12), s.TextColor(colorDim))
		ui.Button(a.t("auth.create_submit")).
			Style(styleQuietBtn, s.TextColor(colorAccent), s.FontSize(12)).
			OnClick(func() {
				a.AuthError.Set("")
				a.AuthMode.Set(AuthCreateAccount)
			})
	})
}

func (a *App) twoFactorForm() {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(a.t("twofa.signin_title")).Style(
			s.FontSize(26),
			s.FontWeight(s.Bold),
			s.TextColor(colorText),
		)
		ui.Text(func() string {
			if a.AuthUseRecovery.Get() {
				return a.t("twofa.signin_recovery_subtitle")
			}
			return a.t("twofa.signin_code_subtitle")
		}).Style(
			s.FontSize(13),
			s.LineHeight(1.45),
			s.TextColor(colorMuted),
		)
	})

	a.authErrorBanner()

	ui.DynamicOn(a.AuthUseRecovery.Get, func(recovery bool) {
		if recovery {
			labeledTextInput(
				a.t("twofa.recovery_label"),
				a.t("twofa.recovery_placeholder"),
				a.AuthCode,
				true,
				a.SubmitTwoFactor,
			)
		} else {
			labeledTextInput(
				a.t("twofa.code_label"),
				a.t("twofa.code_placeholder"),
				a.AuthCode,
				true,
				a.SubmitTwoFactor,
			)
		}
	})

	ActionButton(a.t("twofa.verify_submit"), nil, "primary", a.SubmitTwoFactor).
		Style(s.Width(s.Fill), s.Padding(11, 16)).
		Disabled(a.AuthBusy)

	ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
		ui.Button("").Label(a.t("twofa.switch_method")).
			Style(styleQuietBtn, s.TextColor(colorAccent), s.FontSize(12)).
			OnClick(func() {
				a.AuthCode.Set("")
				a.AuthError.Set("")
				a.AuthUseRecovery.Set(!a.AuthUseRecovery.Peek())
			}).
			Children(func() {
				ui.Text(func() string {
					if a.AuthUseRecovery.Get() {
						return a.t("twofa.use_app_code")
					}
					return a.t("twofa.use_recovery_code")
				}).Style(s.FontSize(12), s.TextColor(colorAccent))
			})

		ui.Button(a.t("twofa.back_to_signin")).
			Style(styleQuietBtn, s.TextColor(colorMuted), s.FontSize(12)).
			OnClick(a.CancelTwoFactorSignIn)
	})
}

func (a *App) authErrorBanner() {
	ui.Show(func() bool { return a.AuthError.Get() != "" }, func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Gap(8),
			s.Align(s.Center),
			s.Padding(10, 12),
			s.Radius(8),
			s.Background(colorDangerSoft),
			s.BorderWidth(1),
			s.BorderColor(colorDanger),
		).Role(ui.RoleAlert).Children(func() {
			ui.Icon(iconCircleAlert).Style(s.Width(16), s.Height(16), s.TextColor(colorDanger), s.NoShrink(true))
			ui.Text(a.AuthError).Style(s.FontSize(13), s.TextColor(colorDanger), s.Grow(1))
		})
	})
}

func labeledTextInput(label, placeholder string, sig *ui.Signal[string], mono bool, onSubmit func()) {
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
		inp := ui.TextInput(sig).Placeholder(placeholder)
		if onSubmit != nil {
			inp.OnSubmit(onSubmit)
		}
		el := inp.Label(label).Style(
			s.Width(s.Fill),
			s.Padding(9, 12),
			s.Radius(7),
			s.Background(colorSurface),
			s.BorderWidth(1),
			s.BorderColor(colorField),
			s.TextColor(colorText),
		)
		if mono {
			el.Style(styleMono)
		}
	})
}

func (a *App) passwordField(label, placeholder string, sig *ui.Signal[string], onSubmit func()) {
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
			ui.Button("").Label(a.t("auth.toggle_password_visibility")).Style(
				s.Padding(2, 6),
				s.Radius(5),
				s.Background(s.Transparent),
				s.BorderWidth(0),
				s.TextColor(colorDim),
				s.Hover(s.TextColor(colorText)),
			).OnClick(func() {
				a.AuthShowPassword.Set(!a.AuthShowPassword.Peek())
			}).Children(func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Icon(func() *ui.SVG {
						if a.AuthShowPassword.Get() {
							return iconEyeOff
						}
						return iconEye
					}).Style(s.Width(13), s.Height(13))
					ui.Text(func() string {
						if a.AuthShowPassword.Get() {
							return a.t("auth.hide")
						}
						return a.t("auth.show")
					}).Style(s.FontSize(12))
				})
			})
		})

		inp := ui.TextInput(sig).
			Placeholder(placeholder).
			Password(func() bool { return !a.AuthShowPassword.Get() })
		if onSubmit != nil {
			inp.OnSubmit(onSubmit)
		}
		inp.Label(label).Style(
			s.Width(s.Fill),
			s.Padding(9, 12),
			s.Radius(7),
			s.Background(colorSurface),
			s.BorderWidth(1),
			s.BorderColor(colorField),
			s.TextColor(colorText),
		)
	})
}
