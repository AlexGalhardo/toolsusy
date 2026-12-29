<!-- pr-changelog:start -->
<!-- Generated automatically by .github/workflows/pr-changelog.yml (or run `bun scripts/pr-changelog.mjs origin/main..HEAD`). -->
<!-- pr-changelog:end -->

## Checklist

- [ ] Conventional Commits in English, scope from `.claude/rules/commits.md`, header at most 100 characters
- [ ] `CHANGELOG.md` was not edited by hand
- [ ] Behaviour changes have a test that calls the shipped function, and `go test -race -count=1 ./...` passed
- [ ] UI changes passed `bun run check && bun run build` (and `cd site && bun run build`)
- [ ] New routes, uploads, jobs and engines keep login, abilities and magic-byte detection
- [ ] No new dependency, and no version that is not exact, without the author's approval
- [ ] Framework friction is recorded in `vukem-feedback.md`, not in this repo
- [ ] A release change publishes the notes, the container image, and the `.exe`, `.AppImage` and `.dmg` artifacts from the tag workflow
