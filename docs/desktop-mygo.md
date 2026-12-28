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

## Architecture (`internal/desktopui` + `cmd/desktop`)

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
- `internal/desktopui/convert.go`: Image conversion wired to `internal/detect`
  (magic-byte detection), `app/tools.ImageConvertOptions.Normalise`, and
  `internal/image.Edit` (libvips) when installed, with an honest streaming
  pure-Go and `ffmpeg` (`libwebp`) fallback when `libvips` is absent on the
  local machine. Concurrency is bounded by `internal/cpu.Limit()`.
- `internal/desktopui/view_*.go`: Auth (First-Run Create Account & Sign In),
  Workbench Shell & Sidebar, Home Tool Index, and complete 5-state Image Convert
  workbench.

## Limitations & workarounds observed in `v1.0.0-beta.17`

1. **Main-thread signal affinity**: MyGo signals must only be read/written on
   the UI thread. Background goroutines (file dialogs, image batch workers)
   capture `*ui.Context` via `ui.Current()` and marshal state updates via
   `c.Post(...)`.
2. **Untracked reads in view bodies**: Reading `.Get()` directly inside a view
   body or `ui.DynamicOn` body (outside a binding/effect) is flagged by
   `tt.Untracked()`. All reactive reads live inside closures/bindings and
   one-time reads use `.Peek()`.
3. **Local libvips availability on stock Windows**: End-user Windows machines
   may not have `vips`/`vipsheader` installed in `PATH`. `LocalImageConverter`
   probes for `vips`/`vipsheader` at boot and uses `internal/image.Edit` when
   present; otherwise it honestly reports its writable formats using Go's image
   codecs (`PNG`, `JPEG`, `TIFF`, `GIF`) plus `ffmpeg -c:v libwebp` when
   `ffmpeg` is installed.
4. **Update pinning**: Per `STATUS.md`, `v1.0.0-beta.17` is the sole permitted
   pre-release dependency and will be upgraded once MyGo `v1.0.0` ships.
