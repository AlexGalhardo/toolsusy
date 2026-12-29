# Native Desktop UI with MyGo (`v1.0.0-beta.17`)

Engineering verification notes for Transylo's native Go desktop UI built on
`github.com/egoist/mygo v1.0.0-beta.17` (`ui` and `style` packages, no webview).

## Verified capabilities on Windows (and cross-compilation)

- **Pure Go / `CGO_ENABLED=0`**: MyGo builds cleanly with `CGO_ENABLED=0` on
  Windows (Direct3D 11 GPU renderer + Win32 `syscall`), Linux (GTK 4 / Vulkan /
  OpenGL via `purego`), and macOS (AppKit / Metal via `purego`). No C compiler
  or Wails `-tags purego` build-tag split is required.
- **No WebView required**: Windows created with `mygo.WindowOptions{Content: ui.View(...)}`
  never load WebView2, WebKitGTK, or WKWebView. Release builds can optionally
  pass `-tags mygo_nowebview` (and `-tags mygo_noinspector`) to strip the web
  engine loader (~500 KB smaller on Windows) and dev inspector.
- **Items previously marked "Not verified" in `design/README.md` that work natively**:
  - **Custom fonts**: `ui.RegisterFont(ttfBytes, "Inter")` registers embedded
    TTF/OTF fonts; `s.Font("Inter, Segoe UI, sans-serif")` and
    `s.Font("Liberation Mono, Consolas, monospace")` fall back gracefully.
  - **Dashed borders**: `s.BorderStyle(s.Dashed)` is built in (used for the
    Home and Image Convert file drop zones).
  - **Native file drop onto a zone**: `Element.OnFileDrop(func([]string))` and
    `Element.OnFileDragOver(func(bool))` work natively on windows and in
    headless `ui.Tester` (`tt.DropFiles`).
  - **Fullscreen control**: `win.SetFullScreen`, `win.ToggleFullScreen`, and
    `win.IsFullScreen` are supported natively.
  - **Native file/folder dialogs & reveal**: `mygo.Dialog.Open` (multi-file and
    `Directory: true`) and `mygo.Shell.OpenPath` work from any goroutine.
  - **SVG icons**: `ui.MustParseSVG` + `ui.Icon` render Lucide 1.75-stroke SVGs
    and Transylo's Cobalt + Route logo mark cleanly in `currentColor`.
  - **Headless UI testing**: `ui.NewTester` mounts views without a window,
    supports `Click`, `Type`, `DropFiles`, `Texts`, `HasText`, `Untracked()`,
    `OwnedWrites()`, and `DisposedMemos()`.

## Architecture (`internal/desktopui` + `cmd/transylo-desktop`)

- `cmd/transylo-desktop`: the window, the native dialogs and the folder opening.
- `internal/desktopui/theme.go`: Cobalt + Route design tokens (Dark `#86abff`,
  Light `#2450c4`), `*ui.Theme` builders, adaptive `s.LightDark(...)` tokens,
  and WCAG 2.2 AA contrast ratio helper.
- `internal/desktopui/icons.go`: Route logo mark and Lucide SVG set.
- `internal/desktopui/components.go`: Reusable design components (`BrandMark`,
  `RouteBadge`, `CoreMeter`, `StateTag`, `OfflineBadge`, `ActionButton`).
- `internal/desktopui/store.go`: Local SQLite bootstrap (`bootstrap.LocalServeOptions`
  and `app/accounts`, no HTTP listener) and per-machine desktop preferences
  (`desktop-prefs.json`).
- `internal/desktopui/catalog.go`: Real tool index from `app/catalog`, category
  chips, live search, online/offline indicator, and format route badges.
- `internal/desktopui/pipeline.go`: Every file conversion goes through the web app's
  pipeline: intake with magic-byte detection, option validation, queue, worker,
  sandboxed engines and history rows. Concurrency is bounded by
  `internal/cpu.Limit()`.
- `internal/desktopui/view_*.go`: Auth (First-Run Create Account & Sign In),
  Workbench Shell & Sidebar, Home Tool Index, the screens designed for Image
  Convert, PDF Merge, Video Compress and data, and the generic tool screen.

## Tool screens

Every pipeline tool of `app/catalog` has a screen; `TestEveryCatalogToolOpensAScreen`
fails when one does not.

- `tool_spec.go` names, per tool, the engines it runs, how many files it takes,
  and the values of the options that are one of a set.
- `tool_options.go` builds the form from the tool's own option type in
  `app/tools`: the `json` tag names the field, the Go type picks the control and
  the `validate` tag gives its bounds, which the screen enforces because the
  pipeline does not. A new option needs only its `opt.<field>` label (and
  `.hint`), in the three languages.
- `tool_bench.go` holds one screen's files, options, progress, results and
  cancel. It outlives the screen, so a run goes on elsewhere and is listed in
  the history.
- `view_tool.go` draws it: drop zone or link, options, run bar, results.

A tool whose engine is missing still opens, names the program to install and
keeps Start disabled.

Browser tools (`Client: true`) open a screen that says they are not in the
desktop app yet, and carry a "Web only" tag on Home. Only JSON formatting and
data conversion have native screens.

Two rules of the generic screen are security rules:

- A result is opened in its default application only when its extension cannot
  run code, and never when it came out of an archive.
- The passwords of Protect, Unlock and Sign PDF are blanked from the
  `conversions` row when the run ends, and at start for a run a crash cut short.

Titles and summaries come from the catalogue, and validation and engine errors
from the tools, so both stay in English in every language.

## QA robot

`go run ./rpa` drives the real window through sign-up, theme, settings, sign-in,
an image tool, PDF merge and rotate, the data tool, a browser-only tool and the
history. See `rpa/README.md`. It needs `qpdf` for the PDF runs; without it the
scenario only checks that the screen says so.

## Limitations & workarounds observed in `v1.0.0-beta.17`

1. **Main-thread signal affinity**: MyGo signals must only be read/written on
   the UI thread. Background goroutines (file dialogs, image batch workers)
   capture `*ui.Context` via `ui.Current()` and marshal state updates via
   `c.Post(...)`.
2. **Untracked reads in view bodies**: Reading `.Get()` directly inside a view
   body or `ui.DynamicOn` body (outside a binding/effect) is flagged by
   `tt.Untracked()`. All reactive reads live inside closures/bindings and
   one-time reads use `.Peek()`.
3. **External engines on stock Windows**: nothing is bundled. Each tool looks
   for its programs in `PATH` (or the `*_PATH` variables) at boot, and its
   screen says which one is missing. Installing one takes effect on restart.
4. **Accessibility names**: a control without a label is invisible to the QA
   robot and to a screen reader, so every button and field is given one.
5. **Update pinning**: Per `STATUS.md`, `v1.0.0-beta.17` is the sole permitted
   pre-release dependency and will be upgraded once MyGo `v1.0.0` ships.
