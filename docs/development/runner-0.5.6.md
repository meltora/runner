# RUNNER-0.5.6: reconcile hosted preview run state after a Docker host reboot

## Control

| Field | Value |
| --- | --- |
| ID | RUNNER-0.5.6 `runner-0.5.6` (follow-up OQ-05 of RUNNER-15R) |
| Kind | feature (runner slices S1, S3 and S2; S3 consumes a separate app slice that ships first) |
| Status | S1 done (2026-12-09). A fresh re-review after repair attempt 1 verified all sixteen S1 IDs implemented and F-01 and N-01 resolved; see "S1 re-review". OQ-01 to OQ-06 were answered on 2026-12-09 (source: master, relaying owner). S3 review_ready (2026-12-09): REQ-19 was re-planned from the app contract (app commit `a63496f43`, app record `docs/development/preview-run-state-report.md`) into REQ-19 to REQ-24 and implemented; see "S3 implementation". S3 done (2026-12-09): a fresh review verified REQ-19 to REQ-24 implemented, with no blocking finding; see "S3 review". S2 review_ready (2026-12-09): REQ-17 and REQ-18 implemented per D-01a; see "S2 implementation". S2 changes_requested (2026-12-09): a fresh review verified REQ-17 implemented and found REQ-18 partial (F-01 to F-05: a false upgrade note, incomplete rollback steps, stale v0.5.3 rollback wording, an incomplete vector pin table and off-by-one commit ranges); see "S2 review". S2 review_ready again (2026-12-09): directed repair 1 fixed F-01 to F-05 and N-S2-R2; REQ-18 is review_ready for a fresh re-review; see "S2 repair 1". S2 changes_requested again (2026-12-09): a fresh re-review verified F-01 to F-05 fixed and found REQ-18 still partial on one residual of the F-02 class (F-06: the rollback steps name only `runner.local.yaml`, but v0.5.2 also refuses the new keys in `/etc/meltora-runner/config.yaml`, which the packaged unit uses when no `runner.local.yaml` exists); see "S2 re-review 1". S2 planner_takeover then review_ready (2026-12-09): the planner fixed F-06 in all three rollback texts; see "S2 planner takeover". S2 done (2026-12-09): a fresh review of the takeover verified REQ-17 and REQ-18 implemented and F-06 fixed, with one non-blocking note N-S2-T1; see "S2 takeover review". All slices S1, S3 and S2 are done. Release 0.5.6 happens once, with S1, S3 and S2. |
| Order | S1 (runner), then the app run-state report slice (app repository, own record), then S3 (runner), then S2 (runner docs and release) |
| Risk | critical. The reconcile writes `run_state`, which the stop short cut trusts (D-07 of RUNNER-15R: a stop of a `stopped` row is answered without Docker). A wrong `stopped` while containers run would make a person's stop free nothing (the F-01 failure class). It runs concurrently with stop, start, destroy, expiry and emergency stop on untrusted customer containers, and it must never delay an emergency stop or start a container without a command. |
| Complexity | standard. One read-only observation on the existing Docker controller (inspect only, reusing `restartTargets` naming and `ownedContainer` label checks), one reconcile pass in the existing expiry loop, an optimistic commit under `previewHostMu`, no protocol change, no journal schema change, real Docker tests through `heavy`. |
| Parent scope | `docs/development/runner-15r.md` OQ-05 ("reconcile `run_state` in `Recover`; mark such hosts `stopped` so the app can start them"), D-07 as amended in repair 1, D-17 (OQ-05 approved as out of scope and the first 0.5.6 candidate), notes N-S2-04 and N-RR-01. `docs/development/release-0.5.5.md` "Known issues" first bullet. |
| Product sources | App `PRODUCT.md` through app record `docs/development/org-assistants-preview-leases.md` (D-03 guarded run state, edge refusal while not running, assistant leases with `startIfStopped`); customer-owned execution, expiry always wins, runner-reported data is untrusted (DAT-02). App ADRs `0027-independent-preview-observation.md`, `0050-runner-hosted-preview-controller.md`. |
| Planner | Opus 5.5 (`claude-opus-5-5`), `develop-planner` subagent, 9 December 2026 |
| Implementer | Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, S1, 9 December 2026; S3 (re-plan of REQ-19 and implementation), 9 December 2026; S2, 9 December 2026 |
| Reviewer | Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent, S1 review 9 December 2026 (changes_requested, F-01); S1 re-review 9 December 2026 (done); S3 review 9 December 2026 (done); S2 review 9 December 2026 (changes_requested); S2 re-review 1 9 December 2026 (changes_requested, F-06) |
| Repair attempt | S1: 1 (F-01, N-01; 9 December 2026). S2: 1 (F-01 to F-05, N-S2-R2; 9 December 2026) |
| Updated | 9 December 2026 |
| Baseline | Runner worktree `app-runner.worktrees/runner-056`, branch `feat/runner-0.5.6`, created on `d7fef46` (0.5.5 tip: "advertise hosted preview stop and start for 0.5.5"). A small 0.5.5 follow-up commit will land below this branch and it will be rebased; this record is the only file written so far. App repository read only: worktree `app/.worktrees/gitlab-integration` at `63e0d0baa`, app `origin/main` at `d7367940e` (no hosted preview change after `53c4e6a79`). |
| Release | 0.5.6, the first release since v0.5.2; 0.5.3, 0.5.4 and 0.5.5 are never tagged (D-01a). Release record `docs/development/release-0.5.6.md`. |

## Outcome and current gap

User outcome: after the machine that runs the runner's Docker restarts (host reboot or Docker daemon restart), the runner's own record of each hosted preview matches reality again without anyone touching it, nothing is started or destroyed on its own, and a person's next stop, start, extend or destroy behaves correctly. The app is told (OQ-01 = B, through the app slice and S3) and shows the preview as stopped with a notice, so the person (or an assistant lease) can start it with one action.

What happens today (0.5.5, verified in code at `d7fef46`):

- Preview containers are created with `docker run -d`, no `--rm` and no `--restart` flag (`internal/previewhost/docker_cli.go` `runArgs`, lines 417 to 470). Docker's default restart policy `no` applies, so after a host reboot, or a Docker daemon restart without `live-restore`, every preview container is `exited`. Containers, networks, named volumes and the workspace under `StateDir/previews/<hash>` survive; the app container's `/tmp` tmpfs does not (RUNNER-15R OQ-04).
- A runner restart alone leaves the containers running. Nothing in the runner records a boot id, Docker daemon start time or container `StartedAt`/`FinishedAt`; `InspectContainer` reads only `[{{json .Id}},{{json .Config.Labels}},{{json .State.Running}}]` (`docker_cli_run_state.go:28`).
- Startup reconcile (`reconcilePreviewHostsAtStartup`, `preview_hosting_runtime.go:414-425`) sweeps orphan resources, destroys `deploying` and expired rows, and proves `uncertain` deploys. It keeps every `deployed`, unexpired row with whatever `run_state` it has and never inspects its containers. The expiry loop (`previewHostExpiryLoop`, every 30 s) does the same minus the sweep.
- So after a reboot the journal says `deployed`/`running` while every container is exited. This is the "harmless direction" of D-07 (N-S2-04 is the same state after a clamped stop):
  - The tunnel resolver passes the run-state test, calls `IngressAddress`, whose `docker port` fails on an exited gateway, and answers `ResetNotFound` (`preview_tunnel.go:38-45`, `previewtunnel/session.go:486-490`). The same reset code a `stopped` row gets, so the edge outcome does not change.
  - A stop reaches the controller, inspects, skips every exited container and succeeds `{kind:"stopped"}` (`docker_run_state.go:77-80`).
  - A start issues `docker start` on every derived container whether or not it is running and re-probes (`docker_run_state.go:103-123`), so it would bring the preview back.
- The app is not told. The app's guard refuses any `runState` change outside an accepted stop or start result or the uncertain-deadline path (app record D-03), and its start policy blocks `start` while `runState` is `running` (`hosted-preview-lifecycle-blocked-reason.ts` `startReason` gives `preview_running`). A person must press Stop (which succeeds without freeing anything) and then Start. An assistant that acquires a lease sees `running` and gets a "ready" lease on a dead preview (`acquire-preview-lease.ts` `startPlan` starts only from `stopped`).

What the protocol lets the runner report (verified):

| Channel | Shape | Usable for a reboot report? |
| --- | --- | --- |
| `preview_lifecycle_result` (`api/runner/v1/preview_lifecycle.go:260`) | Answer to an app-issued operation, bound to its authority, operation, command and binding digests; validated against the frozen vectors | No. It needs an app-issued operation; the runner cannot originate one. |
| `preview_hosted_destroyed` (`preview_deploy.go:286`, app `preview-hosted-destroyed-event.schema.ts`) | Unsolicited; `reason` `expired`, `emergency_stop`, `reconcile_expired`; `outcome` `destroyed`, `uncertain` | No. It reports destruction; using it would make the app end a preview whose data still exists. |
| `preview_observation_result` (`preview_observation.go:93`) | Answer to an app-issued browser observation; codes such as `preview_unreachable` | No. App-initiated, and the app does not change `runState` from it. |
| Capability manifest `preview_hosting` | `actions`, `max_concurrent`, `max_extension_ms` | No per-preview state. |
| Heartbeat | no preview fields in `api/runner/v1` | No. |

No existing message can carry "this hosted preview is now stopped". Any report needs an app change first (OQ-01).

Concrete gaps:

| Gap | Evidence |
| --- | --- |
| G-01 The journal says `running` while every container is exited after a reboot, and nothing corrects it. | `reconcilePreviewHostsAtStartup` keeps the row unread; no inspect of deployed rows anywhere outside stop and start. |
| G-02 The opposite drift (journal `stopped`, a container running because an operator ran `docker start`) is not detected, so the stop short cut answers without freeing anything. | `hostedPreviewRunStatePrecheck` (`preview_hosted_lifecycle_precheck.go:69-74`). |
| G-03 A Docker daemon restart while the runner keeps running produces the same drift and is never corrected, because the runner did not restart. | No periodic inspection. |
| G-04 The app is never told; Start is blocked in the app while it believes `running`. | App `startReason`; no protocol channel (table above). |
| G-05 Operator docs describe the limitation but no behaviour. | `docs/operations.md` "Known limits" last sentence; `release-0.5.5.md` "Known issues" OQ-05. |

Observed, out of scope (N-01): a stop or start that finds a missing container marks the host `uncertain` without a destroy reason (`hostedPreviewLifecycleHostUpdate`, D-10). `proveUncertainPreviewDeploys` then tears it down on the next expiry tick and writes `destroyed` without any `preview_hosted_destroyed` event (pinned by `TestPreviewHostExpiryProvesUncertainDeploysWithoutAnEvent` and the "missing container marks the host uncertain" subtest at `preview_hosted_stop_start_command_test.go:307-325`). This is why the reconcile in this record must never mark a host `uncertain` (D-06). It is filed as its own ticket, PREVIEW-UNCERTAIN-SILENT-TEARDOWN (see the follow-up section), and is not fixed in 0.5.6.

## Scope

In scope:

- A read-only run-state observation of a hosted preview's derived containers (gateway, services in plan order, app) on the Docker controller.
- A reconcile pass that compares the observation with the journal `run_state` of every `deployed`, unexpired host with a valid restart plan and corrects `run_state` by the asymmetric rule in D-03, at startup and periodically.
- Tunnel stream reset when a preview moves to `stopped`.
- Concurrency with stop, start, extend, destroy, expiry, emergency stop, pause and deploy.
- Real Docker tests that simulate a reboot by stopping or killing the labelled preview containers out of band.
- S3: one unsolicited runner-to-app report for each committed `running` to `stopped` transition, in the shape the app slice defines and pins with frozen vectors (OQ-01 = B).
- Docs, CHANGELOG `## v0.5.6`, version bump to 0.5.6, `docs/development/release-0.5.6.md` (S2, last).

Explicit exclusions:

- Starting any container without an app command (D-04, OQ-02).
- Stopping any container without an app command (D-05, OQ-03).
- Changing a host's `State`, `ExpiresAt` or `DestroyReason`, marking it `uncertain`, or tearing it down from the reconcile (D-06).
- Any protocol change, new event, new field or new capability action in S1. S3 adds exactly the report the app slice defines and nothing else; it never reports `stopped` to `running` (OQ-01 = B allows only `running` to `stopped`).
- Any app change in this repository or by this record. The app slice has its own app record.
- Fixing PREVIEW-UNCERTAIN-SILENT-TEARDOWN (own ticket).
- Previews deployed by 0.5.4 or earlier (no restart plan): left untouched (D-10).
- Job (non-hosted) previews.
- Restoring the app container's `/tmp` (RUNNER-15R OQ-04).
- Restarting the Docker daemon or the host in any test (D-12).

Dependencies:

- S1: none.
- S3: blocked on the app slice "hosted preview run-state report" (OQ-01 = B). It gets its own app record under the app's `docs/development/`, written by a later app planner on a new app worktree from app `origin/main` `d7367940e`. That slice must define the unsolicited event's schema, a guard path that allows only `running` to `stopped`, frozen vectors with a published SHA-256 pin, and the UI notice. S3 may start only when that app record is `done`, the app change is deployed, and the vector file and its pin are known. Until then REQ-19 stays `todo (blocked)`. Cleared on 9 December 2026 by the master's S3 hand-off: app contract at app commit `a63496f43` (record `docs/development/preview-run-state-report.md`), vector file `hosted_preview_run_state_report_v1_vectors.json` with SHA-256 `829fa31498bda37968622d08201c6ad6e68721f38f94b610c8df00ba1bfb68c3`. The implementer did not verify the app deployment itself; D-01 keeps "app deployed before any runner with S3 is installed" as a release step.
- S2: after S3, because the CHANGELOG and release record describe the full fix.

## Decisions

- **D-01 Release.** 0.5.6 after 0.5.5, released once with S1, S3 and S2 (OQ-06 = hold). Nothing from S1 is tagged or released on its own. The app slice is deployed before any runner that contains S3 is installed. S2 bumps `packaging/release-version` and `internal/daemon.Version` to `0.5.6` and adds `## v0.5.6` to `CHANGELOG.md`. No tag is created by any slice.
- **D-01a Combined v0.5.6 release (master decision, Argon from Omar, 2026-12-09).** Only Omar has a runner installed, so v0.5.3, v0.5.4 and v0.5.5 are never tagged. The whole linear stack (be77dd7, RUNNER-16R, RUNNER-15R, 0.5.6 S1, S3, S2) ships once as v0.5.6, after the 0.5.6 app slice is deployed to prod, followed by one live sitting with Omar on the 0.5.6 build. The stack stays linear. The `## v0.5.6` CHANGELOG section and `docs/development/release-0.5.6.md` cover everything since v0.5.2 and state the minimum app sha. Order is unchanged: app slice, then S3, then S2. The approved live sitting plan, `docs/development/live-sitting-0.5.6.md`, is part of the stack (cherry-picked from 90aac2055), and `release-0.5.6.md` links to it.
- **D-02 Cause-agnostic reconcile; no boot id.** The runner decides from the observed container state only, not from why it changed.
  - A Docker daemon restart without a host reboot stops the containers just like a reboot, and a host with Docker `live-restore` keeps them running across a daemon restart, so a host boot id would give the wrong answer in both directions.
  - `/proc/sys/kernel/random/boot_id` exists only on Linux, while the runner also ships `darwin` builds (`.goreleaser.yml`).
  - The Docker CLI gives no cheap daemon start time, and a container's exit code after a shutdown (0, 137, 143 or 255) does not prove the cause.
  - Consequence: a runner restart with running containers changes nothing (every container observed running), and a reboot or daemon restart yields `stopped`. The same pass also corrects N-S2-04 (a clamped stop) and an operator's out-of-band `docker stop`.
- **D-03 Asymmetric transition rule.** For a host in scope (D-09):
  - `running` to `stopped` only when the restart plan parses, every derived container name was inspected without error, every one exists, every one carries this runner's and this preview's labels, and none reports `State.Running` true.
  - `stopped` to `running` when at least one derived container that carries this runner's and preview's labels reports `State.Running` true, and no inspection returned an error.
  - Every other observation changes nothing.
  - Rationale: `stopped` is the claim the stop short cut trusts, so it needs complete proof. `running` while containers are stopped is the harmless direction (RUNNER-15R D-07 judgement), so any evidence of a running owned container moves toward it. A Docker paused container reports `Running` true and is treated as running.
- **D-04 No auto-start.** The restart plan (schema version 1: `schema_version`, `services[{name, health}]`, `health_checks`; `internal/previewhost/restart_plan.go`) has no field that asks for a restart after a reboot, the blueprint has none, and no configuration key does. Nothing says so today, so the reconcile never calls `docker start`, `docker run` or any other mutating Docker command, also not while the app believes `running`. OQ-02 = never auto-start in 0.5.6.
- **D-05 No auto-stop.** When the journal says `stopped` and an owned container is running (an operator ran `docker start`), the reconcile records `running` and does not stop it. The host operator owns the machine, the next app stop then reaches Docker and stops it, and the app edge already refuses a preview the app holds as `stopped` (app record "the edge checks run state after session validation"). Confirmed by OQ-03. The `stopped` to `running` correction is never reported to the app (OQ-01 = B allows only `running` to `stopped`).
- **D-06 The reconcile only writes `run_state`.** It never changes `State`, `ExpiresAt`, `DestroyReason`, `Result` or `RestartPlan`, never marks a host `uncertain` (which would trigger the silent teardown in N-01), never calls `Recover` or `teardown`, and never publishes an event in S1. S3 adds exactly one kind of report, for a committed `running` to `stopped` transition, in the shape the app slice defines. Missing containers leave the row unchanged (OQ-04).
- **D-07 Cadence.** One pass at startup, after the existing steps of `reconcilePreviewHostsAtStartup` (orphan sweep, destroy of `deploying` and expired rows, proof of uncertain deploys), and then one pass every `previewHostRunStateInterval` = 5 minutes from the expiry loop. The interval is a constant, not a configuration key. Bound: at most `max_concurrent` hosts (default 3) times at most 10 inspections (8 services, gateway, app) per pass. Confirmed by OQ-05.
- **D-08 Concurrency.** Observation runs without `previewHostMu`, so it never delays an emergency stop, an expiry or a lifecycle command. The commit takes `previewHostMu`, re-reads the row and writes only when all of these hold:
  - no deploy, start or recovery is in flight for the key (`previewHostInFlightLocked`);
  - the host is still `deployed`, unexpired, with the same `run_state` as when the observation began;
  - no hosted lifecycle action and no destroying mark touched the key since the observation began.
  The third check uses an in-memory per-idempotency-key lifecycle generation, incremented under `previewHostMu` at every hosted lifecycle admission (stop, start, extend, destroy, including an answer from the precheck), at the admission write of a start, and in `markPreviewHostsDestroyingLocked`. The journal `updated_at` alone is not enough, because a start of a row already `running` skips the admission write (`markPreviewHostRunningLocked`). Lock order stays `previewHostReapMu` then `previewHostMu`; the reconcile never takes `previewHostReapMu` while holding `previewHostMu`.
- **D-09 Hosts in scope.** Rows with `State == deployed`, `ExpiresAt` after `previewHostNow()`, and a restart plan that `ParseRestartPlan` accepts. Every other state is owned by an existing path: `deploying` and expired rows by the startup destroy, `destroying` by the reaper, `uncertain` by the proof or the reaper, `destroyed` and `failed` hold no containers (leftovers go to the orphan sweep).
- **D-10 Previews without a restart plan.** Untouched. Their container names cannot be derived beyond the app and the gateway, and stop and start already refuse them with `redeploy_required`.
- **D-11 Interface.** The observation is an optional interface on the controller, discovered the same way as `previewHostIDLister` (`preview_hosting_runtime.go:22-24`), so the `Controller` interface and every fake controller stay unchanged. It returns a classification, never an error string from Docker, to the daemon.
- **D-12 Tests never restart Docker or the host.** A reboot is simulated by `docker stop` or `docker kill` of the preview's labelled containers from the test, followed by a new `Daemon` on the same journal file. No test touches containers that do not carry the test runner id label.
- **D-13 Tunnel.** A `running` to `stopped` commit calls `resetPreviewTunnel(previewID)` after the journal write, exactly like a stop. A `stopped` to `running` commit resets nothing; the resolver then routes, and the app edge still refuses while the app holds `stopped`.
- **D-14 Logs.** One `info` line per committed transition with `preview_id`, the old and new run state and the classification. One `warn` line per pass (not per host) when Docker is unavailable. One `warn` line per host and process lifetime for a foreign or missing derived container, naming the preview id and the role (`gateway`, `service`, `app`) only. No env value, label value, plan content, container id or Docker error text.

## Acceptance contract

S1 review (9 December 2026): the fourteen S1 rows still marked `review_ready` were verified `implemented` by the fresh reviewer (see "S1 review"). S1 re-review (9 December 2026): after repair 1, all sixteen S1 rows were verified `implemented` and set to `done`.

IDs are stable. Status values: `todo` (waiting on an earlier slice or a dependency), `ready` (approved and implementable now), `review_ready`, `done` (set only by a verified review). S1 rows are `ready`; S3 rows were `review_ready` (re-planned from the app contract on 9 December 2026) and are `done` after the S3 review; S2 rows are `todo` until S3 is `done`.

Observation vocabulary used below, per derived container: `running` (owned, `State.Running` true), `stopped` (owned, not running, including `created` and `exited`), `missing` (`ErrContainerMissing`), `foreign` (exists, labels do not match this runner and preview), `error` (any other inspect failure, including timeout).

### S1: observe and reconcile

| ID | Requirement and observable scenario | Status |
| --- | --- | --- |
| REQ-01 | Read-only observation (D-11). For a host with a valid plan of two services, the Docker controller inspects exactly the gateway, the services in plan order and the app by their derived names (`gatewayName(ResourcePrefix(...))`, `prefix+"-svc-"+name`, `appName`) and returns one per-container result in that order. The fake engine event log shows only `inspect` events: no `stop`, `start`, `run`, `rm`, `port`, `exec`, `network` or `volume` call. A host whose plan is absent or invalid returns `no_plan` with zero engine calls. An inspect that exceeds the per-pass observation timeout returns `error` for that container and the remaining containers are not inspected. | done |
| REQ-02 | Transition matrix for a `deployed`, unexpired host with a valid plan, journal `running` (D-03). Each row is a table test with the fake engine; the expected column is the journal `run_state` after one pass, and every row also asserts zero mutating engine calls and zero published events. (1) all running: `running`, no journal write. (2) all stopped: `stopped`. (3) partial, for example gateway and services running and the app exited (app crash or N-S2-04 after an interrupted stop): `running`. (4) one service `missing`, the rest stopped: `running`. (5) all `missing`: `running`. (6) one `foreign`, the rest stopped: `running`. (7) one `error`, the rest stopped: `running`. | done |
| REQ-03 | Transition matrix, journal `stopped` (D-03, D-05). (1) all running: `running`. (2) partial (one owned container running): `running`. (3) all stopped: `stopped`, no journal write. (4) one `missing`, none running: `stopped`. (5) all `missing`: `stopped`. (6) one `foreign` that is running, every owned container stopped: `stopped` (a foreign container is not this preview's). (7) one owned running and one `foreign`: `running`. (8) one owned running and one `error`: `stopped` (no change on any error). In every row no container is stopped or started. | done |
| REQ-04 | Cause-agnostic, reboot versus runner restart (D-02). (a) Runner restart only: a deployed preview with every container running, journal `running`; a new `Daemon` on the same journal runs startup reconcile; the row is unchanged (`updated_at` identical) and no mutating Docker call occurs. (b) Host reboot or daemon restart: every container exited, journal `running`; the new `Daemon`'s startup pass writes `stopped`. (c) Journal `running` after a clamped stop (N-S2-04 state) is corrected to `stopped` by the next pass. No code reads `/proc/sys/kernel/random/boot_id` or a Docker daemon start time. | done |
| REQ-05 | No auto-start and no auto-stop (D-04, D-05). After (b) of REQ-04 and two further passes, every container is still exited, and the engine log has no `start`, `run` or `stop`. The same holds when the runner is paused, when the restart plan has health checks, and when the journal said `running` before the reboot. With journal `stopped` and every container running, the pass writes `running` and the containers stay running. | done |
| REQ-06 | Cadence (D-07). The startup pass runs after the orphan sweep, the destroy of `deploying` and expired rows and the uncertain proof, in that order (a test records the call order on the fake controller). Periodic passes run every `previewHostRunStateInterval` (5 minutes) from the expiry loop, driven in tests by an injectable tick, never by sleeping. A 30 s expiry tick between two run-state ticks performs no run-state inspection. | done |
| REQ-07 | Hosts in scope only (D-09, D-10). With one row of each kind, a pass inspects only the `deployed`, unexpired row with a valid plan. Not inspected and not written: `deploying`, `destroying`, `destroyed`, `failed`, `uncertain` (with and without destroy reason), `deployed` but expired (destroyed by the existing path instead), and `deployed` without a restart plan or with an invalid one (a 0.5.4 deployment). | done |
| REQ-08 | Concurrency (D-08). With the fake engine's inspect blocked on a hook while the pass observes preview A: (a) an emergency stop completes within its normal bound (under 1 s in the test), marks A `destroying`, and the pass then writes nothing for A; (b) the expiry loop destroys an expired B meanwhile; (c) a stop of A admitted and finished during the block (journal `stopped`) is not overwritten, and the pass writes nothing; (d) a start of A admitted during the block (in flight) makes the pass skip A; (e) a start of A that began and finished during the block on a row already `running` (no admission write) still makes the pass write nothing for A, proved by the lifecycle generation; (f) a stop, start, extend or destroy of A is never refused or delayed by the pass; (g) two passes in a row with the same observation make exactly one journal write. Run with `-race` through `heavy`. | done |
| REQ-09 | Tunnel (D-13). A `running` to `stopped` commit calls `resetPreviewTunnel(previewID)` once, after the journal write, and the resolver then refuses the preview because of `run_state` without calling `IngressAddress`. A `stopped` to `running` commit makes the resolver route again when `IngressAddress` succeeds. A pass that writes nothing resets nothing. | done |
| REQ-10 | Expiry, extend and destroy after a reconcile (D-06). The pass never changes `State`, `ExpiresAt`, `DestroyReason`, `Result` or `RestartPlan` (the test compares the full row before and after apart from `run_state` and `updated_at`). A preview the pass marked `stopped` is destroyed at expiry with every container, network, volume and the workspace removed and one `preview_hosted_destroyed` event (`reason` `expired`). Extend of it succeeds with `active` and leaves `stopped`. The app's destroy of it succeeds with `destroyed`. | done |
| REQ-11 | Emergency stop and pause. While paused the pass still runs and may write `run_state` (journal only), and a following start is still refused with `runner_paused`. After an emergency stop every preview is `destroying` and then `destroyed` as today; a pass that observed before the emergency stop writes nothing afterwards (REQ-08 (a)). The pass never sends a command acknowledgement and never changes the pause state. | done |
| REQ-12 | Lifecycle after a reconcile (the person's next action). Journal `stopped` written by the pass: an app stop succeeds `{kind:"stopped"}` with zero controller calls; an app start runs the normal start (gateway, services, app, checks), reports `started` with checks, and the journal ends `running`. Journal still `running` with every container exited (pass not run yet, or Docker unavailable): an app stop succeeds after inspection with no `docker stop`; an app start starts every container and reports checks. | done |
| REQ-13 | Nothing reaches the app in S1 (D-06). S3 replaces this check with REQ-19's and adds the new vector pin next to the two below. During any pass the event sink receives zero events, the capability manifest lists the same six actions as 0.5.5, and the two vector pins are unchanged: `preview_deploy_v1_vectors.json` and `hosted_preview_stop_start_v1_vectors.json` (`ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08`). No new protocol constant, field or event kind exists in `api/runner/v1`. | done |
| REQ-14 | Failure and recovery. (a) Docker unavailable for the whole pass (inspect errors): no journal write, exactly one `warn` log line for the pass, and the next pass after Docker returns writes `stopped`. (b) Docker unavailable at startup (the runner starts before a rootless Docker after a reboot): the startup pass writes nothing and the first periodic pass after Docker answers corrects the row. (c) A journal write error during commit is logged, leaves the row as it was, and the next pass retries. (d) A context cancelled during observation (shutdown) makes no journal write. (e) A pass that panics in no case: an unparsable plan is `no_plan`, an inspect with a malformed answer is `error`. | done |
| REQ-15 | Security (D-03, D-11, D-14). The observation inspects only names derived from `ResourcePrefix(runnerID, previewID)` and the plan's validated service names, each matching `dockerObjectNamePattern`; it never lists by name pattern. A `foreign` container is never inspected beyond the single inspect, never stopped, started or removed, and never moves a row to `stopped`. Real Docker: a container carrying another runner id label under the derived app name stays running with the same id after a pass. A log capture test shows the D-14 lines carry only preview id, roles, run states and classification, and no env key or value, label value, container id, plan text or Docker error text. No new capability, mount, port, network, env variable, image, credential or configuration key. | done |
| REQ-16 | Real Docker, through `heavy` only (D-12). New `internal/previewhost/docker_real_run_state_observe_test.go`, gated by `RUN_PREVIEW_HOST_DOCKER=1`, using the pinned busybox digest and the labelled local service image of the RUNNER-15R real tests. One deployed preview with one service: (1) all running observed `running` for every container; (2) after an out-of-band `docker stop` of all three, every container `stopped`; (3) after an out-of-band `docker kill` (exit 137) of all three, every container `stopped`; (4) after `docker start` of the gateway only, gateway `running`, others `stopped`; (5) after `docker rm -f` of the app, app `missing`; (6) a foreign-labelled container under a derived name, `foreign`, untouched. After the observation the controller's `startPreview` from a journal `stopped` brings the preview back with the same container ids and checks `passed` (reboot recovery path end to end). Afterwards 0 `our-preview-` containers, networks and volumes and 0 test images remain. | done |

### S3: report to the app

Re-planned on 9 December 2026 from the app contract (app commit `a63496f43`, app record `docs/development/preview-run-state-report.md`), as the master's S3 hand-off instructed. The original REQ-19 placeholder is split into REQ-19 to REQ-24 (REQ-17 and REQ-18 stay with S2). The runner invents no field: the payload, its order, the delivery id and the canonical time all come from the app's frozen vectors. OQ-01 = B still holds: only a committed `running` to `stopped` transition of the reconcile is reported.

| ID | Requirement and observable scenario | Status |
| --- | --- | --- |
| REQ-19 | Contract and vectors. `api/runner/v1/testdata/hosted_preview_run_state_report_v1_vectors.json` is a byte-for-byte copy of the app's vectors, pinned at SHA-256 `829fa31498bda37968622d08201c6ad6e68721f38f94b610c8df00ba1bfb68c3` by a test that tells the reader to ask the app owner rather than edit the copy. The runner's `preview_hosted_run_state` v1 encoder reproduces the `report-stopped` payload byte for byte (fields in app order: `kind`, `schema_version`, `preview_id`, `organization_id`, `project_id`, `preview_key`, `idempotency_key`, `run_state` literal `stopped`, `observed_at` canonical UTC milliseconds), its sorted-key checksum matches `payload_checksum`, and the id helper `preview-hosted-run-state-` + sha256(`preview_id`\0`idempotency_key`\0`observed_at`) matches `delivery-id-derivation`. A runner validator accepts `report-stopped` and the schema-valid `invalid-envelope-id-mismatch`, and the strict decoder plus validator reject `running`, missing `run_state`, `schema_version` 2, an unknown field and second-precision `observed_at`. The stop-start pin `ee8eebf8…dc08` and the deploy vectors stay unchanged. | done |
| REQ-20 | Only a committed reconcile `running` to `stopped` is reported (D-03, D-08). The REQ-02 matrix row (2) produces exactly one report and every other REQ-02 and REQ-03 row produces none; `stopped` to `running`, partial, missing, foreign and error observations, an unchanged row and a `stopped` written by an app stop produce no report and no journal record. This replaces REQ-13's zero-event check: a pass publishes only the report, and the capability manifest still lists the same six actions (deploy, extend, destroy, observe, stop, start). No new capability action, configuration key or command. | done |
| REQ-21 | Crash-safe, durable before delivery. The report's full envelope (stable id, `sent_at`, `runner_id`, payload with `observed_at` fixed at observation time) is inserted into the journal `records` outbox in the same SQLite transaction as the `run_state` write (`RecordPreviewHostRunStateReport`, `BEGIN IMMEDIATE`). A failed commit (journal full, missing row, invalid update or record) writes neither the row nor the record and sends nothing; the next pass retries. Delivery starts only after the commit, so a crash before delivery leaves an unacked record. No journal schema change or migration. | done |
| REQ-22 | Delivery until acknowledged, exactly once in effect. After each pass the runner sends every unacked report from its stored bytes (in-session retry), and every reconnect replays it through the existing `replayUnacked` with the same id and byte-identical payload, including after a restart on the same journal. An `event_ack` (the app answers accepted, duplicate, ignored and permanent denials with one) acks the record and ends retries; an `error` answer leaves it pending and it is sent again unchanged. Logs: INFO `hosted preview run state report acknowledged` and WARN `hosted preview run state report rejected` carry only `event_id` and the normalised `code`; a failed send logs DEBUG `hosted preview run state report queued for replay` with `event_id` only. | done |
| REQ-23 | Concurrency (D-08). An emergency stop, an app destroy or the preview's expiry that happens while the pass observes leaves no report and no record. A report committed before an emergency stop is delivered before the `preview_hosted_destroyed` event of the following reap. The race checks run through `heavy`. | done |
| REQ-24 | Pause, security and logs. While paused the pass still records and sends the report (the report states a fact; pause only refuses commands), and a following start is still refused with `runner_paused` (amends REQ-11's "journal only"). The report carries only the contract fields; no log line carries the preview key, idempotency key, organization or project id, plan text or Docker detail. | done |

### S2: docs and release (last, after S3)

| ID | Requirement and observable scenario | Status |
| --- | --- | --- |
| REQ-17 | `docs/operations.md#hosted-preview-stop-and-start` replaces the reboot sentence in "Known limits" with the full behaviour: what the runner records, that it never starts or stops anything on its own, the startup and 5 minute cadence, that the app is told when a preview stopped and shows a notice, and that the person (or an assistant lease) starts it again with one Start. `docs/TESTING.md` lists the new real Docker test and its leftover checks. `docs/security.md` states the observation is inspect only, by derived name, label checked, and what the new report contains. `docs/configuration.md` states there is no new key. The protocol documentation names the new event as S3 defines it. | done |
| REQ-18 | Per D-01a the release covers every change since v0.5.2 (the 0.5.3, 0.5.4 and 0.5.5 work, none of it tagged), and the release record states the minimum app sha. `CHANGELOG.md` has `## v0.5.6` describing the full fix (run state after a Docker host reboot or daemon restart is recorded and reported to the app; nothing starts on its own; new runner-to-app event; no configuration change; journal migration only if S3 adds one). `packaging/release-version` and `internal/daemon.Version` are `0.5.6` (`TestSourceVersionIsTheDeclaredReleaseVersion` passes). `docs/development/release-0.5.6.md` lists compatibility (requires an app at or after the deployed app run-state report slice; install order app first), the checks run, the vector pins, and known issues (PREVIEW-UNCERTAIN-SILENT-TEARDOWN; N-RR-01 unchanged; RUNNER-15R OQ-02 and OQ-04 unchanged). | implemented (S2 takeover review: F-01 to F-06 fixed) |

Accessibility: no runner UI. The app's notice for a reboot-stopped preview belongs to the app slice and its record. Not applicable here.

Permissions: the reconcile acts only on rows this runner journalled, only on containers that carry this runner's id and the row's preview id (REQ-15), and only in the journal. No command or caller is involved, so there is no new authorization surface; the existing mTLS command path is unchanged.

Cardinality: per pass, 0 to `max_concurrent` hosts; per host, 2 + number of plan services (at most 8) inspections; at most one journal write and one tunnel reset per host per pass; zero events in S1, and in S3 at most one report per committed `running` to `stopped` transition.

## Design

### Observation (S1, `internal/previewhost`)

- New file `docker_run_state_observe.go`: `func (d *Docker) ObserveRunState(ctx context.Context, host journal.PreviewHost) RunStateObservation`.
- New file `run_state_observation.go`: the `RunStateObservation` type (plan valid flag, ordered per-container `{role, status}` where role is `gateway`, `service`, `app` and status is one of the five vocabulary values) with two methods: `ProvesStopped() bool` and `ShowsOwnedRunning() bool` implementing D-03. The decision logic lives here so it is unit tested without Docker.
- Reuse the name derivation in `restartTargets` (`docker_run_state.go:47-68`) by extracting it into a helper that returns names only; `restartTargets` keeps its behaviour (existing tests must stay green). Reuse `InspectContainer` unchanged; no new Docker CLI argument.
- Each pass bounds observation of one host with `context.WithTimeout(ctx, previewHostRunStateObserveTimeout)` (constant, 30 s).

### Reconcile (S1, `internal/daemon`)

- New file `preview_host_run_state_reconcile.go`: `previewHostRunStateObserver` optional interface; `reconcilePreviewHostRunStates(ctx)`; the commit helper under `previewHostMu`.
- New file `preview_host_lifecycle_generation.go`: the per-key generation map and `bumpPreviewHostLifecycleGenerationLocked`, called from `admitHostedPreviewLifecycleLocked` (every admission, including precheck answers), `markPreviewHostRunningLocked` and `markPreviewHostsDestroyingLocked`. Entries are removed when a row reaches `destroyed` or `failed`, so the map is bounded by occupied rows.
- `preview_hosting_runtime.go`: call the startup pass at the end of `reconcilePreviewHostsAtStartup`, and add a second ticker for `previewHostRunStateInterval` in `previewHostExpiryLoop` (injectable for tests).
- Journal: no schema change in S1. Writes use `UpdatePreviewHost{IdempotencyKey, State: host.State, RunState: new}`.
- Seam for S3: the commit helper returns the committed transitions (preview id, idempotency key, old and new run state) to the pass, and the tunnel reset and log consume that value. S3 attaches the report there, under the same commit decision, so a report can never be sent for a transition the D-08 checks rejected. S1 adds no event, sink call or placeholder type for it.

### Report (S3)

Defined by the app slice (app commit `a63496f43`); re-planned here on 9 December 2026 as REQ-19 to REQ-24.

- Contract, `api/runner/v1/preview_hosted_run_state_report.go`: `PreviewHostedRunStateEvent` with a wire struct in app field order, canonical millisecond `observed_at`, a strict decoder (unknown fields and non-canonical time refused), `NewPreviewHostedRunStateEvent` and `PreviewHostedRunStateEventID`. Validator `internal/validation/preview_hosted_run_state_report.go`.
- Outbox: the existing journal `records` table. `journal.RecordPreviewHostRunStateReport` writes the `run_state` update and inserts the full envelope in one `BEGIN IMMEDIATE` transaction after the capacity check; `UnackedEventsWithIDPrefix` lists pending reports. No schema change.
- Commit seam: `commitPreviewHostRunState` in the reconcile sends only a `running` to `stopped` proposal that passed the D-08 rechecks under `previewHostMu` to `commitPreviewHostStoppedWithReport`; every other proposal keeps the S1 `UpdatePreviewHost` write. `observed_at` is taken right after the host's observation.
- Delivery: at the end of every pass `deliverPreviewHostRunStateReports` sends each unacked report from its stored bytes (typed event to the test sink, stored envelope to the client). Reconnect replay (`replayUnacked`) already resends unacked event records with their id. `OnEventAck` acks; `OnEventRejected` keeps the record and logs.

## Slices

| Slice | Content | Size | Order |
| --- | --- | --- | --- |
| S1 | REQ-01 to REQ-16: observation, transition rule, reconcile pass with optimistic commit, cadence, tunnel reset, fake engine and real Docker tests | medium (critical) | 1, `ready` now |
| App slice | Hosted preview run-state report in the app repository: schema, guard path allowing only `running` to `stopped`, frozen vectors and pin, UI notice. Own record by a later app planner on a new app worktree from app `origin/main` `d7367940e` | outside this repository | 2, can be planned in parallel with S1 |
| S3 | REQ-19 to REQ-24: runner report of a committed `running` to `stopped` transition | small to medium | 3, `done` |
| S2 | REQ-17 and REQ-18: docs, CHANGELOG, version 0.5.6, release record | small | 4, after S3 |

Release 0.5.6 happens once, after S2, with S1, S3 and S2 together. S1 is merged to the runner branch when its review passes, but no 0.5.6 version, tag or CHANGELOG entry is written before S2.

## Implementation plan

- [x] S1 step 1, test first: `run_state_observation_test.go` table for `ProvesStopped` and `ShowsOwnedRunning` over every REQ-02 and REQ-03 row (REQ-02, REQ-03).
- [x] S1 step 2, test first: fake engine observation tests (order, inspect only, `no_plan` without calls, timeout yields `error` and stops inspecting) (REQ-01, REQ-15).
- [x] S1 step 3: extract the derived-name helper from `restartTargets`; run the existing `docker_run_state_test.go` unchanged.
- [x] S1 step 4, test first: daemon tests with a fake controller that implements the observer: matrix end to end, host selection, startup order, periodic tick, tunnel reset, failure and recovery, logs (REQ-02 to REQ-07, REQ-09 to REQ-14).
- [x] S1 step 5, test first: lifecycle generation and the concurrency scenarios (a) to (g) with a blocking inspect hook (REQ-08); run with `-race` through `heavy`.
- [x] S1 step 6: real Docker observation test (REQ-16) through `heavy`.
- [x] S1 step 7: `go build ./...`, `go vet ./...`, `sh scripts/check.sh format names vet vuln sec`, `go test -count=1 ./...`, the race and real Docker commands below; record results in this file; hand to a fresh reviewer (handing over now).
- [x] App slice (outside this repository): app record written and implemented; vector file and pin published (app `a63496f43`). Deployment is a release step confirmed by the master (D-01).
- [x] S3: REQ-19 re-planned into REQ-19 to REQ-24 from the app contract; implemented test first; app vectors copied and pinned; S1 race and real Docker checks rerun; handed to a fresh reviewer.
- [x] S2 (last): docs, CHANGELOG, version, release record (REQ-17, REQ-18); rerun `TestSourceVersionIsTheDeclaredReleaseVersion` and the full checks; hand to a fresh reviewer (handing over now).

Release steps for 0.5.6 (after S2 is `done`; performed by the master, never by a worker): confirm the app slice is deployed; confirm the CHANGELOG, version files and `release-0.5.6.md` from S2 are on the branch; run the full verification plan once more on the rebased branch; build and install the runner; check the first reboot-simulation on the installed runner reaches the app as `stopped`.

## Verification plan

| Check | How | Required for |
| --- | --- | --- |
| Unit and contract | `go test -count=1 ./...`; table tests; fake engine with a blocking inspect hook; injectable run-state tick | every slice |
| Race | `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/ ./internal/journal/` | S1 (REQ-08), S3 and S2 rerun |
| Real Docker | `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(ObserveRunState\|StopStart\|Recover\|StopAndStart)' ./internal/previewhost/`; afterwards `docker ps -a --filter name=our-preview-`, `docker network ls --filter name=our-preview-`, `docker volume ls --filter label=com.ourplatform.preview-host`, `docker images --filter label=com.ourplatform.test-image=runner-15r` all empty | S1 (REQ-16, regression of RUNNER-15R REQ-07, REQ-09, REQ-14, REQ-16) |
| Static | `sh scripts/check.sh format names vet vuln sec` | every slice |
| Pins | `sha256sum api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` equals `ee8eebf8…dc08`; existing pin tests pass; in S3 also `sha256sum api/runner/v1/testdata/hosted_preview_run_state_report_v1_vectors.json` equals `829fa314…68c3` | REQ-13, REQ-19 |

Never run Docker or race tests outside `~/.local/bin/heavy`, never call `heavy --status`, never restart the Docker daemon or the host, and never run against the dev database, dev Redis, `:3120` or `app.shortstack.dev`.

## Risk register

| Risk | Mitigation |
| --- | --- |
| A wrong `stopped` while a container runs makes a person's stop free nothing | D-03 complete-proof rule; D-08 optimistic commit with lifecycle generation; REQ-02, REQ-03, REQ-08 |
| The pass delays an emergency stop or a lifecycle command | Observation without `previewHostMu`; REQ-08 (a) and (f) with a time bound |
| The pass starts, stops or removes a container without a command | Inspect-only observation; engine log assertions in every matrix row; REQ-01, REQ-05, REQ-15 |
| The pass triggers a silent teardown by marking `uncertain` | D-06; REQ-10 full-row comparison |
| A foreign container with a derived name influences the state | Label check; foreign never proves `stopped`; REQ-03 (6), REQ-15 real Docker |
| Docker unavailable after a reboot leaves the row wrong | Periodic pass; REQ-14 (a) and (b) |
| Inspection load on a busy host | 5 minute cadence, bounded by `max_concurrent` and 10 inspections per host; REQ-06 |
| Users still see "running" in the app | OQ-01 = B: app slice then S3; 0.5.6 is not released before both (OQ-06) |
| A report is lost if the runner stops between the journal write and delivery, leaving the app `running` forever | The report is inserted into the journal outbox in the same transaction as the `run_state` write and resent until an `event_ack`, in session and on every reconnect (REQ-21, REQ-22) |
| A report reaches the app for a transition the D-08 checks rejected | The report is built only inside the committed `running` to `stopped` branch under `previewHostMu`; REQ-20, REQ-23 |

## Product questions (answered)

All six were answered on 2026-12-09. Source: master, relaying owner.

| ID | Answer |
| --- | --- |
| OQ-01 | B. A new unsolicited runner-to-app event that may only move a preview from `running` to `stopped`, with an app schema, a guard path allowing only that move, frozen vectors and a UI notice. The app slice ships first under its own app record (later app planner, new app worktree from app `origin/main` `d7367940e`); runner S3 consumes it after it is deployed. |
| OQ-02 | A. Never auto-start in 0.5.6. |
| OQ-03 | A. Record `running`, stop nothing. |
| OQ-04 | A. Leave the journal row unchanged. The silent uncertain teardown is filed as its own ticket, PREVIEW-UNCERTAIN-SILENT-TEARDOWN. |
| OQ-05 | B. Startup, then every 5 minutes. |
| OQ-06 | B. Hold; release 0.5.6 once together with S3. S2 runs last and the CHANGELOG describes the full fix. |

The original options and recommendations follow for reference.

1. **OQ-01 How does the app learn that a hosted preview stopped because its host restarted?** No existing message can carry it, and the app's guard refuses any `runState` change outside an accepted stop or start result.
   - A. Runner only (S1 and S2). The app keeps showing "running"; the person presses Stop (succeeds at once) and then Start. An assistant lease still sees a dead preview as ready. No app change.
   - B. New unsolicited runner event, for example a hosted run-state observation, with an app schema, a guard path that lets an observed `stopped` move `runState` from `running` (never the other way), frozen vectors and an app UI notice. App ships first, then runner S3. Gives the true state to people and assistants.
   - C. App only: let Start run while the app holds `running` (or when the edge sees the runner refuse the stream). The runner already starts every exited container on a start of a `running` row and reports checks, so no runner or protocol change is needed. People still see "running" until they press Start.
   - D. Destroy the preview after a reboot and report `preview_hosted_destroyed`. Loses the database and files the person kept by design.
   - Recommendation: B, with S1 and S2 shipping first as 0.5.6 because the truthful journal is what B reports; if the master wants a single release, hold 0.5.6 until the app slice is `done` and include S3. C is an acceptable interim app change if B is not scheduled soon. Reject D.
2. **OQ-02 Should a preview ever start again on its own after a reboot?**
   - A. Never (current plan, D-04). The person or an assistant starts it.
   - B. Per-blueprint opt-in (for example `restart_after_host_restart: true`), stored in a restart plan schema version 2. Needs an app blueprint change, a report path for the start checks (depends on OQ-01 B), and the rules that a paused runner, an active emergency stop and an expired preview never start.
   - C. Runner configuration key for the operator, same constraints as B.
   - Recommendation: A for 0.5.6. Revisit B only after OQ-01 B exists, because an unreported start gives the app no readiness evidence.
3. **OQ-03 Journal `stopped` but a container is running (someone ran `docker start` outside the runner).**
   - A. Record `running`, stop nothing (D-05). The next app stop reaches Docker.
   - B. Stop the containers to honour the app's last accepted state.
   - C. Leave the journal `stopped`.
   - Recommendation: A. B acts without a command against the host owner's own action; C breaks the invariant the stop short cut relies on.
4. **OQ-04 Missing containers (for example `docker container prune` removed a stopped preview's containers).**
   - A. Leave the row unchanged (D-03); the next stop or start returns `resource_not_found`, marks `uncertain`, and the runner tears it down without an event (N-01, existing behaviour).
   - B. Mark `uncertain` from the reconcile, which tears it down silently within 30 s.
   - C. As A, and separately make the uncertain proof emit `preview_hosted_destroyed` for a host that was `deployed` before it became uncertain (needs an app-accepted reason; app change).
   - Recommendation: A for 0.5.6; open C as its own follow-up question for the app owner, since today a preview can disappear on the runner while the app still lists it as live.
5. **OQ-05 Cadence.**
   - A. Startup only (misses a Docker daemon restart while the runner keeps running, and a Docker that comes up after the runner).
   - B. Startup plus every 5 minutes (D-07).
   - C. Every 30 s expiry tick.
   - Recommendation: B. C multiplies inspections by ten for a state that changes rarely.
6. **OQ-06 Ship 0.5.6 without the app part?**
   - A. Yes, S1 and S2 now; the gain is a truthful journal, correction of N-S2-04 and the operator-start drift, and the base for OQ-01 B.
   - B. Hold until OQ-01 is decided and the app part is ready, then release once.
   - Recommendation: A if OQ-01 B will take more than one app slice cycle; otherwise B. The user-visible change of S1 alone is small (the edge already fails closed and a stop already succeeds), so it should not be released as "fixes the reboot problem" in the CHANGELOG.

## Follow-up ticket: PREVIEW-UNCERTAIN-SILENT-TEARDOWN

Not fixed in 0.5.6. Filed by OQ-04 on 2026-12-09.

What happens today (runner `d7fef46`):

- A hosted stop or start whose controller inspect finds a derived container missing or foreign returns `resource_not_found` (`internal/previewhost/docker_run_state.go` `ownedContainer`, lines 33 to 45).
- `hostedPreviewLifecycleHostUpdate` (`internal/daemon/preview_hosted_lifecycle_precheck.go`) turns that answer into `State: uncertain` with no `DestroyReason`.
- On the next 30 s expiry tick, `proveUncertainPreviewDeploys` (`internal/daemon/preview_hosting_runtime.go`) tears down every `uncertain` host with an empty destroy reason and writes `destroyed`, and sends no `preview_hosted_destroyed` event. Tests pin this: `TestPreviewHostExpiryProvesUncertainDeploysWithoutAnEvent` and the "missing container marks the host uncertain" subtest in `internal/daemon/preview_hosted_stop_start_command_test.go` (lines 307 to 325).

Why it matters: the preview's remaining containers, networks, volumes and workspace (the person's data) are removed on the runner while the app still lists the preview as live, with no event and no notice. The app's next stop, start, extend or destroy then fails against a row that no longer exists, and a fresh deploy is the only way back. The path was designed for an uncertain deploy that never reached `deployed`, where silence is correct; a host that was `deployed` is different.

Expected behaviour (to be decided by that ticket's own record):

- A host that was `deployed` before it became `uncertain` is either kept for an operator, or torn down with a `preview_hosted_destroyed` event that carries an app-accepted reason and outcome.
- An uncertain deploy that never reached `deployed` keeps today's silent proof.

App dependency: today the app accepts only `expired`, `emergency_stop` and `reconcile_expired` as reasons. A new reason (or a decision to reuse one) needs an app schema and vector change first, app first, like OQ-01.

Interaction with this record: the 0.5.6 reconcile never marks a host `uncertain` (D-06), and it leaves a row with missing containers unchanged (OQ-04). So 0.5.6 neither widens nor fixes this path.

## Implementation report

### S1 implementation

Implementer: Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, 9 December 2026. Worktree `app-runner.worktrees/runner-056`, branch `feat/runner-0.5.6`, HEAD `11d2215` (no commit made; all changes are uncommitted for the master). S1 rows REQ-01 to REQ-16 are `review_ready`; none is `done`.

#### Execution notes

- Test first throughout: the observation table and fake engine tests were written and seen failing to compile before `run_state_observation.go` and `docker_run_state_observe.go` existed; the daemon reconcile tests were written before `preview_host_run_state_reconcile.go`; the concurrency tests were written before running them against the generation code.
- Mutation check for REQ-08 (e) and (c): with `previewHostLifecycleGenerationLocked` temporarily returning `0`, `TestRunStateReconcileGenerationCatchesAStartFinishedDuringObservation` and `TestRunStateReconcileKeepsAStopFinishedDuringObservation/a_stop_answered_by_the_precheck` fail (the pass overwrites the row); with the real code they pass. The mutation was reverted.
- Every S1 constraint holds: no event sink call, no new protocol type, constant or field in `api/runner/v1` (`git status -- api/` is clean), no journal schema change, no version, CHANGELOG or tag change, never `uncertain`, missing or foreign containers leave the row unchanged, no start or stop is issued, and a `stopped` to `running` correction is logged locally only.

#### Decisions

- I-01: the pass reaches the controller through an optional `previewHostRunStateObserver` interface (type assertion, as `previewHostIDLister` does), so `previewhost.Controller` and every existing fake stay unchanged. Only `*previewhost.Docker` implements it.
- I-02: the observation stops inspecting at the first `error` and marks the remaining containers `error` (contract REQ-01 requires this for a timeout; applying it to any error is stricter and changes nothing, because any error already means no change).
- I-03: one pass observes every candidate first, then commits all proposals in one `previewHostMu` section (`commitPreviewHostRunStates`). Each proposal is rechecked against the fresh row: state `deployed`, unexpired, same `run_state` as the snapshot, not in flight, same per-key lifecycle generation and same emergency generation. The helper returns only the transitions it wrote; the tunnel reset (only for `stopped`) and the INFO line read that returned slice outside the lock. S3 attaches its report at the same point.
- I-04: the lifecycle generation is a global monotonic sequence stored per idempotency key (`preview_host_lifecycle_generation.go`). It is bumped in `admitHostedPreviewLifecycleLocked` when the row is found (stop, start, extend, destroy, including precheck short cuts), in `markPreviewHostRunningLocked`, and in `markPreviewHostsDestroyingLocked` for every selected host (emergency stop, expiry, startup destroy). The snapshot prunes entries (and the warned-once set) for keys that are no longer `deployed`; the global sequence rules out an ABA match after pruning.
- I-05: passes are serialised by `previewHostRunStateMu`, so the startup pass and a tick never overlap; no lifecycle path takes that mutex.
- I-06: the periodic tick is a separate `select` case in `previewHostExpiryLoop` (`previewHostRunStateTick`, injectable in tests, else a 5 minute ticker) and `continue`s, so expiry ticks and wakes never observe run state. The startup pass is the last step of `reconcilePreviewHostsAtStartup`, after the orphan sweep, the destroy of `deploying` and expired rows and the uncertain proof.
- I-07: logs (D-14): one WARN `hosted preview run state unobservable` per pass with `previews` (count); one WARN `hosted preview containers missing or foreign` per host until its observation becomes complete again, with `preview_id` and `roles` (comma joined); one INFO `hosted preview run state reconciled` per written transition with `preview_id`, `from`, `to`, `classification`; a failed pass logs `reconcile hosted preview run state` with the journal error from the loop. No container id, label, env, plan text or Docker error text is logged.
- I-08: REQ-08 blocks the observation at the daemon's observer boundary (`observingController` hook), which is where the fake engine's inspect would be reached; the previewhost-level inspect hook (`fakeEngine.inspectFn`) is used for the REQ-01 timeout test.
- I-09: REQ-16 runs the `startPreview` reboot-recovery step before the `rm -f` step, because a removed app container cannot come back with the same id. The foreign step recreates the derived app name as a container labelled for `another-runner`.

#### Changed files

- `internal/previewhost/run_state_observation.go` (new): `RunStateObservation`, roles, statuses, `ProvesStopped`, `ShowsOwnedRunning`, `Reconciled`, `Classification`, `IncompleteRoles`.
- `internal/previewhost/docker_run_state_observe.go` (new): `(*Docker).ObserveRunState`, inspect-only, derived names.
- `internal/previewhost/docker_run_state.go`: `ownsContainer` and `restartContainerNames` extracted; `restartTargets` uses them unchanged in behaviour.
- `internal/previewhost/fake_engine_test.go`, `internal/previewhost/fake_engine_run_state_test.go`: per-name inspect errors and an inspect hook.
- `internal/previewhost/run_state_observation_test.go`, `internal/previewhost/docker_run_state_observe_test.go`, `internal/previewhost/docker_real_run_state_observe_test.go` (new tests).
- `internal/daemon/preview_host_run_state_reconcile.go` (new): pass, candidate snapshot, warnings, optimistic commit.
- `internal/daemon/preview_host_lifecycle_generation.go` (new): per-key lifecycle generation.
- `internal/daemon/daemon.go`: five fields (generation sequence and map, pass mutex, warned set, injectable tick).
- `internal/daemon/preview_hosting_runtime.go`: startup wiring, run-state tick, generation bump in `markPreviewHostsDestroyingLocked`.
- `internal/daemon/preview_hosted_lifecycle_command.go`, `internal/daemon/preview_hosted_start_command.go`: generation bumps.
- `internal/daemon/preview_host_run_state_support_test.go`, `internal/daemon/preview_host_run_state_reconcile_test.go`, `internal/daemon/preview_host_run_state_concurrency_test.go` (new tests).
- `docs/development/runner-0.5.6.md` (this record).

#### Test evidence (9 December 2026)

- `go build ./...`: pass. `go vet ./...`: pass.
- `go test -count=1 ./...`: 9552 passed in 69 packages, exit 0 (the known `internal/browsermask` timing flake did not occur).
- `sh scripts/check.sh format names vet vuln sec`: pass (exit 0; govulncheck reports 0 called vulnerabilities).
- `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/ ./internal/journal/`: `ok` daemon 312.1 s, previewhost 4.1 s, journal 5.0 s.
- `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(ObserveRunState|StopStart|Recover|StopAndStart)' ./internal/previewhost/`: all six PASS, including `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` (10.5 s); `ok` 106.8 s.
- Leftovers after the real Docker run: 0 `our-preview-` containers, 0 networks, 0 volumes, 0 images labelled `com.ourplatform.test-image`.
- `sha256sum api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json`: `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08` (unchanged).

#### Candidate coverage by requirement

- REQ-01: `TestObserveRunStateInspectsGatewayPlanServicesAndAppInOrderOnly`, `TestObserveRunStateClassifiesEveryContainer`, `TestObserveRunStateWithoutAValidPlanMakesNoEngineCall`, `TestObserveRunStateTimeoutMarksTheContainerAndStopsInspecting`.
- REQ-02, REQ-03: `run_state_observation_test.go` tables; `TestRunStateReconcileFromJournalRunning` (7 rows) and `TestRunStateReconcileFromJournalStopped` (8 rows), each asserting no write when unchanged, no controller call beyond observation and zero events.
- REQ-04: `TestRunStateReconcileIsCauseAgnostic` (restart on a reopened journal, reboot, clamped stop). No code reads a boot id or Docker start time.
- REQ-05: `TestRunStateReconcileNeverStartsOrStopsAContainer` (active with health checks, paused, journal `stopped` with all running); `TestObserveRunStateClassifiesEveryContainer` asserts inspect-only engine events.
- REQ-06: `TestStartupReconcileObservesRunStateLast`, `TestRunStateReconcileRunsOnItsOwnTickOnly` (injected tick, expiry wake performs no observation, interval constant 5 minutes).
- REQ-07: `TestRunStateReconcileSelectsOnlyDeployedLiveHostsWithAPlan`.
- REQ-08: `preview_host_run_state_concurrency_test.go`: (a) `TestRunStateReconcileYieldsToAnEmergencyStop`; (b) `TestRunStateReconcileLetsTheExpiryLoopDestroyAnotherPreview`; (c) `TestRunStateReconcileKeepsAStopFinishedDuringObservation` (controller stop and precheck short cut); (d) `TestRunStateReconcileSkipsAStartInFlight` (admitted during the block, and in flight before the pass); (e) `TestRunStateReconcileGenerationCatchesAStartFinishedDuringObservation`; (f) `TestRunStateReconcileNeverDelaysALifecycleCommand` (stop, start, extend, destroy each under 1 s while the pass is blocked); (g) `TestRunStateReconcileWritesOnceForTheSameObservation` (in a row and concurrently). Run under `-race` through `heavy`.
- REQ-09: `TestRunStateReconcileResetsTheTunnelOnlyWhenItRecordsStopped` (journal already `stopped` at reset time, resolver refuses without locating ingress, `running` resolves and does not reset).
- REQ-10: `TestRunStateReconcileWritesOnlyTheRunState` (full row comparison, extend keeps `stopped`, expiry destroys with one `expired` event, app destroy succeeds); real Docker removal of a stopped preview by `TestObservedStoppedPreviewIsRemovedCompletelyByRecover` and `TestRealDockerRecoverRemovesAStoppedPreview`.
- REQ-11: `TestRunStateReconcileWhilePaused`, REQ-08 (a).
- REQ-12: `TestLifecycleAfterTheReconcileRecordedStopped` (daemon), `TestLifecycleAfterAnUncorrectedRebootStopsNothingAndStartsEverything` (controller).
- REQ-13: `TestRunStateReconcilePublishesNothingAndKeepsTheProtocol`, zero-event assertions in the matrices, vector pin above, no `api/` change.
- REQ-14: `TestRunStateReconcileFailureAndRecovery` (a) to (d) plus the bounded observation deadline; (e) `TestObserveRunStateWithoutAValidPlanMakesNoEngineCall` (unparsable plan is `no_plan`) and the existing `TestDockerCLIInspectContainer` (malformed inspect answer is an error) with `TestObserveRunStateClassifiesEveryContainer` (an inspect error is `error`).
- REQ-15: `TestObserveRunStateInspectsOnlyDerivedNames`, `TestRunStateReconcileLogsOnlySafeFields`, real Docker foreign step in `TestRealDockerObserveRunStateAfterAnOutOfBandReboot`. No new capability, mount, port, network, env variable, image, credential or configuration key.
- REQ-16: `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` (all running; out-of-band `docker stop`; `docker kill` with exit code 137; gateway only; start from journal `stopped` keeps every container id and the check `passed`; `rm -f` app is `missing`; foreign app untouched with the same id; recover leaves nothing).

#### Open items

- None blocking S1. The REQ-12 daemon assertion of "start from a reconciled `stopped`" uses the fake controller; the real gateway, services, app and checks path is covered by the REQ-16 real Docker test.

### S3 implementation

Implementer: Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, 9 December 2026. Same worktree and branch, no commit made. S3 rows REQ-19 to REQ-24 are `review_ready`; none is `done`. The pre-existing uncommitted D-01a edit is kept. Version, CHANGELOG and user docs are left to S2.

#### Execution notes

- Test first: the vector, validator, journal and daemon report tests were written and seen failing (missing symbols, then wrong counts in the S1 matrices that expected zero events) before the code existed.
- The app contract was read from the app's frozen vectors and from app `runner-session.ts` (`answerRejectedEvent`): the app answers a bare `event_ack` for accepted, duplicate, ignored and permanently denied reports (logging the discarded code on its side), and an `error` with `runner_event_rejected` only for retryable failures. The runner therefore cannot tell a permanent denial from an acceptance; any `event_ack` is final and stops retries, which is the "permanent denials stop retrying" rule.
- The app's vectors were copied byte for byte (SHA-256 `829fa314…68c3` checked before and after); the stop-start pin `ee8eebf8…dc08` is unchanged.

#### Decisions

- I-10: the outbox is the existing journal `records` table, written in the same transaction as the `run_state` update (`RecordPreviewHostRunStateReport`). No journal migration, which the record did not prescribe.
- I-11: the envelope (id, `sent_at`, `runner_id`, payload) is fixed at commit time and every later send reuses those stored bytes, so reconnect replay and in-session retries are byte-identical. The test sink receives the decoded typed event; the client receives the stored envelope.
- I-12: in-session retry happens at the end of every reconcile pass (startup and every 5 minutes) for every unacked report, in addition to the existing reconnect replay. A stored record that no longer decodes or validates is skipped by the pass and left for replay rather than deleted.
- I-13: `observed_at` is the time right after the host's observation returned, truncated to UTC milliseconds; the event id is derived from it, so one committed transition has exactly one id.
- I-14: a paused runner still records and sends the report (REQ-24). This amends REQ-11's "journal only" wording for the `running` to `stopped` case only; pause still refuses every command.
- I-15: a report committed before an emergency stop is still delivered; the following reap then sends `preview_hosted_destroyed`, so the app sees `stopped` then `destroyed`, never the reverse.
- I-16: `OnEventAck` now returns after an `AckKind` error before logging; that is the only behaviour change for other event kinds (they were not logged on ack before and are not now).

#### Changed files

- `api/runner/v1/testdata/hosted_preview_run_state_report_v1_vectors.json` (new, byte copy of the app's vectors).
- `api/runner/v1/preview_hosted_run_state_report.go` (new): event type, canonical encoder, strict decoder, constructor, id helper.
- `api/runner/v1/hosted_preview_run_state_report_vectors_test.go` (new): pin, encoder, checksum, id, decode tests.
- `internal/validation/preview_hosted_run_state_report.go` and `_test.go` (new): report validator.
- `internal/journal/preview_host_run_state_report.go` and `_test.go` (new): atomic run-state plus outbox write; unacked-by-prefix query.
- `internal/daemon/preview_host_run_state_report.go` and `_test.go` (new): commit with report, delivery, send.
- `internal/daemon/preview_host_run_state_reconcile.go`: `observedAt` on the proposal, `commitPreviewHostRunState` seam, delivery at the end of the pass.
- `internal/daemon/daemon.go`: ack and rejection logs for report ids.
- `internal/daemon/preview_hosting_runtime_test.go`: the test sink captures run-state reports.
- `internal/daemon/preview_host_run_state_reconcile_test.go`: S1 matrices and REQ-13 test updated to expect exactly one report for `running` to `stopped`.
- `docs/development/runner-0.5.6.md` (this record).

#### Test evidence (9 December 2026)

- `go build ./...`: pass. `go vet ./...`: pass.
- `sh scripts/check.sh format names vet vuln sec`: pass (exit 0; govulncheck reports 0 called vulnerabilities).
- `go test -count=1 -json ./...` (report in the session scratchpad `s3-gotest.json`): exit 0, 9587 tests passed, 44 skipped, 0 failed, 64 packages ok.
- `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/ ./internal/journal/`: `ok` daemon 326.9 s, previewhost 4.1 s, journal 5.4 s.
- `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(ObserveRunState|StopStart|Recover|StopAndStart)' ./internal/previewhost/`: all six PASS, including `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` (20.2 s); `ok` 111.5 s.
- Leftovers after the real Docker run: 0 `our-preview-` containers, 0 networks, 0 volumes, 0 images labelled `com.ourplatform.test-image`.
- `sha256sum`: `hosted_preview_run_state_report_v1_vectors.json` `829fa31498bda37968622d08201c6ad6e68721f38f94b610c8df00ba1bfb68c3`; `hosted_preview_stop_start_v1_vectors.json` `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08` (unchanged).

#### Candidate coverage by requirement

- REQ-19: `api/runner/v1/hosted_preview_run_state_report_vectors_test.go` (pin, byte-for-byte encoder, checksum, id derivation and envelope id, strict decode rejects); `internal/validation/preview_hosted_run_state_report_test.go`.
- REQ-20: `TestRunStateReconcileFromJournalRunning` and `TestRunStateReconcileFromJournalStopped` (one report only for row (2)); `TestRunStateReportIsOnlyForRunningToStopped` (7 cases); `TestRunStateReportIsNotSentForAStopTheAppCommanded`; `TestRunStateReconcilePublishesOnlyTheStopReportAndKeepsTheProtocol` (six actions unchanged).
- REQ-21: `internal/journal/preview_host_run_state_report_test.go` (atomic commit survives reopen, missing host and full journal write neither); `TestRunStateReportIsNotRecordedWhenTheCommitFails`; `TestRunStateReportIsDurableBeforeDeliveryAndReplaysAfterARestart` (record and row present when the sink is called).
- REQ-22: `TestRunStateReportIsDurableBeforeDeliveryAndReplaysAfterARestart` (reopened daemon replays the same id and bytes, a later pass resends without a second record); `TestRunStateReportRetriesUntilTheAppAcknowledges` (rejection keeps it and resends identically, ack stops resends); `TestRunStateReportCarriesTheAppContractForACommittedStop`.
- REQ-23: `TestRunStateReportYieldsToEmergencyStopDestroyAndExpiry` (four subtests, including report then destroyed ordering); S1 concurrency tests unchanged; race run above.
- REQ-24: `TestRunStateReconcileWhilePaused`; `TestRunStateReportLogsOnlySafeFields`.

#### Open items

- The client send branch (`d.client.SendEvent` with the stored envelope) has no daemon unit test because the daemon tests have no client fake; the stored bytes it sends are the ones `replayUnacked` resends, which the restart test covers.
- App deployment of `a63496f43` was not verified by the implementer; D-01 keeps it as a master release step.

### S2 implementation

Implementer: Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, 9 December 2026. Same worktree and branch, on top of `27e4084`, no commit, push or tag. REQ-17 and REQ-18 are `review_ready`; neither is `done`. Scope per master decision D-01a: v0.5.3, v0.5.4 and v0.5.5 are never tagged; the whole stack since v0.5.2 ships once as v0.5.6; minimum app `a63496f43` (live on prod as image `sha-a63496f430d7` with migration `20261231296200_hosted_preview_run_state_report`).

#### Decisions

- I-17: `CHANGELOG.md` keeps the 0.5.3, 0.5.4 and 0.5.5 entries, moved under `## v0.5.6` as `### Included from 0.5.x (never released; ships in v0.5.6)` with their inner headings demoted one level. Nothing was deleted, so the history of each origin stays readable; `## v0.5.2` and older are untouched.
- I-18: user docs name 0.5.6 as the release that brings stop, start and the run state check ("prepared as the never released 0.5.5"), and "v0.5.2 or earlier" for previews without a restart plan, since no 0.5.3 to 0.5.5 binary ever reached an operator. The assistant browser note says it was prepared as 0.5.4 and first shipped in 0.5.6.
- I-19: the repository has no protocol document that lists events, so the new `preview_hosted_run_state` event is named in `docs/operations.md` (what the app sees, logs, retries) and its exact fields are listed in `docs/security.md`. No new protocol file was created.
- I-20: `release-0.5.4.md` and `release-0.5.5.md` get a "Superseded by release-0.5.6.md. Never tagged or released." note at the top and are otherwise kept as evidence. No `release-0.5.3.md` exists, so there is nothing to mark.
- I-21: `preview_deploy_v1_vectors.json` is listed in the release record's pins with its SHA-256, but noted as checked by the conformance tests and not pinned by a hash test, because no test pins it.
- I-22: GoReleaser `check` was not run: no local `goreleaser` binary or image exists and fetching one needs the network. The offline packaging tests and `prepare-release.sh` preflights below cover the version and tag checks.

#### Changed files

- `packaging/release-version`: `0.5.6`.
- `internal/daemon/daemon.go`: `Version = "0.5.6"`.
- `CHANGELOG.md`: new `## v0.5.6` (intro, Added, Changed, Upgrade notes, Known limits) with the 0.5.5, 0.5.4 and 0.5.3 entries included beneath it as never released.
- `docs/operations.md`: new "After a reboot or a Docker restart" subsection; Known limits sentence replaced; 0.5.6 and "v0.5.2 or earlier" wording; assistant browser version note.
- `docs/security.md`: new "Run state check after a reboot" subsection; stop and start heading names 0.5.6.
- `docs/configuration.md`: no new key; fixed 5 minute interval; link to operations.
- `docs/TESTING.md`: `TestRealDockerObserveRunStateAfterAnOutOfBandReboot`, the widened `-run` pattern, four leftover checks, and the non-Docker reconcile and report tests with the `829fa314…68c3` pin.
- `docs/development/release-0.5.6.md` (new): compatibility, changes grouped by origin, vector pins, checks run, operator guidance, known issues, link to `live-sitting-0.5.6.md`.
- `docs/development/release-0.5.4.md`, `docs/development/release-0.5.5.md`: superseded note.
- `docs/development/runner-0.5.6.md` (this record): REQ-17 and REQ-18 `review_ready`, Control, plan and this section.

#### Test evidence (9 December 2026)

- `go build ./...`: pass. `go vet ./...`: pass.
- `go test -count=1 -run TestSourceVersionIsTheDeclaredReleaseVersion ./internal/daemon/`: pass.
- `sh scripts/check.sh format names vet vuln sec`: exit 0; govulncheck reports 0 called vulnerabilities.
- `go test -count=1 -json ./...` (report in the session scratchpad `s2-gotest.json`): exit 0, 9587 tests passed, 44 skipped, 0 failed, 64 packages ok.
- `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/ ./internal/journal/`: `ok` daemon 328.0 s, previewhost 4.1 s, journal 5.3 s.
- `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(ObserveRunState|StopStart|Recover|StopAndStart)' ./internal/previewhost/`: all six PASS, including `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` (10.1 s); `ok` 106.6 s.
- Leftovers after the real Docker run: 0 `our-preview-` containers, 0 networks, 0 volumes labelled `com.ourplatform.preview-host`, 0 images labelled `com.ourplatform.test-image`.
- `sh packaging/tests/prepare_release_test.sh`: passed. `sh packaging/tests/published_tag_test.sh`: passed.
- `prepare-release.sh` preflight (no `.release` directory written): `v0.5.6-develop.1` on develop passes; `v0.5.6` on production passes; `v0.5.5-develop.1` is refused as a version mismatch.
- `sha256sum api/runner/v1/testdata/*.json`: run state `829fa31498bda37968622d08201c6ad6e68721f38f94b610c8df00ba1bfb68c3`, stop-start `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08`, blueprint draft `9b3807e4d226b35ebbfcbf410c4171140007d8c9e190fbec01ecbe81f6e69fb3`, blueprint `5934ffc7661058d05532fb5195bdf43ef98c00857349964c0df548b65fb0316b`, deploy `b0cfb1fe82daf3e7b95ac37c13032ccb8a8aa2ecf07e105c25e2981048f4da50`.
- App history: `a63496f43` contains `53c4e6a79` (redeploy_required) and `63e0d0baa` (blueprint draft).

#### Candidate coverage by requirement

- REQ-17: documentation only. `docs/operations.md#after-a-reboot-or-a-docker-restart` (records, never starts or stops, startup and 5 minute cadence, app notice, one Start by a person or a lease); `docs/TESTING.md` real Docker test and leftover checks; `docs/security.md#run-state-check-after-a-reboot`; `docs/configuration.md` no new key; event named per I-19. The behaviour the docs describe is covered by the S1 and S3 tests listed above.
- REQ-18: `TestSourceVersionIsTheDeclaredReleaseVersion` (version equals `packaging/release-version`); `prepare_release_test.sh` and the preflights (tag core equals release-version); `CHANGELOG.md` `## v0.5.6`; `docs/development/release-0.5.6.md`. No test checks the CHANGELOG text; the reviewer reads it.

#### Open items

- GoReleaser `check` (I-22) and the live sitting (`live-sitting-0.5.6.md`) remain for the master.
- Tagging and publishing v0.5.6 are master steps; nothing was committed, pushed or tagged.

### S2 repair 1

Implementer: Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, 9 December 2026. One directed repair of F-01 to F-05 from "S2 review", plus the optional N-S2-R2. Docs only; no code, test or version change. Same worktree, on top of `27e4084`, uncommitted; nothing committed, pushed or tagged. REQ-18 is `review_ready`, not `done`.

#### Evidence checked before editing

- `git show v0.5.2:internal/remoteconfig/local.go`: `decoder.KnownFields(true)` at line 88; the v0.5.2 `Local` struct has no `supervisor`, job admission, `preview_blueprint_draft` or `assistant_browser` field. HEAD `Local` adds `PreviewBlueprintDraft`, `AssistantBrowser`, `Supervisor` and inline `config.JobAdmissionConfig` (`max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation`, `host_memory_reserve_mb`, `internal/config/job_admission.go:40-43`). `configure` only carries the job admission keys over (`cmd/meltora-runner/configure_command.go:471`), so they are set by hand.
- Journal: `git log v0.5.2..HEAD -- internal/journal/` gives `a2b9c7f` (0.5.3, adds `active_leases.go`: copies `active_lease` into `active_leases` and drops the old table), `7272dca` (0.5.5, `ensurePreviewHostRunColumns`: `run_state` and `restart_plan`) and `27e4084` (0.5.6, `RecordPreviewHostRunStateReport`, no `CREATE` or `ALTER`). The `CREATE TABLE`/`ADD COLUMN` sets at `v0.5.2` and HEAD differ only by `active_lease` to `active_leases` plus the dynamic `run_state`/`restart_plan` additions. So 0.5.6 itself has no schema change.
- Ranges: `git log --oneline be77dd7..bba1494` starts at `74e291d` and ends at `bba1494` (11 commits); `git log --oneline bba1494..11d2215` gives exactly `7272dca`, `1f59c40`, `d7fef46`, `11d2215`; `74e291d^` is `be77dd7`. `v0.5.2..be77dd7` (24 commits, first `c09e505`) already included its first commit.
- Vectors: `git diff --name-status v0.5.2 HEAD -- api/runner/v1/testdata` adds `agent-capability-login-vectors.json` (`c09e505`), `heartbeat-job-capacity-vectors.json` (`a2b9c7f`), the stop-start and run-state vectors, `preview_blueprint_draft_v1_vectors.json`, the `preview_blueprint_draft_v1/` set (12 files, `74e291d`) and the `assistant_browser_v1/` set (`5eae1da`).
- `sha256sum`: `heartbeat-job-capacity-vectors.json` `f3a70cb0a6db75391f3eef66c81198723d5224a00c2c23181c022f8dd2dfacd6`, `agent-capability-login-vectors.json` `26698e5315cf5b2478843e91669e52757a2b55f76a0dcea01744df74bfbf5e6f`; neither hash appears in any `*.go` file, and `job_capacity_vectors_test.go:24` and `agent_capability_login_vectors_test.go:12` read the files. The five existing table hashes still match.
- `sha256sum -c` over every entry of `assistantBrowserPinnedFixtures`: 43 of 43 OK. Over every entry of `previewBlueprintDraftPinnedFiles`: 13 of 13 OK.
- Correction to the review's count: the `assistant_browser_v1/` set has **43** files, not 46. `find testdata/assistant_browser_v1 -type f` and `git ls-files` both give 43 (21 `valid/`, 22 `invalid/`), the map has 43 entries, and the test itself fails unless the counts are 21 and 22.
- N-S2-R2: `internal/journal/preview_host_run_state_report.go:22-56` writes the run state update and `INSERT OR IGNORE INTO records` in one `BEGIN IMMEDIATE` transaction; the daemon calls it only for a committed `running` to `stopped`.

#### Changes by finding

- **F-01** `CHANGELOG.md` `## v0.5.6` "Upgrade notes": the false bullet now says 0.5.6 itself adds no configuration key and no journal schema change (the report uses the existing outbox), then lists what an operator coming from v0.5.2 gets: the 0.5.3 `active_lease` to `active_leases` migration, the 0.5.5 run state and restart plan columns, the 0.5.3 keys `supervisor`, `max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation`, `host_memory_reserve_mb`, and the 0.5.4 `preview_blueprint_draft` and `assistant_browser` blocks. The dangling "0.5.3 and 0.5.4 upgrade notes below" pointer is gone; the rollback bullet points only at the 0.5.3 upgrade notes, which exist. `release-0.5.6.md` "State migration" now names the lease table move (`internal/journal/active_leases.go`) instead of "0.5.3 saves job leases in the journal" (v0.5.2 already saved one).
- **F-02** All three rollback texts now say v0.5.2 refuses unknown keys and list every key to clear: `supervisor` (via `configure --supervisor auto` or removal), the four job admission keys, and the two 0.5.4 blocks: `CHANGELOG.md` v0.5.6 upgrade notes, `release-0.5.6.md` "Going back to v0.5.2 by hand" (also cites `KnownFields(true)` at v0.5.2), and `docs/operations.md` (now a three-item list).
- **F-03** `docs/operations.md`: "Going back below `v0.5.3`" is now "Going back from `v0.5.6` to `v0.5.2`"; "Before upgrading to 0.5.3 or later" is now "Before upgrading from `v0.5.2` to `v0.5.6`"; "A runner older than `v0.5.3`" is now "`v0.5.2`". The automatic rollback sentence now says it comes before any configure or edit, so it does not meet "these keys". `grep -n 'v0\.5\.3'` over the user docs now finds nothing.
- **F-04** `release-0.5.6.md` "Vector pins": new "Pinned by" column; rows added for `heartbeat-job-capacity-vectors.json` and `agent-capability-login-vectors.json` with their hashes, both "conformance tests only"; one row each for the `assistant_browser_v1/` set (43 files, `assistantBrowserPinnedFixtures`) and the `preview_blueprint_draft_v1/` set (12 files, `previewBlueprintDraftPinnedFiles`, also added since v0.5.2 and missing before). The intro sentence no longer says "all files except the hosting deploy vectors are pinned"; it names the three conformance-only files and the two per-file pinned sets. The "Checks run" vector row records the `sha256sum -c` results.
- **F-05** `release-0.5.6.md` headings: 0.5.4 is `be77dd7..bba1494`, 0.5.5 is `bba1494..11d2215`. The 0.5.3 heading `v0.5.2..be77dd7` already includes its first commit, and the 0.5.6 heading lists commits, not a range. No other range appears in `release-0.5.6.md`, `CHANGELOG.md`, `operations.md` or `security.md`.
- **N-S2-R2** `docs/security.md` "Run state check after a reboot": "It changes only the run state in the journal and, when it records `stopped`, writes one report record to the journal outbox in the same transaction."

Not changed: the folded 0.5.3 CHANGELOG upgrade notes still say "below v0.5.3" and "older than v0.5.3" as preserved history (I-17, like N-S2-R3); the top-level v0.5.6 note carries the correct v0.5.2 steps. N-S2-R1 (job admission keys not in `configuration.md`) stays a follow-up.

#### Commands run (9 December 2026)

| Command | Result |
| --- | --- |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `sh scripts/check.sh format names vet` | exit 0 |
| `go test -count=1 ./internal/daemon/ -run TestSourceVersion` | 1 passed |
| `go test -count=1 ./api/runner/v1/ -run 'Pinned\|Vectors\|Capacity\|Login'` | 55 passed |
| `sh packaging/tests/prepare_release_test.sh` | exit 0, "prepare release tests passed" |
| `sh packaging/tests/published_tag_test.sh` | exit 0, "published tag tests passed" |
| `sha256sum` and `sha256sum -c` as above | all hashes in the table match; 43/43 and 13/13 fixture hashes OK |

#### Candidate coverage

- REQ-18: unchanged from "S2 implementation" (version test, packaging tests, CHANGELOG and release record read by the reviewer). The pin table hashes are backed by the hash tests named in the table and by the `sha256sum` runs above.

### S2 planner takeover

Planner: Opus 5.5 (`claude-opus-5-5`), coordinating session, 9 December 2026. Repair 1 failed re-review on F-06, so the planner fixed it directly. Docs only; uncommitted on top of `27e4084`.

Evidence: `v0.5.2:internal/config/config.go:236` and `v0.5.2:internal/remoteconfig/local.go:88` both call `decoder.KnownFields(true)`. At HEAD, `config.Config` and `remoteconfig.Local` both carry `preview_blueprint_draft`, `assistant_browser` and the inline `JobAdmissionConfig` keys, so each can be set in either file. `supervisor` was already a field of v0.5.2 `config.Config` (`v0.5.2:internal/config/config.go:37`), so it is unknown to v0.5.2 only in `runner.local.yaml`.

Changes:

- `CHANGELOG.md` v0.5.6 upgrade notes: the configuration bullet says `supervisor` is added to `runner.local.yaml` and no longer calls the other keys `runner.local.yaml` keys. The rollback bullet says v0.5.2 refuses unknown keys in `runner.local.yaml` or `/etc/meltora-runner/config.yaml`, removes `supervisor` from `runner.local.yaml` only, and removes the job admission keys and both blocks from whichever file holds them.
- `docs/development/release-0.5.6.md` "Configuration": the keys can be in either file, and `supervisor` is new only in `runner.local.yaml`. "Going back to v0.5.2 by hand": cites both strict decoders and gives the same per-file steps.
- `docs/operations.md` rollback list: both files must hold none of the new keys. `supervisor` applies to `runner.local.yaml` only, and the other keys come out of whichever file holds them.

Checks (9 December 2026): `go build ./...`, `go vet ./...`, `sh scripts/check.sh format names vet`, `TestSourceVersionIsTheDeclaredReleaseVersion` (1 passed), `prepare_release_test.sh` and `published_tag_test.sh` all pass.

## Reviewer requirement review

## S1 review

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent (fresh; did not write the code), 9 December 2026. Reviewed the uncommitted diff and the untracked files on `feat/runner-0.5.6` over `11d2215` against D-01 to D-14, REQ-01 to REQ-16, the risk register and the S1 constraints. The "S1 implementation" section (I-01 to I-09) was read as claims and checked against the code and the tests. Background read: `runner-15r.md` D-07 as amended, the S2 review F-01 and its repair and re-review. No product code was changed. The runner has no UI, so no prototype or browser check applies.

Verdict: **changes_requested**. Fourteen IDs are `implemented`. REQ-08 and REQ-11 are `partial` because of F-01: the periodic pass runs on the expiry loop's goroutine, so while it observes, the expiry loop can neither destroy an expired preview nor reap an emergency-stopped one.

### Commands run (reviewer, 9 December 2026)

| Command | Result |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `go test -count=1 ./...` | 9552 passed in 69 packages, exit 0 (the browsermask flake did not occur) |
| `sh scripts/check.sh format names vet` | exit 0 |
| `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/ ./internal/journal/` | `ok` daemon 309.0 s, previewhost 4.1 s, journal 4.9 s |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(ObserveRunState\|StopStart\|Recover\|StopAndStart)' ./internal/previewhost/` | six PASS, including `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` (10.1 s); `ok` 106.6 s |
| Leftovers: `docker ps -a --filter name=our-preview-`, `docker network ls --filter name=our-preview-`, `docker volume ls --filter label=com.ourplatform.preview-host`, `docker images --filter label=com.ourplatform.test-image`, `docker ps -a --filter label=com.ourplatform.preview-host=runner-real-056o` | all 0 |
| `sha256sum api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` | `ee8eebf8…dc08` (unchanged); `preview_deploy_v1_vectors.json` unchanged (`git status -- api/` clean) |
| `git diff HEAD --stat -- api packaging CHANGELOG.md internal/journal` | empty; `packaging/release-version` is still `0.5.5` |

### Per-requirement verdicts

| ID | Verdict | Evidence |
| --- | --- | --- |
| REQ-01 | implemented | `docker_run_state_observe.go:10-53`: inspects `restartContainerNames` (`docker_run_state.go:51-59`: gateway, `prefix-svc-<name>` in plan order, then app) with `InspectContainer` only. An invalid plan returns `RunStateObservation{}` before any engine call. The first `error` stops inspection and marks the rest `error` (I-02). Tests: `TestObserveRunStateInspectsGatewayPlanServicesAndAppInOrderOnly`, `TestObserveRunStateClassifiesEveryContainer` (inspect-only events), `TestObserveRunStateWithoutAValidPlanMakesNoEngineCall` (nil, schema 2, `{`, `null`), `TestObserveRunStateTimeoutMarksTheContainerAndStopsInspecting`. |
| REQ-02 | implemented | `run_state_observation.go:45-64`: `ProvesStopped` needs a valid plan and every container `stopped`. `TestRunStateReconcileFromJournalRunning` (7 rows) asserts the run state, no write when unchanged, no controller call beyond observation, and zero events. The decision table is in `run_state_observation_test.go`. |
| REQ-03 | implemented | `ShowsOwnedRunning` needs an owned `running` and no `error`; a foreign container never counts as running. Test: `TestRunStateReconcileFromJournalStopped` (8 rows, including the running-foreign row 6 and the owned-running-plus-error row 8). |
| REQ-04 | implemented | `TestRunStateReconcileIsCauseAgnostic`: a new `Daemon` on the reopened journal leaves `updated_at` identical; a reboot gives `stopped`; a clamped stop is corrected by the next pass. A grep over `internal` and `cmd` finds no code that reads `boot_id` or a daemon start time. |
| REQ-05 | implemented | The observation is inspect-only (REQ-01). `TestRunStateReconcileNeverStartsOrStopsAContainer`: three passes, both active with health checks and paused, make no controller call. With journal `stopped` and every container running, the pass records `running` and touches nothing. |
| REQ-06 | implemented | The startup pass is the last step of `reconcilePreviewHostsAtStartup` (`preview_hosting_runtime.go:415-427`). The periodic pass has its own `select` case with an injectable tick, and `previewHostRunStateInterval` is 5 min (`:486-500`). Tests: `TestStartupReconcileObservesRunStateLast` (list, orphan recover, expired recover, uncertain recover, observe), `TestRunStateReconcileRunsOnItsOwnTickOnly`. |
| REQ-07 | implemented | `previewHostRunStateCandidates` (`preview_host_run_state_reconcile.go:86-121`) selects only `deployed`, unexpired, not in flight, with a plan that `ParseRestartPlan` accepts. Test: `TestRunStateReconcileSelectsOnlyDeployedLiveHostsWithAPlan` (nine out-of-scope rows keep their `updated_at`). |
| REQ-08 | partial | The commit logic is correct (see "Concurrency analysis"), and tests (a) to (g) pass under `-race`. Not met: (b) requires that "the expiry loop destroys an expired B meanwhile". The periodic pass runs synchronously inside `previewHostExpiryLoop` (`preview_hosting_runtime.go:496-500`), so the loop cannot run `expirePreviewHosts` until the pass returns. `TestRunStateReconcileLetsTheExpiryLoopDestroyAnotherPreview` calls `expirePreviewHosts` from the test goroutine, so the loop is never exercised. See F-01. |
| REQ-09 | implemented | The tunnel is reset only for committed `stopped` transitions, after the journal write (`:76-82`). `TestRunStateReconcileResetsTheTunnelOnlyWhenItRecordsStopped` checks that the journal already says `stopped` at reset time, that the resolver refuses without `IngressAddress`, that `running` resolves without a reset, and that a no-op pass resets nothing. See N-01. |
| REQ-10 | implemented | The commit writes only `State: deployed` (unchanged) and `RunState` (`:164-166`). `TestRunStateReconcileWritesOnlyTheRunState` compares the full row; extend keeps `stopped`; expiry destroys with one `expired` event; the app destroy succeeds. Real Docker removal: `TestRealDockerRecoverRemovesAStoppedPreview` and the final `Recover` in the REQ-16 test, which leaves nothing. |
| REQ-11 | partial | Met: a paused pass writes the run state and keeps the pause, a following start gets `runner_paused`, and no ack or event is sent (`TestRunStateReconcileWhilePaused`). The emergency stop marks `destroying` in under 1 s, and the pass writes nothing afterwards (`TestRunStateReconcileYieldsToAnEmergencyStop`). Not met: "destroying and then destroyed as today". `emergencyStopPreviewHosts` relies on `wakePreviewHostReaper`, and the expiry loop is the only reaper (`reapPreviewHosts` is called only from `destroySelectedPreviewHosts`). A pass in progress therefore delays the container teardown of an emergency stop for the rest of the pass. See F-01. |
| REQ-12 | implemented | `TestLifecycleAfterTheReconcileRecordedStopped`: the stop makes zero controller calls; the start reports `started` with checks and ends `running`. `TestLifecycleAfterAnUncorrectedRebootStopsNothingAndStartsEverything`: no `docker stop`, every container started, two checks. The REQ-16 test covers a real start from journal `stopped`. |
| REQ-13 | implemented | `TestRunStateReconcilePublishesNothingAndKeepsTheProtocol` (zero events, the same six actions); zero-event assertions in both matrices; the pins are unchanged and `api/` is untouched (commands above). |
| REQ-14 | implemented | `TestRunStateReconcileFailureAndRecovery`: (a) one WARN per pass for two unobservable hosts, then `stopped` after recovery; (b) startup writes nothing and the periodic pass corrects it; (c) a journal write error is returned, the row is unchanged, the tunnel is not reset, and the next pass writes; (d) a cancelled context returns before the commit (`:59-61`), and the observation deadline is at most 30 s. (e) `ParseRestartPlan` rejects bad input without panicking; `runStateRole` is safe because there are always at least two names; an inspect error is `error`. |
| REQ-15 | implemented | Names come only from `ResourcePrefix` and the validated plan service names (`restart_plan.go:63`), and there is no list call. The label check is `ownsContainer` (runner id and preview id). Tests: `TestObserveRunStateInspectsOnlyDerivedNames`; the real Docker foreign step (the foreign container stays running with the same id); `TestRunStateReconcileLogsOnlySafeFields` (allowed keys only; no plan, idempotency key or preview key). The loop's `err` attribute carries journal errors only, because the observation never returns Docker text. The diff adds no capability, mount, port, network, env variable, image or configuration key. |
| REQ-16 | implemented | `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` passes. It uses out-of-band `docker stop`, `docker kill` (exit code 137 asserted) and a gateway-only `docker start`, only on its own containers (runner `runner-real-056o`). The start from journal `stopped` keeps every container id, the check passes and the gateway serves. `rm -f` of the app gives `missing`, and the foreign app container is untouched. Cleanup runs through `t.Cleanup` and `Recover`, and every leftover check is 0. The step order of I-09 is acceptable. |

### Concurrency analysis (verified)

- Generation bumps, all under `previewHostMu`:
  - `admitHostedPreviewLifecycleLocked` (`preview_hosted_lifecycle_command.go:101-103`): for every found row, before the precheck. This covers stop, start, extend and destroy, including precheck short cuts and in-flight conflict answers.
  - `markPreviewHostRunningLocked` (`preview_hosted_start_command.go:57`): also when the row is already `running`.
  - `markPreviewHostsDestroyingLocked` (`preview_hosting_runtime.go:250`): emergency stop, expiry and the startup destroy, including in-flight hosts it skips.
- Paths without a bump, and why they are safe:
  - Deploy: the row is `deploying` and in flight, so it is never a candidate.
  - Uncertain proof and the reaper: they act only on `uncertain` or `destroying` rows, which fail the `deployed` recheck, and they never return a row to `deployed`.
  - Orphan sweep: it touches only untracked ids.
  - Start's final write, and the restore on `NoStartIssued`: both happen in the same critical section that releases the in-flight start, after admission already bumped.
  - Paused, lease and policy refusals: they act on nothing.
  - Stop, extend and destroy: they hold `previewHostMu` across `ApplyLifecycle`, so they cannot interleave with a commit.
- Commit: the recheck covers state, expiry, the same `run_state`, no work in flight, the same lifecycle generation and the same emergency generation (`:178-188`). The global sequence rules out an ABA match after pruning. Pruning happens only in the snapshot, and passes are serialised.
- Deadlock: `previewHostRunStateMu` is taken only by `reconcilePreviewHostRunStates`, and the only lock order is `previewHostRunStateMu` then `previewHostMu`. Neither caller holds `previewHostMu` or `previewHostReapMu`; `proveUncertainPreviewDeploys` releases `previewHostReapMu` before the startup pass. A deadlock is therefore impossible. `previewHostRunStateWarned` is accessed only under `previewHostRunStateMu`, and the race run is clean.
- Lifecycle commands: the observation holds no daemon lock. The snapshot and the commit hold `previewHostMu` only for journal reads and writes, so no command is delayed beyond that (REQ-08 (f): under 1 s each). The only delay is to the expiry loop's own work (F-01).

## Review findings and repair

- **F-01 (REQ-08 (b), REQ-11, D-08, risk register "must never delay an emergency stop"). The periodic pass blocks the expiry loop and the emergency-stop reaper.**
  - Evidence:
    - `previewHostExpiryLoop` (`internal/daemon/preview_hosting_runtime.go:496-500`) calls `reconcilePreviewHostRunStates` inline in its `select`.
    - The expiry loop is the only caller of `expirePreviewHosts`, and therefore of `reapPreviewHosts`. `emergencyStopPreviewHosts` (`:219-233`) only marks rows `destroying` and calls `wakePreviewHostReaper`.
    - So while a pass observes, an expired preview is not destroyed and an emergency-stopped preview's containers keep running. The single buffered wake is handled only when the pass returns.
    - The delay is bounded by `previewHostRunStateObserveTimeout`: 30 s per candidate, up to `max_concurrent` × 30 s (90 s with the defaults). A slow Docker is the realistic trigger, for example a host overloaded by the runaway preview that caused the emergency stop.
    - D-08 says the observation "never delays an emergency stop, an expiry or a lifecycle command". REQ-08 (b) requires "the expiry loop destroys an expired B meanwhile".
    - The test for (b) calls `expirePreviewHosts` from the test goroutine, so it does not exercise the production wiring.
  - Correction:
    - Run the periodic pass off the expiry loop's goroutine. For example, add a `previewHostRunStateLoop` goroutine with its own ticker (keep `previewHostRunStateTick` injectable), start it next to `previewHostExpiryLoop` (`daemon.go:564`), and keep `previewHostRunStateMu` serialising passes.
    - Keep the startup pass ordered after the orphan sweep, the destroy and the uncertain proof (REQ-06). Either the new goroutine runs it after a "startup reconcile done" signal, or it stays inline and the record states that it can delay only the first expiry tick.
    - Optionally, stop observing further candidates once `previewHostEmergencyGeneration` changes, since those observations can no longer commit.
  - Verification scenario:
    - A daemon test runs the production loop or loops with an injected run-state tick, a fake controller, and the observation of preview A blocked on a hook.
    - While A is blocked:
      1. Insert an expired deployed preview B and call `wakePreviewHostReaper()`. Assert that the controller records `recover B` and that B reaches `destroyed`.
      2. Call `emergencyStopPreviewHosts` with a second live preview C. Assert that the controller records `recover C` and that C reaches `destroyed` before the hook is released.
    - Release the hook and assert that the pass writes nothing for A.
    - Run the test under `-race` through `heavy`.
- **N-01 (REQ-09, D-13, non-blocking).** `resetPreviewTunnel` runs after `previewHostMu` is released (`preview_host_run_state_reconcile.go:76-79`), while every other path resets inside the lock. If a start is admitted between the commit and the reset, the pass resets the streams of a starting preview. This is harmless: the streams reconnect, and the gateway is not up yet. Consider resetting inside `commitPreviewHostRunStates`, right after a successful `stopped` write.
- **N-02 (non-blocking).** The WARN "hosted preview run state unobservable" counts only hosts with an inspect `error`. A pass where every container is `missing` gets only the per-host missing or foreign WARN. This matches D-14.

## S1 repair 1

Implementer: Opus 5.5 (`claude-opus-5-5`), `develop-implementer` subagent, directed repair attempt 1, 9 December 2026. Worktree `app-runner.worktrees/runner-056`, branch `feat/runner-0.5.6`, HEAD `11d2215`; nothing committed. Scope: F-01 (blocking) and N-01 (recommended). N-02 stays a note.

### Changes

- `internal/daemon/preview_host_run_state_loop.go` (new):
  - `startPreviewHostLoops(ctx)` starts the expiry loop and a new `previewHostRunStateLoop` as two goroutines, both tracked by `previewHostLoops` (`sync.WaitGroup`). It replaces `go d.previewHostExpiryLoop(spoolCtx)` in `Run` (`daemon.go`).
  - `previewHostRunStateLoop` waits for a `startupDone` channel that the expiry loop closes after the startup steps. It then runs the startup pass, then one pass per tick (`previewHostRunStateTick` stays injectable; otherwise a 5 minute ticker). It returns on context cancellation.
- `internal/daemon/preview_hosting_runtime.go`:
  - `previewHostExpiryLoop(ctx, startupDone)` no longer runs any run-state pass. It closes `startupDone` after `reconcilePreviewHostsAtStartup` and handles only expiry ticks and reaper wakes.
  - `reconcilePreviewHostsAtStartup` is back to its 0.5.5 form (orphan sweep, destroy of `deploying` and expired rows, uncertain proof). The startup run-state pass now runs on the run-state goroutine, still strictly after those steps (REQ-06).
  - `emergencyStopPreviewHosts` calls the registered pass abort (below) under `previewHostMu`.
- `internal/daemon/preview_host_run_state_reconcile.go`:
  - Each pass derives `passCtx` from its context. The candidate snapshot registers the pass's cancel as `previewHostRunStateAbort` under `previewHostMu`; a deferred `clearPreviewHostRunStateAbort` removes it. Observations use `passCtx`. When `passCtx` is cancelled but the parent context is not (an emergency stop), the pass stops observing and returns `nil` without committing.
  - N-01: the tunnel reset for a recorded `stopped` moved into `commitPreviewHostRunStates`, right after the successful journal write and still under `previewHostMu`.
- `internal/daemon/daemon.go`: fields `previewHostRunStateAbort` (`context.CancelFunc`, guarded by `previewHostMu`) and `previewHostLoops` (`sync.WaitGroup`). `Run` defers `d.previewHostLoops.Wait()` between `stopPreviewTunnel` and `stopSpool`, so on shutdown the loops' context is cancelled first, then both loops are awaited, and only then is the tunnel stopped and the journal closed.
- Tests:
  - `internal/daemon/preview_host_run_state_concurrency_test.go`: `TestRunStateReconcileLetsTheExpiryLoopDestroyAnotherPreview` (direct `expirePreviewHosts` call) replaced by `TestRunStateLoopNeverHoldsUpTheExpiryLoopOrAnEmergencyStop`. New: `TestRunStateReconcileStopsObservingAfterAnEmergencyStop`, `TestRunStateLoopStopsCleanlyOnShutdown`.
  - `internal/daemon/preview_host_run_state_reconcile_test.go`: `TestRunStateReconcileIsCauseAgnostic` (a) and (b), `TestStartupReconcileObservesRunStateLast`, `TestRunStateReconcileRunsOnItsOwnTickOnly` and `TestRunStateReconcileFailureAndRecovery` "docker unavailable at startup" now run the real loops through `startPreviewHostLoopsForTest` instead of calling `reconcilePreviewHostsAtStartup`, which no longer contains the pass.
  - `internal/daemon/preview_host_run_state_support_test.go`: helpers `startPreviewHostLoopsForTest` (cancel and wait for both loops on cleanup), `waitUntil`, `awaitRunStatePasses` (waits until the pass that observed has released `previewHostRunStateMu`).
  - `internal/daemon/preview_hosting_runtime_test.go`: `TestPreviewHostExpiryLoopReconcilesAndWakesOnEmergencyStopWhilePaused` passes a `startupDone` channel to the new signature (one line).

### Decisions

- R1-01: two goroutines with a `startupDone` channel, rather than keeping the startup pass inline. The expiry loop never waits on a run-state pass, including the startup pass. Ordering for REQ-06 is preserved because the run-state loop cannot start before the expiry loop closes `startupDone`, and `TestStartupReconcileObservesRunStateLast` checks the order through the real loops.
- R1-02: `previewHostRunStateMu` still serialises passes (startup, ticks and any direct call). No lifecycle path and no loop other than the run-state loop takes it.
- R1-03: early abort on emergency stop is implemented. The pass registers its cancel under `previewHostMu` in the same critical section as the candidate snapshot, so an emergency stop either happens before the snapshot (and the snapshot sees the new generation) or cancels the pass. Cancelling an in-flight inspect also stops a slow Docker inspect from competing with the emergency teardown. The emergency generation check in the commit stays as the correctness guard; the abort only saves work.
- R1-04: shutdown waits for both preview host loops. The expiry loop was previously not awaited; it is now, because both loops share the same tracked start and the journal must not be closed under a running pass. Each loop returns on context cancellation, the observation uses that context (the Docker CLI is cancelled with it), and the journal and controller calls in the expiry loop already take the context. Risk accepted: a controller call that ignored cancellation would now delay `Run`'s return; no such call is known.
- R1-05 (N-01): done. The reset moved inside the locked commit. No new lock order: hosted lifecycle commands already call `resetPreviewTunnel` while holding `previewHostMu` (`preview_hosted_lifecycle_command.go`, destroy path), and `markPreviewHostsDestroyingLocked` does the same.
- R1-06: REQ-06's wording "periodic passes run ... from the expiry loop" is now met by the separate run-state loop with its own injectable tick. The intent (5 minute cadence, no inspection on an expiry tick) is unchanged and tested.

### Test evidence (9 December 2026)

- Test first: the new and updated tests failed to compile before the implementation (`startPreviewHostLoops`, `previewHostLoops`, `previewHostRunStateAbort` undefined; `previewHostExpiryLoop` arity).
- Mutation checks, both reverted:
  - Making the expiry loop wait for `previewHostRunStateMu` before each expiry (the old inline behaviour): `TestRunStateLoopNeverHoldsUpTheExpiryLoopOrAnEmergencyStop` fails with "timed out waiting for the expiry loop to destroy the expired preview".
  - Removing the abort call in `emergencyStopPreviewHosts`: `TestRunStateReconcileStopsObservingAfterAnEmergencyStop` fails with "the observation was not cancelled by the emergency stop".
- Verification scenario of F-01 (`TestRunStateLoopNeverHoldsUpTheExpiryLoopOrAnEmergencyStop`): the real loops run with an injected run-state tick; the startup pass completes; the tick's observation of preview A blocks on a hook that ignores its context. While A is blocked: an expired preview B is inserted and the reaper woken, and B reaches `destroyed` (`recover preview-expired`); an emergency stop returns in under 1 s, and the live preview C and A both reach `destroyed` (`recover preview-live`, `recover preview-1`) before the hook is released. After release the pass writes nothing for A (full row equal), logs no transition and resets no tunnel.
- `go build ./...`, `go vet ./...`: pass.
- `go test -count=1 ./...` (JSON report): 9554 tests passed, 0 failed, exit 0 (the `internal/browsermask` flake did not occur).
- `sh scripts/check.sh format names vet`: exit 0.
- `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/ ./internal/journal/`: `ok` daemon 326.8 s, previewhost 4.1 s, journal 5.0 s.
- `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(ObserveRunState|StopStart|Recover|StopAndStart)' ./internal/previewhost/`: six PASS, including `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` (10.5 s); `ok` 101.1 s.
- Leftovers after the real Docker run: 0 `our-preview-` containers, 0 networks, 0 volumes labelled `com.ourplatform.preview-host`, 0 images labelled `com.ourplatform.test-image`, 0 containers labelled for `runner-real-056o`.
- `hosted_preview_stop_start_v1_vectors.json` still `ee8eebf8…dc08`; `git status -- api/ packaging/ CHANGELOG.md` is clean.

### Candidate coverage

- REQ-08 (b): `TestRunStateLoopNeverHoldsUpTheExpiryLoopOrAnEmergencyStop` (real loops). (a), (c) to (g) unchanged, plus `TestRunStateReconcileStopsObservingAfterAnEmergencyStop`.
- REQ-11 ("destroying and then destroyed as today" while a pass observes): `TestRunStateLoopNeverHoldsUpTheExpiryLoopOrAnEmergencyStop`; pause behaviour unchanged (`TestRunStateReconcileWhilePaused`).
- REQ-06: `TestStartupReconcileObservesRunStateLast` and `TestRunStateReconcileRunsOnItsOwnTickOnly`, both through the real loops now.
- REQ-09 with N-01: `TestRunStateReconcileResetsTheTunnelOnlyWhenItRecordsStopped` (journal already `stopped` at reset time; still passes with the reset inside the lock).
- REQ-14 (d) and shutdown: `TestRunStateLoopStopsCleanlyOnShutdown` (both loops return within 5 s of cancellation while an observation is in progress; nothing written).

### Open

- None blocking. N-02 stays a note.

## S1 re-review

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent, 9 December 2026. This was a fresh review: the reviewer wrote neither the code nor the repair. Scope:

- the full uncommitted diff and the untracked files on `feat/runner-0.5.6` over `11d2215`;
- checked against D-01 to D-14, REQ-01 to REQ-16 and the risk register.

The "S1 implementation", "S1 review" and "S1 repair 1" sections were treated as claims and checked against the source and the tests. No product code was changed. The runner has no UI, so no prototype or browser check applies.

Verdict: **done**. Every S1 ID is `implemented`, F-01 is resolved, and no new blocking finding was found.

### Commands run (re-reviewer, 9 December 2026)

| Command | Result |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `sh scripts/check.sh format names vet` | exit 0 |
| `go test -count=1 -json ./...` | 9554 passed, 0 failed, no package failure (the browsermask flake did not occur) |
| `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/ ./internal/journal/` | `ok` daemon 329.9 s, previewhost 4.1 s, journal 21.8 s |
| `~/.local/bin/heavy go test -race -count=20 -run 'TestRunStateLoop\|TestRunStateReconcileStopsObserving' ./internal/daemon/` | `ok` 6.9 s (20 iterations; no race, no failure) |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(ObserveRunState\|StopStart\|Recover\|StopAndStart)' ./internal/previewhost/` | six PASS, including `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` (10.0 s); `ok` 99.8 s |
| Leftover checks after the real Docker run (the five listed below) | all 0 |
| `sha256sum api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` | `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08` (unchanged) |
| `git status --short -- api packaging CHANGELOG.md internal/journal` | empty; `packaging/release-version` is `0.5.5` |

Leftover checks:

- containers named `our-preview-`;
- networks named `our-preview-`;
- volumes labelled `com.ourplatform.preview-host`;
- images labelled `com.ourplatform.test-image`;
- containers labelled for the test runner `runner-real-056o`.

### F-01 verification (production wiring)

- **Separate goroutine.**
  - `Run` calls `startPreviewHostLoops(spoolCtx)` (`preview_host_run_state_loop.go:8-22`). It starts `previewHostExpiryLoop` and `previewHostRunStateLoop` as two goroutines, both tracked by `previewHostLoops`.
  - `previewHostExpiryLoop` (`preview_hosting_runtime.go:479-499`) no longer calls `reconcilePreviewHostRunStates`. It handles only expiry ticks and reaper wakes.
  - The run-state loop has its own 5 minute ticker, or the injected `previewHostRunStateTick`.
- **Startup ordering (REQ-06).**
  - The expiry loop closes `startupDone` after `reconcilePreviewHostsAtStartup` returns, also when that returns an error.
  - The run-state loop waits on `startupDone` or `ctx.Done()` before its first pass.
  - So the startup pass runs strictly after the orphan sweep, the destroy and the uncertain proof.
  - With hosting off, `previewHostController` is nil. It is assigned only once, at `daemon.go:489`. `startPreviewHostLoops` then starts neither loop, and `previewHostLoops.Wait()` returns at once. No signal can be left unfired.
- **Serialisation.** `reconcilePreviewHostRunStates` holds `previewHostRunStateMu` for the whole pass. No other path takes this mutex.
- **Abort registration.**
  - `previewHostRunStateCandidates` registers `previewHostRunStateAbort` under `previewHostMu`. It does this in the same critical section as the candidate snapshot and the emergency generation capture.
  - `emergencyStopPreviewHosts` bumps `previewHostEmergencyGeneration` and calls the abort under the same mutex.
  - So either the emergency stop comes first, and the snapshot sees `destroying` rows and the new generation, or the emergency stop cancels the registered pass. There is no gap between the two.
  - `clearPreviewHostRunStateAbort` runs as a deferred call under `previewHostMu`, while `previewHostRunStateMu` is still held. It therefore cannot erase a later pass's registration.
- **A pass that observed before an emergency stop writes nothing.**
  - A cancelled `passCtx` returns `nil` before the commit.
  - An emergency stop between the last observation and the commit fails the `emergencyGeneration` and `deployed` rechecks in `previewHostRunStateCommittableLocked`.
- **Tests on the real loops.**
  - `TestRunStateLoopNeverHoldsUpTheExpiryLoopOrAnEmergencyStop` runs the production loops: `startPreviewHostLoopsForTest` calls `startPreviewHostLoops`. Its observation hook ignores its context, which is the worst case. While A is blocked:
    - the expired preview B reaches `destroyed` through the expiry loop's wake;
    - the emergency stop returns in under 1 s;
    - C and A reach `destroyed` through the reaper.
  - After the hook is released, A's row is identical, no INFO transition is logged and no tunnel reset happens.
  - `TestRunStateReconcileStopsObservingAfterAnEmergencyStop` checks the abort itself. The in-flight observation is cancelled, the second preview is never observed, and the abort is cleared.

### Regression checks of the repair

- **N-01, tunnel reset under `previewHostMu`.** No new lock order and no deadlock:
  - `resetPreviewTunnel` calls `previewtunnel.Client.ResetPreview`. That takes `Client.mu` and then `Session.mu`, and closes connections after unlocking.
  - The resolver (`previewTunnelResolver.Resolve`) reads the journal directly and never takes `previewHostMu`, so there is no reverse lock edge.
  - Several existing paths already reset while holding `previewHostMu`: `markPreviewHostsDestroyingLocked`, the deploy and lifecycle paths, and `proveUncertainPreviewDeploys`.
- **R1-04, shutdown.**
  - The defers in `Run` run in this order: `stopSpool`, `previewHostLoops.Wait()`, `stopPreviewTunnel`, and last `shutdownAfterRun`, which closes the journal (deferred at `daemon.go:538`). The journal is therefore closed only after both loops exit.
  - The blocking calls in both loops honour the context:
    - the loop `select` statements;
    - `awaitPreviewHostStart`, which selects on `ctx`;
    - Docker CLI calls, which use `exec.CommandContext` with SIGTERM cancellation and a 10 s `WaitDelay` (`docker_cli.go:45-52`);
    - journal calls;
    - `sendEventWithStableID`.
  - The only wait that cannot be cancelled is for `previewHostMu` or `previewHostReapMu` while a lifecycle command holds it. That command is itself bounded by its Docker calls, and `shutdownAfterRun` already waits for such commands.
  - `TestRunStateLoopStopsCleanlyOnShutdown` passes.
- **Goroutine leaks.** None found:
  - Both loops return on `ctx.Done()`.
  - The run-state loop also returns when the context is cancelled before `startupDone` closes.
  - The test helpers cancel the loops and wait for them in `t.Cleanup`.
  - The 20 repeated race runs were clean.
- **Generation commit.**
  - The repair did not change where the generation is bumped:
    - in `admitHostedPreviewLifecycleLocked`, for rows that are found;
    - in `markPreviewHostRunningLocked`, also for a row that is already `running`;
    - in `markPreviewHostsDestroyingLocked`.
  - The commit rechecks state, expiry, `run_state`, in-flight work, the lifecycle generation and the emergency generation.
  - The analysis in "S1 review" still holds.

### Product rules (re-confirmed in source)

- **Asymmetric proof.** In `run_state_observation.go`:
  - `ProvesStopped` needs a valid plan and every container `stopped`.
  - `ShowsOwnedRunning` needs an owned `running` container and no `error`.
  - `Reconciled` makes only those two moves: `running` to `stopped` and `stopped` to `running`.
- **No auto-start or auto-stop.** `ObserveRunState` calls only `InspectContainer`.
- **Never `uncertain`.** The commit writes only `State: deployed` and `RunState`.
- **Missing or foreign containers leave the row unchanged.** They never prove `stopped` and never count as running.
- **Nothing is sent to the app.** The reconcile path has no event or sink call, and `api/` is untouched.

### Per-requirement verdicts

| ID | Verdict | Evidence |
| --- | --- | --- |
| REQ-01 | implemented | Unchanged since the S1 review (`docker_run_state_observe.go`, `restartContainerNames`). The four `TestObserveRunState*` tests pass. |
| REQ-02 | implemented | `ProvesStopped`; `TestRunStateReconcileFromJournalRunning` (7 rows). |
| REQ-03 | implemented | `ShowsOwnedRunning`; `TestRunStateReconcileFromJournalStopped` (8 rows). |
| REQ-04 | implemented | `TestRunStateReconcileIsCauseAgnostic`, now through the real loops. No code in `internal` or `cmd` reads `boot_id`. |
| REQ-05 | implemented | The observation is inspect-only; `TestRunStateReconcileNeverStartsOrStopsAContainer`. |
| REQ-06 | implemented | The startup pass is gated by `startupDone`, and the periodic tick runs on the run-state loop. The R1-06 wording is accepted; the intent is unchanged. `TestStartupReconcileObservesRunStateLast` runs through the real loops and records list, orphan recover, expired recover and uncertain recover, then observe. `TestRunStateReconcileRunsOnItsOwnTickOnly`: an expiry wake makes no observation, and the interval is 5 minutes. |
| REQ-07 | implemented | `previewHostRunStateCandidates`; `TestRunStateReconcileSelectsOnlyDeployedLiveHostsWithAPlan`. |
| REQ-08 | implemented | (a) `TestRunStateReconcileYieldsToAnEmergencyStop` and `TestRunStateReconcileStopsObservingAfterAnEmergencyStop`. (b) `TestRunStateLoopNeverHoldsUpTheExpiryLoopOrAnEmergencyStop` on the production loops. (c) to (g) as in the S1 review. All pass under `-race`; the loop tests also pass 20 times in a row under `-race`. |
| REQ-09 | implemented | The reset runs inside the locked commit, after the journal write, and only for `stopped` (N-01 resolved). `TestRunStateReconcileResetsTheTunnelOnlyWhenItRecordsStopped`. |
| REQ-10 | implemented | `TestRunStateReconcileWritesOnlyTheRunState`; real Docker `TestRealDockerRecoverRemovesAStoppedPreview`. |
| REQ-11 | implemented | Pause: `TestRunStateReconcileWhilePaused`. Emergency stop: while a pass observes, rows go to `destroying` and then `destroyed`, and the pass writes nothing afterwards (`TestRunStateLoopNeverHoldsUpTheExpiryLoopOrAnEmergencyStop`). |
| REQ-12 | implemented | `TestLifecycleAfterTheReconcileRecordedStopped`; `TestLifecycleAfterAnUncorrectedRebootStopsNothingAndStartsEverything`; the real start in the REQ-16 test. |
| REQ-13 | implemented | `TestRunStateReconcilePublishesNothingAndKeepsTheProtocol`; the vector pin is unchanged and `api/` is untouched. |
| REQ-14 | implemented | `TestRunStateReconcileFailureAndRecovery` (a) to (d), with (b) through the real loops; `TestRunStateLoopStopsCleanlyOnShutdown`. (e) holds: bad input yields `no_plan` or `error` and never panics. |
| REQ-15 | implemented | Only derived names are inspected, and ownership is checked by `ownsContainer`. Tests: `TestObserveRunStateInspectsOnlyDerivedNames`, `TestRunStateReconcileLogsOnlySafeFields` and the real Docker foreign step. |
| REQ-16 | implemented | `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` passes, and every leftover check is 0. |

### Findings

- F-01: resolved.
- N-01: resolved.
- N-02: remains a non-blocking note.
- N-03 (non-blocking, coverage note): no test places an emergency stop exactly between the last observation and the commit. The rechecks of `emergencyGeneration` and `deployed` in `previewHostRunStateCommittableLocked` guard that window. REQ-08 (a) exercises the same guard with the block placed earlier. No change required.

## S3 review

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent, 9 December 2026. This was a fresh review: the reviewer did not write the S3 code. Scope:

- the uncommitted S3 diff and the untracked files on `feat/runner-0.5.6` over `f17aa7f`;
- checked against REQ-19 to REQ-24, the "Report (S3)" design, D-03, D-06, D-08, I-10 to I-16 and the risk register;
- checked against the app contract at app commit `a63496f43`, read with `git show` only: `preview-hosted-run-state-event.schema.ts`, `preview-hosting-event-ids.ts`, the frozen vectors, `runner-session.ts`, `runner-event-rejection.ts`, the run-state report repository, service and ignored-reason policy, and the app record `docs/development/preview-run-state-report.md`.

The "S3 implementation" section was treated as a set of claims and checked against the source, the tests and the app code. No product code was changed. The runner has no UI, so no prototype or browser check applies. The app dev database, dev Redis, `:3120`, `app.shortstack.dev` and prod were not touched.

Verdict: **done**. Every S3 ID is `implemented`. No blocking finding. Six non-blocking notes follow.

### Commands run (reviewer, 9 December 2026)

| Command | Result |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `sh scripts/check.sh format names vet` | exit 0 |
| `go test -count=1 -json ./...` (report in the session scratchpad `s3-review-gotest.json`) | exit 0; 9587 passed, 0 failed, 44 skipped; 64 packages ok, 5 without tests |
| `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/ ./internal/journal/` | `ok` daemon 345.5 s, previewhost 4.3 s, journal 22.4 s |
| `~/.local/bin/heavy go test -race -count=20 -run 'TestRunStateReport\|TestRunStateReconcileWhilePaused\|TestRunStateReconcilePublishesOnly\|TestRunStateReconcileFrom' ./internal/daemon/ ./internal/journal/` | `ok` daemon 65.5 s, journal 7.2 s (20 iterations; no race, no failure) |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(ObserveRunState\|StopStart\|Recover\|StopAndStart)' ./internal/previewhost/` | six PASS, including `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` (10.0 s); `ok` 99.9 s |
| Leftovers after the real Docker run (containers and networks named `our-preview-`, volumes labelled `com.ourplatform.preview-host`, images labelled `com.ourplatform.test-image`) | all 0 |
| `sha256sum` of the runner copy and of `git show a63496f43:src/server/previews/hosting/test-support/hosted-preview-run-state-report-v1-vectors.json` | both `829fa31498bda37968622d08201c6ad6e68721f38f94b610c8df00ba1bfb68c3` |
| `sha256sum api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json` | `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08` (unchanged) |
| `git diff --stat f17aa7f -- internal/previewhost api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json api/runner/v1/testdata/preview_deploy_v1_vectors.json` | empty (S1 observation and the existing pins untouched) |
| Reviewer wire probe (scratchpad only): a Go program built the envelope exactly as `commitPreviewHostStoppedWithReport` does, through `api/runner/v1`, with `sent_at` and `observed_at` in local time, UTC+05:30 and UTC; a `tsx` script parsed each with the app's own `envelopeSchema` and `previewHostedRunStateEventSchema` from `a63496f43` and recomputed `hostedPreviewRunStateEventId` | all four envelopes accepted by both schemas, stable id equal; the fixed-input payload checksum equals the vector's `478fe37e…4547` |
| Reviewer round-trip probe (scratchpad only): 600 stored envelopes decoded the way `decodeReplayEnvelope` does and marshalled again, as `Client.send` does | byte identical in every case |

### Wire compatibility (verified)

- Payload: field names and order (`kind`, `schema_version`, `preview_id`, `organization_id`, `project_id`, `preview_key`, `idempotency_key`, `run_state`, `observed_at`) match the app's `z.strictObject`. `schema_version` is the integer 1, `run_state` is the literal `stopped`, and `observed_at` is UTC with exactly three fraction digits (`previewLifecycleCanonicalTime`, after `UTC().Truncate(time.Millisecond)`). This satisfies the app's `canonicalRfc3339Milliseconds` check. The encoder test reproduces the `report-stopped` payload byte for byte from a non-UTC time with sub-millisecond noise.
- Id: `preview-hosted-run-state-` + hex sha256 of `preview_id\0idempotency_key\0observed_at`, which is the same derivation as the app's `hostedPreviewRunStateEventId`. The id is derived from the truncated `observed_at`, so one committed transition has one id.
- Envelope: `sent_at` is Go's `time.Time` default (RFC 3339 with nanoseconds and the local offset), as for every other runner event. The app's envelope `sent_at` is `z.iso.datetime({ offset: true })`, which accepts it (probe above), and the app checksum covers the payload only. The envelope is therefore not byte equal to the vector envelope (`…01Z` against `…01.000Z`), which the contract does not require (N-S3-01).

### Delivery, ack and retry (verified)

- Outbox: `RecordPreviewHostRunStateReport` runs the `preview_hosts` update and `INSERT OR IGNORE INTO records` on one connection inside `BEGIN IMMEDIATE … COMMIT`, with a deferred `ROLLBACK`, after `ensureCapacity`. A missing row (`ErrPreviewHostNotFound`) or a full journal writes neither. It is called only from `commitPreviewHostRunState` under `previewHostMu`, after `previewHostRunStateCommittableLocked` passed and only when the fresh row is `running` and the proposal is `stopped`. No schema change.
- Replay: `replayUnacked` resends every unacked `KindEvent` record in sequence order on each reconnect. The stored bytes survive a decode and marshal unchanged (probe above), so the payload checksum the app compares on replay is stable. In-session retry runs at the end of every pass (startup and every 5 minutes), at most 100 records per pass, from the stored envelope. That is neither unbounded nor hot.
- I-10 matches the app. `acknowledgeAcceptedEvent` answers `event_ack` for an accepted report (applied, duplicate or ignored). `answerRejectedEvent` answers `event_ack` for the four permanent denials of the `preview_hosted_run_state` policy (`preview_not_found`, `authority_mismatch`, `preview_state_conflict`, `delivery_conflict`; `windowCode` null). Every other denial gets `error` with `runner_event_rejected`. The runner acks on `event_ack` and keeps the record on `error` (`OnEventRejected` only counts it in `event_rejections`). Because `windowCode` is null, an old stored `sent_at` never turns a retryable answer into a discard.
- Growth: acked records are deleted by the existing periodic `journal.Prune` (`daemon.go:640`). Only unacked reports stay, at most one per committed `running` to `stopped` transition (N-S3-04).

### Concurrency and ordering (verified)

- Emergency stop, destroy and expiry during observation produce no record: the commit rechecks state, expiry, run state, in-flight, the per-key lifecycle generation and the emergency generation under `previewHostMu`. `TestRunStateReportYieldsToEmergencyStopDestroyAndExpiry` covers all three, and the S1 concurrency tests still pass under `-race`.
- A report committed before an emergency stop is sent by the same pass, before the stop can reap. The ordering subtest shows `run_state` then `destroyed`. If the app answered the report with a retryable `error`, the destroyed event can arrive first. The app then records the later report as `not_live` and acks it, which is harmless (N-S3-03).

### Product rules (verified)

- Only a committed reconcile `running` to `stopped` is reported. `stopped` to `running`, partial, missing, foreign, error, unchanged rows and an app-commanded stop produce no record (`TestRunStateReportIsOnlyForRunningToStopped`, `TestRunStateReportIsNotSentForAStopTheAppCommanded`, the S1 matrices).
- S1 regressions: none. `internal/previewhost` is unchanged since `f17aa7f`, so the asymmetric proof rule, inspect-only observation and no auto start or stop all stand. The capability manifest still lists the six actions (`TestRunStateReconcilePublishesOnlyTheStopReportAndKeepsTheProtocol`). The `ee8eebf8…dc08` pin is unchanged.
- I-14 (paused runner still reports) is consistent: pause refuses commands only (`preview_hosting_runtime.go:127`), and the expiry path already sends `preview_hosted_destroyed` while paused. The app accepts the report regardless of runner pause, and `TestRunStateReconcileWhilePaused` shows the start is still refused with `runner_paused`.
- Logs: the new lines carry `event_id`, `code`, `preview_id`, `from`, `to` and `classification` only. `TestRunStateReportLogsOnlySafeFields` checks keys against an allow list and values against the preview key, idempotency key, organization id, project id and plan text.

### Per-requirement verdicts

| ID | Verdict | Evidence |
| --- | --- | --- |
| REQ-19 | implemented | `api/runner/v1/preview_hosted_run_state_report.go`. `hosted_preview_run_state_report_vectors_test.go` covers the pin, byte-for-byte encoder, checksum, id derivation, round trip, strict decode rejects and the id-mismatch vector. `internal/validation/preview_hosted_run_state_report_test.go` covers accept and reject vectors. The reviewer's app-schema probe accepts the runner's envelopes. |
| REQ-20 | implemented | `commitPreviewHostRunState` (`preview_host_run_state_reconcile.go`) is the only path to the report. Matrix tests expect exactly one report for REQ-02 row (2). `TestRunStateReportIsOnlyForRunningToStopped` (7 cases). `TestRunStateReportIsNotSentForAStopTheAppCommanded`. Six actions unchanged. |
| REQ-21 | implemented | `internal/journal/preview_host_run_state_report.go` (one `BEGIN IMMEDIATE` transaction). Journal tests cover reopen, missing host, full journal and invalid input. `TestRunStateReportIsNotRecordedWhenTheCommitFails`. The sink assertion in `TestRunStateReportIsDurableBeforeDeliveryAndReplaysAfterARestart` shows the row and record exist before delivery. |
| REQ-22 | implemented | `deliverPreviewHostRunStateReports`, `replayUnacked`, `OnEventAck` and `OnEventRejected`. Tests: replay after restart with identical id and bytes, and retry until ack with identical resend. Log lines are asserted. The production `client.SendEvent` branch is verified by source and the round-trip probe, not by a daemon test (N-S3-02). |
| REQ-23 | implemented | `previewHostRunStateCommittableLocked` rechecks. `TestRunStateReportYieldsToEmergencyStopDestroyAndExpiry` (four subtests). Race and 20-iteration race runs pass. |
| REQ-24 | implemented | `TestRunStateReconcileWhilePaused` (report sent; start refused `runner_paused`). `TestRunStateReportLogsOnlySafeFields`. The validator restricts the payload to contract fields, and the strict wire struct has no other field. |

### Findings

No blocking finding. Notes for later work (none is required for S3):

1. N-S3-01 (envelope `sent_at` format). The stored envelope uses Go's nanosecond RFC 3339 `sent_at` with the local offset, not the vector's millisecond UTC form. The app accepts it and the checksum ignores it. If a future app contract pins the whole envelope, format `sent_at` with `previewLifecycleCanonicalTime`.
2. N-S3-02 (coverage). No daemon test drives the production branch `d.client.SendEvent(ctx, envelope)` in `sendPreviewHostRunStateReport`. The "S3 implementation" open item says the daemon tests have no client fake, but several daemon tests already run a real `transport.Client` against a test server (for example `preview_tunnel_test.go` and `job_composition_test.go`). Suggested follow-up: one test that connects a client, runs a pass, and asserts that the frame the server receives equals the stored record bytes and that `SendEvent`'s `RunnerID` check passes.
3. N-S3-03 (ordering is best effort). "Report before destroyed" holds when the in-session send succeeds or when both events are replayed in sequence order. After a retryable `error` on the report, the destroyed event can arrive first. The app then acks the report as `not_live`, so no wrong state results. Consider rewording REQ-23 in S2's docs as "never destroyed then a state change".
4. N-S3-04 (permanently retryable answers). A report that the app keeps answering with a retryable code (`invalid_input`, `runner_identity_mismatch`, or `timestamp_out_of_window` while the runner clock is ahead) stays unacked. It is resent every 5 minutes and on each reconnect, and it is never pruned. The rate is bounded and the runner validates before sending, so this is acceptable. Operators can see it through `event_rejections`.
5. N-S3-05 (pre-existing, not S3). `transport.Client.connect` publishes `c.conn` before the hello exchange, so an event sent in that window, by S3's startup pass or by any other event path, can precede `hello`. The session then fails and the reconnect replays the record. This is not introduced by S3; it is noted for a transport follow-up.
6. N-S3-06 (app behaviour, informational). The app acks a report that meets an open lifecycle operation as ignored (`lifecycle_in_progress`), so that report is final and is not resent. This is the app's D-06 design. The runner reports again only after a later `stopped` to `running` to `stopped` cycle.

## S2 review

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent, 9 December 2026. This was a fresh review: the reviewer did not write S2. Scope:

- the uncommitted S2 diff over `27e4084`: `CHANGELOG.md`, the four user docs, `packaging/release-version`, `internal/daemon/daemon.go`, the superseded notes, and the new `docs/development/release-0.5.6.md`;
- checked against REQ-17, REQ-18, D-01, D-01a and I-17 to I-22;
- the CHANGELOG checked against `git log v0.5.2..HEAD` (the 0.5.3 work in `v0.5.2..be77dd7`, then `be77dd7..HEAD`) and against the code;
- the user docs checked against the reconcile, observation and report source;
- the app schema read at `a63496f43` with `git show` only.

The "S2 implementation" section was treated as a set of claims. No product doc or code was changed. The runner has no UI, so no prototype or browser check applies. The app dev database, dev Redis, `:3120`, `app.shortstack.dev` and prod were not touched. Race and real Docker runs were not repeated: the only code change is the `Version` constant (`git diff --stat` shows `internal/daemon/daemon.go` 1 line).

Verdict: **changes_requested**. REQ-17 is `implemented`. REQ-18 is `partial`: findings F-01 to F-05.

### Commands run (reviewer, 9 December 2026)

| Command | Result |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `sh scripts/check.sh format names vet` | exit 0 |
| `go test -count=1 -json ./...` (report in the session scratchpad `s2-review-gotest.json`) | exit 0. 9587 passed, 44 skipped, 0 failed. 64 packages ok, 5 without tests. `TestSourceVersionIsTheDeclaredReleaseVersion` passed. |
| `sh packaging/tests/prepare_release_test.sh` | passed |
| `sh packaging/tests/published_tag_test.sh` | passed |
| `sha256sum api/runner/v1/testdata/*.json` | all five pins in `release-0.5.6.md` match: deploy `b0cfb1fe…4da50`, stop-start `ee8eebf8…dc08`, run state `829fa314…68c3`, blueprint draft `9b3807e4…9fb3`, blueprint `5934ffc7…316b` |
| `git grep` for the pins in `*.go` | the blueprint, blueprint draft, stop-start and run-state hashes are pinned in tests. The deploy vectors have no hash pin, as I-21 says. |
| `git log v0.5.2..HEAD -- …preview_deploy_v1_vectors.json …preview_blueprint_v1_vectors.json` | empty, so "unchanged since v0.5.2" holds |
| `git grep -n -E '0\.5\.[3-6]'` outside `docs/development` and `CHANGELOG.md` | the version is only in `packaging/release-version` and `daemon.Version`, both `0.5.6`. No other version pin exists in the repo. |
| App: `git merge-base --is-ancestor` for `53c4e6a79` and `63e0d0baa` against `a63496f43`; `git show a63496f43 --name-only` | both are ancestors. The commit carries migration `20261231296200_hosted_preview_run_state_report`. |
| App: `git show a63496f43:src/server/runner-protocol/v1/preview-deploy/preview-hosted-run-state-event.schema.ts` | `z.strictObject` with `kind`, `schema_version` 1, `preview_id`, `organization_id`, `project_id`, `preview_key`, `idempotency_key`, `run_state` literal `stopped`, and canonical-millisecond `observed_at`. This matches `docs/security.md` exactly. |

### Verified as accurate

- **Cadence.** `previewHostRunStateInterval = 5 * time.Minute` and the 30 s observe timeout (`preview_host_run_state_reconcile.go:14-15`). The startup pass runs last in the startup reconcile. `configuration.md` correctly says the interval is fixed and there is no key.
- **Inspect-only observation.** `docker_run_state_observe.go` calls only `engine.InspectContainer` on `restartContainerNames`, with `ownsContainer` checking the labels.
- **Asymmetric rule.** In `run_state_observation.go`, `ProvesStopped` requires a valid plan and every container `stopped`. `ShowsOwnedRunning` requires a valid plan, an owned container running and no error. Every other case keeps the current state. `operations.md` "What it records" states this correctly.
- **No auto start or stop.** The observation path has no start or stop call. The docs say so.
- **"An emergency stop cancels a check in progress".** `preview_hosting_runtime.go:228-229` calls `previewHostRunStateAbort`.
- **Pause.** A paused runner still reports, and a start is still refused.
- **Rejected events in `meltora-runner status`.** The anchor `#status-and-rejected-events` exists (`operations.md:587`).
- **"The runner validates it before storing it".** `validation.PreviewHostedRunStateEvent` runs in `preview_host_run_state_report.go:25`.
- **`TESTING.md`.** Every named test file and `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` exist. The step order matches I-09, and the four leftover checks match the verification plan.
- **No protocol document.** No doc outside `docs/development` lists protocol events, so I-19 is acceptable.
- **CHANGELOG coverage of `be77dd7..HEAD`.** Every user-visible commit is covered: blueprint draft, assistant browser, Chromium path rule, embedded-address refusal, stop and start, `policy_denied` with hosting off (already the documented behaviour), reconcile and report.
- **CHANGELOG coverage of `v0.5.2..be77dd7`.** The 0.5.3 work is covered: setup token, parallel jobs, `host-memory`, herdr, `--no-doctor`, intake login, the job network default, exit 0 on SIGTERM, `install.sh`, API keys kept, `/proc/meminfo`, and the updater. 3a80cb0 (browser method allow list) and the gosec triage are internal and need no entry.
- **Never-released status, minimum app sha and install order.** All three are stated in the CHANGELOG intro and upgrade notes, and in the release record.
- **Superseded notes.** `release-0.5.4.md` and `release-0.5.5.md` only gain a two-line superseded note at the top (`git diff`: +2 each). No history was changed. No `release-0.5.3.md` exists.
- **Live sitting link.** `live-sitting-0.5.6.md` exists and has v0.5.3, v0.5.4, v0.5.5 and v0.5.6 blocks.
- **Other release-record links.** `runner-setup-token-parallel.md`, `release-0.5.4.md#known-issues` and the PREVIEW-UNCERTAIN-SILENT-TEARDOWN anchor all resolve.
- **Known issues.** The list includes PREVIEW-UNCERTAIN-SILENT-TEARDOWN, N-RR-01, RUNNER-15R OQ-02 and OQ-04, and N-S3-01 to N-S3-06.

### Per-requirement verdicts

| ID | Verdict | Evidence |
| --- | --- | --- |
| REQ-17 | implemented | Every item REQ-17 names is present and accurate:<br>- `operations.md` has the new "After a reboot or a Docker restart" subsection, and the Known limits sentence was replaced. It covers what is recorded, never start or stop, startup plus 5 minutes, the app notice, and one Start by a person or a lease.<br>- `TESTING.md` lists the new real Docker test and its four leftover checks.<br>- `security.md` covers the inspect-only, derived-name, label-checked observation and gives the exact report fields, matching the app schema at `a63496f43`.<br>- `configuration.md` says there is no new key.<br>- The event is named per I-19.<br>All claims were checked against the source (see above). |
| REQ-18 | partial | In place:<br>- the version is `0.5.6` in both places, and `TestSourceVersionIsTheDeclaredReleaseVersion` passes;<br>- `## v0.5.6` exists, with the never-released status, minimum app `a63496f43` and the app-first order;<br>- the release record has compatibility, changes by origin, checks run, pins and known issues;<br>- every listed pin hash is correct.<br>Not acceptable yet: F-01 to F-05 below. |

### Findings (changes requested)

1. **F-01 (CHANGELOG, false upgrade note).** `CHANGELOG.md` `## v0.5.6`, "Upgrade notes", second bullet, reads: "No new configuration key and no journal migration beyond the run state and restart plan columns listed under 0.5.5 below." For an operator on v0.5.2, the only kind of operator there is, both halves are false:
   - Journal: 0.5.3 migrates the journal. `internal/journal/active_leases.go:40-71` copies `active_lease` into the new `active_leases` table and drops the old table. The release record itself says "0.5.3 saves job leases in the journal".
   - Configuration: 0.5.3 adds `supervisor`, `max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation` and `host_memory_reserve_mb`. 0.5.4 adds the `preview_blueprint_draft` and `assistant_browser` blocks.

   Fix: say "0.5.6 itself adds no configuration key and no journal schema change". Then list, or point to, the 0.5.3 lease-table migration and the 0.5.3 and 0.5.4 keys.

   The same bullet list also says "needs the steps in the 0.5.3 and 0.5.4 upgrade notes below", but the folded 0.5.4 section has no "Upgrade notes" heading. Either give the step inline or point only at what exists.
2. **F-02 (rollback guidance incomplete).** v0.5.2 refuses unknown keys in `runner.local.yaml`: `decoder.KnownFields(true)` at `v0.5.2:internal/remoteconfig/local.go:88`. The v0.5.2 `Local` struct has none of these keys: `supervisor`, `max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation`, `host_memory_reserve_mb`, `preview_blueprint_draft`, `assistant_browser`. The job-admission keys sit inline in `remoteconfig.Local` through `config.JobAdmissionConfig`.

   Three places give the "going back to v0.5.2 by hand" steps:
   - the `CHANGELOG.md` v0.5.6 upgrade notes;
   - the `release-0.5.6.md` Compatibility section, "Going back to v0.5.2 by hand";
   - `docs/operations.md:679-685`.

   They name only `supervisor` and the two blocks. None names the four job-admission keys. An operator who set `max_jobs` and rolls back gets a runner that does not start.

   Fix: add "remove `max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation` and `host_memory_reserve_mb`" to all three places. In `operations.md`, also add the two 0.5.4 blocks.
3. **F-03 (stale wording that now misleads, `docs/operations.md:671-685`).** The rollback paragraphs still say:
   - "Going back below `v0.5.3`…";
   - "Before upgrading to 0.5.3 or later…";
   - "A runner older than `v0.5.3` also refuses…".

   v0.5.3 was never tagged, so an operator cannot upgrade to it or find it in the release list. Fix: name v0.5.6 as the release that moves the leases and v0.5.2 as the release that drops them. The tag `MELTORA_RUNNER_VERSION=<older tag>` above is v0.5.2. Merge this with F-02.
4. **F-04 (`release-0.5.6.md` vector pin table incomplete for the since-v0.5.2 scope).** Under D-01a the record covers every change since v0.5.2, but the "Vector pins" table omits three shared contract files added in that range:
   - From 0.5.3 (`git diff --stat v0.5.2 be77dd7 -- api/runner/v1/testdata`), with conformance tests only and no hash pin:
     - `heartbeat-job-capacity-vectors.json`, `f3a70cb0a6db75391f3eef66c81198723d5224a00c2c23181c022f8dd2dfacd6`, read by `job_capacity_vectors_test.go`;
     - `agent-capability-login-vectors.json`, `26698e5315cf5b2478843e91669e52757a2b55f76a0dcea01744df74bfbf5e6f`, read by `agent_capability_login_vectors_test.go`.
   - From 0.5.4: the `assistant_browser_v1/` fixture set, 46 files under `valid/` and `invalid/`. Each file is pinned by SHA-256 in `api/runner/v1/assistant_browser_fixtures_test.go` (`assistantBrowserPinnedFixtures`).

   Fix: add the two 0.5.3 files with their hashes, marked "conformance test, no hash pin", like the deploy vectors. Add one row for the assistant browser fixture set that points to `assistantBrowserPinnedFixtures`. Then reword "All files except the hosting deploy vectors are also pinned" to match.
5. **F-05 (commit ranges off by one, `release-0.5.6.md` "Changes").** Two headings use git range notation that leaves out their own first commit:
   - "0.5.4 (`74e291d..bba1494`)" leaves out `74e291d`, the blueprint draft commit;
   - "0.5.5 (`7272dca..11d2215`)" leaves out `7272dca`, the stop and start wire commit.

   The 0.5.3 heading `v0.5.2..be77dd7` uses the notation correctly. Fix: write `be77dd7..bba1494` and `bba1494..11d2215`. `git log --oneline bba1494..11d2215` gives exactly `7272dca`, `1f59c40`, `d7fef46` and `11d2215`.

### Non-blocking notes

- N-S2-R1: `docs/configuration.md` and `README.md` do not document the 0.5.3 job-admission keys (`max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation`, `host_memory_reserve_mb`). The CHANGELOG names them, but an operator cannot look up their ranges. This gap dates from 0.5.3 and is outside REQ-17's list. Worth a short follow-up, or include it in the F-02 repair if cheap.
- N-S2-R2: `docs/security.md`, "Run state check after a reboot", says "It changes only the run state in the journal". In fact it also inserts the report record in the journal outbox, in the same transaction. The next bullet describes the report, so the risk of misreading is low. Consider "the run state and, for `stopped`, one outbox record".
- N-S2-R3: the folded 0.5.5 CHANGELOG text still says "deployed by 0.5.4 or earlier" and "A redeploy on 0.5.5 stores the plan". That is acceptable as preserved history (I-17), because the top-level v0.5.6 upgrade note gives the correct "v0.5.2" wording.
- N-S2-R4: this review did not verify, by design, that `a63496f43` is live on prod, or that the owner's `0.5.3-rc.4` was never tagged. That would need prod or remote access. Both stay master release steps under D-01. GoReleaser `check` (I-22) also stays with the master.

## S2 re-review 1

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent, 9 December 2026. Fresh re-review after S2 repair 1; this reviewer wrote neither S2 nor its repair and did not do the first S2 review. Scope: the uncommitted S2 diff over `27e4084`, judged against REQ-17, REQ-18, D-01a, F-01 to F-05 and git history (`git show v0.5.2:<path>`, `git log v0.5.2..HEAD`). The repair section was treated as claims. No product doc or code was changed; only this record was edited. Nothing was committed, pushed or tagged. The app dev database, dev Redis, `:3120`, `app.shortstack.dev` and prod were not touched; the app repository was read with `git` only. The runner has no UI, so no prototype or browser check applies.

Verdict: **changes_requested**. REQ-17 `implemented`. REQ-18 `partial`: F-01 to F-05 are fixed, and one new finding (F-06) is in the same class as F-02.

### Findings F-01 to F-05

| Finding | Status | Evidence |
| --- | --- | --- |
| F-01 upgrade note | fixed | `git log v0.5.2..HEAD -- internal/journal/` gives `a2b9c7f`, `7272dca` and `27e4084`. `git diff v0.5.2 HEAD -- internal/journal` adds `CREATE TABLE IF NOT EXISTS active_leases`, `DROP TABLE active_lease` (`active_leases.go:40-71`) and `ALTER TABLE preview_hosts ADD COLUMN`, and nothing else. `27e4084` has no DDL. `ensureActiveLeaseAuthorityColumns` already existed at v0.5.2. The CHANGELOG v0.5.6 upgrade notes and the release record "State migration" now say exactly this, and they name every key added to `remoteconfig.Local` (see F-02). The dangling "0.5.4 upgrade notes" pointer is gone. |
| F-02 rollback keys | fixed for `runner.local.yaml` (see F-06) | `git show v0.5.2:internal/remoteconfig/local.go`: `Local` has `control_plane_url`, `state_dir`, `provider_environment`, `provider_api_keys`, `provider_binaries`, `acknowledge_direct`, `checks` and `preview_hosting`, with `KnownFields(true)` at line 88. HEAD adds `preview_blueprint_draft`, `assistant_browser`, `supervisor` and inline `config.JobAdmissionConfig` (`max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation`, `host_memory_reserve_mb`; `internal/config/job_admission.go:40-43`). The nested types (`CheckConfig`, `PreviewHostingConfig`, `apikey.Source`) gained no yaml field since v0.5.2. `updaterconfig` and `agentpack`, the other strict decoders, are unchanged. All eight added keys are listed, with the same set, in all three places: CHANGELOG v0.5.6 upgrade notes, `release-0.5.6.md` "Going back to v0.5.2 by hand", and `operations.md:679-688`. |
| F-03 stale v0.5.3 wording | fixed | `grep -rn -E '0\.5\.[345]'` over every `*.md` outside `docs/development` and `CHANGELOG.md` finds only `operations.md:363` and `:477` and `security.md:443`, all of which say "prepared as the never released 0.5.x". The rollback paragraphs now say v0.5.6 and v0.5.2. The folded 0.5.3 CHANGELOG notes keep "below v0.5.3" as preserved history (I-17), which is acceptable. |
| F-04 pin table | fixed | `git diff --name-status v0.5.2 HEAD -- api/runner/v1/testdata` gives only additions: 2 files from 0.5.3, `preview_blueprint_draft_v1_vectors.json`, 12 files under `preview_blueprint_draft_v1/`, 43 under `assistant_browser_v1/`, plus the stop-start and run-state vectors. Every one has a table row. The `sha256sum` of each listed single file equals the table. `deploy`, `heartbeat-job-capacity` and `agent-capability-login` have no hash in any `*.go` file, which matches "conformance tests only". The other four single-file hashes are in their named tests. The `assistant_browser_v1/` set has 43 files (21 `valid/` and 22 `invalid/`; `find` and `git ls-files` both give 43), so the repairer's correction of the review's "46" is right. `assistant_browser_fixtures_test.go` fails on an unpinned file and on counts other than 21/22. `sha256sum -c` over the 43 map entries: 43 OK. `preview_blueprint_draft_v1/` has 12 files (3 valid, 9 invalid), and `previewBlueprintDraftPinnedFiles` has 13 entries (12 files plus the vectors file): 13 OK. All the named test files exist. |
| F-05 commit ranges | fixed | `git log be77dd7..bba1494` gives 11 commits, the first `74e291d`. `bba1494..11d2215` gives 4 commits, the first `7272dca`. `v0.5.2..be77dd7` gives 24, the first `c09e505`. `11d2215..HEAD` is `0d61ee0`, `f17aa7f` and `27e4084`, matching the 0.5.6 heading. |

### New finding

1. **F-06 (rollback steps miss `config.yaml`; same failure class as F-02).** v0.5.2 decodes the hand-written configuration strictly too: `decoder.KnownFields(true)` at `v0.5.2:internal/config/config.go:236`. Since v0.5.2, `config.Config` has gained `preview_blueprint_draft`, `assistant_browser` and the inline job admission keys (`max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation`, `host_memory_reserve_mb`); see `git diff v0.5.2 HEAD -- internal/config/config.go`.

   The packaged unit starts with `--config /etc/meltora-runner/config.yaml` whenever no `runner.local.yaml` exists (`packaging/tests/systemd_test.sh:40`). `docs/configuration.md:891` and `:916` tell such operators to add the two blocks "to `config.yaml` for a runner configured without the dashboard".

   All three rollback texts say only `runner.local.yaml`:
   - `CHANGELOG.md` v0.5.6 "Going back to v0.5.2 by hand";
   - `release-0.5.6.md` "Going back to v0.5.2 by hand", plus its "Configuration" bullet;
   - `docs/operations.md:679-688`.

   The CHANGELOG "Configuration" sub-bullet also calls them "`runner.local.yaml` keys". An operator on the file configuration who turned on a blueprint draft or the browser, or set `max_jobs`, follows the steps and still gets a v0.5.2 runner that does not start.

   Fix, docs only, in all three places: say that v0.5.2 refuses unknown keys in both `runner.local.yaml` and `/etc/meltora-runner/config.yaml`. Say that the job admission keys and the two blocks must be removed from whichever file holds them. Note that `supervisor` exists only in `runner.local.yaml` (`config.Config` has no such field). Optionally cite `config.go:236` next to `local.go:88` in the release record.

### REQ-17 and REQ-18 re-check (regressions)

| ID | Verdict | Evidence |
| --- | --- | --- |
| REQ-17 | implemented | `operations.md` "After a reboot or a Docker restart" (anchor at line 413) covers what is checked, what is recorded (asymmetric), nothing started or stopped, start plus 5 minutes, the app notice, one Start by a person or a lease, logs and safety. Every log string it quotes exists in `internal/daemon` (`preview_host_run_state_reconcile.go`, `daemon.go`). The `#status-and-rejected-events` anchor resolves (line 587). `security.md` "Run state check after a reboot" is inspect only, by derived name, label checked; it lists the exact report fields; N-S2-R2 wording is now correct. `configuration.md` says there is no new key and the interval is fixed. `TESTING.md` was unchanged by the repair. No regression. |
| REQ-18 | partial | In place: `packaging/release-version` `0.5.6`; `internal/daemon/daemon.go:46` `Version = "0.5.6"`; `TestSourceVersionIsTheDeclaredReleaseVersion` passes in the full run. `## v0.5.6` covers everything since v0.5.2, with the run state fix, nothing auto-starting, the new event, and no 0.5.6 configuration or schema change. Minimum app `a63496f43`, with app-first install order, is stated in the CHANGELOG intro, its upgrade notes and the release record Compatibility. `a63496f43` exists in the app repository, contains `53c4e6a79` and `63e0d0baa`, and carries migration `20261231296200_hosted_preview_run_state_report`. The release record has compatibility, changes by origin, checks run, a complete pin table, and known issues (PREVIEW-UNCERTAIN-SILENT-TEARDOWN, N-RR-01, RUNNER-15R OQ-02 and OQ-04). `live-sitting-0.5.6.md` and every other linked record and anchor resolve. Superseded notes are +2 lines each. Open: F-06. |

Operator read-through: the CHANGELOG v0.5.6 intro and "Added" read plainly and say what happens after a reboot and what the person does. The upgrade notes are clear on order (app first) and on redeploying v0.5.2 previews. The rollback bullet is accurate only for dashboard-configured runners (F-06). The release record reads well for a release manager; its dense S1 and S3 summaries are for engineers, which is acceptable for a development record.

### Commands run (re-reviewer, 9 December 2026)

| Command | Result |
| --- | --- |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `sh scripts/check.sh format names vet` | exit 0 |
| `~/.local/bin/heavy go test -count=1 -json ./...` (report in the session scratchpad `s2-rr-gotest.json`) | exit 0. 9587 tests passed, 44 skipped, 0 failed. 64 packages ok, 5 without tests. `TestSourceVersionIsTheDeclaredReleaseVersion` passed. |
| `sh packaging/tests/prepare_release_test.sh` | "prepare release tests passed", exit 0 |
| `sh packaging/tests/published_tag_test.sh` | "published tag tests passed", exit 0 |
| `sha256sum api/runner/v1/testdata/*.json`, `git grep` of each pin in `*.go` | all seven single-file hashes equal the table. Hash pins exist only where the table says "hash test". |
| `sha256sum -c` over `assistantBrowserPinnedFixtures` and over `previewBlueprintDraftPinnedFiles` | 43/43 OK; 13/13 OK |
| `git show v0.5.2:internal/remoteconfig/local.go`, `git diff v0.5.2 HEAD -- internal/config internal/remoteconfig internal/updaterconfig internal/agentpack internal/apikey` | yaml keys added since v0.5.2 are as listed under F-02 and F-06 |
| `git log` of the four ranges; app `git merge-base --is-ancestor` | as in the table above |

Race and real Docker runs were not repeated. The repair changed docs only, and `git diff --stat` shows `internal/daemon/daemon.go` with one line (the version).

## Completion

- Decision: S1 `done` (re-review, 9 December 2026). S3 `done` (S3 review, 9 December 2026; notes N-S3-01 to N-S3-06 are non-blocking). S2 `changes_requested` (S2 review, 9 December 2026). REQ-17 is `done`. REQ-18 needs one directed repair of F-01 to F-05, all of them docs only, then a fresh re-review. S2 repair 1 (9 December 2026) fixed F-01 to F-05 and N-S2-R2; REQ-18 is `review_ready` and waits for a fresh re-review. S2 re-review 1 (9 December 2026): F-01 to F-05 are fixed, but REQ-18 stays `partial` on F-06 (rollback steps miss `config.yaml`). S2 is `changes_requested`; under the develop workflow a failed repair hands REQ-18 to the planner. The overall record is not `done`.
- Remaining parent work: RUNNER-15R OQ-02 (capacity of stopped previews) and OQ-04 (`/tmp`) stay as recorded there; N-RR-01 stays a note; PREVIEW-UNCERTAIN-SILENT-TEARDOWN is its own ticket.

## S2 takeover review

Reviewer: Opus 5.5 (`claude-opus-5-5`), `develop-reviewer` subagent (fresh; did not write the docs), 9 December 2026. Reviewed the uncommitted working tree on `feat/runner-0.5.6` over `27e4084` against REQ-17, REQ-18, D-01a, F-06 and the "S2 planner takeover" section, which was read as claims and checked against `git show v0.5.2:…` and HEAD. No product code or other file was changed.

Verdict: **done**. REQ-17 `implemented`. REQ-18 `implemented`. F-06 is fixed. No blocking finding.

### F-06 verification

Keys added since `v0.5.2` (from `git diff v0.5.2 HEAD -- internal/config internal/remoteconfig`, including the inline `JobAdmissionConfig` in `internal/config/job_admission.go` and the new `AssistantBrowserConfig` and `PreviewBlueprintDraftConfig` types):

| File | Strict decoder at `v0.5.2` | Keys unknown to `v0.5.2` |
| --- | --- | --- |
| `/etc/meltora-runner/config.yaml` (`config.Config`) | `KnownFields(true)`, `v0.5.2:internal/config/config.go:236` | `preview_blueprint_draft`, `assistant_browser`, `max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation`, `host_memory_reserve_mb` |
| `runner.local.yaml` (`remoteconfig.Local`) | `KnownFields(true)`, `v0.5.2:internal/remoteconfig/local.go` | the same six plus `supervisor` |

`supervisor` was already a field of `v0.5.2` `config.Config` (`v0.5.2:internal/config/config.go:37`, `yaml:"supervisor,omitempty"`) with the same accepted values (`""`, `auto`, `direct`, `herdr`, `tmux`; line 283), so it is new only in `runner.local.yaml`. No yaml field was added to an existing nested type, no accepted value set of an existing key was widened (the non-yaml diff of `config.go`, `local.go` and `merge.go` changes only defaults and adds validation for the new keys), and the other strict decoders (`updaterconfig`, `agentpack`) and `apikey.Source` gained no yaml field. Packaging since `v0.5.2` writes none of these keys into either file.

The three rollback texts now agree and are complete for both files:

- `CHANGELOG.md` v0.5.6 upgrade notes: the Configuration bullet scopes `supervisor` to `runner.local.yaml`; the "Going back to v0.5.2 by hand" bullet names both files, drains leases first, clears `supervisor` from `runner.local.yaml` only, and removes the four job admission keys and both blocks "from whichever of the two files holds them".
- `docs/development/release-0.5.6.md` "Configuration" and "Going back to v0.5.2 by hand": the same key set, both decoders cited, the same per-file steps.
- `docs/operations.md:675-692`: both files must hold none of the keys added after `v0.5.2`, in the same three groups.

`configure --supervisor auto` sets `local.Supervisor = ""` (`cmd/meltora-runner/configure_command.go:282-283`) and the field is `omitempty`, so the key leaves `runner.local.yaml` as the texts claim. An operator who follows any of the three texts ends with files that `v0.5.2` decodes and validates.

### REQ-17 and REQ-18

| ID | Verdict | Evidence |
| --- | --- | --- |
| REQ-17 | implemented | Unchanged by the takeover: `docs/operations.md` "Hosted preview stop and start" (line 359) carries the reboot section; `preview_hosted_run_state` is documented in `docs/operations.md`, `docs/security.md` and `docs/TESTING.md`; `docs/configuration.md:880` states 0.5.6 adds no key. |
| REQ-18 | implemented | `packaging/release-version` is `0.5.6`; `internal/daemon/daemon.go:46` `Version = "0.5.6"` (the only Go change in the working tree); minimum app `a63496f43` is stated in `CHANGELOG.md` (2 places) and `docs/development/release-0.5.6.md` (5 places); F-01 to F-05 stay fixed (S2 re-review 1) and F-06 is fixed (above). |

### Commands run (reviewer, 9 December 2026)

| Command | Result |
| --- | --- |
| `git diff v0.5.2 HEAD -- internal/config internal/remoteconfig internal/apikey internal/updaterconfig internal/agentpack packaging`, `git show v0.5.2:internal/config/config.go` | key sets as in the table above |
| `git diff --stat`, `git diff -- internal/daemon/daemon.go packaging/release-version` | docs plus the two version lines only |
| `go build ./...` | pass |
| `go test -count=1 ./internal/daemon/ -run TestSourceVersion -v` | `TestSourceVersionIsTheDeclaredReleaseVersion` PASS |
| `sh packaging/tests/prepare_release_test.sh` | exit 0, "prepare release tests passed" |

### Notes (non-blocking)

- N-S2-T1: the older 0.5.3 upgrade note in `CHANGELOG.md` (around line 224, "A runner older than v0.5.3 does not start when `runner.local.yaml` holds a `supervisor:` key") does not mention the job admission keys 0.5.3 also added or `config.yaml`. It belongs to an untagged release and the v0.5.6 notes supersede it, so it does not affect REQ-18.

Decision: S2 `done`. With S1 and S3 already `done`, every in-scope ID (REQ-01 to REQ-24) is implemented; the record may be set to `done`.
