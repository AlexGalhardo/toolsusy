# Plan 019: CLI commands, Collection Runner, Opt-in MCP Support, and Documentation

## Status

- **Priority**: P2
- **Effort**: M
- **Risk**: LOW
- **Depends on**: Plans 015, 016, 017, 018
- **Category**: dx

## Goal

Expose the new API Client engine through `cmd/toolsusy` CLI (including a CI-friendly collection runner), design opt-in MCP support, regenerate OpenAPI/clients/site docs, and add user documentation.

## Scope

1. **CLI subcommands (`internal/cli/`):**
   - `toolsusy http <METHOD> <URL> [-H k:v] [-d body] [--bearer ...]` (formatted JSON + timing summary + `--json` output mode)
   - `toolsusy graphql <URL> --query <file|string> [--vars <json>] [--introspect]`
   - `toolsusy jsonrpc <URL> <method> [--params <json>]`
   - `toolsusy grpc <HOST:PORT> <service/method> [-d <json>] [--proto <file>] [--plaintext]`
   - `toolsusy collection run <collection.json> [--env <env.json>] [--bail]` — lightweight Newman-like runner for CI pipelines with exit code != 0 on failed status assertions.
2. **Opt-in MCP tools (explicitly gated behind `--allow-network`):**
   - Keep outbound HTTP/GraphQL/JSON-RPC/gRPC calls disabled by default in `toolsusy mcp` (matching Plan 013's security policy) and allow only when launched with `--allow-network` (and optional `--allow-hosts` allowlist).
3. **Brand, Screenshots, Catalog, OpenAPI, Clients & Docs Site:**
   - Fix `assets/brand/logo-dark-theme.png` (and source SVG) so the "Toolsusy" wordmark beside the Suzy icon is crisp white (`#FFFFFF`) on GitHub Dark Mode (`README.md`).
   - Update ALL `design/v1/` FigCraft mockups (syncing `v0.12.0` details + adding `v0.13.0` API Client screens `60`–`65`) and refresh ALL desktop screenshots in `site/public/screens/desktop-*.webp` and `README.md` (including the landing page!).
   - Regenerate `internal/toolkit/tools.json`, `clients/apiclient/client.go`, `clients/typescript/client.ts`, `site/generated/openapi.json`, and `site/content/generated/{api,mcp}/`.
   - Add user guide `site/content/docs/en/guide/api-client.mdx` covering REST, GraphQL introspection, JSON-RPC, gRPC, WebSocket/SSE, Environments, and cURL/Postman/OpenAPI import.
   - Update `site/content/last-updated.json` and run full `site/` checks (`lint`, `typecheck`, `check:mdx`, `reference:check`, `test:scripts`, `test:site`, `check:last-updated`, `build`, `check:built`).

4. **Dependency Freshness Bump & Permanent Release Rule/Workflow:**
   - Check and bump all direct dependencies to their latest stable versions across `go.mod`, root `package.json` / `bun.lock`, `site/package.json` / `site/bun.lock`, `Dockerfile` base images (refreshing `@sha256` digests), and GitHub Actions commit SHAs (keeping `typescript` in `site/` compatible with `typescript-eslint` and `mygo` pinned to latest compatible release).
   - Codify this dependency-freshness check permanently in `.agents/rules/ci.md` (or `.agents/rules/dependencies.md`), `.agents/skills/toolsusy-release/SKILL.md`, and `.github/workflows/ci.yml` / `release.yml` (advisory or release preflight step) so every future agent and release verifies latest stable dependencies before cutting a release.

## Verification

- `go test -race -count=1 ./...`
- `golangci-lint run ./...`
- `bun run check && bun run build`
- Full `site/` verification suite exits 0.
