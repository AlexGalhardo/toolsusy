# Plan 009: Offload desktop PDF/media probing & Data tool off the UI thread and remove dead Wails code

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- internal/desktopui/state_slice2.go internal/desktopui/view_data_tool.go internal/desktopui/lock_test.go internal/desktop/ cmd/toolsusy-desktop/`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P2
- **Effort**: M
- **Risk**: LOW
- **Depends on**: plans/004-fix-desktop-security-and-state-bugs.md
- **Category**: perf
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

Two UI-thread freezes hurt desktop responsiveness and ~830 lines of dead pre-MyGo code add test runtime and confusion:
1. `AddPDFPaths` (`state_slice2.go:134-187`) and `AddMediaPaths` (`state_slice2.go:406-459`) call `ProbePDF` / `ProbeMedia` synchronously on the MyGo UI thread — copying entire PDFs or multi-GB videos to `dataDir/work/probe-*` and spawning `qpdf`/`ffprobe` synchronously, freezing window repaints and input for up to 15–20 seconds per drop.
2. `view_data_tool.go:180-235` runs `CurrentDataResult()` (parsing/formatting up to 2 MiB of JSON/YAML/CSV/XML) synchronously on every keystroke on the UI thread and passes up to 8 MiB of `res.Output` directly into `ui.Text(...).Selectable()`, unlike the 15 other developer screens which use off-thread `devTask` + 16 KB `preview()`.
3. `cmd/toolsusy-desktop/` (282+ lines) is a dead, unshipped near-duplicate of `cmd/desktop/` (claiming `./cmd/desktop` is "the web pages in a window"), and `internal/desktop/` still carries ~550 lines of dead Wails-era HTTP/HTML server code (`local.go`, `session.go`, `url.go`, status HTML pages — including a lock-release bug on retry in `local.go`) plus ~45s of HTTP-boot tests (`internal/desktop` took 45.3s in `go test`).

## Current state

Verified excerpts from the live codebase:

- `internal/desktopui/state_slice2.go:134-187` (`AddPDFPaths`) & `:406-459` (`AddMediaPaths`):
  Synchronously loop over dropped/picked paths on the UI thread calling `a.backend.PDFs().ProbePDF(ctx, p)` / `a.backend.Media().ProbeMedia(ctx, p)` (which copy the entire file in `pipeline.go:768,868` and spawn `ffprobe`/`qpdf`). Contrast with `HandleHomeDrop` (`home_drop.go:220-239`), which runs file sniffing inside `a.run(...)` and posts results via `a.sessionPost()`.
- `internal/desktopui/view_data_tool.go:180-208`:
  Calls `a.CurrentDataResult()` synchronously inside `ui.Dynamic` and passes unbounded `res.Output` directly to `ui.Text(res.Output).Selectable()`. Contrast with `view_dev.go:33-45,214`, which runs off-thread via `devTask` and draws `preview(res.Output)` (16 KB) with the `"dev.preview_cut"` notice while keeping Copy/Save wired to the full output.
- `cmd/toolsusy-desktop/`: zero callers in CI, release workflows, RPA (`rpa/main.go:68`), or tests (`cmd/desktop/shipped_test.go`).
- `internal/desktop/`: production callers (`cmd/desktop/main.go` and `internal/desktopui/store.go`) use ONLY `ClaimDataDir`, `RunningError`, `FocusRunning`, and `ReleaseLabel`. Zero production callers use `StartLocal`, `Open`, `Session`, `Mode*`, `OriginUp`, `StartStatus`, `StartFailure`, `DefaultOrigin`, or `ToolURL`. Only `internal/desktop/*_test.go` and `internal/desktopui/lock_test.go` still invoke `StartLocal`.

Conventions:

- MyGo signal affinity (`docs/desktop-mygo.md`): never read/write signals off the UI thread; read inputs via `.Peek()` before spawning `a.run(...)`, and apply results via `a.sessionPost()`.
- Keep accessibility labels in `view_pdf_merge.go`, `view_video_compress.go`, and `view_data_tool.go` identical so `view_test.go` and `rpa/scenarios.go` stay green.

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Build desktop & all packages | `go build ./... && CGO_ENABLED=0 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop` | exit 0 |
| Desktop & desktopui tests | `go test -count=1 ./internal/desktop/... ./internal/desktopui/... ./cmd/desktop/...` | exit 0 (and `internal/desktop` finishes in <2s instead of ~45s!) |
| Vet | `go vet ./...` | exit 0 |

## Scope

**In scope** (the only files you should modify/delete):

- `internal/desktopui/state_slice2.go`, `internal/desktopui/view_data_tool.go`, `internal/desktopui/view_pdf_merge.go`, `internal/desktopui/view_video_compress.go` (if adding a subtle probing disabled/busy state), `internal/desktopui/state.go` (only if adding `PDFProbing`/`VideoProbing` or `dataTask` fields + reset on sign-out)
- `internal/desktopui/*_test.go` (including `lock_test.go` and new async-probe / data-preview tests)
- Delete `cmd/toolsusy-desktop/` (all files in that directory)
- `internal/desktop/`: delete `local.go`, `session.go`, `url.go`, and their tests (`local_test.go`, `session_test.go`, `isolation_test.go`, `url_test.go`, etc.); strip HTML status server (`OriginUp`, `StartStatus`, `StartFailure`) from `status.go` while preserving `ReleaseLabel`, `claim.go`, `lock.go`, `alive_*.go`, and their tests

**Out of scope** (do NOT touch):

- Extracting `data_convert.go` into `internal/devtools` or splitting `state.go` into sub-structs — owned by `plans/012-decompose-desktopui-state-and-extract-dataconvert.md`.
- `rpa/` or packaging scripts.

## Git workflow

- Branch: `advisor/009-offload-desktop-ui-probes-and-remove-wails-dead-code`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `perf(ui): probe PDF and media files off the UI thread`
  - `perf(ui): run Data tool conversion off the UI thread with 16 KB preview cap`
  - `refactor(repo): remove duplicate cmd/toolsusy-desktop and dead Wails HTTP server code`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Offload `AddPDFPaths` and `AddMediaPaths` probing off the UI thread

1. Add `PDFProbing ui.Signal[bool]` and `VideoProbing ui.Signal[bool]` (or atomic/counter signal for overlapping drops) initialized in `NewApp` and reset in `resetAccountState`.
2. In `internal/desktopui/state_slice2.go` (`AddPDFPaths` and `AddMediaPaths`):
   - Snapshot existing paths and filter/normalize `paths` on the UI thread, set `PDFProbing`/`VideoProbing` to `true`, capture `post := a.sessionPost()`, and run the `ProbePDF` / `ProbeMedia` loop inside `a.run(...)` with a cancellable context (cancelled on `endSession()`).
   - Inside `post(func() { ... })`, merge newly probed entries into the *current* `PDFFiles`/`VideoFiles` (deduplicating against paths added while probing, and skipping if status became `BatchRunning`), set `firstErr` if non-empty, update `BatchFiles`/`BatchEmpty`, and clear `PDFProbing`/`VideoProbing`.
3. In `view_pdf_merge.go` and `view_video_compress.go`, keep Start disabled while probing is in progress so a user cannot start a merge/compress mid-probe.
4. Update any existing tests in `internal/desktopui/` that call `AddPDFPaths` / `AddMediaPaths` synchronously so they wait for the background probe to post (matching existing async tests in `view_test.go` / `home_drop_test.go`), and add a test proving `AddPDFPaths` returns immediately before a slow `ProbePDF` finishes.

**Verify**: `go test -count=1 ./internal/desktopui/...` → exit 0.

### Step 2: Run Data tool conversion off the UI thread and cap rendered output at 16 KB

1. Add a `devTask` (from `dev_state.go`) for the Data tool, reacting to `DataInput`, `DataFrom`, `DataTo`, `DataIndentIdx`, `DataSortKeys`, and `DataSafeCSV` (and cancelled/reset in `endSession()` / `resetAccountState()`).
2. In `internal/desktopui/view_data_tool.go:180-208`:
   - Read the latest `DataTransformResult` from the off-thread task result signal instead of running `CurrentDataResult()` synchronously in the view body.
   - Render `preview(res.Output)` (16 KB cap, matching `view_dev.go:214`) and show the existing `a.t("dev.preview_cut")` banner when truncated, while keeping Copy and Save wired to the full `res.Output`.
3. Add a test in `internal/desktopui/` with a >16 KB JSON document proving the rendered text is capped with the preview notice while Copy/Save still receives the full document.

**Verify**: `go test -count=1 ./internal/desktopui/...` → exit 0 (with zero `tt.Untracked()` issues).

### Step 3: Delete duplicate `cmd/toolsusy-desktop/` and prune dead Wails code from `internal/desktop/`

1. Verify zero references to `cmd/toolsusy-desktop` across the repo (`Select-String` across `.github/`, `scripts/`, `rpa/`, `Makefile`, `*.go`, `*.ts`, `*.md` excluding `CHANGELOG.md`).
2. Delete the `cmd/toolsusy-desktop/` directory.
3. In `internal/desktop/`:
   - Keep `claim.go`, `lock.go`, `alive_unix.go`, `alive_windows.go`, `claim_test.go`, `lock_test.go`, and `ReleaseLabel` (in `status.go` or `release.go`) with an updated package doc describing `internal/desktop` as the desktop instance-lock and release-label package.
   - Delete `url.go`, `session.go`, `local.go`, the HTML status/failure server in `status.go`, and their tests (`url_test.go`, `session_test.go`, `local_test.go`, `isolation_test.go`, `status_test.go` HTML tests).
4. Update `internal/desktopui/lock_test.go` (which previously tested lock contention against `desktop.StartLocal`) so it tests contention between two `desktop.ClaimDataDir` / `desktopui.OpenBackend` instances directly.

**Verify**: `go build ./... && go vet ./... && go test -count=1 ./internal/desktop/... ./internal/desktopui/... ./cmd/desktop/...` → exit 0.

## Test plan

- Async probe test: stub `ProbePDF` / `ProbeMedia` with a gate channel; assert `AddPDFPaths` / `AddMediaPaths` returns immediately (does not block UI thread) and populates the list once unblocked.
- Data tool preview test: >16 KB JSON renders truncated preview + `dev.preview_cut` notice while full output is preserved for Copy/Save.
- Desktop lock test: `internal/desktopui/lock_test.go` verifies single-instance lock contention without `StartLocal`.
- Verification: `go test -count=1 ./internal/desktop/... ./internal/desktopui/... ./cmd/desktop/...` → all pass.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `go build ./... && go vet ./...` exits 0
- [ ] `CGO_ENABLED=0 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop` exits 0
- [ ] `go test -count=1 ./internal/desktop/... ./internal/desktopui/... ./cmd/desktop/...` exits 0
- [ ] `Test-Path cmd/toolsusy-desktop` returns `False`
- [ ] `Test-Path internal/desktop/local.go` returns `False`
- [ ] `Select-String -Path internal/desktop/ -Pattern 'StartLocal|StartStatus|DefaultOrigin'` returns no matches
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `009` updated

## STOP conditions

Stop and report back (do not improvise) if:

- Any script, workflow, or test outside `internal/desktop/` and `internal/desktopui/lock_test.go` imports `StartLocal`, `Open`, `StartStatus`, or builds `./cmd/toolsusy-desktop`.
- Making `AddPDFPaths` / `AddMediaPaths` async breaks `rpa/scenarios.go` assumptions (check `rpa/scenarios.go` for how it waits after adding PDF files before clicking Merge).
- Any live code in the in-scope files does not match the "Current state" excerpts.

## Maintenance notes

- Deleting `internal/desktop/local.go` also eliminates the `StartLocal` retry lock-release bug and cuts ~40+ seconds off `go test ./...`.
- Plan `012` builds on this plan to extract `data_convert.go` into `internal/devtools` and decompose `state.go`/`state_slice2.go`.
