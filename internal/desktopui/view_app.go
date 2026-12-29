package desktopui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// View is the root MyGo UI view passed to mygo.WindowOptions.Content (and to
// ui.NewTester in tests). It runs once per window and reacts strictly through
// signals.
func (a *App) View() {
	_, _ = RegisterFonts()

	c := ui.Current()
	a.bindUIContext(c)

	if a.CheckUpdatesAtStart.Peek() && !a.backend.disableUpdateCheck &&
		a.updateCheckedOnce.CompareAndSwap(false, true) {
		a.CheckForUpdates()
	}

	ui.OnCleanup(func() {
		a.CancelBatch()
		a.CancelPDFMerge()
		a.CancelVideoCompress()
		a.cancelTools()
		if a.dev != nil {
			a.dev.cancel()
		}
		a.speechModels.cancelActive()
		a.whisperInstall.cancelActive()
		a.updates.cancelActive()
		a.errReport.cancelActive()
		a.apiClientState.cancelActive()
		a.bindUIContext(nil)
	})

	// Keep MyGo's active window theme and interface zoom synced with user prefs.
	c.SetThemes(LightTheme(), DarkTheme())
	ui.Effect(func() {
		switch a.ThemeMode.Get() {
		case ThemeSystem:
			c.SetTheme(nil)
		case ThemeLight:
			c.SetTheme(LightTheme())
		default:
			c.SetTheme(DarkTheme())
		}
	})
	ui.Effect(func() {
		c.SetZoom(float32(NormalizeZoomPct(a.ZoomPct.Get())) / 100.0)
	})

	// Global F11 shortcut toggles fullscreen across both auth and workspace screens.
	ui.Shortcut(0, ui.KeyF11, a.ToggleFullScreen)

	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(colorBg),
	).Children(func() {
		ui.DynamicOn(a.Locale, func(_ Locale) {
			ui.Show(a.SignedIn, a.shellView, a.authView)
		})
	})
}
