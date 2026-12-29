# Plan 020: Rich History — Date/Time, Actor Attribution (Human / Agent / RPA), Copy/Open Link, and Run Telemetry

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: LOW
- **Depends on**: Plans 014, 016 (shares history model with conversions & API client runs)
- **Category**: feature

## Goal

Upgrade Toolsusy's History view (Desktop MyGo `store_history.go` / `view_pages.go`, Backend `conversions` / `api_history`, and Web History/Account UI) so users always see **when** an action ran (exact date & time + relative time), **who** executed it (**Human**, **Agent**, or **RPA / CLI**), **source/target URLs with Copy Link + Open Site buttons**, and actionable run telemetry (duration, size delta, status, and error details).

## Scope

1. **Data model & migration (`database/migrations/`, `internal/desktopui/store_history.go`, `internal/jobs/`):**
   - Persist `actor_kind` (`"human"`, `"agent"`, `"rpa"`, `"cli"`, `"bot"`), `actor_label` (e.g. `"Desktop"`, `"Web"`, `"MCP · desktop-mcp"`, `"RPA"`, `"CLI"`), `source_url` (validated `http://`/`https://` URL for `video-download`, API Client requests, or web lookups), `duration_ms`, and `bytes_in` / `bytes_out` on history entries (both SQLite desktop `history` table via safe `ALTER TABLE ... ADD COLUMN` migration check and backend `conversions` / `api_history` tables).
   - Propagate actor attribution cleanly:
     - Desktop interactive runs → `human` (`Desktop`), or `rpa` (`RPA`) when running under RPA mode (`rpa/` sets actor header/flag).
     - Web session runs → `human` (`Web`).
     - API key / MCP / CLI / Bot runs → `agent` (when `X-Toolsusy-Actor: agent` or MCP key/token name matches `mcp`/`agent`), `cli` (`X-Toolsusy-Actor: cli`), or `bot` (`telegram-bot`), defaulting API-key calls to `agent` with the token's label.
2. **Desktop History UI (`internal/desktopui/view_pages.go`, `i18n_{en,ptbr,es}.go`):**
   - Display **exact localized date & time** (e.g. `2026-12-29 15:28:14` + relative hint `2m ago`) in tabular monospace.
   - Display **Actor badge** with icon + label (`Human`, `Agent`, `RPA`, `CLI`) and add an **Actor filter** alongside Status (`All | Done | Failed`) and Search.
   - When `source_url` is present (and validated `http://` or `https://`): render clickable **Copy link** button (writes to clipboard with toast/feedback) and **Open link** button (`a.host.OpenURL(url)` — strictly refuses non-`http(s)` schemes!).
   - Display **duration** (`1.4 s`), **size delta** (`12.4 MB → 3.1 MB · -75%`), **tool/protocol badge**, **Open output folder**, and **Re-run / Inspect** actions.
   - Full EN / PT-BR / ES i18n parity (`TestI18nParity`) and `ui.NewTester` hygiene tests (`checkHygiene`).
3. **Web History UI (`resources/js/`):**
   - Mirror date/time, actor badge, duration, size savings, and `http(s)`-validated Copy Link + Open Site (`target="_blank" rel="noopener noreferrer"`) controls in the Web conversion/API history table.
4. **FigCraft Design (`design/v1/screens_pages.py` — `50-queue-history.png`):**
   - Update screen `50-queue-history` (Dark + Light + monitors) to showcase exact Date & Time, Actor badges (`Human`, `Agent`, `RPA`), Copy Link + Open Site buttons, duration, and size delta for owner review before coding.

## Verification

- `go test -race -count=1 ./internal/desktopui/... ./internal/jobs/... ./app/... ./tests/...`
- Verify non-`http(s)` URLs (e.g. `javascript:`, `file://`) never enable Open Link.
- `bun run check`
- `python v1/build.py check` (0 layout problems on updated `50-queue-history`).
