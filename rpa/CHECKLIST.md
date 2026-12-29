# Toolsusy Desktop RPA QA Checklist

Standard pre-release QA checklist executed automatically by `go run ./rpa` against
a real native MyGo desktop window in an isolated throwaway sandbox (`%TEMP%/toolsusy-rpa-*`).
Every release candidate MUST pass 100% of these checks (and emit `report.md` +
`report.json` under `rpa/logs/<timestamp>/`) before a release is marked ready.

## 1. Authentication & Security (`first-run`, `sign-in`)

- [ ] Auth screen renders a **centered form card** with no left-side marketing panel (`"Your files stay on this computer."` is absent).
- [ ] Light/Dark **theme toggle in the auth form footer** switches theme live and restores Dark theme.
- [ ] **Name validation (DoClip rules):** rejects `< 4` chars or special characters (`"ab!"`), auto-lowercases uppercase letters (`"Robot"` → `"robot"`), accepts `4–16` lowercase ASCII letters/digits.
- [ ] **Email validation (DoClip rules):** rejects emails shorter than 12 characters (`"a@b.co"`), accepts `12–64` char valid email (`"robot@example.com"`).
- [ ] **Password validation (DoClip rules):** enforces `8–32` chars with upper, lower, digit, and symbol; live strength bar & password match indicator update cleanly; Show/Hide password toggle works.
- [ ] Valid account creation opens **Home** (`Search tools` visible).
- [ ] **Sign out** returns to **Sign in**; wrong password shows `"Invalid email or password."`; valid password restores the workspace.

## 2. Shell, Fullscreen (`F11`) & Settings (`theme`, `settings`)

- [ ] Sidebar **Light theme** / **Dark theme** toggle switches appearance immediately and captures `03-home-light.png`.
- [ ] **Fullscreen toggle** (`Toggle fullscreen` button / `F11` shortcut) enters and exits fullscreen cleanly without breaking layout.
- [ ] **Settings → Interface zoom:** switches between `80%`, `120%`, and back to default `100%` cleanly (captures zoom screenshots).
- [ ] **Settings → Language:** switches live to `Português (BR)` (verifies localized labels) and back to `English`.
- [ ] **Settings → Core sections visible:** Theme (`Light`/`Dark`/`System`), Interface zoom (`80%`/`100%`/`120%`), Language, CPU cores budget, Folders & database (`Local only`), Updates (`v0.13.0 installed`), Error reports card, Account & Two-factor authentication.

## 3. Navigation & Secondary Screens (`navigation`)

- [ ] **Archives** category screen opens cleanly (`cat-archives.png`).
- [ ] **Download media** screen opens cleanly (`screen-download.png`).
- [ ] **Transcription** screen opens cleanly (`screen-transcribe.png`).
- [ ] **Learn** built-in guides screen opens cleanly (`screen-learn.png`).
- [ ] **Agents** (MCP setup & scoped API keys) screen opens cleanly (`screen-assistants.png`).
- [ ] **Changelog** screen opens cleanly (`screen-changelog.png`).
- [ ] **Licenses** open-source credits screen opens cleanly (`screen-licenses.png`).

## 4. API Client Workbench (`api-client`)

- [ ] **API Client** 3-pane workbench opens (`screen-apiclient.png`, `Copy as cURL` visible).
- [ ] All 5 protocol tabs switch cleanly: `REST`, `GraphQL`, `JSON-RPC`, `gRPC`, `WS / SSE`.
- [ ] Environment selector (`No Env`, `Local`, `Staging`, `Prod`) responds cleanly.
- [ ] Executing a real local loopback **REST** `GET` request against the RPA harness server returns `200 OK` and displays formatted JSON in the Response pane.

## 5. Images & Vectorization (`image`)

- [ ] **Video & audio** category screen opens (`cat-media.png`).
- [ ] **Images** category screen opens (`cat-images.png`).
- [ ] **Pixel art to SVG** runs end-to-end on `sprite.png` (`Drop a file here` → add file → `Start` → `Results`).
- [ ] **Compress an image** and **Convert an image** workbenches render cleanly.

## 6. PDF Tools (`pdf`)

- [ ] **PDF tools** category screen opens (`cat-pdf.png`).
- [ ] When `qpdf` is installed: **Merge PDFs** merges `cover.pdf` + `annex.pdf` (`Merged into one PDF`), **Rotate a PDF** rotates `cover.pdf` (`Results`), and **Protect a PDF** renders cleanly.
- [ ] When `qpdf` is absent: gracefully shows `Engine missing` with `Start` disabled.

## 7. Developer, Brazil & LLM Offline Tools (`data`, `developer`, `brazil-and-llm`)

- [ ] **Format and validate JSON:** valid JSON shows `Valid JSON`; broken JSON reports exact syntax error.
- [ ] **Hash and HMAC:** typing `"toolsusy"` produces hashes (`Copy SHA-256`).
- [ ] **Diff JSON and text:** compares two texts and reports `Lines added: 1, removed: 1`.
- [ ] **Strong password generator:** `Generate another` generates a strong password.
- [ ] **CPF and CNPJ:** `Generate a pair` works; validating `"529.982.247-25"` reports `"The check digits are correct."`.
- [ ] **Estimate LLM cost:** renders live estimate (`$45.00`).

## 8. Rich History & Light Theme Regression (`history`)

- [ ] **Queue & history** shows completed runs (`sprite.png`) with exact date/time, `RPA` actor badge, duration, and size delta (`21-history.png`).
- [ ] Actor filter (`RPA`, `All actors`) and status filters (`Finished`, `All`) filter entries cleanly.
- [ ] Light theme spot-checks across tool workbench (`22-tool-light.png`), Diff (`23-diff-light.png` retains input), and Home drop card (`24-home-drop-card.png`), then restores Dark theme.

## How to run

```bash
go run ./rpa
```

Outputs screenshots, `app.log`, `report.md` (filled checklist), and `report.json`
under `rpa/logs/<YYYYMMDD-HHMMSS>/`.
