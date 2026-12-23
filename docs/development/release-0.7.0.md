# Release 0.7.0: Node.js choice in the job image and named job limits

Minor release after v0.6.3 (`da10cc4`). It carries the runner side of P6 part 5: a job image with Node.js 22, 24 and 26 that each job chooses from, failure messages that name the memory, process or time limit that stopped a job, and build agents told to run only focused tests.

Tickets and evidence:

| Origin | Ticket and contract | Earlier release record |
| --- | --- | --- |
| 0.7.0 | P6 part 5 (tests and the job container), handed off by the master (Argon) on 22 and 23 December 2026; app side on app `main` at `255e0a392` | [release-0.6.3.md](release-0.6.3.md) |

## Why a minor release

The release records use a minor version for new behaviour (0.5.4 assistant browser sign-in, 0.6.0 visit-bound jobs and agent limits) and a patch version for fixes only (0.6.1 to 0.6.3). This release adds behaviour: the job image changes its default Node.js from the image's own version to 24 and adds 22 and 26, the runner chooses a version per job, and three failure messages change their text. There is no protocol change, so it is not a major step.

## Compatibility

- **Minimum app: unchanged from v0.6.0, commit `19aad8255`.** App `255e0a392` or later shows the new limit messages in plain words and lets one admin set memory, CPUs and processes per job on the Runner page. The runner already accepted `job_memory_mb`, `job_cpus` and `job_pids` from the dashboard, and the app sent 4096, 2 and 512 before; with the defaults the delivered document is unchanged.
- **Install order.** App first, then the runner, then the job image. Every order works; with an older app the limit messages show raw.
- **Control plane.** No protocol change. No new envelope, field, feature or failure code. The messages of `agent_wall_clock_limit_reached` and of `agent_exit` for a memory or process limit change their text: `agent_wall_clock_limit_reached: <minutes> minutes`, `job_memory_limit_reached: <MB> MB`, `job_process_limit_reached: <count>`.
- **Configuration.** 0.7.0 adds no key.
- **State migration.** No journal schema change.
- **Job image.** Changed. Node.js 22.24.0, 24.24.0 and 26.15.1 under `/opt/node/<major>/bin`, 24 as `/usr/local/bin/node`, `libatomic1` for Node.js 26, and the labels `com.ourplatform.node-versions` and `com.ourplatform.package-managers`. Claude Code stays at 2.1.326. `build.sh` passes `TARGETARCH` to the build. A project without a Node.js version now gets 24 instead of the image's own version.
- **Older job image.** A job image without the labels keeps its own Node.js and `PATH`; the runner claims no version and says a newer job image is needed to choose.
- **Going back to v0.6.3.** Install v0.6.3 again; nothing to undo. v0.6.3 ignores the labels and runs the new image with its default Node.js 24.
- **Platform.** As in v0.6.0. The job image is built for linux/amd64 only.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.7.0`.

### 0.7.0 (`da10cc4..90fbf63`)

- The job image ships Node.js 22, 24 and 26 with 24 as the default (`aaf7365`).
- Each job uses the Node.js version the project asks for (`103019c`), only among the versions the job image states in its labels (`90fbf63`).
- A job stopped by its memory or process limit, or by the wall clock, names the limit in its failure message and in a runner status line (`9531820`).
- Configuration docs for the Node.js choice and the limit messages (`97de8a5`).
- This record, the `## v0.7.0` CHANGELOG entry and version `0.7.0`.

## Vector pins

Every file in [release-0.6.0.md](release-0.6.0.md#vector-pins) keeps its hash. Between `da10cc4` and `90fbf63` no file under `api/` and no test vector changed.

## Checks run

On 23 December 2026 on `p6-job-env`. By the master's instruction no tests were run.

| Check | Result |
| --- | --- |
| `go build ./...` | pass |
| `sh scripts/check.sh format vet names` | pass |
| Local job image build (rootful and rootless Docker, not pushed) | pass after adding `libatomic1`; labels read back; Node.js 22, 24 and 26 with npm and pnpm run under the job's flags and under the nested sandbox |
| Tests, GoReleaser, registry push | not run; left to the master's release run |

## Live results

Not yet run. After the upgrade and the job image change on `ubuntu-kranj`:

1. `journalctl -u meltora-runner` shows the runner connected with version 0.7.0.
2. A job's log and status lines name the Node.js version it used; a repository with `.nvmrc` 22 gets 22.
3. A job that hits its memory limit fails with `job_memory_limit_reached: <MB> MB`.

## Unverified

- No Go test of this branch was run, and the release workflow runs only `format vet names` on the tag, not `test`, although `docs/release.md` says `format vet test`.
- No real Claude Bash tool call ran inside the new image; the nested sandbox was checked with `bwrap` and `srt` by hand.
- The label read and the Node.js choice on a real runner job start.
- The arm64 job image (the release builds amd64 only).
- The GPG signatures of the Node.js SHASUMS files; each download is checked against a pinned SHA-256.

## Operator guidance

- Upgrade the runner from v0.6.3; no configuration change.
- Then set the job image on the Runner page to this release's `job-image.txt` and restart the runner. Until then the runner keeps the old image and its Node.js.

## Known issues and follow-ups

- Every open item of [release-0.6.3.md](release-0.6.3.md#known-issues-and-follow-ups) still applies.
- Job admission reserves `job_memory_reservation_mb` (2048 MB) per job while each job may grow to `job_memory_mb`, so concurrent jobs can overcommit the host.
- `docs/release.md` names `test` among the release gates; the workflow does not run it.
