package desktopui

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	settingsLanguages = []string{"Português (BR)", "English", "Español"}
	settingsThemes    = []ThemeMode{ThemeLight, ThemeDark, ThemeSystem}
)

func (a *App) settingsView() {
	a.pageHeader(
		"Settings",
		"Settings",
		"Saved as you change them, in your local Transylo profile.",
		nil,
	)

	themeIdx := ui.NewSignal(themeModeIndex(a.ThemeMode.Peek()))
	ui.Watch(themeIdx.Get, func(idx, _ int) {
		if idx >= 0 && idx < len(settingsThemes) {
			a.SetThemeMode(settingsThemes[idx])
		}
	})

	langIdx := ui.NewSignal(languageIndex(a.Language.Peek()))
	ui.Watch(langIdx.Get, func(idx, _ int) {
		if idx >= 0 && idx < len(settingsLanguages) {
			a.SetLanguage(settingsLanguages[idx])
		}
	})

	ui.Watch(a.CoreBudgetSig.Get, func(val, _ float64) {
		n := int(math.Round(val))
		if n >= 1 && n <= a.TotalCores && n != a.MaxCores {
			a.MaxCores = n
			_ = a.backend.SetCoreBudget(n)
		}
	})

	ui.Watch(a.CheckUpdatesAtStart.Get, func(on, _ bool) {
		_ = a.backend.SetCheckUpdatesAtStart(on)
	})

	dbName, dbSize := a.backend.DatabaseStats()

	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Start), s.Wrap(true)).Children(func() {
			// Column 1: Appearance, Language, CPU Cores
			ui.Column().Style(s.Grow(1), s.MinWidth(320), s.Gap(16)).Children(func() {
				settingsCard(iconSun, "Theme", func() {
					ui.Segmented(themeIdx, "Light", "Dark", "System").FillEqually().Label("Theme mode")
					ui.Text("System follows your operating system appearance automatically. Also at the bottom of the sidebar.").Style(
						s.FontSize(12),
						s.TextColor(colorDim),
						s.LineHeight(1.4),
					)
				})

				settingsCard(iconLanguages, "Language", func() {
					ui.Segmented(langIdx, "Português (BR)", "English", "Español").FillEqually().Label("Interface language")
					ui.Text("Preference saved locally; full multi-language translations are scheduled after Slice 2.").Style(
						s.FontSize(12),
						s.TextColor(colorDim),
						s.LineHeight(1.4),
					)
				})

				settingsCard(iconCPU, "CPU cores for parallel work", func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(func() string {
							n := int(math.Round(a.CoreBudgetSig.Get()))
							return fmt.Sprintf("%d of %d cores", n, a.TotalCores)
						}).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(colorText))

						ui.Text(func() string {
							n := int(math.Round(a.CoreBudgetSig.Get()))
							left := max(a.TotalCores-n, 0)
							return fmt.Sprintf("%d left for the rest of the computer", left)
						}).Style(s.FontSize(12), s.TextColor(colorMuted))
					})

					if a.TotalCores > 1 {
						ui.StepSlider(a.CoreBudgetSig, 1, float64(a.TotalCores), 1).
							Label("CPU core budget").
							Style(s.Width(s.Fill))
					}

					CoreMeter(func() int { return int(math.Round(a.CoreBudgetSig.Get())) }, a.TotalCores)
				})
			})

			// Column 2: Folders, Updates, Account
			ui.Column().Style(s.Grow(1), s.MinWidth(320), s.Gap(16)).Children(func() {
				settingsCard(iconFolder, "Folders & database", func() {
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Text("Default output folder").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(8, 10),
							s.Radius(7),
							s.Background(colorBg),
							s.BorderWidth(1),
							s.BorderColor(colorLine),
							s.Justify(s.SpaceBetween),
							s.Align(s.Center),
							s.Gap(8),
						).Children(func() {
							ui.Text(a.OutputDir).Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.SingleLine(true), s.Grow(1))
							ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
								ActionButton("Change", iconFolder, "secondary", a.PickOutputDirAsync)
								ActionButton("Open", iconFolderOpen, "quiet", a.OpenOutputFolder)
							})
						})
					})

					ui.Divider().Style(s.Background(colorLine))

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text("Local SQLite database").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorMuted))
							ui.Text(fmt.Sprintf("%s · SQLite · %s", dbName, FormatBytes(dbSize))).Style(styleMono, s.FontSize(12), s.TextColor(colorText))
						})
						StateTag("Local only", ToneOk, iconLock)
					})
				})

				settingsCard(iconRefresh, "Updates", func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text(a.Version()+" installed").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
							ui.Text("Auto-updater installs signed GitHub releases (Slice 3).").Style(s.FontSize(12), s.TextColor(colorDim))
						})
						ActionButton("Changelog", iconSparkles, "secondary", a.OpenChangelog)
					})

					ui.Divider().Style(s.Background(colorLine))

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
							ui.Text("Check for new releases at start").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText))
							ui.Text("Asks GitHub for the latest release. Nothing else is sent.").Style(s.FontSize(12), s.TextColor(colorDim))
						})
						ui.Switch(a.CheckUpdatesAtStart, "").Label("Check for new releases at start")
					})
				})

				settingsCard(iconShieldCheck, "Account", func() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(12)).Children(func() {
						ui.Row().Style(s.Gap(12), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
							ui.Box().Style(
								s.Width(38),
								s.Height(38),
								s.Radius(19),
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
								}).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText))
							})
							ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(2)).Children(func() {
								ui.Text(a.UserName).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
								ui.Text(a.UserEmail).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
							})
						})

						ActionButton("Sign out", iconLogOut, "danger", a.SignOut)
					})
					ui.Text("Two-factor authentication and recovery backup codes arrive in Slice 3.").Style(
						s.FontSize(12),
						s.TextColor(colorDim),
					)
				})
			})
		})
	})
}

func settingsCard(icon *ui.SVG, title string, body func()) {
	ui.Column().Style(stylePanel, s.Width(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(colorAccent))
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colorText))
		})
		body()
	})
}

func themeModeIndex(m ThemeMode) int {
	switch m {
	case ThemeLight:
		return 0
	case ThemeSystem:
		return 2
	default:
		return 1
	}
}

func languageIndex(lang string) int {
	switch lang {
	case "Português (BR)":
		return 0
	case "Español":
		return 2
	default:
		return 1
	}
}
