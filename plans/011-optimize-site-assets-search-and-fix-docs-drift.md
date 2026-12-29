# Plan 011: Optimize `site/` landing assets, hydration & search index, align `site/` deps, and fix cross-repo documentation drift

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- site/package.json site/lib/ site/components/ site/src/ site/content/docs/ site/README.md README.md CONTRIBUTING.md docs/desktop-mygo.md docs/mobile-feasibility.md app/catalog/image.go internal/desktopui/i18n_en.go internal/desktopui/i18n_ptbr.go internal/desktopui/i18n_es.go`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P2
- **Effort**: M
- **Risk**: LOW
- **Depends on**: plans/006-repair-site-security-tests-and-ci-gate.md
- **Category**: docs
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

After Plan `006` restores `site/`'s security and CI gates, two high-leverage improvements remain for the docs site and repository documentation:
1. **Site performance & asset weight**: The landing page transfers ~2.1 MB of uncompressed PNG screenshots (`desktop-*.png`), every page loads an unused `<Toaster>` (`@base-ui/react/toast`) bundle and serializes the entire `groups` nav tree twice into static HTML (~28 KB duplicated per API page, ~1.9 MB across 68 pages), `search-index.json` is 489 KB with 49.5% boilerplate headings (`Authentication`, `Responses`, `200 OK`, `401 Unauthorized`), and `site/lib/last-updated.ts` re-reads `last-updated.json` from disk 133× per build.
2. **Factual documentation & copy accuracy**: Multiple docs contradict the live codebase — tool counts say `55`/`38` or `54` instead of `56`/`39`; `api/overview.mdx` omits `image-vectorize` and falsely claims `video:transcribe` is unused; Desktop Agents UI (`i18n_{en,ptbr,es}.go`) and docs falsely claim `toolsusy mcp` reads SQLite directly without a server, mints a *scoped* key (it currently mints `abilities.All()`), and offers a JSON-format example prompt that MCP rejects as `browser_only`; several site docs still describe the retired WebView desktop app; `CONTRIBUTING.md:57` and `contributing/guide.mdx:22` claim there is no i18n layer; and `site/README.md` uses `npm run` instead of `bun run`.

## Current state

Verified observations from live reads:

- `site/public/screens/desktop-*.png`: 14 PNGs totaling 2,089 KB (including `desktop-home.png` 197.8 KB as LCP hero, and 1366×840 PNGs rendered inside 150–320px 3D cards in `ToolboxUnbox.astro` and `AgentDesk.astro`). Note: `README.md` also references `site/public/screens/desktop-*.png` — update `README.md` paths in lockstep if converting to `.webp`!
- `site/components/providers.tsx:8`, `toaster.tsx:7`, `copy-button.tsx:5,12-38`, `toc.tsx:12-34`, `use-mounted.ts`: `<Toaster>` is bundled into `<Header client:load>` even though `Base.astro:97-115` handles copy/toast in vanilla DOM and `CopyButton`/`Toc` are statically prerendered. `Base.astro:91` and `DocPage.astro:25` both pass `groups={groups}` as Astro island props.
- `site/lib/search.ts:24-70`: indexes every `h2`/`h3` of all 133 pages (489 KB, 523/1,056 entries are boilerplate HTTP/MCP headings).
- `site/lib/last-updated.ts:18-19`: calls `readCommittedDates(...)` synchronously on every call even after caching.
- `site/package.json` vs root `package.json`: `@base-ui/react` (`1.9.0` vs `1.10.0`), `tailwindcss` / `@tailwindcss/vite` (`4.3.3` vs `4.3.5`), `@types/react` (`19.3.0` vs `19.3.4`), `typescript` (`6.0.3` vs `7.1.2`).
- Stale tool counts (`55`/`38`/`54`): `site/content/docs/en/getting-started/introduction.mdx:17`, `quick-start.mdx:45`, `agents/mcp.mdx:6`, `prompts/overview.mdx:29`, `docs/mobile-feasibility.md:49`.
- Wrong Abilities table: `site/content/docs/en/api/overview.mdx:161,170`.
- Contradictory WebView desktop docs: `site/content/docs/en/concepts/interfaces.mdx:11,23`, `getting-started/installation.mdx:25,68`, `reference/configuration.mdx:17-22,58-68`.
- Inaccurate Desktop Agents/MCP claims: `internal/desktopui/i18n_{en,ptbr,es}.go` (`assistants.server_local_note`, `assistants.step1_subtitle`, `assistants.example_3`), `README.md:111`, `docs/desktop-mygo.md:57,173`, `site/content/docs/en/guide/desktop.mdx:22`, `site/content/docs/en/mcp/connect.mdx:8`.
- Contradictory i18n & stale doc pointers: `CONTRIBUTING.md:16,57`, `site/content/docs/en/contributing/guide.mdx:22`, `tests/image_compress_test.go:84`, `app/catalog/image.go:8-15`, `site/README.md:20-39`.

Conventions:

- All desktop i18n keys in `i18n_en.go`, `i18n_ptbr.go`, and `i18n_es.go` must remain in parity (`TestI18nParity` enforces this).
- Never hand-edit `CHANGELOG.md`.
- Run `bun run lint:md` at repo root and `bun run last-updated && bun run check:built && bun run test:site` inside `site/`.

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Root checks | `bun run lint:md && go test -count=1 ./internal/desktopui/... -run TestI18n` | exit 0 |
| Site full checks | `Push-Location site; bun run lint && bun run typecheck && bun run check:mdx && bun run test:scripts && bun run test:site && bun run build && bun run check:built; Pop-Location` | exit 0 |

## Scope

**In scope** (the only files you should modify):

- `site/public/screens/desktop-*.{png,webp}` (convert PNGs to WebP; update references in `site/lib/landing.ts`, `site/src/components/ToolboxUnbox.astro`, `site/src/components/AgentDesk.astro`, `README.md`)
- `site/components/{providers.tsx,toaster.tsx,copy-button.tsx,toc.tsx,use-mounted.ts}`, `site/src/layouts/Base.astro`, `site/src/components/DocPage.astro`, `site/components/header.tsx` (or mobile nav prop sharing)
- `site/lib/search.ts`, `site/lib/last-updated.ts`
- `site/package.json`, `site/bun.lock` (align shared deps)
- `site/content/docs/en/{getting-started/introduction.mdx,getting-started/quick-start.mdx,getting-started/installation.mdx,agents/mcp.mdx,prompts/overview.mdx,api/overview.mdx,concepts/interfaces.mdx,reference/configuration.mdx,guide/desktop.mdx,mcp/connect.mdx,contributing/guide.mdx}`, `site/content/last-updated.json`, `site/README.md`, `site/scripts/check-doc-claims.test.ts`
- `README.md`, `CONTRIBUTING.md`, `docs/desktop-mygo.md`, `docs/mobile-feasibility.md`, `app/catalog/image.go`, `tests/image_compress_test.go`, `internal/desktopui/i18n_{en,ptbr,es}.go`

**Out of scope** (do NOT touch):

- Changing how `cmd/desktop` or `toolsusy mcp` actually connects — that is designed in `plans/013-spike-desktop-mcp-loopback-and-local-devtools.md`; here we only make current docs and UI copy truthful to the shipped behavior.
- `CHANGELOG.md`, `vukem/`, `rpa/` (except note: if `rpa/` generates `.png` screenshots, either keep `desktop-*.png` alongside or document updating `rpa` in Maintenance notes; check `rpa/` before deleting `.png` files!).

## Git workflow

- Branch: `advisor/011-optimize-site-assets-search-and-fix-docs-drift`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `perf(docs): convert landing screenshots to WebP, drop dead Toaster, and prune search index boilerplate`
  - `chore(deps): align shared UI and Tailwind dependency versions in site/package.json`
  - `docs(docs): fix tool counts, Abilities table, desktop MyGo/MCP copy, and Bun commands`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Optimize `site/` images, remove dead `Toaster`/props duplication, prune `search-index.json`, and cache `last-updated.ts`

1. Check `rpa/` for references to `site/public/screens/desktop-*.png`. Convert all 14 `site/public/screens/desktop-*.png` files to high-quality WebP (e.g. using Python Pillow if installed, or `ffmpeg`, or Astro's `astro:assets` `<Image>` by moving screenshots into `site/src/assets/screens/` — keeping `site/public/screens/desktop-*.png` ONLY if `README.md` needs raw GitHub URLs, or updating `README.md` to `.webp` which GitHub renders natively!). Verify total landing image transfer drops by >60%.
2. Remove `<Toaster>` from `site/components/providers.tsx` (delete `toaster.tsx` and unused `use-mounted.ts` if nothing else imports them), strip dead client `useEffect` / `clipboard` hooks from statically prerendered `copy-button.tsx` and `toc.tsx` (removing unused `"clipboard"` dep from `site/package.json` if unreferenced anywhere else).
3. Avoid serializing the entire `groups` nav tree twice in `Base.astro` + `DocPage.astro` (e.g. pass `groups` once via a shared `<script id="nav-groups" type="application/json">` read on demand by mobile drawer, or pass only the mobile menu structure lazily).
4. In `site/lib/search.ts:24-70`: skip indexing repetitive boilerplate headings (`Authentication`, `Responses`, `200 OK`, `201 Created`, `401 Unauthorized`, `422 Unprocessable Content`, `Any other status`, `Errors`, `Safety`, `Output`, `Next steps`) on `doc.kind === "generated"` pages while keeping the page entry and meaningful headings (`Options`, schema names). Verify `dist/search-index.json` shrinks by ~45–50% and `bun run check:built` passes.
5. In `site/lib/last-updated.ts:18-19`: move `readCommittedDates(...)` inside the `if (!dates)` cache guard so the JSON file is read once per build instead of 133×.

**Verify**: `Push-Location site; bun run lint && bun run typecheck && bun run build && bun run check:built; Pop-Location` → exit 0.

### Step 2: Align shared dependency versions in `site/package.json`

1. Align `@base-ui/react` (`1.10.0`), `tailwindcss` (`4.3.5`), `@tailwindcss/vite` (`4.3.5`), and `@types/react` (`19.3.4`) in `site/package.json` to match root `package.json`.
2. Test whether `typescript` `7.1.2` works cleanly with `astro@7.4.7` and `typescript-eslint@8.72.1`; if compatible, upgrade it too — otherwise leave `site/` at `6.0.3` and note why in `site/package.json` or Maintenance notes.
3. Run `bun install` inside `site/` and verify `bun audit --audit-level=high`, `bun run lint`, `bun run typecheck`, and `bun run build`.

**Verify**: `Push-Location site; bun run lint && bun run typecheck && bun run build; Pop-Location` → exit 0.

### Step 3: Fix factual documentation drift across `site/`, `README.md`, `docs/`, `CONTRIBUTING.md`, and desktop Agents copy

1. Update stale tool counts (`55`/`38`/`54` -> `56` total / `39` server / `17` browser) in:
   - `site/content/docs/en/getting-started/introduction.mdx:17`
   - `site/content/docs/en/getting-started/quick-start.mdx:45`
   - `site/content/docs/en/agents/mcp.mdx:6`
   - `site/content/docs/en/prompts/overview.mdx:29`
   - `docs/mobile-feasibility.md:49` (also add `image-vectorize` and `transcribe` rows to its compatibility table).
2. Fix `site/content/docs/en/api/overview.mdx:161,170`: add `image-vectorize` under `image:convert` and document `POST /api/v1/tools/transcribe` under `video:transcribe` (removing `"Nothing yet"`).
3. Align Desktop architecture & configuration docs with native MyGo (`cmd/desktop`, no WebView, no port) and `.env.example`:
   - `site/content/docs/en/concepts/interfaces.mdx:11,23`
   - `site/content/docs/en/getting-started/installation.mdx:25,68`
   - `site/content/docs/en/reference/configuration.mdx:17-22,58-68` (add `TRANSYLO_` fallback mention and `TESSERACT_PATH`, `WHISPER_PATH`, `VTRACER_PATH`, `SOFFICE_PATH`, `OCRMYPDF_PATH`).
4. Make Desktop Agents / MCP copy truthful in `internal/desktopui/i18n_{en,ptbr,es}.go`, `README.md:111`, `docs/desktop-mygo.md:57`, `site/content/docs/en/guide/desktop.mdx:22`, and `site/content/docs/en/mcp/connect.mdx:8`:
   - State clearly that `toolsusy mcp` talks to a running Toolsusy HTTP server (`TOOLSUSY_URL`, default `http://localhost:3000`) rather than reading SQLite directly.
   - Describe the one-click desktop key accurately (grants all tool abilities, revocable from Settings/Account) until per-ability scoping lands in Plan `013`.
   - Replace the 3rd example prompt in `i18n_{en,ptbr,es}.go` (`assistants.example_3`: JSON formatting, which MCP rejects as `browser_only`) with a real pipeline tool prompt (e.g. compressing an image or merging PDFs).
   - Unify the sidebar label to **Agents** across `guide/desktop.mdx` and `mcp/connect.mdx`.
5. Fix stale i18n, dead doc pointers, and `npm run` commands:
   - `CONTRIBUTING.md:16,57` & `site/content/docs/en/contributing/guide.mdx:22` (match `AGENTS.md:56`: web/API/code English-only; native desktop UI translated in EN/PT-BR/ES; remove broken `ROADMAP` link).
   - `docs/desktop-mygo.md:173` (remove broken `STATUS.md` reference), `tests/image_compress_test.go:84` (remove broken `docs/status.md` reference), `app/catalog/image.go:8-15` (remove obsolete `"is empty"` comment).
   - `site/README.md`: replace every `npm run` with `bun run`, fix `content/docs/en/<dir>/<slug>.mdx`, and document `bun run reference` / `reference:check`.
6. Extend `site/scripts/check-doc-claims.test.ts` to assert prose tool counts match `internal/toolkit/tools.json`, then run `bun run last-updated` inside `site/`.

**Verify**: `bun run lint:md && go test -count=1 ./internal/desktopui/... -run TestI18n && Push-Location site; bun run lint && bun run typecheck && bun run check:mdx && bun run test:scripts && bun run test:site && bun run build && bun run check:built; Pop-Location` → exit 0.

## Test plan

- `site/scripts/check-doc-claims.test.ts`: asserts prose tool counts (`56` total / `39` server / `17` browser) match `internal/toolkit/tools.json`.
- `go test -count=1 ./internal/desktopui/... -run TestI18n`: verifies all 3 languages stay in exact key parity.
- `bun run lint:md`: verifies Markdown formatting on `README.md`, `CONTRIBUTING.md`, `docs/*.md`, `site/README.md`.
- Measure and confirm `dist/search-index.json` size reduction (<300 KB vs 489 KB) and landing image size reduction.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `bun run lint:md` exits 0
- [ ] `go test -count=1 ./internal/desktopui/... -run TestI18n` exits 0
- [ ] `Push-Location site; bun run lint && bun run typecheck && bun run check:mdx && bun run test:scripts && bun run test:site && bun run check:last-updated && bun run build && bun run check:built; Pop-Location` exits 0
- [ ] `Select-String -Path site/README.md -Pattern 'npm run'` returns no matches
- [ ] `Select-String -Path site/content/docs/en/ -Pattern '55 tools|38 run on the server|Nothing yet: the server accepts them'` returns no matches
- [ ] `(Get-Item site/dist/search-index.json).Length -lt 320000` evaluates to `True`
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `011` updated

## STOP conditions

Stop and report back (do not improvise) if:

- Upgrading `typescript` to `7.1.2` in `site/` breaks `astro` or `typescript-eslint` — keep `typescript` at `6.0.3` in `site/` and record the reason rather than disabling lint/type checks.
- Removing `desktop-*.png` breaks `rpa/` screenshot assertions or `site/scripts/check-built.ts` — keep `rpa/` and `README.md` consistent or report before touching `rpa/`.
- Any live code in the in-scope files does not match the "Current state" excerpts.

## Maintenance notes

- When Plan `013` ships native Desktop↔MCP connectivity and local CLI/MCP devtools, update the Agents copy and `mcp/connect.mdx` to match the new capabilities.
- If `rpa/` is later run to recapture screenshots, update `rpa/` to emit `.webp` (or run a post-capture WebP conversion) so uncompressed PNGs do not return.
