# Release 0.6.0: visit-bound jobs and agent run limits

Minor release after v0.5.8 (`39ea551`). It carries the runner side of the workflow builder repair plan item 33: P3-A (visit-bound manifests) and P3-C (agent_run limits in the manifest, enforced by the runner).

Tickets and evidence:

| Origin | Ticket and contract | Earlier release record |
| --- | --- | --- |
| 0.6.0 | Workflow builder repair plan P3-A and P3-C, approved by the user and handed off by the master (Argon) on 20 December 2026; app sides live on prod at `5a25d63ae` (P3-A) and `19aad8255` (P3-C) | [release-0.5.8.md](release-0.5.8.md) |

## Compatibility

- **Minimum app for the new fields: commit `19aad8255`**, live on prod since 20 December 2026. It sends `visit_id` and `agent_limits` only to runners that report `job_spec_visit_id` and `job_spec_agent_limits`.
- **Install order.** App first (done), then the runner. An older app keeps working with 0.6.0: it never sends the new fields. An older runner keeps working with the new app: it does not report the features, so the app leaves the fields out and enforces only the step ceiling.
- **Control plane.** Two optional job spec fields (`visit_id`, `agent_limits`), two protocol features (`job_spec_visit_id`, `job_spec_agent_limits`) and one failure code (`agent_wall_clock_limit_reached`). Job spec decoding stays strict; `agent_limits` refuses unknown keys and is range-checked (step ceiling 1 to 12, wall clock 1 to 90 minutes, retry ceiling 0 to 2).
- **Configuration.** 0.6.0 adds no key.
- **State migration.** 0.6.0 adds no journal schema change.
- **Job image.** Unchanged.
- **Going back to v0.5.8.** Install v0.5.8 again; the app stops sending the new fields once the capability manifest no longer reports them. Nothing to undo.
- **Platform.** As in v0.5.8.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.6.0`.

### 0.6.0 (`39ea551..6b69211`)

- Job specs accept an optional `visit_id`, and the runner reports `job_spec_visit_id` (`771cb1c`).
- Job specs accept an optional `agent_limits` (`node_id`, `visit_id`, `step_ceiling`, `step_index`, `wall_clock_minutes`, optional `retry_ceiling`), and the runner reports `job_spec_agent_limits` (`6b69211`).
- A wall-clock deadline starts when the provider process starts. It does not move with lease renewals. When it fires, the runner kills the provider and finishes the job failed with `agent_wall_clock_limit_reached` and the message `wall-clock limit reached: the agent ran for N minutes`; a build still preserves its partial work. A token budget stop that happened first keeps its own code (`6b69211`).
- The step ceiling is not enforced by the runner; the app blocks a session past the ceiling with `agent_step_limit_reached` before dispatch.
- This record, the `## v0.6.0` CHANGELOG entry and version `0.6.0`.

## Vector pins

Every file in [release-0.5.8.md](release-0.5.8.md#vector-pins) keeps its hash; no vector file changed between `39ea551` and this commit. No pin refers to an app commit, so none needed updating for app `19aad825556eeb7f66055dd2b6755745261578a8`.

## Checks run

On 20 December 2026 on `p3c-agent-limits` (from `6b69211`). By the master's instruction only build, vet and format were run for this preparation; no tests.

| Check | Result |
| --- | --- |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `gofmt -l api internal cmd` | no files |
| Tests, `scripts/check.sh`, GoReleaser | not run for this preparation; left to the master's release run |

## Live results

Not yet run. After the upgrade, on prod:

1. In the builder, set the agent_run node to `wallClockMinutes` 5 and `stepCeiling` 2, publish and bind the version.
2. Request a plan, approve it and authorize the build.
3. The runner's capability manifest reports `job_spec_visit_id` and `job_spec_agent_limits`, and the `start_job` in the runner log carries `visit_id` and `agent_limits` with `wall_clock_minutes` 5 and `step_ceiling` 2.
4. A build that runs past 5 minutes is stopped and finishes failed with `agent_wall_clock_limit_reached`; the run's step bar marks agent_run failed.
5. On another run, a third session in one visit (review continuation or resume) is blocked by the app with `agent_step_limit_reached` and the visit closes failed.

## Operator guidance

- Upgrade the runner from v0.5.8; no configuration change.

## Known issues and follow-ups

- `agent_wall_clock_limit_reached` is not a failed build retry source code in the app, so such a build cannot be retried through failed build retry.
- The run detail does not show the limits yet.
- Every open item of [release-0.5.8.md](release-0.5.8.md#known-issues-and-follow-ups) still applies.
