# Plan 005: Stop bundling test files in Vite production assets and fix critical web frontend bugs

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- vite.config.ts package.json resources/css/app.css resources/js/app.tsx resources/js/lib/dev/schema.ts resources/js/lib/dev/diff.ts resources/js/lib/dev/convert.ts resources/js/lib/dev/crypto.ts resources/js/lib/forms/pdf.ts resources/js/lib/toolForm.ts resources/js/components/ConversionQueue.tsx resources/js/pages/Tools/ToolForm.tsx resources/js/pages/Tools/VideoDownload.tsx resources/js/pages/Account/Index.tsx`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: LOW
- **Depends on**: none
- **Category**: bug
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

Several verified, user-visible bugs and a 208 KB production asset leak affect the React/Inertia web frontend today:
1. `@inertiajs/vite` resolves `./pages/**/*.tsx` without excluding `*.test.tsx`, so `bun run build` bundles 4 page test files and ~208 KB of `react-dom/server` (`_server.browser-*.js`) into `resources/public/build/` and the embedded Go binary.
2. `resources/js/lib/dev/schema.ts` overflows the call stack (`RangeError`) on valid JSON Schemas with `$ref` inside `anyOf`/`oneOf`/`not`, and `schema.ts`/`diff.ts`/`convert.ts` check `k in obj` instead of `Object.hasOwn`, leaking `Object.prototype` keys.
3. `ToolForm.tsx` never resets `values`, `staged`, `jobs`, `downloads`, or `problem` when navigating between tools sharing `Tools/ToolForm` (carrying PDF passwords or staged files across tools), leaves `await uploads()` outside `try/catch`, and `pdf-split` `ranges` mode has no `ranges` input field (always returning HTTP 422).
4. Fifteen `<select>`/`<input>` controls across `AudioConvert`, `ImageConvert`, `VideoConvert`, and `VideoToGif` use an undefined `.input` CSS class, and `Account/Index.tsx:482` uses undefined `hover:border-danger`.
5. `ConversionQueue.tsx:189` hardcodes `.svg` on download links for every tool and recreates `setInterval` every second; `JwtTool` crashes React render (`RangeError: Invalid time value`) on out-of-range numeric timestamp claims; `app.tsx` contradicts `app.html`/`DESIGN.md`'s dark-by-default theme and uses off-palette `#4f46e5` for Inertia's progress bar; `VideoDownload.tsx` renders external thumbnails without `https:` validation or `referrerPolicy="no-referrer"`.

## Current state

Verified excerpts from the live codebase:

- `vite.config.ts:8-15` — calls `inertia()` with default `./pages/**/*.tsx`, bundling `resources/js/pages/Account/accountStatus.test.tsx`, `twoFactor.test.tsx`, `Auth/ForgotPassword.test.tsx`, and `Licenses.test.tsx` (plus `react-dom/server`) into `resources/public/build/.vite/manifest.json`.
- `resources/js/lib/dev/schema.ts:135-149`:
  ```ts
  if (Array.isArray(s.anyOf) && !s.anyOf.some((sub) => validate2(root, sub, v, depth).length === 0)) fail("matches none of the anyOf options");
  ...
  function validate2(root: Obj, sub: unknown, v: unknown, depth: number): Issue[] {
    if (depth > 50) throw new Error("the schema nests too deeply or refers to itself");

    return validate(isObj(sub) && "$ref" in sub ? { ...root, ...sub } : sub, v);
  }
  ```
  `{ ...root, ...sub }` re-copies `root.anyOf` onto `sub`, causing immediate stack overflow even on non-recursive `$defs` schemas.
- `resources/js/pages/Tools/ToolForm.tsx:66-72,188,212-216` — state (`values`, `staged`, `jobs`, `downloads`, `problem`) persists across `tool.name` navigations; `await uploads()` is outside `try/catch`; `upload()` receives no `AbortController`.
- `resources/js/lib/forms/pdf.ts:40-53` — `"pdf-split"` defines `mode` (`["every", "ranges"]`) and `every`, omitting `ranges` (required by `app/tools/pdf.go:147,183` when `mode === "ranges"`).
- `resources/js/pages/Tools/{AudioConvert,ImageConvert,VideoConvert,VideoToGif}.tsx` — 15 elements use `className="input ..."`, undefined in `resources/css/app.css`. `resources/js/pages/Account/Index.tsx:482` uses `hover:border-danger` (`app.css` defines `--color-bad`).
- `resources/js/components/ConversionQueue.tsx:168-190`:
  ```tsx
  useEffect(() => {
    if (left <= 0) return;
    const timer = setInterval(() => setLeft(expiresIn(conversion.expires_at)), 1000);
    return () => clearInterval(timer);
  }, [conversion.expires_at, left]);
  ...
  <a href={href} download={name.replace(/\.[^.]+$/, "") + ".svg"} ...>
  ```
- `resources/js/lib/dev/crypto.ts:261-266` — `new Date(seconds * 1000)` returns an invalid `Date` on large numbers (`1e20`), causing `Secrets.tsx:233,236,237` `.toISOString()` to throw `RangeError`.
- `resources/js/app.tsx:10,24` — uses `matchMedia("(prefers-color-scheme: dark)").matches` (contradicting `resources/views/app.html:26-28` and `resources/js/lib/theme.ts:34`) and `progress: { color: "#4f46e5" }` instead of `var(--color-signal)`.
- `resources/js/pages/Tools/VideoDownload.tsx:278-286` — `<img src={media.thumbnail} ... />` without `https:` check or `referrerPolicy="no-referrer"`.

Conventions & constraints (from `DESIGN.md`):

- Dark is the default when system preference is unset (`!matchMedia("(prefers-color-scheme: light)").matches`).
- Accent color is `--color-signal`; destructive/error color is `--color-bad`.
- Package manager is Bun 1.5 (`bun run check`, `bun run build`).

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Typecheck | `bun run typecheck` | exit 0 |
| Frontend tests | `bun run test` | exit 0, all pass |
| Markdown lint | `bun run lint:md` | exit 0 |
| Combined check | `bun run check` | exit 0 |
| Production build | `bun run build` | exit 0; no `*.test.*` or `server.browser` in `resources/public/build/.vite/manifest.json` |

## Scope

**In scope** (the only files you should modify/move):

- `resources/js/pages/Account/{accountStatus,twoFactor}.test.tsx`, `resources/js/pages/Auth/{ForgotPassword.test.tsx,submitClass.test.ts,verifyCopy.test.ts}`, `resources/js/pages/Licenses.test.tsx` (move out of `resources/js/pages/` to `resources/js/__tests__/pages/...` so `@inertiajs/vite` never scans them, updating their relative imports)
- `resources/js/lib/dev/schema.ts`, `resources/js/lib/dev/schema.test.ts`, `resources/js/lib/dev/diff.ts`, `resources/js/lib/dev/convert.ts`, `resources/js/lib/dev/crypto.ts`, `resources/js/lib/dev/crypto.test.ts`
- `resources/js/pages/Tools/ToolForm.tsx`, `resources/js/lib/forms/pdf.ts`, `resources/js/lib/toolForm.ts`, `resources/js/lib/toolForm.test.ts`
- `resources/css/app.css`, `resources/js/pages/Account/Index.tsx`
- `resources/js/components/ConversionQueue.tsx`
- `resources/js/app.tsx`
- `resources/js/pages/Tools/VideoDownload.tsx`

**Out of scope** (do NOT touch):

- Consolidating the 5 upload/SSE hooks (`toolRun.ts`, `SpriteRun.tsx`, `PixelsToSvg.tsx`, `VideoEdit.tsx`), `SpriteSplit`/`SpriteBuild`, `CommandPalette`, auth component token refactor, and removing unused npm deps — owned by `plans/010-consolidate-web-runs-a11y-and-frontend-tests.md`.
- `resources/public/build/` — gitignored build output (only inspect after `bun run build`).
- Go backend files and `site/`.

## Git workflow

- Branch: `advisor/005-fix-web-bundle-leak-schema-and-toolform-bugs`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `perf(ui): move page tests out of resources/js/pages to exclude test chunks from Vite bundle`
  - `fix(ui): fix JSON Schema $ref recursion, prototype checks, and JWT invalid date crash`
  - `fix(ui): reset ToolForm across tool navigations, add pdf-split ranges field, and define .input styles`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Move page test files out of `resources/js/pages/` so `@inertiajs/vite` stops bundling them

1. Move all `*.test.ts` / `*.test.tsx` files currently inside `resources/js/pages/` into `resources/js/__tests__/pages/` preserving subdirectory structure (e.g. `resources/js/__tests__/pages/Account/twoFactor.test.tsx`, `resources/js/__tests__/pages/Auth/ForgotPassword.test.tsx`, `resources/js/__tests__/pages/Licenses.test.tsx`), and update their relative import paths.
2. Confirm `bun test resources/js ./scripts/require-bun.test.ts` still discovers and runs the exact same 132+ tests.
3. Run `bun run build` and verify `resources/public/build/.vite/manifest.json` contains **zero** matches for `.test.` or `server.browser`.

**Verify**: `bun run test && bun run build` → exit 0, and `Select-String -Path resources/public/build/.vite/manifest.json -Pattern '\.test\.|server\.browser'` returns no matches.

### Step 2: Fix JSON Schema `$ref` stack overflow, prototype key leaks, and `JwtTool` invalid dates

1. In `resources/js/lib/dev/schema.ts`:
   - Refactor `validate(root, instance)` so its inner `walk(s, v, path, depth, outIssues)` accepts a target `Issue[]` slice and always resolves `$ref` against the original `root` (passing `depth + 1` into `anyOf`/`oneOf`/`not` sub-validations without calling `validate(...)` recursively or spreading `{ ...root, ...sub }`).
   - Replace `k in v` / `k in props` / `"$ref" in s` checks with `Object.hasOwn(...)` in `schema.ts`, `resources/js/lib/dev/diff.ts:79-80`, and `resources/js/lib/dev/convert.ts:416`.
2. In `resources/js/lib/dev/crypto.ts:260-266` (`decodeJwt`):
   - Check `typeof seconds === "number" && Number.isFinite(seconds)` and verify `!Number.isNaN(d.getTime())` before returning `d` (return `undefined` if out of `Date` range).
3. Add regression tests in `resources/js/lib/dev/schema.test.ts` (for `$ref` inside `anyOf`, `oneOf`, `not`, nested `$ref`, and `constructor`/`toString` property keys) and `resources/js/lib/dev/crypto.test.ts` (for `exp: 1e20`).

**Verify**: `bun test resources/js/lib/dev/` → exit 0, all tests pass including new cases.

### Step 3: Reset `ToolForm` on tool navigation, handle `uploads()` errors, abort unstaged uploads, and add `pdf-split` `ranges` field

1. In `resources/js/pages/Tools/ToolForm.tsx`:
   - Export a thin outer `ToolForm(props: Props)` wrapper that renders `<ToolFormBody key={props.tool.name} {...props} />` so navigating between any two `Tools/ToolForm` pages cleanly resets `values`, `staged`, `jobs`, `downloads`, and `problem` and runs unmount cleanup (stopping watchers and aborting active uploads).
   - Track a `Map<string, AbortController>` in a ref for active staged uploads, pass `signal: controller.signal` into `upload(...)`, abort on `unstage(key)` and on unmount, and wrap `await uploads()` inside the `try/catch` block in `stage` so failures set `item.error` instead of leaving `"uploading…"` stuck forever.
2. In `resources/js/lib/forms/pdf.ts:40-53` (`"pdf-split"`):
   - Add a `ranges` field (e.g. `{ name: "ranges", label: "Page ranges", kind: "textarea", placeholder: "1-3\n4-6", help: "Used when mode is ranges. One range per line or comma-separated." }`).
3. In `resources/js/lib/toolForm.ts` (`optionsFrom`):
   - Convert `ranges` string input for `pdf-split` into `string[]` (splitting on newlines/commas, trimming, dropping empty lines) when `mode === "ranges"` (matching `app/tools/pdf.go:147,183`).
4. Add unit tests in `resources/js/lib/toolForm.test.ts` verifying `pdf-split` `ranges` conversion.

**Verify**: `bun run typecheck && bun test resources/js/lib/toolForm.test.ts` → exit 0.

### Step 4: Define `.input` styles, fix `hover:border-danger`, fix `ConversionQueue`, `app.tsx`, and `VideoDownload` thumbnails

1. In `resources/css/app.css`: add `.input` inside `@layer components` matching the app's instrument palette tokens (`rounded-field border border-edge bg-surface px-3 py-2 text-sm text-ink focus:border-signal focus:outline-none`, respecting dark mode and disabled state).
2. In `resources/js/pages/Account/Index.tsx:482`: change `hover:border-danger` to `hover:border-bad`.
3. In `resources/js/components/ConversionQueue.tsx`:
   - Line 189: replace `download={name.replace(/\.[^.]+$/, "") + ".svg"}` with bare `download` (letting the server's `Content-Disposition` header from `app/controllers/uploads.go:229` supply the real extension and filename).
   - Lines 168-176: remove `left` from the `useEffect` dependency array (`[conversion.expires_at]`), clearing the interval inside the tick callback when `next <= 0`.
4. In `resources/js/app.tsx`:
   - Line 10: align default theme resolution with `resources/views/app.html:26-28` and `resources/js/lib/theme.ts:34` (`!matchMedia("(prefers-color-scheme: light)").matches`).
   - Line 24: set `progress: { color: "var(--color-signal)" }`.
5. In `resources/js/pages/Tools/VideoDownload.tsx:278-286`:
   - Validate `media.thumbnail` with a small `safeHttpsUrl(url: string): string | null` helper using `new URL(url)` allowing only `protocol === "https:"`, and add `referrerPolicy="no-referrer"` to the `<img>`.

**Verify**: `bun run check && bun run build` → exit 0, all tests pass, markdown lint passes, Vite build succeeds.

## Test plan

- `resources/js/lib/dev/schema.test.ts`: `$ref` inside `anyOf`/`oneOf`/`not`, nested `$ref`, `Object.prototype` keys (`toString`, `constructor`).
- `resources/js/lib/dev/crypto.test.ts`: JWT with `exp: 1e20` returns `expiresAt: undefined` instead of invalid `Date`.
- `resources/js/lib/toolForm.test.ts`: `pdf-split` with `mode: "ranges"` serializes `ranges` to `string[]`.
- Bundle verification: `resources/public/build/.vite/manifest.json` contains zero test files and zero `server.browser` chunks.
- Verification: `bun run check && bun run build` → all pass.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `bun run check` exits 0
- [ ] `bun run build` exits 0
- [ ] `Select-String -Path resources/public/build/.vite/manifest.json -Pattern '\.test\.|server\.browser'` returns no matches
- [ ] `Select-String -Path resources/js/pages/Account/Index.tsx -Pattern 'hover:border-danger'` returns no matches
- [ ] `Select-String -Path resources/js/components/ConversionQueue.tsx -Pattern '\+ "\.svg"'` returns no matches
- [ ] `Select-String -Path resources/js/app.tsx -Pattern '#4f46e5'` returns no matches
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `005` updated

## STOP conditions

Stop and report back (do not improvise) if:

- Moving `*.test.tsx` files out of `resources/js/pages/` breaks any Go test in `tests/` or any path assertion inside the moved tests that cannot be updated via relative import fixes.
- Any live code in the in-scope files does not match the "Current state" excerpts.
- `bun run check` or `bun run build` fails twice after a reasonable fix attempt.

## Maintenance notes

- Keep all future page tests under `resources/js/__tests__/pages/` so `@inertiajs/vite` never pulls test harnesses or `react-dom/server` back into the production bundle.
- Plan `010` consolidates `ToolForm`, `SpriteRun`, `PixelsToSvg`, `VideoEdit`, and `toolRun.ts` onto a single shared lifecycle hook.
