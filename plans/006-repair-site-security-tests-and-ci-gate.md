# Plan 006: Repair `site/` security advisories, privacy/download bugs, broken lint/tests, and gate `site.yml` in CI

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- .github/workflows/site.yml site/package.json site/tsconfig.json site/eslint.config.mjs site/src/components/Landing.astro site/src/components/ToolboxUnbox.astro site/lib/landing.ts site/lib/trailing-slash.ts site/components/theme-toggle.tsx site/components/sidebar.tsx site/components/mdx/index.tsx site/scripts/`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: LOW
- **Depends on**: none
- **Category**: dx
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

Every automated quality gate in `site/` is currently broken and unexecuted in CI:
1. `.github/workflows/site.yml` grants `actions: write` and `pages: write` to the PR-triggered `build` job and runs only `bun run build` + four `test -f` checks — skipping `lint`, `tsc`, `bun audit`, `check:mdx`, `check:built`, `test:scripts`, and `test:site`.
2. `cd site && bun audit --audit-level=high` exits 1 with 5 vulnerabilities (1 critical + 2 high Windows command/argument injection advisories in `cross-spawn@7.0.6` via `eslint`, plus 2 high advisories in `domutils@3.2.2`).
3. `Landing.astro:240-264` fetches `https://api.github.com/repos/AlexGalhardo/toolsusy/releases/latest` from every visitor's browser and assigns unvalidated `browser_download_url` to `<a href>`, breaking the site's zero-external-origin privacy contract (`check:built`), while static fallback URLs (`toolsusy-0-11-0-*`) 404 because `v0.11.0` shipped as `transylo-*`.
4. ~1,500 lines of dead video-editor (`vukem-video`) template scripts, tests, glossary JSONs, and unused screenshots cause all 20 ESLint errors and 7 of 13 `test:site` failures, leaving the real 858-line generator (`generate-api-docs.ts`, which also has an unescaped `.replace(/.$/, "")` bug at line 227 and emits 78 wide-line warnings) with zero unit tests.
5. `ThemeToggle` calls `localStorage` without `try/catch` (crashing the header island when storage is blocked), `mdx/index.tsx` `Img` omits `withBase`, `trailing-slash.ts` omits `.webp`/`.jpg`/`.pdf`, `sidebar.tsx` overwrites other sections' open groups, and `Landing.astro` has two `"Agents"` nav dots and non-keyboard-accessible zoomable screenshots.

## Current state

Verified observations from live reads and command runs:

- `.github/workflows/site.yml:27-30`: `build` declares `actions: write` and `pages: write` on `pull_request` runs (only `deploy` needs `pages: write` and `id-token: write`).
- `cd site && bun run lint`: fails with 20 `@typescript-eslint/no-unused-vars` errors (19 in `site/scripts/generate-reference.ts`, 1 in `site/scripts/glossary.test.ts:53`).
- `cd site && bun run test:site`: fails on 10 tests across 7 files (`accessibility-page.test.ts`, `api-reference.test.ts`, `check-built.test.ts`, `generate-reference.test.ts`, `mcp-reference.test.ts`, `shortcuts-reference.test.ts`, plus `base-path.test.ts` checking stale `/vukem-video`).
- `cd site && bun audit --audit-level=high`: fails with `cross-spawn@7.0.6` (fixed in `7.1.1`) and `domutils@3.2.2`.
- `site/src/components/Landing.astro:240-264` & `site/lib/landing.ts:39-77`: client-side `fetch("https://api.github.com/...")` + static `toolsusy-0-11-0-*` fallback links.
- `site/scripts/generate-api-docs.ts:227`: `const said = sentence.trim().replace(/.$/, "");` (unescaped dot); lines `727,729` emit single-line JSON causing 78 `check:mdx` wide-line warnings.
- `site/components/theme-toggle.tsx:30,45`: unguarded `localStorage.getItem`/`setItem`.
- `site/lib/trailing-slash.ts:7`: `FILE` regex omits `webp|jpe?g|gif|avif|pdf`.
- `site/components/mdx/index.tsx:52-55`: `Img` passes raw `src` without `withBase(src)`.
- `site/components/sidebar.tsx:41-43,97`: slices `pathname` without `startsWith(site.base)` and overwrites `sessionStorage["sidebar-open"]` globally.
- `site/tsconfig.json:9` excludes `"out"` instead of `"dist"`; `site/eslint.config.mjs:5` lists `.next/**`, `.vercel/**`, `out/**`.

Conventions:

- Package manager is Bun 1.5 (`bun install`, `bun run ...`); never use `npm`.
- Every page in `site/dist/` must load zero external origins (`bun run check:built` enforces this).
- See `.agents/rules/ci.md` for GitHub Actions pinning, least-privilege permissions, and `bun audit` ignore documentation rules.

## Commands you will need

Run inside `site/` (`Push-Location site` ... `Pop-Location`):

| Purpose | Command | Expected on success |
| --- | --- | --- |
| ESLint | `bun run lint` | exit 0, 0 errors |
| Typecheck | `bun run typecheck` | exit 0 |
| Audit | `bun audit --audit-level=high` (or documented `--ignore` if `domutils` has no upstream fix) | exit 0 |
| MDX check | `bun run check:mdx` | exit 0, minimal/zero warnings |
| Reference check | `bun run reference:check` | exit 0 |
| Script & site tests | `bun run test:scripts && bun run test:site` | exit 0, all pass |
| Build & built check | `bun run build && bun run check:built` | exit 0 |

## Scope

**In scope** (the only files you should modify/delete):

- `.github/workflows/site.yml`
- `site/package.json`, `site/bun.lock`, `site/tsconfig.json`, `site/eslint.config.mjs`
- `site/src/components/Landing.astro`, `site/src/components/ToolboxUnbox.astro`, `site/lib/landing.ts`
- `site/components/theme-toggle.tsx`, `site/components/sidebar.tsx`, `site/components/mdx/index.tsx`, `site/lib/trailing-slash.ts`
- `site/scripts/` (delete dead vukem-video scripts/tests: `generate-reference.ts`, `generate-reference.test.ts`, `api-reference.ts`, `mcp-reference.ts`, `mcp-reference.test.ts`, `shortcuts-reference.ts`, `shortcuts-reference.test.ts`, `glossary-pages.ts`, `glossary.test.ts`, `check-command-mentions.ts`, `check-ffmpeg-pin.ts`, `reference-md.ts`, `accessibility-page.test.ts`; fix `api-reference.test.ts`, `check-built.ts`, `check-built.test.ts`, `base-path.test.ts`, `generate-api-docs.ts`, `check-last-updated.ts`; add `generate-api-docs.test.ts` and `trailing-slash.test.ts` cases)
- Delete dead vukem-video glossary & legacy screenshots: `site/content/glossary/`, `site/content/glossary.json`, `site/lib/glossary-data.ts`, `site/components/mdx/term.tsx`, `site/public/screens/{catalogue-search,licenses,api-reference,pdf-crop,video-convert,pixel-art-to-svg,json-format}.webp`
- `site/content/generated/` & `site/content/last-updated.json` (regenerated by `generate-api-docs.ts` and `last-updated.ts`)

**Out of scope** (do NOT touch):

- Landing PNG->WebP conversion, `Toaster`/`groups` bundle optimization, `search-index.json` pruning, and prose doc content corrections (`55`->`56`, `api/overview.mdx`, `site/README.md`) — owned by `plans/011-optimize-site-assets-search-and-fix-docs-drift.md`.
- Go backend and `resources/js/` files.

## Git workflow

- Branch: `advisor/006-repair-site-security-tests-and-ci-gate`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `fix(docs): remove client-side GitHub API fetch and broken static download URLs on landing page`
  - `chore(docs): remove dead vukem-video scripts, glossary data, and unused screenshots`
  - `ci(ci): harden site.yml permissions and run lint, typecheck, audit, and site tests`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Remediate `site/` high/critical dependency advisories and clean config files

1. In `site/package.json`:
   - Add `"cross-spawn": "7.1.1"` under `"overrides"` (alongside `"minimatch"`).
   - Check whether a patched `domutils` version (`>4.0.2`) exists and is compatible with `css-select`; if not, document the exact upstream tracking rationale and `--ignore=GHSA-42h4-gpjh-8xhf --ignore=GHSA-67qx-9g9r-35qr` (build-time SVGO only, never shipped to browsers) matching `.agents/rules/ci.md`.
   - Run `bun install` inside `site/` to refresh `site/bun.lock`.
   - Add `"typecheck": "tsc --noEmit"` and update `"reference"` / `"reference:check"` to `"node scripts/generate-api-docs.ts --coverage"` / `"node scripts/generate-api-docs.ts --check --coverage"`. Remove dead scripts (`check:command-mentions`, `check:ffmpeg-pin`).
2. In `site/tsconfig.json:9`, replace `"out"` with `"dist"`. In `site/eslint.config.mjs:5`, replace `.next/**`, `.vercel/**`, `out/**` with `dist/**`, `.astro/**`.

**Verify**: `Push-Location site; bun run typecheck; bun audit --audit-level=high; Pop-Location` → `typecheck` exits 0, `cross-spawn` advisories are 0.

### Step 2: Remove client-side `api.github.com` fetch and fix static OS download URLs & landing a11y

1. In `site/src/components/Landing.astro:238-264`, delete the client-side `fetch("https://api.github.com/repos/AlexGalhardo/toolsusy/releases/latest")` script block so the landing page makes zero third-party network requests.
2. In `site/lib/landing.ts:39-77`, fix `osDownloads`: while `rootPkg.version === "0.11.0"` (whose published GitHub release assets are `transylo-0-11-0-*`), either point directly to `releasesUrl` (`https://github.com/AlexGalhardo/toolsusy/releases/latest`) or resolve the exact asset prefix cleanly (avoiding hardcoded 404 `toolsusy-0-11-0-*` URLs), and remove the ineffective cross-origin `download` attribute on `Landing.astro:66,193`.
3. In `site/lib/landing.ts:360` & `site/src/components/Landing.astro:12-18`: rename `assistants-screen`'s `nav` label (e.g. `"In-app agents"`) so there are no duplicate `"Agents"` dots.
4. In `site/src/components/Landing.astro:117-127,197-210,271-315`: wrap zoomable screenshots in `<button type="button">` (or add `tabindex="0"` + `Enter`/`Space` handling), move focus into the lightbox close button on open and restore focus to the trigger element on close. In `site/src/components/ToolboxUnbox.astro:611`, guard `if (typeof IntersectionObserver !== "undefined")`.

**Verify**: `Push-Location site; bun run build; Pop-Location` → exit 0, and `Select-String -Path site/dist/index.html -Pattern 'api\.github\.com'` returns no matches.

### Step 3: Delete dead `vukem-video` scripts, glossary files, and unused `.webp` screenshots

1. Verify zero `<Term` usages in `site/content/` (`Select-String -Path site/content/**/*.mdx -Pattern '<Term'`).
2. Delete the dead vukem-video files listed in Scope (`generate-reference*`, `api-reference.ts`, `mcp-reference*`, `shortcuts-reference*`, `glossary-pages.ts`, `glossary.test.ts`, `check-command-mentions.ts`, `check-ffmpeg-pin.ts`, `reference-md.ts`, `accessibility-page.test.ts`, `site/content/glossary/`, `site/content/glossary.json`, `site/lib/glossary-data.ts`, `site/components/mdx/term.tsx`, and the 7 unused legacy `.webp` files in `site/public/screens/`).
3. Remove the dead `Term` export from `site/components/mdx/index.tsx` and the dead `sourceRegistry()` import/call from `site/scripts/check-built.ts`.
4. Update `site/package.json`'s `test:site` list to include only active test files (plus the new `scripts/generate-api-docs.test.ts` from Step 5).

**Verify**: `Push-Location site; bun run lint && bun run typecheck; Pop-Location` → exit 0 with 0 ESLint errors.

### Step 4: Fix `ThemeToggle`, base-path handling, `check:built`, and `generate-api-docs.ts`

1. `site/components/theme-toggle.tsx:30,45`: wrap `localStorage.getItem` and `localStorage.setItem` in `try/catch` (matching `Base.astro:65-72`).
2. `site/components/mdx/index.tsx:52-55`: apply `withBase(src)` when `src` starts with `/` in `Img`.
3. `site/lib/trailing-slash.ts:7`: add `webp|jpe?g|gif|avif|pdf` to `FILE`.
4. `site/components/sidebar.tsx:41-43,97`: check `pathname.startsWith(site.base)` before slicing, and merge section keys into `sessionStorage["sidebar-open"]` instead of overwriting other sections.
5. `site/scripts/generate-api-docs.ts`:
   - Line 227: fix `.replace(/.$/, "")` -> `.replace(/\.$/, "")`.
   - Lines 727,729: pretty-print `rpc(...)` and `JSON.stringify(result, null, 2)` so generated MCP pages stop emitting 78 `check:mdx` wide-line warnings.
   - Re-run `node scripts/generate-api-docs.ts --coverage` inside `site/`.
6. `site/scripts/check-built.ts`:
   - Update `INERT_HOSTS` (`:18-48`) to drop stale vukem-video hosts and include real external docs hosts (`bun.com`, `jqlang.org`, `tus.io`, `www.rfc-editor.org`, `example.com`).
   - Align `SEARCH_EXPECTATIONS` / `"device links"` ranking so `bun run check:built` exits 0.
7. `site/scripts/check-last-updated.ts:87`: change `"Run npm run last-updated in site/"` to `"Run bun run last-updated in site/"`, and run `bun run last-updated` to refresh `site/content/last-updated.json` (which currently fails on `contributing/guide.mdx`).

**Verify**: `Push-Location site; bun run check:mdx && bun run reference:check && bun run build && bun run check:built; Pop-Location` → all exit 0.

### Step 5: Repair `test:site` tests, add `generate-api-docs.test.ts`, and gate `.github/workflows/site.yml`

1. Update `site/scripts/api-reference.test.ts` (keep `code-samples.ts` tests, update expected env var from `VUKEM_VIDEO_KEY` to `TOOLSUSY_API_KEY`, handle Windows `python3` alias exit `9009` as "not installed", and remove the dead `web/app/http/endpoints.go` test).
2. Update `site/scripts/check-built.test.ts:127-143` to test Toolsusy's real `SEARCH_EXPECTATIONS` (`"pdf crop"`, `"device links"`) instead of `"trim split and move clips"` / `"keyframes"`.
3. Update `site/scripts/base-path.test.ts` to assert `/toolsusy` (not `/vukem-video`) and isolate `.astro` cache/temp output between the two builds so the second build does not fail with `ERR_MODULE_NOT_FOUND`.
4. Create `site/scripts/generate-api-docs.test.ts` testing `describe()` (preserving final letter when no trailing period), `exampleOf()`, `slug`, `neutral()`, and pretty-printed MCP JSON.
5. In `.github/workflows/site.yml`:
   - Line 27-30: reduce `build.permissions` to `contents: read` only (remove `actions: write` and `pages: write` — `deploy` keeps `pages: write` and `id-token: write`).
   - Add `fetch-depth: 0` on `actions/checkout` (needed for `check:last-updated`).
   - Run `bun run lint`, `bun run typecheck`, `bun audit --audit-level=high` (with documented `domutils` ignore ONLY if no upstream patch exists), `bun run check:mdx`, `bun run reference:check`, `bun run test:scripts`, `bun run test:site`, `bun run check:last-updated`, `bun run build`, and `bun run check:built`.

**Verify**: `Push-Location site; bun run lint && bun run typecheck && bun run check:mdx && bun run reference:check && bun run test:scripts && bun run test:site && bun run build && bun run check:built; Pop-Location` → exit 0, 0 failures.

## Test plan

- `site/scripts/generate-api-docs.test.ts` (new): tests `describe` trailing-period regex fix, `neutral` URL sanitization, and formatted JSON output.
- `site/scripts/trailing-slash.test.ts`: add cases for `.webp`, `.jpg`, `.pdf`.
- Existing repaired suites: `test:scripts`, `test:site` (including `api-reference.test.ts`, `check-built.test.ts`, `base-path.test.ts`, `link-anchors.test.ts`, `markdown-twin.test.ts`, `check-doc-claims.test.ts`, `latest-release.test.ts`, `require-bun.test.ts`).
- Verification: full command chain in Step 5 exits 0.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `Push-Location site; bun run lint; Pop-Location` exits 0
- [ ] `Push-Location site; bun run typecheck; Pop-Location` exits 0
- [ ] `Push-Location site; bun run test:scripts && bun run test:site; Pop-Location` exits 0
- [ ] `Push-Location site; bun run build && bun run check:built; Pop-Location` exits 0
- [ ] `Push-Location site; bun run reference:check && bun run check:mdx; Pop-Location` exits 0
- [ ] `Select-String -Path .github/workflows/site.yml -Pattern 'actions: write'` returns no matches
- [ ] `Select-String -Path site/src/components/Landing.astro -Pattern 'api\.github\.com'` returns no matches
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `006` updated

## STOP conditions

Stop and report back (do not improvise) if:

- Any MDX page in `site/content/` actually uses `<Term` or links to `/docs/glossary/<topic>` (besides `how-to-use`).
- `actions/upload-pages-artifact@v5` documents requiring `pages: write` or `actions: write` (verify workflow docs; `upload-pages-artifact` only uploads an Actions artifact, which needs `contents: read`).
- Any live code in the in-scope files does not match the "Current state" excerpts.

## Maintenance notes

- Plan `011` builds on this verified baseline to convert landing PNGs to WebP, reduce `search-index.json` size, trim dead `Toaster`/props overhead, and fix factual prose drift across docs.
- Remember to remove any documented `domutils` audit `--ignore` as soon as `css-select`/`domutils` publishes a patched release.
