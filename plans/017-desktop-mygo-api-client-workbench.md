# Plan 017: Native MyGo Desktop API Client Workbench

## Status

- **Priority**: P1
- **Effort**: L
- **Risk**: MED
- **Depends on**: Plans 014, 015, 016
- **Category**: ui

## Goal

Ship a fast, minimalist, distraction-free **API Client** workbench inside `internal/desktopui/` following the modular sub-state pattern established in Plan 012 (`state_apiclient.go`, `view_apiclient.go`, `view_apiclient_graphql.go`, `view_apiclient_stream.go`).

## Design Principles (Minimalist — No Postman Bloat)

- **3-pane layout** matching Toolsusy's calm engineering aesthetic (`DESIGN.md`):
  1. **Left drawer/pane (collapsible):** Collections tree, History tab, Environment selector (`No Env`, `Local`, `Staging`, `Prod` + quick Edit Environment modal), and `+ Import (cURL / Postman / OpenAPI)` button.
  2. **Top-right Request Composer:**
     - Protocol pill switcher: `REST` | `GraphQL` | `JSON-RPC` | `gRPC` | `WS / SSE`.
     - Method + URL bar with `{{var}}` hover/hint + **Send / Cancel** button (and **Copy as cURL**).
     - Clean sub-tabs: `Params` / `Headers` / `Auth` / `Body` (or `Query + Variables + Schema` for GraphQL; `Service + Method + Metadata + Message` for gRPC).
  3. **Bottom-right Response Inspector:**
     - Status badge (`200 OK` / gRPC `OK` / `Connected`), phase timing pill (`142 ms · 4.2 KB`), and `Pretty` / `Raw` / `Headers` / `Trailers` / `Timings` tabs.
     - Pretty-printed JSON/XML via `internal/devtools/dataconvert` with **16 KB UI preview cap** + full-body **Copy** / **Save to file** (matching Plan 009's non-blocking rule!).
     - Live scrolling message log for WebSocket / SSE / gRPC server-streaming with Pause / Clear / Filter / Export.
- **Full reactive hygiene & off-thread execution:**
  - All network I/O, introspection, and response formatting run inside `a.run(...)` with cancellable contexts (`cancelActive()` on `endSession()` and `reset()` on sign-out).
  - Zero `tt.Untracked()` issues; all UI strings localized across `i18n_en.go`, `i18n_ptbr.go`, and `i18n_es.go` (`TestI18nParity`).

## Verification

- `go test -race -count=1 ./internal/desktopui/...` (including headless `ui.NewTester` tests for REST, GraphQL introspection, JSON-RPC, gRPC, SSE/WS, Environment `{{var}}`, and `checkHygiene`).
- `CGO_ENABLED=0 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop`
- `golangci-lint run ./internal/desktopui/...`
