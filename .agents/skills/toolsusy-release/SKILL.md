---
name: toolsusy-release
description: Cut a toolsusy release: generate the changelog with git-cliff, tag, push one tag at a time and verify the GitHub release actually published. Use when finishing a ROADMAP phase or when the owner asks for a release.
---

# toolsusy release cycle

Order matters. Never skip a hook, never move a pushed tag, never hand-edit a released
`CHANGELOG.md` section. Rules: `.agents/rules/changelog.md`.

## 1. The gates must be green first

Run the `toolsusy-verification` skill. A release off a red tree is not a release.

Also confirm, for the phase being closed, that every task in `ROADMAP.md` is `[x]` **and** its
quality asserts actually hold. An unchecked assert blocks the release.

## 1b. Dependency freshness preflight

Before cutting a release, audit and refresh direct dependencies to their latest compatible stable
versions (per `.agents/rules/ci.md`):

```bash
go list -u -m -f '{{if and (not .Indirect) .Update}}{{.Path}} {{.Version}} -> {{.Update.Version}}{{end}}' all
bun outdated
(cd site && bun outdated)
```

Verify `Dockerfile` base digests and `.github/workflows/*.yml` SHA pins, run
`go tool govulncheck ./...`, `bun audit --audit-level=high`, and `(cd site && bun audit --audit-level=high)`,
and re-run the full verification suite after any bump. Keep documented compatibility pins intact
(`typescript` in `site/` for `typescript-eslint`, and `mygo` at its approved version).

## 2. Pick the version

SemVer, and below 1.0.0 a breaking change is a minor bump:

- `feat` commits since the last tag → minor.
- only `fix`/`perf`/`refactor` → patch.
- a `!` commit or a `BREAKING CHANGE:` footer → minor while below 1.0.0, major after.

The ROADMAP maps phases to versions: S1 → `v0.1.0`, S2 → `v0.2.0`, S3 → `v0.3.0`, S4 → `v0.4.0`,
S9 → `v0.6.0`. Several early phases went out inside `v0.1.0`, so `v0.2.0` to `v0.4.0` were later
added as tags on the commits that finished archives, image compression and sprite sheets; see
`docs/brainstorming.md` § 9.7. Never move a tag to renumber: add tags on the right commits.

## 3. Generate the changelog and commit

```bash
bun run changelog -- --tag vX.Y.Z   # git-cliff, then collapses the blank lines it leaves
git cliff --strip header vA.B.C..vX.Y.Z   # one version's notes, for gh release create
```

Read the diff. If an entry reads badly, the commit message was bad: that is a lesson for next
time, not a reason to edit `CHANGELOG.md`.

Bump `version` in `package.json` to `X.Y.Z` — CI checks that a `vX.Y.Z` tag matches it, and the
landing page (`site/lib/latest-release.ts` → `site/lib/landing.ts`) reads `package.json` to build
**direct installer download URLs** (`/releases/download/vX.Y.Z/toolsusy-X-Y-Z-<os-installer>`).

**Landing page direct installer links (mandatory, never `/releases/latest`):**
- Never point the hero or closing OS download buttons (`Windows .exe`, `macOS .dmg`,
  `Linux .AppImage`) to the GitHub Releases page (`/releases/latest`). They must always link
  directly to the versioned installer files for the latest release, matching DoClip's landing page.
- After bumping `package.json`, run `cd site && bun run test:site && bun run build && bun run check:built`
  to confirm `installerLinkProblems` passes with 0 errors and every `[data-os-download]` button
  targets `/releases/download/vX.Y.Z/toolsusy-X-Y-Z-...`.
- Once the `vX.Y.Z` release is published and assets are uploaded, confirm `.github/workflows/site.yml`
  redeploys GitHub Pages (triggered automatically on `package.json` / `site/**` push to `main`).

```bash
git switch -c chore/release-vX.Y.Z
git add CHANGELOG.md package.json
git commit -m "chore(release): vX.Y.Z"
git push -u origin chore/release-vX.Y.Z   # then a pull request, merged once CI is green
```

The release commit goes through a pull request like everything else; tag the merge result on
`main`, not the branch.

## 4. Tag, one at a time

```bash
git tag -a vX.Y.Z -m "vX.Y.Z"
git push origin vX.Y.Z
```

**One tag per push.** GitHub creates no push event when more than three tags go up in a single
push, so `release.yml` silently never runs.

## 5. Verify that it published

```bash
gh run list --workflow=release.yml --limit 3
gh release view vX.Y.Z --json tagName,body
```

The body must be the matching `CHANGELOG.md` section, not the `See CHANGELOG.md` fallback. If the
workflow did not start, re-run it with `workflow_dispatch`; if it started and failed, fix the cause
and re-run. Only as a last resort publish by hand:

```bash
gh release create vX.Y.Z --verify-tag --notes-file <section>
```

## 5b. A tag added after the fact

`release.yml` runs on every tag push, builds a container image from the tagged commit and then
looks for a changelog section in that commit's own `CHANGELOG.md`. A back-filled tag points at a
commit that does not have the section, so the run builds the image and then fails at that step.
Push such tags one at a time, accept the red run, and publish the release by hand with the notes
`git cliff` generates for the range, `--latest=false` so the newest version stays "Latest":

```bash
git cliff --strip header vPREV..vTAG > notes.md
gh release create vTAG --verify-tag --title vTAG --notes-file notes.md --latest=false
```

GitHub lists releases newest first by creation date, so create them oldest first and the newest
last; recreate the newest release (the release only, never the tag) if the order came out wrong.
Do not disable the workflow to avoid the red run.

## 6. Close the loop

- Append anything the framework got wrong to `../framework-feedback/toolsusy-feedback.md`, and
  update `../framework-feedback/audit.md` when it changes the framework backlog.
- Update `../status.md` with what shipped and what is next.
- Update `.agents/skills/` and `.agents/rules/` with what the workflow actually turned out to be.
