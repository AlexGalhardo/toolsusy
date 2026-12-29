# Plan 014: Core pure-Go API client engine for REST, GraphQL, JSON-RPC 2.0, and cURL

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: LOW
- **Depends on**: `release/v0.12.0` merged to `main`
- **Category**: feature

## Goal

Create a UI-free, stdlib-first package `internal/apiclientlab/` that executes **REST**, **GraphQL**, and **JSON-RPC 2.0** requests with detailed timing telemetry, response formatting, auth helpers, and cURL import/export.

## Scope

- `internal/apiclientlab/` (new package — zero `mygo` or `vukem` imports so `cmd/desktop`, `cmd/app`, and `cmd/toolsusy` can share it cleanly)
  - `types.go` — `Protocol` (`rest`, `graphql`, `jsonrpc`), `Request`, `AuthConfig` (`none`, `bearer`, `basic`, `apikey`), `Body`, `Response`, `Timing` (`dns_ms`, `tcp_ms`, `tls_ms`, `ttfb_ms`, `total_ms`), `Limits` (max response bytes default 10 MiB, timeout default 30s, max redirects default 10).
  - `rest.go` — HTTP/1.1 & HTTP/2 executor using `httptrace.ClientTrace` for phase timings, query param serialization, `application/json`, `text/plain`, `application/x-www-form-urlencoded`, `multipart/form-data` (file paths), cookie jar toggle, redirect toggle, and optional TLS verify toggle (Desktop/CLI only; forbidden in hosted Web mode).
  - `graphql.go` — GraphQL request builder (`query`, `operationName`, `variables` JSON validation via `internal/devtools`), plus `Introspect(ctx, endpoint, headers)` running standard `__schema` introspection query and returning a normalized schema tree (Query / Mutation / Subscription fields, arg types, doc descriptions, input types) for minimalist Apollo Sandbox-style exploration.
  - `jsonrpc.go` — JSON-RPC 2.0 builder & validator supporting single and batch payloads, auto-incrementing/UUID request IDs, notification mode (no `id`), strict JSON-RPC error code decoding (`-32700`..`-32603` + custom server errors), and ready-made presets (e.g. MCP `initialize` / `tools/list` / `tools/call`).
  - `curl.go` — Minimalist cURL parser (`curl -X`, `-H`, `-d`/`--data-raw`/`--data-binary`, `-u`, `-A`, `-F`, `-L`, `-k`, URL) and clean POSIX/PowerShell cURL command generator (masking secrets optionally).
  - `vars.go` — Deterministic `{{variable}}` template resolver for URL, headers, query params, auth fields, and body (reporting unresolved variable names without leaking secret values).
  - `*_test.go` — Comprehensive `httptest.NewServer` / `httptest.NewTLSServer` unit tests including `-race`, oversized response cap, redirect cap, GraphQL introspection parsing, JSON-RPC batch/error handling, and cURL round-trip tests.

## Verification

- `go test -race -count=1 ./internal/apiclientlab/...`
- `golangci-lint run ./internal/apiclientlab/...`
- `go list -deps ./internal/apiclientlab` confirms zero `mygo` and zero `vukem` imports.
