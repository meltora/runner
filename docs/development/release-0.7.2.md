# Release 0.7.2: a runner restarted during a job takes work again

Patch release after v0.7.1 (`c470743`). It ends a lease recovered at startup by itself, so a runner that restarts during a job does not stay out of work until the next restart. It also gives the dependency install its own progress milestone.

Tickets and evidence:

| Origin | Ticket and contract | Earlier release record |
| --- | --- | --- |
| 0.7.2 | Recovered lease never ends, handed off by the master (Argon) on 23 December 2026 after the v0.7.1 install on `ubuntu-kranj` | [release-0.7.1.md](release-0.7.1.md) |
| 0.7.2 | Progress milestone `installing_dependencies`, handed off by the master (Argon) on 23 December 2026 | this record |

## What happened

On 23 December 2026 (UTC) the runner service on `ubuntu-kranj` was restarted at 10:08:31 while attempt `f27ff8d6-fcb1-44a2-a990-9f4e79853365` was stuck. The new process started at 10:09:07 and recovered the durable lease (expiry 10:12:37). It sent `lease_reconciliation_required` once per connection, twice in all. The app has no handler for that event and answered `unsupported_message`, which v0.7.1 recorded as a rejection and nothing more. At 10:10:02 the app revoked the lease (`heartbeat_stale`) and failed the attempt.

The runner kept the attempt in `recoveredAttempts`. At 10:23:09, ten minutes after the lease expired, the heartbeat still said `reconciliation_required` with no active job, so the fleet policy gave it no work and no update command at 10:20. Only a second restart after the expiry cleared it, because `recoverDurableLeases` drops expired leases at startup.

Why nothing cleared it, read in the v0.7.1 code:

- `monitorLease` runs only inside an active `jobRunner`. A recovered lease has no job runner, so nothing watched its expiry.
- There is no lease-revoke command. The only way the control plane could end a recovered lease was `cancel_job`, which for an attempt without a job runner calls `cancelRecoveredLease` and does the full cleanup. The app does not send `cancel_job` when it revokes a lease, and it delivers commands only for an active, unexpired lease whose attempt is dispatched or running, so a cancel sent after the revoke would never have arrived.
- The answer to `lease_reconciliation_required` (ack or rejection) was not tied to the recovered lease.

## Why a patch release

A fix and one renamed progress milestone. No configuration, journal schema or job image change. The protocol is unchanged: `lease_reconciliation_required` has the same payload, and the milestone is free text in the protocol.

## Compatibility

- **Minimum app: unchanged from v0.6.0, commit `19aad8255`.**
- **New runner, app before `8d00481b3`.** The app answers `lease_reconciliation_required` with `unsupported_message`. The runner takes that rejection as the end of the recovered lease and cleans up at once. The app ends its own lease and attempt as before, through `heartbeat_stale` or expiry.
- **New runner, app `8d00481b3` or later.** The app ends the lease and attempt for that runner, attempt and fencing token and acks the event; the runner cleans up on the ack, within seconds of reconnecting.
- **Old runner (v0.7.1 or earlier), app `8d00481b3` or later.** The app ends the lease and attempt at once and acks the event, so the event no longer stays unacknowledged. The old runner still clears the recovered lease only on job completion, `cancel_job` or a restart, so it needs one restart after the lease has expired, or the upgrade to 0.7.2.
- **Expiry backstop.** Whatever the app answers, or if it never answers, the recovered lease ends when it expires. A background loop checks every `leaseMonitorTick` (1 second) with the lease renewal clock.
- **Journal.** Events sent by v0.7.1 under random IDs are replayed as before; their answers do not match a recovered lease and change nothing, and the expiry backstop still applies. No journal schema change.
- **Progress milestone.** The app's progress schema takes any milestone up to 1024 characters, so `installing_dependencies` is accepted by every app that accepts progress events.
- **Job image.** No change to `packaging/job-image`. The v0.7.1 job image keeps working.
- **Going back to v0.7.1.** Works; a restart during a job then again leaves the runner out of work until the next restart after the lease expiry.
- **Platform.** As in v0.6.0.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.7.2`.

### 0.7.2 (`c470743..HEAD`)

- `internal/daemon/recovered_lease.go` (`ee5afae`):
  - `lease_reconciliation_required` is sent with a stable event ID derived from the lease ID, attempt ID, job ID, fencing token and expiry. A reconnect replays the one journaled event instead of adding another.
  - An ack of that event requests the end of the recovered lease with reason `reconciliation_acknowledged`; a rejection requests it with `reconciliation_rejected_<code>`.
  - `recoveredLeaseLoop` ends recovered leases without an active job once they expire, with reason `lease_expired`, and clears a recovered flag whose lease is already gone.
- Review fix after `29a8167`, in `internal/daemon/recovered_lease.go`, `daemon.go`, `job_cancel.go` and `job.go`. The first version ended the lease through `cancelRecoveredLease`, which clears the lease and the recovered flag before it cleans up and, with no job and no lease left, removes every job directory. From the loop goroutine that could delete the directories of a job the app started as soon as the heartbeat said idle. From `OnEventAck` and `OnEventRejected` it ran on the read loop, where a slow cleanup stops pongs and commands and a dropped connection cancels the cleanup half way after the lease is already cleared. Now:
  - `OnEventAck` and `OnEventRejected` only record that the recovered lease is over and wake the loop; they return at once.
  - All ending work runs in `recoveredLeaseLoop` on the daemon context, not the connection context. A dropped connection does not stop it.
  - Order: remove the attempt's containers (30-second timeout), detach its preview network, remove only the job paths the journal recorded for that attempt, then clear the journal lease, release the lease and clear the recovered flag, then signal the heartbeat. Until the last step the heartbeat says `reconciliation_required` and the durable lease stays, so a restart in the middle recovers the lease again. With no recorded paths nothing is removed and the rest is left to the next startup's orphan sweep. The loop never calls `cleanupOrphanedJobState`.
  - A failed end is retried after a pause that starts at two monitor ticks (2 seconds) and doubles up to 5 minutes; each failure is logged once at WARN with the count and the next pause. A container that cannot be removed, for example because Docker does not answer, keeps the lease and is retried without limit, because the job may still be running. Job files that cannot be removed are retried 5 times; then the runner logs that it leaves them for the next startup, clears the lease and takes work again.
  - The loop and a `cancel_job` or emergency stop for the same recovered attempt claim it first, so the same lease is never ended twice at once. `cancel_job` keeps its existing synchronous cleanup on the read loop; a failed cancel leaves the attempt to the loop's retry.
  - `start_job` for an attempt that is still marked recovered is refused as `runner_busy`. A `start_job` for another attempt while a recovered lease is being ended is admitted as before and is safe: its work directory is a new `MkdirTemp` name recorded under its own attempt, containers and the preview network are removed only by the recovered attempt's label and name, and the journal lease is cleared by attempt.
- `internal/daemon/daemon.go` (`ee5afae`): `OnConnected` uses the stable-ID send and `Run` starts the loop.
- `internal/daemon/workspace_dependencies.go` (`553db2a`): the progress event before the dependency install uses the milestone `installing_dependencies` (it was `provisioning`), with the same task text `installing dependencies`. It is still sent only when at least one repository has something to install, before the install proxy starts, through `publishProgress`, whose error is ignored. It waits on nothing that exists only after the job starts. Like every progress event, a stalled connection can hold the send for at most the transport's 15-second write timeout.
- This record, the `## v0.7.2` CHANGELOG entry and version `0.7.2`.

The milestone name `installing_dependencies` and the app's revocation reason `runner_restarted` are relied on by the app's job-visibility work.

## Vector pins

Every file in [release-0.6.0.md](release-0.6.0.md#vector-pins) keeps its hash. Between `c470743` and this release no file under `api/` and no test vector changed.

## Checks run

On 23 December 2026 on `fix/recovered-lease-expiry`. By the master's instruction no test suite was run.

| Check | Result |
| --- | --- |
| `gofmt -l internal cmd` | empty |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `sh scripts/check.sh format vet names` | pass |
| `prepare-release.sh v0.7.2 false preflight` | pass |
| Throwaway reproduction (not committed), see below | pass |
| Tests, GoReleaser, registry push | not run; left to the master's release run |

The throwaway reproduction was an in-package Go test run with `go test -race -run TestRepro ./internal/daemon/` in temporary directories, with a recovered lease in the durable lease store and the journal:

1. Before expiry the lease stays and the heartbeat says `reconciliation_required`.
2. After expiry the loop ends it: no durable lease, no recovered flag, no active job and an idle heartbeat.
3. An ack of the stable event ID ends it at once; sending the event again adds no journal record; an ack of an unrelated event ID changes nothing.
4. A rejection with `unsupported_message` (what an older app answers) ends it at once.
5. Slow cleanup, ack and dropped connection: with a preview network detach that blocks, `OnEventAck` returned within 50 ms; the connection context was then cancelled; during the cleanup the lease, the durable lease and the recovered flag stayed and the heartbeat said `reconciliation_required`; after the detach was released the lease ended, the heartbeat was idle and the recorded job directory (with a `node_modules` tree) was gone.
6. `start_job` during a slow cleanup, with several job slots: a `start_job` for the recovered attempt with a higher fencing token was refused as `runner_busy`; a `start_job` for another attempt started, and after the cleanup finished its work directory, lease and job were intact while the recovered attempt's directory was gone.
7. Docker not answering: a fake `docker` that failed 7 times kept the lease and a `reconciliation_required` heartbeat through every failure, with pauses of 40, 80, 160, 320, 640, 1280 and 2560 ms at a 20 ms tick, then ended the lease on the 8th call. The pause is capped at 5 minutes.
8. Leftover directory: with the `jobs` directory made read-only the recorded job directory could not be removed; after the file retries the lease ended, the heartbeat was idle and the directory was left for the next startup.

## Live results

Not yet run. After the upgrade on `ubuntu-kranj`:

1. `journalctl -u meltora-runner` shows the runner connected with version 0.7.2.
2. Restart the runner service during a job. After the reconnect the log shows the recovered lease ended, the heartbeat returns to idle and the runner takes the next job without another restart.
3. A build on a pnpm repository shows the `installing_dependencies` milestone before the agent starts.

## Unverified

- No Go test suite of this branch was run.
- The fix on a real runner restart under Docker isolation. Container removal was exercised only with a fake `docker`, and preview-network removal only with a fake controller.
- Root-owned job output under Docker isolation: the ownership reclaimer was not exercised by the reproduction.
- The progress milestone on a real build.

## Operator guidance

- Upgrade the runner from v0.7.1; no configuration or job image change.
- A runner already stuck in `reconciliation_required` on v0.7.1 is cleared by restarting it after its lease expired, or by installing 0.7.2 by hand.

## Known issues and follow-ups

- Every open item of [release-0.7.1.md](release-0.7.1.md#known-issues-and-follow-ups) still applies.
- No committed test covers the recovered-lease loop or the event answers; the throwaway reproduction should become one.
- `cancel_job` and the emergency stop still end a recovered lease synchronously on the read loop through `cancelRecoveredLease`, which may remove every orphaned job directory when nothing else runs. That is safe there because `start_job` is handled on the same read loop, but a slow cleanup still holds up pongs and commands. The app does not send `cancel_job` for a revoked lease today.
