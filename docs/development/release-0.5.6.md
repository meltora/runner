# Release 0.5.6: everything since v0.5.2, and hosted previews after a reboot

> **Superseded by [release-0.5.7.md](release-0.5.7.md). Never tagged or released.** By master decision (Argon, from the owner, 16 December 2026) 0.5.6 was not tagged; its work ships in v0.5.7. This record is kept as the evidence of the 0.5.6 work and of the 0.5.3 to 0.5.5 work it gathered. For compatibility, install order and known issues, read the 0.5.7 record.

First release after v0.5.2. By master decision D-01a (Argon, from the owner, 9 December 2026) the work prepared as 0.5.3, 0.5.4 and 0.5.5 was never tagged or released, because only the owner has a runner installed. The whole linear stack ships once as v0.5.6. The owner's host runs a locally built `0.5.3-rc.4` pre-release, which was never tagged either.

Tickets and evidence:

| Origin | Ticket and contract | Earlier release record |
| --- | --- | --- |
| 0.5.3 | Setup-token sign-in, parallel jobs and herdr: [runner-setup-token-parallel.md](runner-setup-token-parallel.md); smaller fixes in their own records | none |
| 0.5.4 | RUNNER-16R: [runner-16r.md](runner-16r.md) | [release-0.5.4.md](release-0.5.4.md) (superseded, never tagged) |
| 0.5.5 | RUNNER-15R: [runner-15r.md](runner-15r.md) | [release-0.5.5.md](release-0.5.5.md) (superseded, never tagged) |
| 0.5.6 | RUNNER-0.5.6: [runner-0.5.6.md](runner-0.5.6.md) (S1, S3, S2) | this record |

App side: `docs/development/preview-run-state-report.md` (app commit `a63496f43`), `docs/development/org-assistants-preview-leases.md`, `docs/development/preview-blueprint-draft.md` and `docs/development/org-assistants-runner-browser.md` in the app repository.

Live check with the owner: [live-sitting-0.5.6.md](live-sitting-0.5.6.md). It covers all four origins, grouped by version.

## Compatibility

- **Minimum app: commit `a63496f43`** ("record a hosted preview the runner found stopped"). It is live on prod as image `sha-a63496f430d7` with migration `20261231296200_hosted_preview_run_state_report`. It contains `53c4e6a79` (`redeploy_required`, needed by the 0.5.5 work) and `63e0d0baa` (the preview blueprint draft vectors of the 0.5.4 work).
- **Install order: app first, then the runner.** Satisfied on 9 December 2026: `a63496f43` was deployed to prod before any runner with this stack is installed.
- **Control plane.** New since v0.5.2, all advertised by the runner and therefore never sent to an older runner:
  - 0.5.4: `preview_blueprint_draft_v1` and the `assistant_browser_*` manifest fields, commands and events;
  - 0.5.5: the `stop` and `start` hosted lifecycle actions in `preview_hosting.actions`, with the permanent failure code `redeploy_required`;
  - 0.5.6: the unsolicited runner-to-app event `preview_hosted_run_state` (schema version 1), sent only for a preview the runner found `stopped`. The app answers it with `event_ack` (accepted, duplicate, ignored and permanent denials) or `error` (retryable).
  - No existing command or event changes. The capability manifest lists the six hosted actions `deploy`, `extend`, `destroy`, `observe`, `stop` and `start`.
- **Configuration.** 0.5.3 adds `max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation`, `host_memory_reserve_mb` and `supervisor`. 0.5.4 adds the `preview_blueprint_draft` and `assistant_browser` blocks, both off by default. Each of these keys can be set in `runner.local.yaml` or `/etc/meltora-runner/config.yaml`; `supervisor` is new only in `runner.local.yaml`, because `/etc/meltora-runner/config.yaml` already had it in v0.5.2. 0.5.5 and 0.5.6 add no key; the run state check runs at start and every 5 minutes, a fixed interval.
- **State migration.** 0.5.3 moves the saved job leases from the journal table `active_lease` to a new `active_leases` table and drops the old one, at the first start (`internal/journal/active_leases.go`); v0.5.2 does not read the new table. 0.5.5 adds the `run_state` and nullable `restart_plan` columns to `preview_hosts`, in place and idempotently at start. 0.5.6 has no schema change: the report uses the existing journal `records` outbox.
- **Previews deployed by v0.5.2** have no restart plan. Stop and start of them are refused with `redeploy_required`, and the run state check leaves them alone. Redeploy long-lived previews after the upgrade.
- **Going back to v0.5.2 by hand.** v0.5.2 refuses unknown keys in both `runner.local.yaml` and `/etc/meltora-runner/config.yaml` (`decoder.KnownFields(true)` in `internal/remoteconfig/local.go` and `internal/config/config.go` at `v0.5.2`) and does not start. Drain the recovered job leases first (`docs/operations.md`). Then run `sudo meltora-runner configure --supervisor auto` or remove the `supervisor:` key from `runner.local.yaml` (v0.5.2 already knows it in `/etc/meltora-runner/config.yaml`), and remove the job admission keys `max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation` and `host_memory_reserve_mb` and the `preview_blueprint_draft` and `assistant_browser` blocks from whichever of the two files holds them. A preview stopped on 0.5.6 stays stopped until expiry or destroy, because v0.5.2 cannot start it.
- **Platform.** The assistant browser runs on Linux only and needs an operator-installed Chromium or Google Chrome that the runner user neither owns nor can write.

## Changes

Grouped by the version the work was prepared as. The user-facing text is in `CHANGELOG.md` under `## v0.5.6`.

### 0.5.3 (`v0.5.2..be77dd7`)

- Claude signs in with a long-lived setup token (`claude setup-token` in the sign-in container). `doctor` and `status` show when the login ends and warn 30 days ahead.
- Several jobs at once, admitted by free memory, CPUs and an optional `max_jobs`; the heartbeat reports the slots and the limiting reason. A runner no longer refuses a job while it holds fewer jobs than the slots it last reported.
- `doctor` `host-memory` check; memory read through `sysinfo` when `/proc/meminfo` is hidden; the service no longer sets `ProcSubset=pid`.
- herdr as a service for watching jobs live (`configure --supervisor`, `--no-herdr`, `--remove-herdr`), with `doctor` checks.
- `configure --no-doctor`.
- Claude work intake signs in with the long-lived login under `--safe-mode`.
- Fixes: a file configuration without `job_network` gets the dashboard default; SIGTERM and SIGINT exit 0; `install.sh` refuses an unrendered `updater.yaml`; `configure` keeps saved provider API keys; the updater keeps `CAP_SETUID` and executable staged binaries; gosec findings resolved.

### 0.5.4 (`be77dd7..bba1494`, RUNNER-16R)

- Preview blueprint drafts: a bounded, git-only read of a fixed list of setup files, returning a suggested blueprint and findings. Env values are never copied.
- The assistant browser: disposable, sandboxed Chromium sessions on a preview, with browser and loopback proxy network policy and masking of the access token and sign-in credentials in every report.
- `chromium_path` must not be owned or writable by the runner user, along the whole path.
- One shared address classifier (`netclass`) for the preview gateway, the image registry check and the browser proxy; IPv4-compatible and IPv4-translated addresses that embed a non-public address, `fec0::/10` and zoned IPv4-mapped addresses are refused.

### 0.5.5 (`bba1494..11d2215`, RUNNER-15R)

- Hosted preview stop and start (`docker stop` and `docker start` only, by inspected container ID after the label check); start reports every app health check as `passed` or `failed`.
- The journal records each hosted preview's run state and, at deploy, a restart plan.
- `extend` works on a stopped preview. Expiry, emergency stop and destroy cancel a start that waits for its checks.
- `redeploy_required` for a preview without a restart plan; `policy_denied` for stop or start that the runner does not advertise, also when preview hosting is off (`11d2215`).

### 0.5.6 (`0d61ee0`, `27e4084` and S2, RUNNER-0.5.6)

- S1: an inspect-only run state observation of each deployed, unexpired hosted preview with a restart plan, at start (after the existing recovery steps) and every 5 minutes on its own loop. Asymmetric rule: `stopped` only when every derived container exists, is owned and is stopped; `running` when an owned container runs and no inspect failed; anything else changes nothing. Nothing is started, stopped, marked uncertain or destroyed. An optimistic commit under the preview host lock never overwrites a concurrent stop, start, extend, destroy, expiry or emergency stop, and an emergency stop cancels a check in progress. A recorded `stopped` resets the preview's tunnel streams. This also corrects N-S2-04 (a clamped stop left the journal `running`).
- S3: one `preview_hosted_run_state` report for each committed `running` to `stopped`, written into the journal outbox in the same transaction as the run state, delivered after the commit, resent after every check and on every reconnect until an `event_ack`. Byte-for-byte conformance with the app's frozen vectors.
- S2: `CHANGELOG.md` `## v0.5.6`, version `0.5.6`, this record, and the user docs (`operations.md`, `security.md`, `configuration.md`, `TESTING.md`).
- `f17aa7f`: the approved live sitting plan.

## Vector pins

Every copy is byte for byte from the app. A mismatch is fixed by asking the app owner, never by editing the copy. The table lists the hosted preview contract files and every shared contract file added since v0.5.2 (`git diff --name-status v0.5.2 HEAD -- api/runner/v1/testdata`). Rows marked "hash test" are also pinned by SHA-256 in a test. The three files marked "conformance tests only" have no hash pin: their tests read and check every vector, and their hash below was taken with `sha256sum` on 9 December 2026. The two fixture sets are pinned file by file in a test and are listed as one row each.

| File in `api/runner/v1/testdata/` | SHA-256 | Pinned by | Since |
| --- | --- | --- | --- |
| `preview_deploy_v1_vectors.json` (hosted preview deploy, extend and destroy; the hosting pin) | `b0cfb1fe82daf3e7b95ac37c13032ccb8a8aa2ecf07e105c25e2981048f4da50` | conformance tests only (`preview_deploy_vectors_test.go`) | unchanged since v0.5.2 |
| `heartbeat-job-capacity-vectors.json` | `f3a70cb0a6db75391f3eef66c81198723d5224a00c2c23181c022f8dd2dfacd6` | conformance tests only (`job_capacity_vectors_test.go`) | 0.5.3 (`a2b9c7f`) |
| `agent-capability-login-vectors.json` | `26698e5315cf5b2478843e91669e52757a2b55f76a0dcea01744df74bfbf5e6f` | conformance tests only (`agent_capability_login_vectors_test.go`) | 0.5.3 (`c09e505`) |
| `preview_blueprint_draft_v1_vectors.json` | `9b3807e4d226b35ebbfcbf410c4171140007d8c9e190fbec01ecbe81f6e69fb3` | hash test (`previewBlueprintDraftPinnedFiles` in `preview_blueprint_draft_test.go`) | 0.5.4 (app `63e0d0baa`) |
| `preview_blueprint_draft_v1/` (set of 12 files: 3 under `valid/`, 9 under `invalid/`) | one SHA-256 per file in `previewBlueprintDraftPinnedFiles` | hash test (`preview_blueprint_draft_test.go`) | 0.5.4 (`74e291d`) |
| `assistant_browser_v1/` (set of 43 files: 21 under `valid/`, 22 under `invalid/`) | one SHA-256 per file in `assistantBrowserPinnedFixtures` | hash test (`assistant_browser_fixtures_test.go`, which also fails on any unpinned file and checks the 21 and 22 counts) | 0.5.4 (`5eae1da`) |
| `hosted_preview_stop_start_v1_vectors.json` | `ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08` | hash test (`hosted_preview_stop_start_vectors_test.go`) | 0.5.5 (app `53c4e6a79`) |
| `hosted_preview_run_state_report_v1_vectors.json` | `829fa31498bda37968622d08201c6ad6e68721f38f94b610c8df00ba1bfb68c3` | hash test (`hosted_preview_run_state_report_vectors_test.go`) | 0.5.6 (app `a63496f43`) |
| `preview_blueprint_v1_vectors.json` | `5934ffc7661058d05532fb5195bdf43ef98c00857349964c0df548b65fb0316b` | hash test (`preview_blueprint_v1_test.go`) | unchanged since v0.5.2 |

## Checks run

S2 run on 9 December 2026 on `feat/runner-0.5.6` at `27e4084` plus the uncommitted S2 changes. The S1 and S3 runs and reviews are in [runner-0.5.6.md](runner-0.5.6.md); the earlier origins in their own records.

| Check | Result |
| --- | --- |
| `go build ./...`, `go vet ./...` | pass |
| `TestSourceVersionIsTheDeclaredReleaseVersion` | pass (`0.5.6` in both places) |
| `sh scripts/check.sh format names vet vuln sec` | exit 0; govulncheck: 0 called vulnerabilities |
| `go test -count=1 -json ./...` | exit 0; 9587 passed, 44 skipped, 0 failed; 64 packages ok |
| `~/.local/bin/heavy go test -race -count=1 ./internal/daemon/ ./internal/previewhost/ ./internal/journal/` | all ok, no data race |
| `RUN_PREVIEW_HOST_DOCKER=1 ~/.local/bin/heavy go test -count=1 -v -run 'TestRealDocker(ObserveRunState\|StopStart\|Recover\|StopAndStart)' ./internal/previewhost/` | 6 of 6 PASS, `ok` 106.6 s |
| Leftovers: `our-preview-` containers and networks, volumes labelled `com.ourplatform.preview-host`, images labelled `com.ourplatform.test-image` | none |
| `sh packaging/tests/prepare_release_test.sh`, `sh packaging/tests/published_tag_test.sh` | passed |
| `prepare-release.sh` preflight | `v0.5.6-develop.1` (develop) and `v0.5.6` (production) pass; `v0.5.5-develop.1` refused as a version mismatch |
| Vector pins (`sha256sum api/runner/v1/testdata/*.json`; `sha256sum -c` of every entry in `assistantBrowserPinnedFixtures` and `previewBlueprintDraftPinnedFiles`) | equal to the table above; 43 of 43 and 13 of 13 fixture hashes OK (S2 repair 1) |
| GoReleaser `check` | not run: no local binary or image, and fetching one needs the network; left to the master's release run |

## Live results

Sitting run on 14 December 2026 on the owner's host (`omar-ubuntu`, shown in the app as `ubuntu-kranj`, runner `runner_c22ed156…` in org Atrel) by the release worker as both owner and worker, script [live-sitting-0.5.6.md](live-sitting-0.5.6.md).

### Build installed for the sitting

The `dcdc6e7` build failed the Block 0 browser probe and logged no supervisor, and with preview hosting on it advertised one job slot. The fixes are on `fix/runner-0.5.6-live` (from `feat/runner-0.5.6` at `e7223bf`):

| Commit | Fix |
| --- | --- |
| `72979a2` | The runner unit allows the `user`, `pid` and `net` namespaces the Chromium sandbox needs (`RestrictNamespaces=user pid net`, was `true`); Chromium runs with `--js-flags=--jitless`, so `MemoryDenyWriteExecute=true` stays on; doctor fails the assistant browser row when the installed unit still blocks those namespaces (doctor runs as root outside the unit, so its probe passed while the daemon's failed at `step=version`). |
| `2616845` | The daemon logs `supervisor: herdr`, `tmux` or `direct` for every supervisor setting, not only `auto`. |
| `fc011f9` | Job admission reserves only the memory of previews that are running, deploying or registered as starting, instead of the whole preview budget (half of host memory by default). |
| `7ae5a6b` | Changelog. |

Built at `7ae5a6b` with the recipe of Block 0 step 3 (`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath`, production channel, `https://app.meltora.dev`). The recipe reproduces the `dcdc6e7` sums exactly. `meltora-runner version`: 0.5.6, production, platform trust roots `844b93fc45ba87e3c714cb7bd8498661acd61b08e760aecc0d255f3d2b5bce74`.

| Binary | sha256 at `dcdc6e7` | sha256 at `7ae5a6b` |
| --- | --- | --- |
| `meltora-runner` | `ec1c38fa4ed19e451cb14ccb2f825f69bd9cbb994d38429cf7bfea366cdf688c` | `86c844e40a8aa3f80977454609a4e5ca850d3818915bf6d7b4ef166371cd9df8` |
| `meltora-runner-updater` | `88318ba89ba1a28767c5b27c73bad5b671b0125cf905868a0764fc290e1e3c22` | unchanged |

Checks at `7ae5a6b`: `sh scripts/check.sh format names vet sec` exit 0; `go test -count=1 -json ./...` exit 0, 9598 passed, 44 skipped, 0 failed, 64 packages ok; `-race` on the job admission tests ok; `packaging/tests/systemd_test.sh` passed. `packaging/tests/release_artifacts_test.sh` needs built archives and fails the same without these changes.

The installer refuses a version slot that holds a different binary, so the `dcdc6e7` slot was moved to `/opt/meltora-runner/versions/0.5.6-dcdc6e7`, `current` repointed to it, and `install.sh --no-auto-update --version 0.5.6` then wrote the new `versions/0.5.6`. The release must be built from the final tip again; these sums are for the sitting only.

Later fixes found by the sitting, each built with the same recipe and installed the same way (the replaced slot kept as `versions/0.5.6-<commit>`):

| Commit | Fix | `meltora-runner` sha256 | `meltora-runner-updater` sha256 |
| --- | --- | --- | --- |
| `b73406e` | The configuration scanner no longer treats env templates (`.env.example` and the like) as credential files. | `814e87dc8f271a0200fdd6700c91c623b17b6fabb9ee0839de4a1b94632001f8` | `88318ba8…` (unchanged) |
| `69d0fc6` | Go 1.26.12, so `govulncheck` reports no reachable standard library advisory (GO-2026-7049, -7051, -7052). | built together with `5fc361f` | |
| `5fc361f` | A workspace preparation failure says why in `failure_message`: `repository_config_rejected`, `repository_config_approval_missing`, `repository_checkout_failed` or `repository_head_mismatch`, with the file path but never its content. The protocol `failure_code` stays `workspace_preparation_failed`, so older apps accept it. | `988679991478dbe30bfc3d6fdb0fbc959352054f57b2a84d08ebcd7dd3102f95` | `74759f2a1547abe0ce84d3fff25d6d043f7014a93f7807c15aad785cdfe3a253` (Go 1.26.12) |
| `8561722` | Mounted Agent Pack files are set to 0444 explicitly. Under the unit's `UMask=0077` they were 0400, and the check before provider start refused the runner's own view, so every job with a pack failed with `archive_invalid`. | `d096c3b8f625a585f1de34cc05bbfaf27a30ec03a393f748d9a240e4baab3ad1` | unchanged |
| `4febbfe` | `meltora-runner-herdr.service` adds `SupplementaryGroups=meltora-runner`. The job folder is handed to container uid 10001 with `g+rX` for the `meltora-runner` group; herdr ran only with `meltora-runner-viewers`, so every job under herdr exited at once with "can't cd to …/repositories/<id>". | `3e6e668c981471cd926e6e4426e6cc15a7930a8d5f5911800facd94471dfb493` | unchanged |

`sh scripts/check.sh all` (format, vet, names, test, vuln, sec) passed at `69d0fc6`, `5fc361f`, `8561722` and `4febbfe`, run through `heavy`. At `4febbfe` all `packaging/tests/*.sh` pass except `release_artifacts_test.sh`, which needs built archives. The new herdr unit was written to `/etc/systemd/system/meltora-runner-herdr.service` from the template (only the new line differs), followed by `daemon-reload` and a restart of herdr and the runner with no job running. A host that already runs the herdr service gets the unit with `configure --remove-herdr`, then `configure`.

### Results

| Block | Result | Evidence |
| --- | --- | --- |
| Block 0 browser probe | PASS after `72979a2` | Root cause reproduced with transient `systemd-run` units as `meltora-runner`: all hardening kills the zygote ("Failed to move to new namespace"); `MemoryDenyWriteExecute` alone hangs Chromium for 20 s; `RestrictNamespaces=user pid net` with MDWE and `--jitless` starts in 1 s and runs JavaScript. After install and restart: journal `assistant browser probe succeeded; the browser is offered to the app`; doctor `assistant-browser: Chromium 153.0.8010.36 launched with the sandbox on`; `systemctl show`: `RestrictNamespaces=net pid user`, `MemoryDenyWriteExecute=yes`. |
| H2 supervisor | PASS after `2616845` | Config has `supervisor: herdr`, which took the explicit branch that logged nothing. After restart the journal shows `supervisor: herdr`; doctor `herdr-service` OK. |
| Block 0 step 8 doctor | PASS | No FAIL. WARN only for `auto-update` (off on purpose) and `local-check-limits`. |
| H1 socket permissions (runner part) | PASS | `/run/meltora-runner-herdr` 0770, `herdr.sock` and `herdr-client.sock` 0660, all `meltora-runner:meltora-runner-viewers`. `nobody` cannot list the directory or write the socket; `omar` with the viewers group can. |
| Job slots with preview hosting on | PASS after `fc011f9` | Before: "one job at a time because the machine has little free memory" (1 slot). After, with `preview_hosting.memory_budget_mb: 8192` and no preview running: "0 running · can take 8 more now", limited by free memory (24 GB free, about 2.1 GB per job). Without the override (default budget, half of 61 GB) and no preview running: "0 running · can take 14 more now", limited by free memory (38.1 GB free, about 2.1 GB per job), so the default budget no longer takes slots. The override was put back for the rest of the sitting. Open app question: the Runners list showed "0 of 6 Ticket slots in use" at the same time. |
| L3 test project setup | Done, with app findings | `meltora/runner-live-check` `a3ff501` empties the preview login values in `.env.example` (keys kept). Agent setup baseline revision 2 approved at `a3ff501`; configuration revision 2 saved by the owner on 14 December 23:38 UTC after the app fix `f9d0de249` (no Save was offered when the only profile was the current one). RLC-1 and RLC-2, left in `plan_requested` by failures on the old configuration, were cancelled through the cancellation endpoint. |
| L3 planning, run 1 | FAIL, runner bug, fixed in `8561722` | RLC-3 `wfr_f672a66c…`: "Platform runtime could not be prepared", `archive_invalid`; journal `Agent Pack view file ".claude-plugin/plugin.json" has mode -r--------`. |
| L3 planning, run 2 | FAIL, runner bug, fixed in `4febbfe` | `agent_exit_failed`; journal `cd: can't cd to /var/lib/meltora-runner/state/jobs/job-…/repositories/e0650304-…`. |
| L3 planning, run 3 | Runner PASS; app FAIL | Attempt `d1889bdc…` under herdr: first agent event 4 s after the command; `platform_get_job_context`, Bash, Read and Glob calls; `platform_publish_plan` returned at 00:15:47 UTC; `job_finished` `succeeded` at 00:15:56; `job_resource_peak` `job_kind=plan memory_peak_bytes=315715584`. The app acknowledged every event, with no rejections, and its Activity shows "Plan published" and "Job finished", but the workflow stayed at "Plan requested" with "Plan unavailable" and run 3 shown RUNNING. Handed to an app worker. The build runs of L3, L4 and H3 wait for that fix. |
| H1 viewer access during a job | PASS | While run 3 ran: `omar` with `meltora-runner-viewers` listed the job's herdr workspace `claude-d1889bdc-…` with 1 pane over `herdr.sock`; `nobody` and `omar` without the group got `EACCES` on connect. |
| V4.1 blueprint draft | PASS, with an app finding | Draft from `a3ff501` in about 5 s: Image "Needs you · Found node:22-alpine, which is not pinned. Add its digest yourself."; working directory, install, start command and port from setup files; health checks a common default; env key names only (`PORT`, `PREVIEW_LOGIN_USER`, `PREVIEW_LOGIN_PASSWORD`), "A value was found but not copied". The journal shows only the command receipt, with no job or container. The first request was rejected `runner_busy`, because opening the page had started two agent configuration scans 1 to 3 s earlier and a draft shares their slot; the app showed it as "The runner did not answer in time…" after the request expired. |
| V4.0, V4.2, V4.3, V5.1, V5.2, V6.1–V6.3 | Not run yet | A hosted preview deploy needs a review-ready build of a workflow run, which waits for the planning fix. |
| L7 | Not run yet | Last by the script. |

### Paused on 15 December 2026

The sitting was paused at about 00:50 UTC by the owner's decision: the approval gates (step-up, configuration revisions, head capture, agent setup approval, second-person rules) are being removed first, so the rest is run on the new flow. Production data was left as it was.

Where it stopped:
- RLC-3 (`wfr_f672a66c727cce89c9b47b27169f9e7e`) is in plan review with plan revision 1 approved at 00:34:36 UTC. The build was never authorized: the page shows "Build authorization is not currently available", because the organization's "One-person delivery for low- and medium-risk work" switch at `/settings/policies` is off and the only member both approved the plan and would authorize the build. The project's own one-person switch is on.
- RLC-1 and RLC-2 are cancelled. Test repository head `a3ff501`; configuration revision 2 active.
- The installed runner is `0.5.6` built from `4febbfe`, with the herdr unit carrying `SupplementaryGroups=meltora-runner`. The `memory_budget_mb` override is still in place; `runner.local.yaml.pre-sitting` is the backup for L6.

Still to run: the L3 build runs (also H3; Sonnet and `[1m]` variants if offered), L4, L6 (with and without the override), V4.0, V4.2, V4.3, V5.1, V5.2, V6.1 to V6.3, and L7 last.

Open app findings:
- A `runner_busy` answer to a blueprint draft is shown as "The runner did not answer in time…", and the draft is dropped instead of being retried after the configuration scans finish.
- The blueprint draft lists `PORT` twice.
- When build authorization is unavailable, the page does not say why (here the second-person rule).
- Open question from the job slots row: the Runners list showed "0 of 6 Ticket slots in use".
- Fixed during the sitting by app workers: no Save when the only profile was current (`f9d0de249`), and the missing INSERT grant on `plan_revision_repository` that kept a published plan from being applied (applied on prod at 00:26 UTC).

## Operator guidance

- Install the app at or after `a63496f43` first (done on prod), then 0.5.6.
- Redeploy long-lived previews that were deployed by v0.5.2, so they can be stopped, started and checked after a reboot.
- After a host reboot, a hosted preview stays stopped until someone presses Start in the app; the app shows a notice. See [operations.md](../operations.md#after-a-reboot-or-a-docker-restart).
- Leave `preview_blueprint_draft` and `assistant_browser` off unless you use them; see [operations.md](../operations.md#assistant-browser).

## Known issues and follow-ups

- **PREVIEW-UNCERTAIN-SILENT-TEARDOWN (own ticket, not fixed).** A stop or start that finds a derived container missing or foreign marks the preview `uncertain`, and the next expiry tick tears down what is left and writes `destroyed` without a `preview_hosted_destroyed` event, while the app still lists the preview as live. The run state check never marks a preview uncertain and leaves a preview with missing containers unchanged, so 0.5.6 neither widens nor fixes this path. A fix needs an app-accepted destroy reason first. See [runner-0.5.6.md](runner-0.5.6.md#follow-up-ticket-preview-uncertain-silent-teardown).
- **N-RR-01 (unchanged).** In stop, the inspect step runs under the teardown timeout, so an inspect that hits that timeout gives uncertain `controller_timeout` instead of retryable `controller_unavailable`. Harmless: no run state change follows, and the next stop or the run state check corrects it.
- **RUNNER-15R OQ-02 (unchanged, by design).** A stopped preview still counts toward `max_concurrent`.
- **RUNNER-15R OQ-04 (unchanged, by design).** The app container's `/tmp` tmpfs is empty after a start.
- **Never auto-start (OQ-02 of RUNNER-0.5.6).** A preview never starts again on its own after a reboot; a person or an assistant lease starts it.
- **N-S3-01.** The stored report envelope's `sent_at` uses Go's nanosecond RFC 3339 form with the local offset, not the vectors' millisecond UTC form. The app accepts it and its checksum covers the payload only.
- **N-S3-02.** No daemon test drives the production `client.SendEvent` branch of the report; the stored bytes it sends are the ones reconnect replay resends, which the restart test covers.
- **N-S3-03.** "Report before destroyed" is best effort. After a retryable `error` on a report, a following `preview_hosted_destroyed` can arrive first; the app then acknowledges the late report as no longer live. The runner never sends destroyed and then a state change for a live preview.
- **N-S3-04.** A report the app keeps answering with a retryable code stays unacknowledged and is resent every 5 minutes and on every reconnect; it is never pruned. Operators see it under rejected events in `meltora-runner status`.
- **N-S3-05 (pre-existing transport note).** `transport.Client.connect` publishes the connection before the hello exchange, so an event sent in that window can precede `hello`; the session then fails and the reconnect replays it.
- **N-S3-06 (app design).** The app acknowledges a report that meets an open lifecycle operation as ignored, so that report is final; the runner reports again only after a later `stopped`, `running`, `stopped` cycle.
- **0.5.4 assistant browser limits** (unchanged): see [release-0.5.4.md](release-0.5.4.md#known-issues).
- **0.5.3 live checks.** L5 was not run on rc.4, and L-Q7 is blocked by WORK-INTAKE-LIVE; both are tracked in the live sitting plan.
