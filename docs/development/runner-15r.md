# RUNNER-15R: hosted preview stop and start

## Control

| Field | Value |
| --- | --- |
| ID | RUNNER-15R `runner-15r` |
| Kind | feature (runner half of app feature 15; three slices S1 to S3) |
| Status | S1 done (REQ-01 to REQ-06 verified by fresh review, 9 December 2026); S2 done (REQ-07 to REQ-16 verified by a fresh re-review after repair 1, 9 December 2026; see "S2 re-review"); S3 done (REQ-17 to REQ-19 plus the N-S2-03 and N-RR-02 scope additions verified by fresh review, 9 December 2026; see "S3 review"). RUNNER-15R is ready for release 0.5.5 (9 December 2026). The 0.5.5 follow-up for N-S3-01 and N-S3-03 was verified by fresh review the same day (see "0.5.5 follow-up review"). |
| Risk | critical. Stop and start change the run state of untrusted customer containers on the customer's host, start reports readiness the app turns into a user-visible "running" state, and a start that holds the preview host lock could delay an emergency stop. |
| Complexity | standard. One new pair of lifecycle actions on an existing, verified lifecycle path (`preview_hosted_lifecycle_command.go`, 235 lines; `previewhost/docker.go`, 622 lines), two new engine calls, one new journal column pair, and real Docker tests. |
| Parent scope | App `docs/development/org-assistants-preview-leases.md` (REQ-12 protocol, D-02 to D-05, D-11, master decisions of 2 December 2026, the 15-R scope line and the V-LIVE row). 15a and 15b app sides `done` (verified 2 December 2026). Runner `docs/development/runner-16r.md` section "14-R and 15-R" (measured estimate: 1 to 2 slices, standard, critical). |
| Product sources | App `PRODUCT.md` through the app record above: customer-owned execution, previews private by default, isolation baseline (no new privileges, forced cleanup), expiry always wins, DAT-02 (runner-reported data is untrusted and bound by digests). App ADRs `docs/adr/0027-independent-preview-observation.md` and `docs/adr/0050-runner-hosted-preview-controller.md`. |
| Planner | Opus 5.5 (`claude-opus-5-5`), `develop-planner` subagent, 9 December 2026 |
| Implementer | Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, S1, S2 and S3 on 9 December 2026 (see "S1 implementation", "S2 implementation" and "S3 implementation") |
| Reviewer | Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent, S1 verdict `done`, S2 verdict `changes_requested`, S2 re-review verdict `done` after repair 1, and S3 verdict `done`, all on 9 December 2026 (see "S1 review", "S2 review", "S2 re-review" and "S3 review") |
| Repair attempt | 1 (S2, F-01) |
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
- **D-02 Frozen app inputs.** The app vectors `hosted-preview-stop-start-v1-vectors.json` are copied byte for byte to `api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` and pinned by SHA-256 `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08` in a test (app `origin/main` 53c4e6a79, which appended the two `redeploy_required` vectors; S1 pinned the earlier `b7452761…3589`). The runner must reproduce `stop-request` and `start-request` operation and command digests (stop `120b5637…`, `b89072f1…`; start `768231ee…`, `8919b17a…`; binding `fa602278…`; commit set `e830a1a3…`) and accept all three result events with its own validator. A mismatch is fixed by asking the app owner, never by editing the copy.
- **D-03 Wire shape.** New constants `PreviewLifecycleStop = "stop"`, `PreviewLifecycleStart = "start"`, resource kinds `PreviewLifecycleResourceStopped = "stopped"`, `PreviewLifecycleResourceStarted = "started"`, and `Checks []PreviewLifecycleStartCheck` (`check_id`, `status` `passed|failed`, `observed_at`) on `PreviewLifecycleResourceState`, omitted when empty. Stop and start operations carry no `desired_expires_at`; a request that carries one is invalid. A succeeded stop has `resource_state {kind:"stopped"}` with no other field. A succeeded start has `{kind:"started", checks:[1..32]}` with no blueprint, commit set or expiry. A failed check is still outcome `succeeded` with that check's status `failed` (app vector `start-result-failed-check`).
- **D-04 Start checks.** The runner reports one entry per health check in the persisted restart plan, sorted by `check_id`, ids unique, 1 to 32 entries (the blueprint caps checks at 16, so 32 is never reached). Every entry has `observed_at` after the time the runner received the command and no later than the result `observed_at`; the result `observed_at` is no later than `lease_expires_at`. A check that could not be probed (transport error, timeout, no host port) is reported as `failed` with the time the runner gave up on it; it is never omitted, so the app sees `failed`, not `missing`. The app's start readiness (every required id present and `passed` inside the window from operation `issuedAt` to result `observed_at`) then decides running versus unhealthy.
- **D-05 Receipt digest.** `PreviewHostedLifecycleReceiptDigest` gains the two new kinds: `disposition` stays the empty string, `expires_at` is absent, and for `started` the canonical object also carries `checks` (the reported array, in order). Stop's receipt is the existing formula with `resource_kind:"stopped"`. The app treats the receipt as opaque (its vectors use a placeholder), so this binds the runner's own journal replay.
- **D-06 Restart plan.** At deploy time the runner persists a restart plan on the preview host row (new nullable JSON column `restart_plan`, schema version 1): ordered service container names with their health command, interval and retries as used by `waitForService`; and the app health checks (id, path, expected status). It holds no env values and no secrets. The plan is validated on read; an unreadable or absent plan makes stop and start refuse with the permanent failure code `redeploy_required` (master decision, 9 December 2026; the app shows it as "redeploy") before touching any container, so a preview deployed by 0.5.4 or earlier can never be stranded in a stopped state (OQ-01). `redeploy_required` is S2 work: the code does not exist in the runner or the frozen S1 vectors yet (D-18).
- **D-07 Run state.** New journal column `run_state` on `preview_hosts`, values `running` (default for every existing and newly deployed row) and `stopped`. It is meaningful only while `State == deployed`. A stop sets `stopped` before the result is published. A start writes `running` at admission, under `previewHostMu` in the same critical section that registers the in-flight start, before any container is touched. The previous run state is restored only when the controller proves it issued no `docker start` (plan or inspect failure, `resource_not_found`, `redeploy_required`), also for a retryable outcome, as a host update without journalling the result. Once any `docker start` was issued, the final update with the result leaves `running` whatever the outcome or the checks say. Invariant: `stopped` in the journal implies that no preview container was started since the stop; the opposite inconsistency (`running` while containers are stopped, as after a reboot, OQ-05, or a clamped stop, N-S2-04) is harmless because stop skips exited containers. Startup reconcile keeps a deployed, unexpired row whatever its run state (repair 1 for F-01, 9 December 2026).
- **D-08 Stop order and effect.** Stop runs `docker stop` (graceful, bounded by the teardown timeout) on the app container, then service containers in reverse plan order, then the gateway. Containers, networks, named volumes, the workspace directory and the journal row stay. The tunnel route for the preview stays registered but the resolver answers it as unavailable while `run_state == stopped`, and `resetPreviewTunnel` closes open streams at stop. Stop of an already stopped preview succeeds with `stopped` and touches nothing. Stop is allowed while the runner is paused and during a workflow emergency stop (it only reduces activity; the app also allows it then).
- **D-09 Start order and effect.** Start runs `docker start` on the gateway, then each service in plan order followed by its exec health wait (bounded by the services phase timeout), then the app container, then probes every check through the gateway host port (bounded by the health phase timeout, at the configured health interval, until every check passed or the window ends). Start of a running preview re-runs the probes and reports fresh checks (idempotent desired-state command; the app allows start from `uncertain`). Start never pulls, installs, builds, migrates or seeds, and never creates or recreates a container, network or volume.
- **D-10 Start refusals (runner side).** Paused runner: `runner_paused` (unchanged rule). Host absent, `destroyed` or `failed`: permanent `resource_not_found`. Host `destroying` or `deploying`: retryable `transient_resource_conflict`. Host `uncertain`: permanent `resource_not_found` (only destroy applies, unchanged rule). Host expired (`ExpiresAt` not after now): permanent `policy_denied`, and the expiry loop destroys it. Binding mismatch: permanent `resource_binding_mismatch`. Container missing for a host that is `deployed`: permanent `resource_not_found` and the host is marked `uncertain` so expiry or the app's destroy cleans it.
- **D-11 Concurrency.** Only one hosted lifecycle action runs per preview at a time. Stop holds `previewHostMu` for its whole apply (bounded by the teardown timeout, like destroy). Start takes `previewHostMu` only to check and mark the preview in flight (a cancel function registered with the same mechanism deploy uses through `previewHostInFlightLocked`) and to write the final journal update; it does not hold it during the services and health windows. Emergency stop and the expiry loop cancel an in-flight start and then destroy; the cancelled start publishes no `succeeded` result (its outcome is the existing uncertain `controller_timeout` or the cancel path's outcome, and the destroy result supersedes it on the app). A stop, extend or destroy that arrives while a start is in flight for the same preview gets retryable `transient_resource_conflict`, except destroy, which cancels the start and proceeds.
- **D-12 Extend on a stopped preview.** `extend` checks that the preview's containers exist (any state), not that the app container is running. Expiry is the only lifecycle clock (app rule); stop and start never change `ExpiresAt`.
- **D-13 Capability.** `stop` and `start` are added to the `previewHostingActions` allow list in S1 but advertised by `Docker.Capability()` only in S3, after the real Docker tests pass. In S1 a runner that received either action refused it with permanent `policy_denied` from the controller default. From S2 that interim refusal ends: `Docker.ApplyLifecycle` runs stop and start although they are not advertised yet (I-S2-14; the app never sends an unadvertised action, D-14, and no release ships between S2 and S3). S3 REQ-18 refuses an unadvertised stop or start with permanent `policy_denied` before `hostedPreviewLifecyclePrecheck`, so the refusal holds for every host state, which also resolves N-03 (amended for N-S2-01).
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
| REQ-01 | The pinned copy of the app vectors exists at `api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` and a test fails if its SHA-256 is not `ee8eebf8…dc08` (S2 re-pin per D-18; S1 verified `b7452761…89`). Given `stop-request` and `start-request` inputs, the runner's digest functions reproduce the expected operation, command, resource binding and commit set digests exactly. | done |
| REQ-02 | `stop` and `start` hosted operations validate: each built from the vector input passes `validation.PreviewHostedLifecycleOperation`; the same operation with `desired_expires_at` set, an unknown action, or a job (non-hosted) envelope with `stop` or `start` is refused with the existing invalid-operation outcome. | done |
| REQ-03 | Result validation: `stop-result-succeeded`, `start-result-passed` and `start-result-failed-check` pass `validation.PreviewHostedLifecycleResultEvent`. Refused: stop with checks; stop with kind `started`; start with kind `stopped` or `active`; start with 0 or 33 checks; duplicate `check_id`; a check id not matching `^[a-z][a-z0-9-]{0,63}$`; status other than `passed` or `failed`; a check `observed_at` after the result `observed_at`; result `observed_at` after `lease_expires_at`; started state carrying blueprint, commit set or `expires_at`. | done |
| REQ-04 | The receipt digest for `stopped` and `started` follows D-05; a test fixes both digests for the vector operations, and two starts with different check statuses produce different digests. | done |
| REQ-05 | A deploy that reaches `deployed` persists a restart plan (D-06) with the services in deploy order and every app health check; a test proves the stored JSON contains no env key value, generated secret or secret reference text from the blueprint. Existing rows and rows from older schema read with `restart_plan` null and `run_state` `running`; the schema migration is idempotent on an existing journal. | done |
| REQ-06 | The `previewHostingActions` allow list accepts `stop` and `start` and still refuses duplicates and unknown actions; `Docker.Capability()` does not yet advertise them (D-13), proven by a test. | done |

### S2: stop, start, extend on stopped, concurrency, tunnel

| ID | Requirement and observable scenario | Status |
| --- | --- | --- |
| REQ-07 | Stop of a running deployed preview: the app, services and gateway containers are stopped in D-08 order; containers, both networks, named volumes, the workspace directory and the journal row remain; `run_state` becomes `stopped`; result outcome `succeeded` with `resource_state {kind:"stopped"}`, the binding digest and the receipt digest. Real Docker: after stop, `docker ps -a` still lists every container with status exited, `docker volume ls` and `docker network ls` still list the preview's objects. | done |
| REQ-08 | While stopped the tunnel resolver keeps the route but refuses to connect it (the edge sees the preview as unavailable, which the app shows as 503); streams open at the time of stop are closed. After a successful start with all checks passed, the same preview key routes again (edge 200) even if the gateway's host port changed. | done |
| REQ-09 | Start of a stopped preview: gateway, services (each with its exec health wait) and app container are started in D-09 order, the same container IDs as before the stop (no container is created), then every check is probed; the result is `succeeded` with `{kind:"started", checks}` sorted by id, one entry per plan check, each `observed_at` inside the D-04 window. Real Docker: a database service keeps a row written before the stop, and the app's generated secret env value is unchanged (compared by digest in the test, never printed). | done |
| REQ-10 | Failed check: when a check returns a status other than its expected status for the whole health window, or the probe has a transport error, the start result is still `succeeded` with that check `failed` and the others as observed; `run_state` is `running`; nothing is torn down. A start where the app container exits immediately reports every check `failed`. | done |
| REQ-11 | Start refusals per D-10, each with no container touched: paused runner `runner_paused`; absent, destroyed or failed host `resource_not_found`; uncertain host `resource_not_found`; destroying or deploying host retryable `transient_resource_conflict`; expired host `policy_denied`; binding mismatch `resource_binding_mismatch`; host without a restart plan permanent `redeploy_required`. Stop refusals: absent, destroyed, failed or uncertain host `resource_not_found`; destroying or deploying retryable; binding mismatch; no restart plan permanent `redeploy_required`. Stop is not refused while paused. | done |
| REQ-12 | Idempotency: the same command delivered twice returns the journalled result byte for byte without touching Docker; the same idempotency key with a different operation digest gets `command_conflict`; stop of a stopped preview succeeds without a Docker call; start of a running preview re-probes and succeeds with fresh checks. Retryable outcomes are not journalled. | done |
| REQ-13 | Concurrency per D-11: while a start is in its health window (a fake engine blocks the probe), (a) an emergency stop completes within its normal bound, cancels the start and destroys the preview; (b) the expiry loop does the same for an expired preview; (c) a hosted destroy cancels the start and destroys; (d) a stop or extend for the same preview gets retryable `transient_resource_conflict`; (e) a lifecycle action on a different preview proceeds. The cancelled start publishes no `succeeded` result. Run with `-race` through `heavy`. | done |
| REQ-14 | Extend of a stopped preview succeeds with the existing `active` resource state and new expiry, and leaves `run_state` `stopped`; extend of a preview whose containers are gone still returns `resource_not_found`. Expiry and the app's destroy of a stopped preview remove every container, network, volume and the workspace (real Docker). | done |
| REQ-15 | Failure and recovery: Docker CLI unavailable during stop or start gives retryable `controller_unavailable` and leaves `run_state` unchanged; a stop that stops some containers and then fails returns retryable and a retried stop finishes; a container missing on start marks the host `uncertain` and returns `resource_not_found`; a runner restart in the middle of a start (journal says `running`, containers partly started) is recovered by the existing `Recover` path without losing the row, and the next start or destroy works. A controller answer later than the lease is clamped as today (uncertain `controller_timeout`). | done |
| REQ-16 | Security: stop and start invoke only `docker stop` and `docker start` on container names derived from `ResourcePrefix(runnerID, previewID)` and verified to carry this runner's and preview's labels; a container with a matching name but foreign labels is not touched (`resource_not_found`). After start, `docker inspect` shows the same `CapDrop`, `SecurityOpt`, `ReadonlyRootfs`, pids limit, mounts and networks as before the stop. No log line, journal row or result contains env values or the restart plan's paths beyond check ids. | done |

### S3: advertise, docs, release

| ID | Requirement and observable scenario | Status |
| --- | --- | --- |
| REQ-17 | `Docker.Capability()` advertises `deploy, extend, destroy, observe, stop, start` (unique) in the signed manifest; a test decodes the manifest and finds both. A runner configured without preview hosting advertises none of them. | done |
| REQ-18 | Without the advertisement (a controller stub that omits them) a received `stop` or `start` is refused with permanent `policy_denied` and no Docker call (D-14). | done |
| REQ-19 | `docs/` (preview hosting operator docs and the runner protocol notes) describe stop, start, run state, refusals and the restart-plan limitation for previews deployed by older runners; CHANGELOG has `## v0.5.5`; `packaging/release-version` and `internal/daemon.Version` are `0.5.5`; a release record `docs/development/release-0.5.5.md` lists the checks run. | done |

Accessibility: no runner UI is added; the app's UI for stop and start is covered by the app record. Not applicable here.

## Frozen app inputs

| Input | Path in app (read only) | Pin |
| --- | --- | --- |
| Stop and start vectors | `src/server/previews/hosting/test-support/hosted-preview-stop-start-v1-vectors.json` (generator `hosted-preview-stop-start-v1-vectors.ts`, `pnpm previews:hosting-vectors`) | SHA-256 `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08` at app `origin/main` 53c4e6a79 (S1: `b7452761…3589`) |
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

## S2 implementation

Implementer: Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, 9 December 2026. Changes are uncommitted in `app-runner.worktrees/runner-15r` on `feat/runner-15r` (HEAD `7272dca`, S1 committed). Stop and start are not advertised (S3, D-13).

### Execution notes

- N-05 and D-18: the app vectors were re-copied byte for byte from app `origin/main` 53c4e6a79 ("tell people to redeploy when a preview cannot stop or start"). The new pin is `ee8eebf8…dc08`. It was re-checked at the end of S2 with `git show origin/main:src/server/previews/hosting/test-support/hosted-preview-stop-start-v1-vectors.json | sha256sum`, which still matches. The app's local main checkout file still hashes to `b7452761…`, because that checkout has not pulled 53c4e6a79. The app worktree `preview-redeploy-required` no longer exists. `redeploy_required` is accepted only as a permanent outcome of a hosted stop or start.
- N-01: every check `observed_at` and the result `observed_at` are truncated to milliseconds.
- N-02: the stricter check id rule is kept.
- N-04 and REQ-11: a paused runner now admits a hosted stop as well as a hosted destroy, both in the `daemon.go` dispatch guard and in the lifecycle admission. Start, extend and deploy are still refused with `runner_paused`.
- REQ-07 and REQ-08: `Docker.ApplyLifecycle` stops the app, then services in reverse plan order, then the gateway. Containers that are already exited are skipped. The daemon journals `run_state stopped`, then calls `resetPreviewTunnel`. The tunnel resolver refuses a host whose `RunState` is `stopped` and routes again after a start journals `running`.
- REQ-09 and REQ-10: start starts the gateway, then each service followed by its exec health wait, then the app. It then probes every plan check through a freshly read gateway host port until all checks pass or the window ends, and reports them sorted by id. A failing or unreachable check is `failed`, never omitted. A start never creates a container.
- REQ-11: `hostedPreviewLifecyclePrecheck` handles stop and start in this order: host state, binding, expiry (start only, `policy_denied`), and restart plan (`ParseRestartPlan` failure gives `redeploy_required`). All of these run before any controller call. The controller checks the plan again before any engine call.
- REQ-12: stop of a stopped host succeeds with `{kind:"stopped"}`, makes no controller call and is journalled. Start of a running host re-probes.
- REQ-13: see I-S2-08 to I-S2-11.
- REQ-14: extend checks that the containers exist in any state. Expiry, emergency stop and app destroy of a stopped preview use the existing teardown.
- REQ-15: a Docker CLI failure gives retryable `controller_unavailable`. A missing container gives permanent `resource_not_found` and the host becomes `uncertain`. A runner restart mid-start leaves the journal `running` (written at start admission since repair 1); startup reconcile keeps the deployed, unexpired row and does not call `Recover` for it, and the next stop, start or destroy works on it.
- REQ-16: every stop and start addresses a container by the id returned from `docker inspect` of the derived name, after its runner and preview labels match. A foreign-labelled container with the derived name gives `resource_not_found` and is not touched.

### Implementation decisions

- **I-S2-01** `docker inspect` uses a JSON array format (`[{{json .Id}},{{json .Config.Labels}},{{json .State.Running}}]`), so labels and state cannot be confused by any character in a value.
- **I-S2-02** `docker stop` and `docker start` receive only the inspected container id, never a name. A name swapped between inspect and the call therefore cannot redirect the call.
- **I-S2-03** The start health window ends 2 seconds before the command deadline, so the result is published inside the lease. A service that never becomes healthy within the services phase does not refuse the start; the checks then report the real state (OQ-03).
- **I-S2-04** (rewritten in repair 1 for F-01; the original deviation from D-07 is withdrawn.) `run_state running` is written before any container is touched: at start admission, under `previewHostMu`, in the same critical section that registers the in-flight start. It is restored to the previous value only when the controller reports `NoStartIssued` (plan or inspect failure, foreign or missing container, `redeploy_required`) and the outcome is not `succeeded`; for a retryable outcome that restore is a host update without journalling the result. Once any `docker start` was issued the final update leaves `running` whatever the outcome or checks say. A start cancelled by destroy, emergency stop or expiry makes no host update; the destroy owns the row. Startup reconcile keeps a deployed, unexpired row whatever its run state.
- **I-S2-05** Retryable outcomes are never journalled, so a retry is executed afresh (REQ-12).
- **I-S2-06** A missing container on stop or start gives permanent `resource_not_found`, and the host update marks the host `uncertain` (D-10).
- **I-S2-07** Stop is bounded by the teardown timeout and the lease deadline. A stop that hits its own teardown timeout while the command context is still live is retryable `controller_unavailable` (`engineFailure` reads the parent context), and the retry finishes the stop. Only a cancelled or expired command context gives uncertain `controller_timeout` (clarified for N-S2-02).
- **I-S2-08** In-flight starts are tracked in `Daemon.previewHostStarts` (new `preview_host_start.go`). A cancelled entry stays in the map until the start finishes, so a reaper or destroy can wait on its `settled` channel. In-flight checks ignore cancelled entries.
- **I-S2-09** Start holds `previewHostMu` only to admit and register, and again to finish. A start whose entry was cancelled publishes uncertain `controller_timeout` and writes no host update, so no `succeeded` result follows a cancel.
- **I-S2-10** A hosted destroy cancels an in-flight start and waits for its `settled` while holding `previewHostMu`. This cannot deadlock, because the start closes `settled` before it takes the lock again. Emergency stop and expiry cancel inside `markPreviewHostsDestroyingLocked`, and `finishPreviewHostDestroy` waits for `settled` before `Recover`.
- **I-S2-11** A stop or extend during an in-flight start gets `transient_resource_conflict` even when the journal says the host is already stopped.
- **I-S2-12** The start expiry check uses `previewHostNow()` and comes before the plan check.
- **I-S2-13** The real Docker test builds a small local service image `FROM` the busybox digest the existing real tests already use, labelled `com.ourplatform.test-image=runner-15r` and removed in cleanup. No new image is pulled. The "database row" of REQ-09 is a file written into the service container's writable layer before the stop; the test checks it is still there after the start.
- **I-S2-14** Stop and start reach `Docker.ApplyLifecycle` but `Capability()` still does not list them. The defensive REQ-18 refusal is S3.

### Changed files

- `api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json`: re-copied (`ee8eebf8…dc08`).
- `api/runner/v1/hosted_preview_stop_start_vectors_test.go`: new pin and the two `redeploy_required` vectors.
- `api/runner/v1/preview_lifecycle.go`: `PreviewLifecycleRedeployRequired`.
- `internal/validation/preview_deploy.go`, `preview_hosted_run_state.go`, `preview_hosted_stop_start_test.go`: `redeploy_required` only for a permanent hosted stop or start.
- `internal/previewhost/controller.go`: `LifecycleResult.RunState`.
- `internal/previewhost/engine.go`: `InspectContainer`, `StopContainer`, `StartContainer`.
- `internal/previewhost/docker.go`: stop and start dispatch; extend accepts a stopped app.
- `internal/previewhost/docker_cli_run_state.go` and `_test.go` (new): Docker CLI inspect, stop and start.
- `internal/previewhost/docker_run_state.go` and `_test.go` (new): stop, start, label check and checks.
- `internal/previewhost/fake_engine_test.go`, `fake_engine_run_state_test.go` (new), `docker_test.go`: the fake engine's run state.
- `internal/previewhost/docker_real_stop_start_test.go` (new): real Docker tests.
- `internal/daemon/daemon.go`: `previewHostStarts` and the pause rule.
- `internal/daemon/preview_hosted_lifecycle_command.go`: admit, apply and finish.
- `internal/daemon/preview_hosted_lifecycle_precheck.go` (new): precheck, binding check and host update.
- `internal/daemon/preview_hosted_start_command.go` (new): the unlocked start.
- `internal/daemon/preview_host_start.go` (new): in-flight start registry.
- `internal/daemon/preview_hosting_runtime.go`: start counts as in flight; emergency stop and expiry cancel it and wait.
- `internal/daemon/preview_tunnel.go` and `_test.go`: stopped hosts do not resolve.
- `internal/daemon/preview_hosted_stop_start_test_support_test.go`, `preview_hosted_stop_start_command_test.go`, `preview_hosted_start_concurrency_test.go` (new).

### Test evidence

Each step was written test-first and red was seen first:
- the previewhost tests failed to compile until the engine calls existed;
- the first daemon run deadlocked and hit the `go test` timeout before the start registry existed.

Fixes during the work:
- **Replay test.** The sink deduplicates by stable event id, so the replay test now compares the stored result with the event that was published.
- **Stop during an in-flight start (I-S2-11).** When the host was already stopped, this returned `succeeded`. It now gets `transient_resource_conflict`.
- **Expiry test.** It read `holdCancelled` too early; it now reads it after the context is done.

| Check | Outcome |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `go test -count=1 ./...` | exit 0; 64 packages `ok`; `internal/daemon` 268.1s |
| `sh scripts/check.sh format names vet` | format, names and vet pass; `gofmt -l` is empty |
| `~/.local/bin/heavy go test -race -count=1 ./api/... ./internal/validation/ ./internal/journal/ ./internal/previewhost/ ./internal/daemon/` | exit 0, no data race; v1 6.990s, validation 2.108s, journal 11.777s, previewhost 4.015s, daemon 319.381s |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(StopStart\|Recover\|StopAndStart)' ./internal/previewhost/` | third run: all 3 PASS, `ok` in 38.544s. `TestRealDockerStopStartKeepsEveryObjectAndState` (24.64s) logged the gateway host port `32795` before the stop and `32796` after the start; the gateway still answered GET with 200. `TestRealDockerRecoverRemovesAStoppedPreview` (12.68s). `TestRealDockerStopAndStartNeverTouchAForeignContainer` (1.22s). After the run, no `our-preview-` container, no `runner-15r` test image and no foreign test container remained. |

The real Docker runs needed two test-only fixes:
- the foreign-container test built its controller without the workspace and repository dependencies that `New` requires;
- the security snapshot used `.HostConfig.Tmpfs`, which fails on a container without tmpfs. It now uses `index .HostConfig "<key>"`.

No product code changed for either fix.

Coverage (`go test -cover`):

| Package | Coverage |
| --- | --- |
| `api/runner/v1` | 90.7% |
| `internal/validation` | 88.9% |
| `internal/journal` | 81.0% |
| `internal/previewhost` | 90.7% |
| `internal/daemon` | 2467 tests passed |

Coverage of the new code:
- previewhost: `docker_run_state.go` is 100% on every function except `startPreview` (86.4%); `docker_cli_run_state.go` is 81.8% to 100%.
- daemon: `preview_hosted_lifecycle_precheck.go` is 100%, `preview_host_start.go` is 87.5% to 100%, `startHostedPreview` is 89.5%, `executeHostedPreviewLifecycle` is 90.0%, `admitHostedPreviewLifecycleLocked` is 76.5% (the uncovered lines are journal-error and ctx-cancel branches), and the tunnel `Resolve` is 100%.

### Candidate coverage

- REQ-07: `TestStopStopsAppThenServicesInReverseThenGatewayAndKeepsEveryObject`, `TestStopSkipsContainersThatAreAlreadyStopped` (previewhost); `TestHostedStopMarksStoppedClosesStreamsAndStartRoutesAgain` (daemon); real Docker `TestRealDockerStopStartKeepsEveryObjectAndState`.
- REQ-08: `TestHostedStopMarksStoppedClosesStreamsAndStartRoutesAgain`, the `stopped` and `explicitly running` rows in `preview_tunnel_test.go`; real Docker gateway GET 200 after start, with the host port logged before and after.
- REQ-09: `TestStartStartsGatewayServicesThenAppAndReportsSortedChecks`, `TestStartHealthWindowEndsBeforeTheCommandDeadline`, `TestStartDoesNotRefuseWhenAServiceStaysUnhealthy`; real Docker (same container ids, security snapshot, env digest, service file kept).
- REQ-10: `TestStartReportsAFailingCheckAsFailedWithoutTearingDown`, `TestStartReportsEveryCheckFailedWhenTheAppIsDownOrUnreachable`.
- REQ-11: `TestHostedStopAndStartRefusals`, `TestHostedStopRunsWhilePausedAndStartIsRefused`, `TestStopAndStartWithoutAUsableRestartPlanRequireRedeploy`, `TestRedeployRequiredIsOnlyAPermanentHostedStopOrStartOutcome`, `TestPreviewHostedLifecycleResultEventAcceptsTheAppRedeployRequiredResults`, `TestHostedStopOfExpiredPreviewIsApplied`.
- REQ-12: `TestHostedStopAndStartIdempotency`, `TestStartOfARunningPreviewReprobesWithFreshChecks`.
- REQ-13: `TestEmergencyStopCancelsAnInFlightStartAndDestroys`, `TestExpiryCancelsAnInFlightStartAndWaitsBeforeTeardown`, `TestHostedDestroyCancelsAnInFlightStartAndProceeds`, `TestStopAndExtendConflictWithAnInFlightStart`, `TestAnInFlightStartDoesNotBlockAnotherPreview`, `TestStartCancelledInItsHealthWindowIsUncertainButRunning`; run with `-race` through `heavy`.
- REQ-14: `TestHostedExtendAndDestroyOfStoppedPreview`, `TestExtendIsIdempotentAndAllowsAStoppedApp`; real Docker extend while stopped, destroy of a stopped preview and `TestRealDockerRecoverRemovesAStoppedPreview`.
- REQ-15: `TestStopAndStartDockerFailuresAreRetryableAndARetriedStopFinishes`, `TestStopCancelledWhileStoppingIsUncertain`, `TestHostedStopAndStartFailureAndRecovery`.
- REQ-16: `TestStopAndStartNeverTouchAForeignOrMissingContainer`, `TestStopAndStartOnlyEverAddressContainersByTheirInspectedID`, `TestDockerCLIStopAndStartUseOnlyTheContainerID`; real Docker `TestRealDockerStopAndStartNeverTouchAForeignContainer` and the before and after `docker inspect` security snapshot.

## S2 review

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent (fresh, did not write the code), 9 December 2026. Reviewed the uncommitted diff and untracked files on `feat/runner-15r` over `7272dca` against this contract (REQ-07 to REQ-16, D-01 to D-18, N-01 to N-05). The "S2 implementation" section was read as a claim, not as evidence. No product code was changed by the review. No UI is in scope, so no prototype or browser check applies.

Verdict: **changes_requested**. Nine of ten IDs are `implemented`; REQ-15 is `partial` because of F-01. That finding is the D-07 deviation (I-S2-04) combined with the REQ-12 short cut for stopping a host that is already stopped.

### Per-ID status

| ID | Status | Evidence |
| --- | --- | --- |
| REQ-07 | implemented | `internal/previewhost/docker_run_state.go:47-92`: `restartTargets` inspects gateway, then services in plan order, then the app. `stopPreview` walks them with `slices.Backward` (app, services in reverse, gateway), skips containers that are not running, and is bounded by `TeardownTimeout`. The daemon journals `run_state stopped` with the result, then calls `resetPreviewTunnel` (`preview_hosted_lifecycle_command.go:150-163`). The receipt and binding digests are set in `finishHostedPreviewLifecycleLocked`. Tests: `TestStopStopsAppThenServicesInReverseThenGatewayAndKeepsEveryObject` (order, no remove or create, networks unchanged), `TestStopSkipsContainersThatAreAlreadyStopped`, and daemon `TestHostedStopMarksStoppedClosesStreamsAndStartRoutesAgain` (receipt equals `PreviewHostedLifecycleReceiptDigest`, binding digest, plan and expiry kept). Real Docker `TestRealDockerStopStartKeepsEveryObjectAndState` checks that every container is `exited`, that containers, at least two networks and the volumes are unchanged, and that the workspace exists. |
| REQ-08 | implemented | `internal/daemon/preview_tunnel.go:38` refuses `RunState == stopped`, and `IngressAddress` (`docker.go:552`) reads the gateway host port fresh on every resolve. Streams are closed by `resetPreviewTunnel` after the stop is journalled. Tests: `preview_tunnel_test.go` rows `stopped` (refused) and `explicitly running` (routed); `TestHostedStopMarksStoppedClosesStreamsAndStartRoutesAgain` checks the reset, the refusal while stopped and routing again after a start. In the real Docker run the gateway answered GET 200 through a freshly read host port after the start. |
| REQ-09 | implemented | `docker_run_state.go:94-131`: gateway, then each service followed by `waitForService` under the services phase timeout (an unhealthy service does not refuse the start), then the app. `startChecks` (`:146-186`) sorts the checks by id, re-reads the host port on every round and gives up 2 s before the command deadline. Times are truncated to milliseconds (N-01), and an unprobed check is reported as `failed` with the time the runner gave up. Containers are addressed only by inspected id, and nothing is created. Tests: `TestStartStartsGatewayServicesThenAppAndReportsSortedChecks` (exact start and exec order, no create or remove, sorted ids, D-04 window); `TestStartHealthWindowEndsBeforeTheCommandDeadline`; `TestStartDoesNotRefuseWhenAServiceStaysUnhealthy`. Real Docker: the security snapshot includes `.Id`, so container ids are unchanged; env digests are unchanged and never printed; the service row file is kept; checks are `home, root`, passed and inside the window. |
| REQ-10 | implemented | A failing or unreachable check stays `failed`, and the start is still `succeeded` with `RunState running` (`docker_run_state.go:179-185`). No stop or remove follows. Tests: `TestStartReportsAFailingCheckAsFailedWithoutTearingDown`, and `TestStartReportsEveryCheckFailedWhenTheAppIsDownOrUnreachable` (gateway 502, transport error, no host port). These use the fake engine only; see N-S2-03. |
| REQ-11 | implemented | `preview_hosted_lifecycle_precheck.go:11-76` handles host state, then binding, then expiry (start only, `policy_denied`), then the plan (`ParseRestartPlan` failure gives permanent `redeploy_required`), all before any controller call. The pause rule: `daemon.go:1497` and `admitHostedPreviewLifecycleLocked` let only a hosted stop or destroy run while paused. Tests: `TestHostedStopAndStartRefusals` covers every D-10 row for both actions, plus absent and invalid plans. It asserts zero controller calls and an unchanged host. `TestHostedStopRunsWhilePausedAndStartIsRefused` and `TestStopAndStartWithoutAUsableRestartPlanRequireRedeploy` (controller defence, zero engine events) complete the coverage. Validation: `preview_hosted_run_state.go:20-29` accepts `redeploy_required` only as a permanent hosted stop or start without success fields. The job, extend and destroy paths refuse it (`TestRedeployRequiredIsOnlyAPermanentHostedStopOrStartOutcome`), and both app vectors pass (`TestPreviewHostedLifecycleResultEventAcceptsTheAppRedeployRequiredResults`). |
| REQ-12 | implemented | Replay runs before admission (`preview_hosted_lifecycle_command.go:29-35,169-186`): a digest mismatch gives `command_conflict`, and retryable outcomes are not journalled (`:145`). A stop of a stopped host succeeds in the precheck without a controller call (`precheck.go:69-74`). A start of a running host re-probes. Tests: `TestHostedStopAndStartIdempotency` (one apply, stored result equals the published event, conflict, stop of stopped with zero applies, retryable not journalled and run state unchanged) and `TestStartOfARunningPreviewReprobesWithFreshChecks`. |
| REQ-13 | implemented | Registry: `preview_host_start.go`. The start holds `previewHostMu` only to admit and register, and again to finish (`preview_hosted_start_command.go`). It closes `settled` before it takes the lock again, so a destroy that waits on `settled` while holding the lock (`preview_hosted_lifecycle_command.go:84-92`) cannot deadlock. Emergency stop and expiry cancel inside `markPreviewHostsDestroyingLocked`, and `finishPreviewHostDestroy` waits for `settled` without the lock before `Recover`. A cancelled start reports uncertain `controller_timeout` and makes no host update. Lock order is `previewHostReapMu` then `previewHostMu`, and the start never takes `previewHostReapMu`. A stop, extend or second start during a start gets `transient_resource_conflict`, even when the host is already stopped. Tests: `preview_hosted_start_concurrency_test.go` covers (a) to (e). It checks a bound under 1 s for (a), the order apply, then cancel, then teardown, and that a cancelled start never publishes a success. The `-race` run is listed under "Commands run by the reviewer". |
| REQ-14 | implemented | `docker.go` `extend` now requires only an owned app container in any state, through `ownedContainer`. Extend's host update leaves `run_state` as it was (an empty `RunState` means unchanged), and the tunnel still refuses the host. Tests: `TestExtendIsIdempotentAndAllowsAStoppedApp` covers a stopped app (extended, not started), a foreign-labelled app and a missing app (`resource_not_found`). `TestHostedExtendAndDestroyOfStoppedPreview` covers extend keeping `stopped`, destroy and expiry. Real Docker: extend while stopped leaves the app `exited`; destroy of a stopped preview leaves nothing labelled and no preview directory; `TestRealDockerRecoverRemovesAStoppedPreview` covers the expiry and reaper teardown. |
| REQ-15 | partial | A Docker CLI failure gives retryable `controller_unavailable` and the run state is unchanged. A partial stop is retryable, and the retried stop finishes. A missing container gives `resource_not_found` and marks the host `uncertain`, which expiry then cleans. A late answer is clamped. Tests: `TestStopAndStartDockerFailuresAreRetryableAndARetriedStopFinishes`, `TestStopCancelledWhileStoppingIsUncertain`, `TestHostedStopAndStartFailureAndRecovery`. Not met: the scenario "runner restart in the middle of a start (journal says `running`, containers partly started)" cannot happen with I-S2-04, because a start from `stopped` keeps the journal at `stopped` until the final update. The test seeds both run states by hand instead of interrupting a start. A start that has run `docker start` and then fails, is cancelled before the app start, or is interrupted leaves `stopped` with running containers, and the next stop is answered without Docker (F-01). The execution note "the existing `Recover` path removes the preview" is also inaccurate: startup reconcile (`preview_hosting_runtime.go:414-425`) keeps a deployed, unexpired row and never calls `Recover` for it, which is what the test asserts. |
| REQ-16 | implemented | `ownedContainer` (`docker_run_state.go:33-45`) requires `com.ourplatform.preview-host == RunnerID` and `preview-id == PreviewID`. Names are derived from `ResourcePrefix` and the plan's service names, which are bounded by the plan validation. `docker stop` and `docker start` receive only the inspected id, which must match `^[0-9a-f]{12,64}$` (`docker_cli_run_state.go:67-85`), with the inspection in JSON array form (I-S2-01). The new code writes no log line. Results carry only check ids, status and times, and engine errors map to codes. Tests: `TestStopAndStartNeverTouchAForeignOrMissingContainer`, `TestStopAndStartOnlyEverAddressContainersByTheirInspectedID`, `TestDockerCLIStopAndStartUseOnlyTheContainerID`, `TestDockerCLIInspectContainer`. Real Docker: `TestRealDockerStopAndStartNeverTouchAForeignContainer` (the foreign container stays running with the same id) and the before and after `CapDrop`, `CapAdd`, `SecurityOpt`, `ReadonlyRootfs`, `PidsLimit`, `Tmpfs`, `Mounts` and networks snapshot. |

### Blocking finding

- **F-01 (REQ-15, D-07, REQ-07).** The journal can say `stopped` while containers are running, and a stop then frees nothing.
  - Cause: `startHostedPreview` writes `run_state running` only in the final host update, and only when the controller returns a `RunState`. `startPreview` returns `RunState` only after the app container start (`docker_run_state.go:117-130`).
  - When it happens: a start of a stopped preview whose `docker start` succeeded on the gateway (or on some services) and then fails. This covers three cases:
    - a later container start is retryable: the result is not journalled and no run-state update is made;
    - the start is cancelled before the app start (lease deadline or shutdown): the result is journalled as uncertain with no update;
    - the runner dies during the services or health phase.
  - The test asserts the defect: `TestStopAndStartDockerFailuresAreRetryableAndARetriedStopFinishes` (`docker_run_state_test.go:414-416`) requires `RunState == ""` after the gateway and `svc-db` were started.
  - Effect: the host stays `deployed` with `run_state stopped` while containers run.
    - The person's next stop is answered `succeeded {kind:"stopped"}` by `hostedPreviewRunStatePrecheck` without any Docker call (REQ-12). CPU and memory are not freed until expiry, which contradicts the user outcome and REQ-07.
    - REQ-15's restart scenario ("journal says `running`, containers partly started") never arises.
    - The tunnel fails closed, so nothing is exposed; the failure is in resource release and truthfulness, not in access.
  - Required correction: the journal must never say `stopped` once a start may have touched a container.
    - Recommended: write `run_state running` under `previewHostMu` at start admission, in the same critical section that registers the in-flight start, before `previewHostMu` is released. This is the D-07 intent, moved earlier.
    - Have the controller report that it issued no `docker start`. Examples: a plan or inspect failure, `resource_not_found`, or a retryable failure before the gateway start. In those cases, restore the previous `run_state` in the finish step, also for retryable outcomes, as a host update without journalling the result. REQ-15 "leaves `run_state` unchanged" then still holds whenever Docker was not touched.
    - Alternative: on every outcome after the first successful `StartContainer`, return `RunState running` and apply it even for retryable results. This does not cover a runner crash, so it must be combined with the admission write.
    - Either way, update D-07 and I-S2-04 to describe the chosen order.
  - Verification scenarios:
    1. The fake engine fails `start <svc-cache>` after the gateway and `svc-db` started. The host is then `run_state running`, and a following stop reaches the controller and stops only the running containers.
    2. A start blocked in its health window is abandoned. Build a new `Daemon` on the same journal file, or read the row while the start is blocked: the row says `running`. A stop then stops the containers, and a start re-probes.
    3. An inspect failure, an absent plan, or a foreign or missing container leaves the run state exactly as before.
    4. A cancelled start superseded by destroy, emergency stop or expiry still ends `destroyed` and publishes no `succeeded` result.
    5. Rerun `-race` through `heavy`.

### D-07 judgement

As shipped, I-S2-04 is not an acceptable refinement. Delaying `running` until the result is written has one real benefit: during the health window the tunnel does not route to an app that is not yet healthy. But the delay breaks the invariant that the stop short cut relies on: `stopped` in the journal implies that no preview container is running. A crash, cancel or retryable failure after the first `docker start` leaves running containers that a stop will not stop.

The opposite inconsistency is harmless: the journal says `running` while the containers are stopped, which is also the OQ-05 reboot case. A stop then inspects, skips exited containers and succeeds, and the tunnel's connect simply fails. The safe direction is therefore to record `running` before the first `docker start`. The tunnel routing a starting preview is the same exposure D-07 already accepted.

After F-01 is fixed, the record should say:
- `run_state` becomes `running` before the start touches any container.
- It is restored only when the controller proves that it issued no `docker start`.
- The final update with the result leaves it `running` whatever the checks show.
- Startup reconcile keeps a deployed, unexpired row whatever its `run_state`. A stop or start after a runner restart is correct, because stop skips exited containers and start is a no-op on running ones.

### Non-blocking notes

- **N-S2-01 (D-13, S3).** S2 removed `TestApplyLifecycleRefusesStopAndStartWithoutTouchingContainers`. `Docker.ApplyLifecycle` now executes stop and start although `Capability()` still does not advertise them (I-S2-14), so the interim refusal that D-13 promised until S3 no longer exists. No release is planned between S2 and S3, and the app never sends unadvertised actions, so this does not block S2.
  - Amend D-13 to say that the interim refusal ends with S2.
  - S3 REQ-18 must refuse unadvertised stop and start with `policy_denied` before `hostedPreviewLifecyclePrecheck`, which also resolves N-03.
- **N-S2-02 (I-S2-07 wording).** A stop that hits its own `TeardownTimeout` while the command context is still live returns retryable `controller_unavailable`, because `engineFailure` reads the parent context. Only a cancelled command context gives uncertain `controller_timeout`. This is acceptable, because the retry finishes the stop. The record should say so.
- **N-S2-03 (verification plan).** The verification plan lists REQ-10 under real Docker, but no real Docker test covers a failing check or an app that exits immediately. The fake engine covers the logic. Add a real case when convenient, for example an app `Start` that exits, expecting every check `failed` and nothing removed, or narrow the plan row.
- **N-S2-04 (uncertain stop).** A stop clamped to the lease (uncertain `controller_timeout`) makes no run-state update, so the journal can say `running` while the containers are stopped. This is the harmless direction: the next stop or start corrects it, and the tunnel's connect fails. No change is needed.
- **N-S2-05 (record accuracy).**
  - The REQ-15 execution note "the existing `Recover` path removes the preview" does not match the code or its test; replace it with the startup-reconcile behaviour described above.
  - The `I-S2-01` inspect format in the record (`.State.Status`) differs from the code, which uses `.State.Running`.

### Pins and inputs

- `sha256sum api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` gives `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08`.
- App `git show origin/main:src/server/previews/hosting/test-support/hosted-preview-stop-start-v1-vectors.json | sha256sum` gives the same value. The last commit touching the file is `53c4e6a79`.
- The test pin in `hosted_preview_stop_start_vectors_test.go:16` matches.
- `Docker.Capability()` still lists only deploy, extend, destroy and observe.

### Commands run by the reviewer

| Command | Outcome |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `sh scripts/check.sh format names vet` | format, names and vet pass |
| `sha256sum` of the runner copy, and `git show origin/main:… \| sha256sum` in the app repository | both `ee8eebf8…dc08` |
| `go test -count=1 ./...` | exit 0; every package `ok` or `[no test files]`, no FAIL line |
| `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/ ./internal/validation/ ./api/...` | waited for another worktree's heavy run, then all four packages `ok`, no data race (daemon 322.6s, previewhost 4.0s, validation 2.0s, v1 6.9s) |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(StopStart\|Recover\|StopAndStart)' ./internal/previewhost/` | all 3 PASS, `ok` in 38.312s; the gateway host port changed from 32798 before the stop to 32799 after the start, and the gateway answered 200 afterwards |

## S2 repair 1

Implementer: Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, 9 December 2026. Repair attempt 1, directed at F-01 and the record notes N-S2-01, N-S2-02 and N-S2-05. Changes remain uncommitted on `feat/runner-15r` over `7272dca`. Stop and start are still not advertised (S3).

### Changes

- `internal/previewhost/controller.go`: `LifecycleResult.NoStartIssued`. The controller sets it when it proves it issued no `docker start`. The zero value means a start may have been issued, so a controller that does not set it fails safe toward `running`.
- `internal/previewhost/docker_run_state.go`: `startPreview` sets `NoStartIssued` on every `restartTargets` failure: plan unreadable (`redeploy_required`), inspect failure (retryable or uncertain), and foreign or missing container (`resource_not_found`). From the gateway `docker start` onwards, every failure returns `RunState running`. This includes a failure of the gateway start itself, because the command may have reached Docker.
- `internal/daemon/preview_hosted_start_command.go`:
  - `startHostedPreview` writes `run_state running` at admission, under `previewHostMu`, before it registers the in-flight start (`markPreviewHostRunningLocked`; it writes nothing if the row is already `running`). A journal error rejects the command with `internal_rejection` before any controller call.
  - After the controller returns, a start that was cancelled by destroy, emergency stop or expiry keeps its old path: uncertain `controller_timeout` and no host update.
  - Otherwise `startedRunState` picks the run state: the admission value when `NoStartIssued` is set and the outcome is not `succeeded`, and `running` in every other case.
  - A retryable outcome that must restore the run state writes a host update without journalling the result.
- `internal/daemon/preview_hosted_lifecycle_precheck.go`: the `resource_not_found` host update (`uncertain`) now also carries the chosen run state, so a start refused on a foreign or missing container keeps its previous run state.
- Tests:
  - `internal/previewhost/docker_run_state_test.go`, updated:
    - `TestStopAndStartDockerFailuresAreRetryableAndARetriedStopFinishes` now expects `RunState running` and no `NoStartIssued` after `svc-cache` fails following the gateway and `svc-db` starts. A following stop then stops exactly `svc-db` and the gateway.
    - The inspect-failure, redeploy and foreign-or-missing tests now assert `NoStartIssued` for start.
  - `internal/previewhost/docker_run_state_test.go`, new: `TestStartReportsNoStartIssuedOnlyBeforeAnyContainerStart`, where an inspect failure sets the flag and a failed gateway start gives `running`.
  - `internal/daemon/preview_hosted_stop_start_command_test.go`: the retryable idempotency subtest now has its start controller result set `NoStartIssued`, so the run state stays unchanged.
  - `internal/daemon/preview_hosted_start_run_state_test.go` (new), with three tests:
    - `TestStartMarksRunningBeforeTheControllerTouchesAContainer`: the row says `running` while a start is blocked. A new `Daemon` on the same journal, standing in for a restarted runner, keeps the row through startup reconcile. Its stop reaches the controller and ends `stopped`, and its start re-probes and succeeds.
    - `TestStartRestoresTheRunStateOnlyWhenNoDockerStartWasIssued`: a table over the outcomes. Inspect retryable, `redeploy_required` and `resource_not_found` (which also marks the host `uncertain`) restore `stopped`. Retryable or uncertain after a docker start stays `running`, and so does a `succeeded` result that wrongly sets the flag. Each row also checks whether the result was journalled.
    - `TestStopAfterARetryableStartReachesTheController`.

### Decisions

- **I-R1-01** `NoStartIssued` is a positive proof from the controller, and its zero value means "may have started". A failed gateway `docker start` counts as issued, because the command may have reached Docker. This follows the reviewer's guidance that the harmless inconsistency is `running` while containers are stopped.
- **I-R1-02** The admission write happens before `registerPreviewHostStartLocked`, in the same `previewHostMu` critical section, so no other path can observe a registered start on a `stopped` row. Because the write happens only when the row is not already `running`, a re-probe of a running preview touches the journal only at finish.
- **I-R1-03** A cancelled start (destroy, emergency stop, expiry) still writes no host update, even if the controller set `NoStartIssued`, because the destroy owns the row. The restore runs only on the non-cancelled path, with the admission-time `host.State`. Every path that could change that state cancels the start first.
- **I-R1-04** For a retryable outcome the restore is a separate `UpdatePreviewHost`, because retryable results are not journalled (I-S2-05). For a journalled outcome it travels in the single `RecordPreviewHostedLifecycleResult` update.
- **I-R1-05** The tunnel routes a preview while it is starting, because the row says `running` from admission. The reviewer's D-07 judgement accepts this exposure; the edge connect simply fails until the gateway is up.

### Record fixes

- D-07 and I-S2-04 now describe the repaired order, the restore rule, the final update and the startup reconcile behaviour (F-01).
- D-13 says S2 runs stop and start in `ApplyLifecycle` while they are not advertised, and that S3 REQ-18 refuses unadvertised actions before the precheck, which resolves N-03 (N-S2-01).
- I-S2-07 distinguishes a teardown timeout (retryable `controller_unavailable`) from a cancelled command context (uncertain `controller_timeout`) (N-S2-02).
- The REQ-15 execution note no longer says `Recover` removes the preview. I-S2-01 shows the real format, `[{{json .Id}},{{json .Config.Labels}},{{json .State.Running}}]` (N-S2-05).
- Two notes stay open:
  - N-S2-03: there is no real Docker case for a failing check or an app that exits immediately;
  - N-S2-04: an uncertain stop leaves `running`, which is the harmless direction.

### Test evidence

Red first: after adding only the `NoStartIssued` field, the four previewhost tests failed. They were the redeploy, foreign-or-missing, Docker-failures and new `NoStartIssued` tests, all because the flag was false or the run state was `""` after a partial start. The three new daemon tests also failed: the row said `stopped` during the blocked start and after a retryable start, and the stop was answered without reaching the controller (log `[apply start preview-1]` only). All were green after the change.

| Check | Outcome |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `sh scripts/check.sh format names vet` | format, names and vet pass; `gofmt -l .` empty |
| `go test -count=1 ./...` | exit 0, no FAIL line |
| `~/.local/bin/heavy go test -race -count=1 ./api/... ./internal/validation/ ./internal/journal/ ./internal/previewhost/ ./internal/daemon/` | exit 0, no data race; v1 7.049s, validation 2.177s, journal 4.992s, previewhost 4.028s, daemon 304.337s |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(StopStart\|Recover\|StopAndStart)' ./internal/previewhost/` | all 3 PASS, `ok` in 38.474s; gateway host port 32801 before the stop and 32802 after the start. Afterwards `docker ps -a` lists 0 `our-preview-` containers, and 0 images carry `com.ourplatform.test-image=runner-15r` |

### Candidate coverage for the review's verification scenarios

1. Partial start then stop:
   - previewhost `TestStopAndStartDockerFailuresAreRetryableAndARetriedStopFinishes`: `svc-cache` fails, the run state is `running`, and the stop stops `svc-db` and the gateway;
   - daemon `TestStopAfterARetryableStartReachesTheController` and the "retryable after a docker start stays running" row.
2. Blocked start and restart: `TestStartMarksRunningBeforeTheControllerTouchesAContainer`.
3. No docker start leaves the run state unchanged:
   - `TestStartRestoresTheRunStateOnlyWhenNoDockerStartWasIssued` (inspect, plan, foreign or missing);
   - `TestStartReportsNoStartIssuedOnlyBeforeAnyContainerStart` and the updated previewhost refusal tests.
4. Cancelled start superseded by destroy, emergency stop or expiry: `TestEmergencyStopCancelsAnInFlightStartAndDestroys`, `TestExpiryCancelsAnInFlightStartAndWaitsBeforeTeardown` and `TestHostedDestroyCancelsAnInFlightStartAndProceeds`. They now start from a row marked `running` at admission. They still end `destroying` and then `destroyed`, or `destroyed`, and publish only uncertain `controller_timeout` for the start.
5. `-race` through `heavy`: see above.

## S2 re-review

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent (fresh; did not write the code or the first S2 review), 9 December 2026. Reviewed the uncommitted diff and untracked files on `feat/runner-15r` over `7272dca` against the full S2 contract (REQ-07 to REQ-16, D-01 to D-18), the "S2 review" finding F-01 and notes N-S2-01 to N-S2-05. The "S2 implementation" and "S2 repair 1" sections were read as claims and checked against code and tests. No product code was changed. No UI is in scope (runner only), so no prototype or browser check applies.

Verdict: **done**. All ten S2 IDs are `implemented`. F-01 is resolved. No blocking finding remains.

### Per-ID status

| ID | Status | Evidence |
| --- | --- | --- |
| REQ-07 | implemented | `internal/previewhost/docker_run_state.go:70-92`: `restartTargets` derives gateway, services in plan order and app; `stopPreview` walks them backward (app, services reversed, gateway), skips exited containers, bounded by `TeardownTimeout`, returns `{kind:"stopped"}` and `RunState stopped`. Daemon: `preview_hosted_lifecycle_command.go:150-163` journals the result with the `stopped` host update (`preview_hosted_lifecycle_precheck.go` `hostedPreviewLifecycleHostUpdate`), then calls `resetPreviewTunnel`; binding and receipt digests set at `:118-123`. Tests: `TestStopStopsAppThenServicesInReverseThenGatewayAndKeepsEveryObject`, `TestStopSkipsContainersThatAreAlreadyStopped`, `TestHostedStopMarksStoppedClosesStreamsAndStartRoutesAgain`; real Docker `TestRealDockerStopStartKeepsEveryObjectAndState` PASS in this re-review. |
| REQ-08 | implemented | `internal/daemon/preview_tunnel.go:38` refuses `RunState == stopped` while the row stays; streams reset after the stop is journalled. `IngressAddress` re-reads the gateway port on each resolve. Tests: `preview_tunnel_test.go` stopped and running rows; `TestHostedStopMarksStoppedClosesStreamsAndStartRoutesAgain`. Real Docker in this re-review: gateway host port 32804 before stop, 32805 after start, test PASS (gateway answers after start). |
| REQ-09 | implemented | `docker_run_state.go:94-134`: gateway, each service then `waitForService` under the services phase timeout, then app; `startChecks` (`:149-189`) sorts by id, one entry per plan check, millisecond times, unprobed checks `failed` at the give-up time, window ends 2 s before the deadline. Only `StartContainer(id)`; no create. Tests: `TestStartStartsGatewayServicesThenAppAndReportsSortedChecks`, `TestStartHealthWindowEndsBeforeTheCommandDeadline`, `TestStartDoesNotRefuseWhenAServiceStaysUnhealthy`; real Docker same ids, env digest, kept service file. |
| REQ-10 | implemented | A failing or unreachable check stays `failed`; result `succeeded`, `RunState running`, no teardown (`docker_run_state.go:123-133`). Tests: `TestStartReportsAFailingCheckAsFailedWithoutTearingDown`, `TestStartReportsEveryCheckFailedWhenTheAppIsDownOrUnreachable` (fake engine; N-S2-03 stays open). |
| REQ-11 | implemented | `preview_hosted_lifecycle_precheck.go:11-76` (state, binding, start expiry `policy_denied`, plan `redeploy_required`, all before any controller call); pause rule `daemon.go:1497` and `admitHostedPreviewLifecycleLocked:71` admit only hosted stop and destroy. `redeploy_required` validated only as a permanent hosted stop or start (`internal/validation/preview_hosted_run_state.go:20-29`). Tests: `TestHostedStopAndStartRefusals`, `TestHostedStopRunsWhilePausedAndStartIsRefused`, `TestStopAndStartWithoutAUsableRestartPlanRequireRedeploy`, `TestRedeployRequiredIsOnlyAPermanentHostedStopOrStartOutcome`, `TestPreviewHostedLifecycleResultEventAcceptsTheAppRedeployRequiredResults`. |
| REQ-12 | implemented | Replay before admission with digest check (`preview_hosted_lifecycle_command.go:29-35,169-186`); retryable not journalled (`:145`); stop of stopped answered in precheck (`precheck.go:69-74`), safe now that `stopped` implies no start was issued since the stop (F-01); start of running re-probes. Tests: `TestHostedStopAndStartIdempotency`, `TestStartOfARunningPreviewReprobesWithFreshChecks`. |
| REQ-13 | implemented | `preview_host_start.go` registry; `preview_hosted_start_command.go` holds `previewHostMu` only for admission (including the new run-state write) and finish; `settled` is closed before the lock is retaken, so destroy waiting under the lock (`preview_hosted_lifecycle_command.go:84-92`) cannot deadlock. `markPreviewHostsDestroyingLocked` cancels before the in-flight check (`preview_hosting_runtime.go:250-253`); `finishPreviewHostDestroy` awaits `settled` before `Recover` (`:384`). Cancelled start publishes uncertain `controller_timeout` and no host update. Tests (a)-(e) in `preview_hosted_start_concurrency_test.go`, now starting from a row marked `running` at admission; `-race` PASS in this re-review. |
| REQ-14 | implemented | `docker.go` `extend` uses `ownedContainer` (any state); extend's host update leaves `run_state`. Tests: `TestExtendIsIdempotentAndAllowsAStoppedApp`, `TestHostedExtendAndDestroyOfStoppedPreview`; real Docker `TestRealDockerRecoverRemovesAStoppedPreview` PASS and extend/destroy of a stopped preview inside `TestRealDockerStopStartKeepsEveryObjectAndState`. |
| REQ-15 | implemented | F-01 repair verified (see below). Docker unavailable before any start (inspect) is retryable and restores the previous run state with an unjournalled host update; after a `docker start` it is retryable and stays `running` (the D-07 refinement, the safe direction). Partial stop retryable and the retry finishes. Missing container on start: `resource_not_found`, host `uncertain`, run state restored. Runner restart mid-start: the row says `running` from admission; startup reconcile (`preview_hosting_runtime.go:414-425`) keeps the deployed, unexpired row (it is not passed to `Recover`), and the next stop and start work. Late answers clamped (`preview_hosted_lifecycle_command.go:112-117`). Tests: `TestStopAndStartDockerFailuresAreRetryableAndARetriedStopFinishes`, `TestStartReportsNoStartIssuedOnlyBeforeAnyContainerStart`, `TestStartMarksRunningBeforeTheControllerTouchesAContainer`, `TestStartRestoresTheRunStateOnlyWhenNoDockerStartWasIssued`, `TestStopAfterARetryableStartReachesTheController`, `TestHostedStopAndStartFailureAndRecovery`. The contract's "recovered by the existing `Recover` path" is satisfied by the existing startup reconcile path, which keeps the row; this matches the first review's D-07 judgement. |
| REQ-16 | implemented | `ownedContainer` (`docker_run_state.go:33-45`) checks both labels; names come from `ResourcePrefix` and plan-validated service names; `docker stop`/`docker start` take only the inspected id matching `dockerContainerIDPattern` (`docker_cli_run_state.go:67-85`); inspect is JSON-array formatted. No logger call in `docker_run_state.go`, `docker_cli_run_state.go`, `preview_hosted_start_command.go`, `preview_host_start.go` or `preview_hosted_lifecycle_precheck.go`; the `waitForService` output buffer is discarded. Results carry only check id, status and time. Tests: `TestStopAndStartNeverTouchAForeignOrMissingContainer`, `TestStopAndStartOnlyEverAddressContainersByTheirInspectedID`, `TestDockerCLIStopAndStartUseOnlyTheContainerID`; real Docker `TestRealDockerStopAndStartNeverTouchAForeignContainer` and the before/after security snapshot PASS. |

### F-01 verification

- Admission write: `startHostedPreview` (`preview_hosted_start_command.go:16-33`) calls `markPreviewHostRunningLocked` under `previewHostMu`, after admission and before `registerPreviewHostStartLocked` and before the lock is released, so no `docker start` precedes it. A journal error returns `internal_rejection` with nothing registered and no controller call; the lock is released on that path.
- Restore rule: `startedRunState` (`:65-70`) returns the admission value only when `NoStartIssued` and the outcome is not `succeeded`. `startPreview` sets `NoStartIssued` only on `restartTargets` failures (plan, inspect, foreign or missing), all before the first `StartContainer`. A failed gateway `StartContainer` returns `RunState running` without the flag (`docker_run_state.go:99-105`), so it counts as possibly issued.
- Scenario 1 (failure after gateway and `svc-db` started): previewhost test expects `RunState running`, no flag, and a following stop stops `svc-db` and the gateway; daemon `TestStopAfterARetryableStartReachesTheController` proves the next stop reaches the controller.
- Scenario 2 (blocked start, new `Daemon` on the same journal): `TestStartMarksRunningBeforeTheControllerTouchesAContainer` reads `running` during the block and after `reconcilePreviewHostsAtStartup`, then stop reaches the controller and start re-probes.
- Scenario 3 (inspect failure, missing plan, foreign or missing container): table rows restore `stopped`; the retryable row is not journalled; `resource_not_found` marks `uncertain` with the restored run state (`hostedPreviewLifecycleHostUpdate` now carries `runState` for that case).
- Scenario 4 (cancel by destroy, emergency stop, expiry): the cancelled path replaces the result with uncertain `controller_timeout` and a `LifecycleResult` whose `RunState` is empty, so `hostedPreviewLifecycleHostUpdate` returns nil and the destroy owns the row; tests assert `destroying`/`destroyed` and no `succeeded`.
- Regression checks: lock order unchanged (`previewHostReapMu` then `previewHostMu`; the start never takes the reap lock, and the admission write is a plain journal call under the lock like every other host update). The retryable restore uses the admission `host.State` (`deployed`); every path that changes the state of a deployed host with an in-flight start cancels the start first (`markPreviewHostsDestroyingLocked`, hosted destroy), and a cancelled start skips the restore. Replay and `command_conflict` run before admission and are unchanged. Clamped or invalid start results still carry the chosen run state in the single journalled update.

### Record accuracy

- D-07 and I-S2-04 match the code (admission write, restore only on `NoStartIssued`, retryable restore unjournalled, cancelled start makes no update, startup reconcile keeps the row).
- D-13 (N-S2-01) matches: `Docker.ApplyLifecycle` dispatches stop and start (`docker.go:490-493`) while `Capability()` still lists deploy, extend, destroy, observe (`TestCapability`, `TestCapabilityDoesNotAdvertiseStopOrStartYet`).
- I-S2-07 (N-S2-02) matches for `docker stop` failures (`engineFailure(ctx)` reads the parent context). See N-RR-01 for the inspect step.
- N-S2-05: the REQ-15 execution note now describes startup reconcile; I-S2-01 shows `.State.Running`, as in `docker_cli_run_state.go:28`.

### Non-blocking notes

- **N-RR-01 (I-S2-07 precision).** In `stopPreview` the inspect step runs under `stopCtx` (teardown timeout) and `ownedContainer` calls `engineFailure(stopCtx)`, so an inspect that hits the teardown timeout gives uncertain `controller_timeout`, not retryable. Harmless: no run-state update follows (N-S2-04 direction) and a new stop corrects it. A one-line record or code alignment is optional in S3.
- **N-RR-02 (coverage).** The admission journal-error branch of `startHostedPreview` (`internal_rejection`) has no test. The branch is trivial and releases the lock; add a test when convenient.
- **N-S2-03** stays open (no real Docker case for a failing check or an app that exits immediately).

### Pins and inputs

- `sha256sum api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` and the app `git show origin/main:src/server/previews/hosting/test-support/hosted-preview-stop-start-v1-vectors.json | sha256sum` both give `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08`; the test pin at `hosted_preview_stop_start_vectors_test.go:16` matches.

### Commands run by the reviewer

| Command | Outcome |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `sh scripts/check.sh format names vet` | format, names, vet pass, exit 0 |
| `go test -count=1 ./...` | exit 0, no FAIL line |
| `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/` | waited for another worktree's heavy run, then daemon `ok` 303.917s, previewhost `ok` 4.011s, no data race |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(StopStart\|Recover\|StopAndStart)' ./internal/previewhost/` | all 3 PASS (30.01s, 12.69s, 1.15s), `ok` 43.857s; gateway host port 32804 before stop, 32805 after start |
| `docker ps -a --filter name=our-preview-`, `docker images --filter label=com.ourplatform.test-image=runner-15r` | 0 containers, 0 images left |

## S3 implementation

Implementer: Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, 9 December 2026. Baseline HEAD `1f59c40` (S2) on `7272dca` (S1), on the 16-R tip `bba1494` (not rebased, by coordinator instruction). Changes are uncommitted.

### Execution notes

- REQ-17: `Docker.Capability()` now lists `deploy, extend, destroy, observe, stop, start`. The S2 test that pinned "not yet advertised" is replaced by one that pins each action exactly once.
- REQ-18: `admitHostedPreviewLifecycleLocked` refuses a `stop` or `start` the validated capability does not advertise with permanent `policy_denied`, right after the pause and lease checks and before the journal host lookup and `hostedPreviewLifecyclePrecheck`. This settles N-03 and N-S2-01: an unadvertised action never yields `redeploy_required`, a run-state refusal or a controller call.
- REQ-19: operator docs, security notes, configuration note, testing notes, CHANGELOG `## v0.5.5`, version bump to `0.5.5`, and `docs/development/release-0.5.5.md`.
- Coordinator scope additions (recorded as part of S3):
  - N-S2-03: two real Docker tests, a start whose checks partly fail (one check 404, one service whose health never passes) and a start whose app exits at once. Both expect `succeeded`, `RunState running`, the failed checks reported and nothing torn down.
  - N-RR-02: a unit test for the start admission journal error.
- N-RR-01 stays a recorded note (release doc "Known issues"). OQ-05 stays a 0.5.6 follow-up.

### Implementation decisions

- **Only stop and start are gated.** Extend and destroy are never refused by the advertisement gate: destroy and expiry must always win. Deploy and observe keep their existing paths.
- **The gate reads `previewHostingCapability()`**, the validated capability that the signed manifest publishes, not the raw controller list, so the runner refuses exactly what it does not advertise. Without preview hosting the capability is nil and both actions are refused.
- **Placed after pause and lease.** A paused runner still answers with its own rule (`runner_paused` for start, stop allowed), and a lease mismatch keeps its own refusal. The refusal is a permanent result, journalled like every other permanent lifecycle result, so a replay returns the same outcome.
- **Fake controller default.** `fakePreviewHostController.Capability()` now advertises stop and start, mirroring the real Docker controller, so S2 daemon tests keep reaching the controller. The unadvertised case uses an explicit stub capability without them.
- **N-RR-02 test passed on first run.** It pins existing behaviour (S2 already releases the lock and registers nothing on that branch); a failure is injected with a SQLite trigger on `preview_hosts.run_state`, then dropped, and the same command then succeeds.
- **Real Docker failure tests** reuse the pinned busybox image, the `com.ourplatform.test-image=runner-15r` label for the built service image and `teardownDetached` cleanup. The exiting app is produced by a marker file written into the preview workspace after the stop, so the container keeps its original command and flags.

### Changed files

- `internal/previewhost/docker.go`: advertise stop and start.
- `internal/previewhost/docker_test.go`: `TestCapability` expects six actions; `TestCapabilityAdvertisesStopAndStartOnce` replaces the "not yet" test.
- `internal/previewhost/docker_real_start_failure_test.go` (new): `TestRealDockerStopStartReportsFailedChecksWithoutTearingDown`, `TestRealDockerStopStartWithAnAppThatExitsReportsEveryCheckFailed`.
- `internal/daemon/preview_hosted_lifecycle_command.go`: advertisement gate and `hostedPreviewLifecycleActionAdvertised`.
- `internal/daemon/preview_deploy_command_test.go`: fake controller default capability.
- `internal/daemon/preview_hosted_stop_start_capability_test.go` (new): signed manifest tests and the unadvertised refusal matrix.
- `internal/daemon/preview_hosted_start_admission_error_test.go` (new): N-RR-02.
- `internal/daemon/daemon.go`, `packaging/release-version`: `0.5.5`.
- `CHANGELOG.md`: `## v0.5.5`.
- `docs/operations.md`, `docs/security.md`, `docs/configuration.md`, `docs/TESTING.md`: stop and start sections.
- `docs/development/release-0.5.5.md` (new), `docs/development/runner-15r.md` (this record).

### Test evidence

Red before the change:

- previewhost: `TestCapability` and `TestCapabilityAdvertisesStopAndStartOnce` failed (stop advertised 0 times).
- daemon: `TestSignedManifestAdvertisesStopAndStartFromTheDockerController` failed (4 actions); `TestUnadvertisedStopAndStartArePolicyDeniedBeforeThePrecheck` failed with `resource_not_found`, `succeeded`, `resource_binding_mismatch`, `transient_resource_conflict` and `redeploy_required` instead of `policy_denied`.
- `TestSourceVersionIsTheDeclaredReleaseVersion` failed after `packaging/release-version` became `0.5.5` and before `daemon.Version` followed.

Green after the change:

| Command | Outcome |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `go test -count=1 ./...` | one failure outside this slice: `internal/browsermask` `TestValueRedactorIsLinearBeyondTheTextBound` (timing, "doubling the text took 52ms after 16ms") while another worktree's heavy integration run loaded the machine; the package is untouched by S3 and passed 3 of 3 reruns alone (`ok` about 0.61s each). Every other package `ok`. |
| `sh scripts/check.sh format names vet vuln sec` | exit 0; no vulnerabilities called; gofmt clean |
| `~/.local/bin/heavy go test -race -count=1 ./api/... ./internal/validation/ ./internal/previewhost/ ./internal/daemon/` | `api/runner/v1` ok 7.0s, `validation` ok 2.1s, `previewhost` ok 4.0s, `daemon` ok 322.8s; no data race |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(StopStart\|Recover\|StopAndStart)' ./internal/previewhost/` | all 5 PASS: failed checks 33.86s, exiting app 21.69s, keeps every object 27.53s (gateway port 32811 then 32812), recover 14.76s, foreign container 1.19s; `ok` 99.0s |
| `docker ps -a --filter name=our-preview-`, `docker images --filter label=com.ourplatform.test-image=runner-15r` | 0 containers, 0 images left |

`sh scripts/check.sh test` (full-tree `-race`) was not run; the race scope above is the one the brief names.

### Candidate coverage

| ID | Evidence |
| --- | --- |
| REQ-17 | `TestCapability`, `TestCapabilityAdvertisesStopAndStartOnce` (previewhost); `TestSignedManifestAdvertisesStopAndStartFromTheDockerController` decodes the signed, verified manifest and finds `deploy,extend,destroy,observe,stop,start`; `TestSignedManifestWithoutPreviewHostingAdvertisesNoLifecycleAction`. |
| REQ-18 | `TestUnadvertisedStopAndStartArePolicyDeniedBeforeThePrecheck`: both actions against running, stopped, absent, destroyed, failed, uncertain, destroying, deploying, expired, binding-mismatch and no-restart-plan hosts, each sent twice; always permanent `policy_denied`, zero controller calls, host and run state unchanged, no tunnel reset, result journalled. `TestAdvertisedStopAndStartStillReachTheController`; `TestUnadvertisedStopDoesNotBlockExtendOrDestroy`. |
| REQ-19 | `docs/operations.md#hosted-preview-stop-and-start`, `docs/security.md`, `docs/configuration.md`, `docs/TESTING.md`; `CHANGELOG.md` `## v0.5.5`; `packaging/release-version` and `daemon.Version` `0.5.5` (`TestSourceVersionIsTheDeclaredReleaseVersion`); `docs/development/release-0.5.5.md` with compatibility (app `53c4e6a79` first), checks and known issues. |
| N-S2-03 | `TestRealDockerStopStartReportsFailedChecksWithoutTearingDown`, `TestRealDockerStopStartWithAnAppThatExitsReportsEveryCheckFailed` (real Docker, through heavy). |
| N-RR-02 | `TestStartAdmissionJournalErrorRejectsWithoutRegisteringOrCallingTheController`. |

Open after S3: N-RR-01 (note), N-S2-04 (note), OQ-05 (0.5.6), V-LIVE (master, after install).

## S3 review

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent (fresh; did not write the code or any earlier review), 9 December 2026. Reviewed the uncommitted diff and the untracked files on `feat/runner-15r` over `1f59c40` against REQ-17 to REQ-19, D-01 to D-18, N-03, N-S2-01, N-S2-03, N-RR-01, N-RR-02 and N-S2-04. The "S3 implementation" section was read as a set of claims and checked against the code, the tests and fresh runs. No product code was changed. No UI is in scope (runner only), so no prototype or browser check applies.

Verdict: **done** for S3. Every in-scope ID is `implemented` and no blocking finding remains. RUNNER-15R is ready for release 0.5.5.

### Per-ID status

| ID | Verdict | Evidence |
| --- | --- | --- |
| REQ-17 | implemented | `docker.go:116-119`: `Capability()` lists `deploy, extend, destroy, observe, stop, start`. The daemon allow list (`preview_hosting_capability.go:10-17`) accepts them and refuses duplicates (`validPreviewHostingActions`). Tests: `TestCapability` (exact list) and `TestCapabilityAdvertisesStopAndStartOnce` (each action once, all unique). `TestSignedManifestAdvertisesStopAndStartFromTheDockerController` builds the real Docker controller through `newPreviewHostController`, publishes the manifest, verifies the ECDSA signature against the runner identity (`publishPreviewHostingManifestWith`), decodes the JSON and finds exactly `deploy,extend,destroy,observe,stop,start`. `TestSignedManifestWithoutPreviewHostingAdvertisesNoLifecycleAction` covers a runner without a controller (hosting off), whose manifest has no `preview_hosting` at all. |
| REQ-18 | implemented | `preview_hosted_lifecycle_command.go:64-70,88-92`: `hostedPreviewLifecycleActionAdvertised` reads the validated `previewHostingCapability()`, the same source as the signed manifest (`daemon.go:778`). Only stop and start are gated, so extend, destroy, deploy and observe always pass. The gate runs after the pause rule and the lease check, and before `PreviewHostByPreviewID` and `hostedPreviewLifecyclePrecheck`. It returns permanent `policy_denied` with `apply=false`, so `finishHostedPreviewLifecycleLocked` journals the result with no host update and no tunnel reset. Start reaches the gate through the same `admitHostedPreviewLifecycleLocked` (`preview_hosted_start_command.go:17`), before `markPreviewHostRunningLocked` and before any start is registered. Ordering is sensible: a paused runner still answers start with `runner_paused` and admits stop, and a lease mismatch keeps its ack rejection. `TestUnadvertisedStopAndStartArePolicyDeniedBeforeThePrecheck` runs 22 subtests (both actions × running, stopped, absent, destroyed, failed, uncertain, destroying, deploying, expired, binding mismatch, no restart plan), each sent twice (the second is a journal replay). Each gives permanent `policy_denied`, never `redeploy_required`, with zero controller calls, host state and run state unchanged, no tunnel reset, and the result journalled. Fake controller default: the default `fakePreviewHostController.Capability()` now advertises stop and start (`preview_deploy_command_test.go:44-51`), but the REQ-18 tests set an explicit capability without them (`capabilityWithoutStopAndStart`) through the `capability` field that `Capability()` returns first. Removing the gate would make the "running" and "stopped" subtests reach the controller and fail, so the default change hides no gap. `TestAdvertisedStopAndStartStillReachTheController` is the positive control. See N-S3-01 on extend. N-03 and N-S2-01 are resolved. |
| REQ-19 | implemented | Version: `packaging/release-version` and `daemon.Version` are `0.5.5` (`TestSourceVersionIsTheDeclaredReleaseVersion` passes). Every remaining `0.5.4` is intended: the history in `CHANGELOG.md` and `release-0.5.4.md`, and the "deployed by 0.5.4 or earlier" texts. No live version string still says 0.5.4. `CHANGELOG.md` `## v0.5.5` covers stop and start, run state, the restart plan, extend on a stopped preview, and cancellation by expiry, emergency stop and destroy. Its upgrade notes give `redeploy_required` and the app prerequisite: commit `53c4e6a79` (verified: on app `origin/main`). `docs/operations.md#hosted-preview-stop-and-start` was checked against the code: stop and start order, tunnel 503, paused rules, expiry `policy_denied` for start, run state at admission, restart plan, refusals (foreign or missing container → `resource_not_found` and `uncertain`, per `hostedPreviewLifecycleHostUpdate:104-106`), and the unadvertised `policy_denied`. Known limits are OQ-02, OQ-04 and OQ-05. `docs/security.md` matches D-15, D-16 and REQ-16. `docs/configuration.md` says there is no new key. `docs/TESTING.md` lists the five real Docker tests and the leftover checks. `release-0.5.5.md` is complete: app-first ordering; vector pin `ee8eebf8…dc08`; the journal migration only adds the `run_state` and `restart_plan` columns (no journal version gate exists, and 0.5.4's SQL names its columns explicitly, so the downgrade note holds); no new configuration key; the checks run; and known issues OQ-05 (0.5.6), N-RR-01, N-S2-04, OQ-02 and OQ-04. See N-S3-02 and N-S3-03. |
| N-S2-03 | implemented | `docker_real_start_failure_test.go`. `TestRealDockerStopStartReportsFailedChecksWithoutTearingDown` uses a restart plan with checks `root` (200) and `missing` (404) and a service health command that never passes. The result is `succeeded` / `started` / `RunState running`, with `missing` `failed` and `root` `passed`, sorted, and inside the time window. Every container is `running`, and containers, networks, volumes and the workspace are the same as before the stop. `TestRealDockerStopStartWithAnAppThatExitsReportsEveryCheckFailed`: the app exits with code 3 on start (marker file in the workspace, so the original command and flags are kept). The result is `succeeded` with every check `failed` and `RunState running`; the app container stays `exited`, the gateway and the service are `running`, and nothing is removed. Objects are listed by `PreviewLabels`. Cleanup uses `teardownDetached` and the labelled test image. The reviewer's run passed both; afterwards there were 0 `our-preview-` containers, networks and volumes and 0 runner-15r images. |
| N-RR-02 | implemented | `TestStartAdmissionJournalErrorRejectsWithoutRegisteringOrCallingTheController` injects a SQLite trigger failure on the `run_state` update at start admission (`markPreviewHostRunningLocked`). It checks: ack `internal_rejection`, 0 controller calls, no event, `previewHostMu` free (`TryLock`), no start registered, host still `deployed`/`stopped`, nothing journalled. With the trigger dropped, the same command then succeeds. Code: `preview_hosted_start_command.go:27-30` unlocks before returning. |
| S1/S2 regression | no regression | The full `go test -count=1 ./...` passes, including every S1 and S2 daemon, validation, journal, v1 vector and previewhost test. Race tests for daemon and previewhost pass. All S2 real Docker tests pass again: keeps every object, gateway port 32819 then 32820; recover of a stopped preview; foreign container. The vector pin is unchanged at `ee8eebf8…dc08`. |

### Findings

No blocking finding.

Non-blocking notes:

- **N-S3-01 (test name over-claims).** Verified-resolved: fixed in the [0.5.5 follow-up](#055-follow-up-n-s3-01-n-s3-03) and confirmed by the [0.5.5 follow-up review](#055-follow-up-review). `TestUnadvertisedStopDoesNotBlockExtendOrDestroy` sends only a destroy. Code alone shows that extend is never gated (`hostedPreviewLifecycleActionAdvertised` returns true for every action other than stop and start), but no test sends an extend with a capability that lacks stop and start. When convenient, add an extend case or rename the test.
- **N-S3-02 (unverifiable claim).** `release-0.5.5.md` says app commit `53c4e6a79` "is already live in production". The reviewer verified only that the commit is on app `origin/main`. Production state cannot be verified from the runner. The master should confirm it before installing 0.5.5, or the sentence should be softened.
- **N-S3-03 (doc precision).** Verified-resolved: fixed in the [0.5.5 follow-up](#055-follow-up-n-s3-01-n-s3-03) and confirmed by the [0.5.5 follow-up review](#055-follow-up-review); the code now matches the docs, and the rest of this note describes the behaviour before the fix. `docs/security.md` and `docs/operations.md` say an unadvertised stop or start is refused with `policy_denied`. That is true for a runner with preview hosting on. With hosting off there is no controller, and every hosted lifecycle command is acked `unsupported_command` (`preview_hosted_lifecycle_command.go:20-21`, existing behaviour). This is harmless, because such a runner advertises no `preview_hosting` at all.
- **N-S3-04 (test plan shape).** The failed-check real Docker test gives start a restart plan that differs from the deployed blueprint (an extra `missing` check and a service health command that never passes). This is valid because start reads only the persisted plan, but it is a synthetic plan rather than one produced by deploy.

### Pins and inputs

- `sha256sum api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` = `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08`. App `53c4e6a79` ("feat(previews): tell people to redeploy when a preview cannot stop or start") is contained in app `origin/main`.

### Commands run by the reviewer

| Command | Outcome |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `sh scripts/check.sh format names vet` | format, names and vet pass, exit 0 |
| `go test -count=1 ./...` | exit 0, no FAIL line; the browsermask timing test also passed this time |
| `go test -count=1 -v -run 'TestUnadvertised\|TestAdvertised\|TestSignedManifest\|TestStartAdmissionJournalError\|TestSourceVersion' ./...` and `-run TestCapability ./internal/previewhost/` | all PASS; 22 REQ-18 subtests |
| `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/` | waited for another worktree's heavy run; daemon `ok` 319.5s, previewhost `ok` 4.0s, no data race |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker' ./internal/previewhost/` | 7 PASS, 1 SKIP (`ClaudeSandboxReachesPreviewIngress` needs `JOB_IMAGE`): failed checks 29.92s, exiting app 22.01s, keeps every object 24.99s, recover 12.84s, foreign 1.17s, job network 8.45s, deploy and destroy 30.40s; `ok` 129.8s |
| `docker ps -a --filter name=our-preview-`, `docker network ls --filter name=our-preview-`, `docker images --filter label=com.ourplatform.test-image=runner-15r` | 0, 0, 0 left |

## 0.5.5 follow-up (N-S3-01, N-S3-03)

Implementer: Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, 9 December 2026. Baseline HEAD `d7fef46` (S3). Changes are uncommitted. Folded into 0.5.5 (not yet released).

### Changes

- N-S3-03: with preview hosting off (no controller), a hosted `stop` or `start` no longer gets the ack `unsupported_command`. It goes through the same path as with hosting on: message id check, idempotency key, journal replay, pause and lease rules, then the advertisement gate, which finds no capability and returns permanent `policy_denied`. The result is journalled under the idempotency key and published with the stable event id, so a resend replays the stored result. No controller call, no host or run state change, no tunnel reset. `docs/operations.md`, `docs/security.md` and `release-0.5.5.md` already say an unadvertised stop or start is refused with `policy_denied`; they now hold for hosting off too, so no wording changed.
- N-S3-01: `TestUnadvertisedStopDoesNotBlockExtendOrDestroy` is renamed `TestUnadvertisedStopAndStartDoNotBlockExtendOrDestroy` and now sends an `extend` and a `destroy`, each with a capability lacking stop and start, and checks the outcome is `succeeded` (not `policy_denied`) and that the controller log is exactly that one apply.

### Decisions

- **Narrow.** Only stop and start bypass the hosting-off `unsupported_command` ack, through `hostedPreviewLifecycleGatedByAdvertisement`, the same predicate the advertisement gate uses. Hosted `extend` and `destroy` with hosting off keep `unsupported_command` (pinned by a new test, and by the existing `TestHostedPreviewLifecycleRoutesToHostController/unsupported_without_host_controller`). No doc describes those, so nothing required widening.
- **Same order as hosting on.** A paused runner answers a hosting-off start with `runner_paused` and an expired lease with `lease_rejected`, exactly as with hosting on; the gate stays after those rules.
- **Replay check.** The event outbox does not republish an event id it already holds, so a replayed send yields no second sink event. The test therefore checks after each send: one published `policy_denied` event, a journalled result with the stable event id equal to the published event, and an identical journal row after the second send.

### Changed files

- `internal/daemon/preview_hosted_lifecycle_command.go`: hosting-off check lets stop and start through; `hostedPreviewLifecycleGatedByAdvertisement` shared with `hostedPreviewLifecycleActionAdvertised`.
- `internal/daemon/preview_hosted_stop_start_capability_test.go`: renamed and extended extend/destroy test; `TestStopAndStartArePolicyDeniedWithPreviewHostingOffOrUnadvertised`; `TestPreviewHostingOffStillRejectsOtherHostedActionsAsUnsupported`.
- `docs/development/runner-15r.md` (this record): this section; N-S3-01 and N-S3-03 marked resolved.

### Test evidence

Red before the change: `TestStopAndStartArePolicyDeniedWithPreviewHostingOffOrUnadvertised` failed its six hosting-off subtests (stop and start × running, stopped, absent) with `command rejected (unsupported_command)`; the six hosting-on subtests and both new extend/destroy and unsupported tests passed.

| Command | Outcome |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `go test -count=1 ./...` | 9464 passed in 69 packages, exit 0 (browsermask timing test passed) |
| `go test -count=1 -v -run 'TestUnadvertisedStopAndStartDoNotBlock\|TestStopAndStartArePolicyDeniedWithPreviewHosting\|TestPreviewHostingOffStillRejects\|TestUnadvertisedStopAndStartArePolicyDeniedBeforeThePrecheck\|TestHostedPreviewLifecycleRoutesToHostController' ./internal/daemon/` | 50 passed |
| `sh scripts/check.sh format names vet` | exit 0 |
| `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/` | waited for another worktree's heavy run; `ok` 309.8s, no data race |

### Candidate coverage

| ID | Evidence |
| --- | --- |
| N-S3-03 / REQ-18 | `TestStopAndStartArePolicyDeniedWithPreviewHostingOffOrUnadvertised`: hosting off and hosting on without stop and start, × stop and start, × running, stopped and absent hosts, each sent twice: permanent `policy_denied`, journalled with the stable event id, the replay leaves the journal row unchanged and publishes nothing new, zero controller applies, host and run state unchanged, no tunnel reset. `TestPreviewHostingOffStillRejectsOtherHostedActionsAsUnsupported` pins the narrow scope. |
| N-S3-01 | `TestUnadvertisedStopAndStartDoNotBlockExtendOrDestroy/extend` and `/destroy`. |

## 0.5.5 follow-up review

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent (fresh, did not write the code), 9 December 2026. Reviewed the uncommitted diff on `feat/runner-15r` over `d7fef46` (`internal/daemon/preview_hosted_lifecycle_command.go`, `internal/daemon/preview_hosted_stop_start_capability_test.go`, this record) against REQ-17, REQ-18, the S3 review notes, `docs/operations.md` and `docs/security.md` ("Hosted preview stop and start"), CHANGELOG v0.5.5 and `release-0.5.5.md`. No product code was changed. Runner only, so no prototype or browser check applies.

Verdict: **N-S3-03 verified-resolved, N-S3-01 verified-resolved.** No blocking or non-blocking finding. RUNNER-15R stays ready for release 0.5.5.

### N-S3-03 (hosting off): verified

- **Path.** `executeHostedPreviewLifecycle` (`preview_hosted_lifecycle_command.go:20`) now acks `unsupported_command` for a nil controller only when `hostedPreviewLifecycleGatedByAdvertisement` is false, so stop and start continue through the same steps as hosting on: message id validation, `previewLifecycleKeyStart`, `PreviewHostedLifecycleResultByKey` replay, then `admitHostedPreviewLifecycleLocked` (stop directly, start through `startHostedPreview`).
- **Gate with no controller.** `admitHostedPreviewLifecycleLocked` runs pause, then lease, then `hostedPreviewLifecycleActionAdvertised`, which calls `previewHostingCapability()`; that returns nil when `previewHostController == nil` (`preview_hosting_capability.go:48`), so the gate returns permanent `policy_denied` with `apply == false` before `PreviewHostByPreviewID`, the precheck, `cancelPreviewHostStartLocked` or the starting/in-flight checks. Pause and lease order matches hosting on.
- **No nil dereference.** With `apply == false` neither `ApplyLifecycle` call (`preview_hosted_lifecycle_command.go:53`, `preview_hosted_start_command.go:34`) nor `markPreviewHostRunningLocked`, `registerPreviewHostStartLocked` or `resetPreviewTunnel` is reached. `finishHostedPreviewLifecycleLocked` with `apply == false` builds no host update, so no run state change and no tunnel reset; it only journals the result and sends it under `previewLifecycleResultEventID(commandMessageID)`. `replayHostedPreviewLifecycle` uses only the journal and the event sender. Every other controller use stays guarded: `emergencyStopPreviewHosts`, `expirePreviewHosts`, `reapPreviewHosts`, `reconcilePreviewHostsAtStartup` and `previewHostExpiryLoop` return early on a nil controller (`preview_hosting_runtime.go:220, 270, 352, 415, 476`); `proveUncertainPreviewDeploys` and `finishPreviewHostDestroy` are reached only through those guarded callers; `recoverInterruptedPreviewDeploy` is on the deploy path, which keeps its own nil guard (`preview_deploy_command.go:55`). No new path reaches a nil `previewHostController`.
- **Journal and replay.** Permanent outcomes are journalled (only retryable ones are not), keyed by idempotency key with the operation digest, so a resend replays the stored event with its stable id and a changed operation gets `command_conflict`, as with hosting on.
- **Extend and destroy with hosting off** still ack `unsupported_command` with nothing journalled or published (`TestPreviewHostingOffStillRejectsOtherHostedActionsAsUnsupported`; `TestHostedPreviewLifecycleRoutesToHostController/unsupported_without_host_controller`).
- **Tests.** `TestStopAndStartArePolicyDeniedWithPreviewHostingOffOrUnadvertised` drives the full `executeCommand` dispatch for hosting off and hosting on without stop and start, × stop and start, × running, stopped and absent hosts, sending each command twice: one published permanent `policy_denied`, a journalled row with the stable event id equal to the published event, an unchanged row after the resend, zero controller applies, unchanged host state and run state, no tunnel reset. The resend check cannot by itself tell replay from re-execution (both converge on the same row and event id), but the code takes the replay branch on `found`, which the reviewer confirmed by reading.

### N-S3-01: verified

`TestUnadvertisedStopAndStartDoNotBlockExtendOrDestroy/extend` and `/destroy` use a capability without stop and start, assert outcome `succeeded` (not `policy_denied`) and that the controller log is exactly `apply <action> <preview>`. Both pass.

### Docs and regressions

- `docs/operations.md` ("A runner whose capability does not list `stop` or `start` refuses them with `policy_denied` before any of these checks"; "A paused runner refuses a start with `runner_paused`"), `docs/security.md` ("refuses a stop or start its signed capability does not advertise with `policy_denied` before it reads the preview's state") and `release-0.5.5.md` line 30 now hold for hosting off too: a runner without hosting has no capability, the refusal is `policy_denied`, and it comes before the host read and precheck. CHANGELOG v0.5.5 does not describe the refusal and needs no change.
- REQ-17 unchanged: a runner without hosting still advertises no `preview_hosting` (capability nil). REQ-18 holds for hosting on (`TestUnadvertisedStopAndStartArePolicyDeniedBeforeThePrecheck`, the hosting-on subtests) and now also for hosting off. `TestAdvertisedStopAndStartStillReachTheController` and the S1/S2 suites pass unchanged.

### Commands

| Command | Outcome |
| --- | --- |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `sh scripts/check.sh format names vet` | exit 0 |
| `go test -count=1 ./...` | exit 0, every package `ok` (browsermask timing test passed, no rerun needed) |
| `go test -count=1 -v -run 'TestUnadvertisedStopAndStartDoNotBlock\|TestStopAndStartArePolicyDeniedWithPreviewHosting\|TestPreviewHostingOffStillRejects\|TestUnadvertisedStopAndStartArePolicyDeniedBeforeThePrecheck\|TestHostedPreviewLifecycleRoutesToHostController\|TestAdvertisedStopAndStart' ./internal/daemon/` | 51 PASS lines, 0 FAIL |
| `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/` | waited for another worktree's heavy run; `ok` 335.7s, no data race |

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
