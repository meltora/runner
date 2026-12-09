# RUNNER-15R: hosted preview stop and start

## Control

| Field | Value |
| --- | --- |
| ID | RUNNER-15R `runner-15r` |
| Kind | feature (runner half of app feature 15; three slices S1 to S3) |
| Status | S1 done (REQ-01 to REQ-06 verified by fresh review, 9 December 2026); S2 and S3 not started. |
| Risk | critical. Stop and start change the run state of untrusted customer containers on the customer's host, start reports readiness the app turns into a user-visible "running" state, and a start that holds the preview host lock could delay an emergency stop. |
| Complexity | standard. One new pair of lifecycle actions on an existing, verified lifecycle path (`preview_hosted_lifecycle_command.go`, 235 lines; `previewhost/docker.go`, 622 lines), two new engine calls, one new journal column pair, and real Docker tests. |
| Parent scope | App `docs/development/org-assistants-preview-leases.md` (REQ-12 protocol, D-02 to D-05, D-11, master decisions of 2 December 2026, the 15-R scope line and the V-LIVE row). 15a and 15b app sides `done` (verified 2 December 2026). Runner `docs/development/runner-16r.md` section "14-R and 15-R" (measured estimate: 1 to 2 slices, standard, critical). |
| Product sources | App `PRODUCT.md` through the app record above: customer-owned execution, previews private by default, isolation baseline (no new privileges, forced cleanup), expiry always wins, DAT-02 (runner-reported data is untrusted and bound by digests). App ADRs `docs/adr/0027-independent-preview-observation.md` and `docs/adr/0050-runner-hosted-preview-controller.md`. |
| Planner | Opus 5.5 (`claude-opus-5-5`), `develop-planner` subagent, 9 December 2026 |
| Implementer | Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, S1 on 9 December 2026 (see "S1 implementation") |
| Reviewer | Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent, S1 verdict `done` on 9 December 2026 (see "S1 review") |
| Repair attempt | 0 |
| Updated | 9 December 2026 |
| Baseline | Runner worktree `app-runner.worktrees/runner-15r`, branch `feat/runner-15r`, created from `feat/runner-16r` at `b93426d` (0.5.4 code; `packaging/release-version` and `internal/daemon.Version` are `0.5.4`, not tagged yet). App repository read only at `63e0d0baa` (`app/.worktrees/gitlab-integration`). |
| Release | 0.5.5, its own release after 0.5.4 (coordinator instruction, 9 December 2026; D-01) |

## Outcome and current gap

User outcome: a person looking at a hosted preview in the app can stop it to free the host's CPU and memory without losing its database, files or address, and start it again later. After a start the app shows "running" only when every health check the blueprint requires has just passed on the runner; otherwise it shows "unhealthy" with the failed check. The preview's expiry is never moved by stop or start, and an expired preview is destroyed whether it is running or stopped.

The app side is complete and waits for a runner that advertises `stop` and `start` in `preview_hosting.actions`. Until then the app's eligibility check (`load-hosting-runner-eligibility.ts`) returns `runner_action_unsupported` and never sends either action.

What exists in the runner at `b93426d` (verified in code):

| Need | Exists today | Gap |
| --- | --- | --- |
| Lifecycle action constants and wire shape | `api/runner/v1/preview_lifecycle.go`: `PreviewLifecycleDestroy`, `PreviewLifecycleExtend`; resource kinds `active`, `destroyed`; `PreviewLifecycleResourceState` has no checks; `preview_lifecycle_hosted.go` drops external fields for hosted operations | No `stop`, `start`, `stopped`, `started` or `checks`. |
| Operation and result validation | `internal/validation/preview_lifecycle.go` (`previewLifecycleBinding` refuses other actions with "preview lifecycle action is invalid"; `previewLifecycleSuccess` handles extend and destroy only); `internal/validation/preview_deploy.go` (`PreviewHostedLifecycleOperation`, `PreviewHostedLifecycleResultEvent`) | Stop and start are refused as invalid. |
| Receipt digest | `v1.PreviewHostedLifecycleReceiptDigest(operation, state)` over operation digest, binding digest, `resource_kind`, `disposition`, optional `expires_at` | Must cover `stopped` and `started` (and the checks of a start). |
| Hosted lifecycle dispatch, idempotency, journalling | `internal/daemon/preview_lifecycle_command.go` (dispatch on `Hosted()`), `preview_hosted_lifecycle_command.go` (`hostedPreviewLifecyclePrecheck`, `hostedPreviewLifecycleHostUpdate`, observed time clamped to the lease with `controller_timeout`, `invalid_controller_response`), results journalled by idempotency key and replayed with a digest check (`command_conflict`), `previewLifecycleKeyStart` de-duplication | Precheck and host update know only extend and destroy; `previewHostMu` is held for the whole apply, which is safe for a quick extend or destroy but not for a start that waits up to minutes for health. |
| Pause rule | `internal/daemon/daemon.go` around line 1496 and the lifecycle handler: paused runner refuses lifecycle commands with `runner_paused` except a hosted destroy | Stop must be allowed while paused (it only reduces activity); start must stay refused. |
| Controller | `internal/previewhost/controller.go` (`Controller`: Capability, Deploy, ApplyLifecycle, Recover; `LifecycleRequest{Operation, Host}`); `docker.go` `ApplyLifecycle` handles extend and destroy, default permanent `policy_denied` | No stop or start. `extend` requires the app container to be running and otherwise returns permanent `resource_not_found` (docker.go line 502 to 508), so a stopped preview could not be extended. |
| Engine | `internal/previewhost/engine.go` (`Engine`: ... `RunDetached`, `RunOnce`, `Exec`, `Running`, `HostPort`, `List`, `Remove` ...), `docker_cli.go` | No `Stop` or `Start` of an existing container. |
| Containers survive a stop | Detached containers are created with `docker run -d`, no `--rm`, no restart policy; env from an env file at creation (generated secrets kept by `docker start`); `--cap-drop ALL`, `--security-opt no-new-privileges`, pids limit; app container `--read-only` with a tmpfs `/tmp`; workspace bind mount under `StateDir/previews/<hash>`; named volumes and the `<prefix>` and `<prefix>-edge` networks are labelled and removed only by teardown (`ps -aq` lists stopped containers, `rm -f -v`) | Fit for stop and start as is. Note: the gateway publishes `127.0.0.1::8080`, so the host port may change after a start; `IngressAddress` already reads it fresh through `docker port` on each resolve. |
| Health checks and service readiness at start time | Deploy uses the blueprint content (`validation.PreviewDeployBlueprintContent`) for `waitForService` exec health and the app `health_checks` (id, path, expected_status; 1 to 16, ids `^[a-z][a-z0-9-]{0,63}$`), probed through the gateway host port, sorted by id | `journal.PreviewHost` does not store the blueprint content, and a lifecycle operation carries only the blueprint reference (id, version, digest). At start time the runner has no check definitions. A persisted restart plan is required. |
| Run state in the journal | `internal/journal/preview_host.go`: states `deploying`, `deployed`, `destroying`, `destroyed`, `failed`, `uncertain`; table `preview_hosts` from `ensurePreviewHostingSchema` | No running versus stopped distinction. |
| Route registration (edge) | `internal/daemon/preview_tunnel.go`: the resolver routes only when `host.State == deployed` and the preview is unexpired (line 38); `resetPreviewTunnel` closes streams | A stopped preview would still resolve and the gateway port would refuse; it must instead answer as unavailable (edge 503) while the route stays registered. |
| Capability | `internal/daemon/preview_hosting_capability.go` (`previewHostingActions` allow list: deploy, extend, destroy, observe; unique actions), `docker.go` `Capability()` | Does not advertise `stop` or `start`. |
| Expiry, emergency stop, reaper, recovery | `internal/daemon/preview_hosting_runtime.go` (expiry loop, `emergencyStopPreviewHosts` under `previewHostMu`, reaper, orphan sweep, `previewHostInFlightLocked` for deploy cancels) | Destroy of a stopped preview works today because teardown removes stopped containers; needs a test. A start in flight must be cancellable by emergency stop and expiry. |
| App vectors | `api/runner/v1/testdata/preview_deploy_v1_vectors.json` (SHA-256 `b0cfb1fe…a50`, identical to the app's `preview-deploy-v1-runner-vectors.json`) | The app's `hosted-preview-stop-start-v1-vectors.json` (SHA-256 `b7452761cb7df60f9c89fe8ce3153b5f2979919484469a650f878f0889ae3589`) is not in the runner. |
| Real Docker tests | `internal/previewhost/docker_real_test.go` and siblings, gated by `RUN_PREVIEW_HOST_DOCKER=1` | No stop or start coverage. |

## Scope

In scope: the `stop` and `start` hosted lifecycle actions end to end in the runner (protocol types, validation, receipt digest, daemon handling, controller, engine, journal run state and restart plan, tunnel behaviour, capability advertisement), extend on a stopped preview, expiry and emergency stop of stopped previews, docs, CHANGELOG and the 0.5.5 version bump.

Out of scope:

- Any app change (the app is read only; 15a and 15b are done).
- Stop or start of job previews (non-hosted `preview_lifecycle`): job previews keep their existing actions.
- Automatic restart after a Docker host reboot (pre-existing limitation; OQ-05).
- Freeing runner capacity for stopped previews (D-11 keeps counting them; OQ-02).
- Snapshotting the app container's `/tmp` tmpfs (OQ-04).
- V-LIVE (the app's live check on the local stack) is run by the master after 0.5.5 is installed; the runner record only provides the runner side.

## Decisions

- **D-01 Release.** 0.5.5, its own release after 0.5.4. S3 bumps `packaging/release-version`, `internal/daemon.Version` and adds a `## v0.5.5` CHANGELOG section. No tag is created by any slice.
- **D-02 Frozen app inputs.** The app vectors `hosted-preview-stop-start-v1-vectors.json` are copied byte for byte to `api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` and pinned by SHA-256 `b7452761cb7df60f9c89fe8ce3153b5f2979919484469a650f878f0889ae3589` in a test. The runner must reproduce `stop-request` and `start-request` operation and command digests (stop `120b5637…`, `b89072f1…`; start `768231ee…`, `8919b17a…`; binding `fa602278…`; commit set `e830a1a3…`) and accept all three result events with its own validator. A mismatch is fixed by asking the app owner, never by editing the copy.
- **D-03 Wire shape.** New constants `PreviewLifecycleStop = "stop"`, `PreviewLifecycleStart = "start"`, resource kinds `PreviewLifecycleResourceStopped = "stopped"`, `PreviewLifecycleResourceStarted = "started"`, and `Checks []PreviewLifecycleStartCheck` (`check_id`, `status` `passed|failed`, `observed_at`) on `PreviewLifecycleResourceState`, omitted when empty. Stop and start operations carry no `desired_expires_at`; a request that carries one is invalid. A succeeded stop has `resource_state {kind:"stopped"}` with no other field. A succeeded start has `{kind:"started", checks:[1..32]}` with no blueprint, commit set or expiry. A failed check is still outcome `succeeded` with that check's status `failed` (app vector `start-result-failed-check`).
- **D-04 Start checks.** The runner reports one entry per health check in the persisted restart plan, sorted by `check_id`, ids unique, 1 to 32 entries (the blueprint caps checks at 16, so 32 is never reached). Every entry has `observed_at` after the time the runner received the command and no later than the result `observed_at`; the result `observed_at` is no later than `lease_expires_at`. A check that could not be probed (transport error, timeout, no host port) is reported as `failed` with the time the runner gave up on it; it is never omitted, so the app sees `failed`, not `missing`. The app's start readiness (every required id present and `passed` inside the window from operation `issuedAt` to result `observed_at`) then decides running versus unhealthy.
- **D-05 Receipt digest.** `PreviewHostedLifecycleReceiptDigest` gains the two new kinds: `disposition` stays the empty string, `expires_at` is absent, and for `started` the canonical object also carries `checks` (the reported array, in order). Stop's receipt is the existing formula with `resource_kind:"stopped"`. The app treats the receipt as opaque (its vectors use a placeholder), so this binds the runner's own journal replay.
- **D-06 Restart plan.** At deploy time the runner persists a restart plan on the preview host row (new nullable JSON column `restart_plan`, schema version 1): ordered service container names with their health command, interval and retries as used by `waitForService`; and the app health checks (id, path, expected status). It holds no env values and no secrets. The plan is validated on read; an unreadable or absent plan makes stop and start refuse with the permanent failure code `redeploy_required` (master decision, 9 December 2026; the app shows it as "redeploy") before touching any container, so a preview deployed by 0.5.4 or earlier can never be stranded in a stopped state (OQ-01). `redeploy_required` is S2 work: the code does not exist in the runner or the frozen S1 vectors yet (D-18).
- **D-07 Run state.** New journal column `run_state` on `preview_hosts`, values `running` (default for every existing and newly deployed row) and `stopped`. It is meaningful only while `State == deployed`. A stop sets `stopped` before the result is published; a start sets `running` when all containers are started, before probing, whatever the check outcome.
- **D-08 Stop order and effect.** Stop runs `docker stop` (graceful, bounded by the teardown timeout) on the app container, then service containers in reverse plan order, then the gateway. Containers, networks, named volumes, the workspace directory and the journal row stay. The tunnel route for the preview stays registered but the resolver answers it as unavailable while `run_state == stopped`, and `resetPreviewTunnel` closes open streams at stop. Stop of an already stopped preview succeeds with `stopped` and touches nothing. Stop is allowed while the runner is paused and during a workflow emergency stop (it only reduces activity; the app also allows it then).
- **D-09 Start order and effect.** Start runs `docker start` on the gateway, then each service in plan order followed by its exec health wait (bounded by the services phase timeout), then the app container, then probes every check through the gateway host port (bounded by the health phase timeout, at the configured health interval, until every check passed or the window ends). Start of a running preview re-runs the probes and reports fresh checks (idempotent desired-state command; the app allows start from `uncertain`). Start never pulls, installs, builds, migrates or seeds, and never creates or recreates a container, network or volume.
- **D-10 Start refusals (runner side).** Paused runner: `runner_paused` (unchanged rule). Host absent, `destroyed` or `failed`: permanent `resource_not_found`. Host `destroying` or `deploying`: retryable `transient_resource_conflict`. Host `uncertain`: permanent `resource_not_found` (only destroy applies, unchanged rule). Host expired (`ExpiresAt` not after now): permanent `policy_denied`, and the expiry loop destroys it. Binding mismatch: permanent `resource_binding_mismatch`. Container missing for a host that is `deployed`: permanent `resource_not_found` and the host is marked `uncertain` so expiry or the app's destroy cleans it.
- **D-11 Concurrency.** Only one hosted lifecycle action runs per preview at a time. Stop holds `previewHostMu` for its whole apply (bounded by the teardown timeout, like destroy). Start takes `previewHostMu` only to check and mark the preview in flight (a cancel function registered with the same mechanism deploy uses through `previewHostInFlightLocked`) and to write the final journal update; it does not hold it during the services and health windows. Emergency stop and the expiry loop cancel an in-flight start and then destroy; the cancelled start publishes no `succeeded` result (its outcome is the existing uncertain `controller_timeout` or the cancel path's outcome, and the destroy result supersedes it on the app). A stop, extend or destroy that arrives while a start is in flight for the same preview gets retryable `transient_resource_conflict`, except destroy, which cancels the start and proceeds.
- **D-12 Extend on a stopped preview.** `extend` checks that the preview's containers exist (any state), not that the app container is running. Expiry is the only lifecycle clock (app rule); stop and start never change `ExpiresAt`.
- **D-13 Capability.** `stop` and `start` are added to the `previewHostingActions` allow list in S1 but advertised by `Docker.Capability()` only in S3, after the real Docker tests pass. Until S3, a runner that receives either action refuses it with permanent `policy_denied` from the controller default (the app never sends it, D-14).
- **D-14 App never sends unadvertised actions.** This is app behaviour (eligibility returns `runner_action_unsupported`); the runner adds the defensive refusal in D-13 and a test that a runner without the advertisement refuses both actions without touching containers.
- **D-15 Signed readiness.** Results travel in the mTLS-authenticated envelope from the runner certificate and repeat the command authority, operation, command and resource binding digests unchanged; check observations are inside that event. The capability manifest stays signed. No new channel, key or credential is introduced.
- **D-16 No new privileges.** Stop and start use only `docker stop` and `docker start` on containers labelled for this runner and preview, through the existing engine and Docker CLI. No new capability, mount, port, network, environment variable or image is added; containers keep the flags they were created with.
- **D-17 Open questions approved.** The product owner (master) approved OQ-01 to OQ-06 as recommended on 9 December 2026. OQ-05 (reconcile `run_state` after a Docker host reboot) stays out of scope and is the first follow-up candidate for 0.5.6.
- **D-18 `redeploy_required`.** The master chose a new permanent failure code `redeploy_required` for stop or start on a preview without a restart plan (D-06, REQ-11, OQ-01). D-13 and REQ-18 (action not advertised) stay `policy_denied`. The app will append two frozen vectors (`stop-result-redeploy-required`, `start-result-redeploy-required`) to the stop and start vectors file in a separate app slice, which changes its SHA-256. S1 keeps pinning today's file (`b7452761…3589`) and does not add the code; S2 re-copies the file byte for byte, updates the pin in D-02, REQ-01 and the frozen inputs table, and accepts the new code in result validation.

## Acceptance contract

IDs are stable. Status values: `todo`, `review_ready`, `done` (set only by a verified review). All start in `todo`.

### S1: protocol, validation, vectors, restart plan

| ID | Requirement and observable scenario | Status |
| --- | --- | --- |
| REQ-01 | The pinned copy of the app vectors exists at `api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` and a test fails if its SHA-256 is not `b7452761…89`. Given `stop-request` and `start-request` inputs, the runner's digest functions reproduce the expected operation, command, resource binding and commit set digests exactly. | done |
| REQ-02 | `stop` and `start` hosted operations validate: each built from the vector input passes `validation.PreviewHostedLifecycleOperation`; the same operation with `desired_expires_at` set, an unknown action, or a job (non-hosted) envelope with `stop` or `start` is refused with the existing invalid-operation outcome. | done |
| REQ-03 | Result validation: `stop-result-succeeded`, `start-result-passed` and `start-result-failed-check` pass `validation.PreviewHostedLifecycleResultEvent`. Refused: stop with checks; stop with kind `started`; start with kind `stopped` or `active`; start with 0 or 33 checks; duplicate `check_id`; a check id not matching `^[a-z][a-z0-9-]{0,63}$`; status other than `passed` or `failed`; a check `observed_at` after the result `observed_at`; result `observed_at` after `lease_expires_at`; started state carrying blueprint, commit set or `expires_at`. | done |
| REQ-04 | The receipt digest for `stopped` and `started` follows D-05; a test fixes both digests for the vector operations, and two starts with different check statuses produce different digests. | done |
| REQ-05 | A deploy that reaches `deployed` persists a restart plan (D-06) with the services in deploy order and every app health check; a test proves the stored JSON contains no env key value, generated secret or secret reference text from the blueprint. Existing rows and rows from older schema read with `restart_plan` null and `run_state` `running`; the schema migration is idempotent on an existing journal. | done |
| REQ-06 | The `previewHostingActions` allow list accepts `stop` and `start` and still refuses duplicates and unknown actions; `Docker.Capability()` does not yet advertise them (D-13), proven by a test. | done |

### S2: stop, start, extend on stopped, concurrency, tunnel

| ID | Requirement and observable scenario | Status |
| --- | --- | --- |
| REQ-07 | Stop of a running deployed preview: the app, services and gateway containers are stopped in D-08 order; containers, both networks, named volumes, the workspace directory and the journal row remain; `run_state` becomes `stopped`; result outcome `succeeded` with `resource_state {kind:"stopped"}`, the binding digest and the receipt digest. Real Docker: after stop, `docker ps -a` still lists every container with status exited, `docker volume ls` and `docker network ls` still list the preview's objects. | todo |
| REQ-08 | While stopped the tunnel resolver keeps the route but refuses to connect it (the edge sees the preview as unavailable, which the app shows as 503); streams open at the time of stop are closed. After a successful start with all checks passed, the same preview key routes again (edge 200) even if the gateway's host port changed. | todo |
| REQ-09 | Start of a stopped preview: gateway, services (each with its exec health wait) and app container are started in D-09 order, the same container IDs as before the stop (no container is created), then every check is probed; the result is `succeeded` with `{kind:"started", checks}` sorted by id, one entry per plan check, each `observed_at` inside the D-04 window. Real Docker: a database service keeps a row written before the stop, and the app's generated secret env value is unchanged (compared by digest in the test, never printed). | todo |
| REQ-10 | Failed check: when a check returns a status other than its expected status for the whole health window, or the probe has a transport error, the start result is still `succeeded` with that check `failed` and the others as observed; `run_state` is `running`; nothing is torn down. A start where the app container exits immediately reports every check `failed`. | todo |
| REQ-11 | Start refusals per D-10, each with no container touched: paused runner `runner_paused`; absent, destroyed or failed host `resource_not_found`; uncertain host `resource_not_found`; destroying or deploying host retryable `transient_resource_conflict`; expired host `policy_denied`; binding mismatch `resource_binding_mismatch`; host without a restart plan permanent `redeploy_required`. Stop refusals: absent, destroyed, failed or uncertain host `resource_not_found`; destroying or deploying retryable; binding mismatch; no restart plan permanent `redeploy_required`. Stop is not refused while paused. | todo |
| REQ-12 | Idempotency: the same command delivered twice returns the journalled result byte for byte without touching Docker; the same idempotency key with a different operation digest gets `command_conflict`; stop of a stopped preview succeeds without a Docker call; start of a running preview re-probes and succeeds with fresh checks. Retryable outcomes are not journalled. | todo |
| REQ-13 | Concurrency per D-11: while a start is in its health window (a fake engine blocks the probe), (a) an emergency stop completes within its normal bound, cancels the start and destroys the preview; (b) the expiry loop does the same for an expired preview; (c) a hosted destroy cancels the start and destroys; (d) a stop or extend for the same preview gets retryable `transient_resource_conflict`; (e) a lifecycle action on a different preview proceeds. The cancelled start publishes no `succeeded` result. Run with `-race` through `heavy`. | todo |
| REQ-14 | Extend of a stopped preview succeeds with the existing `active` resource state and new expiry, and leaves `run_state` `stopped`; extend of a preview whose containers are gone still returns `resource_not_found`. Expiry and the app's destroy of a stopped preview remove every container, network, volume and the workspace (real Docker). | todo |
| REQ-15 | Failure and recovery: Docker CLI unavailable during stop or start gives retryable `controller_unavailable` and leaves `run_state` unchanged; a stop that stops some containers and then fails returns retryable and a retried stop finishes; a container missing on start marks the host `uncertain` and returns `resource_not_found`; a runner restart in the middle of a start (journal says `running`, containers partly started) is recovered by the existing `Recover` path without losing the row, and the next start or destroy works. A controller answer later than the lease is clamped as today (uncertain `controller_timeout`). | todo |
| REQ-16 | Security: stop and start invoke only `docker stop` and `docker start` on container names derived from `ResourcePrefix(runnerID, previewID)` and verified to carry this runner's and preview's labels; a container with a matching name but foreign labels is not touched (`resource_not_found`). After start, `docker inspect` shows the same `CapDrop`, `SecurityOpt`, `ReadonlyRootfs`, pids limit, mounts and networks as before the stop. No log line, journal row or result contains env values or the restart plan's paths beyond check ids. | todo |

### S3: advertise, docs, release

| ID | Requirement and observable scenario | Status |
| --- | --- | --- |
| REQ-17 | `Docker.Capability()` advertises `deploy, extend, destroy, observe, stop, start` (unique) in the signed manifest; a test decodes the manifest and finds both. A runner configured without preview hosting advertises none of them. | todo |
| REQ-18 | Without the advertisement (a controller stub that omits them) a received `stop` or `start` is refused with permanent `policy_denied` and no Docker call (D-14). | todo |
| REQ-19 | `docs/` (preview hosting operator docs and the runner protocol notes) describe stop, start, run state, refusals and the restart-plan limitation for previews deployed by older runners; CHANGELOG has `## v0.5.5`; `packaging/release-version` and `internal/daemon.Version` are `0.5.5`; a release record `docs/development/release-0.5.5.md` lists the checks run. | todo |

Accessibility: no runner UI is added; the app's UI for stop and start is covered by the app record. Not applicable here.

## Frozen app inputs

| Input | Path in app (read only) | Pin |
| --- | --- | --- |
| Stop and start vectors | `src/server/previews/hosting/test-support/hosted-preview-stop-start-v1-vectors.json` (generator `hosted-preview-stop-start-v1-vectors.ts`, `pnpm previews:hosting-vectors`) | SHA-256 `b7452761cb7df60f9c89fe8ce3153b5f2979919484469a650f878f0889ae3589` |
| Capability actions | `src/server/runner-protocol/v1/capabilities/preview-hosting-capability.schema.ts` (`PREVIEW_HOSTING_ACTIONS`, unique) | read at `63e0d0baa` |
| Operation and result schemas | `src/server/runner-protocol/v1/preview-lifecycle/hosted-preview-lifecycle-operation.schema.ts`, `events/hosted-preview-run-resource-state.schema.ts`, `events/hosted-preview-lifecycle-result-event.schema.ts` (`EXPECTED_RUN_RESOURCE_KIND`, `refineResultWithinLease`) | read at `63e0d0baa` |
| Readiness rule | `src/server/previews/hosting/policies/hosted-preview-start-checks.ts` | read at `63e0d0baa` |
| Eligibility and blocked reasons | `repositories/load-hosting-runner-eligibility.ts`, `policies/hosted-preview-lifecycle-blocked-reason.ts` | read at `63e0d0baa` |

## Slices

| Slice | Content | Size |
| --- | --- | --- |
| S1 | REQ-01 to REQ-06: protocol constants and types, validation, receipt digest, pinned vectors, allow list, journal columns, restart plan persisted at deploy | small to medium |
| S2 | REQ-07 to REQ-16: engine `Stop` and `Start`, controller stop, start and extend on stopped, daemon handling with in-flight cancel, pause rule, tunnel refusal, real Docker tests | medium (critical) |
| S3 | REQ-17 to REQ-19: advertise, docs, CHANGELOG, version 0.5.5, release record | small |

### S1 scope for the implementer

Files (expected; keep one concept per file):

1. `api/runner/v1/preview_lifecycle.go`: add `PreviewLifecycleStop`, `PreviewLifecycleStart`, `PreviewLifecycleResourceStopped`, `PreviewLifecycleResourceStarted`; add `Checks` to `PreviewLifecycleResourceState` (`json:"checks,omitempty"`).
2. New `api/runner/v1/preview_lifecycle_start_check.go`: `PreviewLifecycleStartCheck{CheckID, Status, ObservedAt}` and the status constants `passed`, `failed`.
3. `api/runner/v1/preview_lifecycle_hosted.go` and the receipt digest function: D-05.
4. New `api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` (byte copy, use `cp` from the app path) and `api/runner/v1/hosted_preview_stop_start_vectors_test.go` (pin and digest checks; REQ-01, REQ-04).
5. `internal/validation/preview_lifecycle.go` and `preview_deploy.go`: accept stop and start for hosted operations only; result rules in REQ-03 (tests first, table driven, include every refusal).
6. `internal/daemon/preview_hosting_capability.go`: allow list (REQ-06); `docker.go` `Capability()` unchanged.
7. `internal/journal/preview_host.go`: `RunState` and `RestartPlan` fields, columns added by `ensurePreviewHostingSchema` with an idempotent `ALTER TABLE ... ADD COLUMN` guarded by a column check, read and write paths, `PreviewHostUpdate` support.
8. New `internal/previewhost/restart_plan.go`: the plan type (schema version 1), built from validated blueprint content, with `Validate`; used by `preview_deploy_command.go` when the host becomes `deployed` (REQ-05).

Not in S1: any Docker call, controller or daemon dispatch change, capability advertisement.

Checks for S1: `sh scripts/check.sh` with its test step replaced by `~/.local/bin/heavy go test ./...`, plus `~/.local/bin/heavy go test -race ./api/... ./internal/validation/... ./internal/journal/...`; `go vet`; Fallow is not used in this Go repository (the runner's gate is `scripts/check.sh`).

## Verification plan

| Check | How | Gate |
| --- | --- | --- |
| Unit and contract tests | `go test` per package, table driven, fake engine (`internal/previewhost/fake_engine_test.go`) extended with stop and start and a blocking probe hook | every slice |
| Race | `~/.local/bin/heavy go test -race ./internal/daemon/... ./internal/previewhost/... ./internal/journal/...` | S2 and S3; only through `heavy` |
| Real Docker | new `internal/previewhost/docker_real_stop_start_test.go`, skipped unless `RUN_PREVIEW_HOST_DOCKER=1` (same gate as `docker_real_test.go` line 134); run as `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -run StopStart ./internal/previewhost/`; uses local images only, no network calls to real services | S2 (REQ-07, REQ-09, REQ-10, REQ-14, REQ-16); only through `heavy` |
| Static | `sh scripts/check.sh` (format, names, vet, govulncheck, gosec) with the test step through `heavy` | every slice |
| App interop | pinned vectors (REQ-01 to REQ-04); V-LIVE on the local stack is run by the master after 0.5.5 is installed (edge 503 after stop, 200 after start) | S1; V-LIVE outside this record |

Never run against the dev database, dev Redis, `:3120` or `app.shortstack.dev` from these tests.

## Risk register

| Risk | Mitigation |
| --- | --- |
| A start holding `previewHostMu` delays an emergency stop | D-11; REQ-13 (a) with a blocked probe and a time bound |
| A preview deployed by an older runner cannot be started after a stop | D-06: stop refuses without a restart plan; REQ-11 |
| False "running" after start | D-04 window and failed-on-transport-error; the app's readiness rule; REQ-09, REQ-10 |
| Stopped preview leaks resources at expiry | REQ-14 real Docker teardown of a stopped preview |
| Acting on a foreign container with a colliding name | label check in REQ-16 |
| Gateway host port changes after start | `IngressAddress` already resolves per connection; REQ-08 real Docker |
| Journal schema change breaks an installed runner | nullable columns with defaults, idempotent migration; REQ-05 |
| Results drift from the app schema | pinned vectors and validator tests; REQ-01 to REQ-03 |

## Open questions

- **OQ-01** Previews deployed by 0.5.4 or earlier have no restart plan. Recommendation: refuse stop and start for them (D-06); the app shows the action as failed and the person can redeploy. Do not try to rebuild a plan from container inspection. **Resolved 9 December 2026 (master):** approved; the refusal uses the new permanent failure code `redeploy_required`, not `policy_denied` (D-17, D-18).
- **OQ-02** Should a stopped preview stop counting toward the runner's `max_concurrent` capacity? Recommendation: keep counting (app D-11), because a start must never fail for lack of capacity and the volumes still use disk.
- **OQ-03** Should start wait for each service's exec health before starting the app? Recommendation: yes (D-09), as deploy does, bounded by the services phase timeout; a service that never becomes healthy makes the checks fail rather than the start being refused.
- **OQ-04** The app container's `/tmp` is a tmpfs and is empty after a start. Recommendation: accept and document it; persistent data belongs in a service volume, and the blueprint has no writable app path today.
- **OQ-05** After a Docker host reboot every preview container is stopped while the journal says `running`. Recommendation: out of scope; record as a follow-up to reconcile `run_state` in `Recover` (mark such hosts `stopped` so the app can start them).
- **OQ-06** Should start of an already running preview restart containers? Recommendation: no; re-probe only (D-09), which is cheaper and gives the app a fresh readiness result.

## Implementation report

## S1 implementation

Implementer: Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, 9 December 2026. Changes are uncommitted in `app-runner.worktrees/runner-15r` on `feat/runner-15r` (base `b93426d`).

### Execution notes

- REQ-01: the vectors were copied with `cp` from the app checkout (HEAD `8556bff66`, `src/server/previews/hosting/test-support/hosted-preview-stop-start-v1-vectors.json`); `sha256sum` matched `b7452761…3589` before the test was written. The test pins the hash and reproduces the commit set, binding, operation and command digests for `stop-request` and `start-request`.
- REQ-02 and REQ-03: `stop` and `start` pass hosted lifecycle validation only. A job envelope, `desired_expires_at`, or an unknown action is refused. The result rules are in the new `internal/validation/preview_hosted_run_state.go`, and every REQ-03 refusal has a table entry.
- REQ-04: the receipt adds `checks` only for `started`, as canonical objects (`check_id`, `status`, `observed_at` at millisecond precision) in reported order. The pinned digests were computed independently with `sha256sum` over hand-written canonical JSON:
  - stopped: `19ecd3b8…2021`;
  - started passed: `b1ecec23…74f2`;
  - started failed check: `7350b487…2c3e`.
- REQ-05:
  - The journal gains `run_state` (`TEXT NOT NULL DEFAULT 'running'`, CHECK `running|stopped`) and `restart_plan` (`BLOB`, nullable). Both are added by `ensurePreviewHostRunColumns`, which runs after the `destroy_reason` migration and is guarded by `PRAGMA table_info`.
  - The journal checks that the plan is a JSON object of at most 32 KiB. The plan type and its strict validation live in `previewhost`, because `previewhost` imports `journal`.
  - `executePreviewDeploy` builds and validates the plan from the validated blueprint content before admission. `recordPreviewDeployOutcome` stores it only when the host becomes `deployed` without an emergency stop.
- REQ-06: `stop` and `start` are in `previewHostingActions`. `Docker.Capability()` is unchanged: the existing `TestCapability` pins the exact list, and the new `TestCapabilityDoesNotAdvertiseStopOrStartYet` checks that neither action is advertised.
- Interim behaviour (D-13): a hosted stop or start now passes command validation and reaches `Docker.ApplyLifecycle`. Its default branch returns permanent `policy_denied` without any engine call (`TestApplyLifecycleRefusesStopAndStartWithoutTouchingContainers`). A paused runner still refuses stop through the existing rule; S2 changes that.

### Implementation decisions

- **I-01** Validation accepts start checks in any order as long as the ids are unique, which matches the app schema. Sorting by `check_id` (D-04) is the runner's job when it builds the result in S2.
- **I-02** S1 enforces that a check's `observed_at` is no later than the result's `observed_at`. The lower bound ("after the runner received the command") needs the receipt time, so it is S2 work.
- **I-03** The restart plan stores service names in deploy order, each with its optional exec health (`command`, `interval_seconds`), plus the app `health_checks`. It does not store container names. They are derived as `ResourcePrefix(runnerID, previewID)+"-svc-"+name`, `-app` and the gateway name, using the Docker controller's own `RunnerID`, so a plan cannot point at a container outside its preview. It has no `retries` field: the blueprint has none, and `waitForService` loops until its context ends. This narrows D-06's wording ("container names … retries") without changing what start can do.
- **I-04** Validating the plan reuses the blueprint checker rules: `serviceHealth` and `healthChecks` were extracted from `service()` and `app()` in `preview_blueprint_v1.go` without changing behaviour. The new exported helpers are `PreviewRestartPlanServiceNames`, `PreviewRestartPlanServiceHealth` and `PreviewRestartPlanHealthChecks`. `ParseRestartPlan` decodes strictly: it rejects unknown fields, trailing data, `null`, a missing `services` array and any schema version other than 1.
- **I-05** No plan is stored for `failed`, `uncertain`, a deploy cancelled by emergency stop (`destroying`), or a deploy that recovery reports as uncertain. Only a host that reached `deployed` can ever be stopped or started.
- **I-06** The plan is built before admission. If marshalling fails, the deploy is refused as `invalid_command` before any journalling. This cannot happen for content that already passed `PreviewDeployBlueprintContent`, because the plan rules are a subset of the blueprint rules.
- **I-07** In an update, an empty `RunState` and a nil `RestartPlan` mean "unchanged" (`COALESCE`). An empty non-nil plan is refused.
- Master decisions recorded under D-17 and D-18 (OQ-01 to OQ-06 approved; `redeploy_required` is S2 work, and S1 keeps today's vector pin).

### Changed files

- `api/runner/v1/preview_lifecycle.go`: the stop and start actions, the stopped and started kinds, `Checks` on the resource state.
- `api/runner/v1/preview_lifecycle_start_check.go` (new): the start check type, statuses, maximum and canonical form.
- `api/runner/v1/preview_lifecycle_hosted.go`: D-05 receipt checks for `started`.
- `api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` (new, byte copy).
- `api/runner/v1/hosted_preview_stop_start_vectors_test.go` (new).
- `internal/validation/preview_lifecycle.go`: the action allow rule, binding and success rules for stop and start.
- `internal/validation/preview_hosted_run_state.go` (new): stop and start result state and check validation.
- `internal/validation/preview_hosted_stop_start_test.go` (new).
- `internal/validation/preview_blueprint_v1.go`: extracted `serviceHealth` and `healthChecks`; behaviour unchanged.
- `internal/validation/preview_restart_plan.go` and `_test.go` (new).
- `internal/daemon/preview_hosting_capability.go` and `_test.go`: the allow list.
- `internal/daemon/preview_deploy_command.go`: builds the plan.
- `internal/daemon/preview_hosting_runtime.go`: stores the plan when the host becomes deployed.
- `internal/daemon/preview_deploy_restart_plan_test.go` (new).
- `internal/journal/preview_host.go`: `RunState` and `RestartPlan` in the struct, update, validation, insert, update, select and scan.
- `internal/journal/preview_host_run_state.go` and `_test.go` (new): the run-state type, plan checks and idempotent column migration.
- `internal/previewhost/restart_plan.go` and `_test.go` (new): the plan type, `NewRestartPlan`, `Validate`, `Marshal` and `ParseRestartPlan`.
- `internal/previewhost/docker_test.go`: stop and start are not advertised and are refused without engine calls.

### Test evidence

Each step was test-first; red was observed before each implementation:

| Step | Red | Green after the change |
| --- | --- | --- |
| v1 | compile errors | `go test ./api/runner/v1/`: 567 passed |
| validation | 19 failures | `go test ./internal/validation/ ./api/...`: 1922 passed |
| allow list | 1 failure | `TestPublishCapability*`: 25 passed |
| journal | build failure (missing fields) | `go test ./internal/journal/`: 78 passed, including the 4 new run-state tests |
| restart plan | build failure (undefined) | 5 previewhost tests and 3 validation tests passed |
| daemon | `TestPreviewDeployThatReachesDeployedPersistsTheRestartPlan` failed with "stored plan "": decode restart plan: EOF" | 3 restart-plan tests passed |

Two groups of tests passed on their first run because they pin existing behaviour:

- the previewhost capability and `policy_denied` tests (5 passed);
- the daemon "emergency stop stores no plan" test, written together with its guard.

Full checks:

- gofmt is clean. `go build ./...` and `go vet ./...` pass.
- `go test ./...`: 9274 passed in 69 packages, exit 0.
- `sh scripts/check.sh format names vet vuln sec` passes all steps:
  - govulncheck: no vulnerabilities in called code; 1 in a required module that is not called;
  - gosec: exit 0.
- `~/.local/bin/heavy go test ./...`: every package `ok`, exit 0.
- `~/.local/bin/heavy go test -race ./api/... ./internal/validation/... ./internal/journal/... ./internal/previewhost/... ./internal/daemon/...`: exit 0, no data race reported. The packages and times were:
  - `api/runner/v1`: 6.969s;
  - `validation`: 2.010s;
  - `journal`: 4.906s;
  - `previewhost`: 3.055s;
  - `daemon`: 299.465s.

### Candidate coverage

- REQ-01 and REQ-04: `api/runner/v1/hosted_preview_stop_start_vectors_test.go`.
- REQ-02 and REQ-03: `internal/validation/preview_hosted_stop_start_test.go`.
- REQ-05:
  - `internal/journal/preview_host_run_state_test.go` covers defaults, durability across reopen, unchanged-on-omit, refusals, and migrating a 0.5.4 table on 3 opens;
  - `internal/previewhost/restart_plan_test.go` covers order, health, checks, no env or secret text, round trip and strict parse refusals;
  - `internal/validation/preview_restart_plan_test.go`;
  - `internal/daemon/preview_deploy_restart_plan_test.go` covers a plan stored at deployed with no env keys or values, and no plan for failed, uncertain or emergency-stopped deploys.
- REQ-06: `internal/daemon/preview_hosting_capability_test.go` and `internal/previewhost/docker_test.go`.

## S1 review

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent (fresh, did not write the code), 9 December 2026. Reviewed the uncommitted diff and untracked files on `feat/runner-15r` over `b93426d` against this contract, the app record `org-assistants-preview-leases.md` and the app schemas at the app worktree HEAD (`hosted-preview-run-resource-state.schema.ts`, `hosted-preview-lifecycle-result-event.schema.ts`, `hosted-preview-lifecycle-operation.schema.ts`, `refine-result-within-lease.ts`, `opaque-id.schema.ts`, `rfc3339.schema.ts`). No product code was changed by the review. No UI is in scope (runner only), so no prototype or browser check applies.

Verdict: **done** for S1 (REQ-01 to REQ-06 all `implemented`). No blocking finding. Notes N-01 to N-05 are guidance for S2 and S3.

### Per-ID status

| ID | Status | Evidence |
| --- | --- | --- |
| REQ-01 | implemented | `sha256sum` of the runner copy, the app worktree file and the app main checkout file are all `b7452761cb7df60f9c89fe8ce3153b5f2979919484469a650f878f0889ae3589` (byte identical). Pin and digest reproduction: `api/runner/v1/hosted_preview_stop_start_vectors_test.go:70-108` recomputes commit set, binding, operation and command digests from the vector input and compares them with `expected` (stop `120b5637`/`b89072f1`, start `768231ee`/`8919b17a`, binding `fa602278`, commit set `e830a1a3`, confirmed by reading the vector file). |
| REQ-02 | implemented | `internal/validation/preview_hosted_run_state.go:10-18` allows stop and start only when hosted; `internal/validation/preview_lifecycle.go:67` (authority) and `:131-137` (binding: hosted only, `desired_expires_at` forbidden). Matches the app `hostedStopOperationSchema`/`hostedStartOperationSchema` (strict objects without `desired_expires_at`) and the job schema (extend and destroy only). Tests: `internal/validation/preview_hosted_stop_start_test.go:61-104` (vector operations pass; desired expiry, `restart`, `pause`, empty and `STOP` actions, and job envelopes with stop or start refused with "action is invalid"). |
| REQ-03 | implemented | `internal/validation/preview_hosted_run_state.go:20-65` and `preview_lifecycle.go:195-216`. Compared with the app schema: stopped state carries only `kind` (app strict object); started carries only `kind` and `checks` 1 to 32, unique ids, status `passed|failed`, check `observed_at` not after result `observed_at` (app `startChecksFollowResult`), result `observed_at` not after `lease_expires_at` (`preview_deploy.go:351`, app `refineResultWithinLease` uses `<=`); extend keeps `active`, destroy keeps `destroyed`, and checks are refused on both (app union is strict per kind). No ordering rule on either side (I-01 matches the app). No lower bound on check time on either side (I-02 matches the app; the lower bound belongs to the app readiness policy and to S2 result building). Tests: `preview_hosted_stop_start_test.go:106-294`, every REQ-03 refusal has a table row, plus lease boundary and checks on extend or destroy. |
| REQ-04 | implemented | `api/runner/v1/preview_lifecycle_hosted.go:118-132` and `preview_lifecycle_start_check.go:20-30`. Independently recomputed with Python over sorted compact JSON: stopped `19ecd3b8…2021`, started passed `b1ecec23…74f2`, started failed `7350b487…2c3e`, equal to the pins in `hosted_preview_stop_start_vectors_test.go:17-19`. Tests at `:193-274` prove passed versus failed, extra check and different check time all change the digest, and stopped and started never collide. |
| REQ-05 | implemented | Plan: `internal/previewhost/restart_plan.go` built only from validated blueprint content (service name, optional health command and interval, app health checks); env, images and generated values are never read, so no secret can reach it structurally. Persisted only when the host becomes `deployed` without emergency stop (`internal/daemon/preview_hosting_runtime.go:192-194`); recovery paths never yield `deployed` (`preview_deploy_command.go:166-221`, `preview_hosting_runtime.go:366-401`). Journal: `internal/journal/preview_host_run_state.go:50-89` adds `run_state TEXT NOT NULL DEFAULT 'running' CHECK (...)` and nullable `restart_plan BLOB`, each guarded by `PRAGMA table_info` (journal uses one connection, `journal.go:54`). Every `preview_hosts` reader goes through `previewHostColumns` (`preview_host.go:584-611`). Update: `run_state=COALESCE(NULLIF(?, ''), run_state)` and `restart_plan=COALESCE(?, restart_plan)`; every existing caller passes neither, so no existing update can change or drop them; an empty non-nil plan and unknown run state are refused before SQL. Tests: `internal/journal/preview_host_run_state_test.go` (defaults, durability across reopen, unchanged on omit, refusals leave the row untouched, a hand-built 0.5.4 table with a `deployed` row reads `running` with no plan over three opens), `internal/previewhost/restart_plan_test.go`, `internal/validation/preview_restart_plan_test.go`, `internal/daemon/preview_deploy_restart_plan_test.go` (stored plan equals `NewRestartPlan(content)`, no env key or value; none stored for failed, uncertain or emergency-stopped deploys). |
| REQ-06 | implemented | `internal/daemon/preview_hosting_capability.go:15-16`; tests `preview_hosting_capability_test.go:120-131` (accepts all six, refuses duplicate stop, duplicate start, unknown `pause`). `internal/previewhost/docker.go` is unchanged against `b93426d` (`Capability()` lists deploy, extend, destroy, observe); `docker_test.go` `TestCapabilityDoesNotAdvertiseStopOrStartYet` and `TestApplyLifecycleRefusesStopAndStartWithoutTouchingContainers` (permanent `policy_denied`, zero engine events). |

### Assessments requested by the coordinator

- **I-03 (no container names or retries in the plan).** Sufficient for S2. Deploy names containers `ResourcePrefix(RunnerID, PreviewID)+"-svc-"+name`, `-app` and `-gateway` (`docker.go:128,320,400`, `gateway.go:213`), and teardown already derives them the same way, so S2 restarts exactly the containers deploy created. Service names are bound to `^[a-z][a-z0-9-]{0,31}$`, unique and at most 8 on read, so a plan cannot name a container outside its preview prefix. Storing names would not add safety: a stored name is as forgeable as a derived one, and the real guard against a foreign container with a colliding name is the label check that REQ-16 already requires in S2. The blueprint has no retries field and `waitForService` loops until its context ends (`docker.go:339-360`), so omitting retries loses nothing. Accepted as a narrowing of D-06 wording.
- **No secrets or env values in the plan.** Confirmed by construction (`NewRestartPlan` copies only name, health command, interval and checks) and by tests with sentinel env keys and values. The health command is author text from the blueprint, already validated as plain text by the blueprint checker; it is not env material.
- **Migration safety on a 0.5.4 database.** Idempotent and additive; old rows read `running` and `restart_plan` null; a 0.5.4 binary reopening the file still works because it inserts with explicit columns and the new ones have defaults.
- **Update semantics cannot lose state.** Confirmed (see REQ-05). The plan is never cleared, which is harmless (rows are per idempotency key).
- **Nothing advertised; stop and start reach no Docker call.** Confirmed (REQ-06). `docker.go`, `engine.go`, `docker_cli.go`, `controller.go`, `preview_tunnel.go` and `preview_hosted_lifecycle_command.go` are unchanged against `b93426d`.
- **Blueprint helper extraction.** `serviceHealth` and `healthChecks` reproduce the previous checks in the same order and with the same paths and messages (`preview_blueprint_v1.go:202-233`); the plan's added uniqueness and the 8-service cap are already enforced by the blueprint (`:136,147-161`), so `NewRestartPlan(content).Marshal()` cannot refuse content that passed `PreviewDeployBlueprintContent` (no deploy regression). The full validation and blueprint vector suites pass.

### Notes (non-blocking, for later slices)

- **N-01 (S2) check time precision.** The receipt canonicalises check `observed_at` to milliseconds while `time.Time` marshals with nanoseconds. S2 should truncate each check time to milliseconds, as the daemon already does for the result `observed_at` (`preview_hosted_lifecycle_command.go:73`), so the wire value, the receipt and the app's millisecond `Date.parse` comparison agree. Verify: a start result whose check times are built from `time.Now()` validates on the runner and its JSON times have three fractional digits.
- **N-02 (S2) check id rule.** The runner refuses check ids outside `^[a-z][a-z0-9-]{0,63}$` while the app accepts any opaque id. This is stricter only on the runner's own output and matches the blueprint health check id rule on both sides, so it never refuses a real check. Keep it.
- **N-03 (S3, REQ-18) precheck order.** Until S3, a hosted stop or start for an absent, failed, uncertain or binding-mismatched host is answered by `hostedPreviewLifecyclePrecheck` (`resource_not_found` or `resource_binding_mismatch`) before the controller default `policy_denied`, and the result is journalled. No Docker call happens either way, but REQ-18's "refused with `policy_denied`" holds only for a `deployed` host. S3 should either state that or gate unadvertised actions before the precheck.
- **N-04 (S2) paused stop.** At S1 a paused runner still refuses stop (`preview_hosted_lifecycle_command.go:38`); D-08 and REQ-11 change this in S2.
- **N-05 (S2) redeploy_required.** Not in S1 by design (D-18); S2 must re-copy the vectors, update the pin and accept the new code in `previewLifecycleFailure`.

### Commands run by the reviewer

| Command | Outcome |
| --- | --- |
| `sha256sum` on the runner copy and both app copies | all `b7452761…3589` |
| Python recomputation of the three receipt pins from the vector events | all three equal the test pins |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `go test -count=1 ./api/... ./internal/validation/... ./internal/journal/... ./internal/previewhost/...` | 2205 passed in 4 packages |
| `go test -count=1 ./internal/daemon/...` | 2420 passed, exit 0 |
| `sh scripts/check.sh format names vet` | format, names, vet pass |
| `~/.local/bin/heavy go test -race -count=1 ./api/... ./internal/validation/... ./internal/journal/... ./internal/previewhost/...` | waited for the heavy lock held by another worktree's run, then all four packages `ok`, exit 0, no data race |
