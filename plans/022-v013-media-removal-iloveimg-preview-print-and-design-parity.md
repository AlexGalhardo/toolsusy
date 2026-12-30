# Plan 022: v0.13.0 — Media Removal, 9 Pure-Go iLoveIMG Tools, Preview/Print, Unified Design System & Direct Installer Links

## Status

- **Priority**: P1
- **Effort**: L
- **Risk**: LOW
- **Depends on**: `v0.12.0` on `main`, Plan `021`
- **Category**: feature
- **State**: **DONE** (branch `release/v0.13.0`, all Go, Web, Site, FigCraft, and lint checks 100% GREEN on 2026-12-30)

## Summary of Completed Deliverables

1. **Removed Video & Audio, Download Media, and Transcription completely**:
   - Deleted `internal/{ffmpeg,video,audio,downloader,editor,compressor,transcribe}`, `app/catalog/{video,audio,download,edit}.go`, `app/controllers/apiv1/{video,audio,download,transcribe}.go`, `app/controllers/download_pages.go`, `app/tools/{video,audio,download,edit,transcribe}.go`, `bootstrap/transcribe*.go`, corresponding Desktop/Web/Bot/Dockerfile/license code and tests.
   - Updated `MaxAbilitiesPerKey` to `13` in `app/controllers/apiv1/tokens.go`.
2. **Implemented 9 Pure-Go iLoveIMG Tools (`internal/imagelab/`, 0 new Go deps, 40 MP header guard)**:
   - `image-resize`, `image-crop`, `image-rotate`, `image-watermark`, `image-meme`, `image-blur`, `image-adjust`, `image-upscale`, `image-remove-bg`.
   - Total catalog: **59 tools** (41 pipeline + 18 browser/desktop).
   - Regenerated `internal/toolkit/tools.json`, `clients/apiclient/client.go`, `clients/typescript/client.ts`.
3. **Inline Image & PDF Preview + Direct Print (Web + Desktop MyGo)**:
   - Web: `resources/js/components/MediaPreview.tsx`, `resources/js/lib/print.ts`, wired into `ConversionQueue.tsx` and `ToolForm.tsx`.
   - Desktop MyGo: `internal/desktopui/preview_print.go` + `cmd/desktop/print.go` (using `TOOLSUSY_PRINT_FILE` env var — zero `gosec` G204 and passes `TestOnlyTheRunnerStartsEngines`).
4. **Unified Design System with DoClip + FigCraft `design/v1/`**:
   - Sidebar `<hr/>` Ecosystem links: **DoClip** (`https://alexgalhardo.github.io/doclip/`) and **Stuarty** (`https://stuarty.com/`).
   - Single-row Theme Toggle matching DoClip.
   - **Go Back** button left of every page title (`GoBackButton.tsx` on Web, `navHistory` on Desktop).
   - Removed Error Reports cards from Settings/Account; added exclusive sidebar footer link **Report Bug** (`/report-bug` + `RouteReportBug`) with auto-report toggle, view & copy all sanitized logs, optional GitHub PAT, and direct link to `https://github.com/AlexGalhardo/toolsusy/issues`.
   - Updated `design/v1/` (`catalog.json`, `lucide.json` with 118 icons, `shell.py`, `screens_*.py`, `build.py`), removed old media screens, added `59-report-bug` dark+light -> `python build.py check` (`91 frames, 0 layout problems`), `screens` (`48 frames, 0 problems`), `overview` ALL PASS.
5. **Landing Page (`site/`) Direct Versioned Installer Links & CI/Workflow Guards**:
   - `site/lib/latest-release.ts` reads root `package.json` version and exports direct `/releases/download/vX.Y.Z/toolsusy-X-Y-Z-<os>` URLs (`.exe`, `.dmg`, `.AppImage`), never `/releases/latest`.
   - `site/src/components/Landing.astro` uses direct URLs with `download` attribute.
   - `site/scripts/check-built.ts` (`installerLinkProblems`) + `site/scripts/latest-release.test.ts` + `site/scripts/check-built.test.ts` enforce direct links on every build.
   - Updated `.github/workflows/site.yml`, `.github/workflows/release.yml`, `.agents/skills/toolsusy-release/SKILL.md`, `.agents/rules/changelog.md`, `.agents/rules/ci.md`.

## Verification Evidence (2026-12-30)

- `go test -race -count=1 ./app/... ./bootstrap/... ./cmd/bot/... ./internal/... ./routes/... ./tests/...` -> 100% PASS
- `go vet ./...` -> exit 0
- `golangci-lint run ./...` -> **0 issues**
- `bun run check` (`tsc`, 170/170 tests, `markdownlint`) & `bun run build` -> exit 0
- `site/`: 18/18 unit tests PASS, `bun run build` (136 pages) exit 0, `bun run check:built` (`456 files, 0 problems`) exit 0.
