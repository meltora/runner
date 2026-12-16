# Release 0.5.8: assistant browser screenshot and snapshot fixes

Patch release after v0.5.7 (`f83d761`). It carries the assistant browser fixes found by the prod E2E walk of 16 December 2026 on ME2E-20.

Tickets and evidence:

| Origin | Ticket and contract | Earlier release record |
| --- | --- | --- |
| 0.5.8 | Prod E2E findings on the assistant browser, reported by the master (Argon) on 16 December 2026 | [release-0.5.7.md](release-0.5.7.md) |

## Compatibility

- **Minimum app: unchanged, commit `357dce568`**, as in [release-0.5.7.md](release-0.5.7.md#compatibility). It is live on prod.
- **Install order.** Any app at or after `357dce568` works; no app change is needed for this release.
- **Control plane.** No command, event or capability changes. The browser action results keep their shape; only the screenshot scale and the snapshot text differ.
- **Configuration.** 0.5.8 adds no key.
- **State migration.** 0.5.8 adds no journal schema change.
- **Job image.** Unchanged.
- **Going back to v0.5.7.** Install v0.5.7 again; nothing to undo.
- **Platform.** As in v0.5.7: the assistant browser runs on Linux only and needs an operator-installed Chromium or Google Chrome that the runner user neither owns nor can write.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.5.8`.

### 0.5.8 (`f83d761..7b413c3`)

- Full-page screenshots skip scales whose image would exceed three viewports of pixels, keeping the smallest scale, so a long page no longer spends the whole 30 second step on oversized captures and the next capture no longer queues behind a cancelled one (`7b413c3`).
- Page snapshots skip `InlineTextBox` nodes, unnamed `LineBreak` nodes and `StaticText` lines that repeat their parent's name, which roughly halves a text-heavy snapshot so it fits the app's tool result limit further (`7b413c3`).
- This record, the `## v0.5.8` CHANGELOG entry and version `0.5.8`.

## Vector pins

Every file in [release-0.5.7.md](release-0.5.7.md#vector-pins) keeps its hash. `preview_blueprint_draft_v1_vectors.json` is still `260b67706f50fb190b13556dfb635d09dea522f7c8f21b7f4dfa6d092b715c17`, taken with `sha256sum` on 16 December 2026 at `7b413c3`.

## Checks run

On 16 December 2026 on `fix/e2e-fix-b-runner` (from `7b413c3`). By the master's instruction only build and vet were run for this preparation; no tests.

| Check | Result |
| --- | --- |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| Tests, `scripts/check.sh`, GoReleaser | not run for this preparation; left to the master's release run |

## Live results

Not yet run. After the upgrade, an assistant browser full-page screenshot and a snapshot of the ME2E-20 preview home page are checked on prod: the screenshot must return within the step time and the snapshot must reach the footer.

## Operator guidance

- Upgrade the runner from v0.5.7; no app change and no configuration change.

## Known issues and follow-ups

- Every open item of [release-0.5.7.md](release-0.5.7.md#known-issues-and-follow-ups) still applies.
