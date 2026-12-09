# Live sitting for v0.5.6

Approved plan for the one live sitting with the owner on the 0.5.6 build. Master decision (Argon, from the owner, 9 December 2026): v0.5.3, v0.5.4 and v0.5.5 are never tagged. The linear stack (`be77dd7`, RUNNER-16R, RUNNER-15R, RUNNER-0.5.6 S1, S3 and S2) ships once as v0.5.6, after the 0.5.6 app slice is deployed to prod. This sitting covers the live checks of all four versions. Checks are grouped by version, so a failure points at the version that added the behaviour.

Sources:
- 0.5.3: [runner-setup-token-parallel.md](runner-setup-token-parallel.md), "Live sitting on rc.4" (L1 and L2 passed on rc.4; L5 not run; L-Q7 blocked, WORK-INTAKE-LIVE).
- 0.5.4: [runner-16r.md](runner-16r.md) and `release-0.5.4.md`; app V-LIVE, V-LIVE-16b and PBD S5.
- 0.5.5: [runner-15r.md](runner-15r.md) and `release-0.5.5.md`; app V-LIVE.
- 0.5.6: [runner-0.5.6.md](runner-0.5.6.md).

Results go into this file under "Results", one subsection per version.

## Roles

- **[OWNER]** does every step that needs sudo, a sign-in, a token revoke or a click in the app.
- **[WORKER]** runs read-only checks:
  - the journal, through the `adm` group;
  - docker, through the `docker` group;
  - the app pages, read-only, after the owner signs in.
- Leak checks count matches only. They never print a token or a credential.

## Host facts (9 December 2026)

- Installed runner: `0.5.3-rc.4`, production channel, enrolled to `app.meltora.dev`.
- herdr is only at `~/.local/bin/herdr`. There is no root copy, and `meltora-runner-herdr` is inactive.
- Google Chrome comes from apt: `/usr/bin/google-chrome`, which leads to the root-owned `/opt/google/chrome/chrome`.
- No hosted preview containers exist on this host.
- Docker has no `live-restore`.
- 16 CPUs, about 32 GB available.

## Preconditions

| ID | Owner | Precondition |
| --- | --- | --- |
| P1 | master | The 0.5.6 app slice (hosted preview run-state report) is deployed to prod. Its sha is the minimum app sha in `release-0.5.6.md`. The Runner 0.5.6 work sends it to the master for deployment. |
| P2 | master | Before the sitting, prod has `ASSISTANT_RUNNER_BROWSER` on and preview blueprint drafts available. The test project bound to the owner's runner has preview hosting with a public preview edge. The browser refuses loopback and private preview hosts. |
| P3 | master, then worker | The master sends the final stack tip once S3 and S2 are done. The worker builds 0.5.6 through `heavy`, records both sha256 sums, and checks that the trust roots match `844b93fc…`. |
| P4 | decided | `redeploy_required` counts as covered by the RUNNER-15R tests and the pinned vectors. No older runner is installed. V5.3 is recorded as covered by tests. |

## Block 0: install and one doctor

1. [OWNER] Check that the runner page shows no running job.
2. [OWNER] `sudo install -o root -g root -m 0755 /home/omar/.local/bin/herdr /usr/local/bin/herdr`
3. [OWNER] Install the 0.5.6 build. The worker built it from `dcdc6e7` with `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath`, the production channel and the `https://app.meltora.dev` control plane. `meltora-runner version` prints platform trust roots `844b93fc45ba87e3c714cb7bd8498661acd61b08e760aecc0d255f3d2b5bce74`.

   ```sh
   cd ~/.cache/meltora-runner-builds/0.5.6
   sha256sum meltora-runner meltora-runner-updater
   # ec1c38fa4ed19e451cb14ccb2f825f69bd9cbb994d38429cf7bfea366cdf688c  meltora-runner
   # 88318ba89ba1a28767c5b27c73bad5b671b0125cf905868a0764fc290e1e3c22  meltora-runner-updater
   cd "/home/omar/Code/Automated Development/app-runner.worktrees/runner-056"
   sudo sh packaging/install.sh --no-auto-update --version 0.5.6 \
     /home/omar/.cache/meltora-runner-builds/0.5.6/meltora-runner \
     /home/omar/.cache/meltora-runner-builds/0.5.6/meltora-runner-updater
   ```

   Stop if either sum differs. The installer writes `/opt/meltora-runner/versions/0.5.6/`.
4. [OWNER] Run `sudoedit /var/lib/meltora-runner/state/runner.local.yaml` and add:

   ```yaml
   assistant_browser:
     enabled: true
     chromium_path: /usr/bin/google-chrome
     max_sessions: 1
   preview_blueprint_draft:
     enabled: true
   ```

5. [OWNER] Run `sudo meltora-runner configure` and keep the earlier answers. At "Watch jobs live with herdr? [y/N]" answer `y`.
6. [OWNER] If the dashboard job network is not `provider_proxy`, set it under Runners > this runner > Configuration. The next step's restart applies it.
7. [OWNER] Run `sudo systemctl restart meltora-runner`, then `sudo meltora-runner doctor` (plain, no `--state-dir`). Expected rows:
   - 0.5.3: `claude-login-sync` OK (long-lived), `job-network-proxy` OK, `host-memory` OK, and `herdr-service`, `herdr-socket`, `herdr-client-socket` and `herdr-viewers-group` OK.
   - 0.5.4: `assistant-browser` OK, "Chromium <version> launched with the sandbox on; at most 1 sessions at once; offered to the app". This is the root-owned Chromium check; a Fail names the path problem.
8. [WORKER] Checks after the restart:
   - `meltora-runner version` shows 0.5.6;
   - `/run/meltora-runner-herdr` is a 0770 folder holding two sockets at 0660, owned `meltora-runner:meltora-runner-viewers`;
   - the journal shows `supervisor: herdr` (H2);
   - the runner page shows the runner online, the job network verified and job slots of 3 or more.
9. [OWNER] Open the test project bound to this runner, then Settings > Preview blueprint. Check that a version shows as Approved and that the project configuration includes it. If no version is approved, approve the proposed one there, or note that the sitting starts with a blueprint draft. Prod has the preview edge settings (`PREVIEW_PUBLIC_BASE_DOMAIN`, edge port, token and cookie keys), so hosted previews get a public edge host. The worker could not read the project's blueprint state, because it does not sign in to prod.

## v0.5.3: setup-token jobs, parallel slots, herdr

### L3, L4, H3 and H1 (one set of runs)

The jobs run under herdr, so the L3 runs are also H3.

1. [OWNER] Start one build task in the test project:
   "Add LIVE-CHECK.md with today's date. Run `ls -la` and `git log -1` with Bash. Edit the file again with Edit. Use WebSearch for the latest Go release. Try WebFetch on https://example.com and say if it was blocked. Call one read-only platform MCP tool and quote its answer."
2. [OWNER] While it runs (H1):
   - `sudo usermod -aG meltora-runner-viewers omar`
   - `sg meltora-runner-viewers -c 'HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock herdr'`. Expect to see the job's pane. Detach and do not type.
   - Then try as a user outside the group: `sudo -u nobody env HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock /usr/local/bin/herdr`. Expect permission denied.
3. [OWNER] Run the same task twice more: once with a Sonnet model and once with a `[1m]` variant, if the app offers a model choice.
4. [WORKER] Collect:
   - the journal lines `job_started`, `job_finished` and `job_resource_peak`;
   - the time to the first model event (L4);
   - the run timelines;
   - the count of `sk-ant-` in the journal, `docker logs` and the support bundle (expect 0).

Pass:
- every job reaches review;
- Bash, Edit, WebSearch and the MCP call work;
- WebFetch to example.com is blocked, which is the policy;
- startup adds only seconds;
- H1 shows the job, and the user outside the group is refused.

If L3 fails under herdr: [OWNER] runs `sudo meltora-runner configure --supervisor direct`, restarts the runner, and reruns the task once. That tells a herdr problem apart from a job path problem.

### L6: three parallel jobs

1. [OWNER] Start 3 build tasks within a few seconds: "Run `sleep 60` with Bash, then add a line to LIVE-CHECK-<n>.md".
2. [WORKER] `docker ps` shows 3 job containers at once. Read `runner_busy` and the job lines in the journal.

Pass: all 3 run together and finish, with no 429, rate-limit or `quota_exhausted` error that a single job does not get.

### L5

Not run. It needs a real subscription usage limit.

## v0.5.4: preview blueprint draft and assistant browser

The root-owned Chromium check is the `assistant-browser` doctor row in Block 0.

### V4.1 Blueprint draft

1. [OWNER] In the test project, request a preview blueprint draft from the repository.
2. [WORKER] The journal shows only `git` running: a bare depth-1 clone, `ls-tree` and `cat-file`.

Pass:
- the app shows a draft with findings;
- an unpinned image is left empty;
- only env key names are kept, never values.

### V4.0 Hosted preview for the later checks

1. [OWNER] Deploy one hosted preview of the test project on 0.5.6, so it has a restart plan.
2. [WORKER] The edge URL answers 200.

### V4.2 Browser actions

1. [OWNER] Ask the assistant (act mode) to:
   - open the preview;
   - click a link;
   - take a screenshot;
   - try https://example.com;
   - close the session.
2. [WORKER] Check the journal for the session's open and close and for the refusal of the foreign host.

Pass:
- open, click, snapshot and screenshot work;
- the foreign host is blocked;
- the session closes and its profile folder is removed.

### V4.3 Sign-in

1. [OWNER] If the preview app has a login, declare a test account for the preview in the app and ask the assistant to sign in.
2. [WORKER] Count the credential in the journal, the support bundle and the app's stored rows (count only). Expect 0.

If the preview has no login page, V4.3 is recorded as not run.

## v0.5.5: hosted preview stop and start

### V5.1 Stop

1. [OWNER] Press Stop on the preview.
2. [WORKER] `docker ps -a` shows its containers exited but kept.

Pass: the edge answers 503 (unavailable), and the app shows the preview stopped.

### V5.2 Start

[OWNER] Press Start.

Pass: the app shows every health check passed, and the edge answers 200 again.

### V5.3 `redeploy_required`

Covered by tests (P4). Not run live.

## v0.5.6: reboot reconcile and the stopped event

### V6.1 Simulated reboot

1. [WORKER] Stop the preview's labelled containers out of band (`docker stop` on its `our-preview-<hash>` containers), as the real Docker tests do. A real reboot or Docker restart would also stop the other development containers on this host, which has no `live-restore`.
2. [OWNER] Run `sudo systemctl restart meltora-runner`, so the startup pass runs at once. Otherwise it runs within 5 minutes.
3. [WORKER] The journal shows one `running` to `stopped` transition, a tunnel reset, and one run-state report sent.

Pass: the app shows the preview stopped with the notice, and the runner started or removed no container.

### V6.2 Recovery

[OWNER] Press Start in the app.

Pass: the checks pass, the edge answers 200, and no second stopped report is sent.

### V6.3 Runner restart with the preview running

[OWNER] Run `sudo systemctl restart meltora-runner`.

Pass: nothing changes. The preview stays `running`, and no report is sent.

## Last: L7 revoked token (v0.5.3)

1. [OWNER] At claude.ai/settings revoke the long-lived token from the rc.4 sign-in, and the rc.3 orphan if it is still listed.
2. [OWNER] Start one build task right away.
3. [WORKER] Record the seconds until the failure and the failure class.
4. [OWNER] Run `sudo meltora-runner doctor`.
5. [OWNER] Run `sudo meltora-runner configure --sign-in`, then doctor again.

Pass: the job fails within seconds with a clear provider authentication failure.

Expected finding: doctor stays OK, because `claude-login-sync` checks only the local file. Decided on 3 December 2026: record it as a finding and add no online check.

## Cleanup (optional, owner)

- `sudo meltora-runner configure --remove-herdr`, then a restart.
- Destroy the test preview.
- Remove the two blocks from `runner.local.yaml` if the features should stay off.

## Order and length

Block 0, then 0.5.3, 0.5.4, 0.5.5, 0.5.6, and L7 last, because L7 breaks the login. The preview checks share one preview, and H3 shares the L3 runs. Estimated owner time: 65 to 75 minutes.

## Results

Not run yet.
