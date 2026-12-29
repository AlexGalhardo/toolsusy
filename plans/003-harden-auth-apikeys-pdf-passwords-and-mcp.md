# Plan 003: Encrypt/scrub PDF passwords in `conversions.options` and close Auth, API key, and local MCP access-control gaps

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- app/abilities/abilities.go app/controllers/account/settings.go app/controllers/apiv1/tokens.go app/controllers/apiv1/pdf.go app/requests/auth.go app/services/inputs.go app/tools/pdf_sign.go routes/api.go internal/jobs/store.go internal/jobs/pipeline.go internal/mcp/mcp.go internal/cli/cli.go`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: MED
- **Depends on**: plans/002-fix-runner-pipe-job-claiming-and-sse-stream.md
- **Category**: security
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

Five verified security gaps weaken credential confidentiality and least-privilege boundaries in the Go backend and CLI MCP server:
1. `pdf-protect`, `pdf-unlock`, and `pdf-sign` store plaintext PDF passwords and `.p12` private-key passphrases in `conversions.options`, which is never encrypted and never scrubbed (`conversions` rows are never deleted), while `.p12` signing bundles linger in object storage for up to 35 minutes.
2. `POST /account/keys` (`Settings.CreateKey`) mints 30-day API keys for unverified accounts, bypassing the email-verification gate enforced by `POST /api/v1/tokens` and `POST /account/link`.
3. `GET /api/v1/tokens` and `DELETE /api/v1/tokens/{token}` have no ability check, letting any compromised narrow-scoped API key (e.g. `pixels:svg` or a bot key) enumerate and revoke every other API key on the account.
4. `POST /api/v1/tokens` lacks a per-account rate limiter, remains registered even when `PASSWORD_AUTH=off`, and omits maximum password lengths (`max=256`) alongside `LoginSchema` and `ChangePasswordSchema` before Argon2id verification.
5. `toolsusy serve` (`internal/mcp/mcp.go:529-579`) serves `POST /mcp` on loopback with no authentication token, letting any local process on the host read arbitrary local files, upload them with `TOOLSUSY_API_KEY`, and overwrite arbitrary local files.

## Current state

Verified excerpts from the live codebase:

- `app/controllers/apiv1/pdf.go:351-378,467-481` — `PDFProtect`, `PDFUnlock`, and `PDFSign` pass `in.Options` (holding `user_password`, `owner_password`, `password`) directly into `submitOne`/`submitMany` -> `jobs.Store.Create`, which stores plaintext JSON in `conversions.options`. `app/services/inputs.go:79-98` extends input file expiry by `tool.Timeout() + 30*time.Minute`, keeping `.p12` bundles in storage after signing completes.
- `app/controllers/account/settings.go:193-216` (`Settings.CreateKey`) — never checks `!s.h.a.Local && !u.EmailVerified()` (contrast `app/controllers/apiv1/tokens.go:108-112` and `app/controllers/account/link.go:86-90`).
- `routes/api.go:129-165` — mounts `GET /api/v1/tokens` and `DELETE /api/v1/tokens/{token}` behind `auth.Required(acc.Web, acc.API)` with no `requireAbility(...)`. Note that `tests/api_keys_test.go:85,144,159`, `tests/devicelink_test.go:85`, and `tests/openapi_test.go:445,448` currently call those routes with API keys, and `app/abilities/abilities.go:1-54` defines the closed ability list (currently 16 abilities, matching `apiv1.MaxAbilitiesPerKey = 16`).
- `routes/api.go:57,66-75` — `POST /api/v1/tokens` only uses IP limiter `api.tokens` (5/min) and is always registered regardless of `PasswordAuthEnabled(app)` (contrast `routes/auth.go:36-37,80-81`, which gates `/login` on `PasswordAuthEnabled` and attaches `LoginAccountThrottleKey`).
- `app/controllers/apiv1/tokens.go:40` (`IssueInput.Password`), `app/requests/auth.go:15` (`LoginSchema`), `app/requests/auth.go:108` (`ChangePasswordSchema`) — validate only `min=1` with no `max`.
- `internal/mcp/mcp.go:529-579` (`Server.Handler`, `local`) — checks only loopback `Host` and empty `Origin`, with no bearer token authentication.

Conventions & constraints:

- Per `AGENTS.md`: **after any change to `/api/v1` or `app/catalog`, regenerate**:
  - `internal/toolkit/tools.json` (`TOOLKIT_UPDATE=1 go test ./internal/toolkit/ -run TestTheTableMatchesTheCatalogueAndTheAPI`)
  - `clients/apiclient/client.go` & `clients/typescript/client.ts` (`go run ./cmd/app codegen:client`)
  - `site/generated/openapi.json` & `site/content/generated/{api,mcp}/` (`cd site && node scripts/generate-api-docs.ts --coverage`)
- Follow `docs/two-factor.md` and `app/accounts/twofactor.go` for encrypting secrets at rest with `APP_KEY` (via vukem's encrypter / `app.Encrypter()` or `crypt` package already in `go.mod` — zero new Go dependencies).
- Never reproduce secret values in logs or errors.

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Build & vet | `go build ./... && go vet ./...` | exit 0 |
| Regenerate toolkit table | `$env:TOOLKIT_UPDATE="1"; go test ./internal/toolkit/ -run TestTheTableMatchesTheCatalogueAndTheAPI; Remove-Item Env:TOOLKIT_UPDATE` | exit 0 |
| Regenerate API clients | `go run ./cmd/app codegen:client` | exit 0 |
| Regenerate API/MCP docs | `Push-Location site; node scripts/generate-api-docs.ts --coverage; Pop-Location` | exit 0 |
| Targeted tests | `go test -count=1 ./app/abilities/... ./app/controllers/... ./app/requests/... ./internal/jobs/... ./internal/mcp/... ./internal/cli/... ./routes/... ./tests/...` | exit 0 |
| Web typecheck | `bun run typecheck` | exit 0 |

## Scope

**In scope** (the only files you should modify):

- `internal/jobs/store.go`, `internal/jobs/pipeline.go`, `internal/jobs/*_test.go`
- `app/tools/pdf_sign.go`, `app/tools/pdf.go`, `app/services/conversions.go`, `app/services/inputs.go` (for password scrubbing / `.p12` immediate cleanup / option cipher wiring)
- `app/controllers/account/settings.go` and `app/controllers/account/*_test.go`
- `app/abilities/abilities.go`
- `app/controllers/apiv1/tokens.go`, `app/controllers/apiv1/*_test.go`
- `app/requests/auth.go`, `app/requests/*_test.go`
- `routes/api.go`, `routes/*_test.go`
- `internal/mcp/mcp.go`, `internal/mcp/*_test.go`, `internal/cli/cli.go`, `internal/cli/*_test.go`
- `tests/api_keys_test.go`, `tests/devicelink_test.go`, `tests/openapi_test.go`, `tests/two_factor_keys_test.go` (and new regression tests in `tests/`)
- Regenerated artifacts if `/api/v1` abilities change: `internal/toolkit/tools.json`, `clients/apiclient/client.go`, `clients/typescript/client.ts`, `site/generated/openapi.json`, `site/content/generated/`

**Out of scope** (do NOT touch):

- `internal/desktopui/` — desktop startup password scrubbing is handled in `plans/004-fix-desktop-security-and-state-bugs.md`.
- `go.mod`, `go.sum`, `vukem/`, `CHANGELOG.md`.

## Git workflow

- Branch: `advisor/003-harden-auth-apikeys-pdf-passwords-and-mcp`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `fix(pdf): encrypt and scrub PDF passwords in conversions.options and purge p12 inputs`
  - `fix(apikeys): require email verification on web key creation and tokens:manage ability on key management routes`
  - `fix(auth): enforce PASSWORD_AUTH, per-account throttling, and password length caps on login and token issue`
  - `fix(api): require bearer token authentication on toolsusy serve HTTP MCP adapter`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Scrub (and encrypt while queued) sensitive PDF passwords in `conversions.options` and purge `.p12` inputs

1. Identify the secret-bearing tools: `pdf-protect`, `pdf-unlock`, and `pdf-sign` (check how `internal/desktopui/pipeline.go:345` identifies them, or add an optional `SecretOptions() bool` / `ScrubOptions` hook on `jobs.Tool` / `jobs.Pipeline`).
2. When storing a conversion for a secret-bearing tool:
   - Encrypt `options` at rest using the app's `APP_KEY`-derived encrypter (check `app/accounts/twofactor.go` for the exact vukem encrypter helper used in this repo) before writing `conversions.options`, and decrypt when `pipeline.execute` loads the job (accepting plaintext fallback only if needed during rolling upgrades).
   - In `jobs.Store.Finish`, `Failure`, and `Cancel` (and inside `jobs.Pipeline.settle` on terminal states), overwrite `conversions.options = '{}'` for secret-bearing tools so passwords never survive past job settlement.
3. In `app/tools/pdf_sign.go` (or in `pipeline.execute` after a `pdf-sign` run settles, whether succeeded or failed): delete the `.p12` input upload from `files.Store` (both object storage and DB row, or expire & delete immediately) so private-key bundles do not sit in object storage for 35 minutes.
4. Add unit/integration tests proving `conversions.options` is `"{}"` after `pdf-protect`/`pdf-unlock`/`pdf-sign` completes or fails, and is not plaintext while `pending`.

**Verify**: `go test -count=1 ./internal/jobs/... ./app/tools/... ./app/services/...` → exit 0.

### Step 2: Require email verification in `POST /account/keys`

1. In `app/controllers/account/settings.go` (`Settings.CreateKey`, around line 193): before calling `s.h.a.Tokens.Create`, check `if !s.h.a.Local && !u.EmailVerified()` and refuse the request (flashing an error status or returning a validation error redirecting to `/account`, matching how `account/twofactor.go` refuses unverified users).
2. Add a test in `app/controllers/account/` or `tests/` verifying an unverified user in non-local mode cannot mint an API key via `POST /account/keys`, while verified users and local-mode users still can.

**Verify**: `go test -count=1 ./app/controllers/account/... ./tests/...` → exit 0.

### Step 3: Gate `GET /api/v1/tokens` and `DELETE /api/v1/tokens/{token}` with `abilities.TokensManage`

1. Add `TokensManage = "tokens:manage"` to `app/abilities/abilities.go` (and `coreAbilities`), and update `apiv1.MaxAbilitiesPerKey` in `app/controllers/apiv1/tokens.go:35` (and its `validate` tag `max=17`) so `TestIssueDocumentsEveryAbility` passes.
2. In `routes/api.go:130-165`, attach `requireAbility(abilities.TokensManage)` to `GET /tokens` (`tokens.index`) and `DELETE /tokens/{token}` (`tokens.revoke`). Leave `DELETE /tokens/current` (`tokens.destroy`) open to any valid key (self-revocation) and `GET /me` open to any valid key. Note: browser sessions (`acc.Web`) have no token and pass `requireAbility` automatically per `routes/api.go:121-123`.
3. Update `tests/api_keys_test.go`, `tests/devicelink_test.go`, and `tests/openapi_test.go` where API keys call `GET /api/v1/tokens` or `DELETE /api/v1/tokens/{id}` so those keys request `abilities.TokensManage`, and add a regression test proving a narrow key (e.g. `abilities.ImageConvert` only) gets `403 Forbidden` on `GET /api/v1/tokens` and `DELETE /api/v1/tokens/{id}` while still succeeding on `DELETE /api/v1/tokens/current`.
4. Regenerate `internal/toolkit/tools.json`, `clients/`, and `site/content/generated/` per the commands table.

**Verify**: `go test -count=1 ./app/abilities/... ./app/controllers/apiv1/... ./internal/toolkit/... ./tests/... && bun run typecheck` → exit 0.

### Step 4: Harden `POST /api/v1/tokens` and password-verification input bounds

1. In `routes/api.go:66-75`:
   - Register `POST /tokens` only when `PasswordAuthEnabled(app)` is true (matching `routes/auth.go:36-37`). Check `tests/` to ensure any test calling `POST /api/v1/tokens` runs with password auth enabled (default) and add a test proving `PASSWORD_AUTH=off` disables `POST /api/v1/tokens` (returns 404/405).
   - Attach a per-account rate limiter alongside the IP limiter (matching `routes/auth.go:80-81`, using `LoginAccountThrottleKey` or a shared account-throttle helper keyed on normalized email, 20 attempts / 10 min).
2. Add a maximum password length of `256` characters (`max=256` / `.Max(256)`, matching `TwoFactorSetupSchema`):
   - `app/controllers/apiv1/tokens.go:40` (`IssueInput.Password`)
   - `app/requests/auth.go:15` (`LoginSchema` `"password"`)
   - `app/requests/auth.go:108` (`ChangePasswordSchema` `"current_password"`)
3. Add validation tests proving >256-char passwords are rejected with 422 before Argon2id runs.

**Verify**: `go test -count=1 ./app/requests/... ./app/controllers/apiv1/... ./routes/... ./tests/...` → exit 0.

### Step 5: Require bearer token authentication on `toolsusy serve` (`POST /mcp`)

1. In `internal/mcp/mcp.go`, add an `AuthToken string` field to `Server` (or `ServerOptions`). When serving HTTP (`Server.Handler()`), require `Authorization: Bearer <token>` validated with `subtle.ConstantTimeCompare` on `POST /mcp` (and `GET /tools`), returning `401 Unauthorized` when missing or mismatched.
2. In `internal/cli/cli.go` (`serve` command around lines 205-225), accept `--auth-token` / `TOOLSUSY_MCP_HTTP_TOKEN`; if unset, generate a 32-byte random hex token via `crypto/rand` on startup and print the required `Authorization: Bearer ...` header hint to `stderr` (never log it to stdout or files).
3. Update `internal/mcp/*_test.go` and `internal/cli/*_test.go` to pass the bearer token and assert that unauthenticated `POST /mcp` requests receive `401 Unauthorized`.

**Verify**: `go test -count=1 ./internal/mcp/... ./internal/cli/...` → exit 0.

## Test plan

- Password-at-rest tests: `pdf-protect`, `pdf-unlock`, and `pdf-sign` store encrypted options while `pending`, blank `conversions.options = '{}'` on finish/error/cancel, and remove `.p12` input after `pdf-sign`.
- Auth/API key tests: unverified user rejected at `POST /account/keys`; narrow key gets 403 on `GET /api/v1/tokens` & `DELETE /api/v1/tokens/{id}` and 204 on `DELETE /api/v1/tokens/current`; `PASSWORD_AUTH=off` disables `POST /api/v1/tokens`; >256-char password rejected with 422; per-account throttle triggers across distinct IPs on `POST /api/v1/tokens`.
- MCP HTTP tests: missing/wrong bearer token gets `401`; valid bearer token succeeds.
- Verification: `go test -count=1 ./app/... ./routes/... ./internal/jobs/... ./internal/mcp/... ./internal/cli/... ./internal/toolkit/... ./tests/... && bun run typecheck` → all pass.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `go build ./... && go vet ./...` exits 0
- [ ] `go test -count=1 ./app/... ./routes/... ./internal/jobs/... ./internal/mcp/... ./internal/cli/... ./internal/toolkit/... ./tests/...` exits 0
- [ ] `bun run typecheck` exits 0
- [ ] `Push-Location site; node scripts/generate-api-docs.ts --check --coverage; Pop-Location` exits 0
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `003` updated

## STOP conditions

Stop and report back (do not improvise) if:

- `tests/openapi_test.go` or `site/scripts/generate-api-docs.ts` fails when `POST /api/v1/tokens` is conditionally registered — confirm whether `PASSWORD_AUTH=off` should return 403 inside `Tokens.Issue` instead of unregistering the route (so the OpenAPI schema always documents the endpoint). Prefer keeping the route registered and failing closed with 403 if OpenAPI tests require the route to exist!
- Any live code in the in-scope files does not match the "Current state" excerpts.
- Any verification command fails twice after a reasonable fix attempt.

## Maintenance notes

- If `abilities.TokensManage` is added, `internal/desktopui/assistants.go` (`CreateMCPKey`) should NOT include `abilities.TokensManage` once scoped desktop keys ship in Plan `013`.
- Re-running `codegen:client` and `generate-api-docs.ts --coverage` after Step 3 keeps OpenAPI, Go/TS clients, and generated docs in sync.
