# Release 0.5.5: hosted preview stop and start

> **Superseded by [release-0.5.6.md](release-0.5.6.md). Never tagged or released.** By master decision D-01a (9 December 2026) 0.5.5 was not tagged; its work ships in v0.5.6. This record is kept as the evidence of the 0.5.5 work. For compatibility, install order and known issues, read the 0.5.6 record.

Patch release after v0.5.4. Ticket: RUNNER-15R. Contract and evidence: [runner-15r.md](runner-15r.md). App side: `docs/development/org-assistants-preview-leases.md` (15a and 15b) and the `redeploy_required` slice in the app repository.

## Compatibility

- **Release order.** The app must understand `redeploy_required` before this runner is installed. That code shipped in app commit `53c4e6a79` ("tell people to redeploy when a preview cannot stop or start"), which is already live in production. Install 0.5.5 only on control planes at or after that commit.
- **Control plane:** `stop` and `start` are new hosted lifecycle actions the app already sends to runners that advertise them in `preview_hosting.actions`. A runner older than 0.5.5 does not advertise them and is never sent them. The result shapes are pinned by the app's frozen vectors (`hosted-preview-stop-start-v1-vectors.json`, SHA-256 `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08`). No existing command or event changes.
- **Configuration:** none. Stop and start come with preview hosting; there is no new key.
- **State migration:** the journal's `preview_hosts` table gains `run_state` (`running` by default) and a nullable `restart_plan`. Both are added in place and idempotently at start. A 0.5.4 binary can still open the journal after a downgrade, because the new columns have defaults; a preview stopped on 0.5.5 then stays stopped until expiry or destroy, since 0.5.4 cannot start it.
- **Previews deployed by 0.5.4 or earlier** have no restart plan. Stop and start of them are refused with permanent `redeploy_required` before any container is touched. A redeploy on 0.5.5 stores the plan.

## Release notes

### Stop

- Runs `docker stop` on the app container, then the services in reverse order, then the gateway, bounded by the teardown timeout.
- Keeps every container, both networks, named volumes, the workspace and the journal row. The route stays registered; the edge answers the preview as unavailable and open streams are closed.
- Stop of a stopped preview succeeds without a Docker call. Stop is allowed while the runner is paused.

### Start

- Runs `docker start` on the gateway, then each service followed by its health command (bounded by the services phase), then the app, then probes every app health check through the gateway until all pass or the health phase ends.
- Reports one entry per check, sorted by id, `passed` or `failed`, inside the window from receipt of the command to the result. A check that cannot be probed is `failed`, never omitted.
- Never pulls, installs, builds, migrates, seeds or creates anything. Start of a running preview re-probes. A paused runner refuses start.
- The journal says `running` from the moment a start is admitted, before any container is touched. The previous run state is restored only when the runner proves it issued no `docker start`.

### Refusals and concurrency

- Absent, destroyed, failed or uncertain: `resource_not_found`. Deploying or destroying: retryable `transient_resource_conflict`. Expired (start): `policy_denied`. Binding mismatch: `resource_binding_mismatch`. No restart plan: `redeploy_required`. An action the runner does not advertise: `policy_denied`, before any of these checks.
- A start does not hold the preview host lock while it waits for health. Emergency stop, expiry and a destroy cancel it and remove the preview; a stop or extend during a start gets a retryable conflict.
- `extend` works on a stopped preview and leaves it stopped.

### Security

- Only `docker stop` and `docker start`, addressed by the inspected container ID after the runner and preview labels match. A foreign-labelled container with a matching name is never touched.
- Containers keep their original flags; no new privilege, mount, port, network, env variable, image or credential.
- The restart plan holds service names, health commands and check ids, paths and statuses only.

## Checks run

Implementer run on 9 December 2026; details in [runner-15r.md](runner-15r.md#s3-implementation). The reviewer reruns them.

| Check | Result |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `go test -count=1 ./...` | pass except an unrelated timing test (`internal/browsermask` `TestValueRedactorIsLinearBeyondTheTextBound`) under machine load; passed 3 of 3 reruns alone |
| `sh scripts/check.sh format names vet vuln sec` | exit 0 |
| `~/.local/bin/heavy go test -race -count=1 ./api/... ./internal/validation/ ./internal/previewhost/ ./internal/daemon/` | all ok, no data race |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(StopStart\|Recover\|StopAndStart)' ./internal/previewhost/` | 5 of 5 PASS, `ok` 99.0s |
| Leftovers: `docker ps -a --filter name=our-preview-`, `docker images --filter label=com.ourplatform.test-image=runner-15r` | 0 containers, 0 images |
| Vector pin `api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` | `ee8eebf8…dc08`, equal to app `origin/main` |

V-LIVE (edge 503 after a stop, 200 after a start, on the local stack) is run by the master after 0.5.5 is installed.

## Operator guidance

- Install the app release with `redeploy_required` first (already live), then 0.5.5.
- Redeploy long-lived previews after the upgrade if people should be able to stop and start them.
- See [operations.md](../operations.md#hosted-preview-stop-and-start) for the behaviour and refusals.

## Known issues and follow-ups

- **OQ-05 (0.5.6 candidate).** After a Docker host reboot every preview container is stopped while the journal says `running`. Stop then succeeds and start brings the preview back, but the app is not told. Reconcile `run_state` in recovery.
- **N-RR-01.** In stop, the inspect step runs under the teardown timeout, so an inspect that hits that timeout gives uncertain `controller_timeout` instead of retryable `controller_unavailable`. Harmless: no run-state change follows and a new stop corrects it.
- **N-S2-04.** A stop clamped to the lease (uncertain) leaves the journal `running` while the containers are stopped. Harmless direction; the next stop or start corrects it.
- A stopped preview still counts toward `max_concurrent` (OQ-02, by design).
- The app container's `/tmp` tmpfs is empty after a start (OQ-04, by design).
