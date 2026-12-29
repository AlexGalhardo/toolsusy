# Plan 004: Fix native desktop security gaps, 2FA/Save/sign-out bugs, and add missing desktop UI tests

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- internal/desktopui/pipeline.go internal/desktopui/whisper_installer.go internal/desktopui/view_two_factor.go internal/desktopui/dev_state.go internal/desktopui/state.go internal/desktopui/view_app.go internal/desktopui/updater.go internal/desktopui/view_dev_text.go internal/desktopui/tool_bench.go internal/desktopui/view_settings.go internal/desktopui/assistants.go internal/desktopui/view_pages.go`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: LOW
- **Depends on**: plans/001-harden-engine-sandboxing-and-pdf-wiring.md
- **Category**: security
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

The native MyGo desktop app (`internal/desktopui/`) is the highest-churn area of the repo and has several verified security and correctness bugs:
1. On startup, `pipeline.forgetSecrets(ctx, "")` only blanks `finished`/`error`/`cancelled` rows, leaving plaintext PDF/PKCS#12 passwords in SQLite for `pending`/`running` rows interrupted by a crash.
2. `whisper_installer.go` truncates live files in `dataDir/bin/whisper/` in place (risking half-installed binaries/DLLs on partial failure) and lacks HTTPS redirect validation on its default HTTP client.
3. Regenerating 2FA recovery codes while previous codes are still visible does not rebuild `ui.DynamicOn(len)` (8 -> 8), so the UI and Copy button serve the **old, revoked** codes.
4. Cancelling the native Save File dialog (`SaveFile` returning `"", nil`) falls back to silently writing the file into `OutputDir` via an untracked goroutine.
5. Signing out while a speech model download, whisper install, or update check is active drops completion callbacks without resetting `speechModels`/`whisperInstall`/`updates`, permanently wedging those panels until restart; `OnCleanup` also omits `whisperInstall`, `dev`, and `updates` cancellation.
6. Base64 file banner (`view_dev_text.go`) fails to update when replacing an attached file; `toolBench.cancel`/`a.benches` have unsynchronized concurrent access during `App.Close`; Settings theme toggle, Assistants error tag, and Changelog `"Installed"` badge have state/display bugs.

## Current state

Verified excerpts from the live codebase:

- `internal/desktopui/pipeline.go:106-107,355-363`:
  ```go
  if id == "" {
  	for _, status := range []jobs.Status{jobs.Finished, jobs.Errored, jobs.Cancelled} {
  		args = append(args, string(status))
  	}
  	...
  	query += " AND status IN (...)"
  }
  ```
  Excludes `pending` and `running` rows left behind by a crash or abrupt shutdown.
- `internal/desktopui/whisper_installer.go:186-189` & `:531-557`:
  `client = &http.Client{Timeout: whisperDownloadTimeout}` has no `CheckRedirect` HTTPS enforcement (contrast `updater.go:65-79`), and `writeExtractedBinary` opens `filepath.Join(destDir, base)` directly with `os.O_CREATE|os.O_WRONLY|os.O_TRUNC`.
- `internal/desktopui/view_two_factor.go:68-74,120-125`:
  ```go
  ui.DynamicOn(func() int { return len(tf.newCodes.Get()) }, func(count int) {
  	if count == 0 {
  		return
  	}
  	codes := tf.newCodes.Peek()
  ```
  And clicking Regenerate sets `tf.action.Set("regen")` without clearing `tf.newCodes`.
- `internal/desktopui/dev_state.go:310-325`:
  ```go
  go func() {
  	target, err := a.host.SaveFile(name)
  	if err != nil {
  		failed(err)
  		return
  	}
  	if strings.TrimSpace(target) == "" {
  		if outDir == "" {
  			return
  		}
  		target, err = writeNewFile(outDir, name, content)
  	} else {
  		err = os.WriteFile(target, []byte(content), 0o600)
  	}
  ```
- `internal/desktopui/state.go:487-599` & `view_app.go:22-29` & `updater.go:191-202`:
  `resetAccountState` does not reset `speechModels`, `whisperInstall`, or `updates`; `endSession` and `view_app.go`'s `OnCleanup` do not cancel `updates` (`CheckForUpdates` uses `context.Background()`), and `OnCleanup` omits `a.whisperInstall.cancelActive()` and `a.dev.cancel()`.
- `internal/desktopui/view_dev_text.go:472-484`:
  `ui.DynamicOn(func() bool { return v.mode.Get() == 0 && v.file.Get() != nil }, ...)` ignores `f.id` when replacing an attached file.
- `internal/desktopui/tool_bench.go:350,375`:
  `b.cancel` is written/read without `a.mu` while `App.Close` -> `endSession` -> `cancelTools` runs concurrently.
- `internal/desktopui/view_settings.go:25-32` (one-way `themeIdx`), `internal/desktopui/assistants.go:74-76` + `view_pages.go:308-311` (errors rendered as `ToneOk` with checkmark), `internal/desktopui/view_pages.go:422` (`isInstalled := i == 0`).

Conventions & constraints (from `docs/desktop-mygo.md`):

- MyGo signal affinity: signals must only be read/written on the UI thread; marshal background updates through `a.sessionPost()`.
- Untracked reads: never call `.Get()` directly inside view bodies or `ui.DynamicOn` bodies outside a reactive closure — `tt.Untracked()` in tests enforces this.
- All UI text keys must exist in all three translation files (`i18n_en.go`, `i18n_ptbr.go`, `i18n_es.go`) if new keys are added.

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Build desktop & tests | `CGO_ENABLED=0 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop` | exit 0 |
| Desktop UI tests | `go test -count=1 ./internal/desktopui/...` | exit 0 |
| Cross-platform check | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop` | exit 0 |
| Vet | `go vet ./internal/desktopui/... ./cmd/desktop/...` | exit 0 |

## Scope

**In scope** (the only files you should modify):

- `internal/desktopui/pipeline.go`
- `internal/desktopui/whisper_installer.go`
- `internal/desktopui/view_two_factor.go`
- `internal/desktopui/dev_state.go`
- `internal/desktopui/state.go`
- `internal/desktopui/view_app.go`
- `internal/desktopui/updater.go`
- `internal/desktopui/transcribe_models.go` (if adding a `reset()` helper)
- `internal/desktopui/view_dev_text.go`
- `internal/desktopui/tool_bench.go`
- `internal/desktopui/view_settings.go`
- `internal/desktopui/assistants.go`
- `internal/desktopui/view_pages.go`
- `internal/desktopui/*_test.go` (add/update tests in `tool_bench_test.go`, `two_factor_test.go`, `whisper_licenses_test.go`, `features_test.go`, `view_test.go`, etc.)

**Out of scope** (do NOT touch):

- `internal/desktopui/state_slice2.go` & `view_data_tool.go` async probing/Data tool perf — owned by `plans/009-offload-desktop-ui-probes-and-remove-wails-dead-code.md`.
- Large structural refactors of `state.go`/`store.go` — owned by `plans/012-decompose-desktopui-state-and-extract-dataconvert.md`.
- `internal/desktop/` and `cmd/toolsusy-desktop/` — owned by Plan `009`.

## Git workflow

- Branch: `advisor/004-fix-desktop-security-and-state-bugs`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `fix(ui): scrub orphaned pending and running PDF passwords on desktop startup`
  - `fix(ui): stage whisper.cpp extraction atomically and enforce HTTPS redirects`
  - `fix(ui): fix 2FA recovery code re-render, Save dialog cancellation, and sign-out task cleanup`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Scrub orphaned `pending`/`running` secret-bearing conversions on desktop startup

1. In `internal/desktopui/pipeline.go:355-363`, when `id == ""` (called at boot before `q.Work` starts, while `ClaimDataDir` holds the single-instance lock):
   - Remove the `AND status IN ('finished', 'error', 'cancelled')` restriction so `options = '{}'` is set on ALL secret-bearing tool rows (`pdf-protect`, `pdf-unlock`, `pdf-sign`), including any `pending`/`running` rows interrupted by a crash.
   - For any orphaned `pending`/`running` secret-bearing rows whose options were blanked, also mark their status as `cancelled` (or `error`) so the queue worker does not subsequently attempt to run them with empty `{}` options.
2. Add a regression test in `internal/desktopui/tool_bench_test.go` seeding `pending` and `running` `pdf-protect` rows with passwords, reopening the backend, and asserting `conversions.options == "{}"`.

**Verify**: `go test -count=1 -run Test.*Secret ./internal/desktopui/...` → exit 0.

### Step 2: Stage `whisper.cpp` extraction atomically and enforce HTTPS redirects

1. In `internal/desktopui/whisper_installer.go:186-189`, configure the default `http.Client` with a `CheckRedirect` callback matching `updater.go:65-79` (rejecting non-`https` redirects and capping redirect count at 10).
2. In `downloadAndInstallWhisper` (`whisper_installer.go:404-419`):
   - Create a temporary staging directory under `filepath.Dir(destDir)` (`os.MkdirTemp(filepath.Dir(destDir), "whisper-stage-*")`, mode `0o700`) with `defer os.RemoveAll(stageDir)`.
   - Extract all archive entries into `stageDir`, verify `filepath.Join(stageDir, whisperBinaryName())` exists.
   - Replace `destDir` atomically/safely: move existing `destDir` (if present) to a sibling backup path `destDir + ".old"`, rename `stageDir` to `destDir`, then remove the backup (restoring backup if rename fails).
3. Add tests in `internal/desktopui/whisper_licenses_test.go` covering: (a) `tar.gz` extraction (including path-traversal entry rejection), (b) failed mid-extraction leaving an existing `destDir` untouched, and (c) HTTP downgrade redirect rejection.

**Verify**: `go test -count=1 -run Test.*Whisper ./internal/desktopui/...` → exit 0.

### Step 3: Fix 2FA recovery code re-render, Save dialog cancellation, and sign-out/cleanup task resets

1. `internal/desktopui/view_two_factor.go:68-74,120-125`:
   - Key `ui.DynamicOn` on `strings.Join(tf.newCodes.Get(), "\n")` (returns `""` when empty) instead of `len(tf.newCodes.Get())`, so regenerating 8 new codes while 8 old codes are displayed always re-renders and updates the Copy button closure. Also clear `tf.newCodes.Set(nil)` when entering `"regen"` or `"disable"`.
2. `internal/desktopui/dev_state.go:302-335` (`saveText`):
   - When `strings.TrimSpace(target) == ""`, treat it as user cancellation and return without writing any file (remove the silent `writeNewFile(outDir, ...)` fallback; check whether `writeNewFile` is still used elsewhere — if unused, remove it; check if any existing test stubs `SaveFile` returning `""` expecting a write and update that test to return a real temp path).
   - Wrap the `os.WriteFile` step (or the whole save goroutine) in `a.run(...)` so `App.Close` waits for an active write to complete.
3. `internal/desktopui/updater.go`, `transcribe_models.go`, `whisper_installer.go`, `state.go`, `view_app.go`:
   - Give `updateState` a `mu sync.Mutex` + `cancel context.CancelFunc` + `cancelActive()` method (matching `whisperInstallState`), and pass that cancellable `ctx` into `CheckLatestRelease` in `CheckForUpdates`.
   - Add `reset()` helpers on `speechModels`, `whisperInstall`, and `updates` clearing `busy`/`downloading`/`err`/`progress` signals, and call them from `resetAccountState()`.
   - Call `a.updates.cancelActive()` in `endSession()`, and call `a.whisperInstall.cancelActive()`, `a.dev.cancel()`, and `a.updates.cancelActive()` in `view_app.go`'s `ui.OnCleanup`.

**Verify**: `go test -count=1 -run 'Test.*TwoFactor|Test.*Save|Test.*SignOut|Test.*Update|Test.*Speech' ./internal/desktopui/...` → exit 0.

### Step 4: Fix Base64 banner key, `toolBench` concurrency, and Settings/Assistants/Changelog UI bugs

1. `internal/desktopui/view_dev_text.go:472-484`: key `ui.DynamicOn` on `int` returning `0` when `v.mode.Get() != 0 || v.file.Get() == nil`, else `v.file.Get().id`.
2. `internal/desktopui/tool_bench.go:40,81-93,350,375`: guard reads/writes of `a.benches` and `b.cancel` with `a.mu` (copying cancel funcs under lock in `cancelTools`, invoking them after unlock to avoid deadlock).
3. `internal/desktopui/view_settings.go:25-32`: add `ui.Watch(a.ThemeMode.Get, ...)` to keep `themeIdx` synced when the sidebar Light/Dark toggle updates `a.ThemeMode`.
4. `internal/desktopui/assistants.go:74-76` & `view_pages.go:308-311`: add an `AssistantsError` signal (reset in `resetAccountState` and cleared on new actions) and render errors with `ToneDanger` + `iconCircleAlert`, keeping `AssistantsCopied` strictly for success tags (`ToneOk`).
5. `internal/desktopui/view_pages.go:422`: compute `isInstalled := strings.TrimPrefix(r.Version, "v") == strings.TrimPrefix(a.Version(), "v")` instead of `i == 0`.

**Verify**: `go test -count=1 ./internal/desktopui/...` → exit 0.

### Step 5: Add missing tests for Settings 2FA UI, speech model downloader, whisper `tar.gz`, and `saveText`

1. In `internal/desktopui/two_factor_test.go`, add a headless `ui.NewTester` test covering Settings 2FA setup -> confirm -> immediate regeneration (asserting the displayed codes change to the newly minted set) -> disable.
2. In `internal/desktopui/features_test.go`, add tests for `DownloadSpeechModel` (against `httptest.NewServer`), `CancelSpeechModelDownload`, and sign-out resetting `speechModels`/`whisperInstall`/`updates` busy flags.
3. Add a unit test for `saveText` proving `SaveFile` returning `""` writes nothing to `OutputDir`, while returning a path writes the content and reports success.

**Verify**: `go test -count=1 ./internal/desktopui/... && CGO_ENABLED=0 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop` → exit 0, all tests pass with zero `tt.Untracked()` issues.

## Test plan

- Regression tests for: crash-interrupted `pending`/`running` `pdf-protect` rows; whisper `tar.gz` extraction, traversal refusal, atomic rollback, HTTPS redirect rejection; 2FA Settings setup -> regenerate -> disable; `saveText` cancel vs save; sign-out resetting in-flight download/install/update flags; Base64 replacing attached file; Settings theme sync; Assistants error tone; Changelog `isInstalled`.
- Structural pattern: model headless UI tests after `internal/desktopui/two_factor_test.go` and `internal/desktopui/view_test.go` (`ui.NewTester`, asserting `tt.Untracked()` is empty).
- Verification: `go test -count=1 ./internal/desktopui/...` → all pass.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `go vet ./internal/desktopui/... ./cmd/desktop/...` exits 0
- [ ] `CGO_ENABLED=0 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop` exits 0
- [ ] `go test -count=1 ./internal/desktopui/...` exits 0 (including all new tests)
- [ ] `Select-String -Path internal/desktopui/view_pages.go -Pattern 'isInstalled := i == 0'` returns no matches
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `004` updated

## STOP conditions

Stop and report back (do not improvise) if:

- Any existing test in `internal/desktopui/` intentionally relies on `NoopHost.SaveFile` returning `""` to trigger an automatic write to `OutputDir` — confirm whether that test should switch to a temp-path fake host rather than keeping silent writes on dialog cancel.
- Any `ui.NewTester` test reports new `tt.Untracked()` violations after editing `view_two_factor.go`, `view_dev_text.go`, `view_settings.go`, or `view_pages.go`.
- Any live code in the in-scope files does not match the "Current state" excerpts.

## Maintenance notes

- Plan `009` offloads `ProbePDF`/`ProbeMedia` and Data tool conversion off the UI thread; Plan `012` decomposes `state.go` into sub-states (keep the `reset()`/`cancelActive()` conventions added here so Plan `012` can compose them cleanly).
- Watch `a.mu` lock ordering in `tool_bench.go`: never call `cancel()` or MyGo signal methods while holding `a.mu`.
