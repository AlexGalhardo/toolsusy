# Plan 023: Productivity, Network Diagnostics, System Info, QR Code & Regex Suite

## Status

- **Priority**: P1
- **Effort**: XL (split into independent vertical slices below)
- **Risk**: MED (OS command runners & SSRF/local-only security boundaries)
- **Depends on**: Plan `022` (v0.13.0 base), FigCraft `design/v1/` mockups FIRST before UI edits
- **Category**: feature
- **State**: **DONE**

## Goal

Add 7 high-value local utility & developer tools to Toolsusy across Backend (Go), Web (React/Inertia), Desktop (MyGo), CLI/MCP, OpenAPI/Clients, and FigCraft (`design/v1/`), while keeping 100% design-system consistency with DoClip and strict local/SSRF security boundaries:

1. **QR Code Generator** (`qr-generate`)
2. **Obsidian-style Markdown Editor, Live Preview & Local Notes Vault** (`markdown-notes`)
3. **Connected Wi-Fi Password Viewer** (`wifi-password`)
4. **Categorized TodoList** (`todo-list`) — custom user categories (e.g., `"Filmes 2027"`, `"Livros para ler"`)
5. **Network & Diagnostics Suite** (`network-tools`) — DNS records, Ping, Traceroute, latency & packet loss, TCP/UDP port checker, local open ports & associated processes
6. **System Information** (`system-info`) — CPU, RAM, Disks, GPU, OS, Architecture, Uptime, Network interfaces & hardware telemetry
7. **Regex Playground** (`regex-playground`) — real-time matching, flags, capture groups, replacement preview, presets & cheatsheet

---

## Mandatory First Gate: FigCraft Designs (`design/v1/`) BEFORE UI Code

Before editing any Web (`resources/js/`) or Desktop (`internal/desktopui/`) UI file:
1. Sync any needed Lucide icons into `design/tools/lucide.json` (`qr-code`, `book-text`, `wifi`, `list-todo`, `network`, `cpu`, `regex`, etc.).
2. Add dark & light frames in `design/v1/` for each new workbench (`screens_tools.py` / `screens_pages.py` + `build.py`), keeping identical margins, paddings, cards, inputs, buttons, Go Back header, and sidebar ordering shared with `doclip/design/v2/`.
3. Run `python build.py check` (0 layout problems), `python build.py screens`, and `python build.py overview`, and visually inspect the rendered PNGs.

---

## Architecture & Slice-by-Slice Specification

### Slice 1 — QR Code Generator (`qr-generate`)
- **Capabilities**:
  - Payload presets: Plain Text / URL, Wi-Fi (`WIFI:T:WPA;S:...;P:...;;`), Email (`mailto:`), Phone/SMS, vCard contact.
  - Controls: Error correction level (`L` 7%, `M` 15%, `Q` 25%, `H` 30%), size (`128..2048 px`), quiet-zone margin, foreground & background hex colors.
  - Live inline preview + Export **SVG** & **PNG** + Copy Image/SVG + Direct **Print** (reusing `MediaPreview`/`lib/print.ts` and Desktop `PrintFile`).
- **Implementation**:
  - Pure-Go QR matrix encoder in `internal/qrcode/` (Reed-Solomon + Byte/Alphanumeric mode, versions 1–40, **zero external deps** so we honor the no-new-Go-deps rule; confirm with owner if preferring a library instead).
  - Client-side instant preview + Go API endpoint `POST /api/v1/tools/qr-generate` + Desktop MyGo tool + CLI/MCP tool.

### Slice 2 — Obsidian-style Markdown Editor, Live Preview & Local Notes (`markdown-notes`)
- **Capabilities**:
  - 3-pane Obsidian-style workbench:
    - Left: Folders / Categories tree + Notes list + Search + Tags (`#tag`) filter + New Note / New Folder.
    - Center/Right: View modes (**Split** Editor + Live Preview, **Editor only**, **Preview only**), GFM rendering (headings, tables, task checkboxes `- [ ]`, fenced code blocks, blockquotes/callouts, `[[wikilinks]]` clickable navigation between notes).
    - Bottom/Side metadata: Word/char count, Backlinks list, Updated timestamp, **Save** (`Ctrl+S`), **Export `.md`**, **Export HTML**, **Print / Save as PDF**.
  - Persistence:
    - SQLite migration `notes_folders` & `notes` tables (indexed by `user_id`, `folder_id`, `updated_at`) AND optional sync/export to `<DataDir>/notes/*.md` so notes are plain portable Markdown files.
- **Implementation**:
  - `internal/notes/` (Markdown parser/wikilink/tag extractor, safe HTML sanitization — zero XSS via `html.EscapeString` / allowlisted rendering) + `app/controllers/apiv1/notes.go`.
  - Web: `resources/js/Pages/Notes.tsx` (or `/tools/markdown-notes`) + Desktop MyGo `internal/desktopui/view_notes.go`.

### Slice 3 — Connected Wi-Fi Password Viewer (`wifi-password`)
- **Capabilities**:
  - Detects the currently connected Wi-Fi SSID, security type (WPA2/WPA3), interface, signal strength, and reveals the saved passphrase for the active SSID (plus optional list of saved Wi-Fi profiles on the local machine).
  - Masked by default (`••••••••••••`) with explicit **Reveal / Hide**, **Copy password**, and **Generate Wi-Fi QR Code** (deep-links into Slice 1!).
- **Cross-Platform OS Execution** (strictly constant commands / no shell interpolation, zero `gosec` G204, runner-isolated for `TestOnlyTheRunnerStartsEngines`):
  - **Windows**: `netsh wlan show interfaces` (parse `SSID`) -> `netsh wlan show profile name=<ssid> key=clear` (parse `Key Content` / `Conteúdo da Chave` localized via regex/section parsing).
  - **macOS**: `networksetup -getairportnetwork en0` -> `security find-generic-password -ga <ssid> -w` (triggers native macOS Keychain authorization prompt).
  - **Linux**: `nmcli -t -f active,ssid dev wifi` -> `nmcli -s -g 802-11-wireless-security.psk connection show <ssid>`.
- **Security Boundary (CRITICAL)**:
  - **Local-only**: Enabled ONLY on Desktop MyGo, CLI, and `APP_MODE=local` loopback (`127.0.0.1`/`::1`). Explicitly returns `403 Forbidden` when running in remote/public multi-user server mode (`APP_MODE=server` / non-loopback), and NEVER logs passwords into telemetry, history, or stdout logs (`internal/errorreport` sanitizer must scrub Wi-Fi passphrases).

### Slice 4 — Categorized TodoList (`todo-list`)
- **Capabilities**:
  - User-defined custom categories with name, color swatch, and optional icon (e.g., `"Filmes 2027"`, `"Livros para ler"`, `"Estudos"`, `"Compras"`).
  - Full CRUD on categories (create, rename, recolor, delete with safe handling of items) and tasks (title, description/notes, category, priority `low`/`medium`/`high`, due date, completed toggle, sort/filter by All / Active / Completed / Category / Search).
  - Export/Import list as JSON or Markdown checklist (`- [x] ...`), plus Print view.
- **Implementation**:
  - SQLite migration: `todo_categories (id, user_id, name, color, icon, sort_order, created_at, updated_at)` and `todo_items (id, user_id, category_id, title, notes, priority, due_date, completed, completed_at, sort_order, created_at, updated_at)`.
  - `internal/todos/` + `app/controllers/apiv1/todos.go` + Web `resources/js/Pages/TodoList.tsx` + Desktop MyGo `internal/desktopui/view_todos.go`.

### Slice 5 — Network & Diagnostics Suite (`network-tools`)
- **Sub-tools (tabbed workbench)**:
  1. **DNS Lookup**: Query `A`, `AAAA`, `MX`, `TXT`, `CNAME`, `NS`, `PTR`, `SOA` (via Go `net.Resolver` + custom DNS UDP/TCP wire query in pure Go for `SOA`/custom nameserver like `1.1.1.1` / `8.8.8.8`), showing TTL, record values, and DNS resolution latency in `ms`.
  2. **Ping & Latency / Packet Loss**: Send configurable probe count (default 4, max 20) showing per-packet RTT, min/avg/max/jitter ms, packet loss %, and DNS lookup time (cross-platform OS `ping` runner with strict validated hostname/IP regex + no shell + timeout).
  3. **Traceroute**: Hop-by-hop table (hop #, IP, reverse DNS hostname, RTT1/RTT2/RTT3 ms) via OS `tracert -d -h 30` (Windows) / `traceroute -n -m 30` (Linux/macOS) with strict argument validation and streaming/timeout cap.
  4. **TCP & UDP Port Checker**: Probe specified host + port(s) (bounded max 20 ports per request, strict timeout <= 3s, banner/status `open`/`closed`/`filtered`, RTT ms).
  5. **Local Open Ports & Associated Processes**: Inspect local listening TCP & UDP sockets (`Proto`, `Local Address`, `Port`, `State`, `PID`, `Process Name`), filter/search by port or process name, copy report.
     - **Windows**: PowerShell/CIM or `netstat -ano` + `tasklist /FO CSV /NH` join.
     - **Linux**: `/proc/net/tcp`, `/proc/net/tcp6`, `/proc/net/udp`, `/proc/net/udp6` + `/proc/<pid>/comm` (or `ss -tulnp`).
     - **macOS**: `lsof -i -P -n`.
- **Security Boundary (CRITICAL)**:
  - **Local Open Ports & Processes**: Local-only (`APP_MODE=local` / Desktop / CLI); disabled (`403`) on public multi-user server deployments.
  - **DNS / Ping / Traceroute / Port Check**: Strict hostname/IP validation (`net.ParseIP` or RFC 1123 hostname regex, NEVER starting with `-`); on remote server mode (`APP_MODE=server`), enforce SSRF private-IP blocklist (`127.0.0.0/8`, `169.254.169.254`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `::1`, `fc00::/7`) unless explicitly opted in on local loopback.

### Slice 6 — System Information (`system-info`)
- **Capabilities**:
  - Clean structured cards showing current machine telemetry:
    - **OS & Host**: OS name, version/build, kernel, hostname, architecture (`amd64`/`arm64`), uptime, Go/App version.
    - **CPU**: Model name, vendor, physical/logical cores, base clock, current usage %.
    - **Memory**: Total RAM, used, available, usage bar %, swap/pagefile.
    - **Disks / Storage**: Every mounted volume/drive (`C:\`, `/`, etc.), filesystem, total / used / free bytes & %.
    - **GPU**: Adapter name(s), VRAM, driver version.
    - **Network Interfaces**: Interface name, status (Up/Down), IPv4/IPv6 addresses, MAC address.
  - Actions: **Refresh**, **Copy System Report (Markdown / JSON)**, **Print**.
- **Implementation**:
  - Pure-Go OS-specific collectors in `internal/sysinfo/` (`sysinfo_windows.go`, `sysinfo_linux.go`, `sysinfo_darwin.go` using stdlib `runtime`, `os`, `net`, `syscall` / `/proc/*` / `wmic` or PowerShell CIM / `sysctl` / `system_profiler` — zero new Go deps).
  - Local-only guard on remote multi-user servers (or authenticated admin only).

### Slice 7 — Regex Playground (`regex-playground`)
- **Capabilities**:
  - Pattern input with syntax error banner + Flags selector (`g` global, `i` case-insensitive, `m` multiline, `s` dotAll, `u` unicode) + Engine mode (`JavaScript RegExp` / `Go RE2` backend verification).
  - Test string editor with inline color-coded match highlighting and numbered capture group inspector (`$0`, `$1`, named `(?<name>...)`).
  - Live **Replace / Substitution** tab (`$1`, `$&`, named groups) with Copy Result button.
  - Built-in **Presets** (Email, URL, IPv4, UUID v4, ISO-8601 Date, SemVer, CPF/CNPJ, Hex Color, Log Line) + quick **Cheatsheet** drawer.
  - ReDoS protection: Web Worker / timeout guard on JS regex evaluation; Go `regexp` (RE2) guarantees linear $O(n)$ time.
- **Implementation**:
  - Pure-Go RE2 evaluator endpoint in `internal/devtools/regex.go` + Web `resources/js/Pages/RegexPlayground.tsx` (instant client-side + optional Go RE2 mode) + Desktop MyGo `internal/desktopui/view_regex.go`.

---

## Cross-Cutting Integration Checklist (Apply After Slices)

1. **Catalog, Abilities, OpenAPI & Clients**:
   - Register all 7 tools in `app/catalog/`, update `app/abilities/abilities.go` and `MaxAbilitiesPerKey` if new scopes are added.
   - Regenerate `internal/toolkit/tools.json`, `clients/apiclient/client.go`, `clients/typescript/client.ts` (`APP_ENV=development APP_MODE=local`).
2. **i18n Parity**:
   - Every new string in Desktop & Web translated across EN, PT-BR, and ES (`TestI18nParity` green).
3. **Architecture & Security Tests**:
   - `TestOnlyTheRunnerStartsEngines` must remain GREEN (keep any OS process invocation in approved runner/adapter packages, never inside `internal/desktopui/`).
   - `golangci-lint run ./...` -> **0 issues** (including `gosec` G204).
   - Unit tests for every new package (`internal/qrcode`, `internal/notes`, `internal/todos`, `internal/netdiag`, `internal/sysinfo`, `internal/devtools/regex_test.go`, SSRF/local-only guard tests).
4. **Landing Page (`site/`) & Docs Sync**:
   - Update tool counts (59 -> 66), feature highlights, docs pages, and verify `bun run check:built` (including direct versioned installer download links check!).
5. **Vukem Feedback**:
   - Log any framework friction in `C:\dev\tools-project\vukem-feedback.md`.

## Verification

- `python build.py check` in `design/v1/` (0 layout problems)
- `go test -race -count=1 ./app/... ./bootstrap/... ./cmd/bot/... ./internal/... ./routes/... ./tests/...`
- `go vet ./...`
- `golangci-lint run ./...` (0 issues)
- `bun run check` & `bun run build`
- `site/`: `bun test`, `bun run build`, `bun run check:built` (0 problems)
