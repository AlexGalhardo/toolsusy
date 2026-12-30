# CI and workflow rules

- Pin every third-party GitHub Action to a full 40-character commit SHA, with the human-readable
  version in a trailing comment: `uses: owner/action@<sha> # v1.2.3`. Tags are mutable, so a tag
  pin is a supply-chain hole. Actions published by GitHub itself (`actions/*`) may use a major tag.
- `actions/checkout` sets `persist-credentials: false` unless a step genuinely pushes.
- Grant the narrowest `permissions:` block a job needs. Never leave `id-token: write` on a job
  that does not use OIDC.
- Pin any package a workflow installs (`npx pkg@version`), and pin an external skills or script
  source to a commit, never to a branch.
- Workflow templates under `.agents/skills/**/assets/` are **not** executed by GitHub Actions, but
  they are copied by hand. Apply every rule above before moving one into `.github/workflows/`.
- `bun audit --audit-level=high` gates the build. When an advisory has **no fixed release**, do not
  lower the level and do not drop the step: ignore that one advisory by its GHSA id, with a comment
  saying what it is, why it is acceptable here (what reaches it, and whether it ships), and when to
  remove the ignore. Re-check on every dependency bump.
- **Pre-release dependency freshness check (mandatory):** before cutting any release (`vX.Y.Z`),
  audit direct dependencies across `go.mod` (`go list -u -m`), root `package.json` (`bun outdated`),
  `site/package.json` (`bun outdated`), `Dockerfile` pinned digests, and GitHub Actions commit SHAs.
  Bump compatible latest stable versions (keeping pinned runtime/compatibility constraints such as
  `typescript` in `site/` for `typescript-eslint` and `mygo` at its approved pin), re-run
  `go tool govulncheck ./...` and `bun audit --audit-level=high`, and verify all test gates pass.
- Landing-page OS download buttons (`site/lib/latest-release.ts` → `site/lib/landing.ts`) must
  always point directly to versioned release installer assets (`/releases/download/vX.Y.Z/...`),
  never `/releases/latest`. `site/scripts/check-built.ts` (`installerLinkProblems`) and
  `.github/workflows/release.yml` enforce this automatically on every PR and release.
