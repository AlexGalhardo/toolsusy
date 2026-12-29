# CLAUDE.md

@AGENTS.md

## Working notes

- All project rules, checklists and skills live under [`.agents/`](.agents/README.md).
- Load `toolsusy-verification` before calling work done, `toolsusy-secure-endpoint` when touching
  routes, uploads, jobs or engines, `toolsusy-release` when cutting a release, and `improve` for
  deep codebase audits.
- Answer the owner in Portuguese (pt-BR); code, comments, docs, UI and commits stay in English.
- Confirm destructive actions with the owner first, and never change production configuration
  without saying what will change.
- Validate with the narrowest command while iterating, then run `go test -race -count=1 ./...`
  before handing back a task group (`./tests/` holds cross-cutting gates).
