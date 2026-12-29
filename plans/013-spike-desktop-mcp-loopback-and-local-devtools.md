# Plan 013: Spike — Zero-setup Desktop↔MCP connectivity with scoped keys & native CLI/MCP execution of the 17 offline dev tools

> **Executor instructions**: This is a **design & spike plan** (direction
> category), NOT a build-everything plan. Investigate, prototype behind a
> minimal scope, define the exact contracts, and surface open product
> decisions before committing to full production rollout. Follow each step,
> run every verification command, and stop at any STOP condition. Update
> `plans/README.md` when done.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- internal/desktopui/assistants.go internal/desktopui/store.go internal/desktopui/view_pages.go internal/mcp/mcp.go internal/cli/cli.go internal/toolkit/runner.go`
> Compare against live code before starting; Plan `012` must land first so
> `internal/devtools/dataconvert` is available without MyGo.

## Status

- **Priority**: P3
- **Effort**: M
- **Risk**: MED
- **Depends on**: plans/012-decompose-desktopui-state-and-extract-dataconvert.md
- **Category**: direction
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

Two major, repo-grounded product asymmetries currently hold back Toolsusy's flagship "for you and for your AI agents" promise:
1. **Desktop ↔ MCP disconnect**: The native Desktop app ships an **Agents** screen (`internal/desktopui/assistants.go`, `view_pages.go`) that mints an API key into local SQLite and generates Claude Desktop / Claude Code / Cursor / Gemini CLI snippets, yet `cmd/desktop` opens no HTTP listener (`store.go:190`, port `0`) while `toolsusy mcp` calls `TOOLSUSY_URL` (`http://localhost:3000`). Users cannot connect an AI assistant to their Desktop app without separately running `cmd/app serve`, and `CreateMCPKey` mints `abilities.All()` instead of user-scoped abilities.
2. **56 tools on Web/Desktop vs 39 on CLI/MCP**: `internal/mcp/mcp.go:84-92,220-225` and `internal/cli/cli.go` list all 17 offline developer/Brazil/LLM tools (`toolkit.Browser`) and then reject every call with `browser_only` — even though `internal/devtools/` (plus `internal/devtools/dataconvert` from Plan `012`) already implements all 17 tools in pure Go with zero external engine dependencies.

## Current state

Verified evidence from the live codebase:

- `internal/desktopui/assistants.go:36-55`: `CreateMCPKey` mints a 90-day key with `abilities.All()` into the desktop SQLite database.
- `internal/desktopui/store.go:190`: `cmd/desktop` boots vukem in local mode with port `0` (no HTTP listener). `internal/desktop/claim.go` already manages loopback IPC/discovery files inside `DataDir`.
- `internal/toolkit/runner.go:25-27` & `internal/mcp/mcp.go:5-7,220-225`: `toolsusy mcp` reads `TOOLSUSY_URL` + `TOOLSUSY_API_KEY` and rejects `toolkit.Browser` tools with `browser_only`.
- `internal/devtools/` + `internal/devtools/dataconvert` (after Plan `012`): pure-Go implementations of all 17 offline tools (`json-format`, `json-schema`, `data-convert`, `diff`, `hash`, `password`, `uuid`, `base64`, `jwt-decode`, `cpf-cnpj`, `fake-person`, `cep-lookup`, `cnpj-lookup`, `token-count`, `llm-clean`, `llm-cost`, `chat-template`).

Design constraints (from `AGENTS.md` & `.agents/rules/`):

- Secure by default, fail closed: any local HTTP listener in Desktop must be explicitly opt-in (off by default), bind strictly to `127.0.0.1:<ephemeral-port>`, reject requests with a non-empty `Origin` header, and require a valid scoped API key (never unauthenticated).
- Never make surprise outbound network calls from MCP: `cep-lookup` and `cnpj-lookup` talk to ViaCEP/BrasilAPI and must remain opt-in (e.g. gated behind an explicit `--allow-network` flag or kept offline-disabled by default in MCP).
- Zero new Go dependencies.

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Build & vet | `go build ./... && go vet ./...` | exit 0 |
| Toolkit, CLI & MCP tests | `go test -count=1 ./internal/devtools/... ./internal/toolkit/... ./internal/mcp/... ./internal/cli/... ./internal/desktopui/...` | exit 0 |

## Scope

**In scope** (spike & design deliverables):

- `docs/desktop-mcp-and-local-devtools.md` (create): concise engineering design doc recording Option A vs Option B tradeoffs, security invariants, loopback discovery format, ability-scoping UI, and CLI/MCP local-tool JSON schemas & network-lookup policy.
- Small, verified vertical prototype (behind explicit opt-in or unit tests):
  - Ability-family selector in `internal/desktopui/assistants.go` (`CreateMCPKey(ctx, selectedAbilities)`) + `view_pages.go` (defaulting to tool families only, excluding `tokens:manage` and `video:download` unless checked).
  - Local `devtools` dispatch prototype in `internal/toolkit/` + `internal/mcp/` for 2–3 representative pure-Go tools (`json-format`, `data-convert`, `token-count`) proving stdin/JSON-argument schema design, binary size delta on `cmd/toolsusy`, and zero-server offline MCP execution.

**Out of scope** (do NOT implement in this spike):

- Shipping all 17 tools or enabling a default-on HTTP listener in `cmd/desktop` without maintainer sign-off on the design doc.
- Regenerating production site docs or modifying `/api/v1` public web endpoints (keep changes additive/internal until design sign-off).

## Git workflow

- Branch: `advisor/013-spike-desktop-mcp-loopback-and-local-devtools`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `docs(docs): add design spike for Desktop loopback MCP and local CLI/MCP devtools`
  - `feat(ui): allow scoping desktop Agents API keys by ability family`
  - `feat(api): prototype local pure-Go execution for offline devtools in toolkit and MCP`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Author the design doc (`docs/desktop-mcp-and-local-devtools.md`)

Document concrete answers (facts vs tradeoffs, matching the rigor of `docs/mobile-feasibility.md`) for:
1. **Desktop ↔ MCP transport**: compare **Option A** (opt-in `127.0.0.1:0` loopback HTTP API inside `cmd/desktop` writing a `0600` discovery file `desktop-api.json` in `DataDir` that `toolkit.ConfigFromEnv` reads when `TOOLSUSY_URL` is unset, rejecting any `Origin` header) vs **Option B** (`toolsusy --local` opening SQLite directly, noting SQLite write-lock contention when Desktop is open and binary size/duplication cost). Recommend Option A with explicit security controls and opt-in toggle in Settings/Agents.
2. **Scoped Desktop API keys**: map the 16/17 `abilities` into human-friendly ability-family checkboxes on the Agents screen (Documents/PDF, Images, Video & Audio, Archives, Transcription, Downloader), always excluding `tokens:manage`.
3. **Local CLI/MCP execution of the 17 offline tools**: define the `toolkit.Local` runner interface, exact JSON input/output schemas for text tools (input string or file path capped at 2 MiB; streaming file hash for `hash`), CLI flags (`--input` / stdin), and explicit policy for the 2 network-lookup tools (`cep-lookup`, `cnpj-lookup` — disabled by default in MCP unless `--allow-network`).
4. **Open questions for the maintainer** (explicit go/no-go checklist).

**Verify**: `bun run lint:md` → exit 0 (new doc passes markdownlint cleanly).

### Step 2: Implement scoped ability selection on Desktop Agents (`assistants.go` + `view_pages.go`)

1. Update `Backend.CreateMCPKey(ctx context.Context, granted []string) (string, error)` in `internal/desktopui/assistants.go` to accept a non-empty slice of validated abilities (rejecting unknown abilities and never minting `abilities.TokensManage` automatically).
2. Add ability-family toggles in `internal/desktopui/view_pages.go` (Agents screen) with a sensible default set (core conversion abilities, excluding destructive/privileged abilities) and localized labels in `i18n_{en,ptbr,es}.go`.
3. Add tests in `internal/desktopui/` confirming the minted key carries only the selected abilities and refuses empty selection.

**Verify**: `go test -count=1 ./internal/desktopui/...` → exit 0.

### Step 3: Prototype local pure-Go execution for 3 representative tools (`json-format`, `data-convert`, `token-count`) in `toolkit` + `mcp`

1. Add a minimal `LocalTool` dispatcher in `internal/toolkit/` backed by `internal/devtools` and `internal/devtools/dataconvert` for `json-format`, `data-convert`, and `token-count` (keeping the remaining 14 `Browser` tools returning `browser_only` until the maintainer approves full rollout).
2. Wire `internal/mcp/mcp.go` to execute registered `LocalTool` entries offline without requiring `TOOLSUSY_API_KEY` or `TOOLSUSY_URL` (and still enforcing the 2 MiB input cap).
3. Measure the exact binary size delta of `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" ./cmd/toolsusy` before vs after, and record it in `docs/desktop-mcp-and-local-devtools.md`.
4. Add unit tests in `internal/mcp/` proving `tools/call` for `json-format`, `data-convert`, and `token-count` succeeds completely offline with no server and no API key, while rejecting >2 MiB inputs cleanly.

**Verify**: `go test -count=1 ./internal/devtools/... ./internal/toolkit/... ./internal/mcp/... ./internal/cli/...` → exit 0.

## Test plan

- `internal/desktopui/`: `CreateMCPKey` mints only selected abilities, rejects empty/unknown abilities, and i18n parity holds.
- `internal/mcp/`: offline `tools/call` tests for `json-format`, `data-convert`, and `token-count` (happy path, invalid input, >2 MiB input cap).
- `bun run lint:md`: `docs/desktop-mcp-and-local-devtools.md` passes markdownlint.
- Verification: `go test -count=1 ./internal/devtools/... ./internal/toolkit/... ./internal/mcp/... ./internal/cli/... ./internal/desktopui/... && bun run lint:md` → all pass.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `docs/desktop-mcp-and-local-devtools.md` exists, records binary size measurements, and passes `bun run lint:md`
- [ ] `go build ./... && go vet ./...` exits 0
- [ ] `go test -count=1 ./internal/devtools/... ./internal/toolkit/... ./internal/mcp/... ./internal/cli/... ./internal/desktopui/...` exits 0
- [ ] `Select-String -Path internal/desktopui/assistants.go -Pattern 'abilities\.All\(\)'` returns no matches inside `CreateMCPKey`
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `013` updated

## STOP conditions

Stop and report back (do not improvise) if:

- Importing `internal/devtools` / `internal/devtools/dataconvert` into `cmd/toolsusy` accidentally pulls in `vukem` or `mygo` transitive dependencies (check with `go list -deps ./cmd/toolsusy | Select-String 'mygo|vukem'`).
- Existing `internal/mcp/` or `tests/` tests explicitly assert that `json-format`, `data-convert`, or `token-count` MUST return `browser_only` — update only after confirming the new contract in the design doc.
- Plan `012` has not landed yet (`internal/devtools/dataconvert` does not exist).

## Maintenance notes

- Once the maintainer reviews `docs/desktop-mcp-and-local-devtools.md` and approves the open questions, split full rollout into two clean follow-up plans: (1) opt-in loopback API + `desktop-api.json` discovery in `cmd/desktop` & `internal/toolkit`, and (2) remaining 14 pure-Go tools in `internal/toolkit`/`mcp`/`cli` + regenerating `site/content/generated/mcp/`.
