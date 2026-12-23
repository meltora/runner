# Release 0.7.1: jobs with a start notice no longer hang

Patch release after v0.7.0 (`ee0c321`). It fixes a deadlock that stopped every job whose repository gives a start notice right after `job_started`.

Tickets and evidence:

| Origin | Ticket and contract | Earlier release record |
| --- | --- | --- |
| 0.7.1 | Runner v0.7.0 hangs on real jobs, handed off by the master (Argon) on 23 December 2026 after the first real job on `ubuntu-kranj` | [release-0.7.0.md](release-0.7.0.md) |

## What happened

The first real job on v0.7.0 (a planning job on `ubuntu-kranj`) ran its agent container to a clean exit, but the runner sent nothing after `job_started`: no sanitized logs, no result, and the job stayed running in the app. The `docker run` client was blocked writing to the job's output pipe because the runner had stopped reading it.

`run()` takes `jr.procMu` before starting the provider and holds it across `finalizeProviderStart`. In v0.7.0 `finalizeProviderStart` ended by publishing the start notices, and `publishRunnerStatus` locks `jr.procMu` again. `sync.Mutex` is not reentrant, so the job goroutine blocked on itself with the lock held. The output reader then blocked on the same lock, the wall-clock deadline was never started, and `cancelRun` blocked on the lock too. Every Docker job whose repository gives a start notice was affected: a Node.js version from `.nvmrc`, `.node-version` or `package.json`, or a `packageManager` the job image does not list.

## Why a patch release

Fix only. No new behaviour, no protocol, configuration, journal or job image change.

## Compatibility

- **Minimum app: unchanged from v0.6.0, commit `19aad8255`.**
- **Control plane.** No protocol change. The start notices are the same runner status lines as in v0.7.0, still after `job_started`.
- **Configuration.** 0.7.1 adds no key.
- **State migration.** No journal schema change.
- **Job image.** No change to `packaging/job-image`. The release workflow builds and pushes the image under the new tag; the v0.7.0 job image keeps working.
- **Going back to v0.7.0.** Not advised: jobs with a start notice hang again. Going back to v0.6.3 works as described in [release-0.7.0.md](release-0.7.0.md#compatibility).
- **Platform.** As in v0.6.0.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.7.1`.

### 0.7.1 (`ee0c321..8f1e7da`)

- The start notices are published from `run()` after `jr.procMu` is released, only when `finalizeProviderStart` succeeded, and after the wall-clock deadline and the memory-limit watch have started. The durable `job_started` event is still recorded first, inside `finalizeProviderStart` (`8f1e7da`).
- The memory-limit watch closes the `docker events` output when it is cancelled, so its `stop()` cannot wait on a child of a `docker` wrapper that keeps the pipe open (`8f1e7da`).
- This record, the `## v0.7.1` CHANGELOG entry and version `0.7.1`.

## Review of the other v0.7.0 additions

Every other caller of `publishRunnerStatus`, `publishSanitizedAgentStatus` and `sendSanitizedLog`, and everything else added between v0.6.3 and v0.7.0, was checked for a lock held during the call, a wait that cannot end, or a goroutine that outlives the job:

- `publishSanitizedAgentStatus` is called from the output reader without the lock; it and `publishRunnerStatus` hold `jr.procMu` only to count the line. `sendSanitizedLog` holds no lock and sends with a 5-second timeout.
- `publishWallClockStatus` and `resourceLimitFailure` are called from `run()` after the agent exited, without the lock.
- `resolveNodeRuntime` runs before the lock is taken; its image label read has a 30-second timeout and its cache has its own mutex.
- `startJobOOMWatch` derives its context from the job context and `stop()` is reached on every path after `proc.Wait()`, so the watch does not outlive the job. `exec.CommandContext` kills `docker events` on cancel. In v0.7.0 `stop()` could still block if a child of the `docker` command kept stdout open (a wrapper script); this release closes the pipe on cancel. `stop()` otherwise waits at most the 1-second event drain.

## Vector pins

Every file in [release-0.6.0.md](release-0.6.0.md#vector-pins) keeps its hash. Between `ee0c321` and `8f1e7da` no file under `api/` and no test vector changed.

## Checks run

On 23 December 2026 on `fix/job-start-notice-deadlock`. By the master's instruction no test suite was run.

| Check | Result |
| --- | --- |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `sh scripts/check.sh format vet names` | pass |
| `prepare-release.sh v0.7.1 false preflight` | pass |
| Throwaway reproduction (not committed), see below | hangs on v0.7.0, passes with the fix |
| Tests, GoReleaser, registry push | not run; left to the master's release run |

The throwaway reproduction was an in-package Go test run with `go test -run TestRepro ./internal/daemon/` in temporary directories. It drove a direct-isolation planning job with agent run authority and a start notice through provider start, with a fake supervisor:

1. **Start notice.** v0.7.0: `jr.run` did not return within 10 seconds; the last event was `job_started`, the job goroutine was blocked in `publishRunnerStatus` under `finalizeProviderStart`, and the output reader was blocked on `jr.procMu`. With the fix: `job_started`, then the notice as a `sanitized_log`, then `job_finished`.
2. **Cancel right after start.** A process that runs until killed, cancelled 100 ms after start. v0.7.0: hang; `cancelRun` was blocked on `jr.procMu`. With the fix: `job_finished` with state `cancelled`.
3. **Memory-limit watch.** A fake `docker` on a temporary `PATH` whose child keeps stdout open. v0.7.0: `stop()` still blocked after 5 seconds. With the fix: `stop()` returned at once.

## Live results

Not yet run. After the upgrade on `ubuntu-kranj`:

1. `journalctl -u meltora-runner` shows the runner connected with version 0.7.1.
2. A job on a repository with `.nvmrc` shows the Node.js status line after `job_started`, sends its logs and finishes in the app.
3. Cancelling a running job stops it.

## Unverified

- No Go test suite of this branch was run.
- The fix on a real runner job under Docker isolation.
- What happens to the job stuck on v0.7.0 (attempt `f27ff8d6-fcb1-44a2-a990-9f4e79853365`) when the runner restarts; it was not reproduced here. Whether the v0.7.0 service stops within systemd's stop timeout with the job goroutine blocked was not checked either.

## Operator guidance

- Upgrade the runner from v0.7.0; no configuration or job image change.
- A runner with a stuck job does not take the update by itself. Read in `internal/daemon/update.go`, not run: the update drain waits while a job is active and fails with `drain_deadline_exceeded` after its deadline (30 minutes by default), and a cancel from the app blocks on the same lock. Restart the runner service first, or install 0.7.1 by hand, then the stuck job is handled as a recovered lease on startup.

## Known issues and follow-ups

- Every open item of [release-0.7.0.md](release-0.7.0.md#known-issues-and-follow-ups) still applies.
- The output reader sends each sanitized log line synchronously with a 5-second timeout, so a slow control plane slows the reading of agent output. This predates v0.7.0.
- No committed test covers a job with a start notice under agent run authority; the throwaway reproduction should become one.
