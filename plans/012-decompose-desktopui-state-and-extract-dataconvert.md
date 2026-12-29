# Plan 012: Decompose `desktopui` god structs, extract `data_convert.go` into `internal/devtools`, and remove dead `RouteComingSoon`

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- internal/desktopui/ internal/devtools/`
> If any in-scope file changed since this plan was written (note: Plans `004`
> and `009` touch `internal/desktopui/` and MUST land first!), re-read the
> current `state.go`, `state_slice2.go`, `store.go`, `data_convert.go`, and
> `data_yaml.go` before starting.

## Status

- **Priority**: P3
- **Effort**: L
- **Risk**: MED
- **Depends on**: plans/004-fix-desktop-security-and-state-bugs.md, plans/009-offload-desktop-ui-probes-and-remove-wails-dead-code.md
- **Category**: tech-debt
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

`internal/desktopui/` has the highest churn in the entire repository (`store.go` 14 commits, `state.go` 13 commits, `view_shell.go` 9 commits, `state_slice2.go` 6 commits), and three structural issues compound every change:
1. `internal/desktopui/data_convert.go` (1,288 lines) and `data_yaml.go` trap pure UI-free JSON/YAML/CSV/XML conversion inside the GUI package (unavailable to CLI/MCP/API, blocking Plan `013`), duplicate order-preserving JSON parsing alongside `internal/devtools/json.go`, and emit hardcoded English warning strings beside localized i18n text.
2. `state.go` (1,446 lines) + `state_slice2.go` (684 lines) pack ~90+ `ui.Signal` fields spanning 8+ unrelated workbenches onto one `App` god struct, and `store.go` (689 lines) mixes SQLite bootstrap, instance lock, prefs JSON, history, 2FA, remember-me sessions, and engine probing. `RouteComingSoon` and `ComingSoon*` signals are dead now that all 56 catalog tools have native screens.
3. `view_image_convert.go` (775L), `view_tool.go` (683L), `view_pdf_merge.go` (566L), and `view_video_compress.go` (492L) duplicate the same favourite toggle, dismissible error banner, dashed drop zone + fallback path input, and run bar 4 times with behavioral drift (e.g. `view_tool.go:646` disables Start when an engine is missing while the other three leave Start enabled).

## Current state

Verified structure:

- `internal/desktopui/data_convert.go` (1,288L) + `data_yaml.go` + `data_convert_test.go` + `data_yaml_test.go`: zero MyGo (`ui`/`style`) imports; pure Go data parsing & conversion. Hardcoded English warnings at `data_convert.go:908,910,918,972,1105-1231` and `data_yaml.go:22-23,118,177`.
- `internal/devtools/json.go` (569L): already implements pure-Go order-preserving JSON parsing + `Message` key localization (`devmsg.<key>`, enforced by `TestEveryDeveloperMessageIsTranslated`).
- `internal/desktopui/state.go:101,929` & `view_shell.go:73`: dead `RouteComingSoon` and `ComingSoonTool`/`ComingSoonTitle`/`ComingSoonDetail` signals. `view_home.go:464` defines `containsString` (only used in `store_test.go:217`).
- Exemplar sub-state structs already present in `internal/desktopui/`: `twoFactorState`, `updateState`, `whisperInstallState`, `speechModelState`, `toolBench`, `devTools` — each with cohesive signals and `reset()`/`cancelActive()` methods.

Conventions & constraints (from `docs/desktop-mygo.md`):

- Keep every existing accessibility label and test-visible text unchanged so `view_test.go` and `rpa/scenarios.go` stay green.
- Keep `tt.Untracked()` zero across all MyGo UI tests.
- All new i18n keys must exist in `i18n_en.go`, `i18n_ptbr.go`, and `i18n_es.go`.
- Zero new Go dependencies, zero `//nolint`.

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Build & vet | `go build ./... && go vet ./...` | exit 0 |
| Desktop + devtools tests | `go test -count=1 ./internal/devtools/... ./internal/desktopui/... ./cmd/desktop/...` | exit 0 |
| Tagged desktop build | `CGO_ENABLED=0 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop` | exit 0 |

## Scope

**In scope** (the only files you should modify/create/move):

- `internal/devtools/dataconvert/` (new subpackage or files in `internal/devtools/` holding moved `data_convert.go`, `data_yaml.go`, and their unit tests)
- `internal/desktopui/data_convert.go`, `data_yaml.go`, `data_convert_test.go`, `data_yaml_test.go` (thin re-exports/adapters or removed after moving to `internal/devtools/dataconvert`)
- `internal/desktopui/state.go`, `state_slice2.go`, `store.go`, plus new cohesive files in `internal/desktopui/` (e.g. `store_prefs.go`, `store_history.go`, `state_image.go`, `state_pdf.go`, `state_video.go`, `components_bench.go`)
- `internal/desktopui/view_shell.go`, `view_home.go`, `view_image_convert.go`, `view_pdf_merge.go`, `view_video_compress.go`, `view_tool.go`, `view_data_tool.go`
- `internal/desktopui/i18n_en.go`, `i18n_ptbr.go`, `i18n_es.go` (for localized data-conversion warning keys)
- `internal/desktopui/*_test.go` (updating internal field references if needed, replacing `containsString` with `slices.Contains`)

**Out of scope** (do NOT touch):

- Changing external user-facing behavior of any conversion pipeline or CLI/MCP commands (CLI/MCP adoption of `internal/devtools/dataconvert` is scoped to Plan `013`).
- `resources/js/`, `site/`, `app/`, `rpa/`.

## Git workflow

- Branch: `advisor/012-decompose-desktopui-state-and-extract-dataconvert`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `refactor(ui): extract pure-Go data conversion into internal/devtools/dataconvert`
  - `refactor(ui): remove dead RouteComingSoon and extract shared workbench UI components`
  - `refactor(ui): split desktopui App god state and Backend store into cohesive modules`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Extract `data_convert.go` & `data_yaml.go` into `internal/devtools/dataconvert` and localize warnings

1. Create `internal/devtools/dataconvert/` and move the pure-Go JSON/YAML/CSV/XML conversion engine (`data_convert.go`, `data_yaml.go`) and all existing tests (`data_convert_test.go`, `data_yaml_test.go`) there with zero MyGo imports.
2. Replace duplicated low-level JSON tokenization/parsing helpers where semantics match `internal/devtools/json.go` (keep byte-exact error line/column and duplicate-key/surrogate-pair semantics proven by all moved tests).
3. Replace hardcoded English warning strings (`data_convert.go:908,910,918,972,1105-1231`, `data_yaml.go:22-23,118,177`) with structured `devtools.Message` keys (matching `internal/devtools`), and add their translations to `internal/desktopui/i18n_{en,ptbr,es}.go`.
4. Keep thin type aliases or adapter calls in `internal/desktopui/` so existing `desktopui` callers stay concise.

**Verify**: `go test -count=1 ./internal/devtools/... ./internal/desktopui/...` → exit 0, including `TestEveryDeveloperMessageIsTranslated` and `TestI18nParity`.

### Step 2: Remove dead `RouteComingSoon` and extract shared workbench UI components

1. Remove `RouteComingSoon`, `ComingSoonTool`, `ComingSoonTitle`, `ComingSoonDetail`, and the `RouteComingSoon` branch in `view_shell.go:73` (verify `TestEveryCatalogToolOpensAScreen` passes). Replace `containsString` in `view_home.go:464` / `store_test.go:217` with `slices.Contains`.
2. Create `internal/desktopui/components_bench.go` extracting the four duplicated workbench primitives already prototyped in `view_tool.go`:
   - `benchFavouriteButton(toolID string)`
   - `benchErrorBanner(errSignal, onDismiss)`
   - `benchDropZone(...)`
   - `benchRunBar(...)` — consistently disabling Start when a required engine is missing across `view_tool.go`, `view_image_convert.go`, `view_pdf_merge.go`, and `view_video_compress.go`!
3. Migrate `view_image_convert.go`, `view_pdf_merge.go`, `view_video_compress.go`, and `view_tool.go` onto these shared components while preserving every exact accessibility label.

**Verify**: `go test -count=1 ./internal/desktopui/...` → exit 0, all view tests and `tt.Untracked()` checks pass.

### Step 3: Split `state.go` / `state_slice2.go` and `store.go` into cohesive per-domain files and sub-structs

1. Group `App`'s workbench signals into focused embedded/owned sub-structs (following the existing `twoFactorState`, `updateState`, `devTools` pattern), each implementing `reset()` and `cancelActive()` where applicable:
   - `state_image.go` (Image Convert workbench state & methods)
   - `state_pdf.go` (PDF Merge workbench state & methods)
   - `state_video.go` (Video Compress workbench state & methods)
   - `state_data.go` (Data tool state & methods)
2. Keep `state.go` focused on core `App` shell, auth, navigation, `endSession()`, `resetAccountState()`, and `sessionPost()` (delegating to each sub-state's `reset()` and `cancelActive()`).
3. Split `store.go` (689L) into focused files within package `desktopui` (`store.go` bootstrap/lifecycle, `store_prefs.go` preferences JSON, `store_history.go` recent runs queries) without changing exported signatures used by `cmd/desktop/main.go`.

**Verify**: `go build ./... && go vet ./... && go test -count=1 ./internal/devtools/... ./internal/desktopui/... ./cmd/desktop/...` → exit 0.

## Test plan

- All existing `data_convert_test.go` and `data_yaml_test.go` cases run and pass inside `internal/devtools/dataconvert`.
- All existing `internal/desktopui/` tests (`view_test.go`, `store_test.go`, `tool_bench_test.go`, `two_factor_test.go`, `features_test.go`, `i18n` parity) pass with zero `tt.Untracked()` issues.
- Add tests confirming `view_image_convert.go`, `view_pdf_merge.go`, and `view_video_compress.go` disable Start when their engine is missing (matching `view_tool.go`).
- Verification: `go test -count=1 ./internal/devtools/... ./internal/desktopui/... ./cmd/desktop/...` → all pass.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `go build ./... && go vet ./...` exits 0
- [ ] `CGO_ENABLED=0 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop` exits 0
- [ ] `go test -count=1 ./internal/devtools/... ./internal/desktopui/... ./cmd/desktop/...` exits 0
- [ ] `Select-String -Path internal/desktopui/ -Pattern 'RouteComingSoon'` returns no matches
- [ ] `Select-String -Path internal/devtools/dataconvert/ -Pattern 'github\.com/egoist/mygo'` returns no matches
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `012` updated

## STOP conditions

Stop and report back (do not improvise) if:

- Extracting `data_convert.go` reveals subtle JSON parser edge-case differences with `internal/devtools/json.go` that break any existing test in `data_convert_test.go` — keep `dataconvert`'s exact tested behavior rather than altering semantics silently.
- Refactoring `state.go` breaks exported fields referenced by `cmd/desktop/` or `rpa/` — preserve exported method/field contracts or report the caller before changing.
- Any `ui.NewTester` test fails `tt.Untracked()` or accessibility label lookups.

## Maintenance notes

- With `internal/devtools/dataconvert` decoupled from MyGo, Plan `013` can expose all 17 offline developer/Brazil/LLM tools (including `json-format` and `data-convert`) directly from `cmd/toolsusy` CLI and MCP.
- Keep new desktop workbenches following the sub-state (`reset()` / `cancelActive()`) pattern rather than adding top-level fields to `desktopui.App`.
