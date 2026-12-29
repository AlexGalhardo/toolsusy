# Native Desktop UI with MyGo (`v1.0.0-beta.17`)

Engineering verification notes for Toolsusy's native Go desktop UI built on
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
    and Toolsusy's Cobalt + Route logo mark cleanly in `currentColor`.
  - **Headless UI testing**: `ui.NewTester` mounts views without a window,
    supports `Click`, `Type`, `DropFiles`, `Texts`, `HasText`, `Untracked()`,
    `OwnedWrites()`, and `DisposedMemos()`.

## Architecture (`internal/desktopui` + `cmd/desktop`)

- `cmd/desktop`: the shipped native Go/MyGo desktop entrypoint (replaces the old
  Wails WebView wrapper). Cross-compiles with `CGO_ENABLED=0 -tags
  mygo_nowebview,mygo_noinspector` for Windows, macOS and Linux.
- `internal/desktopui/fonts/`: embedded OFL fonts — Inter v4.1 (Regular,
  SemiBold, Bold) and Liberation Mono 2.1.5 (Regular, Bold) — registered on
  startup via `ui.RegisterFont`.
- `internal/desktopui/theme.go`: Cobalt + Route design tokens (Dark `#86abff`,
  Light `#2450c4`), `*ui.Theme` builders, adaptive `s.LightDark(...)` tokens,
  and WCAG 2.2 AA contrast ratio helper.
- `internal/desktopui/icons.go`: Route logo mark and Lucide SVG set.
- `internal/desktopui/components.go`: Reusable design components (`BrandMark`,
  `RouteBadge`, `CoreMeter`, `StateTag`, `OfflineBadge`, `ActionButton`).
- `internal/desktopui/store.go` & `session.go`: Local SQLite bootstrap
  (`bootstrap.LocalServeOptions`, `app/accounts`, `auth.RememberStore`, no HTTP
  listener) and per-machine desktop preferences (`desktop-prefs.json`).
- `internal/desktopui/two_factor.go` & `view_two_factor.go`: Native 2FA sign-in
  second step and inline Settings enrolment (native SVG QR code via `totp.QR`,
  manual secret copy, 8 one-time recovery codes, regenerate and disable).
- `internal/desktopui/updater.go`: GitHub Releases latest-version checker and
  external release opener (`mygo.Shell.OpenExternal`).
- `internal/desktopui/assistants.go`: `toolsusy` CLI detection, one-click API
  key minting (grants all tool abilities, revocable from Settings/Account), and
  tabbed MCP snippets (Claude Desktop, Claude Code, Cursor, Gemini CLI)
  targeting a running Toolsusy HTTP server (`TOOLSUSY_URL`, default
  `http://localhost:3000`).
- `internal/desktopui/transcribe_models.go`: Live `whisper.cpp` speech model
  downloader with SHA-256 verification, throttled progress and cancellation.
- `internal/desktopui/catalog.go`: Real tool index from `app/catalog` (56 tools,
  including `image-vectorize` via `vtracer 1.1.0` and `transcribe` via
  `whisper.cpp`), category chips, live search, online/offline indicator, and
  format route badges.
- `internal/desktopui/pipeline.go`: Every file conversion goes through the web app's
  pipeline: intake with magic-byte detection, option validation, queue, worker,
  sandboxed engines and history rows. Concurrency is bounded by
  `internal/cpu.Limit()`.
- `internal/desktopui/view_*.go`: Auth (First-Run Create Account, Sign In &
  2FA), Workbench Shell & Sidebar (with pinned footer links), Home Tool Index,
  the screens designed for Image Convert, PDF Merge, Video Compress and data,
  and the generic tool screen.

## Tool screens

Every tool of `app/catalog` has a screen; `TestEveryCatalogToolOpensAScreen`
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

Two rules of the generic screen are security rules:

- A result is opened in its default application only when its extension cannot
  run code, and never when it came out of an archive.
- The passwords of Protect, Unlock and Sign PDF are blanked from the
  `conversions` row when the run ends, and at start for a run a crash cut short.

Titles and summaries come from the catalogue, and validation and engine errors
from the tools, so both stay in English in every language.

## Developer, Brazil and LLM tools

The catalogue's browser tools (`Client: true`) are native screens. JSON
formatting and data conversion are the data tool; the other 15 are
`view_dev*.go`, over `internal/devtools`.

- `internal/devtools` is the logic of `resources/js/lib/dev` in Go, without UI,
  with the TypeScript test cases ported. Text inputs stop at 2 MB; hashing
  streams a file of any size. Passwords and identifiers come from `crypto/rand`.
  A JWT is decoded and never verified. What a tool finds or refuses is a
  `Message` with a key, translated as `devmsg.<key>`;
  `TestEveryDeveloperMessageIsTranslated` keeps the two in step.
- Work on text runs off the UI thread (`devTask`): one computation at a time per
  screen, and a change cancels it and runs the newest input.
- `internal/devtools/lookup` asks ViaCEP and BrasilAPI. The web proxy
  (`app/controllers/lookup.go`) uses the same client. The desktop app sends a
  number only when the person presses "Look up".
- What was typed or looked up is dropped at sign-out and records no history.
- A result is drawn up to 16 KB; Copy and Save take all of it.

Differences from the web pages:

- A `$ref` resolves against the schema's root, also inside `anyOf`, `oneOf` and
  `not`, where the web validator overflows the stack or fails to resolve it.
- A schema `pattern` that RE2 cannot compile (lookarounds, backreferences)
  counts as a failure that says it was not checked.
- A file of any size can be hashed; the web page stops at 256 MB.
- Base64 also encodes a file of up to 2 MB.
- Half a surrogate pair in JSON is refused, and keys that look like numbers
  keep the document's order.

## Home drop

Home takes any file and lists the tools that read it (`home_drop.go`): by magic
bytes for the pipeline tools, and by content for the text tools. CSV and YAML
have no signature, so their extension tells them from other text. A tool whose
engine is missing is matched by the formats of its catalogue entry.

## Reading YAML

The data tool reads one YAML document with `go.yaml.in/yaml/v3`
(`data_yaml.go`). Aliases are written out, bounded in size and depth. Merge
keys, tags, several documents, repeated keys, `.inf`, `.nan`, leading zeros and
digit separators are refused rather than converted into something else.

## QA robot

`go run ./rpa` drives the real window through sign-up, theme, settings, sign-in,
an image tool, PDF merge and rotate, the data tool, the hash, diff, password,
CPF and LLM cost screens and the history. See `rpa/README.md`. It needs `qpdf`
for the PDF runs; without it the scenario only checks that the screen says so.
The lookups and the Home drop are left to the UI tests.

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
5. **Update pinning**: `v1.0.0-beta.17` is the sole permitted pre-release
   dependency and will be upgraded once MyGo `v1.0.0` ships.
