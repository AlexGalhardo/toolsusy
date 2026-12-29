# Plan 008: Fix Go backend edge-case bugs, add DB composite indexes & boot/diff performance wins, and close test gaps

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- internal/spritesheet/build.go internal/image/compress.go internal/bot/telegram.go routes/api_media.go internal/pdf/compare.go app/controllers/apiv1/pdf_test.go app/tools/vtracer.go tests/bot_test.go internal/editor/engine_test.go internal/video/video_test.go database/migrations/`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P2
- **Effort**: M
- **Risk**: LOW
- **Depends on**: plans/001-harden-engine-sandboxing-and-pdf-wiring.md
- **Category**: perf
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

This plan closes six verified Go backend correctness/performance issues and four test-coverage/portability gaps:
1. `spritesheet.Build` compact packer fails on wide single frames when `padding > margin`, ignores right `margin` when `padding < margin`, allows `extrude` to overwrite neighboring frames (`Extrude <= Padding + Margin`), and scans `O(N × W × w)` instead of `O(N × W)`.
2. `image-compress` clamps `effort` to `[1, 10]` for all formats even though libvips `webpsave` rejects `>6`, and returns an inverted `"cannot be compressed losslessly... Use lossy"` error when lossy GIF is requested.
3. Telegram bot `truncate` checks the last byte *inside* `cut` instead of `s[len(cut)]`, producing invalid UTF-8 on multi-byte boundaries and exceeding Telegram's character/byte limits by up to 3 bytes.
4. `routes/api_media.go:54` re-runs `resolveMediaEngines` (~9 trial subprocesses) at boot instead of using `c.Media()`, doubling startup probe work on every server start and test app boot.
5. `conversions` lacks `(user_id, status)` and `(status, updated_at)` indexes and `files` lacks `(user_id, expires_at)`, causing growing scans under write locks in `quota.Admit`, `jobs.Abandoned`, and `files.StoredBytes`.
6. `pdf.Compare` buffers both full PDFs and the entire diff in memory and allocates 32 MiB per 2,000-line page for `[][]int` LCS tables; `app/controllers/apiv1/pdf_test.go` checks only 18/24 PDF submit structs; `app/tools/vtracer.go` has zero unit tests; `tests/bot_test.go:164` skips least-privilege verification when engines aren't installed; and `internal/editor`/`internal/video` fail on developer machines with an LGPL `ffmpeg` build lacking `libx264` instead of skipping via `testenv.MissingEngine`.

## Current state

Verified excerpts from the live codebase:

- `internal/spritesheet/build.go:121-127,477-528`:
  ```go
  func lowestFit(skyline []int, w, margin, width int) (int, int, bool) {
  	if w > width-margin {
  		return 0, 0, false
  	}
  	...
  	for x := margin; x+w <= width; x++ {
  		y := 0
  		for i := x; i < x+w; i++ {
  			y = max(y, skyline[i])
  		}
  ```
- `internal/image/compress.go:108-115,484-487`:
  `clamp(o.Effort, 1, 10)` exceeds `webpsave`'s max `6` (`internal/image/image.go:520,556`), and `CompressModeError.Message()` hardcodes `"losslessly ... Use lossy"` even when `e.Mode == "lossy"`.
- `internal/bot/telegram.go:436-445`:
  ```go
  cut := s[:n]
  for cut != "" && !utf8Start(cut[len(cut)-1]) {
  	cut = cut[:len(cut)-1]
  }
  return strings.TrimSpace(cut) + "…"
  ```
- `routes/api_media.go:54`: `media, err := resolveMediaEngines(app, c)` duplicates `c.Media()` already populated during `c.Resolve(app)` (`routes/api_media.go:40`).
- `database/migrations/20261018150000_create_conversions_tables.go:46-52` & `20261018150001_create_files_table.go:30-35`: missing `(user_id, status)`, `(status, updated_at)`, and `(user_id, expires_at)` indexes.
- `internal/pdf/compare.go:71-79,197-243,317-335`: loads `[][]string` for both PDFs, builds `strings.Builder` for entire diff, allocates `[][]int` (32 MiB/page).
- `app/controllers/apiv1/pdf_test.go:158-190`: asserts `len(single)+len(many) != 18`, omitting `SubmitWordToPDF`, `SubmitPowerPointToPDF`, `SubmitExcelToPDF`, `SubmitPDFOCR`, `SubmitPDFForms`, and `SubmitPDFSign`.
- `app/tools/vtracer.go`: zero unit tests in `app/tools/`.
- `tests/bot_test.go:164-175`: calls `testenv.MissingEnginef` when `pipeline.Tool(op.toolName)` is unregistered, silently skipping the least-privilege ability check in CI.
- `internal/editor/engine_test.go:25-75` & `internal/video/video_test.go:22-75`: skip via `testenv.MissingEngine` when `ffmpeg` is missing, but fail with `Unknown encoder 'libx264'` on machines where `ffmpeg` is an LGPL build without `libx264`.

Conventions:

- Migrations follow `database/migrations/<YYYYMMDDHHMMSS>_<name>.go` using vukem's `schema.Table` API (check existing migrations for exact registration pattern).
- Zero new Go dependencies, zero `//nolint`.

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Build & vet | `go build ./... && go vet ./...` | exit 0 |
| Targeted unit tests | `go test -count=1 ./internal/spritesheet/... ./internal/image/... ./internal/bot/... ./internal/pdf/... ./internal/editor/... ./internal/video/... ./app/tools/... ./app/controllers/apiv1/... ./routes/...` | exit 0 (including on machines with LGPL `ffmpeg`!) |
| Cross-cutting tests | `go test -count=1 ./tests/...` | exit 0 (and `TestTheBotsKeyHasNoAbilityItDoesNotUse` runs instead of skipping!) |
| Full local Go suite | `go test -count=1 ./...` | exit 0 |

## Scope

**In scope** (the only files you should modify/create):

- `internal/spritesheet/build.go` and `internal/spritesheet/*_test.go`
- `internal/image/compress.go` and `internal/image/*_test.go`
- `internal/bot/telegram.go` and `internal/bot/*_test.go`
- `routes/api_media.go` and `routes/*_test.go`
- `database/migrations/` (create one new additive index migration file + register it in `database/migrations/migrations.go` if a registry file exists)
- `internal/pdf/compare.go` and `internal/pdf/compare_test.go`
- `app/controllers/apiv1/pdf_test.go`
- `app/tools/vtracer_test.go` (create)
- `tests/bot_test.go`
- `internal/editor/engine_test.go`, `internal/video/video_test.go`, `internal/video/gif_test.go`, `internal/video/bench_test.go`

**Out of scope** (do NOT touch):

- `internal/pdf/{topdf,ocr,text}.go` — owned by Plan `001`.
- `app/tools/pdfkit.go`, `internal/jobs/`, `app/controllers/apiv1/tokens.go` — owned by Plans `001`–`003`.
- Existing published migration files in `database/migrations/` — NEVER edit existing migrations; add a new migration file.

## Git workflow

- Branch: `advisor/008-fix-backend-edge-bugs-db-indexes-and-tests`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `fix(sprite): fix compact packer margins/extrude validation and optimize skyline scan to O(NW)`
  - `fix(image): clamp webpsave effort to 0..6 and fix lossy GIF error message`
  - `fix(bot): preserve valid UTF-8 boundaries and byte caps in Telegram truncate`
  - `perf(api): reuse boot-probed Conversions.Media() and add composite DB indexes`
  - `perf(pdf): stream PDF page comparison with reusable flat uint16 LCS buffer`
  - `test(api): cover all 24 PDF submit structs, vtracer adapter, bot abilities, and LGPL ffmpeg skips`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Fix `spritesheet.Build` compact packer bugs and optimize `lowestFit` to O(W)

1. In `internal/spritesheet/build.go:121-127`: validate `2*opts.Extrude <= opts.Padding` (when `len(frames) > 1` or unconditionally when `Extrude > 0`) and `opts.Extrude <= opts.Margin` so extruded pixels can never overwrite neighboring frames or overflow sheet edges.
2. In `packCompact` & `lowestFit` (`internal/spritesheet/build.go:477-528`):
   - Test placement width against the frame's own width (`frameW`, checking `x + frameW <= width - margin`) rather than `frameW + padding`, so a wide frame with `margin=0, padding=4` fits cleanly without falsely triggering `SheetSizeError`, and right `margin` is always respected.
   - Advance the skyline across `[x, min(x+frameW+padding, width))`.
   - Replace the inner `for i := x; i < x+frameW; i++` loop with an O(W) monotonic-deque sliding-window maximum (preserving exact leftmost-lowest tie-breaking).
3. Add unit tests in `internal/spritesheet/` for wide single frame (`400x10`, `margin=0`, `padding=4`), right margin preservation (`margin=8`, `padding=2`), extrude overlap rejection (`padding=0, margin=4, extrude=4`), and a benchmark confirming fast 4096-wide packing.

**Verify**: `go test -count=1 ./internal/spritesheet/...` → exit 0.

### Step 2: Fix `image-compress` WebP effort clamp, lossy GIF error message, and Telegram `truncate`

1. In `internal/image/compress.go`:
   - Pass the target `Format` into `candidateSuffix` (`:476`) and clamp `o.Effort` to that format's `minEffort..maxEffort` (e.g. `0..6` for WebP, matching `internal/image/image.go:520,556`).
   - In `CompressModeError.Message()` (`:108-115`), branch on `e.Mode`: when `e.Mode == ModeLossy`, say `"%s cannot be compressed lossily here: %s. Use lossless compression instead."` (and keep the lossless message for `ModeLossless`).
2. In `internal/bot/telegram.go:436-445` (`truncate`):
   - Reserve `len("…")` (3 bytes) from `n`; if `n <= len("…")`, handle safely without slicing negative; set `cut := n - len("…")`, back up `for cut > 0 && !utf8.RuneStart(s[cut]) { cut-- }`, and return `strings.TrimSpace(s[:cut]) + "…"`.
3. Add unit tests in `internal/image/` (WebP `effort: 9` clamped to `6`, lossy GIF error text) and `internal/bot/` (multi-byte Portuguese/emoji strings proving `utf8.ValidString(out)` and `len(out) <= n`).

**Verify**: `go test -count=1 ./internal/image/... ./internal/bot/...` → exit 0.

### Step 3: Remove duplicate boot media probe and add composite DB indexes

1. In `routes/api_media.go:54`: replace `media, err := resolveMediaEngines(app, c)` with `media := c.Media()` (after `c.Resolve(app)` at line 40) and delete the temporary `resolveMediaEngines`, `mediaProbeDir`, and `defaultMediaProbeRoot` functions.
2. Inspect `database/migrations/` to match exact naming and registration conventions, then add a new migration creating:
   - `conversions(user_id, status)`
   - `conversions(status, updated_at)`
   - `files(user_id, expires_at)`
   (with reversible `Down` dropping those three indexes).

**Verify**: `go test -count=1 ./routes/... ./internal/quota/... ./internal/jobs/... ./internal/files/... ./tests/...` → exit 0.

### Step 4: Stream `pdf.Compare` and reuse a flat `[]uint16` LCS buffer

1. In `internal/pdf/compare.go`:
   - Stream both extracted text files page-by-page (reading until `\f` form-feed page breaks) instead of loading full `[][]string` for both PDFs at once.
   - Replace `lcsTable` `[][]int` (32 MiB/page) with a single reusable flat `[]uint16` buffer (sized to `(maxDiffLines+1)*(maxDiffLines+1)` max, or dynamically grown up to cap and reused across pages — `uint16` safely holds up to `65535 >> maxDiffLines=2000`).
   - Stream per-page diff output into a temp file inside `req.Dir` (tracking summary counters), then write the Markdown summary header to `req.Output` and `io.Copy` the temp diff body (eliminating the full-document `strings.Builder`).
2. Verify all existing `internal/pdf/compare_test.go` cases produce identical output.

**Verify**: `go test -count=1 ./internal/pdf/...` → exit 0.

### Step 5: Close test gaps (`pdf_test.go`, `vtracer_test.go`, `bot_test.go`, and LGPL `ffmpeg` skips)

1. In `app/controllers/apiv1/pdf_test.go:158-190`: add the 6 missing structs (`SubmitWordToPDF`, `SubmitPowerPointToPDF`, `SubmitExcelToPDF`, `SubmitPDFOCR`, `SubmitPDFForms` to `single`; `SubmitPDFSign` to `many`) and update the count assertion to `24`.
2. Create `app/tools/vtracer_test.go` testing `ImageToSVGOptions.Normalise`, `ValidateOptions`, option tag bounds against `internal/vtracer`, and `ImageToSVG.Run` error classification (`engine.ErrTimeout`, `vtracer.ErrNoOutput`, `*engine.ExitError`).
3. In `tests/bot_test.go:164-175`: read each tool's declared ability from `app/catalog` or route metadata (or construct the tool metadata without requiring live engine binaries) so `TestTheBotsKeyHasNoAbilityItDoesNotUse` executes and asserts least-privilege even on machines without external engines installed.
4. In `internal/editor/engine_test.go` and `internal/video/video_test.go`: check `caps.HasEncoder("libx264")` (or probe `ffmpeg -encoders` once) and call `testenv.MissingEngine(t, "ffmpeg build has no libx264 encoder...")` when absent (still failing when `REQUIRE_ENGINES=1`, because `testenv.MissingEngine` fails when `REQUIRE_ENGINES=1`!).

**Verify**: `go test -count=1 ./...` → exit 0 across the entire repository locally!

## Test plan

- `internal/spritesheet/`: wide-frame compact pack, right margin, extrude overlap refusal.
- `internal/image/`: WebP effort clamping (`7..10 -> 6`), lossy GIF error text.
- `internal/bot/`: UTF-8 validity and byte-length invariant on `truncate` with accented/emoji inputs.
- `app/tools/vtracer_test.go`: option validation & error mapping.
- `app/controllers/apiv1/pdf_test.go`: all 24 PDF submit structs checked.
- `tests/bot_test.go`: least-privilege check passes (not skipped) without engines installed.
- `internal/editor` & `internal/video`: skip cleanly when local `ffmpeg` lacks `libx264` (and still fail when `REQUIRE_ENGINES=1`).
- Verification: `go test -count=1 ./...` → exit 0.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `go build ./... && go vet ./...` exits 0
- [ ] `go test -count=1 ./...` exits 0 locally (including `internal/editor` and `internal/video` without failing on LGPL ffmpeg)
- [ ] `go test -v -count=1 -run TestTheBotsKeyHasNoAbilityItDoesNotUse ./tests` shows `--- PASS:` (not `--- SKIP:`)
- [ ] `Select-String -Path routes/api_media.go -Pattern 'resolveMediaEngines'` returns no matches
- [ ] `Select-String -Path app/controllers/apiv1/pdf_test.go -Pattern '!= 24'` matches
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `008` updated

## STOP conditions

Stop and report back (do not improvise) if:

- `internal/pdf/compare.go`'s streaming refactor changes any formatting/whitespace asserted by existing golden tests in `internal/pdf/compare_test.go` — preserve byte-exact Markdown output.
- Any database migration test in `tests/` fails on PostgreSQL syntax (e.g., index name collision or SQLite vs Postgres DDL divergence).
- Any live code in the in-scope files does not match the "Current state" excerpts.

## Maintenance notes

- New composite indexes in `database/migrations/` benefit both SQLite (desktop/local) and PostgreSQL (production); verify `EXPLAIN` plans in Postgres CI runs if query patterns change in `internal/quota` or `internal/jobs`.
- `go test -count=1 ./...` locally now passes cleanly even with an LGPL `ffmpeg` on PATH, while Docker CI (`REQUIRE_ENGINES=1`) continues enforcing the full GPL `ffmpeg` build.
