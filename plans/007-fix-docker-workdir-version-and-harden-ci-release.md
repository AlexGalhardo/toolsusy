# Plan 007: Fix Docker `WORK_DIR`/`APP_VERSION`/`.dockerignore`/base digests and harden CI, release, and engine-test workflows

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- Dockerfile .dockerignore compose.yaml app/services/conversions.go .github/workflows/ci.yml .github/workflows/release.yml .github/workflows/security-audit.yml scripts/engine-tests.sh desktop/packaging/linux/build-appimage.sh .env.example .golangci.yml`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: LOW
- **Depends on**: plans/001-harden-engine-sandboxing-and-pdf-wiring.md
- **Category**: dx
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

Several concrete bugs, supply-chain gaps, and CI blind spots affect container builds, releases, and engine verification:
1. `Dockerfile:196` sets `ENGINE_WORKDIR=/app/work` and `compose.yaml:73` mounts `work:/app/work`, but `app/services/conversions.go:259-261` only reads `WORK_DIR` (falling back to `storage/work`) — leaving the `/app/work` volume completely unused in production containers.
2. `.github/workflows/release.yml:108,125` passes `build-args: APP_VERSION=...`, yet `Dockerfile` declares no `ARG APP_VERSION` or `ENV APP_VERSION`, so release images report an empty version on `/health` and OpenTelemetry.
3. `Dockerfile:18,26` uses mutable tags (`oven/bun:1.5.0-alpine`, `golang:1.27.5-alpine3.24`) without `@sha256:` digests, and `.dockerignore` forgets `site/` (295.5 MB!) and `design/` (28.3 MB!), sending ~324 MB of unrelated files into every local Docker build and busting build cache on doc edits.
4. `.github/workflows/release.yml:197` runs unpinned `choco install innosetup --yes --no-progress` and runs its `test` job without a PostgreSQL service; `.github/workflows/ci.yml` keeps stale `braces`/`picomatch` `--ignore` flags (0 high advisories remain without them), rejects pre-release SemVer tags supported by `release.yml`, skips BuildKit GHA caching on the multi-stage C++/apt Docker build, duplicates `govulncheck` with `security-audit.yml`, and never cross-compiles Windows/macOS or `-tags mygo_nowebview,mygo_noinspector`.
5. `scripts/engine-tests.sh` omits `internal/vtracer` (plus `toolkit`, `cli`, `mcp`, and engine-dependent `./tests`) and runs the container as `--user root` instead of `USER app`; `build-appimage.sh` leaks downloaded `appimagetool` temp files; `.env.example` omits 8 real env vars read by production Go code, and `.golangci.yml` keeps dead `internal/cli/starter/` exclusions.

## Current state

Verified excerpts from the live codebase:

- `Dockerfile:18,26`: `FROM oven/bun:1.5.0-alpine AS assets` and `FROM golang:1.27.5-alpine3.24 AS build` (no `@sha256:`); lines `189-196` set `ENGINE_WORKDIR=/app/work` with no `WORK_DIR` and no `ARG APP_VERSION` / `ENV APP_VERSION`.
- `app/services/conversions.go:259-261` reads only `WORK_DIR` (while `routes/api_media.go:282-284` checks `ENGINE_WORKDIR` then `WORK_DIR`).
- `.dockerignore:1-16` ignores root `node_modules/` only — does not exclude `**/node_modules/`, `site/`, `design/`, `desktop/`, `docs/`, `rpa/`, `tests/`, `.engine-tests/`.
- `.github/workflows/ci.yml:43-46` (`[[ "$root" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]`), `:76` (`go build ./...` Linux only), `:82` (`go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...`), `:111` (stale `--ignore=GHSA-vfj7-8cjw-p6xm --ignore=GHSA-fc5q-39xc-vjpf`), `:134-139` (no `cache-from`/`cache-to: type=gha`).
- `.github/workflows/release.yml:39-50` (`test` job has no `postgres` service), `:197` (`choco install innosetup --yes --no-progress`).
- `.github/workflows/security-audit.yml:25-27` (`setup-go` missing `cache: true`).
- `scripts/engine-tests.sh:12,23`: `packages=(audio compressor downloader editor engine image pdf transcribe video)` (missing `vtracer` and integration packages) and `docker run --rm --user root`.
- `desktop/packaging/linux/build-appimage.sh:25-33`: `tool="$(mktemp)"` downloaded outside `$work` and never deleted by `trap`.
- `.env.example` omits `SOFFICE_PATH`, `OCRMYPDF_PATH`, `VTRACER_PATH`, `WORK_DIR`, `ENGINE_WORKDIR`, `STORAGE_DIR`, `UPLOAD_DIR`, `DATA_DIR` (and cites `tools.vukem.dev` at `:186,194`). `.golangci.yml:162-167` excludes non-existent `internal/cli/starter/`.

Conventions & constraints (from `.agents/rules/ci.md` and `.agents/rules/engines.md`):

- Pin all GitHub Actions to full 40-char commit SHAs with version comments.
- Pin all downloaded packages/images to exact versions/digests.
- Local Windows host does not have `docker`, `golangci-lint`, or `iscc`; verify Go changes, shell syntax (`bash -n`), YAML validity, and `bun audit` locally, and note Docker/CI steps for CI verification.

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Go build & tests | `go test -count=1 ./app/services/... ./app/licenses/... ./scripts/...` | exit 0 |
| Root Bun audit | `bun audit --audit-level=high` | exit 0, 0 vulnerabilities |
| Cross-compile desktop & CLI | `$env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="amd64"; go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop ./cmd/toolsusy; $env:GOOS="darwin"; $env:GOARCH="arm64"; go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop ./cmd/toolsusy; Remove-Item Env:CGO_ENABLED,Env:GOOS,Env:GOARCH` | exit 0 |
| Guard tests | `bun test ./scripts/require-bun.test.ts` | exit 0 |
| Shell syntax check (if Git Bash present) | `bash -n scripts/engine-tests.sh desktop/packaging/linux/build-appimage.sh` | exit 0 |

## Scope

**In scope** (the only files you should modify):

- `Dockerfile`, `.dockerignore`, `compose.yaml` (if comments/env alignment needed)
- `app/services/conversions.go` and `app/services/*_test.go`
- `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.github/workflows/security-audit.yml`
- `scripts/engine-tests.sh`
- `desktop/packaging/linux/build-appimage.sh`
- `.env.example`, `.golangci.yml`

**Out of scope** (do NOT touch):

- `.github/workflows/site.yml` — owned by `plans/006-repair-site-security-tests-and-ci-gate.md`.
- `go.mod`, `go.sum`, `vukem/`, `CHANGELOG.md`.

## Git workflow

- Branch: `advisor/007-fix-docker-workdir-version-and-harden-ci-release`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `fix(infra): align WORK_DIR/ENGINE_WORKDIR, wire APP_VERSION, pin builder digests, and trim .dockerignore`
  - `ci(ci): cache Docker/Go/Bun builds, pin innosetup, add Postgres and cross-compile checks`
  - `fix(infra): test vtracer under non-root user in engine-tests.sh and clean up appimagetool temp file`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Fix `WORK_DIR`/`ENGINE_WORKDIR`, `APP_VERSION`, builder digests, and `.dockerignore`

1. In `app/services/conversions.go:259-261`, fall back to `ENGINE_WORKDIR` when `WORK_DIR` is empty (matching `routes/api_media.go:282-284`), and add a unit test in `app/services/` confirming `WORK_DIR` wins over `ENGINE_WORKDIR`, which wins over `storage/work`.
2. In `Dockerfile`:
   - Line 18 & 26: resolve and append the exact multi-arch manifest list `@sha256:...` digests for `oven/bun:1.5.0-alpine` and `golang:1.27.5-alpine3.24` (if offline or unable to fetch exact digests, STOP and note the digests needed — do NOT fabricate a digest).
   - Final stage (`Dockerfile:189-196`): add `ARG APP_VERSION=""` and add `APP_VERSION=${APP_VERSION}` and `WORK_DIR=/app/work` to the `ENV` block (keeping `ENGINE_WORKDIR=/app/work` for compatibility).
3. In `.dockerignore`: add `**/node_modules/`, `site/`, `design/`, `desktop/`, `docs/`, `rpa/`, `tests/`, `dist/`, `.engine-tests/`, `plans/`, `**/.env*` (keep `CHANGELOG.md` and `scripts/require-bun.mjs` included — verify `bun test ./scripts/require-bun.test.ts` and `go test ./app/licenses/...` pass).

**Verify**: `go test -count=1 ./app/services/... ./app/licenses/... && bun test ./scripts/require-bun.test.ts` → exit 0.

### Step 2: Harden and accelerate `.github/workflows/ci.yml`, `release.yml`, and `security-audit.yml`

1. `.github/workflows/ci.yml`:
   - Lines 43-46: allow SemVer pre-release suffixes matching `release.yml:36` (`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`), and ensure tag matching works cleanly for pre-release tags.
   - `app` job (after `go build ./...`): add cross-compile verification steps:
     - `CGO_ENABLED=0 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop ./cmd/toolsusy`
     - `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop ./cmd/toolsusy`
     - `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -tags mygo_nowebview,mygo_noinspector ./cmd/desktop ./cmd/toolsusy`
   - Line 82: switch `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...` to `go tool govulncheck ./...` (matching `go.mod:87`).
   - Lines 101-111: replace `bun audit --audit-level=high --ignore=...` with plain `bun audit --audit-level=high` and delete the obsolete `braces`/`picomatch` comment.
   - Lines 134-139 (`docker` job): add `cache-from: type=gha,scope=ci` and `cache-to: type=gha,mode=max,scope=ci`.
2. `.github/workflows/release.yml`:
   - `test` job (`:39-50`): add the `postgres:18.1-alpine` service and `TEST_DATABASE_URL` env matching `ci.yml:52-66`.
   - Line 197 (`desktop-windows` job): pin Chocolatey `innosetup` to an exact version (`choco install innosetup --version=<exact-6.x-version> --yes --no-progress`, verifying the exact current Chocolatey Inno Setup 6 version).
3. `.github/workflows/security-audit.yml`:
   - Add `cache: true` to `actions/setup-go` (`:25-27`).

**Verify**: `bun audit --audit-level=high` → exit 0, and cross-compile commands from the table exit 0.

### Step 3: Fix `scripts/engine-tests.sh` and `desktop/packaging/linux/build-appimage.sh`

1. In `scripts/engine-tests.sh`:
   - Add `vtracer`, `toolkit`, `cli`, and `mcp` to `packages` (`:12`), and compile `./tests` (`-o "$out/tests.test"`) to run the engine-dependent integration tests (`-run 'TestTheBotsKeyHasNoAbilityItDoesNotUse|TestCompressing|TestTheCompression'`).
   - Remove `--user root` (`:23`) so tests execute as the image's production `USER app` (uid `10001`), passing `-e HOME=/app/work -e TMPDIR=/app/work` so engines and Go test temp dirs use the writable `/app/work` directory owned by `app`.
2. In `desktop/packaging/linux/build-appimage.sh:25-33`:
   - Create `work="$(mktemp -d)"` and set `trap 'rm -rf "$work"' EXIT` *before* downloading `appimagetool`.
   - Download `appimagetool` to `tool="$work/appimagetool"` instead of `mktemp`, so both success and checksum-failure paths clean it up automatically.

**Verify**: `bash -n scripts/engine-tests.sh desktop/packaging/linux/build-appimage.sh` → exit 0 (and verify `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c ./internal/vtracer ./internal/toolkit ./internal/cli ./internal/mcp ./tests` compiles cleanly into `$env:TEMP`).

### Step 4: Sync `.env.example` and `.golangci.yml`

1. In `.env.example`:
   - Add `SOFFICE_PATH`, `OCRMYPDF_PATH`, and `VTRACER_PATH` to the engine paths section (`:105-120`).
   - Add `WORK_DIR`, `ENGINE_WORKDIR`, `STORAGE_DIR`, `UPLOAD_DIR`, and `DATA_DIR` with accurate defaults and comments.
   - Update stale `tools.vukem.dev` example comments (`:186,194`) to `tools.example.com` (consistent with the rest of the file).
2. In `.golangci.yml:162-167`: remove the two dead `internal/cli/starter/` exclusion rules.

**Verify**: `go test -count=1 ./app/... ./tests/...` → exit 0 (verify no test asserts specific `.env.example` line counts/comments that need updating).

## Test plan

- Unit test in `app/services/` for `WORK_DIR` -> `ENGINE_WORKDIR` -> `storage/work` precedence.
- Cross-compilation verification for `windows/amd64` and `darwin/arm64` with `-tags mygo_nowebview,mygo_noinspector`.
- Linux test-binary compilation check for `internal/vtracer`, `internal/toolkit`, `internal/cli`, `internal/mcp`, and `./tests`.
- `bun audit --audit-level=high` (0 ignores) and `bun test ./scripts/require-bun.test.ts`.
- Note: full Docker image build and `scripts/engine-tests.sh` execution require Linux/Docker (verified in CI `docker` job).

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `go test -count=1 ./app/services/... ./app/licenses/... ./tests/...` exits 0
- [ ] `bun audit --audit-level=high` exits 0 (with zero `--ignore` flags)
- [ ] `bun test ./scripts/require-bun.test.ts` exits 0
- [ ] `Select-String -Path Dockerfile -Pattern 'ARG APP_VERSION'` matches
- [ ] `Select-String -Path Dockerfile -Pattern 'WORK_DIR=/app/work'` matches
- [ ] `Select-String -Path .dockerignore -Pattern '^site/$'` matches
- [ ] `Select-String -Path scripts/engine-tests.sh -Pattern 'vtracer'` matches, and `--user root` returns no matches
- [ ] `Select-String -Path .golangci.yml -Pattern 'internal/cli/starter'` returns no matches
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `007` updated

## STOP conditions

Stop and report back (do not improvise) if:

- You cannot resolve the exact multi-arch `@sha256:` digests for `oven/bun:1.5.0-alpine` or `golang:1.27.5-alpine3.24`, or the exact Chocolatey package version for `innosetup` 6.x — never guess or fabricate a digest or version number.
- Dropping `--user root` in `scripts/engine-tests.sh` fails inside the Docker image on CI because `netnsUser` requires additional kernel/container capabilities on GitHub-hosted runners — report the exact container error rather than reverting silently.
- Any live code in the in-scope files does not match the "Current state" excerpts.

## Maintenance notes

- Whenever a new engine is added to `Dockerfile`, add its package to `scripts/engine-tests.sh` and its `*_PATH` variable to `.env.example` (consider adding a cross-check test in Plan `008` or `DIR-03`).
- When bumping `oven/bun` or `golang` in `Dockerfile`, refresh both the tag and its `@sha256:` digest together.
