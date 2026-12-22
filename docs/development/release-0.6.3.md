# Release 0.6.3: Claude settings staging left out at any depth

Patch release after v0.6.2 (`cdc1f57`). It stops previews and checks from failing when Claude Code leaves its private `.claude/.cc-writes` staging folder below the repository root.

Tickets and evidence:

| Origin | Ticket and contract | Earlier release record |
| --- | --- | --- |
| 0.6.3 | ME2E-32 on host `ubuntu-kranj`, job attempt `3a4a7534-b2fe-4fcb-a8af-855aebc198df`, handed off by the master (Argon) on 22 December 2026 | [release-0.6.2.md](release-0.6.2.md) |

## Incident

On 22 December 2026, ME2E-32 ran on runner 0.6.2. Both `platform_deploy_preview` calls failed, at 16:51:47 and 16:52:02 UTC, with `code=commit_set_unavailable` and "the checkout repositories/ee52ba24-... has an entry the runner cannot read at src/i18n/locales/.claude/.cc-writes".

## Cause

Claude Code stages settings writes in a `.cc-writes` folder next to the settings file it writes, as `<dir>/.claude/.cc-writes`. It creates that folder with mode 0700, owned by the job user, so the runner cannot read it ([runner-docker-build-checks.md](runner-docker-build-checks.md), REQ-01). The runner's exclusion held one path only, `.claude/.cc-writes` at the root of each candidate, so the copy hit the nested folder, could not open it and refused the snapshot.

Why Claude Code wrote settings in `src/i18n/locales` in this job is not confirmed; a settings file or the agent's working directory there is the likely reason.

## Fix

The snapshot copy leaves out a `.cc-writes` entry directly inside a `.claude` directory at any depth of a candidate (`.claude/.cc-writes`, `src/i18n/locales/.claude/.cc-writes`, …) when all of these hold:

- the name matches exactly, with the same case;
- the path contains no line break;
- the start commit does not track that exact path. This is checked with `git cat-file --batch-check <start>:<path>` in the trusted repository, once per matching path per snapshot.

A left-out entry is never opened, read or followed as a symbolic link, and an earlier cached copy of it is removed. A path the start commit tracks is read and compared like any other file, and refused when unreadable. Every other entry the runner cannot read is still refused with "has an entry the runner cannot read at <path>". A `.claude` folder that held only `.cc-writes` adds nothing to the result, because Git stores no empty directories.

The rule sits in the one shared snapshot step (`resolveAgentResult` → `copyCandidate`). Its callers:

- the iterative `platform_run_check` and the required checks (`check_workspace.go`);
- the `platform_deploy_preview` commit set (`preview.go`);
- the build result (`agent_result_publication.go`);
- the pause checkpoint (`job_control.go`).

The patch artifact is a trusted `git diff` of the result commit, and the check workspace is built from the result commits, so neither can contain a left-out entry.

## Compatibility

- **Minimum app: unchanged from v0.6.0, commit `19aad8255`.**
- **Control plane.** No protocol change. No new envelope, field, feature, failure code or destroy reason.
- **Configuration.** 0.6.3 adds no key.
- **State migration.** No journal schema change.
- **Job image.** No change to `packaging/job-image`; Claude Code stays at 2.1.326. The release workflow still builds and pushes the image under the new tag.
- **Result commits.** A commit is unchanged unless the checkout held an untracked nested `.claude/.cc-writes`. 0.6.2 refused such a snapshot, so it produced no commit at all.
- **Going back to v0.6.2.** Install v0.6.2 again; nothing to undo.
- **Platform.** As in v0.6.0.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.6.3`.

### 0.6.3 (`cdc1f57..0e827d0`)

- The harness-state exclusion applies at any depth, with tests and updated `docs/configuration.md` and `docs/TESTING.md` (`0e827d0`).
- This record, the `## v0.6.3` CHANGELOG entry and version `0.6.3`.

## Vector pins

Every file in [release-0.6.0.md](release-0.6.0.md#vector-pins) keeps its hash. Between `cdc1f57` and `0e827d0` only files in `internal/daemon` and `docs` changed.

## Checks run

On 22 December 2026 on `chore/release-0.6.3`. By the master's instruction, only build, vet, format and the name check were run; no tests.

| Check | Result |
| --- | --- |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `sh scripts/check.sh format vet names` | pass |
| Tests, GoReleaser | not run for this preparation; left to the master's release run |

## Live results

There is no live reproduction yet; the prod walk is the live check. After the upgrade:

1. `journalctl -u meltora-runner` shows the runner connected with version 0.6.3.
2. A job whose agent leaves `.claude/.cc-writes` below the repository root gets a preview. Its `platform_run_check` calls are not refused with "has an entry the runner cannot read at …/.claude/.cc-writes", and the pushed tree contains no `.cc-writes` entry.

## Unverified

- The new tests in `internal/daemon/agent_harness_state_test.go` were not run. They compile under `go vet`.
- There is no live or rootless reproduction of the nested case. The gated rootless test (`TestIterativeSnapshotSkipsHarnessStateDuringARootlessHandOff`) covers only the root path and was not run either.
- Why Claude Code created the folder in `src/i18n/locales` was not confirmed.

## Operator guidance

- Upgrade the runner from v0.6.2; no configuration change.

## Known issues and follow-ups

- Every open item of [release-0.6.2.md](release-0.6.2.md#known-issues-and-follow-ups) still applies.
- The runner sends every `observedAt` from its own host clock and applies no server offset. The app side is being changed to accept a small difference; the runner is unchanged.
- A gated rootless test for a nested `.claude/.cc-writes` would close the live gap without a full job.
