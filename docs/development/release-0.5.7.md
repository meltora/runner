# Release 0.5.7: everything since v0.5.2

First release after v0.5.2. By master decision (Argon, from the owner, 16 December 2026) the work prepared as 0.5.3, 0.5.4, 0.5.5 and 0.5.6 was never tagged or released. The whole linear stack ships once as v0.5.7, together with the fixes found by the 0.5.6 live sitting and the prod E2E walk of 16 December 2026.

Tickets and evidence:

| Origin | Ticket and contract | Earlier release record |
| --- | --- | --- |
| 0.5.3 | Setup-token sign-in, parallel jobs and herdr: [runner-setup-token-parallel.md](runner-setup-token-parallel.md); smaller fixes in their own records | none |
| 0.5.4 | RUNNER-16R: [runner-16r.md](runner-16r.md) | [release-0.5.4.md](release-0.5.4.md) (superseded, never tagged) |
| 0.5.5 | RUNNER-15R: [runner-15r.md](runner-15r.md) | [release-0.5.5.md](release-0.5.5.md) (superseded, never tagged) |
| 0.5.6 | RUNNER-0.5.6: [runner-0.5.6.md](runner-0.5.6.md); live sitting [live-sitting-0.5.6.md](live-sitting-0.5.6.md) | [release-0.5.6.md](release-0.5.6.md) (superseded, never tagged) |
| 0.5.7 | Sitting and prod E2E fixes after `bca4cf3` (below) | this record |

## Compatibility

- **Minimum app: commit `357dce568`** ("say the runner had no free preview slot when a preview fails for capacity"). It is live on prod as image `sha-357dce568af5`. It contains `a63496f43`, the minimum of the 0.5.6 preparation, and the app side of the preview blueprint draft changes in this release (`b0a7dba2f`).
- **Install order: app first, then the runner.** Satisfied on 16 December 2026: `357dce568` was live on prod before this release.
- **Control plane.** Everything listed in [release-0.5.6.md](release-0.5.6.md#compatibility) for 0.5.4 to 0.5.6. New in 0.5.7: the source publication command accepts an optional `body` (the pull request description, at most 60000 characters, no control characters except newline and tab). No command or event is removed or renamed, and the capability manifest is unchanged.
- **Configuration.** 0.5.7 adds no key. The keys added since v0.5.2 are those of 0.5.3 and 0.5.4, listed in [release-0.5.6.md](release-0.5.6.md#compatibility).
- **State migration.** 0.5.7 adds no journal schema change. The 0.5.3 lease table move and the 0.5.5 run state columns happen in place at the first start.
- **Job image.** The job image adds pnpm 10.29.3 from the locked agent tools, so its pinned digest changes with this release.
- **Previews deployed by v0.5.2** have no restart plan. Stop and start of them are refused with `redeploy_required`. Redeploy long-lived previews after the upgrade.
- **Going back to v0.5.2 by hand.** Follow [release-0.5.6.md](release-0.5.6.md#compatibility) "Going back to v0.5.2 by hand" unchanged: drain the recovered job leases, clear `supervisor` from `runner.local.yaml`, and remove the job admission keys and the `preview_blueprint_draft` and `assistant_browser` blocks. In addition, v0.5.2 refuses a source publication command that carries `body`, because it refuses unknown fields, so pull request publication fails on v0.5.2 while the app sends a description.
- **Platform.** The assistant browser runs on Linux only and needs an operator-installed Chromium or Google Chrome that the runner user neither owns nor can write.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.5.7`. The 0.5.3 to 0.5.6 work and the live sitting fixes up to `bca4cf3` are listed in [release-0.5.6.md](release-0.5.6.md#changes).

### 0.5.7 (`bca4cf3..a15b539`, after the 0.5.6 preparation)

- Live sitting fixes already in the 0.5.6 CHANGELOG entry: the Chromium sandbox namespaces (`7e07971`), the supervisor log line (`97593d6`), job admission reserving only active previews (`e3ba726`), env templates no longer credential files (`e25ef3b`), Go 1.26.12 (`d6a4c0b`), the workspace preparation cause codes (`02d0852`), Agent Pack file modes (`2772f52`) and the herdr unit group (`26829ed`).
- Rejected repository files no longer fail workspace preparation: symlinks first (`f8dfebe`), then every rejected item, without the approved runtime snapshot gate, and with obvious placeholders in env templates treated as not secret (`9a49c68`).
- The workspace fingerprint and plan baseline are recorded after rejected files are removed (`50323ec`) and again after dependencies are installed (`e489325`, `909e7ff`).
- A multi-repository job gives the agent every repository checkout (`7a1773f`).
- Leases renew at half the window, and a container removal already in progress is waited out (`9ec765c`).
- pnpm dependencies are installed through a registry-only proxy before the agent starts (`4ac40a1`), with the per-job pnpm store allowed as an ownership root (`fd0ce5a`).
- An agent job's `/tmp` is a disk-backed directory in the job home (`a50a1f8`).
- The source publication command carries the pull request description (`cba0800`).
- A hidden rejected repository file is restored from the start commit in the build commit when the agent did not change it (`31b48c9`).
- Preview blueprint drafts: presence-only lockfiles, `docker/Dockerfile`, database and cache compose services as supporting services, and a question for an app without an image (`0acc7c6`, pinned digest recorded in `4f10780`); repositories named by path, only sensitive env keys secret, and a drafted migrate step (`3886c71`).
- Agent-rewritten workspace files stay readable by the runner during the job (`4be2775`).
- The preview app's `/tmp` is mounted with exec (`e83da98`).
- Review feedback and requested change commits name the action and the round (`a15b539`).
- This record, the `## v0.5.7` CHANGELOG entry and version `0.5.7`.

## Vector pins

Every file in [release-0.5.6.md](release-0.5.6.md#vector-pins) keeps its hash except one:

| File in `api/runner/v1/testdata/` | SHA-256 | Pinned by | Since |
| --- | --- | --- | --- |
| `preview_blueprint_draft_v1_vectors.json` | `260b67706f50fb190b13556dfb635d09dea522f7c8f21b7f4dfa6d092b715c17` | hash test (`previewBlueprintDraftPinnedFiles` in `preview_blueprint_draft_test.go`) | changed by the draft work after the 0.5.6 preparation (`4f10780`) |

Hashes taken with `sha256sum api/runner/v1/testdata/*.json` on 16 December 2026 at `a15b539`.

## Checks run

On 16 December 2026 on `release/runner-v0.5.7` (from `a15b539`). By the master's instruction only build and vet were run for this preparation; no tests.

| Check | Result |
| --- | --- |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| Tests, `scripts/check.sh`, GoReleaser | not run for this preparation; left to the master's release run |

## Live results

- The 0.5.6 live sitting results are in [release-0.5.6.md](release-0.5.6.md#live-results).
- The owner's host runs a local production build of `a15b539` (installed in the `0.5.6` slot, `DefaultControlPlaneURL` empty as before) since 16 December 2026. On the prod E2E walk it deployed the two-repository preview of ME2E-20 with blueprint v3 (healthy at 13:49 UTC), and it reported a full preview slot as `capacity_exhausted`, which the app at `357dce568` shows as "No free preview slot on the runner". The migrate step was drafted and shown in the blueprint editor; the approved blueprint had no migration commands, so no migration ran on a preview.

## Operator guidance

- Install the app at or after `357dce568` first (done on prod), then 0.5.7.
- Redeploy long-lived previews that were deployed by v0.5.2.
- After a host reboot, a hosted preview stays stopped until someone presses Start in the app. See [operations.md](../operations.md#after-a-reboot-or-a-docker-restart).
- Leave `preview_blueprint_draft` and `assistant_browser` off unless you use them.

## Known issues and follow-ups

- Every open item of [release-0.5.6.md](release-0.5.6.md#known-issues-and-follow-ups) still applies, including PREVIEW-UNCERTAIN-SILENT-TEARDOWN.
- The 0.5.6 live sitting was paused on 15 December 2026 before its build, preview and L7 blocks; they were not rerun on 0.5.7. The prod E2E walk covered a build to review and hosted previews, not the full sitting script.
- Runner preview capacity is one slot by default, so a live preview on one work item blocks a new deploy on another until it expires or is destroyed.
