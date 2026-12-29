# Plan 001: Wire PDF tools to `tools.Engines`, enforce engine sandbox flags, and fix Windows `pdftotext` temp handles

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- app/tools/tools.go app/tools/pdfkit.go internal/editor/editor.go internal/editor/probe.go internal/compressor/compressor.go internal/pdf/topdf.go internal/pdf/ocr.go internal/pdf/compare.go internal/pdf/text.go internal/archive/archive.go`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: S
- **Risk**: LOW
- **Depends on**: none
- **Category**: security
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

All 24 PDF tools currently bypass the app's boot-resolved `tools.Engines` (`Registry` and `Runner`) and lazily resolve binaries via `os.Getenv`, defaulting `Production: true` whenever `APP_ENV` is unset or `"development"`. That breaks PDF tools in local/dev/desktop environments, ignores `.env` overrides (`QPDF_PATH`, `GHOSTSCRIPT_PATH`, `SOFFICE_PATH`), and permanently caches a failed `sync.Once` init if the first PDF job is cancelled. Alongside this, `internal/editor` and `internal/compressor` invoke `ffmpeg`/`ffprobe` without `-protocol_whitelist file` or decoder thread caps, `internal/pdf/topdf.go` invokes `vips flatten` without pixel caps, EXIF stripping (`keep=none`), or container thread/arena env bounds, `internal/pdf/ocr.go` omits `OMP_THREAD_LIMIT=1`, `internal/pdf/{compare,text}.go` keep temp files open while `pdftotext` writes to them (failing on Windows), and `internal/archive/archive.go` (`extractZip`) does not reject symlink or special-file entries.

## Current state

Relevant files and verified code today:

- `app/tools/tools.go:34-48` — `All(f *files.Store, e Engines, m *Media)` passes `e` to `downloadTools`, `editTools`, `transcribeTools`, and `vtracerTools`, but calls `pdfTools(f)` without `e`:
  ```go
  // app/tools/tools.go:34-48
  func All(f *files.Store, e Engines, m *Media) []jobs.Tool {
  	return slices.Concat(
  		pixelTools(f),
  		ImageTools(f, m),
  		VideoTools(f, m),
  		AudioTools(f, m),
  		downloadTools(f, e),
  		editTools(f, e),
  		pdfTools(f),
  		spriteTools(f),
  		archiveTools(f),
  		transcribeTools(f, e, m),
  		vtracerTools(f, e),
  	)
  }
  ```
- `app/tools/pdfkit.go:90-128` — `pdfDeps.resolve` uses `sync.Once` + `osLookup{}` and `Production: os.Getenv("APP_ENV") != "local" && os.Getenv("APP_ENV") != "testing"`, permanently caching `d.err` and ignoring `app.Source` (`.env` / `vukem.WithEnv`).
- `internal/editor/editor.go:298-315` (`trimArgs`) and `internal/editor/editor.go:478-503` (`segmentPass`) — build raw `ffmpeg` args starting with `-hide_banner` instead of `ffmpeg.Base()`, omitting `-protocol_whitelist file` and decoder/filter thread caps. `internal/editor/probe.go:68-82` and `:183-197` invoke `ffprobe` without `-protocol_whitelist file`.
- `internal/compressor/compressor.go:223-233` (`ffmpegPass`) — builds raw `ffmpeg` args without `ffmpeg.Base()` and without `-protocol_whitelist file`.
- `internal/pdf/topdf.go:296-306` (`Engines.toJPEG`) — runs `vips flatten` with `out + "[Q=" + strconv.Itoa(req.Quality) + ",optimize_coding]"` and no `keep=none`, no `[access=sequential]`, no `vipsimage.MaxPixels` check, and no bounded libvips env (`VIPS_CONCURRENCY`, `OMP_NUM_THREADS`, `MALLOC_ARENA_MAX=2`, `VIPS_DISC_THRESHOLD=256m` — see `internal/image/image.go:42-61` as exemplar).
- `internal/pdf/ocr.go:64-67` (`Engines.OCR`) — runs `ocrmypdf` with no `OMP_THREAD_LIMIT=1` env (contrast `ImageText` at `internal/pdf/ocr.go:138`).
- `internal/pdf/compare.go:112-135` & `internal/pdf/text.go:185-209` — create temp files via `os.CreateTemp`, defer `Close()`, and pass `name` to `e.ExtractText` while the file descriptor is still open (contrast `internal/pdf/crop.go:161-168`, which closes the temp file immediately before invoking the engine).
- `internal/archive/archive.go:593-605` (`extractZip`) — skips `f.FileInfo().IsDir()` without checking `!f.Mode().IsRegular()` (contrast `extractTar` at `:739-755`, `extractSevenZip`, and `extractRar`, which return `specialEntryError(f.Name)`).

Conventions to match:

- Follow `.agents/rules/go.md` and `.agents/rules/engines.md`: never add new Go dependencies, never add bare `//nolint`, stream rather than buffer, bound concurrency/threads from container quota (`internal/cpu.Limit()`).
- Exemplars: `internal/ffmpeg/ffmpeg.go:56-68` (`ffmpeg.Base()`), `internal/ffmpeg/probe.go:107` (`-protocol_whitelist file`), `internal/image/image.go:42-61` (libvips env + `MaxPixels`), `internal/pdf/crop.go:161-168` (close temp file before subprocess write), `internal/archive/archive.go:739-755` (`specialEntryError`).

## Commands you will need

Local host note: Windows PowerShell 5.1 with Go 1.27.5 (`CGO_ENABLED=0`, no `gcc`, `golangci-lint`, `libvips`, or `qpdf` locally; local `ffmpeg` may be an LGPL build without `libx264`). Run `-race` and `golangci-lint` in CI/Linux.

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Build all packages | `go build ./...` | exit 0 |
| Vet all packages | `go vet ./...` | exit 0 |
| Targeted unit tests | `go test -count=1 ./app/tools/... ./internal/editor/... ./internal/compressor/... ./internal/pdf/... ./internal/archive/...` | exit 0 (note: `internal/editor` skips/passes when `ffmpeg` has `libx264` or is absent) |
| Cross-cutting tests | `go test -count=1 ./tests/... ./app/services/... ./internal/desktopui/...` | exit 0 |
| Full Go suite (CI / Linux) | `go test -race -count=1 ./... && golangci-lint run ./...` | exit 0 |

## Scope

**In scope** (the only files you should modify):

- `app/tools/tools.go`
- `app/tools/pdfkit.go`
- `app/tools/pdf.go` and `app/tools/*_test.go` (only where `pdfTools(...)` call sites or PDF tool wiring tests need the new `Engines` parameter)
- `internal/editor/editor.go`, `internal/editor/probe.go`, and `internal/editor/*_test.go`
- `internal/compressor/compressor.go` and `internal/compressor/*_test.go`
- `internal/pdf/topdf.go`, `internal/pdf/ocr.go`, `internal/pdf/compare.go`, `internal/pdf/text.go`, and `internal/pdf/*_test.go`
- `internal/archive/archive.go` and `internal/archive/archive_test.go`

**Out of scope** (do NOT touch):

- `internal/engine/run.go` and `app/services/engines.go` — owned by `plans/002-fix-runner-pipe-job-claiming-and-sse-stream.md`.
- `app/controllers/apiv1/pdf.go` and `internal/jobs/` — owned by Plans `002` and `003`.
- `go.mod`, `go.sum`, `vukem/`, `CHANGELOG.md`.

## Git workflow

- Branch: `advisor/001-harden-engine-sandboxing-and-pdf-wiring`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `fix(pdf): wire PDF tools to boot-resolved tools.Engines`
  - `fix(editor): enforce ffmpeg protocol whitelist and thread caps in editor and compressor`
  - `fix(archive): reject non-regular entries in ZIP extraction`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Wire `pdfTools` to `tools.Engines` and remove `pdfDeps.resolve` / `osLookup`

1. Verify `app/services/engines.go` already registers all 9 PDF binaries (`qpdf`, `gs`, `pdftoppm`, `pdftotext`, `vips`, `soffice`, `ocrmypdf`, `vipsheader`, `tesseract`) in `engines`. If any of the 9 in `pdfBinaries` (`app/tools/pdfkit.go:57-71`) is missing from `app/services/engines.go`, STOP and report (see STOP conditions).
2. Update `pdfTools(f *files.Store, e Engines)` in `app/tools/pdfkit.go` (and `app/tools/tools.go:40`) to receive `e Engines`.
3. Construct `*pdf.Engines` from `e.Registry` and `e.Runner` via `pdf.NewEngines(e.Registry, e.Runner)` (handle `e.Registry == nil || e.Runner == nil` gracefully in unit tests that construct tools without engines, returning an explicit error from `Run` rather than panicking or caching a failed `sync.Once` across calls).
4. Delete `pdfDeps.resolve`, `osLookup`, `pdfBinaries`, and the duplicated `pdfAddressSpace`/`pdfProcesses`/etc. constants in `app/tools/pdfkit.go`.
5. Update any direct callers of `pdfTools(...)` in `app/tools/*_test.go`.

**Verify**: `go test -count=1 ./app/tools/... ./tests/...` → exit 0, all tests pass.

### Step 2: Enforce `-protocol_whitelist file` and thread caps in `internal/editor` and `internal/compressor`

1. In `internal/editor/editor.go` (`trimArgs` around line 298 and `segmentPass` around line 478), initialize `args` from `ffmpeg.Base()` (which includes `-hide_banner`, `-nostdin`, `-nostats`, `-loglevel error`, `-protocol_whitelist file`, and decoder/filter thread bounds) plus `-y`, `-progress`, `pipe:1` (matching `internal/video`).
2. In `internal/editor/probe.go` (`Probe` around line 68 and `keyframeNear` around line 183), add `"-protocol_whitelist", "file"` before `"-i"` (matching `internal/ffmpeg/probe.go:107`).
3. In `internal/compressor/compressor.go` (`ffmpegPass` around line 223), initialize `args` from `ffmpeg.Base()` plus `-y`, `-progress`, `pipe:1`, keeping `ffmpeg.Threads()` and encoder args intact.
4. Update or add unit tests in `internal/editor/` and `internal/compressor/` asserting `"-protocol_whitelist", "file"` is present on every built `ffmpeg` and `ffprobe` argument slice.

**Verify**: `go test -count=1 ./internal/compressor/... && go test -count=1 -run 'Test.*Args|Test.*Trim|Test.*Crop|Test.*Segment|Test.*Probe' ./internal/editor/...` → exit 0 (if local `ffmpeg` lacks `libx264`, run unit tests that use the fake runner and verify `go test -c ./internal/editor` compiles cleanly).

### Step 3: Harden `internal/pdf/topdf.go`, `internal/pdf/ocr.go`, and close temp files in `compare.go` & `text.go`

1. In `internal/pdf/topdf.go` (`Engines.toJPEG`, lines 287-320):
   - Before invoking `vips flatten`, probe dimensions (via `vipsheader` using `EngineVipsHeader` or `internal/image` helper if already available in package imports) and reject images exceeding `40_000_000` pixels (`vipsimage.MaxPixels`, matching `internal/image/image.go`) with a clear `*OptionError`.
   - Pass `[access=sequential]` on the input if supported by the `vips flatten` invocation (verify against existing tests/fake runner), and add `keep=none` to the JPEG save options: `out + "[Q=" + strconv.Itoa(req.Quality) + ",optimize_coding,keep=none]"`.
   - Pass the container-bounded libvips environment slice (`VIPS_CONCURRENCY`, `OMP_NUM_THREADS`, `MALLOC_ARENA_MAX=2`, `VIPS_DISC_THRESHOLD=256m`, sized from `internal/cpu.Limit()`, matching `internal/image/image.go:44-61`) through `command.env`.
2. In `internal/pdf/ocr.go` (`Engines.OCR`, line 65): pass `env: []string{"OMP_THREAD_LIMIT=1"}` on the `command` struct (matching `ImageText` at line 138).
3. In `internal/pdf/compare.go:112-135` (`comparePages`) and `internal/pdf/text.go:185-209` (`ToMarkdown`): close `text` / `raw` immediately after `os.CreateTemp` (removing `name` and returning the error if `Close()` fails), and keep `defer os.Remove(name)` — matching `internal/pdf/crop.go:161-168`.

**Verify**: `go test -count=1 ./internal/pdf/...` → exit 0, all tests pass.

### Step 4: Reject symlink and non-regular file entries in `archive.extractZip`

1. In `internal/archive/archive.go:593-600` inside the `for _, f := range zr.File` loop:
   ```go
   for _, f := range zr.File {
   	if f.FileInfo().IsDir() {
   		skipped++

   		continue
   	}

   	if !f.Mode().IsRegular() {
   		return ExtractResult{}, specialEntryError(f.Name)
   	}
   ```
2. Verify standard Windows/DOS ZIP entries (whose external attributes are `0`, causing Go's `archive/zip` `FileInfo.Mode()` to return `0666`, which satisfies `IsRegular() == true`) continue passing every existing test.
3. Add a unit test in `internal/archive/archive_test.go` building an in-memory ZIP with a symlink entry (`fh.SetMode(os.ModeSymlink | 0o777)`) and asserting `Extract` returns a `*MemberError` matching `specialEntryError`.

**Verify**: `go test -count=1 ./internal/archive/...` → exit 0, all tests pass including the new symlink ZIP test.

## Test plan

- `app/tools/`: verify `pdfTools(f, e)` uses `e.Registry` / `e.Runner` and does not read `os.Getenv("APP_ENV")` or cache errors from a cancelled context.
- `internal/editor/` & `internal/compressor/`: assert `-protocol_whitelist file` and thread flags appear in built `ffmpeg`/`ffprobe` commands (model after existing fake-runner tests in `internal/editor/editor_test.go` and `internal/compressor/compressor_test.go`).
- `internal/pdf/`: assert `toJPEG` passes `keep=none` and libvips env vars and refuses >40 MP inputs; assert `OCR` passes `OMP_THREAD_LIMIT=1`; assert `comparePages` and `ToMarkdown` close their temp files before invoking `ExtractText`.
- `internal/archive/archive_test.go`: add a test with a ZIP symlink entry (modeled after the existing TAR/7z/RAR symlink tests in `internal/archive/`).
- Verification: `go test -count=1 ./app/tools/... ./internal/compressor/... ./internal/pdf/... ./internal/archive/... ./tests/...` → all pass.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `go build ./... && go vet ./...` exits 0
- [ ] `go test -count=1 ./app/tools/... ./internal/compressor/... ./internal/pdf/... ./internal/archive/... ./tests/...` exits 0
- [ ] `Select-String -Path app/tools/pdfkit.go -Pattern 'osLookup|os\.Getenv'` returns no matches
- [ ] `Select-String -Path internal/editor/editor.go,internal/editor/probe.go,internal/compressor/compressor.go -Pattern 'protocol_whitelist|ffmpeg\.Base'` matches all 5 ffmpeg/ffprobe builders
- [ ] `Select-String -Path internal/archive/archive.go -Pattern 'IsRegular\(\)'` matches inside `extractZip`
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `001` updated

## STOP conditions

Stop and report back (do not improvise) if:

- Any of the 9 PDF binaries in `app/tools/pdfkit.go:57-71` is NOT registered in `app/services/engines.go` (adding it to `app/services/engines.go` would require expanding scope — confirm first).
- Any live code in the in-scope files does not match the "Current state" excerpts.
- `internal/pdf/topdf.go` cannot access `command.env` without changing an unexported struct outside scope (check `internal/pdf/pdf.go` first; if `command` lacks an `env` field, report before adding it).
- Any verification command fails twice after a reasonable fix attempt.

## Maintenance notes

- Plan `002` updates `app/services/engines.go`'s shared runner timeout/CPU limits; once Plan `001` wires PDF tools onto `e.Runner`, all 24 PDF tools automatically inherit those limits and `.env` overrides.
- Reviewers should check that `internal/pdf/topdf.go` checks dimensions before `vips flatten` without breaking JPEG pass-through paths (where inputs already JPEG skip `toJPEG`).
