# Release 0.7.3: a mirror gc no longer breaks the workspace clone

Patch release after v0.7.2 (`575fa86`). Git's automatic gc on a repository mirror ran detached and outlived the mirror lock, so it could delete pack files while a job cloned from the mirror.

Previous record: [release-0.7.2.md](release-0.7.2.md). The ticket was handed off by the master (Argon) on 28 December 2026.

## What happened

On 28 December 2026 at 15:03:21 UTC, planning of a test ticket failed on `ubuntu-kranj` (v0.7.2) with `workspace_preparation_failed`:

```
git clone --no-hardlinks --no-checkout .../repos/mirrors/repo-7bc2e9c1ef070a88ddd39e0213c415b0.git ...:
fatal: failed to copy file to '.../objects/pack/pack-c20720150ec6e2f07c5e86eb8d44d9a2718ad7bc.pack': No such file or directory
```

Right afterwards the mirror held only one new pack and one cruft pack, both from the minute of the failure, and `git fsck` was clean. A retry of the planning at 15:05:35 UTC passed.

Cause, read in the v0.7.2 code:

- A `git fetch` into a mirror ended with `git maintenance run --auto`, which runs `gc --auto`. Once the mirror has more than 50 packs or about 6700 loose objects, that gc detaches into the background (`gc.autoDetach` defaults to true).
- Fetches that could start it:
  - `Register` (`internal/repo/repo.go`, `fetch --prune origin`).
  - `fetchObservedCommit`, which is the planning path: it fetches, then clones at once.
  - `importBundle`.
  - `ImportPreviewCommit`.
- The lock was released when the fetch returned, but the gc kept running.
- The clone from the mirror held the lock, but gc ignores it. Its `repack -d` deleted old packs between the clone's directory read and its copy, which is the error above.

## Why a patch release

One fix in `internal/repo`. Between `v0.7.2` (`575fa86`) and this release no file under `api/`, `packaging/`, `cmd/` or `internal/daemon` changed except the version, so there is no protocol, configuration, journal schema or job image change.

## Compatibility

- **Minimum app:** unchanged from v0.6.0, commit `19aad8255`.
- **Job image:** no change to `packaging/job-image`.
- **Existing mirrors:** the gc options are passed per git command. They are not written into the mirror config, which the credential config check would refuse.
- **Git versions:**
  - `gc.auto` exists in every supported git.
  - `maintenance.auto` needs git 2.29 (the existing preview minimum). Older git ignores it, and `gc.auto=0` still stops its fetch-time gc.
  - A plain `git gc` never detaches.
- **Going back to v0.7.2:** works, with the race back.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.7.3`.

- `0e665eb`:
  - Every runner git command, local and credentialed, passes `-c gc.auto=0 -c maintenance.auto=false`.
  - After a fetch into a mirror, still under the exclusive lock, the runner reads `git count-objects -v`. Past 50 packs or 6700 loose objects it runs a plain `git gc --quiet` in the foreground, in its own process group, so cancelling the job kills it. A failed gc is ignored.
  - A failed clone from the mirror (workspace, planning, pinned preview, trusted repository) removes the target folder and retries once under the same lock. Missing commits and refused access fail earlier and are not retried.
  - `CreateWorktree` and `RemoveWorktree` take the mirror lock. They have no production caller.
- `c185b88`: `HasCommit` reads the mirror without the lock again (a single `rev-parse`).
- This record, the `## v0.7.3` CHANGELOG entry and version `0.7.3`.

## Checks run

On 28 December 2026 on `chore/release-0.7.3`. By the master's instruction no test suite was run.

| Check | Result |
| --- | --- |
| `gofmt -l .` | empty |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `sh scripts/check.sh format vet names` | pass |
| `prepare-release.sh v0.7.3 false preflight` | pass |
| gosec (`check.sh sec`) on `0e665eb` and `c185b88` | pass |
| Manual reproduction in `/tmp` (not committed), see below | old path fails, new path passes |
| Tests, GoReleaser, registry push | not run; left to the master's release run |

The manual reproduction used a shell script, with git 2.43.0 on a 219 MB mirror of the app repository brought to 56 packs. Each round:

1. A fetch under `flock -o` (as the runner's `O_CLOEXEC` lock).
2. A clone under the same lock.

strace slowed gc's `unlink` calls by 40 ms and the clone's `openat` calls by 15 ms, to stand in for a slow disk.

- **Old path:** in 3 of 3 rounds gc was still running after the lock was released. 2 of 3 clones failed with the same `failed to copy file to '.../objects/pack/...': No such file or directory`, and afterwards there was one pack and a clean fsck.
- **New path:** 0 of 5 clones failed, and no gc was left after the lock.
- **gc time without strace:** 1.34 s for the 56-pack mirror, 1.16 s with one pack thread.

## Live results

Not yet run. After the upgrade on `ubuntu-kranj`:

1. `journalctl -u meltora-runner` shows the runner connected with version 0.7.3.
2. Several plannings and builds on the same repository finish without `workspace_preparation_failed`.

## Unverified

- No Go test suite was run on this branch.
- The reproduction replays the git commands in shell; it does not run the runner binary.
- The clone retry was never exercised.
- Prod's git version was not checked.
- How long a foreground gc takes on prod hardware is not measured.
- A gc already detached by v0.7.2 can still be running right after the upgrade.
- On Windows the mirror lock is still a no-op.
