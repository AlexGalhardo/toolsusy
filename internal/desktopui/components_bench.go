package desktopui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// benchDropZoneSpec configures the shared empty-state drop zone rendered by
// file-taking workbenches.
type benchDropZoneSpec struct {
	hover           *ui.Signal[bool]
	icon            *ui.SVG
	title           string
	subtitle        string
	extraHint       string
	chooseLabel     string
	onChoose        func()
	pathDraft       *ui.Signal[string]
	pathPlaceholder string
	pathLabel       string
	addPathLabel    string
	onAddPath       func()
}

// benchRunBarSpec configures the shared bottom run bar rendered across all
// file and URL workbenches. Start and retry actions are always disabled when
// engineReady is false.
type benchRunBarSpec struct {
	status        *ui.Signal[BatchStatus]
	activeCores   func() int
	coreTitle     func() string
	coreSubtitle  func() string
	progress      *ui.Signal[float64]
	progressLabel string
	progressWidth float32
	engineReady   bool
	startDisabled func() bool

	emptyLabel string
	emptyIcon  *ui.SVG

	startText  func() string
	startLabel string
	startIcon  *ui.SVG
	onStart    func()
	urlMode    bool

	cancelLabel string
	onCancel    func()

	againLabel      string
	onAgain         func()
	openFolderLabel string

	errorSecondaryLabel string
	errorSecondaryIcon  *ui.SVG
	onErrorSecondary    func()
	retryLabel          string
	onRetry             func()
}

// benchFavouriteButton renders the header favourite toggle for toolID while
// preserving the screen's exact accessibility label.
func (a *App) benchFavouriteButton(toolID, label string) {
	if label == "" {
		label = a.t("common.toggle_favourite")
	}

	ui.Button("").Label(label).Style(styleSecondaryBtn).OnClick(func() {
		a.ToggleFavorite(toolID)
	}).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(func() *ui.SVG {
				if a.IsFavorite(toolID) {
					return iconStarFilled
				}

				return iconStar
			}).Style(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
				if a.IsFavorite(toolID) {
					return s.TextColor(colorAccent)
				}

				return s.TextColor(colorMuted)
			}))
			ui.Text(func() string {
				if a.IsFavorite(toolID) {
					return a.t("common.favourited")
				}

				return a.t("common.favourite")
			}).Style(s.FontSize(13), s.FontWeight(s.Semibold))
		})
	})
}

// benchErrorBanner renders a dismissible inline alert banner when errSig is
// non-empty.
func (a *App) benchErrorBanner(errSig *ui.Signal[string], dismissLabel string) {
	if dismissLabel == "" {
		dismissLabel = a.t("common.dismiss_error")
	}

	ui.Show(func() bool { return errSig.Get() != "" }, func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(10, 14),
			s.Gap(8),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Background(colorDangerSoft),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(colorDanger),
			s.NoShrink(true),
		).Role(ui.RoleAlert).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Icon(iconCircleAlert).
					Style(s.Width(15), s.Height(15), s.TextColor(colorDanger), s.NoShrink(true))
				ui.Text(errSig).Style(s.FontSize(12), s.TextColor(colorDanger))
			})
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				a.reportIssueButton("error", a.currentArea(), errSig.Peek)
				ui.Button("").
					Label(dismissLabel).
					Style(styleIconBtn, s.Padding(3)).
					OnClick(func() { errSig.Set("") }).
					Children(func() {
						ui.Icon(iconX).Style(s.Width(14), s.Height(14), s.TextColor(colorDanger))
					})
			})
		})
	})
}

// benchDropZone renders the dashed empty-state drop zone with native file
// picker button, accessible path input fallback, and local-processing note.
func (a *App) benchDropZone(spec benchDropZoneSpec) {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(16)).Children(func() {
		ui.Column().Style(
			s.Grow(1),
			s.Width(s.Fill),
			s.Radius(10),
			s.Background(colorBg),
			s.BorderWidth(1),
			s.BorderStyle(s.Dashed),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Gap(12),
			s.Padding(24),
			s.Dynamic(func() s.Attr {
				if spec.hover.Get() {
					return s.Of(s.BorderColor(colorAccent), s.Background(colorAccentSoft))
				}

				return s.BorderColor(colorField)
			}),
		).Children(func() {
			ui.Box().Style(
				s.Width(58),
				s.Height(58),
				s.Radius(14),
				s.Background(colorAccentSoft),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Icon(spec.icon).Style(s.Width(28), s.Height(28), s.TextColor(colorAccent))
			})

			ui.Text(spec.title).Style(s.FontSize(19), s.FontWeight(s.Bold), s.TextColor(colorText))
			ui.Text(spec.subtitle).Style(s.FontSize(13), s.TextColor(colorMuted), s.TextAlign(s.Center))

			if spec.extraHint != "" {
				ui.Text(spec.extraHint).Style(s.FontSize(13), s.TextColor(colorMuted), s.TextAlign(s.Center))
			}

			ActionButton(spec.chooseLabel, iconFolderOpen, "secondary", spec.onChoose)

			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(440), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(spec.pathDraft).
					Placeholder(spec.pathPlaceholder).
					OnSubmit(spec.onAddPath).
					Label(spec.pathLabel).
					Style(
						s.Grow(1),
						s.Padding(7, 10),
						s.Radius(7),
						s.Background(colorSurface),
						s.BorderWidth(1),
						s.BorderColor(colorLine),
						s.TextColor(colorText),
						s.FontSize(12),
					)
				ActionButton(spec.addPathLabel, iconPlus, "secondary", spec.onAddPath)
			})

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(6, 0, 0, 0)).Children(func() {
				ui.Icon(iconLock).Style(s.Width(13), s.Height(13), s.TextColor(colorDim))
				ui.Text(a.t("common.files_stay_local")).Style(s.FontSize(12), s.TextColor(colorDim))
			})
		})
	})
}

// benchRunBar renders the shared bottom workbench run bar with CPU core meter,
// progress indicator, and status-driven actions. Start and retry buttons are
// consistently disabled when the required engine is unavailable.
func (a *App) benchRunBar(spec benchRunBarSpec) {
	progressWidth := spec.progressWidth
	if progressWidth <= 0 {
		progressWidth = 160
	}

	openFolderLabel := spec.openFolderLabel
	if openFolderLabel == "" {
		openFolderLabel = a.t("common.open_folder")
	}

	cannotStart := func() bool {
		if !spec.engineReady {
			return true
		}

		return spec.startDisabled != nil && spec.startDisabled()
	}

	ui.Row().Style(
		stylePanel,
		s.Width(s.Fill),
		s.Padding(12, 16),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(16),
		s.NoShrink(true),
	).Children(func() {
		ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
			a.coreMeter(spec.activeCores, a.TotalCores)
			ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
				ui.Text(spec.coreTitle).
					Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colorText), s.SingleLine(true))
				ui.Text(spec.coreSubtitle).Style(s.FontSize(12), s.TextColor(colorMuted), s.SingleLine(true))
			})
		})

		ui.Show(func() bool { return spec.status.Get() == BatchRunning }, func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.ProgressBar(spec.progress).
					Label(spec.progressLabel).
					Style(s.Width(progressWidth), s.Height(6), s.Radius(3))
				ui.Text(func() string {
					return fmt.Sprintf("%.0f%%", spec.progress.Get()*100)
				}).Style(styleMono, s.FontSize(12), s.TextColor(colorText), s.NoWrap(true))
			})
		})

		ui.DynamicOn(spec.status.Get, func(status BatchStatus) {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				switch status {
				case BatchEmpty:
					ActionButton(a.t("common.save_to"), iconFolder, "secondary", a.PickOutputDirAsync)
					if spec.urlMode || spec.startText == nil {
						ActionButton(spec.startLabel, spec.startIcon, "primary", spec.onStart).Disabled(cannotStart)
					} else {
						ActionButton(spec.emptyLabel, spec.emptyIcon, "primary", nil).Disabled(true)
					}

				case BatchFiles:
					ActionButton(a.t("common.save_to"), iconFolder, "secondary", a.PickOutputDirAsync)
					if spec.startText != nil {
						ReactiveActionButton(spec.startText, spec.startLabel, spec.startIcon, "primary", spec.onStart).
							Disabled(cannotStart)
					} else {
						ActionButton(spec.startLabel, spec.startIcon, "primary", spec.onStart).Disabled(cannotStart)
					}

				case BatchRunning:
					ActionButton(spec.cancelLabel, iconX, "danger", spec.onCancel)

				case BatchFinished:
					if spec.urlMode {
						ActionButton(spec.startLabel, iconRefresh, "secondary", spec.onStart).Disabled(cannotStart)
					} else {
						ActionButton(spec.againLabel, iconPlus, "secondary", spec.onAgain)
					}
					ActionButton(openFolderLabel, iconFolderOpen, "primary", a.OpenOutputFolder)

				case BatchError:
					if spec.errorSecondaryLabel != "" {
						ActionButton(
							spec.errorSecondaryLabel,
							spec.errorSecondaryIcon,
							"secondary",
							spec.onErrorSecondary,
						)
					}
					ActionButton(spec.retryLabel, iconRefresh, "primary", spec.onRetry).Disabled(cannotStart)
				}
			})
		})
	})
}
