# Plans

Remediation and improvement plans live under `plans/` (`plans/README.md` plus numbered
`plans/NNN-<slug>.md` files), produced by the `improve` skill (`.agents/skills/improve/`).

## Rules

- Every finding in a plan must be verified against real source code before writing it.
- Each plan is self-contained: problem, affected files with line numbers, concrete fix, risks, and
  machine-checkable verification commands.
- Execute plans in the dependency order listed in `plans/README.md`, running narrow package tests
  while iterating and the full suite before closing the release branch.
- Update the status column in `plans/README.md` only after the verification commands pass.
