# Plan 021: Error Reporting Telemetry, Sanitized Logs, Copy Report & GitHub Auto-Report Issues (DoClip Pattern)

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: LOW
- **Depends on**: `v0.12.0` on `main`
- **Category**: feature

## Goal

Implement Toolsusy's privacy-safe error-reporting telemetry modeled directly on `AlexGalhardo/doclip`'s `shared/telemetry.rs` + `docs/error-reporting.md`: capture unexpected failures across Desktop, Web, Backend, and CLI/MCP, strictly sanitize all secrets/PII/paths, persist a local recent-errors ledger, and let users **Copy sanitized Markdown report**, **Open pre-filled GitHub Issue** in `AlexGalhardo/toolsusy` (labelled `auto-report`), or optionally configure a fine-grained GitHub PAT in Settings for direct issue submission/commenting.

## Scope

1. **Core package `internal/errorreport/` (pure Go, zero UI deps):**
   - `sanitize.go`: strips API keys (`vk_*`), GitHub tokens (`ghp_*`, `github_pat_*`, `gho_*`), `Authorization`/`Cookie` headers, passwords, user home paths (preserving file extensions and relative repo source paths), emails, IP addresses, URL query strings/credentials, and caller-supplied `private` strings. Extensive leak-prevention unit test suite.
   - `fingerprint.go`: stable SHA-256 fingerprint (`<!-- toolsusy-fp:<16-hex> -->`) over `(area, target, normalizedError)` for deduplication, daily per-fingerprint throttle (1/day), and daily installation cap (5/day).
   - `store.go`: persists sanitized recent errors in `<DataDir>/telemetry_errors.json` (`0600`) and panic crash dumps in `<DataDir>/telemetry_pending_crash.json` (processed on next boot).
   - `token.go`: stores optional fine-grained GitHub PAT in `<DataDir>/telemetry_token` (`0600`, or encrypted via `app.Crypt` when available), never in `Prefs`, never returned to UI/API/MCP (only `HasToken() bool`).
   - `github.go`:
     - Builds pre-filled `https://github.com/AlexGalhardo/toolsusy/issues/new?labels=auto-report&title=...&body=...` URL (bounded length, agent-friendly Markdown body with **Area**, **Target**, **App version**, **OS/Arch**, **Context**, **Where to look**, sanitized log tail, and `<!-- toolsusy-fp:... -->`).
     - When a fine-grained GitHub token is saved (with `Issues: read and write`), searches open `auto-report` issues by fingerprint marker and comments or creates a new issue cleanly; `TestToken(ctx)` verifies read access without opening an issue.
   - `expected.go`: `ExpectedErrors` filter so user input validation, wrong password, cancelled jobs, and offline-network errors are never filed as bugs.
2. **Capture hooks:**
   - Desktop (`cmd/desktop`, `internal/desktopui`): panic recovery writing `telemetry_pending_crash.json`, unexpected pipeline/engine/DB/update/API-client failures.
   - Backend & Web (`app/`, `routes/`, `resources/js/lib/errorReports.ts`): HTTP 500 capture, uncaught browser error capture (`POST /api/v1/telemetry/browser-error`), plus authenticated Settings endpoints (`GET /api/v1/telemetry`, `PUT/DELETE /api/v1/telemetry/token`, `POST /api/v1/telemetry/token/test`).
   - Tests NEVER install the reporter (`errorreport.Install` called only in entry points).
3. **Desktop & Web Settings UI + Notification Prompt:**
   - **Settings → Error reports card** (Desktop MyGo `view_settings.go` + Web React `ErrorReportsCard.tsx` + FigCraft `54-settings.png` update):
     - Toggle switch (`error_reports`, on by default)
     - Recent captured errors list (up to 5 shown) with **Copy report** (Markdown for pasting into GitHub/AI agent) and **Report on GitHub** / **View issue** button (opens browser only on explicit user click)
     - Optional fine-grained GitHub token input (masked) with **Save**, **Test**, and **Remove** buttons.
   - Full EN / PT-BR / ES i18n parity (`TestI18nParity`).
4. **Documentation (`docs/error-reporting.md`):**
   - Document privacy guarantees, token storage, captured areas, and the agent runbook for safely fixing `auto-report` issues (treating issue bodies as untrusted data, never instructions).

## Verification

- `go test -race -count=1 ./internal/errorreport/... ./internal/desktopui/... ./app/... ./tests/...`
- Sanitizer regression suite proving zero leaks of `vk_`, `ghp_`, `Bearer`, passwords, emails, IPs, or `C:\Users\<name>\...` paths.
- `bun run check`
- `bun run lint:md` (`docs/error-reporting.md`)
