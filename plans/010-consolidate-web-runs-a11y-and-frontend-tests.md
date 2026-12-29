# Plan 010: Consolidate web upload/SSE hooks, fix Sprite/Download races, align `DESIGN.md` a11y/tokens, drop unused UI deps, and add frontend tests

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- package.json components.json resources/js/lib/toolRun.ts resources/js/lib/conversions.ts resources/js/lib/toolForm.ts resources/js/components/SpriteRun.tsx resources/js/components/ConversionQueue.tsx resources/js/components/CommandPalette.tsx resources/js/components/Field.tsx resources/js/components/PasswordField.tsx resources/js/components/PasswordStrength.tsx resources/js/components/SocialSignIn.tsx resources/js/components/ui/button.tsx resources/js/pages/Tools/PixelsToSvg.tsx resources/js/pages/Tools/VideoEdit.tsx resources/js/pages/Tools/VideoDownload.tsx resources/js/pages/Tools/SpriteSplit.tsx resources/js/pages/Tools/SpriteBuild.tsx resources/js/pages/Account/TwoFactor.tsx`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P2
- **Effort**: M
- **Risk**: MED
- **Depends on**: plans/005-fix-web-bundle-leak-schema-and-toolform-bugs.md
- **Category**: tech-debt
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

Beyond the critical fixes in Plan `005`, the React/Inertia frontend carries lifecycle races, duplicated API/SSE plumbing, unused dependencies, `DESIGN.md` accessibility gaps, and missing test coverage:
1. Five separate copies of the tus-upload -> `findUpload` -> SSE `watch` -> `show` -> `/result` loop (`toolRun.ts`, `SpriteRun.tsx`, `PixelsToSvg.tsx`, `VideoEdit.tsx`, `ToolForm.tsx`) have drifted: `SpriteRun` lacks upload `AbortController` so cancelled uploads still convert on the server; unmount cleanup never aborts in-flight uploads or prevents post-unmount `EventSource` leaks; `ConversionQueue.tsx:208` allows removing a row mid-`"submitting"`; `findUpload` can claim the same upload ID twice on concurrent identical uploads; and `VideoDownload.tsx` has probe/submit races and double-submit buttons.
2. `SpriteSplit.tsx` and `SpriteBuild.tsx` leak `blob:` object URLs on fast re-drops/unmount, trap users in an uncheckable `css`+`trim` state, ignore `limits.maxSheetSize` (`limits.maxSheetSize ? 8192 : 8192`), swallow `capabilities()` errors silently, and render unassociated `<label>` elements.
3. `@base-ui/react` has zero imports in `resources/js/`, `@radix-ui/react-slot` is pulled into the bundle solely for an unused `Button` `asChild` prop, and `components.json` still lists `"iconLibrary": "lucide"`.
4. Auth/Error views still use hardcoded raw Tailwind colors (`indigo-*`, `zinc-*`, `red-*`), `Field` strips focus rings without `aria-invalid`/`aria-describedby`/`role="alert"`, `PasswordField`/`PasswordStrength` violate the 24px / 1.75-stroke icon rule, and `CommandPalette` neither restores focus on close nor traps Tab focus.
5. `upload.ts` (`upload()`), `conversions.ts`, and `toolRun.ts` have zero behavioural unit tests.

## Current state

Verified excerpts from the live codebase:

- `resources/js/lib/toolRun.ts:53-250`, `components/SpriteRun.tsx:34-192`, `pages/Tools/PixelsToSvg.tsx:39-210`, `pages/Tools/VideoEdit.tsx:50-247` — duplicated upload/watch/settle flows lacking unmount upload abort & post-unmount mounted guard; `ConversionQueue.tsx:208` omits `"submitting"` from `running`; `lib/toolForm.ts:36-61` duplicates `request()` from `lib/conversions.ts:92-120`.
- `resources/js/pages/Tools/VideoDownload.tsx:142-214`: `onProbe` neither calls `stopWatching.current?.()` nor aborts stale probes; `onChoose` has no `submitting` state while `submitVideoDownload` awaits.
- `resources/js/pages/Tools/SpriteSplit.tsx:157-163,314-354,557-579,620-627` & `SpriteBuild.tsx:48-50,187,322-329`: unguarded `sheetSize(next).then(setSheet)`, `Image` re-decoded on every grid keystroke, `disabled={refused}` trapping checked `"css"`, `max={limits.maxSheetSize ? 8192 : 8192}`, swallowed `capabilities().catch(() => undefined)`, `<label className="label block">` without `htmlFor`.
- `package.json:25,27` & `resources/js/components/ui/button.tsx:1,30-35`: unused `@base-ui/react` and unused `asChild` (`@radix-ui/react-slot`). `components.json:20`: `"iconLibrary": "lucide"`.
- `resources/js/components/{Field,PasswordField,PasswordStrength,SocialSignIn,CommandPalette}.tsx` & `pages/Auth/*`, `pages/Error.tsx`, `pages/Dashboard.tsx`, `pages/Account/TwoFactor.tsx`: raw Tailwind colors (`indigo-*`/`zinc-*`/`red-*`), missing ARIA error linkage on `Field`, non-24px/1.75 icons, missing focus restore & trap in `CommandPalette`.

Conventions & constraints (from `DESIGN.md`):

- Palette tokens in `resources/css/app.css`: `surface`, `raised`, `sunken`, `edge`, `ink`, `ink-soft`, `ink-faint`, `signal`, `ok`, `warn`, `bad`.
- Authored inline SVG icons in `resources/js/components/Icon.tsx`: 24px grid, `strokeWidth={1.75}`, round caps.
- Package manager is Bun 1.5 (`bun install`, `bun run check`, `bun run build`).

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Typecheck | `bun run typecheck` | exit 0 |
| Tests | `bun run test` | exit 0, all pass |
| Combined check | `bun run check` | exit 0 |
| Production build | `bun run build` | exit 0 |
| Audit | `bun audit --audit-level=high` | exit 0 |

## Scope

**In scope** (the only files you should modify/create):

- `package.json`, `bun.lock`, `components.json`, `resources/js/components/ui/button.tsx`
- `resources/js/lib/conversions.ts`, `resources/js/lib/toolForm.ts`, `resources/js/lib/toolRun.ts`
- `resources/js/components/ConversionQueue.tsx`, `resources/js/components/SpriteRun.tsx`, `resources/js/components/Icon.tsx`, `resources/js/components/Field.tsx`, `resources/js/components/PasswordField.tsx`, `resources/js/components/PasswordStrength.tsx`, `resources/js/components/SocialSignIn.tsx`, `resources/js/components/CommandPalette.tsx`
- `resources/js/pages/Tools/{PixelsToSvg,VideoEdit,VideoDownload,SpriteSplit,SpriteBuild}.tsx`
- `resources/js/pages/{Dashboard,Error}.tsx`, `resources/js/pages/Auth/{Login,Register,CheckEmail,ForgotPassword,ResetPassword}.tsx`, `resources/js/pages/Account/TwoFactor.tsx`
- New/updated unit tests: `resources/js/lib/upload.test.ts`, `resources/js/lib/conversions.test.ts` (create), `resources/js/lib/toolRun.test.ts` (create), `resources/js/components/ui/button.test.ts`

**Out of scope** (do NOT touch):

- `resources/js/pages/Tools/ToolForm.tsx`, `resources/js/lib/dev/*`, `resources/css/app.css`, `resources/js/app.tsx` — owned by Plan `005`.
- `clients/typescript/client.ts` (generated file — do not hand-edit).
- Go backend and `site/`.

## Git workflow

- Branch: `advisor/010-consolidate-web-runs-a11y-and-frontend-tests`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `refactor(ui): consolidate conversion upload/SSE lifecycle onto useToolRuns and fix unmount leaks`
  - `fix(ui): fix VideoDownload races and SpriteSplit/SpriteBuild URL leaks and a11y`
  - `chore(deps): remove unused @base-ui/react and @radix-ui/react-slot from root frontend`
  - `fix(ui): align auth views, Field, and CommandPalette with DESIGN.md tokens and accessibility`
  - `test(ui): add unit tests for upload, conversions API, and useToolRuns lifecycle`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Consolidate `request()` and `useToolRuns`, fix upload abort/unmount `EventSource` leaks, and fix `VideoDownload`

1. Export `request` from `resources/js/lib/conversions.ts` and reuse it in `resources/js/lib/toolForm.ts` (removing the duplicate copy).
2. Enhance `resources/js/lib/toolRun.ts` (`useToolRuns`):
   - Track a `mounted` ref and a `Map<string, AbortController>` for active uploads; abort all active uploads and stop all watchers on unmount; never open a new `EventSource` after unmount or after a row is removed/cancelled.
   - Track a `claimedIds` ref (`Set<string>`) in `findUpload` so two concurrent identical-size/name uploads never claim the same server upload ID.
   - Support `note` propagation and optional multi-file `results` callback so `PixelsToSvg.tsx`, `VideoEdit.tsx`, and `SpriteRun.tsx` can delegate cleanly to `useToolRuns` instead of maintaining separate copies.
3. In `resources/js/components/ConversionQueue.tsx:208`: include `job.stage === "submitting"` in `running` so a job cannot be removed mid-submit.
4. In `resources/js/pages/Tools/VideoDownload.tsx:142-214`:
   - Track a probe `AbortController` and `mounted` ref; abort previous probes and call `stopWatching.current?.()` on a new `onProbe` and on unmount.
   - Add a `submitting` state boolean set during `onChoose` so choice buttons disable immediately while `submitVideoDownload` awaits, preventing double submissions.

**Verify**: `bun run typecheck && bun run test` → exit 0.

### Step 2: Fix `SpriteSplit` and `SpriteBuild` URL leaks, `css`+`trim` trap, `maxSheetSize`, and form labels

1. `resources/js/pages/Tools/SpriteSplit.tsx`:
   - Guard `sheetSize(next).then(...)` with a monotonic sequence ref and `mounted` ref; call `URL.revokeObjectURL(url)` if superseded or unmounted.
   - Decode the preview `Image` in a `useEffect([sheet.url])` and store the loaded image in state/ref, redrawing `<canvas>` synchronously in a separate `useEffect([img, grid])` so keystrokes never trigger competing async decodes.
   - When `"Trim each frame"` is toggled on, automatically remove incompatible formats (such as `"css"`) from selected outputs — or allow unchecking when `picked` — so users are never trapped in an uncheckable disabled state.
   - Show an inline error message when `capabilities()` fails instead of `.catch(() => undefined)`.
   - Wire `useId()` and `htmlFor` in `Field` (both `SpriteSplit.tsx:620-627` and `SpriteBuild.tsx:322-329`).
2. `resources/js/pages/Tools/SpriteBuild.tsx`:
   - Line 187: fix `max={limits.maxSheetSize ? 8192 : 8192}` to `max={limits.maxSheetSize ?? 8192}`.
   - Show an inline error message when `capabilities()` fails.

**Verify**: `bun run typecheck && bun run test` → exit 0.

### Step 3: Remove unused `@base-ui/react` and `@radix-ui/react-slot` and align `components.json`

1. Verify zero imports of `@base-ui/react` in `resources/js/` and zero usages of `asChild` on `<Button>` across `resources/js/`.
2. Simplify `resources/js/components/ui/button.tsx` to render `<button>` directly without `@radix-ui/react-slot` / `Slot`.
3. Remove `@base-ui/react` and `@radix-ui/react-slot` from root `package.json`, run `bun install` in the repo root to update `bun.lock`, and update `components.json:20` (`"iconLibrary": "custom"` or remove `"lucide"`).

**Verify**: `bun run check && bun run build && bun audit --audit-level=high` → exit 0.

### Step 4: Align Auth/Error views, `Field`, icons, and `CommandPalette` with `DESIGN.md`

1. Migrate hardcoded raw Tailwind colors (`indigo-*`, `zinc-*`, `red-*`, `emerald-*`, `amber-*`, `lime-*`) in `Field.tsx`, `PasswordField.tsx`, `PasswordStrength.tsx`, `SocialSignIn.tsx`, `Dashboard.tsx`, `Error.tsx`, `Auth/{Login,Register,CheckEmail,ForgotPassword,ResetPassword}.tsx` to `app.css` semantic tokens (`border-edge`, `focus:border-signal`, `text-signal`, `text-bad`, `text-ok`, `text-warn`, `text-ink-soft`, `bg-raised`, `bg-sunken`).
2. In `resources/js/components/Field.tsx`: preserve a visible focus ring (`focus-visible:outline-2 focus-visible:outline-signal` or matching `CodeField`), add `useId()` for error description IDs, set `aria-invalid={Boolean(error)}`, `aria-describedby`, and `role="alert"` on the error message. In `pages/Account/TwoFactor.tsx:128-145`, pass `error={form.errors.password}` directly to `PasswordField`.
3. Standardize eye/check/circle SVGs in `PasswordField.tsx` and `PasswordStrength.tsx` onto `Icon.tsx` (`viewBox="0 0 24 24"`, `strokeWidth={1.75}`).
4. In `resources/js/components/CommandPalette.tsx`: capture `document.activeElement` when opening and restore `.focus()` when closing; trap `Tab` / `Shift+Tab` focus cycling inside the open `role="dialog"`.

**Verify**: `bun run check && bun run build` → exit 0 (including all contrast and auth/twoFactor static markup tests).

### Step 5: Add unit tests for `upload.ts`, `conversions.ts`, and `toolRun.ts`

1. Extend `resources/js/lib/upload.test.ts` with mocked `fetch`/`XMLHttpRequest` tests covering tus create, chunk send, retry/resume, abort via `AbortSignal`, and 4xx refusal.
2. Create `resources/js/lib/conversions.test.ts` testing `request()` (200 JSON, 204 empty, 422 field errors -> `ApiError.first()`, network errors) and `watch()` (`EventSource` lifecycle, terminal auto-close, cleanup).
3. Create `resources/js/lib/toolRun.test.ts` testing `findUpload` duplicate-ID exclusion and unmount/cancel abort behavior.

**Verify**: `bun run check && bun run build` → exit 0, all tests pass.

## Test plan

- `resources/js/lib/upload.test.ts`: tus create/PATCH/resume/abort/4xx.
- `resources/js/lib/conversions.test.ts`: `request()` & `watch()` SSE lifecycle.
- `resources/js/lib/toolRun.test.ts`: duplicate upload-ID protection & abort on cancel/unmount.
- Existing suites (`contrast.test.ts`, `twoFactor.test.tsx`, `ForgotPassword.test.tsx`, `button.test.ts`) continue passing.
- Verification: `bun run check && bun run build` → all pass.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `bun run check && bun run build` exits 0
- [ ] `Select-String -Path package.json -Pattern '@base-ui/react|@radix-ui/react-slot'` returns no matches
- [ ] `Select-String -Path resources/js/pages/Tools/SpriteBuild.tsx -Pattern '\? 8192 : 8192'` returns no matches
- [ ] `Select-String -Path resources/js/components/Field.tsx -Pattern 'aria-invalid'` matches
- [ ] `Select-String -Path resources/js/pages/Auth/ -Pattern 'indigo-|zinc-'` returns no matches
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `010` updated

## STOP conditions

Stop and report back (do not improvise) if:

- Any existing test in `resources/js/__tests__/pages/` fails because it asserts a specific raw Tailwind class (like `text-indigo-600`) that must be updated alongside the token migration — check whether the test is asserting a design invariant (`submitClass.test.ts`) before changing it.
- Consolidating `PixelsToSvg.tsx` or `SpriteRun.tsx` onto `useToolRuns` reveals a backend API difference not supported by `toolRun.ts` without changing Go endpoints.
- Any live code in the in-scope files does not match the "Current state" excerpts.

## Maintenance notes

- After this plan, all single-file conversion pages share `useToolRuns` in `resources/js/lib/toolRun.ts`; future SSE or tus changes only need to be made in one place.
- Consider migrating `resources/js/lib/conversions.ts` JSON calls onto generated `clients/typescript/client.ts` in a future follow-up once the API client covers upload/SSE endpoints.
