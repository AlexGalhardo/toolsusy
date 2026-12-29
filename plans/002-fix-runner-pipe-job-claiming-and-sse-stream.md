# Plan 002: Fix `engine.Runner` stdout pipe race, `RLIMIT_CPU` timeout ceiling, job claiming/workdir isolation, SSE completion, and storage health check

> **Executor instructions**: Follow this plan step by step. Run every
> verification command and confirm the expected result before moving to the
> next step. If anything in the "STOP conditions" section occurs, stop and
> report — do not improvise. When done, update the status row for this plan
> in `plans/README.md` — unless a reviewer dispatched you and told you they
> maintain the index.
>
> **Drift check (run first)**: `git diff --stat 4fae2ac..HEAD -- internal/engine/run.go app/services/engines.go internal/jobs/store.go internal/jobs/pipeline.go internal/jobs/progress.go app/controllers/apiv1/conversions.go app/controllers/health.go`
> If any in-scope file changed since this plan was written, compare the
> "Current state" excerpts against the live code before proceeding; on a
> mismatch, treat it as a STOP condition.

## Status

- **Priority**: P1
- **Effort**: M
- **Risk**: MED
- **Depends on**: plans/001-harden-engine-sandboxing-and-pdf-wiring.md
- **Category**: bug
- **Planned at**: commit `4fae2ac`, 2026-12-29

## Why this matters

Five backend execution-lifecycle bugs undermine conversion reliability in production:
1. `engine.Runner.Run` calls `proc.Wait()` before draining `StdoutPipe()`, violating Go's `os/exec` contract and truncating trailing progress or Ghostscript PDF/A conformance output lines.
2. The shared `engine.Runner` hard-caps wall clock at `15m` and CPU at `10m`, prematurely killing `VideoConvert` (`30m`), `VideoDownload` (`20m`), and Ghostscript (`25m`) jobs (a 4-thread ffmpeg transcode burns `10m` CPU in ~2.5 minutes of wall clock) and misclassifying `SIGXCPU` kills as `engine_failure`.
3. `jobs.Store.Claim` accepts `status IN ('pending', 'running')` and `pipeline.execute` uses a deterministic `work/<conversionID>` directory, so redelivered jobs run concurrently in the same directory and delete each other's files.
4. SSE `Stream` checks `current.Status.Final()` on the pre-subscribe snapshot, hanging open forever when a fast conversion finishes between `Find` and `Subscribe`; `jobs.Snapshot` also drops `ErrorMessage` and `Note`.
5. `Health.checkStorage` uses `f.Read(got)` instead of `io.ReadFull(f, got)`, causing spurious HTTP 503s on S3 readers that return `(n, io.EOF)` or short reads.

## Current state

Verified excerpts from the live codebase:

- `internal/engine/run.go:253-288`:
  ```go
  progress, waitProgress, err := r.attachStdout(proc, cmd)
  if err != nil {
  	return Result{}, err
  }
  ...
  if err := proc.Start(); err != nil {
  	return Result{}, fmt.Errorf("engine: start %s: %w", cmd.Path, err)
  }

  waitErr := proc.Wait()

  if progress != nil {
  	_ = progress.Close()
  }

  waitProgress()
  ```
  `proc.Wait()` closes the `StdoutPipe` read descriptor immediately on exit, racing with `scanLines`. Also, when `RLIMIT_CPU` sends `SIGXCPU` (`ctx.Err() == nil`), line 288 returns `&ExitError` instead of `ErrTimeout`.
- `app/services/engines.go:79-85`:
  ```go
  engineTimeout = 15 * time.Minute
  engineCPU = 10 * time.Minute
  ```
  Yet `app/tools/video.go:67` declares `30m`, `app/tools/download.go:234` declares `20m`, `app/tools/pdf.go:87` declares `25m`, and `internal/ffmpeg/ffmpeg.go:233` runs up to `MaxThreads = 4`.
- `internal/jobs/store.go:189-206`:
  ```go
  n, err := orm.QueryOf[models.Conversion](s.db).
  	Where("id", id).
  	WhereIn("status", string(Pending), string(Running)).
  	Update(ctx, orm.Set{
  		"status":     string(Running),
  		"started_at": at,
  		"updated_at": at,
  	})
  ```
  And `internal/jobs/pipeline.go:391,581-595` uses deterministic `filepath.Join(p.root, conversionID)` with `defer os.RemoveAll(dir)`.
- `app/controllers/apiv1/conversions.go:548-576`:
  ```go
  return sse.Serve(c.Writer(), c.Request(), func(stream *sse.Stream) error {
  	if err := stream.SendJSON(jobs.EventName, jobs.Snapshot(current)); err != nil {
  		return err
  	}
  	last, err := h.replay(c, stream, id)
  	if err != nil {
  		return err
  	}
  	if jobs.Status(current.Status).Final() {
  		return nil
  	}
  	return pump(stream, events, last)
  })
  ```
- `internal/jobs/progress.go:100-114`:
  ```go
  if c.ErrorType != nil {
  	e.ErrorType = ErrorType(*c.ErrorType)
  	e.Message = Describe(e.ErrorType).Message
  }
  ```
  Ignores `c.ErrorMessage` and `c.Note`.
- `app/controllers/health.go:255-261`:
  ```go
  got := make([]byte, len(body))
  if _, err := f.Read(got); err != nil {
  	return errors.New("the bucket returned nothing")
  }
  ```

Conventions to match:

- Follow `.agents/rules/go.md`: no new Go dependencies, no `//nolint`, `context.Context` first, explicit error wrapping.
- See `internal/transcribe/whisper.go:45` (`EngineLimits`) for how multi-threaded CPU limits are scaled relative to wall-clock timeouts.
- See `internal/engine/sandbox_linux.go` and `sandbox_other.go` for OS-specific signal helpers (e.g. `syscall.SIGXCPU` on Unix vs no-op on Windows).

## Commands you will need

| Purpose | Command | Expected on success |
| --- | --- | --- |
| Build & vet | `go build ./... && go vet ./...` | exit 0 |
| Targeted unit tests | `go test -count=1 ./internal/engine/... ./app/services/... ./internal/jobs/... ./app/controllers/...` | exit 0 |
| Cross-cutting tests | `go test -count=1 ./tests/... ./internal/desktopui/...` | exit 0 |
| Cross-compile check | `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...` | exit 0 |
| Full Go suite (CI / Linux) | `go test -race -count=1 ./... && golangci-lint run ./...` | exit 0 |

## Scope

**In scope** (the only files you should modify):

- `internal/engine/run.go`, `internal/engine/signal_unix.go` (create if needed), `internal/engine/signal_windows.go` (create if needed), `internal/engine/*_test.go`
- `app/services/engines.go` and `app/services/*_test.go`
- `internal/jobs/store.go`, `internal/jobs/pipeline.go`, `internal/jobs/progress.go`, and `internal/jobs/*_test.go`
- `app/controllers/apiv1/conversions.go` and `app/controllers/apiv1/*_test.go`
- `app/controllers/health.go` and `app/controllers/*_test.go`

**Out of scope** (do NOT touch):

- `app/controllers/apiv1/pdf.go`, `app/tools/`, `internal/mcp/`, `routes/` — owned by Plans `001` and `003`.
- Database schema migrations — do NOT add new columns to `conversions` in this plan.
- `go.mod`, `go.sum`, `vukem/`, `CHANGELOG.md`.

## Git workflow

- Branch: `advisor/002-fix-runner-pipe-job-claiming-and-sse-stream`
- Commit style: Conventional Commits per `.agents/rules/commits.md` — e.g.:
  - `fix(jobs): isolate per-attempt workdirs and reject concurrent claims`
  - `fix(api): close SSE stream after replaying final event and include snapshot details`
- Do NOT push or open a PR unless instructed.

## Steps

### Step 1: Fix `engine.Runner.Run` stdout draining and `SIGXCPU` timeout classification

1. In `internal/engine/run.go`, replace the `StdoutPipe()` + background `scanLines` goroutine in `attachStdout` with a bounded line-splitting `io.Writer` (e.g. `lineWriter`) assigned directly to `proc.Stdout` when `cmd.Progress != nil` (keeping `stdout.Write` capped/buffered per line and calling `cmd.Progress(line)` on each `\n`, plus a `Flush()` method called right after `proc.Wait()` for any trailing line without a newline). Because `os/exec` drains `io.Writer` stdout before `Wait()` returns (bounded by `WaitDelay`), no lines are lost and `proc.Start()` failures leak no goroutine.
2. Add a small platform helper `isCPULimitSignal(state *os.ProcessState) bool` (`signal_unix.go` with `//go:build unix` checking `ws.Signaled() && ws.Signal() == syscall.SIGXCPU`; `signal_windows.go` with `//go:build !unix` returning `false`).
3. In `internal/engine/run.go`, when `waitErr != nil` and `isCPULimitSignal(proc.ProcessState)` is true, return `result, ErrTimeout`.
4. Add unit tests in `internal/engine/` proving (a) rapid short-lived commands emitting many stdout lines deliver 100% of lines including a trailing line without a newline, and (b) `proc.Start()` failure leaves no leaked goroutine.

**Verify**: `go test -count=1 ./internal/engine/...` → exit 0, all tests pass.

### Step 2: Align shared `engine.Runner` wall-clock and CPU ceilings with tool timeouts

1. In `app/services/engines.go:79-85`, raise `engineTimeout` from `15 * time.Minute` to `30 * time.Minute` (matching `VideoConvert.Timeout()`, the longest tool on the shared runner; per-tool `ctx` deadlines still enforce shorter tool timeouts).
2. Scale `engineCPU` to accommodate multi-threaded encoders (e.g. `4 * engineTimeout` = `120 * time.Minute`, or `ffmpeg.MaxThreads * engineTimeout`, documenting why `RLIMIT_CPU` sums CPU seconds across threads — matching `internal/transcribe/whisper.go:45`).
3. Verify existing tests in `app/services/` still pass and add a test asserting `engineTimeout >= 30*time.Minute` and `engineCPU >= engineTimeout`.

**Verify**: `go test -count=1 ./app/services/...` → exit 0, all tests pass.

### Step 3: Prevent concurrent double-claiming and shared-workdir collisions in `internal/jobs`

1. Read `internal/jobs/pipeline.go` around `execute` (`:391`, `:531-595`) and `internal/jobs/reaper.go` to confirm every retry/reclaim path:
   - Ensure every retryable error path in `settle` calls `p.store.Release(ctx, conversionID)` (moving `running -> pending`) before returning the error to the queue so the redelivered job can be claimed cleanly.
   - Ensure `reaper.go` abandons stale `running` jobs (either marking them `error` or releasing to `pending`).
2. In `internal/jobs/store.go:196-206`, change `Claim` from `WhereIn("status", string(Pending), string(Running))` to `Where("status", string(Pending))` so a redelivery while another worker is still running returns `claimed = false, nil`.
3. In `internal/jobs/pipeline.go:581-595`, create a unique per-attempt directory via `os.MkdirTemp(p.root, conversionID+"-*")` (after `os.MkdirAll(p.root, 0o750)`) instead of deterministic `filepath.Join(p.root, conversionID)`, so even a crash/reclaim overlap can never clobber another attempt's files.
4. Update/add tests in `internal/jobs/` verifying: (a) calling `Claim` twice returns `true` then `false`, (b) `Release` transitions `running -> pending` allowing a subsequent `Claim` to succeed, and (c) two attempts create distinct workdirs.

**Verify**: `go test -count=1 ./internal/jobs/...` → exit 0, all tests pass.

### Step 4: Fix SSE `Stream` stale-status hang and `jobs.Snapshot` `ErrorMessage`/`Note`

1. In `internal/jobs/progress.go:100-114` (`Snapshot`):
   - When `c.ErrorType != nil`: set `e.ErrorType = ErrorType(*c.ErrorType)` and prefer `*c.ErrorMessage` when `c.ErrorMessage != nil && *c.ErrorMessage != ""`, falling back to `Describe(e.ErrorType).Message`.
   - When `e.Status == Finished && c.Note != nil && *c.Note != ""`: set `e.Message = *c.Note`.
2. In `app/controllers/apiv1/conversions.go:548-595`:
   - Change `replay` to return `(last int64, ended bool, err error)` where `ended` is `true` if any replayed event has `e.Status.Final()`.
   - In `Stream`, return `nil` immediately (do not call `pump`) if `jobs.Status(current.Status).Final() || ended`.
   - Also check the edge case where a conversion finished between `Find` and `Subscribe` without leaving an event after `Last-Event-ID`: re-fetch status or check `ended` before entering `pump`.
3. Add tests in `internal/jobs/` (for `Snapshot` with `ErrorMessage` and `Note`) and `app/controllers/apiv1/` (for `Stream` terminating immediately when a conversion finishes before `Subscribe`).

**Verify**: `go test -count=1 ./internal/jobs/... ./app/controllers/apiv1/...` → exit 0, all tests pass.

### Step 5: Fix `Health.checkStorage` partial/EOF read handling

1. In `app/controllers/health.go:255-261`, replace `f.Read(got)` with `io.ReadFull(f, got)`.
2. Add a unit test in `app/controllers/` using a stub reader that returns `(1, nil)` then `(1, io.EOF)` (and one returning `(2, io.EOF)`) to prove `checkStorage` succeeds.

**Verify**: `go test -count=1 ./app/controllers/... ./tests/...` → exit 0, all tests pass.

## Test plan

- `internal/engine/`: stdout burst test (last line with and without `\n`), failed `Start()` no-leak test.
- `internal/jobs/`: double-claim returns `false`; `Release` enables re-claim; `Snapshot` preserves custom `ErrorMessage` and `Note`.
- `app/controllers/apiv1/`: SSE `Stream` exits cleanly when conversion completes between `Find` and `Subscribe`.
- `app/controllers/`: `checkStorage` succeeds on short-read + `(n, io.EOF)` reader.
- Verification: `go test -count=1 ./internal/engine/... ./app/services/... ./internal/jobs/... ./app/controllers/... ./tests/...` → all pass.

## Done criteria

Machine-checkable. ALL must hold:

- [ ] `go build ./... && go vet ./...` exits 0
- [ ] `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...` exits 0
- [ ] `go test -count=1 ./internal/engine/... ./app/services/... ./internal/jobs/... ./app/controllers/... ./tests/...` exits 0
- [ ] `Select-String -Path internal/engine/run.go -Pattern 'StdoutPipe'` returns no matches
- [ ] `Select-String -Path internal/jobs/store.go -Pattern 'WhereIn\("status", string\(Pending\), string\(Running\)\)'` returns no matches
- [ ] `Select-String -Path app/controllers/health.go -Pattern 'io\.ReadFull'` matches in `checkStorage`
- [ ] No files outside the in-scope list are modified (`git status --short`)
- [ ] `plans/README.md` status row for `002` updated

## STOP conditions

Stop and report back (do not improvise) if:

- Changing `Claim` to `Where("status", string(Pending))` breaks an existing reaper or queue-retry test whose contract intentionally relies on re-claiming `running` rows without calling `Release` first — report which test and why.
- Any live code in the in-scope files does not match the "Current state" excerpts.
- Any verification command fails twice after a reasonable fix attempt.

## Maintenance notes

- `internal/jobs/pipeline.go` creates unique per-attempt directories under `WORK_DIR`; ensure any future crash-recovery sweeper deletes orphaned `<id>-*` directories older than the longest tool timeout.
- Plan `003` builds on `jobs.Store.Finish`/`Failure`/`Cancel` to scrub PDF passwords on settlement.
