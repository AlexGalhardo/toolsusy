# Desktop ↔ MCP Connectivity and Local Offline Devtools (Design Spike)

Date: 2026-12-29. Status: Spike & design proposal (Plan 013).

Statements are marked as **Fact** (verified in live source code or measured locally), **Inference** (reasoning from facts), or **Opinion** (recommended engineering direction).

## Summary

Toolsusy currently has two product gaps in its "for you and for your AI agents" workflow:

1. **Desktop ↔ MCP disconnect (Fact):** `cmd/desktop` boots Vukem in local SQLite mode with port `0` (`internal/desktopui/store.go`), opening no HTTP listener, while `toolsusy mcp` sends every pipeline tool call over HTTP to `TOOLSUSY_URL` (default `http://localhost:3000`, `internal/toolkit/runner.go`). A user running only the native desktop app cannot connect Claude Desktop, Claude Code, Cursor, or Gemini CLI without separately starting `cmd/app serve`.
2. **56 tools on Web/Desktop vs 39 on CLI/MCP (Fact):** `internal/mcp` lists all 56 catalog tools in `tools/list`, but previously rejected all 17 offline developer, Brazil, and LLM tools (`toolkit.Browser`) with `browser_only`, even though pure-Go implementations already exist in `internal/devtools` and `internal/devtools/dataconvert`.

This spike records the architecture, security invariants, binary-size measurement, and prototype results for:

- **Opt-in loopback HTTP API** in `cmd/desktop` with a `0600` discovery file (recommended over direct SQLite sharing).
- **Scoped Desktop API keys** grouped by ability family (implemented in `internal/desktopui/assistants.go`, excluding `tokens:manage`, `pdf:security`, and `video:download` by default).
- **Local pure-Go execution of offline devtools** in `internal/toolkit` and `internal/mcp` (prototyped for `json-format`, `data-convert`, and `token-count`, adding **+694.5 KiB** to `cmd/toolsusy` with zero `mygo` or `vukem` transitive dependencies).

---

## 1. Desktop ↔ MCP Transport

### Option A (Recommended — Opinion): Opt-in `127.0.0.1:0` loopback HTTP API + discovery file

When the user explicitly enables **"Allow local MCP connections"** in Desktop Settings or the Agents screen (off by default):

1. `cmd/desktop` binds a loopback-only HTTP listener on `127.0.0.1:0` (ephemeral OS-assigned port, never `0.0.0.0`).
2. It writes a `0600` discovery file `<DataDir>/desktop-api.json` atomically (write temp + rename) containing:

   ```json
   {
     "url": "http://127.0.0.1:54321",
     "pid": 12345,
     "version": "0.12.0",
     "started_at": "2026-12-29T15:00:00Z"
   }
   ```

   On clean shutdown (`Backend.Close`), `cmd/desktop` removes `desktop-api.json`.
3. When `TOOLSUSY_URL` is unset, `toolkit.ConfigFromEnv` checks `<DataDir>/desktop-api.json`, verifies the URL host is strictly `127.0.0.1`, verifies the PID is alive (reusing `internal/desktop` liveness checks), and falls back to `http://localhost:3000` if absent or stale.
4. Every request still passes through the standard `/api/v1` + `/uploads/tus/` stack:
   - Requires a valid `Authorization: Bearer <vk_...>` scoped API key (never unauthenticated).
   - Rejects any request carrying a non-empty `Origin` header (`403 Forbidden`) to block browser CSRF / DNS-rebinding pages from hitting the loopback port.
   - Shares the desktop process's single SQLite writer, conversion pipeline, quotas, and secret scrubbing (`conversions.options = '{}'`), avoiding cross-process DB contention.

### Option B (Rejected — Opinion): `toolsusy --local` opening desktop SQLite directly

Allowing `toolsusy mcp` to open `<DataDir>/toolsusy.db` and run engines in-process has three verified downsides:

- **SQLite write-lock contention (Fact):** Desktop runs a background conversion worker and history writer against `toolsusy.db`; concurrent writes from an external `toolsusy mcp` process increase `SQLITE_BUSY` risk across OSes.
- **Binary bloat and dependency coupling (Fact):** `cmd/toolsusy` currently builds at **7.31–7.98 MiB** with zero `vukem`, `modernc.org/sqlite`, or `mygo` imports. Embedding the database, ORM, queue, and engine runners would roughly double/triple the CLI binary size and duplicate migration lifecycle logic.
- **Permission boundary erosion (Inference):** A process with direct DB read/write access bypasses API key ability enforcement unless every code path re-implements token verification in-process.

### Tradeoff Matrix

| Criterion | Option A: Opt-in loopback API | Option B: Direct SQLite `--local` |
| --- | --- | --- |
| Works while Desktop is open | Yes (single SQLite writer) | Risk of `SQLITE_BUSY` locks |
| Works while Desktop is closed | No (requires Desktop or `cmd/app serve`) | Yes |
| Enforces scoped API keys | Yes (reuses `/api/v1` middleware) | Must re-implement locally |
| `cmd/toolsusy` binary impact | Minimal (~5 KiB discovery reader) | Large (+SQLite/Vukem/engines) |
| Browser/CSRF attack surface | Mitigated (`127.0.0.1`, opt-in, Bearer key, reject `Origin`) | None (no socket) |

---

## 2. Scoped Desktop API Keys

**Fact:** `app/abilities` defines 17 closed abilities (16 tool abilities + `tokens:manage` added in Plan 003). Previously, `internal/desktopui/assistants.go` called `abilities.All()`, granting every desktop assistant key unrestricted access — including `video:download`, `pdf:security`, and `tokens:manage`.

**Implemented in this spike (`internal/desktopui/assistants.go`, `view_pages.go`):**

- `Backend.CreateMCPKey(ctx, granted []string)` now requires an explicit, non-empty slice of valid abilities, rejects unknown abilities, and **unconditionally refuses `tokens:manage`**.
- The Agents screen groups the 16 tool abilities into 7 human-readable families:

| Family checkbox | Default | Abilities granted | Rationale |
| --- | --- | --- | --- |
| Documents & PDF | On | `pdf:structure`, `pdf:convert`, `pdf:edit`, `pdf:compress` | Core local document workflows |
| Images & sprites | On | `image:convert`, `image:compress`, `image:edit`, `pixels:svg`, `sprite:sheet` | Core local image & game-asset workflows |
| Video & audio | On | `video:convert`, `video:edit`, `audio:convert` | Local FFmpeg transcoding/editing |
| Archives | On | `archive:files` | Local zip/tar creation and extraction |
| Transcription | On | `video:transcribe` | Local whisper.cpp speech-to-text |
| PDF passwords & signing | Off | `pdf:security` | High sensitivity: decrypts/signs documents when passwords are provided |
| Video downloader | Off | `video:download` | Makes outbound network requests via `yt-dlp` |
| *(Never selectable)* | Blocked | `tokens:manage` | Desktop assistant keys must never enumerate or revoke other API keys |

---

## 3. Local CLI/MCP Execution of the 17 Offline Devtools

### Architecture (`toolkit.LocalTool`)

**Fact:** After Plan 012 extracted `internal/devtools/dataconvert`, all 17 offline tools exist as pure Go with zero `mygo` and zero `vukem` dependencies:

- **Pure offline text/crypto/data tools (15):** `json-format`, `json-schema`, `data-convert`, `diff`, `hash`, `password`, `uuid`, `base64`, `jwt-decode`, `cpf-cnpj`, `fake-person`, `token-count`, `llm-clean`, `llm-cost`, `chat-template`.
- **Network-lookup tools (2):** `cep-lookup` (ViaCEP / BrasilAPI), `cnpj-lookup` (BrasilAPI).

### Input/Output Contract & Limits

1. **No server or API key required:** Registered `toolkit.LocalTool` entries execute directly in `internal/mcp` (and in future `toolsusy dev <tool>` CLI commands) without touching `TOOLSUSY_URL` or `TOOLSUSY_API_KEY`.
2. **Input size ceiling (Fact):** All text-based local tools enforce `devtools.MaxInput` (**2 MiB**) and valid UTF-8, returning `toolkit.CodeFileTooLarge` (`file_too_large`) or `toolkit.CodeInvalidInput` (`invalid_input`) cleanly.
3. **Strict JSON schemas:** Each local tool publishes an explicit `inputSchema` with `"additionalProperties": false` and structured JSON output in `structuredContent` alongside JSON text in `content`.
4. **Future file-based hashing (`hash`):** When rolled out to all 17 tools, `hash` should support either `input` (UTF-8 string up to 2 MiB) or `input_file` (streaming file path via `io.Copy` with no 2 MiB cap, never reading the whole file into RAM).
5. **CLI ergonomics (planned for full rollout):** Accept `--input <text>` or `--file <path>` (defaulting to `stdin` when piped, capped at 2 MiB for text tools).
6. **Network-lookup policy (`cep-lookup`, `cnpj-lookup`):** Must remain **disabled by default** in MCP (`network_disabled` or `browser_only`) unless explicitly opted in via `toolsusy mcp --allow-network` so an AI agent cannot trigger unexpected outbound HTTP requests to third-party Brazilian APIs.

### Spike Prototype & Measured Binary Size Delta

Three representative tools (`json-format`, `data-convert`, `token-count`) were wired in `internal/toolkit/local.go` and `internal/mcp/mcp.go` to prove the contract end-to-end. The remaining 14 `toolkit.Browser` tools continue returning `browser_only` until maintainer sign-off.

**Measured on Windows `amd64` with `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" ./cmd/toolsusy` (Fact):**

| Build | Size (bytes) | Size (MiB) | Transitive `mygo`/`vukem` deps |
| --- | --- | --- | --- |
| Before local devtools (`HEAD` before Plan 013) | 7,660,032 | 7.31 MiB | 0 |
| After wiring `json-format`, `data-convert`, `token-count` | 8,371,200 | 7.98 MiB | 0 |
| **Delta** | **+711,168 (+9.3%)** | **+694.5 KiB** | **0** |

**Inference:** Most of the +694.5 KiB delta comes from importing `encoding/xml`, `regexp` (`tokenPattern`), and the JSON/YAML/CSV/XML converter in `internal/devtools` + `internal/devtools/dataconvert`. Adding the remaining 12 pure-offline tools (`hash`, `uuid`, `base64`, `diff`, `json-schema`, `password`, `jwt-decode`, `cpf-cnpj`, `fake-person`, `llm-clean`, `llm-cost`, `chat-template`) reuses packages already linked into `cmd/toolsusy` and is expected to add less than ~150–250 KiB more.

---

## 4. Open Questions for Maintainer Sign-Off

Before commissioning the full rollout plans, decide on these go/no-go items:

1. **Desktop loopback listener (Option A):** Approve adding the opt-in **"Allow local MCP connections"** toggle in Desktop Settings/Agents (`127.0.0.1:0`, `<DataDir>/desktop-api.json` `0600`, reject `Origin`, require scoped Bearer key)?
2. **Default state of the loopback toggle:** Keep **OFF by default** (recommended, fail-closed) or auto-enable only when the user clicks **"Create API key"** on the Agents screen with an explicit notice?
3. **Full 15 offline devtools in CLI & MCP:** Approve rolling out the remaining 12 pure-offline tools into `internal/toolkit/local.go`, exposing `toolsusy dev <tool>` in `internal/cli`, and updating `internal/toolkit/tools.json` + `site/content/generated/mcp/`?
4. **Network-lookup tools (`cep-lookup`, `cnpj-lookup`):** Keep disabled in MCP by default and require `--allow-network` (recommended), or omit them from MCP permanently?
5. **Streaming file input on `hash` / `base64`:** Should MCP `hash` and `base64` accept local file paths (`input_file`) alongside inline strings, or stay inline-text-only for safety/simplicity?
