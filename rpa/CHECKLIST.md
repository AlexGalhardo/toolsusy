# Toolsusy Desktop RPA QA Checklist

Standard exhaustive pre-release QA checklist executed automatically by `go run ./rpa`
against a real native MyGo desktop window in an isolated throwaway sandbox
(`%TEMP%/toolsusy-rpa-*`). Every release candidate MUST pass **100% of all 15 scenarios**
(covering **all 66 catalog tools**, **all 5 API Client protocols live**, **full 2FA lifecycle**,
**1-click external engine installers**, **Report Bug**, **Go Back**, and **all secondary screens**) and emit `report.md` and
`report.json` under `rpa/logs/<timestamp>/` before release.

## 1. Authentication & Security (`auth-signup`, `settings-and-2fa`)

- [ ] Flat centered auth form directly on background (no card, no left `"Your files stay on this computer."` panel, no `"Open source · "` text — shows `vX.Y.Z` only).
- [ ] Light/Dark **theme toggle in the auth form footer** switches theme live and restores Dark theme.
- [ ] Mode switching (`Sign in instead` ↔ `Create account`) and Show/Hide password toggle work cleanly.
- [ ] **DoClip validation rules:** rejects name `< 4`, name `> 16`, special characters in name (`"alex!"`), email `< 12`, password `< 8`; live password match/mismatch indicator; live lowercase normalization (`"RoBoT"` → `"robot"`).
- [ ] Valid signup opens **Home** (`Search tools` + `robot` visible).
- [ ] **Full 2FA lifecycle:** Settings → `Set up` → rejects wrong password → valid password → reads live Base32 secret & `Copy key` → confirms with live RFC 6238 TOTP code → `Copy codes` & `I saved these codes` → `Sign out` → rejects wrong password & wrong 2FA code → toggles recovery/authenticator method → signs in with live TOTP code → signs out & signs in with single-use recovery code → `New codes` regenerates recovery codes → `Turn off` disables 2FA cleanly.

## 2. Shell, Keyboard Shortcuts, Fullscreen & Settings (`shell-and-home`, `settings-and-2fa`)

- [ ] Sidebar **Light theme** / **Dark theme** toggle, **Collapse sidebar** → compact rail theme toggle → **Expand sidebar**.
- [ ] Real **`F11`** keyboard shortcut AND header **Toggle fullscreen** button enter and exit fullscreen cleanly.
- [ ] Real **`Ctrl+K`** shortcut focuses search; live search (`"pixel"`), **Clear search**, and empty-state (`"No tools match that filter"`) work.
- [ ] All **7 Home category filter chips** (`All`, `Images`, `PDF`, `Archives`, `Developer`, `Brazil`, `LLM & agents`) filter cleanly, sidebar Ecosystem links (`DoClip`, `Stuarty`) are visible, and header **Go back** returns to the previous screen.
- [ ] Pinning a tool as Favourite, opening from the Favourites rail, navigating back via **Go back**, and unstarring work cleanly.
- [ ] **Settings:** Theme (`Light`/`System`/`Dark`), **Interface zoom** (`80%`/`120%`/`100%`), **Language** (`Português (BR)`/`Español`/`English`), CPU core budget slider (`increment`/`decrement`), startup update check switch, and confirms **Error reports** is no longer inline in Settings.

## 3. Secondary Screens (`secondary-screens`)

- [ ] **Learn:** walks all 4 offline guides and opens tool via article CTA.
- [ ] **Agents (MCP):** toggles scope checkboxes, creates scoped API key, switches all 4 clients (`Claude Desktop`, `Claude Code`, `Cursor`, `Gemini CLI`), copies MCP config & all 4 example prompts, hides key.
- [ ] **Changelog:** verifies `Installed` release badge.
- [ ] **Licenses:** verifies `MIT` license, copyleft notice, and open-source components list.
- [ ] **Report Bug:** verifies `Open GitHub Issues`, `Copy error logs`, **Error reports** switch toggle, and optional GitHub token validation/save/remove.

## 4. API Client Workbench — All 5 Protocols Live (`api-client-full`)

- [ ] Toggle left drawer collapse/expand; **Environment editor** (`Edit`, create `QA`, add `{{base_url}}`, add secret variable, toggle disabled, remove variable, switch env pills).
- [ ] **REST:** Params/Headers (with Secret)/Auth (`Bearer`, `Basic`, `API Key` Header/Query, `None`)/Body (`Form`, `Text`, `Raw`, `JSON`), `HTTP method` select (`POST`), live loopback request with `{{base_url}}` → `200 OK`, inspect all 5 response tabs (`Pretty`, `Raw`, `Headers`, `Trailers`, `Timings`), `Copy`, `Copy as cURL`.
- [ ] **Collections & History:** save request, inspect drawer `History` tab, reload from `Collections`, delete item.
- [ ] **Import drawer:** imports cURL, Postman v2.1, and OpenAPI 3.x specs.
- [ ] **GraphQL:** live `__schema` `Introspect Schema`, browse `Queries` & `Mutations`, set `Variables`, execute live query → `200 OK`.
- [ ] **JSON-RPC 2.0:** MCP presets (`initialize`, `tools/list`, `tools/call`), live single request, `Notification (no ID)` toggle, live `Batch` array request → `200 OK`.
- [ ] **gRPC:** live Server Reflection (`Reflect`), browse `Services`, select `/demo.v1.EchoService/Echo`, add `Metadata`, send live unary call → `echo:hello-rpa`.
- [ ] **WS / SSE:** live WebSocket `Connect` → send message → verify echo → `Ping` → `Pause`/`Resume` → filter → `Clear` → `Disconnect`; live SSE `Connect` → verify `rpa-sse-event` → `Disconnect`.

## 5. Images, Productivity/Network/System Suite & Archives (`images-all`, `suite-productivity-network`, `archives-all`)

- [ ] **Images (15/15):** `Pixel art to SVG`, `Split a sprite sheet`, `Build a sprite sheet`, and all **9 pure-Go iLoveIMG tools** (`Resize an image`, `Crop an image`, `Rotate & flip an image`, `Watermark an image`, `Meme generator`, `Blur or pixelate image`, `Photo editor & filters`, `Upscale an image`, `Remove background`) run end-to-end; `Convert an image`, `Compress an image`, and `Vectorize an image` exercise all options (Quality, Resize, Rotate, Flip, EXIF, Mode, Preset) and run end-to-end when engines are present or verify `Engine missing` + 1-click **`Install libvips`** / **`Install vtracer`** buttons.
- [ ] **Productivity, Network, System & QR Suite (7/7):** `QR Code generator` (ECC + SVG output), `Markdown Notes` (`#tags`, `[[wikilinks]]`, HTML preview), `Wi-Fi Password Viewer` (local-only + Reveal/Hide), `Categorized TodoList` (add task + Markdown export), `Network & Diagnostics` (DNS/Ping/Trace/Ports/Local), `System Information` (local OS/hardware Markdown report), and `Regex Playground` (live Go RE2 matches & replacement preview).
- [ ] **Archives (2/2):** `Create an archive` (multi-file add, reorder up/down, custom name) and `Extract an archive` run end-to-end.

## 6. PDF Tools — All 24 Tools (`pdf-qpdf-all`, `pdf-optional-engines-all`)

- [ ] **14 `qpdf` tools run end-to-end:** `Merge PDFs` (reorder + custom name), `Split a PDF`, `Extract pages`, `Remove pages`, `Organise a PDF`, `Rotate a PDF`, `Crop a PDF`, `Repair a PDF`, `Protect a PDF`, `Unlock a PDF`, `Sign a PDF` (real ECDSA `.p12`), `Add page numbers`, `Add a watermark`, `PDF forms`.
- [ ] **10 optional-engine PDF tools:** `Images to PDF`, `Word to PDF`, `PowerPoint to PDF`, `Excel to PDF`, `PDF to JPG or PNG`, `PDF to PDF/A`, `PDF to text or Markdown`, `Compress a PDF`, `OCR a PDF or picture`, `Compare two PDFs` — exercise all controls and run end-to-end when engines are installed or verify `Engine missing` + 1-click **`Install <Engine>`** buttons (`Install libvips`, `Install LibreOffice`, `Install Poppler`, `Install Ghostscript`, `Install OCRmyPDF`).

## 7. Developer, Brazil & LLM Offline Tools (`dev-data-and-schema`, `dev-text-and-secrets`, `brazil-all`, `llm-all`)

- [ ] **Data & Schema:** `Format and validate JSON` & `Convert JSON, YAML, CSV and XML` (JSON/YAML/XML/CSV + formula injection `Safe for spreadsheets` guard + indent + Sort keys + Sample/Clear/Copy + line/col syntax error); `Validate against a JSON Schema` (Document valid/invalid + LLM tool definition).
- [ ] **Developer:** `Diff JSON and text` (Text & JSON modes), `Hash and HMAC` (Text + HMAC + File mode), `Strong password generator` (Length, all 5 toggles, all-off error, Generate, Copy), `UUID and ULID` (v7/v4/ULID, timestamp decode), `Base64 encode and decode` (URL-safe, round-trip, invalid Base64), `Decode a JWT` (valid/expired/unsigned/malformed).
- [ ] **Brazil (4/4):** `CPF and CNPJ` (punctuation, alphanumeric CNPJ, generate, valid/invalid CPF & CNPJ), `Look up a CEP` & `Look up a CNPJ` (offline validation & Look up enablement), `Fake person generator` (JSON/CSV).
- [ ] **LLM & Agents (4/4):** `Count tokens`, `Clean LLM output` (repaired JSON + no-JSON warning), `Estimate LLM cost` (`$45.00`, calls, reset, copy), `Convert chat messages` (OpenAI ↔ Anthropic + invalid JSON error).

## 8. History & Light Theme Regression (`history-and-light-theme`)

- [ ] **History** displays completed runs with exact date/time, `RPA` actor badge, duration, and size delta (`21-history.png`).
- [ ] All status filters (`All`, `Finished`, `Failed`), all actor filters (`All actors`, `Human`, `Agent`, `RPA`, `CLI`), search field, and `Clear history` (`No runs yet`) work cleanly.
- [ ] Light theme visual spot-checks across tool workbench (`22-tool-light.png`), Diff (`23-diff-light.png`), and Home (`24-home-drop-card.png`), restoring Dark theme.

## How to run

```bash
go run ./rpa
```

Outputs screenshots, `app.log`, `report.md` (filled checklist with engine matrix and check counts), and `report.json` under `rpa/logs/<YYYYMMDD-HHMMSS>/`.
