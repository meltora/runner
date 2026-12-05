# Setup-token login, parallel jobs and the herdr offer (RUNNER-SETUP-TOKEN-PARALLEL)

## Control

| Field | Value |
|---|---|
| ID | `runner-setup-token-parallel` |
| Kind | slice in three parts, one reviewed commit per part |
| Status | Part 3 (P3-REQ-01 to P3-REQ-07, runner): `done` (code side, 2026-12-03, uncommitted; live checks H1 to H3 pending) after repair 1; see "Re-review (Part 3, repair 1)", which confirms that P3-F1 and P3-F2 are resolved and lists non-blocking P3-RR-N1 to P3-RR-N5 (P3-RR-N1, a rare chmod race against herdr's own 0600 chmod, is recommended before the commit), plus "Part 3 repair 1", "Review (Part 3)" and "Part 3 implementation record". D19 change (P2-REQ-20, runner): `verified (D19 runner); live checks on a production host pending` after "D19 repair 1"; see "Re-review (D19, repair 1)", which confirms that D19-F1, D19-N1 and D19-N2 are resolved (D19-N3 accepted as a known CI caveat; D19-RR-N1 is a non-blocking follow-up in `safeio`), plus "Review (D19, P2-REQ-20)" and "D19 implementation record (runner side, P2-REQ-20)". D18 change (P2-REQ-19, runner): `verified (D18 runner)` after "D18 repair 1"; see "Re-review (D18, P2-REQ-19)", which confirms that D18-F1, D18-F2 and D18-N1 are resolved, plus "Review (D18, P2-REQ-19)" and "D18 implementation record (runner side, P2-REQ-19)". Part 2 runner before D18: `verified (Part 2 runner); live check L6 pending`: see "Re-review after repair 1 (Part 2 runner)", which confirms that R2-F1 to R2-F5 from "Review (Part 2 runner)" are resolved. Implementation record: "Part 2 implementation record (runner side)". Part 2 app side (step 11) is with another implementer. Part 1: `verified (Part 1 runner); live checks L1 to L7 pending`: see "Re-review after repair 1 (Part 1 runner)". The app side (P1-REQ-11 app schema, P1-REQ-12) and live checks L1 to L7 are not done. Q1 to Q7 were answered on 2026-12-02 (see Decisions D11 to D17). Q7 (D17 follow-up, work intake with a long-lived login): `done` (runner, 2026-12-03, uncommitted; L-Q7 live check pending) after `planner_takeover`; see "Review (Q7 planner takeover)" and "Q7: work intake with a subscription login (D17 follow-up)". |
| Order | Part 1, then Part 2, then Part 3. Release v0.5.3 after Parts 1 and 2. |
| Risk | critical. Part 1 handles the owner's model login (a secret) and changes how it is captured and stored. Part 2 changes execution authority: leases, the journal, container cleanup and the app's dispatch gate. A defect could leak the token, kill one job when another ends, or run two jobs on one lease. Part 3 gives a Unix group control of the herdr socket, and that socket can type into job panes. |
| Complexity | complex. Part 1 adds a pty capture inside a container. Part 2 removes four single-job structures in the runner and changes the strict wire contract, a Prisma column and the runner page in the app. Part 3 adds a systemd unit and installer changes. |
| Product sources | App `PRODUCT.md`: `## Capability manifest` (line 3212, "CPU, memory, disk, and configured concurrency", "Boolean authentication readiness per agent runtime"); readiness "spare configured concurrency" (3301); RUN-01 (1765, runner capacity); lines 85-93 (Claude subscriptions on self-hosted runners, expired sign-in); line 22 and 159 (Herdr preferred supervisor, "persistence, local observation, and human attachment, not workflow authority"). No PRODUCT.md requirement ID covers `job_slots`, setup-token or live terminal watching. |
| Parent records | [runner-oauth-writeback.md](runner-oauth-writeback.md) (approach A, Q1 spike, approach B), [runner-api-key-credentials.md](runner-api-key-credentials.md) |
| Planner | Opus 5.5 (`claude-opus-5-5`), develop-planner, 2026-12-02 |
| Implementer | Part 1 runner side: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. Part 2 runner side: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. Both uncommitted in this worktree. D18 (P2-REQ-19): Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02, uncommitted on top of `58e3b41`. D19 (P2-REQ-20): Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02, uncommitted on top of `90e6e6f`. Part 3: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-03, uncommitted on top of `effeb02`. |
| Reviewer | Part 1 runner: fresh `develop-reviewer` (changes_requested, P1-REQ-05), then a second fresh `develop-reviewer` after repair 1 (verified), both Opus 5.5, 2026-12-02. Parts 2 and 3: pending. Part 3 runner: fresh `develop-reviewer`, Opus 5.5, 2026-12-03, changes_requested (P3-F1, P3-F2), then a second fresh `develop-reviewer` after repair 1, Opus 5.5, 2026-12-03 (done on the code side; H1 to H3 pending). D18 (P2-REQ-19): fresh `develop-reviewer`, Opus 5.5, 2026-12-02, changes_requested, then a second fresh `develop-reviewer` after repair 1 (verified), Opus 5.5, 2026-12-02. D19 (P2-REQ-20): fresh `develop-reviewer`, Opus 5.5, 2026-12-02, changes_requested (D19-F1), then a second fresh `develop-reviewer` after repair 1 (verified), Opus 5.5, 2026-12-02. |
| Repair attempt | 1 (Part 1 runner, 2026-12-02); 1 (Part 2 runner, 2026-12-02); 1 (Part 3 runner, 2026-12-03) |
| Baseline | app-runner `origin/main` at `9b00457` (v0.5.2), branch `feat/setup-token-parallel`, clean. App: main checkout at `c2535cf61` (read only while planning). |
| Updated | 2026-12-02 |

## Outcome

- A runner owner signs Claude in once with `configure`. The runner stores a one-year login and never shows it. Jobs keep working for a year with no refresh. Doctor, status and the app warn 30 days before the end and name the command that renews it.
- The runner works out on its own how many jobs it can run at once from free memory and CPUs. The owner never has to calculate it. The owner may set a lower cap. The app runner page says how many jobs the runner can take now, and why.
- An owner who wants to watch jobs live can run herdr as the runner's own service. Viewers get access through a group.

## Feasibility verdict for Part 1 (read first)

Setup-token works for what jobs do. Static evidence found no blocker, and the coordinator's live check on 2026-12-02 passed the main job paths (see "Live check 2026-12-02" below). A few points remain open (list at the end of this section).

Evidence. Claude Code 2.1.330 is the installed version closest to the pinned 2.1.326; the job image pins 2.1.326 in `packaging/job-image/package-lock.json`. The binary 2.1.326 itself was not available locally and was not downloaded. 2.1.299 is in `local/our-runner-job:e2e-611eaa7`.

- **Scope.** setup-token asks only for `user:inference`. The code is `inferenceOnly:v==="setup-token"` with `scope = inferenceOnly ? [dP]` and `dP="user:inference"`. A Chrome-integration message in the binary says so too: "env-var and setup-token sessions default to user:inference only". Confirmed (2.1.330).
- **Intended use.** Claude Code's own sign-in warning says "Run claude auth login before then, or use claude setup-token for unattended jobs". Anthropic means it for unattended use. Confirmed (2.1.330 string).
- **Subscriber check.** Claude Code's "is a Claude.ai subscriber" test is `I6(scopes)`, which is `scopes.includes("user:inference")`. A setup-token login passes it. Confirmed (2.1.330).
- **Features that need `user:profile` skip themselves.** Each of these checks `Qf()` (`scopes.includes("user:profile")`) and returns early or empty when the scope is missing:
  - the profile fetch;
  - usage and utilisation reads (`/api/oauth/usage`), with `{kind:"no_profile_scope"}`;
  - the bootstrap fetch;
  - the token-refresh-on-401 path;
  - the metrics opt-out (`{enabled:false}`);
  - the org fast-mode lookup;
  - referral, credit and offer screens;
  - the GitHub-app check.

  None of them throws. Confirmed by code shape (2.1.330); behaviour inferred.
- **The file login is used as is.** Q1 in runner-oauth-writeback.md found this for 2.1.326: `claudeAiOauth {accessToken, expiresAt, scopes}` with no `refreshToken` is used without a refresh, and a `401` has no recovery. Confirmed earlier (static).
- **The runner copies such a login into jobs today.** `claudelogin.JobCredentials` copies `claudeAiOauth` whatever its fields (`internal/claudelogin/login.go:239-245`). `claudeJobHome` sets `SyncsLogin` false when there is no refresh token (`internal/isolation/home.go:134-140`). The refresh skips it too (`refreshDue` needs `HasRefresh`, `internal/daemon/claude_login_refresh.go:75`). So approach A's machinery is idle for a setup-token login.
- **The runner passes an explicit model and its own MCP configuration.** `--model` and `--mcp-config` are set (`internal/provider/provider.go:199`, `cli_options.go:15`). Jobs therefore do not depend on profile-derived defaults or on claude.ai connectors. The runner calls no `claude auth`, `claude doctor` or other subcommand inside jobs (grep of `internal/provider`, `internal/daemon`, `internal/isolation`).
- **Pre-existing, not caused by this slice:**
  - The prompt-only work-intake call runs `claude -p ... --bare` (`internal/provider/provider.go:395-398`, in the prompt-only spec). The help text says `--bare` reads only `ANTHROPIC_API_KEY` or `apiKeyHelper`, "OAuth and keychain are never read" (`internal/provider/testdata/claude-help-2.1.326.txt:48-51`). So prompt-only intake does not use a subscription login today, with approach A or B. See Q7.
  - Claude in Chrome is disabled without `user:profile`. Jobs do not use it.

**Live check 2026-12-02** (run by the coordinator on omar-ubuntu; no token material is recorded here):

- Setup: the pinned v0.5.2 job image (`sha256:0ba7b1285d93…`), Claude Code 2.1.326, non-root uid. The login was a file `.credentials.json` with `claudeAiOauth {accessToken, expiresAt = now + 365 days, scopes: ["user:inference"]}`, no `refreshToken`, and no token environment variable.
- Passed:
  - a model turn with `-p --output-format json`;
  - the exact runner job flags: `stream-json`, `--mcp-config` with `--strict-mcp-config`, `--settings`, `--allowedTools`, `--permission-mode acceptEdits`, with the Bash tool writing into the repository;
  - `--resume` of that session.
- The credentials file was not rewritten during the run.
- `claude auth status --json` reported `loggedIn: true`, `authMethod: claude.ai` and `subscriptionType: null`. So doctor, status and the capability must not depend on `subscriptionType`.
- Startup: policy limits were fetched; remote settings returned 404 (normal); bootstrap was skipped with 403 (no profile scope). claude.ai MCP connectors and Claude in Chrome are disabled (missing `user:mcp_servers` and `user:profile`). Jobs use neither.
- Not covered yet: a real call to the platform MCP server (the runner's bridge) under the token, and Codex (setup-token is for Claude only).

**Still needs a live check with a real setup-token login** (owner approval required, as for live check 1 in the parent record):

- L1. `claude setup-token` in the pinned 2.1.326 image shows the same screens and markers as 2.1.330: "Long-lived authentication token created", "Your OAuth token (valid for", "Store this token securely". The capture must find the token on a 2.1.326 run.
- L2. The token's real lifetime as shown ("valid for ...") and its format: prefix (inferred `sk-ant-oat01-`) and length.
- L3. A build job end to end with the long-lived login under Docker isolation and `job_network: provider_proxy`. The 2026-12-02 run covered model turns, the job flags, Bash and `--resume` outside the runner daemon. Still open: a full runner job and a real platform MCP server call. This covers:
  - model turns with the models the app sends (an Opus model, a Sonnet model and a `[1m]` variant), because `subscriptionType` is unknown without the profile;
  - hooks and stream-json events;
  - Bash and Edit tool use;
  - the runner's MCP bridge tools;
  - WebFetch and WebSearch.
- L4. Startup requests with `user:inference` only: remote managed settings, policy limits and the model catalogue. They must not fail the job or delay it by more than a few seconds. Mostly covered on 2026-12-02 (policy limits OK, remote settings 404, bootstrap 403 and skipped). Still open: the startup delay inside a full runner job.
- L5. Usage-limit detection (`internal/provider/capacity.go`) still turns a subscription limit into `quota_exhausted` without the usage endpoint.
- L6. Three parallel jobs on one long-lived login (Part 2). One token used by three processes at once must not be throttled differently from one.
- L7. A revoked token: the job fails within seconds with a clear provider failure, and doctor reports it.

## Current behaviour (evidence)

### Part 1: Claude sign-in

- `configure` offers sign-in and runs `claude auth login` in a short container. The spec is at `cmd/meltora-runner/provider_sign_in.go:24-35`. The arguments are `docker run --rm -it --network bridge ...` with the login folder mounted at `/login` and `CLAUDE_CONFIG_DIR=/login` (`provider_sign_in.go:66-84`). Container output goes straight to the user's terminal (`provider_sign_in.go:116-121`), and Docker's default log driver also records it.
- The login folder is `<state>/providers/claude` (`provider_sign_in.go:46-48`), 0700 (`provider_sign_in.go:103-108`). `configure` sets `CLAUDE_CONFIG_DIR` to it in the local provider environment (`configure_command.go:222-227`).
- `providerLoginReady` accepts a Claude login only when it has a refresh token (`provider_sign_in.go:55-57`). A setup-token login would count as "not signed in".
- The sign-in hint is `sudo meltora-runner configure --sign-in` (`configure_command.go:333-338`). The instructions are "Open the link it shows in any browser, sign in, then paste the code you get back here." (`configure_command.go:379-384`).
- Job copy-in: `PrepareHomeWithLogin` copies `claudeAiOauth` only, plus `.claude.json` (`internal/isolation/home.go:52-65`, `164-186`).
- Login status for doctor: `isolation.HostClaudeLogin` (`internal/isolation/claude_login_status.go:49-77`) returns `Source`, `HasRefresh`, `AccountKnown` and `ExpiresAt`.
- The doctor check `claude-login-sync` (`internal/doctor/claude_login_check.go:15-69`) says "file login with no refresh token; not synced" and stops there (`:38-40`). It reports no expiry for such a login.
- `status` (`cmd/meltora-runner/status_report.go:19`) prints no login line.
- Capability: `AgentCapability` has `auth_ready`, `auth_mode` and `subscription_configured`, and no expiry (`api/runner/v1/capability.go:118-128`). App side: `agent-capability.schema.ts:6-26` (strict). The signing order is at `src/server/runners/policies/go-v1-capability-signing-payload.ts:80-89`. Any new field must be added there, in the Go order, or `orderedObject` throws. Nothing in the app shows a login expiry. The Providers tab has an empty `health: ''` slot (`use-live-runner-detail-model.ts:389`).

### Part 2: one job per runner

- `daemonJobSlots = 1` (`internal/daemon/daemon.go:49`). The heartbeat sends `JobSlots: daemonJobSlots` and `ActiveJobs` as 0 or 1 (`daemon.go:887-910`). No range check exists on the Go side.
- Start path: `startJobWithReviewFeedbackContinuation` (`internal/daemon/job.go:170`) refuses with `runner_busy` when `d.activeJob != nil`, an agent config scan runs, or a work-intake proposal runs (`job.go:196-197`). Otherwise it sets `d.activeJob` and runs `go jr.run()` (`job.go:225-263`). Jobs already run in their own goroutine.
- Single-job structures:
  1. `d.activeJob *jobRunner` and `jobMu` (`daemon.go:82-84`). These are read by:
     - cancel (`job.go:267-323`);
     - job control (`job_control.go:51-55`);
     - decisions (`decision_command.go:21-25`);
     - command recovery (`command_recovery.go:42-49`);
     - retire (`job_completion.go:116-119`);
     - the update drain (`update.go:219-224`);
     - emergency stop (`daemon.go:1362-1373`);
     - `renew_lease` (`daemon.go:1343-1358`).
  2. `lease.Manager{current *Lease}` (`internal/lease/lease.go:36-40`). `Acquire` replaces the current lease when the new fencing token is higher (`lease.go:56-68`). `Validate`, `Renew` and `Release` act on that one lease (`lease.go:70-146`).
  3. Journal `active_lease` with `singleton INTEGER PRIMARY KEY CHECK (singleton = 1)` (`internal/journal/journal.go:109-121`), plus `SaveLease`, `LoadLease` and `ClearLease` (`journal.go:312-351`). Startup recovers at most one lease (`daemon.go:279-300`).
  4. `isolation.RemoveRunnerContainers(runnerID)` removes every container labelled with the runner id (`internal/isolation/container.go:38-55`). It is called:
     - at the end of every job (`internal/daemon/job_completion.go:70`);
     - in recovered cancel (`job.go:305`);
     - at startup (`daemon.go:348`).

     With two jobs, the first one to finish kills the other's containers and its login helpers. This is the most dangerous point.
  5. `cleanupOrphanedJobState` removes every `job-*` and `home-*` under `jobs`, `job-results`, `job-homes`, `check-homes`, `sockets`, `tmux` and `supervisor/.herdr-exit-*` (`job.go:326-389`). It runs at startup without a lease (`startup_recovery.go:21-26`) and from recovered cancel (`job.go:323`).
  6. The preview job-network startup sweep keeps only the singleton lease's attempt (`internal/daemon/preview_deploy_tool.go:317-322`).
  7. Repository mirrors `<state>/repos/mirrors/repo-<hash>.git` have no lock between jobs (`internal/repo/repo.go:440-482`). Two first-time `clone --mirror` runs or two `fetch --prune` runs on one repository race (inferred).
  8. `Run` has no wait group for jobs on shutdown (`daemon.go:523-541`).
- Already per job: work dir, job home and check homes (MkdirTemp); sockets and MCP token; trusted results and npm cache; Agent Pack dir; prompt files; container names (`internal/isolation/container.go:28-31`, hashed from runner and attempt); preview job networks; egress rules per container; artifacts and checkpoints; hook spool (process mutex, events carry the attempt); Agent Pack cache (flock); the Claude login sync registry (keyed by attempt, `claude_login_sync.go:32,85`); supervisor sessions and herdr workspaces; runlock (per process, correct).
- Shared and acceptable: one provider proxy container on port 3128 and one internal network for all jobs (`internal/jobproxy/names.go:23-27`, `manager.go:22,117`). The network has no inter-container isolation, so jobs could reach each other (inferred). The artifact spool quota is 1 GiB across all jobs (`internal/collector/collector.go:22-23,51-58`).
- Job container limits come from config: `job_memory_mb` 4096, `job_cpus` 2, `job_pids` 512 (`internal/config/config.go:45-47,107-109`, validation at `:343`, `config.example.yaml:12-14`). They are applied as `--memory`, `--cpus` and `--pids-limit` (`internal/isolation/isolation.go:136-144`). There is no `--memory-swap` or `--memory-reservation`.
- Host resources: `capability.totalMemory()` reads `MemTotal` (`internal/capability/capability.go:438-454`). The manifest reports `cpus: runtime.NumCPU()` and `memory_bytes` (`capability.go:148-149`). Nothing reads `MemAvailable` or cgroups.
- The preview budget is `memory_budget_mb` or half of total memory (`internal/daemon/preview_hosting_runtime.go:38-47`). It is checked only against previews (`:132-138`). Job memory is not counted against it, and preview memory is not counted against jobs.
- Codex and OpenCode subscription logins are copied whole into each job home, with no sync (`home.go:74-81`). With several jobs, a Codex refresh-token rotation could race like approach A (inferred).
- App side:
  - The heartbeat schema is strict, with `job_slots` an optional integer from 1 to 1024 (`src/server/runner-protocol/v1/heartbeats/heartbeat-payload.schema.ts:5-10`). Fixtures: `valid/heartbeat--job-slots.json`, `invalid/heartbeat--zero-job-slots.json`.
  - Storage: `RunnerInstallation.maxConcurrentJobs Int @default(1)` and `reportedJobSlots Int?` (`prisma/schema.prisma:7662,7668`).
  - Enrollment inserts 1 for `maxConcurrentJobs` (`prisma/migrations/20260913010000_runner_enrollment/migration.sql:348-349`). No UI or API changes it later (inferred from the absence of a write path). The settings page shows it read only.
  - The lease gate is `min(maxConcurrentJobs, reportedJobSlots ?? maxConcurrentJobs)` (`src/server/execution-manifests/services/reserve-manifest-lease.service.ts:138-142,161-166`). **So today every runner stays at 1, whatever the runner reports.**
  - The pool cap is checked separately (`runner_pool_policy_denial`).
  - Places that ignore the reported slots or the minimum:
    - the fleet projection `availableSlots = maxConcurrentJobs - activeJobs` (`src/server/runners/fleet/policies/derive-runner-fleet-status.ts:103-109`);
    - the workflow-wait SQL `activeJobs < coalesce(reportedJobSlots, maxConcurrentJobs)` (`prisma/migrations/20261231224000_workflow_waits_executable/migration.sql:121`);
    - lease renewal `heartbeatActiveJobs > maxConcurrentJobs` → `runner_capacity_invalid` (`src/server/runners/leases/policies/evaluate-runner-job-lease-renewal.ts:73-74`).
  - Runner page: the Overview "Work" card has a `capacity` fact (`src/features/runners/hooks/use-live-runner-detail-model.ts:252-258`, en.json "Ticket slots", "{active} of {maximum} in use · {available} free"). The "Computer" card is at `:277-296`.
  - i18n: next-intl with 15 locales. Runner locale tests forbid pending keys (`src/features/runners/runner-detail-live-locales.test.ts:8-23`).

### Part 3: supervisor

- `supervisor: auto|herdr|tmux|direct` (`internal/config/config.go:105,283`). `selectSupervisor` (`internal/daemon/daemon.go:483-521`):
  - `auto` uses herdr when its socket exists, then tmux, then direct;
  - `herdr` and `tmux` fail the start when they are unavailable.
- The herdr socket is `HERDR_SOCKET_PATH` or `~/.config/herdr/herdr.sock` (`internal/supervisor/herdr.go:52-61`). The runner speaks herdr's socket API: `workspace.create`, `pane.send_input`, `pane.get` and `workspace.close` (`herdr.go:171-258`). It types the path of a private launch script into a pane (`herdr.go:236-238`).
- Supervisors in API-key mode: tmux and herdr are refused (`internal/config/provider_api_keys.go:48`).
- Provider environment applies to the direct, herdr and tmux supervisors only under `isolation: direct` (`docs/configuration.md:575-610`). There is no section about `supervisor` itself.
- systemd: `meltora-runner.service` runs as `meltora-runner` with `ProtectHome=tmpfs`, `ProtectSystem=strict`, `PrivateTmp=true`, `ReadWritePaths=/var/lib/meltora-runner`, and `AF_UNIX` allowed (`packaging/systemd/meltora-runner.service`). The user's home is `/var/lib/meltora-runner`, with shell `nologin` (`packaging/install.sh:1398`, `packaging/scripts/postinstall.sh:79`). So the default herdr socket would be `/var/lib/meltora-runner/.config/herdr/herdr.sock`, inside a 0700 tree that viewers cannot reach.
- herdr on this workstation is `herdr 0.9.0`, at `~/.local/bin/herdr`. Its binary contains `HERDR_SOCKET_PATH` and `HERDR_CLIENT_SOCKET_PATH`, but `herdr server` ignores `HERDR_CLIENT_SOCKET_PATH` and names the client socket after the API socket (`herdr.sock` gives `herdr-client.sock`); both are created 0600 whatever the umask (Part 3 review probe and repair 1, 2026-12-03). It has `herdr server` (headless) and named sessions (`--session`).
- `herdr-app` is a separate desktop app. Its help says "The terminals run in herdr-core (`hc`)". The hc manual says "It is not `herdr`, the older ...". herdr-app has no socket option, only `HERDR_APP_HOME`. hc reaches other places with `hc machine add --via <command>` and `hc connect` (API over stdin/stdout).

## Findings that decide the design

- F1. Part 1 needs no wire change to work. It needs a wire change only to show the expiry in the app.
- F2. Part 2 has no effect until the app changes. The app's `maxConcurrentJobs` is 1 for every runner and is never raised, and the lease gate takes the minimum. The runner can ship first: it stays at 1 until the app changes.
- F3. herdr-app cannot attach to the runner's herdr server (inferred, strong). herdr-app shows hc terminals, the runner drives classic herdr, and herdr-app has no option for another herdr socket. A viewer can attach with the classic `herdr` client through `HERDR_SOCKET_PATH` (inferred from the binary strings; live check H1).
- F4. Access to the herdr socket is control, not viewing. `pane.send_input` types into any pane, and panes run as `meltora-runner`, which can start Docker containers. Group access to the socket therefore equals running commands as the runner user.
- F5. Under herdr, the job command runs inside the herdr server's process tree, not inside `meltora-runner.service`. Docker isolation is unchanged. Direct isolation would run under the herdr unit's hardening instead of the runner unit's.

## Part 1: setup-token login (P1)

### Design

- Sign-in: `configure` runs the runner's own binary as the entrypoint of the sign-in container, in the same way as the exchange helper (parent record, Task 4). It is mounted read-only at `/opt/meltora-runner-helper/meltora-runner`, and the new hidden subcommand `meltora-runner claude-setup-token` runs it.
  - The container gets `-it` as today, `--log-driver none`, and the login folder at `/login`.
  - The subcommand opens a pseudo-terminal with `golang.org/x/sys/unix` (`/dev/ptmx`, `TIOCSPTLCK`, `TIOCGPTN`); no new module.
  - It starts `claude setup-token` on the pty's other end with `HOME=/tmp` and `CLAUDE_CONFIG_DIR=/tmp/claude-setup`, not `/login`.
  - It copies the user's keystrokes into the pty and copies the window size from the outer terminal.
  - It forwards claude's output to the outer terminal through a filter:
    - The filter holds back a tail as long as the longest marker, so a marker split across reads is still seen.
    - At the first "Long-lived authentication token created" it stops forwarding. From then on it only collects.
    - As a second guard, any `sk-ant-` run (case-sensitive), even before the marker, is replaced by `[hidden]` before forwarding.
  - After the marker, it strips ANSI and control sequences from the collected text. It takes the token between "):" (the end of "Your OAuth token (valid for ...)") and "Store this token securely", with the line breaks between the parts removed.
  - It validates the token: printable ASCII with no spaces, 20 to 4096 bytes. It then ends claude with SIGTERM and waits at most 5 s.
  - It writes `/login/.credentials.json`: 0600, temp file and rename, through `claudelogin.WriteFileAtomic`. The content is `{"claudeAiOauth":{"accessToken":<token>,"expiresAt":<now+365 days in ms>,"scopes":["user:inference"]}}`. The write replaces an approach-A login whole. A leftover `.claude.json` in `/login` is kept.
  - It prints one fixed line and exits 0. It exits non-zero with a fixed message and writes nothing when:
    - the markers never appear;
    - the token fails validation;
    - claude exits first;
    - 15 minutes pass.
- The token lives only in the helper's memory and the 0600 file. It never reaches an argument, an environment variable, the outer terminal, Docker's log or the runner's log.
- `providerLoginReady` accepts a Claude login when either:
  - it has a refresh token (approach A), or
  - it has an access token, `expiresAt` in the future, and `scopes` containing `user:inference`.
- `claudelogin` gains `Kind(login) LoginKind`, with `refreshing` (has a refresh token) or `long_lived` (none), and `ParseCredentials` keeps `Scopes`.
- Expiry reporting. "Renew" means `sudo meltora-runner configure --sign-in`, or the non-packaged hint from `signInHint`.
  - Doctor: check `claude-login`, renamed from `claude-login-sync` in the text; the check name stays the same for scripts. For a long-lived login:
    - OK: "long-lived login; expires on <date> (in N days)".
    - Warn from 30 days before expiry: "... renew it with: <hint>".
    - Fail when expired.
  - `status` prints one line: "Claude login: long-lived, expires on <date> (in N days)", with the same warning.
  - Capability `AgentCapability` gains two optional fields:
    - `auth_expires_at`: RFC 3339 UTC, only for a `long_lived` file login;
    - `auth_login_kind`: `long_lived` or `refreshing`, only for a subscription file login.

    Both are omitted otherwise. Both go into the Go signing order right after `subscription_configured`.
  - The app adds both fields to `agent-capability.schema.ts` (strict, optional), the signing order, valid and invalid fixtures, and the Providers tab `health` text. Within 30 days the text reads "Claude login ends on <date>. On the runner computer, run: sudo meltora-runner configure --sign-in". It uses a warning tone and is in all 15 locales.
  - The capability is re-collected on every reconnect and every configuration fetch (inferred; to be checked by the implementer). The daemon also re-collects it once a day so that the warning appears without a restart.
- Existing approach-A logins: see Q1. The recommendation is to keep them working unchanged and to show a doctor hint that recommends the switch. Part 2 keeps such a runner at one job.

### Acceptance (P1)

| ID | Requirement and observable scenario |
|---|---|
| P1-REQ-01 | `configure --sign-in` for Claude starts the sign-in container with the runner helper as the entrypoint, `--log-driver none`, the login folder at `/login`, no `-e` or `--env` carrying a login value, and `claude setup-token` run inside a pty. Test: exact argv; the helper's command line is `claude setup-token`. |
| P1-REQ-02 | Token capture from a fake `claude` that prints an Ink-like stream (ANSI codes, cursor moves, the token split over two lines at width 80 and whole at width 200, markers split across reads). The written file holds the exact token. The bytes forwarded to the terminal never contain the token or any `sk-ant-` run, at any chunk size from 1 byte to 64 KiB. |
| P1-REQ-03 | `.credentials.json` is a 0600 regular file written by rename. It contains exactly `claudeAiOauth` with `accessToken`, `expiresAt` (now plus 365 days, within 1 minute) and `scopes:["user:inference"]`, and no `refreshToken`. A previous approach-A file is replaced. A crash before the rename leaves the old file intact. |
| P1-REQ-04 | Failures write nothing and print a fixed message with no value: the markers never come; the token is empty, has a space or is over 4096 bytes; claude exits first; the 15-minute limit passes; the user presses Ctrl-C. `configure` then says how to try again, as today. |
| P1-REQ-05 | No token in the runner's log, Docker's log, the support bundle, an error string or a test log capture. Redaction tests are extended with a fake `sk-ant-oat01-...` value. |
| P1-REQ-06 | `providerLoginReady` and doctor accept a long-lived login (has an access token, a future `expiresAt` and `user:inference`). They refuse one that is expired, has no access token or lacks `user:inference`. Boundary: `expiresAt` exactly now is expired. |
| P1-REQ-07 | Job copy-in is unchanged: the job gets `claudeAiOauth` only, `SyncsLogin` is false, and no exchange or scheduled refresh runs for it. Test: three jobs with a long-lived login register no sync entry, and `refreshDue` is false. |
| P1-REQ-08 | Doctor for a long-lived login: OK at 31 days or more, Warn at 30 days down to 1 second, Fail when expired. The Warn and Fail text names the renew command for packaged and non-packaged state dirs. Approach-A text is unchanged, plus one line: "a long-lived login avoids refresh problems and allows parallel jobs; switch with: <hint>". |
| P1-REQ-09 | `status` shows the login kind and the expiry date, with the same 30-day warning, and never a value. The line is absent for an API key or keychain login. Neither doctor, status nor the capability reads or needs `subscriptionType` (it is null for a long-lived login, live check 2026-12-02). |
| P1-REQ-10 | The capability manifest has `auth_login_kind` and `auth_expires_at` only for a Claude subscription file login, and the signature covers them in the agreed order. They are absent for API-key mode, keychain, Codex and OpenCode. An old app that rejects unknown keys is not served: see Steps (the app ships first). |
| P1-REQ-11 | App: the schema accepts both fields as optional; invalid fixtures (an unknown kind, a non-UTC date, `auth_expires_at` without `auth_login_kind`) are rejected; the signing order matches Go byte for byte (a shared fixture vector). |
| P1-REQ-12 | App Providers tab: within 30 days of expiry the Claude row shows the warning with the date and the command. After expiry it shows "Claude login has ended" with the command. Otherwise it shows "Long-lived login until <date>". The text is readable by screen readers (no meaning in colour only) and in all 15 locales; the locale test has no pending keys. |
| P1-REQ-13 | Recovery: running `configure --sign-in` again replaces the login. Running jobs keep their own copy until they end, and the next job uses the new one. |
| P1-REQ-14 | D11: `configure` never offers or runs `claude auth login` for Claude any more; on a runner with an approach-A login it offers to sign in again, and the result is a long-lived login. Existing approach-A logins still pass `providerLoginReady` and still sync and refresh as before. D17: while work intake still uses `--bare`, doctor states in one line that work intake needs an API key when the runner has only a Claude subscription file login. |

## Part 2: parallel jobs (P2)

### Admission model (recommendation)

- Measure at every heartbeat and again just before accepting a job:
  - **memory available:** `MemAvailable` from `/proc/meminfo`. When the runner itself is in a cgroup with `memory.max` set, use the smaller of `MemAvailable` and `memory.max - memory.current`. Job containers run in Docker's cgroups, not in the runner's, so the host figure is the right one.
  - **CPUs:** `runtime.NumCPU()`, which honours the CPU affinity mask. Use the cgroup `cpu.max` quota when one is set.
- **Reserve for the host and Docker:** `max(1 GiB, 10% of MemTotal)`, plus the preview budget when preview hosting is on. Estimated.
- **Per-job reservation** (for admission only): `R_mem` and `R_cpu`.
  - For each running job, count its reservation minus what it already uses: `max(0, R_mem − current usage)`. The current usage comes from the job container's cgroup `memory.current`.
  - This stops several jobs that are still small from letting in more jobs than their later growth allows.
- Formula:
  - `new_now = floor((MemAvailable − host_reserve − Σ unused reservations of running jobs) / R_mem)`, bounded below by 0;
  - `cpu_total = floor(CPUs / R_cpu)`;
  - `slots = clamp(active + new_now, 1, min(cpu_total, owner_cap, login_cap, 1024))`;
  - `login_cap` is 1 for an approach-A Claude login and for a Codex or OpenCode subscription login (Q4). It is unbounded for a long-lived Claude login or an API key.
- Heartbeat `job_slots` = `slots`. That is the total the runner can hold right now, so the app's existing `activeJobs < job_slots` check works without new semantics.
- Local guard: the runner re-checks just before it accepts a `start_job`.
  - If the job no longer fits (memory fell since the heartbeat), it refuses with the existing `runner_busy` code. This inference was disproved in the app Part 2 review: the app only recorded the refusal, and the job failed when its lease expired. Two fixes follow. D18 stops the runner from refusing below the slots it last advertised. App Part 2b (`docs/development/runner-busy-redispatch.md` in the app repo) retries on the same runner with a 5/10/20/40/60 s backoff and fails with `runner_busy_retry_exhausted` after 5 refusals. Moving the job to another runner is follow-up ticket RUNNER-BUSY-REASSIGN.
  - The first job is always admitted when no job runs, so a small host never ends up with 0.
- Docker limits per job:
  - `--memory` stays the hard ceiling, `job_memory_mb`, default 4096.
  - `--memory-reservation` is added with `R_mem` (soft).
  - `--memory-swap` is set equal to `--memory`, so a job cannot push the host into swap.
  - `--cpus` stays `job_cpus` (2). CPU can be shared, so admission uses `R_cpu`, not the cap.
- Why live free resources and not a fixed number:
  - It follows what is really free: previews, other services and the owner's own work on the computer.
  - It needs no tuning.
  - It degrades to 1 on a busy host instead of overcommitting.
  - The limit (Q3): a job that grows after admission can still squeeze the host. The host reserve and `--memory` per job bound that.

### Per-job numbers

- Measured on this workstation on 2026-12-02 (point in time, not peak): 9 interactive Claude Code 2.1.33x processes had 307 MiB to 992 MiB resident memory, about 560 MiB on average. These are host sessions, not jobs.
- Estimated: a Codex CLI process uses 100 to 300 MiB (not measured). The agent's own memory is not what decides it. The tools the agent runs (`npm install`, `tsc`, test runners, builds) dominate, and they depend on the repository. Example: this app's `pnpm typecheck` needs an 18 GiB Node heap.
- The proposed 4 GiB and 2 CPUs as a reservation is too high for an 8 GB host:
  - With 4 GiB, an 8 GiB host (about 7.6 GiB usable, 1 GiB reserve) gets 1 job.
  - With 2 GiB it gets 3 jobs. Memory decides: CPU allows 4 jobs on 4 CPUs at `R_cpu` 1.
- Recommended defaults (estimates until measured):
  - `R_mem` 2 GiB, minimum 1 GiB;
  - `R_cpu` 1, minimum 0.5;
  - hard ceiling per job unchanged: 4 GiB, 2 CPUs, 512 pids.
- How to measure:
  - At the end of every job the runner reads the job container's cgroup v2 `memory.peak` (kernel 5.19 or later; otherwise the highest `memory.current` sampled every 10 s). It also reads `cpu.stat usage_usec`.
  - It logs both as `job_resource_peak` with the attempt id, the provider and the job kind.
  - After about 20 real jobs per provider, set `R_mem` to the 80th percentile of the peaks, rounded up to 0.5 GiB. Record the numbers here and mark them measured.
- New config keys, all optional and local only:
  - `max_jobs` (owner cap, 1 to 1024, absent means automatic);
  - `job_memory_reservation_mb` (min 1024);
  - `job_cpu_reservation` (min 0.5);
  - `host_memory_reserve_mb`.

  `job_memory_mb`, `job_cpus` and `job_pids` keep their meaning. Remote configuration cannot set `max_jobs` (Q2 alternative).

### Runner changes required by the audit

1. `d.activeJob` becomes `d.activeJobs map[attemptID]*jobRunner`, under `jobMu`. Cancel, job control and decisions select the job by attempt id; the command always carries the attempt. Emergency stop and the update drain act on all jobs. Command recovery checks the map. `renew_lease` renews by lease id.
2. `lease.Manager` holds a map keyed by attempt.
   - `Acquire` refuses a second lease for the same attempt unless the fencing token is higher (the same rule as today, per attempt).
   - `Validate(attemptID, fencing)` checks that attempt only.
   - `Current()` is replaced by `Get(attemptID)` and `All()`.
3. Journal: a new table `active_leases` keyed by `attempt_id`. A migration in `journal.go` copies the singleton row and drops the old table. Startup recovers every lease and sends one `lease_reconciliation_required` per recovered lease. The heartbeat state stays `reconciliation_required` while any recovered lease is unresolved.
4. Container cleanup per attempt:
   - Job end and recovered cancel call `RemoveJobContainers(runnerID, attemptID)`. That removes containers labelled with both the runner and the attempt, including the attempt's check tasks and helpers. The helpers get the attempt label.
   - Only startup with no live jobs calls `RemoveRunnerContainers`.
   - The refresh helper has no attempt. It keeps a distinct label and is removed by its own code.
5. `cleanupOrphanedJobState(keep set)` skips the directories of live and recovered attempts. Each job records its directories in the journal row, so startup knows them.
6. The preview job-network sweep keeps every recovered attempt.
7. Repository mirrors get a per-mirror flock, `<mirror>.lock`, held during `clone --mirror`, `fetch --prune` and `worktree prune`.
8. `Run` waits for jobs on shutdown, as today's single job is handled, with one wait group.
9. Heartbeat `ActiveJobs = len(activeJobs)`. `JobSlots` comes from the admission model.
10. Work-intake proposals and agent config scans no longer refuse because a job runs. Each takes one slot while it runs, under the same admission check. The agent config scan's `d.leases.Current() != nil` refusal (`agent_config_scan_command.go:110-111`) becomes "refuse only when the scan's own lease would clash".

### Wire and app

- Heartbeat gains one optional object, `job_capacity`. It is sent whenever `job_slots` is sent:

  ```json
  {"limited_by":"memory","memory_available_bytes":0,"memory_per_job_bytes":0,
   "host_reserve_bytes":0,"cpus":0,"cpus_per_job_milli":1000,"owner_cap":null}
  ```

  - `limited_by` is one of `memory`, `cpu`, `owner_cap`, `login` or `minimum`. `minimum` means the runner still advertises 1 although nothing fits.
  - All byte fields are integers from 0 to 2^53.
  - `cpus` is 1 to 4096; `cpus_per_job_milli` is 100 to 64000.
  - `owner_cap` is null or 1 to 1024.
  - The object is strict on both sides.
  - Exact wire (Go `v1.JobCapacity` in `api/runner/v1/job_capacity.go`, field `HeartbeatPayload.JobCapacity *JobCapacity` with tag `job_capacity,omitempty`, encoded after `job_slots`). All seven keys are always present, in this order:

    | Order | Key | Go type | JSON | Range |
    |---|---|---|---|---|
    | 1 | `limited_by` | `JobCapacityLimitedBy` (string) | string | `memory`, `cpu`, `owner_cap`, `login`, `minimum` (lower case, exact) |
    | 2 | `memory_available_bytes` | `int64` | integer | 0 to 2^53 (9007199254740992) |
    | 3 | `memory_per_job_bytes` | `int64` | integer | 0 to 2^53 |
    | 4 | `host_reserve_bytes` | `int64` | integer | 0 to 2^53 |
    | 5 | `cpus` | `int` | integer | 1 to 4096 |
    | 6 | `cpus_per_job_milli` | `int` | integer | 100 to 64000 |
    | 7 | `owner_cap` | `*int` | integer or `null` (never omitted) | `null`, or 1 to 1024 |

    - `memory_available_bytes` is the effective free memory the runner used: `MemAvailable`, or the smaller of that and `memory.max − memory.current` when the runner's own cgroup has a limit.
    - `memory_per_job_bytes` is `R_mem`, `host_reserve_bytes` the reserve including the preview budget, `cpus` the effective CPU count (affinity or `cpu.max` quota, rounded down, at least 1), `cpus_per_job_milli` is `R_cpu × 1000`, and `owner_cap` is local `max_jobs` (null when unset).
    - The heartbeat leaves out both `job_slots` and `job_capacity` only for runners older than 0.5.3. A missing key, an extra key, a non-integer number or a string number is invalid.
    - Example: `{"state":"idle","active_jobs":0,"unacked_count":0,"job_slots":3,"job_capacity":{"limited_by":"memory","memory_available_bytes":7516192768,"memory_per_job_bytes":2147483648,"host_reserve_bytes":1073741824,"cpus":4,"cpus_per_job_milli":1000,"owner_cap":null}}`
    - Shared vector: `api/runner/v1/testdata/heartbeat-job-capacity-vectors.json` (sha256 `f3a70cb0a6db75391f3eef66c81198723d5224a00c2c23181c022f8dd2dfacd6`). `valid[]` holds `{name, heartbeat, encoded}`: the app must accept `heartbeat`, and Go's `json.Marshal` of it equals `encoded`. `invalid[]` holds `{name, heartbeat}`: both sides must refuse it. Go test: `api/runner/v1/job_capacity_vectors_test.go`.
- App changes:
  1. `heartbeat-payload.schema.ts`: `job_capacity` optional and strict, with valid and invalid fixtures. A shared vector in `api/runner/v1/testdata` is copied byte for byte to the app fixtures, like `command--update.json`.
  2. Prisma: `RunnerInstallation.reportedJobCapacity Json?`, written by the ingestion repository next to `reportedJobSlots`. The heartbeat row is unchanged.
  3. `maxConcurrentJobs` becomes the owner's cap (Q2). Migration: the column becomes nullable with no default. Rows equal to 1 that were never edited become NULL; nothing can have edited them (F2). NULL means "automatic".
     - `effectiveJobSlots = min(cap ?? 1024, reportedJobSlots ?? 1)`. An old runner that sends no `job_slots` stays at 1.
     - Apply the same rule in the workflow-wait SQL (`migration 20261231224000 :121`), the plan-request SQL, the fleet projection (`derive-runner-fleet-status.ts:103-109`) and lease renewal (`evaluate-runner-job-lease-renewal.ts:73-74`). Renewal must not cancel a job because the reported slots dropped below the active count; it compares against the cap only.
     - The migration's runtime grants follow the app's runtime DML registry rule.
  4. Runner page, Overview "Work" card: the `capacity` fact shows "{active} running · can take {free} more now". A second line gives the reason in plain words:
     - memory: "Limited by free memory: {available} free, about {perJob} per job";
     - cpu: "Limited by processors: {cpus} processors, {perJob} per job";
     - owner cap: "Limited by your setting: at most {cap} jobs";
     - login: "One job at a time: this runner's Claude login must be renewed before jobs can share it";
     - minimum: "One job at a time: this computer has little free memory".

     When no capacity is reported: "One job at a time (runner version older than 0.5.3)". Text in all 15 locales.
  5. Prototype: the Runners detail screen (`data-screen-label="Runners"`, the detail overview rows `['Concurrency', sel.conc]` and `['Resource ceiling', ...]`, around byte 2209991 of `../Autonomous Delivery (standalone).html`) is the layout intent. The capacity fact sits where "Concurrency" sits, and the reason sits under it like the resource ceiling row.

### Acceptance (P2)

| ID | Requirement and observable scenario |
|---|---|
| P2-REQ-01 | Slots follow memory. With fake `/proc/meminfo` and CPU readers: MemTotal 8 GiB, MemAvailable 7 GiB, 4 CPUs, no jobs, defaults → `job_slots` 3, `limited_by` memory. 64 GiB, 16 CPUs → 16, limited by CPU. MemAvailable below reserve plus `R_mem` → 1, `minimum`. |
| P2-REQ-02 | Running jobs count by their unused reservation. Two running jobs using 0.5 GiB each, `R_mem` 2 GiB, MemAvailable 5 GiB, reserve 1 GiB → new_now = floor((5 − 1 − 3)/2) = 0, so `job_slots` = 2. |
| P2-REQ-03 | Owner cap: `max_jobs: 2` on a 64 GiB host → 2, `owner_cap`. `max_jobs` 0, 1025 or a non-integer is refused at config load with a clear message. Remote configuration cannot set it. |
| P2-REQ-04 | Login cap: an approach-A Claude login, or a Codex or OpenCode subscription login, gives `job_slots` 1 and `limited_by` login, on any host. A long-lived Claude login or an API key is not capped. Changing the login with `configure --sign-in` changes the cap at the next heartbeat, with no restart. |
| P2-REQ-05 | Local guard: a `start_job` that arrives when the job no longer fits is refused with `runner_busy` and leaves no lease, journal row, directory or container behind. The first job on an idle runner is always accepted. |
| P2-REQ-06 | Two jobs run at once end to end with fake providers: each has its own lease, journal row, work dir, home, containers and sockets. Ending, failing or cancelling job A leaves job B's containers, directories and lease untouched (the regression test for `RemoveRunnerContainers`). |
| P2-REQ-07 | Lease manager: per-attempt acquire, validate, renew and release. A second lease for another attempt is accepted. The same attempt with a lower or equal fencing token is refused. `Validate` for A never fails because B exists. |
| P2-REQ-08 | Journal: the migration from the singleton table keeps an existing lease. A restart with two saved leases recovers both and sends two reconciliation events. The migration runs once and is idempotent. |
| P2-REQ-09 | Orphan cleanup keeps the directories of live and recovered attempts and removes the rest. |
| P2-REQ-10 | Two jobs on the same repository at once: the first clone and later fetches are serialised by the mirror lock, and both jobs get correct workspaces. A stale lock from a crash does not block (flock is released with the process). |
| P2-REQ-11 | Cancel, job control and decision commands reach the named attempt only. An unknown attempt is refused as today. Emergency stop and the update drain cover all jobs: the drain waits for all of them, and the heartbeat reports `draining_for_update` until the last one ends. |
| P2-REQ-12 | Containers get `--memory-reservation` = `R_mem` and `--memory-swap` = `--memory`. `--memory`, `--cpus` and `--pids-limit` are unchanged. |
| P2-REQ-13 | At job end the runner logs `job_resource_peak` with the peak memory and the CPU time (bytes and microseconds only, no paths with secrets). It falls back to sampling when `memory.peak` is missing. |
| P2-REQ-14 | The heartbeat carries `job_capacity`, which the app schema accepts. The shared vector matches the Go encoder byte for byte. A heartbeat with an unknown key inside `job_capacity` is rejected by the app. |
| P2-REQ-15 | App dispatch uses `min(cap ?? 1024, reportedJobSlots ?? 1)` in the lease gate, the plan-request SQL, the workflow-wait SQL and the fleet projection. Lease renewal no longer fails a running job when the reported slots drop below the active count. A `runner_busy` refusal leaves the job queued for another try. The app did not do this; it moved to app Part 2b and is verified there. |
| P2-REQ-16 | Migration: existing runners get NULL (automatic). An old runner that reports no slots stays at 1. A runner reporting 3 gets 3 concurrent leases. A pool cap still applies. Covered by repository tests against an isolated test database. |
| P2-REQ-17 | Runner page: the capacity fact and its reason show for each `limited_by` value and for an old runner, in all 15 locales, with no pending keys. The reason is text, not colour. Checked against the prototype Runners detail screen at 1440×900, and at 390 px wide with no horizontal scroll. |
| P2-REQ-18 | Authorization: only members who can see the runner see its capacity. No new write API. The cap is edited on the runner host (Q2). |
| P2-REQ-19 | D18: a `start_job` is never refused with `runner_busy` while the runner's active jobs are fewer than the `job_slots` of the last heartbeat it sent successfully, even when free memory fell since then. At or above that count, and before the first heartbeat, live admission decides as in P2-REQ-05, and the first job is still always admitted. A draining runner refuses every new job. `max_jobs` and the login cap still win: when either is lower now than what was advertised, a job above it is refused with `runner_busy`. |
| P2-REQ-20 | D19: the runner reads host memory even when `/proc/meminfo` is hidden. The shipped `meltora-runner.service` has `ProtectProc=invisible` and no `ProcSubset=`. With `/proc/meminfo` readable, memory comes from it (source meminfo). With it hidden or malformed, memory comes from `sysinfo(2)` (source sysinfo), scaled by `mem_unit` and clamped by the runner cgroup's `memory.max` minus `memory.current`; the capability manifest's `memory_bytes` is that total, never 0 while sysinfo works. When sysinfo fails too, the source is unreadable: the runner admits one job at a time with `limited_by` `minimum`, and the heartbeat wire format is unchanged. The daemon records the source in the state directory; `status` prints a `host memory:` line for sysinfo and unreadable, and `doctor` has a `host-memory` check (Warn for both), each with the fix (reinstall the unit with install.sh, or remove `ProcSubset=pid`). darwin builds keep working. |

## Part 3: supervisor docs and the herdr offer (P3)

### Design

- `docs/configuration.md` gets a `### Supervisor` section:
  - The values are `auto`, `herdr`, `tmux` and `direct`. `auto` picks herdr when its socket exists, then tmux, then direct.
  - A supervisor only decides where the agent's terminal lives, so a person can watch it live. It does not change isolation: Docker jobs stay in their containers.
  - With `isolation: direct` under herdr, the agent runs inside the herdr service, not inside `meltora-runner.service`.
  - herdr and tmux are refused in API-key mode.
  - Socket access lets the viewer type into the job's terminal.
  - `HERDR_SOCKET_PATH` selects the socket.
- Packaging: a new unit `meltora-runner-herdr.service`:
  - `User=meltora-runner`, `Group=meltora-runner-viewers`;
  - `RuntimeDirectory=meltora-runner-herdr`, `RuntimeDirectoryMode=0770`;
  - `Environment=HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock` (repair 1: `HERDR_CLIENT_SOCKET_PATH` dropped, herdr ignores it; the client socket is `herdr-client.sock` beside it);
  - `ExecStart=<herdr path> server`;
  - `UMask=0007`;
  - the same hardening as the runner unit where herdr allows it, with `ReadWritePaths=/var/lib/meltora-runner` so that panes can reach job FIFOs and launch scripts.

  A drop-in for `meltora-runner.service` sets the same `HERDR_SOCKET_PATH` and `After=meltora-runner-herdr.service`. `/run` is not under `/home`, so `ProtectHome=tmpfs` does not hide it. Connecting to a socket on a read-only mount works (inferred; live check H2).
- Offer: `sudo meltora-runner configure` asks "Watch jobs live with herdr? [y/N]", interactive only, default no.
  - On yes, it checks that a `herdr` binary exists (it does not download one), and refuses one that is world-writable or not root-owned.
  - It creates the group `meltora-runner-viewers`, installs the unit and the drop-in, enables both, sets `supervisor: herdr`, and prints:
    - how to add a viewer: `sudo usermod -aG meltora-runner-viewers <user>`;
    - how to attach: `HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock herdr`;
    - the warning that viewers can type into jobs.
  - `--no-herdr` and non-interactive runs skip it. Doctor reports the herdr unit, the socket and the group.
- herdr-app: not supported for viewing (F3). The docs say so and give the classic `herdr` client instead.

### Acceptance (P3)

| ID | Requirement and observable scenario |
|---|---|
| P3-REQ-01 | `docs/configuration.md` has the Supervisor section with the facts above, each matching the code (selection order, refusals, socket variable), in plain short sentences. |
| P3-REQ-02 | The unit file and drop-in pass `systemd-analyze verify` in the packaging tests. They contain the user, group, runtime directory, mode, environment and `ReadWritePaths` named above. No path is under `/home`. |
| P3-REQ-03 | The configure offer: yes installs and enables both units, creates the group once (a second run is idempotent), and sets `supervisor: herdr`. No, non-interactive and `--no-herdr` change nothing. A missing herdr binary gives a clear message and changes nothing. An unsafe binary (not root-owned, or group- or world-writable) is refused. |
| P3-REQ-04 | The runner finds the socket through `HERDR_SOCKET_PATH`. With the socket missing and `supervisor: herdr` the start fails with the existing message. With `auto` it falls back to tmux or direct. |
| P3-REQ-05 | The socket is mode 0770 or stricter, owner `meltora-runner`, group `meltora-runner-viewers`. A user outside the group cannot connect. |
| P3-REQ-06 | The printed text and the docs say that a viewer can type into job terminals and that this is the same as running commands as the runner user. |
| P3-REQ-07 | Uninstall removes both units and the drop-in and leaves the group (it may hold people). The installer tests cover install, re-install and removal. |

Live checks for Part 3:

- H1. A viewer in the group attaches with `HERDR_SOCKET_PATH=... herdr` to the headless server, and sees a running job's workspace.
- H2. The runner under `ProtectSystem=strict` connects to the socket in `/run/meltora-runner-herdr`.
- H3. A job under herdr with Docker isolation runs and finishes as under `direct`.

## Exclusions

- Codex and OpenCode long-lived logins. They keep one job (Q4) until their refresh behaviour is studied.
- A Work queue item for an expired login (PRODUCT.md lines 85-93 describe pausing an attempt on an expired sign-in). This slice only warns. Recorded as a gap of the parent requirement.
- Editing the cap from the app. The cap is local in this slice (Q2).
- Per-job network isolation between jobs on the shared provider-proxy network. Recorded as a follow-up risk.
- herdr-app support, and an hc (herdr-core) supervisor (Q5).
- Downloading or updating herdr from the runner.
- The `--bare` work-intake call with a subscription login (pre-existing; Q7).

## Ordered steps

Part 1 (runner commit, then app commit; the app ships first):

1. `internal/claudelogin`: `Scopes` in `Login`, `LoginKind`, the `LongLivedReady(now)` predicate. Tests first.
2. `internal/claudelogin/setup_token.go`: the stream filter and the token extractor, as pure functions over byte chunks. Table tests for P1-REQ-02 and P1-REQ-04.
3. `cmd/meltora-runner/claude_setup_token.go`: the pty helper subcommand (the pty in a small `internal/pty` file on `x/sys/unix`), and the `main.go` case. Tests with a fake `claude` script.
4. `provider_sign_in.go`: the Claude spec uses the helper entrypoint, the mount and `--log-driver none`; `providerLoginReady` accepts long-lived logins. Argument tests.
5. Doctor, status and the capability fields; redaction tests.
6. App: schema, signing order, fixtures, Providers tab text, 15 locales. App checks: typecheck, lint, Fallow, tests, coverage and build, per the app's AGENTS.md.
7. Live checks L1 to L5 and L7, with the owner's approval. They must include one runner job that calls a platform MCP tool through the runner's bridge under the long-lived login.

Part 2 (runner commit; app commit; release v0.5.3 after both Part 1 and Part 2 runner commits are reviewed):

8. `internal/hostcapacity`: the meminfo, cgroup and CPU readers and the admission function. Tests for P2-REQ-01 to 04.
9. Lease manager map, journal migration, `activeJobs` map, per-attempt container cleanup, orphan keep set, preview sweep, mirror lock, shutdown wait group. Tests for P2-REQ-05 to 11, written before the code.
10. Docker flags and the peak measurement (P2-REQ-12, 13). Heartbeat `job_capacity` and the shared vector (P2-REQ-14).
11. App: the schema, migration, dispatch rule in all four places, renewal fix, ingestion, fleet DTO and runner page (P2-REQ-15 to 18).
12. Live check L6, and a three-job run on a host with 8 GiB or a memory-limited VM.

Part 3:

13. Docs, unit and drop-in, configure offer, installer and uninstall, doctor rows. Live checks H1 to H3.

## Verification commands

Runner (targeted; no full suite on this host):

- `go test ./internal/claudelogin/... ./internal/isolation/... ./internal/doctor/... ./internal/capability/...`
- `go test ./cmd/meltora-runner/ -run 'SignIn|SetupToken|Configure|Status'`
- `go test ./internal/lease/... ./internal/journal/... ./internal/hostcapacity/... ./internal/repo/...`
- `go test -timeout 25m ./internal/daemon/ -run 'Job|Lease|Heartbeat|Capacity|Drain|Cancel|Orphan'`
- `sh scripts/check.sh format vet` for the touched packages
- `sh packaging/tests/install_test.sh` and `postinstall_test.sh` (Part 3)
- `fallow audit --format json --quiet --explain --gate-marker agent` before each commit
- Part 1 live check: one runner job under the long-lived login calls a real platform MCP server tool and finishes; no token material in any log

App:

- `rtk proxy pnpm test src/server/runner-protocol src/server/runners src/server/execution-manifests src/features/runners --reporter=verbose`
- `NODE_OPTIONS=--max-old-space-size=18432 pnpm typecheck`, `pnpm lint`, Fallow, coverage, `pnpm build`
- Browser check of the runner detail page at `https://app.shortstack.dev`, at 1440×900 and 390 px.

## Decisions

- D1. Capture inside the container with the runner's own helper and a pty, not on the host. The token never crosses the Docker attach stream, so it never reaches Docker's log or the terminal scrollback. A host-side pty would see the stream after Docker logged it.
- D2. Two guards: stop forwarding at the success marker, and mask any `sk-ant-` run. The second protects against a changed screen order in a later Claude Code. The capture fails closed: no marker, no file.
- D3. `expiresAt` is now plus 365 days, from `TPe=31536000` in the Q1 spike. The screen's "valid for" text is not parsed. L2 checks the real lifetime, and the 30-day warning absorbs a small difference.
- D4. `scopes` is written as `["user:inference"]` to match what setup-token asks for. Claude Code checks this scope to treat the login as a subscriber login.
- D5. Approach A stays as a working fallback. Existing runners keep running after the upgrade (Q1).
- D6. `job_slots` keeps its meaning (the total the runner can hold now), so the app's dispatch arithmetic does not change. The reason goes into a separate object.
- D7. Admission uses live free memory minus the unused reservations of running jobs. A fixed number ignores the computer's real load, and plain free memory overcounts jobs that are still small.
- D8. The reservation is separate from the hard limit. The reservation decides how many jobs; the hard limit stops one job from taking the host.
- D9. The app ships its schema change before the runner sends new fields, because the app's schemas are strict. Order per part: app reviewed and deployed, then the runner release.
- D10. herdr is offered, never installed by download. The runner does not take on herdr's update chain.

Owner decisions of 2026-12-02 (given through the master session; the owner's rule is "every session uses one Claude account and a setup token, and the runner decides parallelism itself"):

- D11 (Q1, a+b). Approach-A logins keep working at one job. Doctor and status tell the owner to run `configure --sign-in` again. From now on `configure` always signs Claude in with `claude setup-token`; it never offers `claude auth login` again, and running it again on an approach-A runner replaces that login with a long-lived one. A's sync, exchange and refresh code stays in place for existing logins and is not removed in this slice. This replaces D5's "working fallback" wording: A is kept for existing logins only, never offered for new ones.
- D12 (Q2, a). The owner's lower cap is local `max_jobs` only. The app shows the runner's concurrency as "automatic", read only. An editable cap in the app (Q2 c) is a follow-up.
- D13 (Q3, a). Live admission by free memory, with the first job always admitted, capped by CPUs and `max_jobs`, and a host reserve.
- D14 (Q4, a). Codex and OpenCode stay at one job. Follow-up ticket RUNNER-PARALLEL-CODEX (Codex refresh race check) is next after this slice.
- D15 (Q5, a). `R_mem` defaults to 2 GiB. `memory.peak` is logged per job. The 4 GiB hard limit stays.
- D16 (Q6, a). The herdr service with its socket in `/run/meltora-runner-herdr` and group `meltora-runner-viewers`. The docs and the installer prompt carry the trusted-admins warning. A read-only `meltora-runner watch` is the next follow-up.
- D17 (Q7, a). Dropping `--bare` for subscription file logins is a separate small commit after Part 1. Until then, doctor says clearly that work intake needs an API key.
- D18 (master, 2026-12-02, defence in depth). The runner honours what it last advertised. While its active jobs are fewer than the `job_slots` of the last heartbeat it sent successfully, it never refuses a `start_job` with `runner_busy`. Live admission still applies at or above that count and before the first heartbeat, and the first job is always admitted. Only the memory and CPU check is relaxed: draining, `max_jobs` and the login cap still refuse. The app's re-dispatch of refused jobs is a separate app slice (Part 2b).
- D19 (master, 2026-12-02, found on a production host). `ProcSubset=pid` in `meltora-runner.service` hides `/proc/meminfo` from the daemon, so the manifest reported "Memory 0 B" and live admission silently stayed at one job. Do all three: (a) drop `ProcSubset=pid` from the runner unit and keep `ProtectProc=invisible` and the other hardening; the packaging test asserts both. (b) When `/proc/meminfo` is unreadable or malformed, read memory with `sysinfo(2)` (total, and available ≈ freeram + bufferram, scaled by `mem_unit`; under-admitting is acceptable), clamped by the runner cgroup's `memory.max` minus `memory.current` as before, behind an injectable function; Linux only, darwin keeps `sysctl hw.memsize`. The capability manifest's total uses the same reader. `Host` carries the source: meminfo, sysinfo or unreadable. (c) Admission never drops to one job silently: doctor and status name the fallback or the unreadable state with the fix (reinstall the unit, or drop `ProcSubset=pid`). The heartbeat wire format does not change; unreadable memory reports `limited_by` `minimum`. The updater never rewrites unit files, so (b) and (c) are what reach hosts that are already installed.

## Open questions

- Q1. What happens to existing approach-A logins?
  - Options:
    - (a) keep them working at 1 job, with a doctor and app hint to switch;
    - (b) switch them automatically at the next `configure`;
    - (c) remove approach A in 0.5.3.
  - Recommendation: (a). It is safe and reversible. The sync and refresh code is already idle for long-lived logins. Remove A in a later release once no runner reports `auth_login_kind: refreshing`.
- Q2. Where does the owner's lower cap live?
  - Options:
    - (a) local config `max_jobs` on the runner, reported as `owner_cap`, with the app column `maxConcurrentJobs` nullable and NULL meaning automatic;
    - (b) an editable cap in the app's runner settings;
    - (c) both, using the smaller.
  - Recommendation: (a) now, (c) later. The app has no write path today, and the host owner knows what else runs on the computer.
- Q3. Admission by live free memory (recommended), or a fixed slot count from `MemTotal` and CPUs?
  - Live admission adapts to the real load but can change between heartbeats. Live checks then refuse with `runner_busy`.
  - The fixed count is steadier but can overcommit on a busy host.
  - Recommendation: live, with the first job always admitted.
- Q4. Codex and OpenCode subscription logins:
  - Options:
    - (a) keep them at 1 job (same inferred refresh race as approach A);
    - (b) allow parallel jobs now;
    - (c) study Codex refresh first.
  - Recommendation: (a), with (c) as a follow-up.
- Q5. herdr-app viewing:
  - Options:
    - (a) document the classic `herdr` client only;
    - (b) add an hc (herdr-core) supervisor later, so herdr-app can show jobs through `hc machine add --via 'sudo -u meltora-runner sh -c'`;
    - (c) a read-only `meltora-runner watch <attempt>` that follows the job's output with no input.
  - Recommendation: (a) now, and (c) as the safe follow-up for people who should only watch, because socket access is control (F4).
- Q6. Default `R_mem` 2 GiB and `R_cpu` 1 before measurements? Option: 3 GiB to be safer on small hosts. Recommendation: 2 GiB, then replace it with the measured 80th percentile after about 20 jobs per provider.

- Q7. Prompt-only work intake runs Claude with `--bare` (`internal/provider/provider.go:397`), which never reads an OAuth login. So it needs an API key today, with approach A or B.
  - Options:
    - (a) drop `--bare` for a subscription file login and keep the isolation flags (`--tools ""`, `--no-session-persistence`, an empty `--mcp-config` with `--strict-mcp-config`). Add flags so that no user, project or local settings, hooks or CLAUDE.md load (inferred: `--setting-sources` or an empty `--settings`; check against the 2.1.326 help text);
    - (b) keep it API-key only, and say so in doctor and the docs, so intake fails clearly on a subscription-only runner;
    - (c) run intake through the full job path instead of the prompt-only spec.
  - Recommendation: (a), as a small separate change after Part 1, with an argv test that tools, MCP and session persistence stay off. Until then, add (b)'s doctor line. Not part of Part 1's commit.

## Follow-up

- Per-job network isolation on the shared provider-proxy network.
- A Work queue item when the login has ended (PRODUCT.md lines 85-93).
- Long-lived logins for Codex. The Codex refresh-race check for parallel jobs is ticket RUNNER-PARALLEL-CODEX (brain id 490), next after this slice.
- Part 1 review leftovers, not blocking: a `.tmp-<hex>` file holding the token can stay in the 0700 login folder if the helper is SIGKILLed between write and rename; a hand-edited `expiresAt` past year 9999 would produce an `auth_expires_at` the app rejects; the Codex sign-in container still lacks `--log-driver none`.
- Part 2 review leftovers, not blocking:
  - close the shutdown window, by refusing `start_job` once a shutdown flag is set under `jobMu` or by waiting for `readLoop`;
  - delete or lock the unused `CreateWorktree` and `RemoveWorktree`;
  - the preview budget counts memory twice when previews are already running;
  - on macOS the slot count falls back to 1 with a misleading reason;
  - the last memory sample is lost when a container exits;
  - `cancelRecoveredLease` with no active jobs runs the full cleanup, which can delete a running work-intake proposal's home (this was already true at baseline).
- The live 3-job run from the parent record is no longer needed for long-lived logins. It still applies to approach A if A is kept with more than one job, which this slice does not allow.

## Part 1 implementation record (runner side)

Scope: Ordered steps 1 to 5, P1-REQ-01 to 10, 13 and 14 (runner), D1 to D4, D11 and D17. Not done here: step 6 (app), step 7 (live checks L1 to L7), P1-REQ-11's app schema and P1-REQ-12. Nothing is committed.

### Execution notes and decisions

- Helper path. The sign-in container mounts the runner binary read-only at the existing helper path `/opt/our-runner-helper/our-runner` (`isolation.RunnerHelperBinary`, the same path the login exchange already uses) instead of a new meltora path. Because that basename is the legacy name, `claude-setup-token` was added to `commandsSpawnedInsideJobs` so the legacy-name notice is not printed inside the container. `isolation.MountableRunnerExecutable` is shared by the exchange and the sign-in.
- Container argv for Claude: `--log-driver none`, `--env HOME=/tmp`, `--volume <loginDir>:/login`, `--volume <runner>:/opt/our-runner-helper/our-runner:ro`, `--entrypoint /opt/our-runner-helper/our-runner`, image, `claude-setup-token`. The helper then runs `claude setup-token` in a pty. Codex argv is unchanged (it still has no `--log-driver none`; out of scope).
- Capture. `claudelogin.SetupTokenCapture` holds back any possible marker prefix, stops forwarding at the success marker and masks any `sk-ant-` run fail-closed, so a token in an unexpected place is never forwarded. A malformed token gives the fixed error "Claude Code showed a token in an unexpected form". Every failure message is a fixed string starting "claude sign-in failed: ".
- Process control. The child gets its own session and controlling tty; on success, deadline (15 min) or a signal the helper sends SIGTERM to the process group, waits 5 s, then SIGKILL. The window size and SIGWINCH are forwarded, and the terminal is put in raw mode and always restored.
- The helper's scratch HOME is `/tmp` and `CLAUDE_CONFIG_DIR=/tmp/claude-setup`, so Claude's own state never lands in the login folder. The login is written with `claudelogin.WriteFileAtomic` (0600, rename), which replaces an approach-A file and keeps `.claude.json`.
- Echo. The pty echoes the pasted authorization code back to the user's own terminal. That is the user's input on the user's terminal, not the token, so it is not masked.
- Pinned image. The success and prompt markers were checked offline against the `claude` 2.1.326 binary in `ghcr.io/meltora/runner-job@sha256:0ba7b128...`. The pty tests passed inside that image with the sign-in flags (`--cap-drop ALL`, `--read-only`, uid 10001, `--log-driver none`, no network). An end-to-end run in the image with a fake `claude` on PATH and the runner at the helper path exited 0, forwarded no `sk-ant` bytes, and wrote a 0600 `.credentials.json` owned by the container user. The real Ink output has not been checked live (L1).
- Readiness (D3, D11, D14). `providerLoginReady` for Claude is `HasRefresh || LongLivedReady(now)`; approach-A logins still pass, and their sync and refresh code is untouched. `configure` never runs `claude auth login`; a ready approach-A login gets an offer to switch ("Switch to a long-lived login now? [Y/n]"), a non-interactive run prints the switch hint, and a sign-in that leaves a refreshing login is reported as not done.
- Doctor. The check keeps its name `claude-login-sync`. Long-lived: Fail without `user:inference`, Fail when expired (expiry exactly now counts as expired), Warn when 30 days or less remain, OK otherwise; Warn and Fail name the renew command from `SignInHint` (packaged or `--state-dir`). The approach-A detail is unchanged, and the extra switch line is added as a new line on both the sync path and the direct-isolation path.
- D17 is a separate check `claude-work-intake`, shown only for a Claude subscription file login with no API key: Warn when work intake is enabled with the Claude adapter, otherwise Skip, both saying intake needs an API key.
- Capability (D4). `auth_login_kind` and `auth_expires_at` are set only for `claude` and its `claude-code` alias, in subscription mode, from the configured `CLAUDE_CONFIG_DIR`, and only when the login parses. `refreshing` carries no date; `long_lived` carries an RFC 3339 UTC date in whole seconds with `Z`. Both use `omitempty` and follow `subscription_configured` in the agreed signing order. `subscriptionType` is never read. Status reads the same configured folder.
- Daily re-collection. The daemon re-publishes the capability every 5 minutes (`capabilityRefreshInterval`, `internal/daemon/daemon.go:47`), so the expiry and kind are already re-collected well within a day; no new timer was added.
- Shared vector. The app's `go-agent-capability-login-vectors.json` (runner-setup-token worktree) is mirrored byte for byte as `api/runner/v1/testdata/agent-capability-login-vectors.json`; the test decodes each `agent` with unknown fields disallowed and checks that `json.Marshal` equals `signed`. It failed before the fields existed and passes now. This is the runner half of the P1-REQ-10/11 byte-for-byte evidence.

### Changed paths

Modified: `api/runner/v1/capability.go`, `cmd/meltora-runner/configure_command.go`, `cmd/meltora-runner/configure_prompts_test.go`, `cmd/meltora-runner/doctor_command.go`, `cmd/meltora-runner/legacy_command_name.go`, `cmd/meltora-runner/legacy_command_name_test.go`, `cmd/meltora-runner/main.go`, `cmd/meltora-runner/provider_sign_in.go`, `cmd/meltora-runner/status_report.go`, `internal/capability/capability.go`, `internal/claudelogin/login.go`, `internal/doctor/claude_login_check.go`, `internal/doctor/claude_login_check_test.go`, `internal/doctor/doctor.go`, `internal/doctor/setup.go`, `internal/isolation/claude_login_status.go`, `internal/isolation/claude_login_status_test.go`, `internal/isolation/login_exchange.go`.

New: `api/runner/v1/agent_capability_login_vectors_test.go`, `api/runner/v1/testdata/agent-capability-login-vectors.json`, `cmd/meltora-runner/claude_setup_token.go`, `cmd/meltora-runner/claude_setup_token_test.go`, `cmd/meltora-runner/provider_sign_in_test.go`, `cmd/meltora-runner/status_claude_login.go`, `cmd/meltora-runner/status_claude_login_test.go`, `internal/capability/claude_login_kind.go`, `internal/capability/claude_login_kind_test.go`, `internal/claudelogin/login_kind.go`, `internal/claudelogin/login_kind_test.go`, `internal/claudelogin/setup_token.go`, `internal/claudelogin/setup_token_test.go`, `internal/daemon/claude_login_long_lived_test.go`, `internal/isolation/job_home_long_lived_login_test.go`, `internal/isolation/runner_helper.go`, `internal/isolation/runner_helper_test.go`, `internal/pty/pty_linux.go`, `internal/pty/pty_other.go`, `internal/pty/pty_linux_test.go`, `internal/supportbundle/supportbundle_login_test.go`.

### Test evidence (2026-12-02, linux/amd64)

| Command | Result |
|---|---|
| `go test -count=1 ./internal/claudelogin/... ./internal/isolation/... ./internal/doctor/... ./internal/capability/...` | 605 passed |
| `go test -count=1 ./cmd/meltora-runner/ -run 'SignIn\|SetupToken\|Configure\|Status\|ProviderLogin\|LegacyName\|Doctor'` | 135 passed |
| `go test -count=1 ./internal/daemon/ -run 'ClaudeLogin\|LongLived\|Refresh'` | 32 passed |
| `go test -count=1 ./internal/pty/ ./internal/supportbundle/ ./internal/redact/ ./api/runner/v1/` | 266 passed |
| `go test -race -count=1 ./internal/claudelogin/ ./internal/pty/` | 107 passed |
| `go test -race -count=1 ./cmd/meltora-runner/ -run 'SetupToken\|SignIn'` | 22 passed |
| `go test ./cmd/meltora-runner/ -run 'SetupToken\|LegacyName' -count=3` | 57 passed (flake check) |
| `sh scripts/check.sh format vet` (includes darwin vet) | exit 0 |
| Pinned image: pty tests and the fake-claude end-to-end run | passed (see notes) |

The Part 2 daemon and lease commands were not run; Part 1 does not touch those packages. Fallow audit was not run (no commit).

### Candidate status (Part 1, runner side; the reviewer decides)

| ID | Candidate | Evidence |
|---|---|---|
| P1-REQ-01 | met | `provider_sign_in_test.go` exact argv for Claude and Codex, no `--env` with a login value; `claudeSetupTokenCommand` is `claude setup-token`. |
| P1-REQ-02 | met (fake stream) | `setup_token_test.go` Ink-like stream at widths 80 and 200, split markers, every chunk size 1 byte to 64 KiB, no `sk-ant-` forwarded; command success test writes the exact token. Real Ink output is live check L1. |
| P1-REQ-03 | met | Command success test (injected clock): 0600, exact contents, `expiresAt` now plus 365 days (`LongLivedLifetime`, also in `login_kind_test.go`), no `refreshToken`, approach-A file replaced, `.claude.json` kept. Rename safety: `WriteFileAtomic` tests in `lock_test.go`, and failures keep the existing login. |
| P1-REQ-04 | met | Command failure table: arguments, early exit, no marker, bad token form, deadline, signal, claude missing; nothing written, nothing leaked, fixed message. Token-form cases (empty, space, over 4096 bytes, non-ASCII) are in `setup_token_test.go` and `login_kind_test.go`. `configure`'s retry text is unchanged. |
| P1-REQ-05 | met in tests | Capture masking; fixed error strings; `ParseCredentials` error test; status, capability and doctor leak checks; `supportbundle_login_test.go` with a fake `sk-ant-oat01-` login under `providers/claude`; `--log-driver none` for Docker's log. Live log check is L-series. |
| P1-REQ-06 | met | Readiness table in `provider_sign_in_test.go` and `login_kind_test.go` (expired, exactly now, no access token, no or wrong scope); doctor long-lived tests. |
| P1-REQ-07 | met | `job_home_long_lived_login_test.go` (three jobs, `SyncsLogin` false) and `claude_login_long_lived_test.go` (three jobs register no sync entry, `refreshDue` false at expiry within the window, no exchange). |
| P1-REQ-08 | met | `TestClaudeLoginCheckForALongLivedLogin`, `TestClaudeLoginCheckRecommendsTheSwitchForARefreshingLogin`, `TestStateDirSignInHintForDoctor`. Note: between 30 and 31 days remaining the check is OK (Warn starts at 30 days or less). |
| P1-REQ-09 | met | `status_claude_login_test.go`: kind, date, 30-day warning, expired, no value; no line for API key, no login folder, keychain or no file. `subscriptionType` is not read. |
| P1-REQ-10 | met (runner) | `claude_login_kind_test.go` (only Claude subscription file login, signing order, absent for API key, Codex, OpenCode, no file) and the shared vector test. The app-first rollout is the app's step. |
| P1-REQ-11 | runner half only | Shared vector test passes byte for byte; the app schema is not in this part. |
| P1-REQ-12 | not started | App side. |
| P1-REQ-13 | met in tests | Command success test replaces an existing login; the configure switch test re-signs in; jobs keep their copied home until cleanup (unchanged copy-in). |
| P1-REQ-14 | met | Configure tests (switch offer, refused switch, a sign-in that leaves a refreshing login); refreshing readiness rows; existing sync and refresh tests unchanged and passing; `TestClaudeWorkIntakeCheckSaysASubscriptionLoginNeedsAnAPIKey`. |

### Open risks

- The real `claude setup-token` Ink output was not checked live (L1). The marker strings come from the 2.1.326 binary; a Claude Code update that changes them makes the sign-in fail closed with "the sign-in ended without a long-lived token".
- `status` run without root cannot read a root-owned login folder, so the Claude line is then absent rather than wrong.
- The pasted authorization code is echoed to the user's terminal by the pty.
- The Codex sign-in container still has no `--log-driver none`.

## Review (Part 1 runner)

Reviewer: fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-02. Reviewed the uncommitted tree against `9b00457` (18 modified, 21 untracked paths) from the contract, the source and my own runs, not from the implementation record. No product code was changed.

Verdict: `changes_requested (Part 1 runner)`. One in-scope ID is `partial` (P1-REQ-05: a required test extension is missing; the behaviour itself is in place). Every other in-scope ID is `implemented`. P1-REQ-12 is app-only and out of scope here; P1-REQ-11 is reviewed here only for the runner half (the shared vector).

### Commands run by the reviewer

| Command | Result |
|---|---|
| `go test -count=1 ./internal/claudelogin/... ./internal/isolation/... ./internal/doctor/... ./internal/capability/...` | 605 passed |
| `go test -count=1 ./cmd/meltora-runner/ -run 'SignIn\|SetupToken\|Configure\|Status\|ProviderLogin\|LegacyName\|Doctor'` | 135 passed |
| `go test -race -count=1 ./internal/claudelogin/ ./internal/pty/` | 107 passed |
| `go test -race -count=1 ./cmd/meltora-runner/ -run 'SetupToken\|SignIn'` | 22 passed |
| `go test -count=1 ./internal/daemon/ -run 'ClaudeLogin\|LongLived\|Refresh'` | 32 passed |
| `go test -count=1 ./internal/pty/ ./internal/supportbundle/ ./internal/redact/ ./api/runner/v1/` | 266 passed |
| `sh scripts/check.sh format vet` | exit 0 |
| `cmp` and `sha256sum` of `api/runner/v1/testdata/agent-capability-login-vectors.json` against the app's `go-agent-capability-login-vectors.json` (runner-setup-token worktree) | byte-identical, `26698e53…5e6f` for both |
| Fallow audit | not applicable: no `fallow` binary or configuration in this Go repository |
| Pinned image (`runner-job@sha256:0ba7b128…`), offline: `claude --version` and `grep -c -a -F` on `claude.exe` | 2.1.326; "Long-lived authentication token created" 1, "Your OAuth token (valid for" 2, "Store this token securely" 2. The success component renders, in order: the marker, "Your OAuth token (valid for <duration>):", the token (`color:"warning"`), then "Store this token securely". No clipboard or OSC 52 write of the token was found near the setup-token code. The shown duration comes from the server's `expiresAt` (`Qo(o.expiresAt…)`), so L2 is what proves the 365-day assumption (D3). |
| Reviewer end-to-end run in the pinned image: a freshly built runner mounted read-only at `/opt/our-runner-helper/our-runner`, with a fake `claude` on PATH, under `script` (a real tty, 40×120), with `--log-driver none --read-only --cap-drop ALL --user 10001:10001 --network none`, and an approach-A file in `/login` | Success case: exit 0; the window size reached claude (`stty size` → `40 120`); 0 `sk-ant` and 0 token bytes in the terminal capture; `.credentials.json` replaced whole, `-rw-------` owned by the container user, `{"claudeAiOauth":{"accessToken":…,"expiresAt":<now+365d>,"scopes":["user:inference"]}}`. Ctrl-C case (byte `0x03` typed at the paste prompt): exit 1, `claude sign-in failed: the sign-in ended without a long-lived token`, the old login file left as it was. |

### Requirement status

| ID | Status | Evidence |
|---|---|---|
| P1-REQ-01 | implemented | Argv: `cmd/meltora-runner/provider_sign_in.go:78-110`. For Claude it has `--log-driver none`, `--env HOME=/tmp` (the only `--env`), the login folder at `/login`, the runner mounted `:ro` at `isolation.RunnerHelperBinary`, `--entrypoint` set to that binary, and `claude-setup-token`. There is no `CLAUDE_CONFIG_DIR` and no login value in `-e`. The helper runs `claude setup-token` (`claude_setup_token.go:28`) in a pty (`internal/pty/pty_linux.go:11-33`, `claude_setup_token.go:68-76`, `Setsid`/`Setctty`). Tests: `TestProviderSignInArgumentsRunTheSetupTokenHelperForClaude` (exact argv, no `--env` other than HOME, no `auth login`). The executable path is validated (`internal/isolation/runner_helper.go:23-38`). |
| P1-REQ-02 | implemented (fake stream; real Ink output is L1) | Filter: `internal/claudelogin/setup_token.go:35-122`. Before the marker it holds back the longest pending suffix that is a prefix of either the success marker or `sk-ant-` (`heldMarkerPrefix`, `:111-122`), so a marker or an `sk-ant-` split at any chunk boundary is still seen. At the first `sk-ant-` it forwards only the bytes before it plus `[hidden]` and then stops forwarding for good (`:99-109`). After the marker it only collects, up to 256 KiB (`:36-39`, `:91-97`). On EOF, `Flush` forwards held bytes through the same mask (`:54-60`). Those bytes are at most a strict prefix of a marker (≤ 38 bytes, or ≤ 6 bytes of `sk-ant`), so no token byte is released. Input shorter than the marker is held and then flushed the same way. Extraction strips ANSI, OSC and charset sequences and joins the trimmed lines between "):" and "Store this token securely" (`:62-89`). Tests: `TestSetupTokenCaptureFindsTheTokenAndForwardsNoneOfIt` at widths 80, 80 coloured per line, 200 and 40, chunk sizes 1-97, 128, 256, 1000, 4096, 32 KiB and 64 KiB; the forwarded bytes equal exactly the stream before the marker, with no 12-byte window of the token. `TestSetupTokenCaptureHidesAnSkAntRunBeforeTheMarker`, `TestSetupTokenCaptureForwardsScreenOutputAtOnce`. Reviewer e2e above. |
| P1-REQ-03 | implemented | `claudelogin.LongLivedCredentials` (`login_kind.go:59-71`) writes exactly `accessToken`, `expiresAt` = now + `LongLivedLifetime` (365 d), `scopes:["user:inference"]` and no `refreshToken`. `WriteFileAtomic(loginDir, ".credentials.json", …, -1)` (`claude_setup_token.go:117`, `lock.go:180-…`) uses an `O_EXCL` 0600 temp file in the same directory, fsync, then rename. The temp file is removed on error. Tests: `TestClaudeSetupTokenWritesTheLongLivedLogin` (0600, byte-equal contents, approach-A file replaced, `.claude.json` kept), `TestClaudeSetupTokenKeepsAnExistingLoginOnFailure`. Reviewer e2e confirmed the mode, the owner and the replacement. Residual (not blocking): a SIGKILL between the temp-file write and the rename could leave a 0600 `.tmp-<hex>` holding the token in the 0700 login folder. The old file stays intact, as required. |
| P1-REQ-04 | implemented | Every failure returns before the write, with a fixed `claude sign-in failed: …` string (`claude_setup_token.go:47-50, 88-119`). Covered: no marker or claude exits first (`exited` → 2 s drain → `ErrSetupTokenNotShown`); empty token, token with a space, token over 4096 bytes, or non-ASCII (`CheckSetupToken`, `login_kind.go:47-57`); the 15-minute deadline (`:96-99`); a signal (`:100-103`, with SIGINT, SIGTERM and SIGHUP registered at `:213-216`). Ctrl-C reaches claude as `0x03` through the raw pty, claude exits, and the helper fails closed (reviewer e2e). In each case the child's process group gets SIGTERM, then SIGKILL after 5 s (`:198-211`). A token shown just before claude exits is accepted (`TestClaudeSetupTokenAcceptsATokenShownJustBeforeClaudeExits`); that is a reasonable reading of "claude exits first". `configure` adds "try again with: <hint>" (`configure_command.go:380-386`). Tests: `TestClaudeSetupTokenFailuresWriteNothing` (7 cases: no `.credentials.json`, no `.tmp-*`, no token bytes on stdout or stderr), `TestSetupTokenCaptureFailures`. |
| P1-REQ-05 | **partial** | The behaviour is in place: the token never enters argv or env; `--log-driver none` is set; the filter is as above; error strings are fixed; the support bundle leaves out `providers/claude/.credentials.json` (`supportbundle_login_test.go`); status, capability and doctor tests check that no value leaks; and the daemon sync test calls `assertNoTokenLogged`. **Missing:** the contract says "Redaction tests are extended with a fake `sk-ant-oat01-...` value". Neither `internal/redact/*_test.go` nor `internal/agentactivity/sanitize_test.go` (the pattern redaction applied to job output, which only covers `sk-ant-api03-…` at lines 31 and 111) has been changed. A job agent can read its copied `.credentials.json` and print it, so the job-output redaction of an `oat01` token is the path this test must pin. |
| P1-REQ-06 | implemented | `LongLivedReady` (`login_kind.go:43-45`): access token present (`ParseCredentials` refuses an empty or missing one, `login.go:152-154`), `ExpiresAt > now` in ms, and the exact `user:inference` in scopes. `providerLoginReady` is `HasRefresh \|\| LongLivedReady(now)` (`provider_sign_in.go:57-62`). Doctor: `longLivedLoginCheck` (`internal/doctor/claude_login_check.go:104-122`) fails when the login lacks the scope or `remaining <= 0`. Boundaries tested: `TestLongLivedReady` (exactly now → false; 1 ms ahead → true; wrong case → false; no scopes → false); `TestProviderLoginReadyForClaude`; doctor "expires exactly now" → Fail. A login with no access token makes doctor Warn with "unparsable" (existing path), not OK. |
| P1-REQ-07 | implemented | Job copy-in is unchanged (no diff in `home.go` or the sync code). Tests: `TestPrepareHomeWithLoginDoesNotSyncALongLivedLoginForParallelJobs` and `TestClaudeLoginSyncLeavesThreeLongLivedJobsAlone` (three attempts register no sync entry, `refreshDue` is false, a tick runs no exchange, nothing is logged). |
| P1-REQ-08 | implemented | `claude_login_check.go:104-122`: OK above 30 days, Warn when 30 days or less remain, Fail when expired or the scope is missing. Warn and Fail end with "renew it with: <hint>"; the hint comes from `stateDirSignInHint` (`configure_command.go:333-335`, wired at `doctor_command.go:96`). Approach-A detail is unchanged, with `\na long-lived login avoids refresh problems and allows parallel jobs; switch with: <hint>` added on the sync path and the direct path (`:75, :96, :100-102`). Tests: `TestClaudeLoginCheckForALongLivedLogin` (365 d, 31 d OK; 30 d and 1 s Warn; exactly now and expired Fail; packaged and `--state-dir` hints), `TestClaudeLoginCheckRecommendsTheSwitchForARefreshingLogin` (exact text). The check name is still `claude-login-sync`, as the design asks. |
| P1-REQ-09 | implemented | `cmd/meltora-runner/status_claude_login.go:13-50`, wired at `status_report.go:28`. The line shows "long-lived, expires on <date> (in N days)", plus the renew hint at 30 days or less and "expired on" after expiry. A refreshing login gets the switch line. There is no line for an API key, no `CLAUDE_CONFIG_DIR` (keychain) or an unreadable file. No value is printed. `subscriptionType` is not read anywhere in the diff (grep). Tests: `status_claude_login_test.go`. |
| P1-REQ-10 | implemented (runner) | `api/runner/v1/capability.go:129-130` adds `auth_login_kind` then `auth_expires_at`, `omitempty`, right after `subscription_configured`. They are filled only for `claude` in subscription mode from the configured `CLAUDE_CONFIG_DIR` (`internal/capability/claude_login_kind.go:9-26`, `capability.go:272`). `refreshing` has no date; `long_lived` has an RFC 3339 UTC date in whole seconds. Tests: `TestCollectReportsTheClaudeLoginKindAndExpiry` and `TestCollectOmitsTheClaudeLoginKindWithoutASubscriptionFileLogin` (API key, Codex, OpenCode, no file). The shared vector test `TestAgentCapabilityLoginVectorsMatchTheAppSigningOrder` passes, and the vector file is byte-identical to the app's copy (sha256 above). The capability is re-collected on every 5-minute publish: `capabilityRefreshLoop` (`internal/daemon/daemon.go:764-783`) → `publishCapability` builds a fresh `Detector` and `Collect`. I accept this in place of the daily timer in the design, because it is strictly more frequent. "App ships first" is a release-order step, not runner code. |
| P1-REQ-11 | runner half verified; app half not reviewed here | Byte-identical vector, as above. The app's schema, signing order and invalid fixtures are the app review's job. |
| P1-REQ-12 | out of scope | App only. |
| P1-REQ-13 | implemented | `configure --sign-in` always runs the sign-in (`configure_command.go:344-389`). The helper replaces the file by rename (tested). Running jobs read a copied home and are not changed (copy-in is unchanged). The next job copies the new file. |
| P1-REQ-14 | implemented | The Claude spec no longer has `auth login` (`provider_sign_in.go:27-33`). The only remaining `claude auth login` is approach A's refresh helper (`claude_login_refresh.go:58`), which D11 keeps for existing logins. On a ready refreshing login, `configure` offers "Switch to a long-lived login now?" (`configure_command.go:350-360, 391-406`); a non-interactive run prints the hint. A sign-in that leaves a refreshing login is an error (`providerSignInLeftLogin`, `:408-413`). Approach-A readiness, sync and refresh are unchanged: daemon `ClaudeLogin\|Refresh` tests pass and the code has no diff. D17: the separate `claude-work-intake` check (`claude_login_check.go:44-55`) appears only for a Claude subscription file login with no API key; it is Warn when intake uses Claude and Skip otherwise, and its one line says intake needs an API key. I accept it as a separate check. Tests: `TestConfigureOffersALongLivedLoginOverARefreshingLogin`, `TestConfigureReportsASignInThatLeftTheRefreshingLogin`, `TestClaudeWorkIntakeCheckSaysASubscriptionLoginNeedsAnAPIKey`. |

### Implementer decisions

- Reusing `/opt/our-runner-helper/our-runner` instead of the planned `/opt/meltora-runner-helper/meltora-runner` is accepted. It is the same read-only helper mount the login exchange already uses (`RunnerHelperBinary = loginExchangeHelperBinary`), so there is one path to keep safe. Adding `claude-setup-token` to `commandsSpawnedInsideJobs` (`legacy_command_name.go:20`, test at `legacy_command_name_test.go:40`) is needed and correct, so the legacy-name warning is not printed inside the sign-in container.
- D17 as the separate `claude-work-intake` check: accepted (see P1-REQ-14).
- The 5-minute capability publish in place of a daily timer: accepted (see P1-REQ-10).

### pty and process review

- File descriptors: master and slave are opened `O_CLOEXEC\|O_NOCTTY`. The slave is closed after `Start` and on every early return; the master is closed by `defer`.
- Goroutines: the SIGWINCH goroutine stops on `done`, and `signal.Stop` runs in `restore`. The `io.Copy(master, stdin)` goroutine can stay blocked on stdin until the process exits, which is harmless in this one-shot CLI. If a grandchild keeps the slave open, the reader goroutine can outlive the 2 s drain, but it still forwards through the mask.
- Terminal: `restore` is idempotent. It is called before every failure message and before the success line, and is also deferred. The raw mode applies to the container's tty; the Docker client restores the host terminal.
- SIGWINCH: the size is copied at start (reviewer e2e: 40×120 reached claude) and again on each SIGWINCH.

### Finding to fix

1. **P1-REQ-05 (partial).**
   - Evidence: there is no `sk-ant-oat01-` case in `internal/agentactivity/sanitize_test.go` (only `sk-ant-api03-…` at lines 31 and 111) and none in `internal/redact/*_test.go`. The contract asks for both kinds of redaction test to be extended.
   - Required fix: add table cases with a fake long-lived token, for example `sk-ant-oat01-FAKE0123456789abcdefghijklmnop_-XYZ`:
     - in `sanitize_test.go`: a bare token, a token inside JSON (`"accessToken":"sk-ant-oat01-…"`), and a token after a `CLAUDE_CODE_OAUTH_TOKEN=` assignment. Each must come out `[redacted]` with category `credential`, with no `oat01-FAKE` remaining.
     - in `internal/redact/known_secrets_test.go`: a `RememberSecret` / `KnownSecrets` case with the same value, if the runner's own log scrubbing uses it.
   - Verify: `go test -count=1 ./internal/agentactivity/ ./internal/redact/`.

### Non-blocking observations (no change required for `done`)

- Cosmetic: the filter forwards the `\x1b[32m✓ ` that comes just before the success marker. The matching `\x1b[39m` comes after the marker and is never forwarded, so the owner's terminal can stay green for the success line and for `configure`'s later output (seen in the reviewer e2e capture). Printing `\x1b[0m` before the final success or failure line would fix it.
- The `.tmp-<hex>` residue after a SIGKILL mid-write (P1-REQ-03 note above).
- `auth_expires_at` is formatted from an untrusted `expiresAt`. A hand-edited file with a year past 9999 would give a value the strict app schema rejects. Not reachable through the helper.

### Still needs live checks (owner approval)

- L1: the real 2.1.326 `claude setup-token` Ink output in the pinned image must contain the markers as contiguous bytes. Claude Code's renderer may write spaces as cursor moves or redraw only the cells that changed. In that case the marker is not found and the sign-in fails closed: nothing is written and `sk-ant-` is masked. That is safe, but sign-in would not work.
- L2: the real lifetime and the token format.
- L3: a full runner job under Docker isolation and `provider_proxy`, with a real platform MCP bridge call.
- L4: the startup delay inside a full job.
- L5: usage-limit detection.
- L6: three parallel jobs (Part 2).
- L7: a revoked token.
- Also confirm with a real run that no token appears in `journalctl -u meltora-runner`, in `docker logs`, or in the support bundle.

## Repair 1 (Part 1 runner)

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. One directed repair pass. Uncommitted.

### Changes

| Path | Change |
|---|---|
| `internal/agentactivity/sanitize_test.go` | `TestSanitizeRedactsALongLivedClaudeToken`: the fake `sk-ant-oat01-FAKE0123456789abcdefghijklmnop_-XYZ` bare, inside JSON (`"accessToken":"…"`) and after `CLAUDE_CODE_OAUTH_TOKEN=`. Each must give the exact `[redacted]` message, a count of 1, category `credential`, and no `oat01-FAKE`. |
| `internal/redact/known_secrets_test.go` | `TestKnownSecretsRedactsALongLivedClaudeToken`: `RememberSecret` of the same value, then `KnownSecrets` on the bare value, the `claudeAiOauth` JSON and the env assignment, plus `KnownSecretsError`. No `oat01-FAKE` may remain and the placeholder must appear. |
| `cmd/meltora-runner/claude_setup_token.go` | Forwarded output now goes through `setupTokenTerminal`, a mutex-guarded writer. `finish()` runs after `restore()` on every path that ends the sign-in (result, timeout, signal). It stops forwarding and writes `\x1b[0m` once, before the final fixed success or failure line. |
| `cmd/meltora-runner/claude_setup_token_test.go` | `TestClaudeSetupTokenResetsTheTerminalColourBeforeItsFinalLine` (the reset comes after the forwarded `\x1b[32m` and before the success line, with no token bytes) and `TestClaudeSetupTokenResetsTheTerminalColourBeforeAFailureLine`. |

Both redaction tests passed on the first run, so the redaction code needed no change: `sk-ant-` plus 12 or more `[A-Za-z0-9_-]` already covers `oat01`, and the key-name rule already covers `accessToken` and `CLAUDE_CODE_OAUTH_TOKEN`. The two colour tests failed before the code change and pass after it.

### Commands run

| Command | Result |
|---|---|
| `go test -count=1 ./internal/agentactivity/ ./internal/redact/ ./internal/claudelogin/...` | 204 passed |
| `go test -count=1 ./cmd/meltora-runner/ -run 'SetupToken\|SignIn'` | 24 passed |
| `go test -race -count=1 ./cmd/meltora-runner/ -run 'SetupToken\|SignIn'` | 24 passed |
| `sh scripts/check.sh format vet` | exit 0 |

## Re-review after repair 1 (Part 1 runner)

Reviewer: a fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-02. It did not write the code and did not take part in the first review or the repair. It reviewed the uncommitted tree on `9b00457` from the contract, the source and its own test runs. No product code was changed. No real token was used.

Verdict: `verified (Part 1 runner); live checks L1 to L7 pending`. Every in-scope runner ID (P1-REQ-01 to 10, the runner half of 11, 13 and 14) is `implemented`. P1-REQ-11 (app half) and P1-REQ-12 belong to the app review.

### Commands run by the reviewer

| Command | Result |
|---|---|
| `go test -count=1 ./internal/claudelogin/... ./internal/isolation/... ./internal/doctor/... ./internal/capability/... ./internal/agentactivity/ ./internal/redact/ ./internal/pty/ ./internal/supportbundle/ ./api/runner/v1/` | 965 passed, 0 failed, 18 skipped. The skips are env-gated Docker integration tests in `internal/isolation` that this slice does not change. |
| `go test -count=1 ./cmd/meltora-runner/ -run 'SignIn\|SetupToken\|Configure\|Status\|ProviderLogin\|LegacyName\|Doctor'` | 137 passed, 0 failed |
| `go test -race -count=1 ./internal/claudelogin/ ./internal/pty/` | 107 passed |
| `go test -race -count=1 ./cmd/meltora-runner/ -run 'SetupToken\|SignIn'` | 24 passed |
| `go test -race -count=5 ./cmd/meltora-runner/ -run 'SetupToken'` | 70 passed (stress run for deadlocks and races on the timeout, signal and success paths) |
| `go test -count=1 ./internal/daemon/ -run 'ClaudeLogin\|LongLived\|Refresh'` | 32 passed, 1 skipped (`TestClaudeLoginRefreshChildProcess`, a helper-process entry point that skips when called directly) |
| `sh scripts/check.sh format vet` | exit 0 |

### P1-REQ-05: now implemented

- `internal/agentactivity/sanitize_test.go`, `TestSanitizeRedactsALongLivedClaudeToken`, has 3 cases with the fake `sk-ant-oat01-FAKE0123456789abcdefghijklmnop_-XYZ`: a bare token, JSON `"accessToken":"…"` and `CLAUDE_CODE_OAUTH_TOKEN=…`. Each case asserts:
  - the exact output message (for example `token [redacted] end`);
  - `RedactionCount == 1`;
  - `Categories == ["credential"]`;
  - no `oat01-FAKE` left.

  Because the message must match exactly, the test cannot pass vacuously: an unredacted or partly redacted token changes the message. The rules that match are the `sk-ant-` prefix rule (`sanitize.go:31`, `[A-Za-z0-9_-]{12,}`, which covers `oat01`) and the key-name rule (`:42`).
- `internal/redact/known_secrets_test.go`, `TestKnownSecretsRedactsALongLivedClaudeToken`, resets the global set and cleans up afterwards. It remembers the token and checks `KnownSecrets` on three texts: the bare value, the `claudeAiOauth` JSON and the env assignment. Each output must contain `Placeholder` and must not contain `oat01-FAKE`. It also checks that `KnownSecretsError` leaves no `oat01-FAKE`. The tests in this package do not call `t.Parallel`, so the global reset cannot race with another test.
- The behaviour evidence from the first review still holds: no argv or env value, `--log-driver none`, the filter, fixed error strings, the support bundle exclusion and `assertNoTokenLogged`.

### Repair to the colour reset (`setupTokenTerminal`, `finish()`)

- **No token byte can reach the terminal.** `setupTokenTerminal` is only the writer that sits after `claudelogin.NewSetupTokenCapture` (`claude_setup_token.go:84-86, 155`). Before the repair, that writer was `deps.stdout`. Masking still happens in the capture, which did not change, and the new writer adds no output path. `finish()` writes only the fixed `\x1b[0m`. Both colour tests and every other setup-token test call `assertNothingLeaked`, which checks stdout and stderr for `sk-ant-` and `FAKE0123`.
- **Nothing is forwarded after `finish()`.** `Write` and `finish` share one mutex. After `finished` is set, `Write` drops the bytes and still returns `len(p)` (`:135-142`). That includes a late `Flush` from the reader goroutine after the child is killed on the timeout or signal path. The final success line is written directly to `deps.stdout` only after `finish()`, so it can no longer run at the same time as a forwarded write. This also removes a data race that was possible before the repair.
- **No deadlock.** The mutex is held only for one `out.Write`, and `finish()` is idempotent. `outcome` has a buffer of 1 and the reader sends once, so the reader never blocks after a timeout or a signal. Both paths still run in order: `stopSetupTokenProcess` (SIGTERM, then SIGKILL after 5 s), `restore()`, `finish()`, then the fixed failure line. The "deadline passes" and "signal cancels it" cases finish well within the 15 s test bound under `-race -count=5`.
- **The terminal is restored on every path.** `restore()` is called before `finish()` on the result, timeout and signal paths. It is also deferred for early returns. It is idempotent.
- The colour tests are meaningful. `TestClaudeSetupTokenResetsTheTerminalColourBeforeItsFinalLine` requires this order: the last forwarded `\x1b[32m`, then `\x1b[0m`, then the success line. The failure variant requires a reset after a forwarded `\x1b[33m`. The repair record says both failed before the change.

### Requirement status (re-review)

| ID | Status | Evidence |
|---|---|---|
| P1-REQ-01 | implemented | Unchanged since the first review. `TestProviderSignInArgumentsRunTheSetupTokenHelperForClaude` passes. |
| P1-REQ-02 | implemented (fake stream; real Ink output is L1) | Capture filter unchanged; `TestSetupTokenCapture*` pass under `-race`. |
| P1-REQ-03 | implemented | `TestClaudeSetupTokenWritesTheLongLivedLogin`, `TestClaudeSetupTokenKeepsAnExistingLoginOnFailure` pass. |
| P1-REQ-04 | implemented | `TestClaudeSetupTokenFailuresWriteNothing` (7 cases) passes 5 times under `-race`. Every failure path still writes nothing and prints a fixed line. |
| P1-REQ-05 | implemented | See above. |
| P1-REQ-06 | implemented | `TestLongLivedReady`, `TestProviderLoginReadyForClaude` and the doctor tests pass. |
| P1-REQ-07 | implemented | `TestClaudeLoginSyncLeavesThreeLongLivedJobsAlone` and the isolation copy-in test pass. |
| P1-REQ-08 | implemented | The doctor long-lived and switch-text tests pass. |
| P1-REQ-09 | implemented | `status_claude_login_test.go` passes. |
| P1-REQ-10 | implemented (runner) | The capability collect tests and `TestAgentCapabilityLoginVectorsMatchTheAppSigningOrder` pass. |
| P1-REQ-11 | runner half implemented; app half for the app review | The shared vector test passes. |
| P1-REQ-12 | out of scope | App only. |
| P1-REQ-13 | implemented | Unchanged. |
| P1-REQ-14 | implemented | The configure switch and work-intake tests pass. The daemon `ClaudeLogin\|Refresh` tests pass. |

### Still open (not blocking the runner verdict)

- Live checks L1 to L7, which need owner approval, listed under "Still needs live checks" above.
- The app half: P1-REQ-11's app schema and signing order, and P1-REQ-12.
- The non-blocking observations from the first review still apply: `.tmp-<hex>` residue after a SIGKILL mid-write, and `auth_expires_at` with a year past 9999 from a hand-edited file. The colour observation is fixed.

## Part 2 implementation record (runner side)

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. Scope: ordered steps 8 to 10 (P2-REQ-01 to P2-REQ-14, runner side). Step 11 (app, P2-REQ-15 to 18) belongs to another implementer. Uncommitted in this worktree, on top of the uncommitted Part 1 work.

### Execution notes and decisions

- Admission lives in a new package `internal/hostcapacity` (pure `Compute(host, policy, usage)` plus readers for `/proc/meminfo`, the runner cgroup `memory.max`/`memory.current`, `cpu.max`, affinity CPUs, and per-container cgroup `memory.current`/`memory.peak`/`cpu.stat`). `Capacity.Admits(active)` is `active <= 0 || active < Slots`, so the first job on an idle runner is always admitted (D13).
- `host_reserve = max(1 GiB, MemTotal/10)` unless `host_memory_reserve_mb` is set, plus the preview budget when preview hosting is on. `new_now = floor((available − reserve − Σ max(0, R_mem − current)) / R_mem)`, floored at 0; `slots = clamp(active + new_now, 1, min(cpu_total, owner_cap, login_cap, 1024))`. `limited_by` names the bound that decided the result; `minimum` when only the floor of 1 applies.
- Occupancy: each active job counts by its container cgroup `memory.current`. A running agent config scan and a running work-intake proposal each count as one occupant with 0 usage (they take a slot under the same admission check, item 10). Recovered leases do not occupy a slot: they have no process on this host. Decision: a scan or a new job may start while a recovered lease is still unresolved; the heartbeat still reports `reconciliation_required` when recovered leases exist and no job runs.
- Heartbeat: `active_jobs = len(activeJobs)`; `job_slots = max(1, slots − (occupied − activeJobs))`, so a running scan or proposal lowers the job slots the app sees; `job_capacity` is the wire value of the same computation (exact field list under "Wire and app").
- Login cap (D14): a seam `jobLoginCapProbe`; otherwise no cap when no subscription is configured, cap for any non-Claude subscription (Codex, OpenCode), and for Claude a cap on a read error, a keychain login, or a file login with a refresh token (approach A). It is evaluated at every heartbeat from the current configuration and the Claude login file, so `configure --sign-in` changes it with no restart.
- Local config keys `max_jobs` (1 to 1024), `job_memory_reservation_mb` (min 1024, default 2048, D15), `job_cpu_reservation` (min 0.5, default 1), `host_memory_reserve_mb`, validated at load with clear messages; remote configuration refuses them and the merge keeps the local values. `configure` keeps them.
- Lease manager holds a map keyed by attempt (`Acquire`, `Get`, `All`, `Validate(attempt, fencing)`, `Renew`, `Release`). The journal has `active_leases` keyed by attempt with recorded directories; the singleton table is migrated once and dropped.
- `d.activeJob` became `d.activeJobs` keyed by attempt. Cancel, job control and decisions select by attempt id; `cancel_job` without an attempt id is refused. Emergency stop and the update drain act on every job; the drain waits until the map is empty.
- Containers: per-attempt cleanup with `isolation.RemoveAttemptContainers` (runner and attempt labels, including check tasks and helpers). The runner-wide `RemoveRunnerContainers` runs at every startup, unconditionally (`daemon.go`, before the client connects), including when leases were recovered; no job process exists at that point, so it cannot remove a running job's containers. Job and check containers get `--memory-reservation` = `R_mem` and `--memory-swap` = `--memory`; `--memory`, `--cpus` and `--pids-limit` are unchanged.
- Startup recovers every durable lease, sends one `lease_reconciliation_required` per recovered lease, and keeps their recorded directories in the orphan sweep. When a recovered lease has no recorded directories the job-state sweep is skipped rather than risk deleting its files. The preview job-network sweep keeps every durable lease.
- `job_resource_peak` is logged at job end with attempt id, provider, kind, `memory_peak_bytes`, `cpu_usage_usec` and `memory_source` (`memory.peak` or `sampled`, sampled every 10 s). No paths are logged.
- Mirror lock (item 7, P2-REQ-10): `<mirror>.lock` with `flock(LOCK_EX|LOCK_NB)` polled every 50 ms and bounded by the context, held during `clone --mirror`, `worktree prune` + `fetch --prune` (Register), the planning-commit fetch, the bundle import fetch, and the local clone out of the mirror into a workspace. A no-op on Windows (`mirror_lock_windows.go`). A leftover lock file from a crash does not block because the kernel drops the flock with the process.
- Test seam: `readSystemJobHost` is pinned by the daemon `TestMain` to a one-slot host (4 GiB total, 2 GiB available, 1 CPU), so existing daemon tests keep single-job semantics; the parallel tests set their own host.
- The shared vector `api/runner/v1/testdata/heartbeat-job-capacity-vectors.json` was not changed in this part (sha256 `f3a70cb0a6db75391f3eef66c81198723d5224a00c2c23181c022f8dd2dfacd6`).

### Changed paths

- New: `api/runner/v1/job_capacity.go`, `api/runner/v1/job_capacity_vectors_test.go`, `api/runner/v1/testdata/heartbeat-job-capacity-vectors.json`, `internal/hostcapacity/` (admission, host and process readers, tests), `internal/config/job_admission.go` and test, `internal/remoteconfig/job_admission_test.go`, `cmd/meltora-runner/configure_job_admission_test.go`, `internal/journal/active_leases.go` and test, `internal/daemon/job_admission.go`, `job_cancel.go`, `job_registry.go`, `job_resources.go`, `job_registry_testing_test.go`, `parallel_jobs_test.go`, `internal/repo/mirror_lock_unix.go`, `mirror_lock_windows.go`, `mirror_lock_test.go`.
- Modified: `api/runner/v1/protocol.go`, `cmd/meltora-runner/configure_command.go`, `internal/config/config.go`, `internal/remoteconfig/local.go`, `merge.go`, `internal/lease/lease.go` and test, `internal/journal/journal.go` and test, `internal/isolation/container.go`, `isolation.go` and tests, `internal/repo/repo.go`, and in `internal/daemon/`: `daemon.go`, `startup_recovery.go`, `job.go`, `job_completion.go`, `job_control.go`, `build.go`, `command_recovery.go`, `agent_config_scan_command.go`, `work_intake_proposal_command.go`, `update.go`, `decision_command.go`, `rotate.go`, `preview_job_deploy.go`, `preview_deploy_tool.go`, plus 23 daemon test files moved to the attempt-keyed API.

### Test evidence (2026-12-02, linux/amd64)

- `go test -race -count=1 ./internal/lease ./internal/journal ./internal/hostcapacity ./internal/repo ./internal/config ./internal/isolation ./internal/remoteconfig ./api/runner/v1 ./cmd/...`: 1504 passed, 0 failed (lease 11, journal 74, hostcapacity 20, repo 116, config 251, isolation 268, remoteconfig 101, api/runner/v1 258, cmd/meltora-runner 321, cmd/agentpack 43, cmd/meltora-runner-updater 19, cmd/update-manifest 22).
- `go test -race -count=1 -json -timeout 25m ./internal/daemon -run 'Job|Lease|Heartbeat|Capacity|Drain|Cancel|Orphan|Recover|Parallel|Attempt|TwoJobs|FirstJob|Peak|Build|Push|Preview|Shutdown'` after repair 1: exit 0; 796 passed, 0 failed, 1 skipped. See "Repair 1 (Part 2 runner)".
- `internal/repo` mirror lock tests were red before the lock (`clone --mirror` collision, and Register succeeding while another holder had the lock) and green after.
- `sh scripts/check.sh format vet`: pass (includes `GOOS=darwin GOARCH=arm64 go vet`).
- No full `go test ./...` was run (host rule).

### Candidate status (Part 2, runner side; the reviewer decides)

| ID | Candidate | Evidence |
|---|---|---|
| P2-REQ-01 | implemented | `TestComputeFollowsMemoryOnAnIdleEightGiBHost`, `TestComputeFollowsCPUsOnALargeHost`, `TestComputeAdvertisesOneWhenNothingFits`, `TestReadHost*`, daemon `TestHeartbeatJobSlotsFollowFreeMemoryAndCPUs` (3 memory, 16 cpu, 1 minimum, exact wire). |
| P2-REQ-02 | implemented | `TestComputeCountsRunningJobsByTheirUnusedReservation`, daemon `TestHeartbeatCountsRunningJobsByTheirUnusedReservation` (2 slots, third job refused). |
| P2-REQ-03 | implemented | `TestComputeAppliesTheOwnerCap`, `TestLoadRefusesInvalidMaxJobsWithAClearMessage`, `TestParseDeliveryRefusesJobAdmissionKeys`, `TestMergeRejectsInvalidLocalJobAdmission`, daemon `TestHeartbeatOwnerCapAndLoginCap`. |
| P2-REQ-04 | implemented | `TestComputeAppliesTheLoginCapOnAnyHost`, daemon `TestLoginCapFollowsTheClaudeLoginAtTheNextHeartbeat` (refreshing file login 1/login, long-lived 16, API key 16, Codex 1/login, changed between heartbeats with no restart). |
| P2-REQ-05 | implemented | `TestStartJobThatNoLongerFitsIsRefusedWithoutResidue`, `TestFirstJobOnAnIdleRunnerIsAlwaysAdmitted`, `TestAdmitsAlwaysTheFirstJob`. |
| P2-REQ-06 | implemented, partly by unit evidence | `TestTwoJobsRunAtOnceAndEndingOneLeavesTheOther` (leases, journal rows, recorded directories, work dirs), `TestJobEndRemovesOnlyItsOwnContainers`, `TestAttemptContainerCleanupRemovesOnlyThatAttempt`. Not covered end to end: a full fake-provider run with separate homes and sockets. |
| P2-REQ-07 | implemented | `TestAcquireAcceptsAnotherAttemptAlongsideTheFirst`, `TestAcquireForTheSameAttemptNeedsAHigherFencingToken`, `TestGetAndAllReturnCopies`, `TestManagerIsSafeForConcurrentAttempts` (-race). |
| P2-REQ-08 | implemented | `TestSingletonLeaseMigratesOnceAndKeepsTheLease`, `TestEmptySingletonLeaseTableMigrates`, `TestLegacyActiveLeaseWithoutAuthorityMigratesAndFailsClosed`, daemon `TestStartupRecoversEveryLeaseAndKeepsTheirDirectories` (two reconciliation events). |
| P2-REQ-09 | implemented | `TestStartupRecoversEveryLeaseAndKeepsTheirDirectories`, `TestStartupSkipsTheJobSweepWhenARecoveredLeaseHasNoRecordedDirectories`, `TestCancelRecoveredLeaseLeavesTheRunningAttemptAlone`. |
| P2-REQ-10 | implemented | `TestConcurrentWorkspacesOnOneRepositorySerialiseMirrorWrites` (4 concurrent Register + CreateWorkspace, peak 1 mirror writer, all workspaces correct), `TestLeftoverMirrorLockFileDoesNotBlock`, `TestMirrorLockHeldElsewhereHonoursCancellation`. |
| P2-REQ-11 | implemented | `TestCommandsReachOnlyTheNamedAttempt`, `TestJobControlReachesOnlyTheNamedAttempt`, `TestUpdateDrainWaitsForEveryJob`. |
| P2-REQ-12 | implemented | `TestDockerWrapAddsJobMemoryReservationAndNoSwap`, daemon `TestCheckContainersGetTheJobMemoryReservation` (default 2048, configured 3072). |
| P2-REQ-13 | implemented | `TestReadProcessResourcesReadsTheContainerCgroup`, `TestReadProcessResourcesFallsBackWithoutMemoryPeak`, `TestPeakTrackerKeepsTheHighestSample`, daemon `TestJobResourcePeakIsLoggedAtJobEnd` (both sources, no path in the log). |
| P2-REQ-14 | runner half implemented; app half for the app implementer | `TestHeartbeatJobCapacityVectorsMatchTheGoEncoder`, `TestHeartbeatJobCapacityInvalidVectorsAreRejected`, `TestJobCapacityEncodesEveryKeyInTheAgreedOrder`. The app schema rejection of an unknown key is app work. |
| P2-REQ-15 to 18 | out of scope | App only. |

### Open risks

- Item 8: superseded by repair 1 (R2-F3). `Run` now waits, bounded, for every job goroutine before the journal closes.
- Container usage relies on Docker `.State.Pid` to find the cgroup; under rootless Docker or a different cgroup layout the reader falls back to 0 usage, which counts the full `R_mem` (conservative). The last sample after a container stops is lost, so the sampled peak can miss a final spike.
- A downgrade to v0.5.2 after a migration loses durable leases (the singleton table is dropped). Rolling back below 0.5.3 drops saved leases, so drain recovered leases before upgrading (`docs/operations.md`, "Updates and the updater").
- A macOS keychain Claude login is always treated as refreshing and capped at 1.
- The preview budget is added to the reserve, so preview hosting lowers the job slots.
- tmux or herdr sessions left by a recovered attempt are not part of the recorded directories.
- A heartbeat with recovered leases and active jobs reports `busy`, not `reconciliation_required`.
- A running scan or proposal lowers `job_slots`; scans still exclude each other and work intake as before.
- `cancel_job` now requires `attempt_id`; job control for an unknown attempt answers `lease_rejected`. The app already sends the attempt (inferred; the app review should confirm).
- Recovered leases do not take an admission slot (decision above).

## Review (Part 2 runner)

This is a fresh, independent review of the uncommitted Part 2 runner work on `feat/setup-token-parallel` (baseline `c09e505`), done on 2026-12-02. It was judged from the contract, Decisions D6 to D9 and D12 to D15, the source and the tests. The implementer's summary was not relied on.

Verdict: `changes_requested (Part 2 runner)`.

### Commands run by the reviewer

All exited with 0.

- `go test -race -count=1 -json ./internal/lease ./internal/journal ./internal/hostcapacity ./internal/repo ./internal/config ./internal/isolation ./internal/remoteconfig ./api/runner/v1`: 1099 passed, 0 failed.
- `go test -count=1 -json ./cmd/meltora-runner/`: 321 passed.
- `go test -race -count=1 -json -timeout 25m ./internal/daemon -run 'Job|Lease|Heartbeat|Capacity|Drain|Cancel|Orphan|Recover|Parallel|Attempt|TwoJobs|FirstJob|Peak'`: 428 passed, 0 failed. Every parallel-job test named in the record ran.
- `sh scripts/check.sh format vet`: pass.
- The sha256 of the `job_capacity` vector file matches the contract (`f3a70cb0…dfacd6`). It holds 10 valid and 19 invalid vectors.
- The mirror race was reproduced with plain git, using a script outside the repository. See R2-F1.

### Requirement status

| ID | Status | Evidence |
|---|---|---|
| P2-REQ-01 | implemented | `internal/hostcapacity/admission.go` (Compute): the reserve is `max(1GiB, MemTotal/10)`, or the override, plus the preview budget. It takes the floor of `new_now` and clamps to `min(cpu, owner, login, 1024)`, with a minimum of 1 and a reason. `host.go` reads `/proc/meminfo` and the cgroup v2 `memory.max` and `cpu.max`. The tests listed in the record pass. The heartbeat wire is asserted in `TestHeartbeatJobSlotsFollowFreeMemoryAndCPUs`. |
| P2-REQ-02 | implemented | `internal/daemon/job_admission.go` sums `max(0, R_mem − usage)` for each active job, using `process_resources.go`. A failed container read counts the full reservation, which is conservative. Test: `TestHeartbeatCountsRunningJobsByTheirUnusedReservation`. |
| P2-REQ-03 | implemented | `internal/config/job_admission.go` enforces the bounds: `max_jobs` must be an `!!int` from 1 to 1024, and the reservation, CPU and host reserve are bounded too. Remote config cannot set these values. A tie with the owner cap resolves to `owner` (`<=`). |
| P2-REQ-04 | implemented | `jobLoginCapped` in `job_admission.go`: no subscription means no cap, and a non-Claude subscription means a cap. A Claude read error, a keychain login or a refreshing file login also means a cap. The login is read on each heartbeat. Test: `TestLoginCapFollowsTheClaudeLoginAtTheNextHeartbeat`. |
| P2-REQ-05 | implemented | `internal/daemon/job.go` checks at start, under `jobMu`. A duplicate attempt or `!admitsJobLocked()` returns `runner_busy` before any lease, journal or directory work. `Admits(active<=0)` always admits the first job. Tests: `TestStartJobThatNoLongerFitsIsRefusedWithoutResidue` and `TestFirstJobOnAnIdleRunnerIsAlwaysAdmitted`. |
| P2-REQ-06 | partial | Per-attempt state is keyed correctly in `job_registry.go`, `job_cancel.go` and `job_completion.go`. `RemoveAttemptContainers` in `isolation/container.go` matches the `attempt-id` label or the `<attempt>-task-` prefix. Two findings block this requirement. R2-F1: one job's mirror fetch can delete or rewind another job's imported branch before that job pushes, and the push can then report false success. R2-F5: no test takes two jobs past provisioning. |
| P2-REQ-07 | implemented | `internal/lease/lease.go` keeps a map keyed by attempt. Reacquiring the same attempt needs a higher fencing token while the lease is unexpired. Getters return copies. `TestManagerIsSafeForConcurrentAttempts` passes under `-race`. |
| P2-REQ-08 | implemented | `internal/journal/active_leases.go` runs `CREATE TABLE IF NOT EXISTS active_leases`. It copies the legacy `active_lease` with `INSERT OR IGNORE … SELECT` and drops it in one transaction, so the migration is crash-safe and idempotent. A lease without authority fails closed. Evidence: three migration tests plus `TestStartupRecoversEveryLeaseAndKeepsTheirDirectories`. A downgrade needs a doc line (see "Journal downgrade" below). |
| P2-REQ-09 | implemented | `startup_recovery.go` recovers every unexpired lease and keeps its recorded directories. It skips the sweep when a recovered lease has none. While other work runs, `cancelRecoveredLease` removes only that attempt's containers and recorded paths. The three tests named in the record pass. |
| P2-REQ-10 | partial | `internal/repo/mirror_lock_unix.go` adds a per-mirror flock. It covers the clone, the fetch of the observed commit, `ImportBundle` and `RegisterWithCredential`. It does not cover the push, the pinned-cache clone, the trusted clone or the preview import (R2-F1, R2-F2). `TestConcurrentWorkspacesOnOneRepositorySerialiseMirrorWrites` only exercises Register plus CreateWorkspace. |
| P2-REQ-11 | implemented | In `daemon.go`, `cancel_job` validates `attempt_id`, and `renew_lease` and job control work per attempt. Emergency stop calls `cancelAllJobs`, and the drain waits for every job. The app senders were checked read only. `evaluate-job-command-target.ts` refuses a cancel without `attempt_id` (`job_identity_required`), on main since `b534b3b19`. The emergency-stop, money-budget, workflow-run and `control_job` builders all set `attempt_id`. The wire is compatible. |
| P2-REQ-12 | implemented | When a reservation is set, `internal/isolation/isolation.go:136-143` adds `--memory-reservation min(R, memory)m` and sets `--memory-swap` equal to `--memory`. Test: `TestCheckContainersGetTheJobMemoryReservation`. |
| P2-REQ-13 | implemented | `process_resources.go` and `job_resources.go` sample every 10 s. They log `job_resource_peak` with the attempt, provider, kind, bytes, source and CPU, and no path. Test: `TestJobResourcePeakIsLoggedAtJobEnd`. Minor gap: the last sample before `--rm` is lost. |
| P2-REQ-14 | implemented (runner half) | `api/runner/v1/job_capacity.go` accepts exactly seven keys and validates their ranges. The vectors match the contract hash. The app schema half is app work. |
| P2-REQ-15 to 18 | out of scope | App only. |

### Findings

R2-F1 (blocking; P2-REQ-06, P2-REQ-10): the mirror lock is released between `ImportBundle` and the push.

Evidence:
- `internal/daemon/build.go:235-237` calls `ImportBundle`, which is locked.
- It then calls `PushMirrorBranch` or `PushMirrorBranchWithCredential` (`internal/repo/repo.go:271` and `:348`), which take no lock.
- Meanwhile, a concurrent job's `RegisterWithCredential` can run `fetch --prune origin` on the same mirror. The mirror refspec is `+refs/*:refs/*`.

A reproduction with plain git, run in the same order, showed both failure modes:
- A new imported branch disappeared, and its push failed with `src refspec … does not match any`.
- An imported update to an existing branch was rewound to origin's sha. The push printed `Everything up-to-date` and exited 0, and origin kept the old sha.

Nothing checks the remote sha after a push. The job would therefore report a successful push of work that never reached the remote.

Required fix, one of:
- hold the mirror lock across import, verification and push, for example in one repo method that imports and pushes under one lock;
- push the imported commit by explicit sha (`<sha>:refs/heads/<branch>`) and verify the remote ref afterwards.

Verification: an `internal/repo` test that runs `fetch --prune` (or Register) on the mirror between the import and the push. It must assert that the remote branch ends at the imported sha, or that the two operations are serialised. The test must fail before the fix.

R2-F2 (P2-REQ-10): other mirror readers and writers run without the lock.

Evidence:
- The `createDetachedWorkspaceFromCache` clone (`internal/repo/pinned_workspace.go:46-60`) is unlocked, while the equivalent `cloneMirror` is locked. Preview hosting uses it at `preview_hosting_wiring.go:92`.
- `CloneTrustedRepository` (`trusted_repository.go:28`, called from `trusted_result_repository.go:86`) is unlocked.
- `ImportPreviewCommit` (`preview_commit.go:73`) writes mirror config and fetches into the mirror while holding only the process-local `previewImportMu`.

Required fix: take the mirror lock in these paths, at least in the writers and in any clone that must see a consistent set of refs. Otherwise, record in the contract why each unlocked read is safe against a concurrent `fetch --prune` and a concurrent `config --add`.

Verification: one concurrent test for each locked path, or a contract note naming each path with its justification.

R2-F3 (contract item 8): `Run` has no job wait group.

Evidence: in `internal/daemon/daemon.go`, the deferred cleanup of `Run` (around line 519) closes the journal while job goroutines may still be running. Item 8 says `Run` waits for jobs on shutdown with one wait group. The baseline had the same gap with one job. With several jobs, more lease, journal and directory writes race the close.

Required fix, one of:
- a bounded wait for active job goroutines before the journal closes;
- a planner amendment to item 8 that drops the requirement and gives the reason.

Verification: a daemon test that cancels `Run` with two active jobs and asserts that no journal write happens after the close. If item 8 is amended instead, the amended contract text is the evidence.

R2-F4: the record is inaccurate in three places.

- The "Test evidence" list still contains the line `- DAEMON_RESULT_PLACEHOLDER`. Replace it with the actual daemon run.
- The record says the runner-wide container cleanup runs only at startup, and only with no recovered lease. In fact, `daemon.go:336` calls `isolation.RemoveRunnerContainers` at every startup, unconditionally. The behaviour is acceptable, because no job process exists yet, but the record must describe what the code does.
- `RemoveRunnerContainersExcept` (`internal/isolation/container.go:84`) has no caller outside tests. Remove it or use it.

R2-F5 (P2-REQ-06 evidence): no test takes two jobs past provisioning.

Evidence: `TestTwoJobsRunAtOnceAndEndingOneLeavesTheOther` stops before process start, and it ends job A only by cancel. Distinct homes and sockets are not exercised, and neither are the fail and timeout end paths. The record itself says so.

Required fix: a daemon test with fake providers in which two jobs reach process start with distinct job homes and sockets. Ending job A by failure, and also by timeout or cancel, must leave B's home, socket, containers, journal row and lease intact.

Verification: the new test passes under `-race`.

### Journal downgrade

The upgrade from v0.5.2 is crash-safe and idempotent. A downgrade below 0.5.3 after the migration loses every saved lease. This can happen unattended: the updater's automatic health-deadline rollback can trigger it, and the update drain ignores recovered leases.

The impact is bounded. The app falls back to lease expiry, and startup removes runner containers, so no job runs twice. This is acceptable, but add a line to the release notes and the operator docs: a rollback below 0.5.3 drops saved leases, so drain recovered leases before upgrading. Optionally, keep the legacy table for one release.

### Release order (D9)

The runner always sends `job_capacity`, and the app's heartbeat schema currently refuses unknown keys. The app half of P2-REQ-14 must be deployed before any runner with this change connects. This is a note about ordering, not a defect.

### Implementer open decisions

- Recovered leases take no admission slot: accepted, because the app counts its own leases.
- A failed container usage read counts the full reservation: accepted, because it is conservative.
- The preview budget is added to the reserve: accepted as specified. It double-counts memory that running previews already use (follow-up).
- `busy` instead of `reconciliation_required` when recovered leases and active jobs coexist: accepted. The state is for display only, and the per-lease reconciliation events are still sent.
- tmux and herdr sessions of a recovered attempt are not recorded: a minor follow-up.
- No job wait group: not accepted as is (R2-F3).

### Follow-ups (not blocking)

- With no active jobs, `cancelRecoveredLease` runs the full orphan sweep. That sweep can remove a running work-intake proposal's `job-homes/home-*`. This was already present at baseline.
- macOS development hosts have no `/proc/meminfo`. Slots fall back to 1 with the reason `minimum`, which misdescribes the cause.
- The final peak sample is lost when a container exits with `--rm`.

## Repair 1 (Part 2 runner)

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. One directed repair pass for R2-F1 to R2-F5 and the downgrade doc line. Uncommitted in this worktree. Each fix was written test-first; the failing run is noted per finding.

### Changes

R2-F1 (mirror push race):
- `internal/repo/repo.go`: the public `ImportBundle`, `PushMirrorBranch` and `PushMirrorBranchWithCredential` are replaced by one `ImportAndPushBundle(ctx, url, bundle, branch, expectedSHA, beforePush)`. It takes the mirror lock once and holds it across the bundle fetch, the sha verification, the `beforePush` callback and the push.
- The push is by explicit commit: `git push origin <sha>:refs/heads/<branch>` (`commitPushRefspec`, `pushCommit`, `pushCommitWithCredential`; `credentialPushCommand` now takes a refspec). A moved or deleted mirror ref can no longer change what is pushed.
- `internal/daemon/build.go` (`pushBranch`): calls `ImportAndPushBundle`; the lease validation immediately before the push and the push credential lookup run in `beforePush`, inside the lock.
- Tests in `internal/repo/mirror_push_test.go`: `TestConcurrentRegisterCannotUndoAnImportedBranchBeforeItsPush` (a `Register`, i.e. `fetch --prune`, started between import and push; new branch and existing branch) and `TestPushSendsTheImportedCommitEvenWhenTheMirrorRefMoved` both assert that origin ends at the imported sha. Red before the fix: the new branch failed with `src refspec … does not match any`, the existing branch was rewound by the prune, and the moved-ref cases left origin at the old sha. `TestImportAndPushBundleStopsWhenThePushIsRefusedBeforeItStarts` covers a refused `beforePush`. `repo_test.go` and `credential_push_test.go` were moved to the new API (a symbolic sha is refused).

R2-F2 (unlocked mirror paths):
- `pinned_workspace.go`: `createDetachedWorkspaceFromCache` clones through `cloneCachedCommit`, which holds the lock for the commit check and the `clone --no-hardlinks --no-checkout`.
- `trusted_repository.go`: `CloneTrustedRepository` clones through `cloneMirrorBare`, which holds the lock for `clone --bare --local`.
- `preview_commit.go`: `ImportPreviewCommit` holds the lock (after `previewImportMu`) for `protectPreviewRefs` (the `config --add`) and the fetch.
- Tests in `internal/repo/mirror_lock_paths_test.go`: `TestCachedPinnedWorkspaceWaitsForTheMirrorLock`, `TestTrustedRepositoryCloneWaitsForTheMirrorLock`, `TestPreviewCommitImportWaitsForTheMirrorLock`. Each holds the flock from outside, expects the operation to wait until its context ends without creating the destination or touching the mirror config, then succeeds after release. All three were red before the fix.

R2-F3 (no job wait group):
- `internal/daemon/daemon.go`: the deferred cleanup of `Run` moved into `shutdownAfterRun`. It now calls `waitForJobGoroutines` after the command wait groups and before `stopJobProxy` and `journal.Close`. Job goroutines are started through `goJob` (`job.go`, `startJob`), which counts them in `jobGoroutines`. The wait is bounded by `jobShutdownWait` (default `defaultJobShutdownWait` = 30 s, like `jobProxyStopTimeout`); after the bound it logs a warning and closes the journal.
- A late journal write after the bound returns `sql: database is closed` and does not panic; completion then keeps the lease for reconciliation (`markLeaseRecovered`), which is the existing failure path.
- Tests in `internal/daemon/shutdown_jobs_test.go`: `TestShutdownWaitsForAFinishingJobBeforeTheJournalCloses` (a job still finishing when shutdown starts; the reopened journal has no lease left). Red before the fix: 1 saved lease, because the job's `ClearLease` hit the closed journal. `TestShutdownStopsWaitingForJobsAfterTheBound` (bound 200 ms; shutdown returns in under 2 s, then the released job retires without a panic and its lease row stays for reconciliation). `TestJournalWritesAfterCloseFailWithoutPanicking`.

R2-F4 (record accuracy):
- The `DAEMON_RESULT_PLACEHOLDER` line in "Test evidence" is replaced with the daemon run below.
- "Execution notes" now say what the code does: `RemoveRunnerContainers` runs at every startup, unconditionally, before any job process exists.
- `RemoveRunnerContainersExcept` and `keepAttempts` are deleted from `internal/isolation/container.go`; `container_test.go` no longer uses them. Startup keeps the runner-wide cleanup, and job end keeps `RemoveAttemptContainers`.

R2-F5 (two jobs past provisioning):
- `internal/daemon/two_jobs_isolation_test.go`: `TestTwoJobsAtProcessStartKeepTheSurvivorWhenTheOtherEnds`. Two docker-isolated plan jobs (`a1`, `b1`) on one daemon and one repository run the real `jobRunner.run` with a fake supervisor until both block in process start. The test asserts distinct `job-homes/home-*` and `sockets/job-*` directories from the journal. Job A then ends in three separate cases: failure (`exit status 3`, failed/agent_exit), timeout (its lease expires and the lease monitor kills it, quarantined/lease_lost) and cancel (`cancelJob`, cancelled). Each time B's home, socket and work dir still exist; only `a1` and `a1-task-*` containers were removed (fake `docker ps`/`rm`); B is still the active runner for `b1`; its lease validates; its journal lease row and recorded directories are unchanged; and no second `job_finished` was sent. B then exits 0 and finishes `succeeded`, removes only its own container, and clears its lease and directories.
- This test passed on the first run: the per-attempt state from the Part 2 implementation already held. It is new coverage, not a fix.

Downgrade doc line:
- `docs/operations.md`, "Updates and the updater": going back below `v0.5.3`, by hand or through the updater's automatic rollback, drops the saved job leases, so drain recovered leases before upgrading and before a manual rollback. The same line is in "Open risks" above.

### Changed paths (repair 1)

- New: `internal/repo/mirror_push_test.go`, `internal/repo/mirror_lock_paths_test.go`, `internal/daemon/shutdown_jobs_test.go`, `internal/daemon/two_jobs_isolation_test.go`.
- Modified: `internal/repo/repo.go`, `pinned_workspace.go`, `trusted_repository.go`, `preview_commit.go`, `repo_test.go`, `credential_push_test.go`; `internal/daemon/build.go`, `daemon.go`, `job.go`; `internal/isolation/container.go`, `container_test.go`; `docs/operations.md`; this record.

### Commands run (2026-12-02, linux/amd64)

- `go test -race -count=1 -json -timeout 25m ./internal/daemon -run 'Job|Lease|Heartbeat|Capacity|Drain|Cancel|Orphan|Recover|Parallel|Attempt|TwoJobs|FirstJob|Peak|Build|Push|Preview|Shutdown'`: exit 0; 796 passed, 0 failed, 1 skipped (180 s). It includes both shutdown tests and all three cases of the two-job test. `TestJournalWritesAfterCloseFailWithoutPanicking` does not match that filter; it passed in `go test -race -count=1 ./internal/daemon -run 'Shutdown|JournalWritesAfterClose'` (4 passed).

- `go test -race -count=1 -json ./internal/repo ./internal/journal ./internal/lease ./internal/isolation`: exit 0; 479 passed, 0 failed, 18 skipped (repo 126, journal 74, lease 11, isolation 268 passed; the 18 isolation skips are Docker integration tests gated by environment variables such as `RUN_DOCKER_SANDBOX_PROBE`).
- `go test -count=1 -json ./cmd/meltora-runner/`: exit 0; 321 passed.
- `sh scripts/check.sh format vet`: exit 0.
- No full `go test ./...` was run (host rule).

### Not fixed or still open

- `goJob` adds to the wait group under `jobMu` in `startJob`. `shutdownAfterRun` runs after `client.Run` returns, so no new job starts during the wait; a start racing shutdown from another path would be a `WaitGroup` misuse. No such path was found.
- After the 30 s bound, a job still running keeps running in the process while the journal is closed; its later writes fail and its lease is left for reconciliation. The bound is not configurable.

## Re-review after repair 1 (Part 2 runner)

Fresh, independent re-review by `develop-reviewer` (Opus 5.5, `claude-opus-5-5`), 2026-12-02, of the uncommitted work on `feat/setup-token-parallel` against baseline `c09e505`. Judged from the contract, the source, the tests and a plain-git reproduction; the repair notes were not relied on.

Verdict: `verified (Part 2 runner)`. Live check L6 and the app half (P2-REQ-14 app schema, P2-REQ-15 to 18) remain.

### Commands run by the reviewer

All exited 0. JSON reports are in the session scratchpad (`rr2-pkgs.json`, `rr2-daemon.json`, `rr2-cmd.json`).

- `go test -race -count=1 -json ./internal/repo ./internal/journal ./internal/lease ./internal/isolation ./internal/hostcapacity ./internal/config ./internal/remoteconfig ./api/runner/v1`: 1109 passed, 0 failed, 19 skipped (repo 126, journal 74, lease 11, isolation 268 with 18 Docker-gated skips, hostcapacity 20, config 251 with 1 skip, remoteconfig 101, api/runner/v1 258).
- `go test -race -count=1 -json -timeout 25m ./internal/daemon -run 'Job|Lease|Heartbeat|Capacity|Drain|Cancel|Orphan|Recover|Parallel|Attempt|TwoJobs|FirstJob|Peak|Build|Push|Preview|Shutdown|JournalWritesAfterClose'`: 797 passed, 0 failed, 1 skipped, no `DATA RACE`. It includes both shutdown tests, `TestJournalWritesAfterCloseFailWithoutPanicking` and the three cases of `TestTwoJobsAtProcessStartKeepTheSurvivorWhenTheOtherEnds`.
- `go test -count=1 -json ./cmd/meltora-runner/`: 321 passed.
- `sh scripts/check.sh format vet`: pass.
- Plain-git reproduction adapted from the first review (`mirror-race-demo-sha.sh`): after the import, a `fetch --prune origin` deletes the new branch from the mirror and rewinds the existing one, exactly as before. A push by explicit commit (`<sha>:refs/heads/<branch>`) still lands both imported commits on origin, because the prune removes refs, not objects.

### Findings

R2-F1: resolved.
- `ImportAndPushBundle` (`internal/repo/repo.go`) takes the mirror flock once and holds it, by `defer unlock()`, across the bundle fetch, the `rev-parse` check against `expectedSHA`, `beforePush` and the push. `RegisterWithCredential` takes the same flock before `worktree prune` and `fetch --prune`, so another job's prune cannot run inside that window. `TestConcurrentRegisterCannotUndoAnImportedBranchBeforeItsPush` starts a real `Register` inside `beforePush` and fails if it completes before the push; without the lock a local `Register` finishes in milliseconds, so the test is not vacuous.
- The push sends `expectedSHA` (validated as a 40- or 64-hex object id; a symbolic name is refused) to `refs/heads/<branch>`, without force. A moved or deleted mirror ref no longer changes what is pushed, and a moved remote ref makes the push fail rather than report success. `TestPushSendsTheImportedCommitEvenWhenTheMirrorRefMoved` covers both branch cases.
- `beforePush` (`internal/daemon/build.go` `pushBranch`) does `leases.Validate` (lease manager mutex only) and `pushCredential` (in-memory `repositoryCredential` over `jr.providerCredential` and the hot configuration). Neither takes the mirror lock nor does network I/O, so it cannot deadlock. Lock waits are bounded by the job context.
- The credential push keeps its guards: `checkCredentialMirrorConfig` allow-list, askpass from the environment, the token never in argv, `http.followRedirects=false`, and errors passed through `redact.Error`. The credential tests (argv, scrubbed errors, `pushInsteadOf`, redirects, worktree and included config, production mirror with no token on disk) all pass on the new API.

R2-F2: resolved.
- Locked: `clone --mirror` and `fetch --prune` (Register), the observed-commit fetch, `cloneMirror` (workspace clone), `cloneCachedCommit` (pinned cache check and clone), `cloneMirrorBare` (trusted clone), `ImportPreviewCommit` (`config --add` and fetch), and `ImportAndPushBundle`. The three path tests hold the flock from outside and pass.
- A grep for every use of `mirrorDir` found these unlocked uses, none of which needs the lock:
  - `HasCommit` (`preview_deploy_tool.go`) and `DefaultBranch` (`job.go`, after this job's Register): read-only. A prune deletes refs, not objects, and only `clone --mirror` writes `HEAD`, under the lock, before Register returns.
  - `CreateWorktree` and `RemoveWorktree` write to the mirror, but nothing outside `repo_test.go` calls them. A follow-up should delete them or lock them.
  - `checkCredentialMirrorConfig` runs only inside the locked push and fetch paths.
- No path takes the lock twice: `CreatePinnedWorkspace` takes it and releases it once per step.

R2-F3: resolved, with one correction to the record.
- `shutdownAfterRun` waits for the command wait groups, then calls `waitForJobGoroutines`, which is bounded by `jobShutdownWait` (default 30 s). Only after that does it stop the job proxy and close the journal. `goJob` is the only place a job goroutine starts (`job.go` `startJob`). Update, rotate, recovery and decision commands start no job.
- After the bound, late writes fail with `sql: database is closed` and do not panic. The lease row stays for reconciliation, as `TestShutdownStopsWaitingForJobsAfterTheBound` shows.
- Correction: "No such path was found" in "Not fixed or still open" is not exact. `transport.Client.connectOnce` returns on `ctx.Done()` without joining `readLoop`, so an `OnCommand` for `start_job` can still be in progress after `client.Run` returns.
  - Normally it fails at the first journal write, because the context is cancelled.
  - If cancellation lands after `AddLeaseDirectory` and before `goJob`, a job can start during the wait or after the journal closes. The process is exiting by then, and the lease is already durable, so this ends in the existing reconciliation path.
  - A `WaitGroup` misuse panic would need the counter to reach zero with a waiter at the same instant as `Add`. That window is theoretical.
  - Not blocking. Follow-up: set a shutdown flag under `jobMu` in `shutdownAfterRun` and refuse `start_job` once it is set, or join `readLoop`.
- The shutdown test uses one job rather than two. The wait group does not depend on the job count, so this is accepted.

R2-F4: resolved. The placeholder line is gone. The record now says that `RemoveRunnerContainers` runs at every startup, which matches `daemon.go:338` and the baseline. `RemoveRunnerContainersExcept` and `keepAttempts` no longer exist anywhere in the tree, the only remaining caller of `RemoveRunnerContainers` is startup, and the isolation package passes 268 tests.

R2-F5: resolved. `TestTwoJobsAtProcessStartKeepTheSurvivorWhenTheOtherEnds` runs the real `jobRunner.run` for two jobs on one daemon and one repository. Both reach supervisor `Start`, and the supervisor matches each job by its container name. The test asserts distinct `job-homes` and `sockets` directories, read from the journal's recorded directories.
- Job A ends three ways: process failure, lease expiry (the lease monitor quarantines it with `lease_lost`), and `cancelJob`.
- After each, B's home, socket and work dir still exist. Only `a1` and `a1-task-1` were removed. B is still the active runner, its lease validates, and its journal row and directories are unchanged. Only one `job_finished` was sent.
- B then succeeds and cleans up only its own state.
- One limit: the fake `docker ps` ignores label filters, so the test exercises the per-attempt name filtering and not Docker's label filter. `TestAttemptContainerCleanupRemovesOnlyThatAttempt` in isolation covers the filter arguments.

Operations doc: `docs/operations.md` ("Updates and the updater") now says that going back below `v0.5.3`, by hand or through the automatic rollback, drops saved leases, and that recovered leases should be drained before upgrading and before a manual rollback. Startup container removal is also present at baseline (`c09e505` `daemon.go:348`), so the doc's "no job runs twice" holds for an older release too.

### Requirement status (re-review)

| ID | Status | Evidence |
|---|---|---|
| P2-REQ-01 | implemented | Unchanged by the repair. hostcapacity 20 tests and `TestHeartbeatJobSlotsFollowFreeMemoryAndCPUs` pass. |
| P2-REQ-02 | implemented | Unchanged. `TestHeartbeatCountsRunningJobsByTheirUnusedReservation` passes. |
| P2-REQ-03 | implemented | Unchanged. Config, remoteconfig and cmd tests pass. |
| P2-REQ-04 | implemented | Unchanged. `TestLoginCapFollowsTheClaudeLoginAtTheNextHeartbeat` passes. |
| P2-REQ-05 | implemented | `startJob` still refuses with `runner_busy` before any lease or journal work. The only repair change there is `goJob`. |
| P2-REQ-06 | implemented | R2-F1 and R2-F5 are resolved (see above). |
| P2-REQ-07 | implemented | lease 11 tests pass under `-race`. |
| P2-REQ-08 | implemented | journal 74 tests and the startup recovery tests pass. The downgrade line is in `docs/operations.md`. |
| P2-REQ-09 | implemented | The orphan and recovery tests pass. |
| P2-REQ-10 | implemented | Every mirror writer and every consistent-ref clone takes the flock. Mirror lock, path and push tests pass. |
| P2-REQ-11 | implemented | The cancel, job control and drain tests pass. The two-job cancel case reaches only `a1`. |
| P2-REQ-12 | implemented | Unchanged. `TestCheckContainersGetTheJobMemoryReservation` passes. |
| P2-REQ-13 | implemented | Unchanged. `TestJobResourcePeakIsLoggedAtJobEnd` passes. |
| P2-REQ-14 | implemented (runner half) | The vector tests pass. The app schema half is app work, and release order D9 still applies. |
| P2-REQ-15 to 18 | out of scope | App only. |

### Follow-ups (not blocking)

- Close the `readLoop` and shutdown window described under R2-F3.
- Delete or lock the unused `CreateWorktree` and `RemoveWorktree`.
- Holding the mirror lock across a network push makes other jobs on the same repository wait for that push. This is bounded by their contexts and accepted as the cost of correctness.

## D18 implementation record (runner side, P2-REQ-19)

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. On top of `58e3b41` (Part 2 runner, unpushed). Uncommitted.

### Execution notes and decisions

- "Last advertised" is the `job_slots` value of the most recent heartbeat whose write succeeded. The transport client gets an optional `HeartbeatSent func(v1.HeartbeatPayload)` hook, called only after `send` returns no error. The daemon stores the value in `advertisedJobSlots` under `jobMu`, the lock that admission holds. A heartbeat that fails to write does not change the stored value.
- The value is not reset on disconnect or reconnect. The app keeps the last reported slots across a reconnect, so the runner keeps honouring that value too.
- Before the first heartbeat the stored value is 0, so only live admission decides. The first job on an idle runner is still always admitted.
- `startJob` uses a new `admitsStartJobLocked`: live admission first (`Capacity.Admits(occupied)`), else admit when `len(activeJobs) < advertisedJobSlots` and `occupied < policy.HardLimit()`.
- `Policy.HardLimit()` (in `internal/hostcapacity`) is 1 for a capped login, otherwise `max_jobs` clamped to 1 to 1024, otherwise 1024. It is computed from the current configuration and the current login at the time of the start, so a lower `max_jobs` or a refreshing Claude login, Codex or OpenCode login set after the heartbeat wins over the advertised value. It counts all occupants (jobs, a running scan, a running work-intake proposal), as `Compute` does.
- The advertised value is compared with active jobs only, as D18 says. The advertised `job_slots` already excludes the scan and proposal that ran when it was sent. A scan or proposal that starts after that heartbeat can let in one job more than live admission would. This is accepted as the cost of D18; the hard limits still apply.
- The drain check comes before admission in `startJob` and returns `runner_draining`, whatever was advertised.
- Agent config scans and work-intake proposals keep the old live-only `admitsJobLocked`. D18 covers `start_job` only.

### Changed paths

- New: `internal/daemon/advertised_job_slots_test.go`, `internal/transport/heartbeat_sent_test.go`.
- Modified: `internal/daemon/job_admission.go`, `internal/daemon/job.go`, `internal/daemon/daemon.go`, `internal/transport/client.go`, `internal/hostcapacity/admission.go`, `internal/hostcapacity/admission_test.go`, this record.

### Test evidence (2026-12-02, linux/amd64)

- Red first: the new tests did not compile before the change (`HardLimit`, `HeartbeatSent` and `recordAdvertisedJobSlots` undefined).
- Mutation checks: without the hard-limit condition, `TestHardLimitsWinOverTheAdvertisedSlots` fails (both `max_jobs` and `login`). Without the advertised path, `TestStartJobBelowTheAdvertisedSlotsIsAdmittedWhenMemoryFell` and `TestOwnerCapBelowTheAdvertisedSlotsStillAdmitsUpToTheCap` fail.
- `gofmt -l internal api cmd`: no files. `go vet` and `GOOS=darwin GOARCH=arm64 go vet` on `./internal/daemon ./internal/transport ./internal/hostcapacity`: pass.
- `go test -race -count=1 ./internal/hostcapacity ./internal/transport ./api/runner/v1`: 319 passed, 0 failed.
- `go test -race -count=1 -timeout 30m ./internal/daemon` (the whole package, not filtered): `ok` in 578 s.

### Candidate status (the reviewer decides)

| ID | Candidate | Evidence |
|---|---|---|
| P2-REQ-19 | implemented | Below the advertised count with memory now low, admitted: `TestStartJobBelowTheAdvertisedSlotsIsAdmittedWhenMemoryFell`, `TestOwnerCapBelowTheAdvertisedSlotsStillAdmitsUpToTheCap`. At the advertised count with low memory, `runner_busy`: `TestStartJobAtTheAdvertisedSlotsFallsBackToLiveAdmission`, `TestAdvertisedSlotsFollowTheLastSentHeartbeat`. Draining: `TestStartJobWhileDrainingIsRefusedWhateverWasAdvertised`. Before any heartbeat: `TestStartJobBeforeAnyHeartbeatUsesLiveAdmission`, `TestFirstJobBeforeAnyHeartbeatIsStillAdmitted`. A lower `max_jobs` or login cap wins: `TestHardLimitsWinOverTheAdvertisedSlots`, `TestHardLimitKeepsOnlyTheOwnerAndLoginLimits`. The value is recorded only after a successful write: `TestHeartbeatSentReportsThePayloadAfterItIsWritten`. |
| P2-REQ-05 | unchanged | `TestStartJobThatNoLongerFitsIsRefusedWithoutResidue` and `TestFirstJobOnAnIdleRunnerIsAlwaysAdmitted` still pass (no heartbeat has been recorded in them). |

## Review (D18, P2-REQ-19)

Fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-02. I reviewed `git diff HEAD` plus the two untracked test files on `feat/setup-token-parallel`, with `58e3b41` as the baseline. I judged it from D18, P2-REQ-19, P2-REQ-05, the source and the tests, not from the implementer's summary.

### Verdict

`changes_requested`. The runtime behaviour is correct, and I found no lock, race or semantic defect. But the one production line that makes D18 work is not covered by any test (D18-F1), and the "only a successful write counts" rule has no negative test (D18-F2).

### Requirement status

| ID | Status | Evidence |
|---|---|---|
| P2-REQ-19 | partial (behaviour correct, wiring unproven) | `admitsStartJobLocked` (`internal/daemon/job_admission.go:94-101`) admits on live admission first. Otherwise it admits when `len(activeJobs) < advertisedJobSlots && occupied < policy.HardLimit()`. `startJob` (`job.go:192-198`) checks drain first under `jobMu`, so a draining runner gets `runner_draining`. `HardLimit` (`hostcapacity/admission.go:32-40`) is built from `jobAdmissionPolicy()` at start time, which reads the current `cfg.JobAdmissionConfig` and `jobLoginCapped()`. The stored value is written only in `recordAdvertisedJobSlots` under `jobMu`, and the transport calls it only after `send` returns nil (`transport/client.go:232-242`). The daemon tests cover each case and are not vacuous; see the note below. Gap: nothing proves `daemon.go:539` (`d.client.HeartbeatSent = d.recordAdvertisedJobSlots`). Every daemon test calls `recordAdvertisedJobSlots` directly. Deleting line 539 would make D18 a no-op in production, and every test would still pass (see D18-F1). |
| P2-REQ-05 | implemented (unchanged) | Scans (`TestAgentConfigScanAdmissionAndReservation`) and work-intake proposals still use the live-only `admitsJobLocked`. `TestStartJobThatNoLongerFitsIsRefusedWithoutResidue` and `TestFirstJobOnAnIdleRunnerIsAlwaysAdmitted` pass. |

### Checks requested by the master

- "Last advertised": the payload is the one written to the socket, and it is stored only after `conn.Write` returns nil. A failed write returns from `connectOnce` before the hook runs. The value is written and read only under `jobMu`, the lock `startJob` holds during admission. Correct.
- Lock order and deadlock: the hook runs in the heartbeat goroutine with no transport lock held (`c.mu` and `c.writeMu` were released inside `send`). `heartbeatPayload` already takes and releases `jobMu` in the same goroutine, so the change adds no new lock edge. Nothing holds `jobMu` while it waits for the heartbeat loop. No deadlock risk.
- Data races: `advertisedJobSlots` is accessed only under `jobMu`. `HeartbeatSent` is set before `client.Run` starts. The race-enabled runs are clean.
- Occupants: the advertised path compares active jobs only. `HardLimit` counts every occupant, as `Compute`'s owner cap does. As a result: (a) a scan or proposal that starts after a heartbeat can let in one job more than live admission would. The record accepts this, and the hard limits still bound it. (b) With `max_jobs` unchanged, a scan that starts after the heartbeat can still cause a `runner_busy` while active jobs < advertised, because the scan counts against `max_jobs`. This matches Part 2's rule that `max_jobs` caps all occupants, and D18 says `max_jobs` wins. It is narrower than the literal P2-REQ-19 text ("when either is lower now"); see D18-N1.
- Hard limit at start time: yes. `admitsStartJobLocked` calls `jobAdmissionPolicy()` once, and that call reads the current config under `hotMu` and probes the current login, the same way the heartbeat does.
- Reconnect: the value survives a reconnect and resets to 0 only when the process restarts. A restart therefore behaves as "before the first heartbeat". Keeping the value across a reconnect matches the app keeping the last reported slots. This is sensible.
- Unrelated behaviour: the diff touches only `startJob` admission, one transport hook, one `Policy` method and one daemon field. `Compute`, the reservation accounting, `JobSlots` in the heartbeat and the scan and proposal admission have no diff.
- Memory reservation and the 4 GiB cap (Part 2, D15): unaffected. `Compute`, `hostReserve`, the config key validation and the container memory limits have no diff. `TestHeartbeatCountsRunningJobsByTheirUnusedReservation`, `TestHeartbeatJobSlotsFollowFreeMemoryAndCPUs`, `TestCheckContainersGetTheJobMemoryReservation` and `TestAgentConfigScanFinalizationCancellationAndReservationOwnership` pass.
- Test quality: `TestStartJobBelowTheAdvertisedSlotsIsAdmittedWhenMemoryFell` first asserts that live admission refuses, so the admission really comes from the advertised path. `TestHardLimitsWinOverTheAdvertisedSlots` uses a 64 GiB host and advertises 16, so only the hard-limit term can refuse. `TestAdvertisedSlotsFollowTheLastSentHeartbeat` proves that the value is overwritten and not taken as a maximum. The drain test also passed before the change; it guards against regression. The transport test checks that the hook fires with the written payload, but not the failure path (D18-F2).

### Findings

- D18-F1 (P2-REQ-19, required). Evidence: `grep -rn HeartbeatSent internal cmd` shows that the only daemon reference is `daemon.go:539`. No test drives `Run`, and no test checks the client the daemon builds. Removing the line would pass every test and disable D18 in production. Fix: extract the client construction in `Run` (`NewClient` plus `ReplayUnacked`, `HeartbeatPayload` and `HeartbeatSent`) into a small daemon method, use it from `Run`, and add a test. The test builds the client through that method, calls `client.HeartbeatSent` with `JobSlots: N` (or drives one heartbeat against an `httptest` websocket server, as `heartbeat_sent_test.go` does), and asserts that a `startJob` that is below N and refused by live admission is admitted.
- D18-F2 (P2-REQ-19, required). Evidence: `TestHeartbeatSentReportsThePayloadAfterItIsWritten` covers only the success path. Nothing proves that a heartbeat whose write fails leaves the hook uncalled, and the contract states that rule explicitly. Fix: add a transport test where the write fails, for example a server that closes the socket after `hello_ack` or a cancelled write context, and assert that `HeartbeatSent` is never called.
- D18-N1 (doc, not blocking). P2-REQ-19 says `max_jobs` wins "when either is lower now than what was advertised". The code also refuses when `max_jobs` is unchanged but a scan or proposal started after the heartbeat now fills it. Add one sentence to P2-REQ-19 or to the record saying that the hard limit counts scans and proposals, as Part 2's `max_jobs` does.

### Commands and results (2026-12-02, linux/amd64)

- `gofmt -l internal api cmd`: no output.
- `go vet ./internal/daemon ./internal/transport ./internal/hostcapacity` and the same with `GOOS=darwin GOARCH=arm64`: clean.
- `go test -race -count=1 ./internal/hostcapacity ./internal/transport ./api/runner/v1`: 319 passed.
- `go test -race -count=1 -run '<the 8 D18 tests>|TestStartJobThatNoLongerFitsIsRefusedWithoutResidue|TestFirstJobOnAnIdleRunnerIsAlwaysAdmitted|Heartbeat|JobSlots|Capacity|MemoryPeak|Admission' ./internal/daemon`: ok (26 top-level tests pass, including all 8 D18 tests).
- `go test -race -count=1 -run 'Memory|Reservation|Occupan|HardLimit|...' ./internal/daemon`: ok.
- I did not rerun the whole daemon package. The diff does not touch shared paths beyond `startJob` admission, and those are covered by the filtered runs.

## D18 repair 1

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. One directed repair pass for D18-F1, D18-F2 and D18-N1, test-first. Uncommitted on top of `58e3b41`.

### Changes

- D18-F1: `Run` now builds the control client through a new `(*Daemon).newControlClient(tlsCfg)` in `internal/daemon/daemon.go`. That method calls `transport.NewClient` and sets `ReplayUnacked`, `HeartbeatPayload` and `HeartbeatSent = d.recordAdvertisedJobSlots`. `Run` sets `d.client = d.newControlClient(tlsCfg)` and nothing else changed. New test `TestControlClientRecordsTheSlotsOfEachSentHeartbeat` in `internal/daemon/advertised_job_slots_test.go`. It builds the client through `newControlClient`, gets the payload from the client's own `HeartbeatPayload`, sets `JobSlots` to 3 and calls the client's `HeartbeatSent`. It then adds one active job and drops host memory, asserts that live admission (`admitsJobLocked`) now refuses, and asserts that `startJob` admits the second job.
- D18-F2: new test `TestHeartbeatSentIsNotCalledWhenTheHeartbeatWriteFails` in `internal/transport/heartbeat_sent_test.go`. The server completes `hello_ack` with a 1 s interval. The client's `HeartbeatPayload` hook closes the client's own socket (`CloseNow`) before it returns, so the heartbeat write that follows must fail. The test waits on channels, not sleeps: first a signal that the payload was built, then `connectOnce` returning. It asserts that `connectOnce` returned an error and that `HeartbeatSent` was never called. The ordering is deterministic because the socket is closed inside the ticker branch, before `send`.
- D18-N1: the hard limit (`Policy.HardLimit()`) counts every occupant, including a running agent config scan and a running work-intake proposal, as Part 2's `max_jobs` does. So with `max_jobs` unchanged, a scan or proposal that started after the heartbeat can still cause `runner_busy` while active jobs are below the advertised `job_slots`.
- No production behaviour changed. `internal/transport/client.go` is the same as before the repair.

### Mutation checks

- D18-F1, the wiring line removed (`client.HeartbeatSent = d.recordAdvertisedJobSlots` deleted): `TestControlClientRecordsTheSlotsOfEachSentHeartbeat` fails ("control client is missing a daemon hook").
- D18-F1, the wiring replaced with a no-op hook (`client.HeartbeatSent = func(v1.HeartbeatPayload) {}`), so that only the admission assertion can catch it: the test fails with `runner_busy` ("start below the slots of the sent heartbeat = command rejected ...").
- D18-F2, the hook moved before the error check in `connectOnce`: `TestHeartbeatSentIsNotCalledWhenTheHeartbeatWriteFails` fails ("heartbeat sent was reported for a failed write").
- All three mutations were reverted. `grep` confirms `client.HeartbeatSent = d.recordAdvertisedJobSlots` is back in `newControlClient`.

### Commands and results (2026-12-02, linux/amd64)

- Red first: `go vet ./internal/daemon` failed with `d.newControlClient undefined` before the extraction.
- `gofmt -l internal api cmd`: no output.
- `go vet ./internal/daemon ./internal/transport ./internal/hostcapacity` and the same with `GOOS=darwin GOARCH=arm64`: clean.
- `go test -race -count=1 ./internal/transport ./internal/hostcapacity`: 62 passed.
- `go test -race -count=10 -run TestHeartbeatSent ./internal/transport`: 20 passed (both hook tests, ten times each, no flakes).
- `go test -race -count=1 -run '<the 9 D18 tests, including the new wiring test>|TestStartJobThatNoLongerFitsIsRefusedWithoutResidue|TestFirstJobOnAnIdleRunnerIsAlwaysAdmitted|Heartbeat' -v ./internal/daemon`: ok, 16 top-level tests pass.
- The whole daemon package was not rerun. The only production change in it is the extraction of four lines into `newControlClient`, which the new test covers.

### Changed paths in this repair

- `internal/daemon/daemon.go` (extraction into `newControlClient`).
- `internal/daemon/advertised_job_slots_test.go` (new wiring test).
- `internal/transport/heartbeat_sent_test.go` (new failed-write test).
- This record (status, D18-N1 note, this section).

### Candidate status (the reviewer decides)

| ID | Candidate | Evidence |
|---|---|---|
| P2-REQ-19 | implemented | The evidence from "D18 implementation record" still applies. In addition, the production wiring is covered by `TestControlClientRecordsTheSlotsOfEachSentHeartbeat`, and the failed-write rule by `TestHeartbeatSentIsNotCalledWhenTheHeartbeatWriteFails`. Both are mutation-checked. |

## Re-review (D18, P2-REQ-19)

Fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-02. I reviewed `git diff HEAD` plus the two untracked test files against `58e3b41`, judging from D18, P2-REQ-19, P2-REQ-05, the source and the tests. I did not edit any source file. My mutation checks used `go test -overlay` with copies in the session scratchpad, so the worktree stayed unchanged.

### Verdict

`verified`. D18-F1 and D18-F2 are fixed with non-vacuous tests, the D18-N1 sentence is present, and I found no regression.

### Requirement status

| ID | Status | Evidence |
|---|---|---|
| P2-REQ-19 | implemented | Behaviour as in "Review (D18, P2-REQ-19)": `admitsStartJobLocked` (`internal/daemon/job_admission.go`) admits on live admission first, otherwise when `len(activeJobs) < advertisedJobSlots && occupied < policy.HardLimit()`. `startJob` (`job.go:191-198`) holds `jobMu`, refuses with `runner_draining` before admission, and refuses with `runner_busy` otherwise. Wiring: `Run` sets `d.client = d.newControlClient(tlsCfg)` (`daemon.go:536`), and `newControlClient` (`daemon.go:560-566`) sets `HeartbeatSent = d.recordAdvertisedJobSlots`. `TestControlClientRecordsTheSlotsOfEachSentHeartbeat` drives that client's hooks and proves through `startJob` that a start below the sent slots is admitted while live admission refuses. Only a successful write counts: the hook runs after `send` returns nil (`transport/client.go:230-242`), proven by `TestHeartbeatSentIsNotCalledWhenTheHeartbeatWriteFails` and `TestHeartbeatSentReportsThePayloadAfterItIsWritten`. |
| P2-REQ-05 | implemented (unchanged) | Scans and proposals still use `admitsJobLocked`. `TestStartJobThatNoLongerFitsIsRefusedWithoutResidue`, `TestFirstJobOnAnIdleRunnerIsAlwaysAdmitted` and `TestAgentConfigScanAdmissionAndReservation` pass. |

### Findings from the first review

- D18-F1: fixed. My overlay mutations: with the hook replaced by `func(v1.HeartbeatPayload) {}`, the test fails at the admission assertion (`runner_busy`, want admitted). With the hook line removed, it fails at "control client is missing a daemon hook". The test reaches the production line through `newControlClient`, which `Run` calls. Remaining limit (not blocking): if `Run` stopped calling `newControlClient` and built the client inline again, no test would notice. No test drives `Run`. This is the extraction the first review asked for, and a test that drives `Run` would cost much more than it would add.
- D18-F2: fixed. The test is deterministic: the `HeartbeatPayload` hook closes the client's own socket (`CloseNow`) inside the ticker branch, before `send`, so the write must fail. The test waits on channels with a 10 s context and no sleeps. `sent` is read only after `connectOnce` has returned through the `done` channel, so there is no data race. It is not vacuous: my overlay that moves the `HeartbeatSent` call before `send` makes it fail ("heartbeat sent was reported for a failed write"). It passed 5 out of 5 runs with `-race`.
- D18-N1: present. The sentence is under "D18 repair 1", Changes. It says that `Policy.HardLimit()` counts scans and proposals, as Part 2's `max_jobs` does, and that they can cause `runner_busy` below the advertised `job_slots`. The first review accepted the record as the place for it.

### Regression checks

- Locking: `advertisedJobSlots` is read and written only under `jobMu`. `startJob` holds `jobMu` during the drain check and admission. The `HeartbeatSent` hook runs in the heartbeat goroutine with no transport lock held. `jobAdmissionPolicy()` is called under `jobMu` exactly as `admitsJobLocked` did before, so there is no new lock edge. The repair changed no production code apart from extracting `newControlClient`.
- Races: all race-enabled runs are clean, including 5 runs each of the two new tests.
- Drain: `TestStartJobWhileDrainingIsRefusedWhateverWasAdvertised` passes (`runner_draining` with 16 advertised).
- Before the first heartbeat: the value starts at 0. `TestStartJobBeforeAnyHeartbeatUsesLiveAdmission` and `TestFirstJobBeforeAnyHeartbeatIsStillAdmitted` pass.
- Hard limits: `TestHardLimitsWinOverTheAdvertisedSlots` (`max_jobs` and login), `TestOwnerCapBelowTheAdvertisedSlotsStillAdmitsUpToTheCap` and `TestHardLimitKeepsOnlyTheOwnerAndLoginLimits` pass.
- Scans and proposals: still live-only. `TestAgentConfigScanAdmissionAndReservation` and `TestAgentConfigScanFinalizationCancellationAndReservationOwnership` pass.
- Part 2 memory semantics: `Compute`, the reservations, `hostReserve` and the heartbeat `JobSlots` have no diff. `TestHeartbeatJobSlotsFollowFreeMemoryAndCPUs`, `TestHeartbeatCountsRunningJobsByTheirUnusedReservation`, `TestHeartbeatOwnerCapAndLoginCap`, `TestLoginCapFollowsTheClaudeLoginAtTheNextHeartbeat` and `TestCheckContainersGetTheJobMemoryReservation` pass.

### Commands and results (2026-12-02, linux/amd64)

- `gofmt -l internal api cmd`: no output.
- `go vet ./internal/daemon ./internal/transport ./internal/hostcapacity` and the same with `GOOS=darwin GOARCH=arm64`: clean.
- `go test -race -count=1 ./internal/transport ./internal/hostcapacity ./api/runner/v1`: 320 passed in 3 packages.
- `go test -race -count=1 -v -run '<the 9 D18 tests>|TestStartJobThatNoLongerFitsIsRefusedWithoutResidue|TestFirstJobOnAnIdleRunnerIsAlwaysAdmitted|Heartbeat|JobSlots|Capacity|Admission|Reservation' ./internal/daemon`: ok, 29 top-level tests pass.
- `go test -race -count=5 -run TestHeartbeatSentIsNotCalledWhenTheHeartbeatWriteFails ./internal/transport`: 5 out of 5 pass. `go test -race -count=5 -run TestControlClientRecordsTheSlotsOfEachSentHeartbeat ./internal/daemon`: 5 out of 5 pass.
- Mutations with `go test -overlay` (hook no-op, hook removed, transport hook before `send`): each one fails its target test, as listed above.
- I did not run the whole daemon package, because memory is tight and the repair's only production change in it is the `newControlClient` extraction.

## D19 implementation record (runner side, P2-REQ-20)

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. Test-first, uncommitted on top of `90e6e6f` (`origin/main` `506e796`). Status: `review_ready`.

### Execution notes and decisions

- One shared reader. `hostcapacity.Reader.ReadMemory()` returns `Memory{TotalBytes, AvailableBytes, Source}`: `/proc/meminfo` first, then `Reader.Sysinfo`, then `unreadable` with an error naming both causes. `ReadHost` uses it and applies the existing cgroup clamp (`memory.max` minus `memory.current`, available only) to either source. `capability` now imports `hostcapacity` (it imports only `api/runner/v1` and `safeio`, so there is no cycle), and `totalMemory()` uses `ReadMemory()` on every OS except darwin, which keeps `sysctl -n hw.memsize`. The old Linux path that first spawned `sysctl` and then parsed `/proc/meminfo` with `Sscanf` is gone.
- `Reader.Sysinfo` is the injectable function, returning raw `SysinfoMemory{TotalRAM, FreeRAM, BufferRAM, Unit}`. Scaling and checks stay in portable code: a `Unit` of 0 counts as 1, a product above 2^53 or a zero total is refused, and available is `min(free + buffers, total)`. A nil `Sysinfo` means "not available", so test readers never reach the real syscall by accident. `SystemReader()` sets it to `readSystemSysinfo`: `unix.Sysinfo` (`golang.org/x/sys` was already a direct dependency) in `sysinfo_linux.go`, and an error in `sysinfo_other.go` (`//go:build !linux`).
- Total is not clamped by the cgroup for either source, so the manifest total means the same thing whatever the source.
- `Host.MemorySource` is `meminfo`, `sysinfo` or `unreadable`. The zero value (tests and fakes) counts as readable. `ReadHost` no longer returns an error for unreadable memory; it returns the CPU count with source `unreadable` and zero memory.
- Admission: `Compute` treats source `unreadable` as `limited_by` `minimum` with one slot, also when jobs are running or an owner cap is set. The login cap still reports `login`. The daemon's read-error path now builds `Host{CPUs: 1, MemorySource: unreadable}`, so it also reports `minimum`. The wire format is unchanged.
- Visibility. Doctor and status run as separate processes, usually through `sudo` outside the service sandbox, so their own read of `/proc/meminfo` would succeed and say nothing about the daemon. The daemon therefore records the source it saw in `<state dir>/host-memory-source` (one word, 0600, `safeio.AtomicWriteFile`). It writes only when the source changes, under `jobMu` (every caller of `jobCapacityForPolicyLocked` holds it), and it logs a Warn with the problem line for sysinfo or unreadable. A failed write is logged once per change and not retried each heartbeat. `status` adds `host memory: <problem>` only for sysinfo and unreadable, after the Claude login line. `doctor` adds a `host-memory` check right after the system checks, whether or not a configuration is loaded: OK for meminfo, Warn for sysinfo and unreadable, never Fail. The check reads the record ("the running runner"), and before the runner has written one it probes in its own process ("this command"). The wording lives in one place, `hostcapacity.MemorySourceProblem(source, goos)`, and the fix hint names install.sh and `/etc/systemd/system/meltora-runner.service`. On non-Linux the unreadable line says live memory admission needs Linux and has no `ProcSubset` hint.
- Heartbeat `job_capacity.limited_by`: no new value. Unreadable maps to the existing `minimum`, as D19 says, and `memory_available_bytes` is 0.
- Updater unit: `meltora-runner-updater.service` also has `ProcSubset=pid`, but the updater does not read memory. `grep` finds no `meminfo`, `Sysinfo`, `hostcapacity` or `capability` use in `internal/updater` or `cmd/meltora-runner-updater`; it authorises peers by `SO_PEERCRED` plus systemd's `MainPID` (`internal/updater/server.go`). The updater unit is left unchanged.
- Fix hint: re-running install.sh reinstalls both units (`install -m 0644 "$SCRIPT_DIR/systemd/$unit" "$SYSTEMD_DIR/$unit"`, `packaging/install.sh:1565`), which is why the hint names it.
- One existing test changed meaning: `TestReadHostRefusesAnUnreadableMeminfo` became `TestReadHostMarksAMalformedMeminfoWithoutSysinfoAsUnreadable`, because a malformed meminfo is no longer an error. `TestRunExecutesCompleteConfiguredPreflight` now expects 17 checks and `clock host-memory` at the end of the order.

### Changed paths

- `packaging/systemd/meltora-runner.service` (dropped `ProcSubset=pid`), `packaging/tests/systemd_test.sh` (`ProtectProc=invisible` required, any `ProcSubset=` refused).
- `internal/hostcapacity/memory.go`, `sysinfo_linux.go`, `sysinfo_other.go`, `memory_source_record.go` (new); `host.go` (`MemorySource`, `Reader.Sysinfo`, `ReadHost` through `ReadMemory`); `admission.go` (unreadable → `minimum`, one slot).
- Tests: `internal/hostcapacity/memory_test.go`, `memory_source_record_test.go`, `sysinfo_linux_test.go` (new), `host_test.go` (one test replaced).
- `internal/capability/host_memory.go` (`totalMemory` through the shared reader, darwin `sysctl`), `capability.go` (old `totalMemory` removed), `host_memory_fallback_test.go` (new).
- `internal/daemon/daemon.go` (`hostMemorySource` field), `job_admission.go` (`noteHostMemorySourceLocked`, unreadable on read error), `host_memory_source_test.go` (new).
- `internal/doctor/host_memory_check.go` (new), `setup.go` (`Dependencies.HostMemory`, check wired in `RunWithDependencies`), `host_memory_check_test.go` (new), `doctor_test.go` (check count and order).
- `cmd/meltora-runner/status_host_memory.go` (new), `status_report.go` (one line), `status_host_memory_test.go` (new).
- This record (Control, D19, P2-REQ-20, this section).

### Test evidence (2026-12-02, linux/amd64)

Each new test was run red before its production change: hostcapacity, capability, doctor and status failed to build (missing symbols); the daemon tests failed on the missing `host-memory-source` record; `TestUnreadableMemoryAdmitsOneJobLimitedByMinimum` failed with `limited_by` `memory` for a running job before the `Compute` change; `systemd_test.sh` failed with "the runner unit sets ProcSubset=" before the unit change.

| Path | Tests |
|---|---|
| meminfo OK | `TestReadHostPrefersMeminfoOverSysinfo`, the existing `TestReadHostUses*` tests, `TestTotalMemoryMatchesTheAdvertisedHostMemory` |
| meminfo hidden → sysinfo, no cgroup limit | `TestReadHostFallsBackToSysinfoWhenMeminfoIsHidden` (8 GiB total, 6 GiB available from pages × 4096) |
| meminfo hidden → sysinfo, cgroup clamp | `TestReadHostClampsTheSysinfoFallbackByTheRunnerCgroup` (`memory.max` 4 GiB, `memory.current` 1 GiB → 3 GiB) |
| meminfo malformed → sysinfo | `TestReadHostFallsBackToSysinfoWhenMeminfoIsMalformed` (no MemAvailable; non-numeric) |
| `mem_unit` scaling and bounds | `TestSysinfoFallbackScalesByTheMemoryUnit` (unit 0 counts as 1; available capped at total) |
| sysinfo fails too → unreadable | `TestReadHostReportsUnreadableMemoryWhenSysinfoFailsToo` (error, nil function, zero total, overflow), `TestReadHostMarksAMalformedMeminfoWithoutSysinfoAsUnreadable` |
| unreadable → one job, `minimum` | `TestUnreadableMemoryAdmitsOneJobLimitedByMinimum` (idle, owner cap 4, one running job, login cap → `login`), daemon `TestUnreadableHostMemoryAdmitsOneJobAndIsRecorded` (unreadable source and reader error: heartbeat 1 slot `minimum`, second job refused, record `unreadable`) |
| daemon records the source | `TestHeartbeatRecordsTheHostMemorySourceForDoctorAndStatus` (sysinfo, then meminfo; sysinfo heartbeat still 3 slots `memory`) |
| record file | `TestRecordedMemorySourceRoundTrips` (mode 0600), `TestRecordedMemorySourceRefusesUnknownValues` |
| doctor | `TestHostMemoryCheckReportsWhatTheRunningRunnerRecorded`, `TestHostMemoryCheckProbesLocallyBeforeTheRunnerHasRecorded`, `TestRunWithDependenciesAddsTheHostMemoryCheck`, `TestRunExecutesCompleteConfiguredPreflight` |
| status | `TestStatusShowsAHostMemoryLineOnlyWhenTheRunnerCannotReadMeminfo` (line for sysinfo and unreadable; none for meminfo or no record) |
| wording | `TestMemorySourceProblemNamesTheCauseAndTheFix` (darwin has no `ProcSubset` hint) |
| manifest total uses the fallback | `TestManifestMemoryUsesTheSysinfoFallbackWhenMeminfoIsHidden` (`Collect().MemoryBytes` = 8 GiB through sysinfo; 0 when sysinfo fails too) |
| real syscall | `TestSystemSysinfoMatchesThisHostsMeminfo` (linux: the real `unix.Sysinfo` total equals this host's `MemTotal`, and available is within (0, total]) |

Commands and results:

- `gofmt -l internal api cmd`: no output.
- `go vet ./...` and `GOOS=darwin GOARCH=arm64 go vet ./...`: clean. `GOOS=darwin GOARCH=arm64 go build ./...`: ok.
- `go test -race -count=1 ./internal/hostcapacity ./internal/capability ./internal/doctor ./internal/updater`: all ok.
- `go test -race -count=1 ./cmd/...`: all ok (686 tests across hostcapacity, capability, doctor and the cmd packages in the first combined run).
- `go test -race -count=1 -run 'HostMemory|Heartbeat|JobSlots|Capacity|Admission|Advertised|FirstJob|NoLongerFits|Reservation|ControlClient' ./internal/daemon`: 51 passed. I did not run the whole daemon package, because memory is tight.
- `sh packaging/tests/systemd_test.sh`: "systemd boundary tests passed".

### Candidate status (the reviewer decides)

| ID | Candidate | Evidence |
|---|---|---|
| P2-REQ-20 | implemented | As above. Not checked live: a production host with the old unit (fallback line expected in `status` and `doctor`), and a reinstalled unit (no line, `memory_bytes` non-zero). |

### Open risks and follow-ups

- The record is written by the daemon and can be stale if the runner has stopped; the lines then describe the last run. Doctor says "the running runner" in that case too.
- `sysinfo` available (free + buffers) leaves out page cache, so a host that reads through the fallback admits fewer jobs than `MemAvailable` would allow. D19 accepts this.
- `CHANGELOG.md` has no entry for Parts 1 and 2 yet; a v0.5.3 entry should mention the unit change and that existing hosts need install.sh re-run (or the line removed) to get full memory-based admission.
- `meltora-runner-updater.service` keeps `ProcSubset=pid` (it does not read memory).

## Review (D19, P2-REQ-20)

Fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-02. I reviewed `git diff HEAD` plus the 13 untracked files against `90e6e6f`, judging from D19, P2-REQ-20, P2-REQ-05/19, the source and the tests, not from the implementer's summary. I did not edit any source file. Mutation checks and the FIFO/symlink probe used `go test -overlay` with copies in the session scratchpad; the worktree has no stray files afterwards (`git status` shows only the 13 modified and 13 untracked paths).

### Verdict

`changes_requested`. The behaviour D19 asks for is in place and well tested: the unit change, the sysinfo fallback with the clamp, the manifest total, one job with `minimum` when memory is unreadable, the unchanged wire, and the doctor and status lines. One required finding remains: the new state-dir record is read by `status` and `doctor` (which run as root through `sudo`) with a reader that follows symlinks and blocks on a FIFO. The state directory is writable by the less-privileged `meltora-runner` service user. See D19-F1.

### Requirement status

| ID | Status | Evidence |
|---|---|---|
| P2-REQ-20 | partial (behaviour implemented; D19-F1 open) | (a) `packaging/systemd/meltora-runner.service`: only `ProcSubset=pid` is removed; `ProtectProc=invisible` and every other hardening line are byte-identical to HEAD. `packaging/tests/systemd_test.sh:63-66` requires `ProtectProc=invisible` exactly and refuses any `^ProcSubset=`. (b) `hostcapacity.Reader.ReadMemory` (`internal/hostcapacity/memory.go:31-41`) reads meminfo, then `Reader.Sysinfo`, then `unreadable`. `ReadHost` (`host.go:36-52`) applies the existing `memory.max - memory.current` clamp to available for either source. `/proc/self/cgroup` stays visible under `ProcSubset=pid`, so the clamp works on hidden-meminfo hosts. `capability.totalMemory` (`internal/capability/host_memory.go`) uses the same reader except on darwin (`sysctl hw.memsize`). (c) `Compute` (`admission.go:77-79`) forces one slot and `minimum` when the source is `unreadable`; the login cap still reports `login`. The daemon's read-error path sets `unreadable` (`job_admission.go:83-86`). `status` (`cmd/meltora-runner/status_host_memory.go`) and the `host-memory` doctor check (`internal/doctor/host_memory_check.go`, wired in `setup.go:42-44`) show the problem and the fix from one wording source (`MemorySourceProblem`). (d) No wire type or vector changed. Open: D19-F1. |

### Checks requested by the master

- sysinfo scaling: correct. `Unit` 0 counts as 1 (the pre-2.3.23 kernel meaning). `scaleSysinfo` refuses `value > 2^53 / unit` before it multiplies, so no product overflows; `free + buffers` is at most 2^54 and cannot overflow `uint64`; the `int64` conversions are safe below 2^53. A zero total is refused, so the manifest never reports 0 B from a working sysinfo. Available is capped at total. `sysinfo_linux.go` converts `Totalram`/`Freeram`/`Bufferram` with `uint64(...)`, which builds on 32- and 64-bit Linux (`GOOS=linux GOARCH=386 go build ./internal/hostcapacity` and `GOARCH=arm64 go build ./...` pass). Mutation: forcing `unit := 1` fails `TestSysinfoFallbackScalesByTheMemoryUnit` and `TestReadHostFallsBackToSysinfoWhenMeminfoIsMalformed`.
- Clamp: available only, `min(available, max(0, max - current))`, the same code path for both sources; total is not clamped, so the manifest total means the same for both sources. Covered by `TestReadHostClampsTheSysinfoFallbackByTheRunnerCgroup` (8 GiB, 4 GiB max, 1 GiB current gives 3 GiB).
- darwin: `GOOS=darwin GOARCH=arm64 go vet ./...` and `go build ./...` are clean. `sysinfo_other.go` (`!linux`) returns an error, darwin keeps `sysctl`. On darwin the daemon now records `unreadable` and doctor warns "live memory admission needs Linux". Before D19, darwin also ran one job with `minimum` (the `ReadHost` error gave `Host{CPUs: 1}`, so `smallest < 1`), so admission did not change; only the Warn is new, and it is accurate.
- Manifest total on hosts where meminfo works: no regression. The old Linux path was `sysctl -n hw.memsize` (fails on Linux), then `MemTotal` from `/proc/meminfo`. The new path returns the same `MemTotal * 1024`. A kernel without `MemAvailable` now goes to sysinfo, whose `totalram * mem_unit` equals `MemTotal` (`TestSystemSysinfoMatchesThisHostsMeminfo` proves equality on this host through the real `unix.Sysinfo`). `TestTotalMemoryMatchesTheAdvertisedHostMemory` passes.
- Record file: written with `safeio.AtomicWriteFile` (temp file plus rename inside an `os.Root`), mode 0600, fixed name `host-memory-source` directly in the state dir (`/var/lib/meltora-runner/state` under the unit). It is written only when the source changes, under `jobMu` (every caller holds it: `heartbeatPayload`, `startJob`, the agent config scan and work-intake proposal), so at most once per daemon start on a healthy host. A failed write is logged and not retried; accepted. An empty `StateDir` (some tests) makes `os.OpenRoot("")` fail, so nothing is written to the working directory. Stale record: a new daemon writes its source on its first capacity computation, which is the first heartbeat; until the runner reconnects after a fix, `status` and `doctor` still show the old line (see D19-N2). Reading: see D19-F1.
- doctor and status under `sudo` outside the sandbox: they read the daemon's record and do not trust their own unsandboxed read, which is the right design. Without a record, doctor probes in its own process and says "this command", so it does not claim to describe the daemon.
- Unreadable memory: one job, `limited_by` `minimum`, `memory_available_bytes` 0, `job_slots` 1. This is a legal value under the existing vector semantics: the vectors already contain `minimum` with `memory_available_bytes` 0 and `job_slots` 1 (`"minimum of one on a full host"` and `"smallest values"`, lines 156-174, with zero memory), and `JobCapacity.Validate` has no cross-field rule that this breaks. `git diff --quiet HEAD -- api/runner/v1/testdata/heartbeat-job-capacity-vectors.json` succeeds: byte-identical. `go test ./api/runner/v1` passes. Mutation: dropping `|| host.MemorySource == MemoryUnreadable` fails `TestUnreadableMemoryAdmitsOneJobLimitedByMinimum` (with a running job the slot count came from memory).
- Changed existing tests: legitimate. `TestReadHostRefusesAnUnreadableMeminfo` became `TestReadHostMarksAMalformedMeminfoWithoutSysinfoAsUnreadable` because D19 makes malformed meminfo a fallback, not an error; it now asserts the source and zero memory, which is stricter. `TestRunExecutesCompleteConfiguredPreflight` goes from 16 to 17 checks and its order string grows from `... disk-space` to `... disk-space clock host-memory`, which also pins the new check's position. Neither was weakened.
- Updater unit: unchanged (no diff). `grep` finds no `meminfo`, `Sysinfo`, `hostcapacity` or `internal/capability` use in `internal/updater` or `cmd/meltora-runner-updater`. Keeping `ProcSubset=pid` there keeps it tighter, and the justification holds.
- Secrets and paths: the new lines name only `install.sh`, `/etc/systemd/system/meltora-runner.service` (matches `SYSTEMD_DIR` in `packaging/install.sh:156` and `:1565`) and the systemctl commands. No secret, token or state content is printed; an invalid record yields "holds an unknown memory source" without echoing the content.
- Tests are non-vacuous. Overlay mutations: no `Sysinfo` in `SystemReader` fails `TestSystemSysinfoMatchesThisHostsMeminfo`; removing `d.noteHostMemorySourceLocked(...)` fails `TestUnreadableHostMemoryAdmitsOneJobAndIsRecorded` (no record); the two mutations above fail their tests.

### Findings

- D19-F1 (P2-REQ-20, required, security). Evidence: `ReadRecordedMemorySource` (`internal/hostcapacity/memory_source_record.go:26-36`) uses `readControlFile`, which is plain `os.Open` (`host.go:113-127`). That helper was written for `/proc` and cgroup files, not for a state-dir file. The state dir is owned and writable by `User=meltora-runner`, while `meltora-runner status` and `doctor` run as root through `sudo`. A probe overlay test (`go test -overlay`, scratchpad) showed: (1) a symlink at `host-memory-source` is followed (`source="sysinfo" err=<nil>` from a file outside the state dir), and (2) a FIFO at that path blocks `ReadRecordedMemorySource` (still blocked after 2 s), so a compromised service account can hang root's `status` and `doctor`. The rest of the state-dir reads in these commands use the no-follow, regular-file readers (`remoteconfig.LoadLocal` through `safeio.ReadRegularFile(..., 0o077)`, `loadRunnerID` through `safeio.OpenRegular`). Required fix: read the record with `safeio.ReadRegularFile(filepath.Join(stateDir, MemorySourceFileName), <small limit such as 64>, 0o077)` (or `safeio.OpenRegular`), and add tests in `memory_source_record_test.go` that a symlinked record and a FIFO (`syscall.Mkfifo`, linux build tag or skip elsewhere) are refused without blocking (bounded by a timeout).
- D19-N1 (not blocking, recommended with F1). `hostMemoryCheck` treats every record read error as "no record yet" and probes locally. After F1, a refused record (symlink, wrong mode) or a permission error for a non-root doctor would show "this command reads memory from /proc/meminfo" (OK), which hides that the runner's record could not be read. Suggest: probe locally only for `errors.Is(err, fs.ErrNotExist)`; otherwise Warn "cannot read the runner's host-memory record: ...". `status` can stay silent.
- D19-N2 (not blocking). The record is refreshed only on the first capacity computation, which is the first heartbeat. After the owner fixes the unit and restarts, `status` and `doctor` keep the old fallback line until the runner reaches the control plane. Calling `noteHostMemorySourceLocked` once at daemon start (or deleting the record at start) would remove that window. The open-risks note already covers a stopped runner.
- D19-N3 (not blocking). `TestSystemSysinfoMatchesThisHostsMeminfo` assumes `/proc/meminfo` and `sysinfo(2)` describe the same memory. On a CI runner with a virtualised `/proc/meminfo` (LXCFS), `MemTotal` differs from `totalram` and the test fails although the code is right. Consider skipping when they differ by more than a page or asserting only `0 < total` and `available <= total`.

### Commands and results (2026-12-02, linux/amd64)

- `gofmt -l internal api cmd`: no output.
- `go vet ./...` and `GOOS=darwin GOARCH=arm64 go vet ./...`: clean.
- `GOOS=darwin GOARCH=arm64 go build ./...`: ok. Extra: `GOOS=linux GOARCH=arm64 go build ./...` and `GOOS=linux GOARCH=386 go build ./internal/hostcapacity`: ok.
- `go test -race -count=1 ./internal/hostcapacity ./internal/capability ./internal/doctor ./internal/updater ./api/runner/v1`: 678 passed in 5 packages.
- `go test -race -count=1 ./cmd/...`: 410 passed in 5 packages.
- `go test -race -count=1 -v -run 'HostMemory|Heartbeat|JobSlots|Capacity|Admission|Advertised|FirstJob|NoLongerFits|Reservation|ControlClient' ./internal/daemon`: ok, 33 top-level tests pass. I did not run the whole daemon package (memory).
- `sh packaging/tests/systemd_test.sh`: "systemd boundary tests passed".
- `git diff --quiet HEAD -- api/runner/v1/testdata/heartbeat-job-capacity-vectors.json`: exit 0 (byte-identical).
- Overlay mutations (`go test -overlay`): `Compute` without the unreadable term, `unit := 1`, `SystemReader` without `Sysinfo`, and the daemon without `noteHostMemorySourceLocked` each fail their target tests. The overlay probe confirmed D19-F1 (symlink followed, FIFO blocks).
- Not checked live: a production host with the old unit and one with the reinstalled unit (as the implementation record says).

## D19 repair 1

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. One directed repair pass for D19-F1, D19-N1 and D19-N2, test-first. Uncommitted on top of `90e6e6f`, together with the rest of the D19 change.

### Changes

- D19-F1: `ReadRecordedMemorySource` (`internal/hostcapacity/memory_source_record.go`) now reads the record with `safeio.ReadRegularFile(filepath.Join(stateDir, MemorySourceFileName), maxMemorySourceRecordBytes, 0o077)`, with `maxMemorySourceRecordBytes = 64`. This is the same reader that `remoteconfig.LoadLocal` uses. It does not follow a symlink, it refuses a non-regular file (a FIFO) after `Lstat`, before it opens anything, and it refuses any group or world permission bit and anything over 64 bytes. A missing record still returns an error that matches `fs.ErrNotExist`. `readControlFile` is still used for `/proc` and cgroup files only.
- D19-N1: `hostMemoryCheck` (`internal/doctor/host_memory_check.go`) probes memory in its own process only when `errors.Is(err, fs.ErrNotExist)`. Any other record error (refused symlink, wrong mode, FIFO, unknown value, permission denied) returns Warn with "the recorded host memory source could not be read safely: <error>". The error text names only the file or directory and the reason, never the record's content. `status` stays silent on a record error, as the review allows.
- D19-N2: new `(*Daemon).recordHostMemorySourceAtStart` (`internal/daemon/job_admission.go`). It takes `jobMu`, reads the host through the same path as capacity, and calls `noteHostMemorySourceLocked`. The read and its error fallback (`unreadable`) moved into `readJobHostLocked`, which `jobCapacityForPolicyLocked` also uses, so the start record and the heartbeat record use the same logic. `Run` (`internal/daemon/daemon.go`) calls it right after `applyAgentPackRevocations`, before startup rotation and before the control plane connection. After a restart, `status` and `doctor` show the new source without waiting for the first heartbeat. Because `d.hostMemorySource` starts empty, the start write always replaces a stale record from the previous run.
- Test fixture: the package `TestMain` in `internal/daemon/job_registry_testing_test.go` replaced the system host reader with a `Host` that had no `MemorySource`, which `hostcapacity.ReadHost` never returns. It now sets `MemorySource: MemoryFromMeminfo`, so the start path can be tested through `daemon.Run`.
- D19-N3: left unchanged on purpose. Accepted as a known CI caveat: on a runner whose `/proc/meminfo` is virtualised (LXCFS), `TestSystemSysinfoMatchesThisHostsMeminfo` can fail although the code is right. The fix is to skip that test there.

### Tests added

- `internal/hostcapacity/memory_source_record_test.go`: `TestRecordedMemorySourceRefusesASymlinkedRecord` (a symlink to a valid record outside the state dir is refused, and the error is not `ErrNotExist`), `TestRecordedMemorySourceRefusesAGroupOrWorldWritableRecord` (modes 0620, 0602, 0640, 0604), and `TestRecordedMemorySourceReadsAValidOwnerOnlyRecord` (0600 `sysinfo`). The oversize case now uses a valid value padded past `maxMemorySourceRecordBytes`, which pins the 64-byte limit.
- `internal/hostcapacity/memory_source_record_linux_test.go` (`//go:build linux`): `TestRecordedMemorySourceRefusesAFIFOWithoutBlocking` runs `syscall.Mkfifo` and reads in a goroutine with a 2 s timeout.
- `internal/doctor/host_memory_check_test.go`: `TestHostMemoryCheckWarnsWhenTheRecordIsRefused` (symlink, group writable, unknown value) and `TestHostMemoryCheckWarnsWhenTheRecordIsNotPermitted` (state dir chmod 0, skipped as root). Each one asserts Warn with the plain message, that the detail does not claim a meminfo read, and that the local probe is never called. The existing `TestHostMemoryCheckProbesLocallyBeforeTheRunnerHasRecorded` covers the missing-record path.
- `internal/daemon/host_memory_source_test.go`: `TestDaemonStartRecordsTheHostMemorySourceBeforeAnyHeartbeat` (sysinfo, meminfo, reader error gives unreadable; each starts from a stale `unreadable` record).
- `internal/daemon/host_memory_source_startup_test.go`: `TestDaemonRunRecordsTheHostMemorySourceWithoutReachingTheControlPlane`. It enrolls against a mock control plane, closes that control plane, runs `daemon.Run`, waits for a readable record, and asserts that there was no hello. So the record comes from start, not from a heartbeat.

### Red first and mutation checks

- Before the fix: the symlink test read `"sysinfo"` with a nil error, the FIFO test timed out ("reading a FIFO record blocked"), and the mode test read `"meminfo"` from a 0620 record. All four doctor refusal cases probed locally and returned OK "this command reads memory from /proc/meminfo". `go vet ./internal/daemon` failed with `d.recordHostMemorySourceAtStart undefined`. The `Run` test timed out without a record.
- Overlay mutation (`go test -overlay`, scratchpad copy): with the `d.recordHostMemorySourceAtStart()` line removed from `Run`, `TestDaemonRunRecordsTheHostMemorySourceWithoutReachingTheControlPlane` fails (timed out waiting for the record).

### Commands and results (2026-12-02, linux/amd64)

- `gofmt -l internal api cmd`: no output.
- `go vet ./...` and `GOOS=darwin GOARCH=arm64 go vet ./...`: clean.
- `GOOS=darwin GOARCH=arm64 go build ./...`: ok.
- `go test -race -count=1 ./internal/hostcapacity ./internal/capability ./internal/doctor`: 286 passed in 3 packages.
- `go test -race -count=1 ./cmd/...`: 410 passed in 5 packages.
- `go test -race -count=10 -run RecordedMemorySource ./internal/hostcapacity`: 60 passed. `go test -race -count=5 -run HostMemoryCheck ./internal/doctor`: 55 passed. No flakes.
- `go test -race -count=1 -timeout 25m ./internal/daemon`: ok in 361 s. 1198 top-level tests passed, 7 were skipped and none failed (counted from the `-json` report in the session scratchpad).
- `sh packaging/tests/systemd_test.sh`: "systemd boundary tests passed".

### Changed paths in this repair

- `internal/hostcapacity/memory_source_record.go`, `internal/hostcapacity/memory_source_record_test.go`, `internal/hostcapacity/memory_source_record_linux_test.go` (new).
- `internal/doctor/host_memory_check.go`, `internal/doctor/host_memory_check_test.go`.
- `internal/daemon/job_admission.go`, `internal/daemon/daemon.go`, `internal/daemon/host_memory_source_test.go`, `internal/daemon/host_memory_source_startup_test.go` (new), `internal/daemon/job_registry_testing_test.go`.
- This record (Control status, this section).

### Requirement status after repair

| ID | Status | Evidence |
|---|---|---|
| P2-REQ-20 | review_ready | D19-F1 fixed and tested (symlink, FIFO, mode, valid record). D19-N1 and D19-N2 done. D19-N3 accepted as a known CI caveat. The live checks on a production host are still not done (see the implementation record). |

## Re-review (D19, repair 1)

Second fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-02. I reviewed the whole uncommitted D19 change (`git diff HEAD` plus the 15 untracked files on top of `90e6e6f`) against D19, P2-REQ-20, the first review and this repair, from the source, the tests and my own probes, not from the implementer's summary. I edited no source file; probes and mutations ran through `go test -overlay` from the session scratchpad, and `git status` afterwards lists the same 14 modified and 15 untracked paths as before.

### Verdict

`verified (D19 runner)`. D19-F1 is resolved, D19-N1 and D19-N2 are done, and the rest of D19 has not regressed. One new non-blocking finding (D19-RR-N1, a TOCTOU in the shared `safeio.ReadRegularFile` that already affects other state-dir reads). Live checks on a production host stay out of scope and are pending.

### Requirement status

| ID | Status | Evidence |
|---|---|---|
| P2-REQ-20 | implemented (live host checks pending, scheduled separately) | (a) Unit: `git diff HEAD -- packaging/` removes only `ProcSubset=pid` from `meltora-runner.service`; `ProtectProc=invisible` stays; `systemd_test.sh` asserts `ProtectProc invisible` and refuses `^ProcSubset=`. `meltora-runner-updater.service` and `api/` have no diff (`git diff --quiet HEAD -- api packaging/systemd/meltora-runner-updater.service` exit 0), so the wire vectors are byte-identical. (b) `Reader.ReadMemory` (`internal/hostcapacity/memory.go`) meminfo, then `Sysinfo` scaled by `mem_unit`, then `unreadable`; `ReadHost` (`host.go:36-52`) always sets the source and clamps available by `memory.max - memory.current` for both sources. (c) Unreadable gives one slot `minimum` (`admission.go`; daemon `TestUnreadableHostMemoryAdmitsOneJobAndIsRecorded` passes). Doctor and status lines as before. (d) Record safety (D19-F1), doctor error handling (D19-N1) and start-time record (D19-N2): see below. darwin vet and build are clean. |

### D19-F1 (resolved)

`ReadRecordedMemorySource` (`internal/hostcapacity/memory_source_record.go:28-38`) now uses `safeio.ReadRegularFile(filepath.Join(stateDir, MemorySourceFileName), 64, 0o077)`: `os.OpenRoot` on the state dir, `Lstat` of the name (no follow), refuses non-regular, symlink, any group or world bit and size above 64 before opening, then re-checks `SameFile` and regular mode after open and reads at most 65 bytes. My own overlay probe (`zz_probe_test.go`, scratchpad) gave:

- directory at the record path: refused; symlink to a directory: refused; FIFO: refused without blocking (also the repair's test).
- hardlink to a 0600 `sysinfo` file elsewhere: read as `sysinfo`. Acceptable: the service account can only hardlink files it may already link (with `fs.protected_hardlinks=1`, files it owns or can read and write), and the content never leaves the process except as one of three known words; an unknown value gives "holds an unknown memory source" without echoing the content (probe with a marker string: no leak).
- 65 bytes: "file exceeds size limit"; 64-byte valid record: accepted; sparse 1 TiB file: refused by `Lstat` size, nothing read.
- missing parent directory: error wraps `ENOENT` with `%w`, so `errors.Is(err, fs.ErrNotExist)` holds and doctor probes locally ("this command"), which is correct when there is no state dir.
- state dir itself a symlink: followed (`os.OpenRoot`). Same as every other state-dir reader (`remoteconfig.LoadLocal`, `gateway_discovery.go`); the state dir path is root-owned configuration and the worst case reveals only whether a ≤64-byte owner-only file holds one of three words. Not a finding.
- mode 0700 accepted (only group and world bits are forbidden), consistent with the other state-dir readers.

### D19-N1 (done)

`hostMemoryCheck` (`internal/doctor/host_memory_check.go:10-25`) probes locally only for `errors.Is(err, fs.ErrNotExist)`. Any other error returns Warn "the recorded host memory source could not be read safely: <err>". The error text comes from `safeio` (fixed phrases plus the path) or the "unknown memory source" phrase, never the record content. Tests: `TestHostMemoryCheckWarnsWhenTheRecordIsRefused` (symlink, group writable, unknown value, with a probe that fails the test if called), `TestHostMemoryCheckWarnsWhenTheRecordIsNotPermitted`, `TestHostMemoryCheckProbesLocallyBeforeTheRunnerHasRecorded`. `status` stays silent on a record error (`status_host_memory.go`), as allowed.

### D19-N2 (done) and lock discipline

`Run` (`internal/daemon/daemon.go:527`) calls `recordHostMemorySourceAtStart` after `applyAgentPackRevocations` and before `startupRotation` and the control-plane client, so no heartbeat or command goroutine exists yet. It takes `jobMu` and goes through `readJobHostLocked`, the same path `jobCapacityForPolicyLocked` uses. Every caller of that path holds `jobMu`: `heartbeatPayload` (`daemon.go:935-944`), `startJob` through `admitsStartJobLocked` (`job.go:191-196`), the work-intake proposal (`work_intake_proposal_command.go:102-103`) and the agent config scan (`agent_config_scan_command.go:102-110`). `d.hostMemorySource` is read and written only inside `noteHostMemorySourceLocked`, so the field and the file write are serialised; the atomic rename also means a concurrent `status` reader sees the old or the new file, never a partial one. Because the field starts empty, the first note always rewrites a stale record (`TestDaemonStartRecordsTheHostMemorySourceBeforeAnyHeartbeat` starts each case from a stale `unreadable` record). A failed write at start leaves the stale record and is not retried; already accepted in the first review.

### Daemon TestMain fixture

`job_registry_testing_test.go` now returns `MemorySource: MemoryFromMeminfo` with the same memory and CPU numbers. `ReadHost` can no longer return an empty source (every path sets it, and it never returns an error), so the old fixture modelled an impossible host and silently skipped `noteHostMemorySourceLocked`. The change adds a record write to every daemon test and relaxes no assertion; the full package passes with it. It hides no regression.

### Tests are not vacuous (overlay mutations, scratchpad `d19r`)

- record read back to `readControlFile`: FIFO, symlink, mode and unknown-value tests fail.
- forbidden permissions `0o077` → `0`: `TestRecordedMemorySourceRefusesAGroupOrWorldWritableRecord` fails.
- doctor probes on every error: `TestHostMemoryCheckWarnsWhenTheRecordIsRefused` and `...IsNotPermitted` fail. Doctor warns on `ErrNotExist` too: `TestHostMemoryCheckProbesLocallyBeforeTheRunnerHasRecorded` fails.
- `Run` without `recordHostMemorySourceAtStart`: `TestDaemonRunRecordsTheHostMemorySourceWithoutReachingTheControlPlane` fails.
- `noteHostMemorySourceLocked` skipping a meminfo write (stale record kept): `TestDaemonStartRecords.../meminfo`, `TestHeartbeatRecordsTheHostMemorySourceForDoctorAndStatus` and the `Run` test fail.

### Findings

- D19-RR-N1 (not blocking, follow-up in `internal/safeio`). `safeio.ReadRegularFile` checks the type with `Lstat` and then calls `root.Open(base)` without `O_NONBLOCK`. A writer of the directory can swap a regular file for a FIFO between the two calls, and the open then blocks until a writer appears. My race probe (one goroutine renaming a regular file and a FIFO over the record in a loop) blocked the reader within about 700 attempts (about one second). The state-dir owner (`meltora-runner`) can therefore still hang root's `status` or `doctor`, which Ctrl-C ends. This is not new with D19: `status` already reads `remoteconfig.LoadLocal` (`status_claude_login.go:42`) and `gateway_discovery.go:47` from the same directory through the same function, so the record adds no new exposure, and the first review prescribed this reader. Fix once for all callers: open with `O_RDONLY|O_NONBLOCK|O_NOFOLLOW` (`root.OpenFile`) and keep the existing post-open `SameFile` and regular-mode check, plus a race test.
- D19-N3: still open by design (accepted CI caveat). Not blocking.
- Minor: the doctor refusal tests do not assert that the record's content is absent from the detail; the code does not echo it (my probe confirms), so this is only a missing assertion.

### Commands and results (2026-12-02, linux/amd64)

- `gofmt -l internal api cmd`: no output.
- `go vet ./...` and `GOOS=darwin GOARCH=arm64 go vet ./...`: clean. `GOOS=darwin GOARCH=arm64 go build ./...`: ok.
- `go test -race -count=1 ./internal/hostcapacity ./internal/capability ./internal/doctor ./api/runner/v1 ./cmd/...`: 954 passed in 9 packages.
- `go test -race -count=1 -timeout 25m -json ./internal/daemon`: ok in 447 s; 1198 top-level tests passed, 7 skipped, 0 failed.
- `sh packaging/tests/systemd_test.sh`: "systemd boundary tests passed".
- `git diff --quiet HEAD -- api packaging/systemd/meltora-runner-updater.service`: exit 0.
- Overlay probes and mutations as listed above; all mutants killed.
- Not checked: live behaviour on a production host with the old unit and with the reinstalled unit (scheduled separately).

## Q7: work intake with a subscription login (D17 follow-up)

| Field | Value |
|---|---|
| Status | `done` (runner, 2026-12-03, uncommitted), verified by a third fresh reviewer after `planner_takeover`; see "Review (Q7 planner takeover)". Repair 1 had failed re-review on Q7-F2 (`docs/security.md`); the coordinating planner fixed Q7-F2, Q7-N6 and Q7-N7 itself, see "Q7 planner takeover". Remaining: L-Q7 live check with the owner (out of scope); non-blocking Q7-N2 to N5, N8, N9. |
| Kind | follow-up change to D17, one small runner commit after Part 1 |
| Risk | critical. It changes which credential reaches the work-intake container and removes `--bare`, the flag that today keeps all host and repository customisation out of that call. A defect could leak the owner's long-lived login, write it back to the host, or let hooks, plugins or CLAUDE.md run inside intake. |
| Complexity | standard. Four packages (`provider`, `isolation`, `daemon`, `doctor`) and docs. No wire change, no app change. |
| Planner | Opus 5.5 (`claude-opus-5-5`), develop-planner, 2026-12-03 |
| Implementer / reviewer | Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-03. Reviewer: fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-03, changes_requested. Re-reviewer: a second fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-03, changes_requested. Takeover reviewer: a third fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-03, verified (`done`). |
| Repair attempt | 1 (2026-12-03, Q7-F1 and Q7-N1) |
| Baseline | app-runner `feat/setup-token-parallel` at `34145c8` (v0.5.3 changelog), clean, unpushed. |
| Product sources | App `PRODUCT.md` lines 85-93 (Claude subscriptions on self-hosted runners). D11 and D17 in this record. Parent: [runner-api-key-credentials.md](runner-api-key-credentials.md) line 29, which excluded "work-intake generation with an API key". |

### Outcome

A runner signed in with a long-lived Claude login (Part 1, `configure --sign-in`) can draft work-intake proposals with Claude. The call stays as closed as it is today: no tools, no MCP servers, no session file, and no hooks, plugins, skills, slash commands, CLAUDE.md, auto-memory or settings from the host or the job image's user. The login is copied into a throw-away home for the run. It is never written back and never appears in a log, an argument or an environment variable. `doctor` stops warning on such a runner and says which login intake uses.

### Current behaviour (evidence, verified in code at `34145c8`)

- Intake runs only under Docker isolation with `job_network: restricted` and a hardened Docker daemon. Otherwise `Generate` returns a retryable pre-start failure (`internal/daemon/work_intake_proposal_generation.go:105-111`). It always uses the direct process supervisor (`internal/daemon/daemon.go:440-447`), so the prompt stays on stdin.
- The Claude argv is fixed: `-p --input-format text --output-format json --json-schema <schema> --tools "" --bare --no-session-persistence --model <m> --mcp-config <config>/claude-empty-mcp.json --strict-mcp-config` (`internal/provider/provider.go:379-404`, `--bare` at `:397`).
- `spec.Env` is `allowedEnvironment()` (`provider.go:406-421`). That is the environment of the `docker` client process only. The container receives only what `provider.ContainerEnvironment` keeps (`provider.go:427-447`) and what `isolation.Docker.Wrap` accepts (`internal/isolation/isolation.go:217-229`, key pattern at `:247`).
- The order in `Generate` is:
  1. build the spec (`:147`);
  2. compare the execution-config digest with the one the app echoes (`:158-161`);
  3. `claudeLogins.beforeStart` (`:162-164`);
  4. `isolation.PrepareHome` (`:165-175`), which is `PrepareHomeWithLogin` without the sync fields (`internal/isolation/home.go:30-33`).
- So intake already gets a per-run home under `<state>/job-homes/home-*` (0700). It holds `.claude/.credentials.json`, narrowed to `claudeAiOauth` by `claudelogin.JobCredentials`, plus a copy of `.claude.json` when present (`home.go:52-65`, `:164-186`).
  - The home is mounted read-write at `/home/runner` with `HOME=/home/runner` (`isolation.go:186-188`). The host config dir is never mounted.
  - No login sync is registered for intake, and nothing is copied back.
  - `CleanupHome` removes the home on return (`generation.go:175`).
- `--bare` (help text `internal/provider/testdata/claude-help-2.1.326.txt:40-59`) means Anthropic auth is "strictly ANTHROPIC_API_KEY or apiKeyHelper via --settings (OAuth and keychain are never read)". So the copied OAuth login is ignored.
- **Finding: an API key does not reach intake either.**
  - The intake isolation policy has no `ForwardedSecretNames` (`work_intake_proposal_execution_config.go:188-200`; compare build jobs at `internal/daemon/job.go:600`).
  - `ContainerEnvironment` drops `ANTHROPIC_API_KEY`.
  - No `--settings` with `apiKeyHelper` is passed, and the spec sets no `ProviderEnvironment`.
  - The API-key slice excluded intake explicitly (runner-api-key-credentials.md line 29).

  So Claude work intake cannot authenticate on any runner today. This is inferred from code; there is no live counter-evidence. The doctor text added for D17, "work intake runs Claude with --bare, which needs an API key" (`internal/doctor/claude_login_check.go:50-55`), is therefore misleading: an API key would not help. Codex and OpenCode intake are not affected.
- `docs/configuration.md:579-586` already says that "provider jobs and proposal consultations run as the same account that capability detection reports as signed in". With `--bare` that is false for Claude. This change makes it true for a long-lived login.
- The runner advertises an execution-config digest in its capability (`daemon.go:741-755`). It hashes the provider argv, the container environment and the Docker argv (`work_intake_proposal_execution_config.go:82-186`). Any argv or environment change changes the digest. The app only echoes it, so no app change is needed.
- Claude CLI contract:
  - every option the runner passes must be in `claudeRequiredCLIOptions` (`internal/provider/cli_options.go:13-18`);
  - a test builds every spec and requires equality (`cli_options_test.go:70-82`);
  - `start` and doctor refuse an image whose help lacks one (`internal/daemon/provider_cli_gate.go:62`, `internal/doctor/provider_cli_check.go:74-75`).

### What `--bare` protected, and the replacement for each

Sources:

- the 2.1.326 help fixture;
- flag presence in all three fixtures: 2.1.221, 2.1.299 and 2.1.326 all declare `--safe-mode`, `--disable-slash-commands` and `--setting-sources`;
- environment names found with `grep -a` in the 2.1.299 job image binary (`local/our-runner-job:e2e-611eaa7`) and in a local 2.1.335 binary.

The 2.1.326 binary itself was not available, so its matching behaviour is inferred and is part of L-Q7.

| `--bare` effect | Needed for intake? | Replacement in long-lived mode | Confidence |
|---|---|---|---|
| Hooks from settings and installed plugins | Must stay off | `--setting-sources ""` (no user, project or local settings) and `--safe-mode` ("hooks ... disabled"). The home holds no settings file. | help text: confirmed; combined effect: inferred |
| Plugins, plugin sync | Must stay off | `--safe-mode` ("installed plugins ... disabled"). No `--plugin-dir`. Fresh home with no `plugins/`. | help: confirmed |
| CLAUDE.md auto-discovery | Must stay off | `--safe-mode` (lists CLAUDE.md) and `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1`. In 2.1.335 the loader returns `[]` when that is set, before reading managed, user or project files. The workspace is a new empty directory, and the home has no CLAUDE.md. | 2.1.335 code: confirmed; 2.1.326: inferred |
| Auto-memory | Must stay off | `--safe-mode` (the 2.1.335 auto-memory switch returns "off" in safe mode) and `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`; `--no-session-persistence` | 2.1.335 code: confirmed; 2.1.326: inferred |
| Skills and slash commands | Must stay off | `--disable-slash-commands` ("Disable all skills and commands") and `--safe-mode` (skills, custom commands and agents) | help: confirmed |
| User settings | Must stay off | `--setting-sources ""`, and no `--settings` argument at all. Managed (policy) settings in the job image still apply, exactly as under `--bare`. | help: confirmed |
| MCP servers | Must stay off | Unchanged: empty `--mcp-config` with `--strict-mcp-config`. `--safe-mode` also disables MCP. | confirmed |
| Tool calls | Must stay off | Unchanged: `--tools ""` (no built-in tools). No `--allowedTools`, no `--permission-mode`. | confirmed |
| Background prefetches, telemetry, auto-update | Should stay off (restricted egress would only delay them) | `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` | name present in 2.1.299 and 2.1.335; exact scope inferred |
| Keychain reads | No keychain in the Linux container | Nothing needed | confirmed |
| LSP, attribution | No tools, no commits | Nothing needed (`--tools ""`) | inferred |
| OAuth never read | This is the part to drop | Removed: `--bare` is not passed and `CLAUDE_CODE_SIMPLE` is not set | confirmed (2.1.335 treats `CLAUDE_CODE_SIMPLE` as `--bare`) |

Flags considered and not used:

- `--exclude-dynamic-system-prompt-sections`. It only moves the cwd, environment and git status into the first user message for cache reuse. It does not remove them, so it is not an isolation control.
- `--restricted`. It removes command-running tools and ignores user, project and local settings. With `--tools ""` and `--setting-sources ""` it adds nothing, and fewer interacting modes are easier to verify live.
- `--system-prompt`: see open decision Q7-O3.
- `--settings` with `disableAllHooks`. `--setting-sources ""` and `--safe-mode` already cover hooks. A settings file would add a file to the digest and a second hook control to keep in step.

### Design

- **Mode, and how the provider learns it.** `provider.PromptOnlyParams` gains `ClaudeLogin PromptOnlyClaudeLogin`, a string type with two values:
  - `""`, the zero value: the argv exactly as today, with `--bare`;
  - `PromptOnlyClaudeLoginLongLived` (`"long_lived"`): the argv without `--bare`, with the replacements.

  The zero value is the old, more closed call, so a caller that forgets the field fails closed. Codex and OpenCode ignore the field. The provider never reads files to decide; the daemon decides and passes the value.
- **When `--bare` is dropped.** Only when the configured Claude login is a file login that meets all of these:
  - the file is `CLAUDE_CONFIG_DIR` from `cfg.AgentEnvironment("claude")`, else `~/.claude`;
  - its `claudeAiOauth` has no `refreshToken`;
  - it passes `claudelogin.LongLivedReady(login, now)`: access token present, `expiresAt` after now, `scopes` contains `user:inference`.

  In every other case `--bare` stays:
  - no file login, a keychain login or an unparsable file;
  - an expired or scope-less long-lived login;
  - an approach-A (refreshing) login (decision Q7-O1);
  - an API-key-only runner (decision Q7-O2).

  A configured API key does not change the choice: the file login is the only credential that can reach intake.
- **One read decides and copies.** New `isolation.PrepareWorkIntakeHome(stateDir, requestID, attemptID, provider string, environment []string, now time.Time) (WorkIntakeHome, error)` with `WorkIntakeHome{Path string; LongLived bool}`. The daemon converts `LongLived` to the provider value, so `isolation` does not import `provider`.
  - For `claude` it reads the configured `.credentials.json` once with `readPrivateCredential`: a regular file, not a symlink, no group or other bits, at most 1 MiB. Then it parses the file.
  - Long-lived and ready:
    - it creates `<state>/job-homes/home-*` (0700);
    - it writes only `.claude/.credentials.json` (directory 0700, file 0600), containing `claudelogin.JobCredentials(bytes)` (the `claudeAiOauth` object only);
    - it does not copy `.claude.json`, settings, CLAUDE.md, plugins, projects or anything else from the host config dir;
    - it returns `LongLived: true`.
  - Otherwise it calls the existing `PrepareHome` unchanged and returns `LongLived: false`.
  - For other providers it calls `PrepareHome` unchanged.
  - Errors carry fixed text and paths only, never file content.
- **New order in `Generate`** (claude adapter):
  1. `claudeLogins.beforeStart` (a no-op for a long-lived login, P1-REQ-07);
  2. `PrepareWorkIntakeHome`;
  3. `BuildPromptOnlySpec` with `ClaudeLogin` from the home;
  4. the digest comparison;
  5. wrap and start, as today.

  The home is removed on every return path once it exists, as today. The intake path never calls `PrepareHomeWithLogin`, never registers a `claudeLoginSync` job and never runs an exchange or merge, so the copy can never be written back. The host config dir is never mounted.
- **Advertised digest.** `ModelExecutionConfigDigest` decides the mode with the same predicate, from `isolation.HostClaudeLogin` plus `now`, and builds the spec with it. It creates no home.
  - If the login changes kind between the capability and the run (for example, it expires), the digests differ. The run then ends with the existing retryable `provider_unavailable` pre-start failure, before any container starts.
  - The capability is re-collected on reconnect, on configuration fetch and daily (Part 1), so this heals on its own.
  - A `now func() time.Time` field on the generator (default `time.Now`) makes this testable.
- **Argv in long-lived mode**, in this order: `-p --input-format text --output-format json --json-schema <schema> --tools "" --safe-mode --setting-sources "" --disable-slash-commands --no-session-persistence --model <m> --mcp-config <config>/claude-empty-mcp.json --strict-mcp-config`. The argv for the `""` mode is byte-for-byte today's.
- **Environment in long-lived mode.**
  - `spec.Env` is `allowedEnvironment()` plus `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`, `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` and `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1`.
  - These three names are added to the allowlist of `provider.ContainerEnvironment` and to `isolation.containerEnvironmentKey`. They, and only they, reach the container as `-e`.
  - None of these is ever forwarded, even when set in the runner's own environment: `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN`, `CLAUDE_CONFIG_DIR`, `CLAUDE_CODE_SIMPLE`.
  - Build and plan specs never put the three names in `spec.Env`, so their container environment is unchanged.
- **CLI contract.** `claudeRequiredCLIOptions` gains `--disable-slash-commands` and `--safe-mode` (sorted) and keeps `--bare`. The all-specs test builds both prompt-only modes.
- **Doctor `claude-work-intake`.** This replaces the D17 interim texts.
  - The row is shown whenever the runner uses Claude (`usesClaude`) and the login status was read without error, whatever the API-key setting.
  - Rows, first match wins (`<hint>` is `signInHint(opts)`):
    1. Intake is off, or the intake adapter is not `claude`: Skip, "work intake with Claude is off".
    2. File login, no refresh token, `user:inference`, expires after now: OK, "work intake uses the long-lived Claude login".
    3. File login, no refresh token, expired or without `user:inference`: Fail, "work intake cannot sign in: the long-lived Claude login has ended or lacks user:inference; renew it with: <hint>".
    4. File login with a refresh token (approach A): Warn, "work intake does not use a refreshing Claude login; switch to a long-lived login with: <hint>".
    5. No file login, or a keychain login, with or without an API key: Warn, "work intake with Claude needs a long-lived Claude login; an API key is not passed to work intake; sign in with: <hint>".
  - A status read error gives no intake row; the `claude-login-sync` row already reports it.
  - Codex runners without Claude intake get no row.

### Acceptance (Q7)

| ID | Requirement and observable scenario | Verification |
|---|---|---|
| Q7-REQ-01 | Argv per mode. With `ClaudeLogin` zero, the Claude prompt-only argv equals today's exactly (golden slice, includes `--bare`). With `long_lived`, it equals the long-lived argv in Design exactly: no `--bare`; `--tools` once, followed by `""`; `--setting-sources` once, followed by `""`; `--safe-mode` and `--disable-slash-commands` once each. None of these appear: `--settings`, `--plugin-dir`, `--add-dir`, `--allowedTools`, `--permission-mode`, `--resume`, `--continue`, `--agents`, `--system-prompt`, `--append-system-prompt`. The empty MCP file is still `{"mcpServers":{}}` (0600). Codex and OpenCode prompt-only argv are unchanged for both values. | unit, `internal/provider/prompt_only_test.go` |
| Q7-REQ-02 | Environment per mode. Long-lived: `spec.Env` contains each of the three `CLAUDE_CODE_DISABLE_*=1` entries once, and `ContainerEnvironment(spec.Env)` returns exactly those three. With `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN`, `CLAUDE_CONFIG_DIR` and `CLAUDE_CODE_SIMPLE` set in the test process (`t.Setenv`), none of them appears in the `ContainerEnvironment` output. Zero mode: `ContainerEnvironment(spec.Env)` is empty, as today. `Docker.Wrap` accepts the three names and still rejects any other `CLAUDE_CODE_*` name. Build and plan specs: the `ContainerEnvironment` output is unchanged, and the existing golden files pass unmodified. | unit, `internal/provider`, `internal/isolation` |
| Q7-REQ-03 | CLI contract. `RequiredCLIOptions()` is the old list plus `--disable-slash-commands` and `--safe-mode`, sorted and unique. The "options passed equal the contract" test builds both prompt-only modes. `MissingCLIOptions` is nil for the 2.1.299 and 2.1.326 fixtures, and still `{--permission-prompts, --restricted}` for 2.1.221. | unit, `internal/provider/cli_options_test.go` |
| Q7-REQ-04 | Mode decision, as a table test over the host login file. Each case runs with `CLAUDE_CONFIG_DIR` set and unset (`~/.claude`). Codex and OpenCode adapters never read the Claude file. Cases:<br>- long-lived and ready -> `long_lived`;<br>- `expiresAt` exactly now -> zero (boundary);<br>- `expiresAt` 1 ms after now -> `long_lived`;<br>- no `user:inference` -> zero;<br>- refresh token present (approach A) -> zero;<br>- no file -> zero;<br>- unparsable file -> error, no home, pre-start failure;<br>- a group-readable (0640) file or a symlink -> error, as today;<br>- API key configured plus a long-lived file -> `long_lived`. | unit, `internal/isolation`, `internal/daemon` |
| Q7-REQ-05 | Home contents and modes in long-lived mode. The host config dir is seeded with `.credentials.json` (containing `claudeAiOauth` plus an `mcpOAuth` member), `.claude.json`, `settings.json` with a hook, `CLAUDE.md`, `plugins/x/`, `projects/p/memory/m.md` and `skills/s/SKILL.md`. Then:<br>- the home is a 0700 directory under `<state>/job-homes/`;<br>- it contains exactly `.claude/` (0700) and `.claude/.credentials.json` (0600, regular, owned by the runner user);<br>- that file is valid JSON with exactly one top-level member, `claudeAiOauth`, equal to the host's `claudeAiOauth` object;<br>- a walk of the tree finds no other file.<br>Single read: replacing the host file after `PrepareWorkIntakeHome` returns changes neither the returned mode nor the copied bytes. Zero mode: the home equals what `PrepareHome` produces today. | unit, `internal/isolation` |
| Q7-REQ-06 | Container boundary, through `Generate` with a fake Docker probe, attestation, policy lease and supervisor. The started command is `docker`, and its args:<br>- mount only the execution root and the job home (`<home>:/home/runner:rw`);<br>- set `HOME=/home/runner`;<br>- include `--read-only`, `--log-driver none`, the attested network ID and the three `-e CLAUDE_CODE_DISABLE_*=1` entries;<br>- name none of the host config dir, `~/.claude`, `~/.claude.json` or `ANTHROPIC_API_KEY`.<br>The provider argv after the image is the long-lived argv. A non-Docker or non-restricted configuration still fails before start without reading the login. | unit, `internal/daemon` |
| Q7-REQ-07 | No write-back, and cleanup on every path. The paths are: success; provider exit with invalid output; a policy-lease failure that kills the process; a `supervisor.Start` error; a digest mismatch after the home exists. On each path:<br>- the host `.credentials.json` bytes, mode and mtime are unchanged;<br>- the job home no longer exists;<br>- no login-sync job is registered, and no exchange, merge or refresh runs.<br>A fake provider that rewrites `.claude/.credentials.json` in the job home during the run leaves the host file unchanged. | unit, `internal/daemon` |
| Q7-REQ-08 | No disclosure. The test uses a fake token: `sk-ant-oat01-` followed by test characters. On the success path and on each failure path in Q7-REQ-07, none of these contains the token or `sk-ant-`:<br>- the spec args and env;<br>- the Docker args;<br>- the digest descriptor material;<br>- every returned error string;<br>- the `workIntakeProposalGenerationResult`;<br>- the captured daemon log (`slog` to a buffer). | unit, `internal/daemon`, `internal/isolation` |
| Q7-REQ-09 | Execution-config digest. With a long-lived login, `ModelExecutionConfigDigest` equals the digest `Generate` computes for the run, so the run passes the comparison and starts. It differs from the digest with an approach-A login or with no login. When the login expires between the two (injected `now`), `Generate` returns `provider_unavailable` (retryable), does not start the supervisor and leaves no home. | unit, `internal/daemon` |
| Q7-REQ-10 | Doctor `claude-work-intake`. The tests cover:<br>- the exact status and text for rows 1 to 5 in Design;<br>- the long-lived boundary (expires exactly now -> row 3);<br>- the hint for packaged and non-packaged state dirs;<br>- row 5 both with and without `ClaudeAPIKey`;<br>- no row on a status read error;<br>- no row for a Codex runner without Claude intake.<br>The old texts "--bare" and "needs an API key" no longer appear in any doctor output. The `claude-login-sync` output is unchanged. | unit, `internal/doctor/claude_login_check_test.go` |
| Q7-REQ-11 | Docs.<br>- `docs/configuration.md` says that Claude work intake uses a long-lived login (copied into a per-run home, never written back), that intake does not use a refreshing login or an API key, and that the restricted egress policy must allow `api.anthropic.com`.<br>- `docs/security.md` names the flags that replace `--bare` for intake.<br>- `CHANGELOG.md` "Unreleased / v0.5.3" gains one Fixed line.<br>- No doc still says that intake needs an API key. | review |
| Q7-REQ-12 | Regression:<br>- build and plan Claude argv and settings are unchanged (`testdata/baseline-*.golden.json` pass unmodified);<br>- the Codex and OpenCode intake paths are unchanged;<br>- the existing intake tests pass (attestation, policy drift, output classification, cleanup). | unit, existing suites |

Dimensions that do not apply:

- UI, browser and accessibility: no app or page changes. Doctor output is plain words, with no meaning carried by colour.
- Persistence and migrations: none.
- The wire contract: unchanged. The digest stays an opaque string.

Permissions are covered by Q7-REQ-05 (file modes) and Q7-REQ-06 (the container user is non-root, unchanged).

### Scope and exclusions

- In scope: Q7-REQ-01 to 12, runner only, one commit after Part 1.
- Excluded:
  - A live run. L-Q7 (below) is done with the owner at the L1 to L6 sitting.
  - Forwarding an API key to intake (Q7-O2). It stays a follow-up from runner-api-key-credentials.md.
  - Intake with an approach-A login (Q7-O1).
  - Intake under direct isolation. Intake stays Docker-only.
  - Any app change.

### Implementation steps (test first for each)

1. `internal/provider`:
   - the `PromptOnlyClaudeLogin` type and field;
   - the long-lived argv and env (move the Claude prompt-only builder into `internal/provider/claude_prompt_only.go` if that keeps `provider.go` smaller);
   - the `ContainerEnvironment` allowlist;
   - `cli_options.go`.

   Write the tests for Q7-REQ-01 to 03 and 12 first.
2. `internal/isolation`: `containerEnvironmentKey`, and `work_intake_home.go` with `PrepareWorkIntakeHome`. Tests for Q7-REQ-04 (file cases) and 05.
3. `internal/daemon`: the mode in `ModelExecutionConfigDigest`, the new order in `Generate`, and the `now` field. Tests for Q7-REQ-04 (daemon cases) and 06 to 09.
4. `internal/doctor`: the new `claude-work-intake` rows. Update `TestClaudeWorkIntakeCheckSaysASubscriptionLoginNeedsAnAPIKey` to the new contract and rename it. Tests for Q7-REQ-10.
5. Docs and changelog (Q7-REQ-11).
6. Write the implementation notes, changed paths and evidence into a new "Q7 implementation record" section of this file. Set the Q7 status to `review_ready`, never `done`.

Owned files:

- `internal/provider`:
  - `provider.go`, `cli_options.go`;
  - `claude_prompt_only.go` (new, optional);
  - `prompt_only_test.go`, `cli_options_test.go`;
  - `claude_docker_sandbox_test.go`, only if a prompt-only assertion there needs the mode.
- `internal/isolation`:
  - `isolation.go`, `isolation_test.go`;
  - `work_intake_home.go` and `work_intake_home_test.go` (new).
- `internal/daemon`:
  - `work_intake_proposal_generation.go`, `work_intake_proposal_execution_config.go`;
  - `work_intake_proposal_generation_test.go`, or a new `work_intake_claude_login_test.go`.
- `internal/doctor`: `claude_login_check.go`, `claude_login_check_test.go`.
- Docs: `docs/configuration.md`, `docs/security.md`, `CHANGELOG.md`, and the Q7 sections of this record.

Nothing under `api/`, `packaging/` or the app.

### Verification commands

- `go test -race -count=1 ./internal/provider/... ./internal/isolation/... ./internal/doctor/... ./internal/claudelogin/...`
- `go test -race -count=1 -timeout 25m ./internal/daemon/ -run 'WorkIntake|ModelExecutionConfig|ProviderGeneration|Proposal|ClaudeLogin'`
- `go test -race -count=1 ./cmd/meltora-runner/ -run 'Doctor'`
- `go vet ./...` and `GOOS=darwin GOARCH=arm64 go vet ./...`
- `gofmt -l internal api cmd` prints nothing
- `go build ./...`
- `sh scripts/check.sh format vet`
- `fallow audit --format json --quiet --explain --gate-marker agent` before the commit
- Mutation checks for the reviewer. Each mutation must fail at least one Q7 test:
  - put `--bare` back in long-lived mode;
  - drop `--safe-mode`;
  - drop `--setting-sources ""`;
  - copy `.claude.json` into the intake home;
  - forward `CLAUDE_CONFIG_DIR`;
  - register a sync job for intake.

### Live check L-Q7 (owner approval; with the L1 to L6 sitting)

Setup: a runner with a long-lived login, `work_intake_proposal` enabled with Claude, Docker, `job_network: restricted` and the pinned image 2.1.326. Check that:

- One `questions` proposal and one `draft` proposal succeed.
- The structured output arrives with `--tools ""`, `--safe-mode` and `--json-schema` together. This was never verified live for Claude, because intake could not sign in.
- `--setting-sources ""` is accepted without `--restricted`.
- Seed the host config dir with a `settings.json` hook that writes a marker, a `CLAUDE.md` with a canary phrase, and a skill. No marker is written, the canary is not in the output, and no skill loads.
- The host `.credentials.json` is unchanged, and `journalctl` and `docker logs` show no `sk-ant-`.
- Startup takes at most a few seconds longer than a build job's model turn.
- Doctor shows `claude-work-intake` as OK.

### Open decisions (the planner's recommendation holds unless the owner says otherwise)

- Q7-O1. Approach-A (refreshing) login and intake.
  - Options:
    - (a) keep `--bare` and Warn in doctor (row 4). Intake stays unavailable until the owner signs in again, which D11 already asks for.
    - (b) drop `--bare` too, and copy only `accessToken`, `expiresAt` and `scopes` (no `refreshToken`), so the container cannot rotate the host's refresh token. This relies on `beforeStart` leaving at least 15 minutes on the access token.
    - (c) use `PrepareHomeWithLogin` with sync, like build jobs.
  - Recommendation: (a). It never puts a refreshing login near an unsynced container, and D11 retires approach A. (b) is the fallback if owners keep approach-A runners for a long time.
- Q7-O2. API key for intake.
  - Options:
    - (a) leave it out; doctor row 5 says that an API key is not passed to intake.
    - (b) forward `ANTHROPIC_API_KEY` to the intake container and keep `--bare` in that mode. This needs the direct supervisor, `ForwardedSecretNames`, `ProviderEnvironment` and `redact.RememberSecret`.
  - Recommendation: (a) in this change. The owner's rule is one Claude account with a setup token, and (b) is already recorded as a follow-up in runner-api-key-credentials.md.
- Q7-O3. System prompt. Under `--bare` (`CLAUDE_CODE_SIMPLE=1`), Claude Code may use a shorter system prompt (inferred, not confirmed). Without `--bare`, intake gets the default Claude Code system prompt. `--json-schema` still forces the output shape.
  - Options:
    - (a) no `--system-prompt`;
    - (b) a fixed short `--system-prompt` written by the runner.
  - Recommendation: (a). Judge proposal quality at L-Q7, and switch to (b) only if it is worse.

### Follow-up

- Correct now, as part of Q7-REQ-10 and 11: the D17 interim doctor text, and any doc that says Claude intake works with an API key.
- Later: forwarding an API key to intake (Q7-O2 b).

### Settled decisions (Q7)

Set by the coordinator on 2026-12-03, following the planner's recommendations:

- Q7-O1 (a). An approach-A (refreshing) login keeps `--bare`, and doctor row 4 Warns.
- Q7-O2 (a). No API-key forwarding to intake in this change. Doctor row 5 says an API key is not passed to work intake.
- Q7-O3 (a). No `--system-prompt`. Proposal quality is judged at L-Q7.

### Q7 implementation record

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-03. Base `34145c8`, uncommitted (no commit, push or tag). Each step was written test first; the new tests failed (compile failure or assertion) before the code that satisfies them.

Changed paths:

| Path | Change |
|---|---|
| `internal/provider/claude_prompt_only.go` (new) | `PromptOnlyClaudeLogin`, `PromptOnlyClaudeLoginLongLived`, the three intake switches, and the Claude `BuildPromptOnlySpec`, moved out of `provider.go`. An unknown mode is rejected. |
| `internal/provider/provider.go` | `PromptOnlyParams.ClaudeLogin`; old Claude prompt-only builder removed; three `CLAUDE_CODE_DISABLE_*` names added to `ContainerEnvironment`. |
| `internal/provider/cli_options.go` | `--disable-slash-commands`, `--safe-mode` added to `claudeRequiredCLIOptions` (sorted); `--bare` kept. |
| `internal/provider/prompt_only_test.go`, `cli_options_test.go` | Q7-REQ-01, 02, 03, 12 tests. |
| `internal/isolation/isolation.go` | `containerEnvironmentKey` accepts exactly the three new names. |
| `internal/isolation/isolation_test.go` | `TestDockerWrapAcceptsOnlyTheThreeWorkIntakeClaudeSwitches`. |
| `internal/isolation/work_intake_home.go` (new) | `WorkIntakeHome`, `WorkIntakeClaudeLongLived(status, now)`, `PrepareWorkIntakeHome`. |
| `internal/isolation/work_intake_home_test.go` (new) | Q7-REQ-04 (file cases), 05. |
| `internal/daemon/work_intake_proposal_execution_config.go` | Advertised digest decides the mode from `HostClaudeLogin` plus `now`; `now` helper; digest material helper. |
| `internal/daemon/work_intake_proposal_generation.go` | `now` field; new order: `beforeStart` -> `PrepareWorkIntakeHome` -> spec with `ClaudeLogin` -> digest compare -> wrap -> start; home removed by `defer`. |
| `internal/daemon/work_intake_claude_login_test.go` (new) | Q7-REQ-04 (daemon cases), 06, 07, 08, 09. |
| `internal/doctor/claude_login_check.go` | `claude-work-intake` rows 1 to 5; shown whenever the status read succeeds, whatever `ClaudeAPIKey` is. Row 2 uses `isolation.WorkIntakeClaudeLongLived`, the same predicate as the run. |
| `internal/doctor/claude_login_check_test.go` | `TestClaudeWorkIntakeCheckSaysASubscriptionLoginNeedsAnAPIKey` replaced by `TestClaudeWorkIntakeCheckNamesTheLoginIntakeUses`; plus `TestClaudeWorkIntakeCheckLeavesTheSyncRowUnchanged` and `TestClaudeWorkIntakeCheckAbsentWithoutAReadableStatusOrClaude`. |
| `internal/doctor/provider_cli_check_test.go` | Outside the owned list. One expected string: "accepts all 20 runner options" -> "22". This is a direct consequence of Q7-REQ-03 (two new required options); no logic change. |
| `docs/configuration.md` | New paragraph under `job_network` (long-lived login only, copied per run, never written back, no refreshing login or API key, `api.anthropic.com` must be allowed). The `provider_environment` paragraph no longer says proposal consultations use the copied login and `.claude.json`. |
| `docs/security.md` | Intake flags: `--bare` without a long-lived login; with one, `--safe-mode`, `--setting-sources ""`, `--disable-slash-commands` and the three environment switches. |
| `CHANGELOG.md` | One Fixed line under Unreleased / v0.5.3. |

Notes:

- `PrepareWorkIntakeHome` uses `os.MkdirTemp` (0700) and the existing `writeJobHomeFile` (directory 0700, file 0600). It reads the file once; the mode and the copied bytes come from that one read.
- An unreadable file (0640, symlink, too large) or an unparsable one returns an error with the path and fixed text only; `Generate` then returns the retryable pre-start failure without a home.
- A keychain login and a missing file both go through `PrepareHome` unchanged, so zero mode behaves as at `34145c8`.
- Q7-REQ-06 "without reading the login" for a non-Docker or non-restricted configuration is shown by order: `Generate` returns before `beforeStart` and `PrepareWorkIntakeHome`. The test asserts no home and no start; it does not trace file opens.
- Docs search: no doc outside this record said Claude intake needs or uses an API key. The only false claim was `docs/configuration.md` on proposal consultations, now corrected.

Evidence (2026-12-03, Linux host):

| Command | Result |
|---|---|
| `go test -race -count=1 ./internal/provider/...` | ok |
| `go test -race -count=1 ./internal/isolation/...` | ok (`isolation`, `isolation/claudeoffline`) |
| `go test -race -count=1 ./internal/doctor/...` | ok (161 tests) |
| `go test -race -count=1 ./internal/claudelogin/...` | ok |
| `go test -race -count=1 -timeout 25m ./internal/daemon/ -run 'WorkIntake\|ModelExecutionConfig\|ProviderGeneration\|Proposal\|ClaudeLogin'` | ok |
| `go test -race -count=1 ./cmd/meltora-runner/ -run 'Doctor'` | ok |
| `go test -count=1 ./cmd/meltora-runner/` (whole package) | ok |
| `go vet ./...` | ok |
| `GOOS=darwin GOARCH=arm64 go vet ./...` | ok |
| `gofmt -l internal api cmd` | no output |
| `go build ./...` | ok |
| `sh scripts/check.sh format vet` | exit 0 |
| `fallow audit` | not run: nothing was committed |

Packages were tested one at a time because host memory is tight; `./internal/daemon/` was run only with the contract's `-run` filter.

Mutation checks (each applied with Edit, run, then reverted; `gofmt -l` and `go build` clean afterwards):

| Mutation | Failing tests |
|---|---|
| `--bare` back in long-lived mode | `TestClaudePromptOnlyArgvPerLoginMode/long_lived`; `TestWorkIntakeLongLivedLoginRunsInsideTheClosedContainer` (both config-dir cases) |
| drop `--safe-mode` | `TestClaudePromptOnlyArgvPerLoginMode`; `TestClaudeRequiredCLIOptionsMatchEveryOptionTheRunnerPasses` |
| drop `--setting-sources ""` | `TestClaudePromptOnlyArgvPerLoginMode` |
| copy `.claude.json` into the intake home | `TestPrepareWorkIntakeHomeCopiesOnlyTheLongLivedLogin` |
| forward `CLAUDE_CONFIG_DIR` (long-lived env plus `ContainerEnvironment` allowlist) | `TestClaudePromptOnlyEnvironmentPerLoginMode`; `TestWorkIntakeLongLivedLoginRunsInsideTheClosedContainer`; `TestWorkIntakeNeverWritesTheLoginBackAndAlwaysCleansUp` |
| register a login-sync job for intake | `TestWorkIntakeNeverWritesTheLoginBackAndAlwaysCleansUp` (all five paths: "login sync ran: jobs=1") |

Secrets: tests use only fake values (`sk-ant-oat01-FAKE...`, `sk-ant-ort01-FAKE...`, `sk-ant-oat01-test-only-value`). No real login was read, no `claude` ran against an account, and neither `/home/omar/.config/meltora-test` nor `/var/lib/meltora-runner` was read.

Not verified:

- L-Q7 (live run with the owner, image 2.1.326): structured output with `--safe-mode`, `--setting-sources ""` without `--restricted`, the hook, CLAUDE.md and skill canaries, and real sign-in through the copied login.
- Runtime on darwin: only `go vet` for darwin/arm64 ran.
- The 2.1.326 behaviour of `CLAUDE_CODE_DISABLE_CLAUDE_MDS` and `CLAUDE_CODE_DISABLE_AUTO_MEMORY` is still inferred from 2.1.335, as the contract says.

Candidate coverage for the reviewer: every Q7-REQ-01 to 12 has a named test above. Q7-REQ-11 is review only. Q7-REQ-12 relies on the existing suites passing unmodified, including `testdata/baseline-*.golden.json`. The one exception is the option count string in `provider_cli_check_test.go`.

### Review (Q7)

Reviewer: fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-03. I judged from the contract, the 2.1.326 help fixture, the source and the tests, not from the implementer's summary. Diff: `git diff` against `34145c8` plus the untracked files `internal/provider/claude_prompt_only.go`, `internal/isolation/work_intake_home.go`, `internal/isolation/work_intake_home_test.go` and `internal/daemon/work_intake_claude_login_test.go`. No product code was changed by the review. L-Q7 is out of scope (owner sitting).

#### Verdict

`changes_requested`. Eleven of twelve IDs are implemented and the login boundary in code is sound. Q7-REQ-11 is partial: `docs/configuration.md` states something about the intake home that the code does not do (Q7-F1). The fix is a doc change only.

#### Commands run by the reviewer (2026-12-03, linux/amd64, one package at a time)

| Command | Result |
|---|---|
| `go test -race -count=1 ./internal/provider/...` | ok |
| `go test -race -count=1 ./internal/isolation/...` | ok (`isolation`, `isolation/claudeoffline`) |
| `go test -race -count=1 ./internal/doctor/...` | ok |
| `go test -race -count=1 ./internal/claudelogin/...` | ok |
| `go test -race -count=1 -timeout 25m ./internal/daemon/ -run 'WorkIntake\|ModelExecutionConfig\|ProviderGeneration\|Proposal\|ClaudeLogin'` | ok, 111 tests |
| `go test -race -count=1 ./cmd/meltora-runner/` (whole package) | ok, 326 tests |
| `go vet ./...` and `GOOS=darwin GOARCH=arm64 go vet ./...` | clean |
| `gofmt -l internal api cmd` | no output |
| `go build ./...` | ok |
| `sh scripts/check.sh format vet` | exit 0 |
| `fallow audit` | not run (no commit) |

`git status` shows no change under `internal/provider/testdata/`, so the build and plan golden files pass unmodified.

#### Mutation checks (on a copy of the tree in the reviewer's scratchpad, never in the worktree)

| Mutation | Result |
|---|---|
| drop `--disable-slash-commands` in long-lived mode | killed: `TestClaudePromptOnlyArgvPerLoginMode/long_lived`, `TestClaudeRequiredCLIOptionsMatchEveryOptionTheRunnerPasses` |
| drop `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1` from the long-lived env | killed: `TestClaudePromptOnlyEnvironmentPerLoginMode`, `TestWorkIntakeLongLivedLoginRunsInsideTheClosedContainer` (both config-dir cases) |
| advertised digest always zero mode | killed: `TestWorkIntakeLongLivedLoginRunsInsideTheClosedContainer`, `TestWorkIntakeExecutionConfigDigestFollowsTheLoginKind` |
| remove the `defer CleanupHome` | killed: all five paths of `TestWorkIntakeNeverWritesTheLoginBackAndAlwaysCleansUp` |
| copy the job-home login back to the host config dir after the run | killed: all five paths of `TestWorkIntakeNeverWritesTheLoginBackAndAlwaysCleansUp` |
| `>=` instead of `>` in `WorkIntakeClaudeLongLived` | killed: `TestClaudeWorkIntakeCheckNamesTheLoginIntakeUses/long-lived_expires_now` |
| intake home file 0644 and `.claude` 0755 | killed: `TestPrepareWorkIntakeHomeCopiesOnlyTheLongLivedLogin` |
| `os.ReadFile` instead of `readPrivateCredential` (no symlink or mode guard) | killed: `TestPrepareWorkIntakeHomeDecidesTheMode/{group_readable,symlink}` (both config-dir cases) |
| codex/opencode go through the Claude branch | killed: `TestPrepareWorkIntakeHomeNeverReadsTheClaudeLoginForOtherProviders` |
| copy the whole host credentials file (with `mcpOAuth`) instead of `JobCredentials` | killed: `TestPrepareWorkIntakeHomeCopiesOnlyTheLongLivedLogin` |
| swap doctor rows 3 and 4 | killed: `TestClaudeWorkIntakeCheckNamesTheLoginIntakeUses` (5 subtests) |
| `Generate` takes the argv mode from a second read (`advertisedClaudeLogin`) instead of `intakeHome.LongLived` | **survived** (see Q7-N1) |

The implementer's six contract mutations were not repeated one by one; the overlapping ones above (argv, env, cleanup, write-back, home contents) were killed.

#### Requirement status

| ID | Status | Evidence |
|---|---|---|
| Q7-REQ-01 | implemented | `internal/provider/claude_prompt_only.go:22-58`: zero mode appends `--bare` (`:50`), long-lived appends `--safe-mode --setting-sources "" --disable-slash-commands` (`:47`), an unknown mode is rejected (`:27`). `TestClaudePromptOnlyArgvPerLoginMode` (`prompt_only_test.go:188`) checks the full golden argv per mode, the counts, the empty values after `--tools` and `--setting-sources`, the forbidden flags, and the empty MCP file content and 0600. `TestOtherPromptOnlyAdaptersIgnoreTheClaudeLoginMode` (`:242`) for Codex and OpenCode. Zero-mode argv matches the removed baseline builder byte for byte (compared against the deleted `provider.go:379-404`). |
| Q7-REQ-02 | implemented | Long-lived `spec.Env` appends the three switches (`claude_prompt_only.go:48`); `ContainerEnvironment` allowlist `provider.go:404-406`; `containerEnvironmentKey` exact names only (`isolation.go:247`). `allowedEnvironment()` never forwards `ANTHROPIC_*`, `CLAUDE_*` from the host. Tests: `TestClaudePromptOnlyEnvironmentPerLoginMode` (`prompt_only_test.go:271`, with the five secret names and the three switches set to `0` via `t.Setenv`), `TestDockerWrapAcceptsOnlyTheThreeWorkIntakeClaudeSwitches` (`isolation_test.go:206`, rejects `CLAUDE_CODE_SIMPLE`, `CLAUDE_CODE_DISABLE_OTHER`, `CLAUDE_CODE_OAUTH_TOKEN`, `CLAUDE_CONFIG_DIR`, `ANTHROPIC_*`), `TestBuildAndPlanSpecsNeverCarryTheIntakeEnvironment` (`:308`). |
| Q7-REQ-03 | implemented | `cli_options.go:14-17` adds `--disable-slash-commands` and `--safe-mode`, sorted, `--bare` kept. `TestClaudeRequiredCLIOptionsMatchEveryOptionTheRunnerPasses` builds both modes (`cli_options_test.go:40`); `TestMissingCLIOptionsAgainstRealHelpTexts` (`:131-136`) keeps `{--permission-prompts, --restricted}` for 2.1.221 and nil for 2.1.299 and 2.1.326. All three fixtures declare the two new flags. |
| Q7-REQ-04 | implemented | Single predicate `isolation.WorkIntakeClaudeLongLived` (`work_intake_home.go:19-22`) used by the advertised digest (`work_intake_proposal_execution_config.go:32-40`) and doctor; `PrepareWorkIntakeHome` uses the equivalent `!HasRefresh && LongLivedReady` on the same millisecond comparison. Tests: `TestPrepareWorkIntakeHomeDecidesTheMode` (`work_intake_home_test.go:68`, all nine file cases, both config-dir modes), `TestWorkIntakeLoginModeDecision` (`work_intake_claude_login_test.go:278`, incl. exactly-now, +1 ms, API key plus long-lived), `TestWorkIntakeUnparsableLoginFailsBeforeStartWithoutAHome` (`:316`), `TestPrepareWorkIntakeHomeNeverReadsTheClaudeLoginForOtherProviders` (`:136`) and `TestWorkIntakeOtherAdaptersNeverReadTheClaudeLogin` (`:334`). The adapter in the operation equals the configured one (`work_intake_proposal_command.go:91`), so the builder and the home always agree on the adapter. |
| Q7-REQ-05 | implemented | Long-lived branch: `os.MkdirTemp` under `<state>/job-homes` and `writeJobHomeFile` with only the `JobCredentials` bytes (`work_intake_home.go:50-66`); one `readPrivateCredential` read (`:34`, regular file, no symlink, no group/other bits, 1 MiB). `TestPrepareWorkIntakeHomeCopiesOnlyTheLongLivedLogin` (`:194`) seeds `.claude.json`, `settings.json` with a hook, `CLAUDE.md`, `plugins/`, `projects/.../memory`, `skills/` and an `mcpOAuth` member, then checks the exact two-entry tree, 0700/0600, owner uid, one top-level member equal to the host `claudeAiOauth`, and that a later host rewrite changes neither mode nor bytes. Zero mode equals `PrepareHome` (`TestPrepareWorkIntakeHomeWithoutALongLivedLoginEqualsPrepareHome`, `:252`). |
| Q7-REQ-06 | implemented | `TestWorkIntakeLongLivedLoginRunsInsideTheClosedContainer` (`work_intake_claude_login_test.go:192`): command `docker`, exactly two mounts (execution root, `<home>:/home/runner:rw`), `HOME`, `--read-only`, `--log-driver none`, the attested network ID, the three `-e` switches, none of the host config dir, `~/.claude`, `~/.claude.json`, `ANTHROPIC_API_KEY` or `CLAUDE_CONFIG_DIR`; the provider argv after the image is the long-lived argv. Non-Docker or non-restricted: `Generate` returns at `work_intake_proposal_generation.go:106-108`, before `beforeStart` (`:148`) and `PrepareWorkIntakeHome` (`:150`); `TestWorkIntakeWithoutDockerRestrictedFailsBeforeReadingTheLogin` (`:257`) asserts no start and no home (by order, see Q7-N3). |
| Q7-REQ-07 | implemented | Home removed by `defer` immediately after it exists (`generation.go:161-162`), so every later return removes it, including the digest mismatch at `:176-178`. Intake never calls `PrepareHomeWithLogin` or registers a sync job. `TestWorkIntakeNeverWritesTheLoginBackAndAlwaysCleansUp` (`:370`) covers the five paths, a provider that rewrites the job-home login, host bytes/mode/mtime, no home left, zero sync jobs, exchanges and refreshes. Write-back and no-cleanup mutations were killed. |
| Q7-REQ-08 | implemented | `assertNoIntakeDisclosure` checks spec args, spec env, Docker args (spec args after `Wrap`), digest material, the result and proposal, and the captured `slog` buffer on all five paths; isolation errors are checked for `sk-ant-` in `TestPrepareWorkIntakeHomeDecidesTheMode`; the digest error is checked in `TestWorkIntakeUnparsableLoginFailsBeforeStartWithoutAHome`. Error texts in `work_intake_home.go:40-46` carry the path and fixed text only; the daemon's capability warning (`daemon.go:749-751`) logs only those texts. |
| Q7-REQ-09 | implemented | Advertised digest builds the spec with the mode (`execution_config.go:83-116`); `Generate` binds the run's argv through the same `modelExecutionConfigMaterialForSpec`. `TestWorkIntakeExecutionConfigDigestFollowsTheLoginKind` (`:474`): long-lived run passes the comparison, the digest differs from approach-A and no-login, and an injected `now` past expiry gives `provider_unavailable` (retryable), no start, no home. |
| Q7-REQ-10 | implemented | `claude_login_check.go:45-66`: row shown whenever the status read succeeds; rows 1 to 5 in contract order with the exact texts. `TestClaudeWorkIntakeCheckNamesTheLoginIntakeUses` (`claude_login_check_test.go:184`) covers all rows, the exactly-now boundary (Fail), packaged and custom hints, row 5 with and without `ClaudeAPIKey`, keychain, and asserts no check carries `--bare` or "needs an API key"; `TestClaudeWorkIntakeCheckAbsentWithoutAReadableStatusOrClaude` (`:257`) and `TestClaudeWorkIntakeCheckLeavesTheSyncRowUnchanged` (`:237`). |
| Q7-REQ-11 | **partial** | `CHANGELOG.md` Fixed line under Unreleased / v0.5.3: present. `docs/security.md:379-393`: names `--safe-mode`, `--setting-sources ""`, `--disable-slash-commands` and the three switches; accurate. `docs/configuration.md:552-562`: long-lived login, per-run copy, never written back, no refreshing login or API key, `api.anthropic.com`: accurate. No doc says intake needs an API key. But `docs/configuration.md:596-599` is false: see Q7-F1. |
| Q7-REQ-12 | implemented | Golden files untouched and `internal/provider` passes; Codex/OpenCode intake unchanged (`TestOtherPromptOnlyAdaptersIgnoreTheClaudeLoginMode`, `TestWorkIntakeOtherAdaptersNeverReadTheClaudeLogin`, existing prompt-only tests); the daemon intake subset (attestation, policy drift, output classification, cleanup) passes, 111 tests. The only edited pre-existing expectation outside the owned list is the option count in `internal/doctor/provider_cli_check_test.go:96` (20 -> 22), a direct consequence of Q7-REQ-03; accepted. |

#### Critical boundary checks requested

- Write-back: none. The intake path never builds a `JobHome` with `SyncsLogin`, the host config dir is never mounted, and the two write-back mutations were killed.
- Disclosure: the token is never in args, env, Docker args, digest material, errors, results or logs (Q7-REQ-08).
- Home: only `.claude/.credentials.json` (0600) under `.claude/` (0700) in a 0700 `home-*`, removed on every return path once created.
- Zero value: byte-for-byte the baseline argv with `--bare`; the zero env and the container env are unchanged.
- Customisation once `--bare` is dropped: no `--settings`, `--plugin-dir`, `--add-dir`, `--agents`, `--system-prompt`; `--setting-sources ""`, `--safe-mode`, `--disable-slash-commands`, empty strict MCP, `--tools ""`, the three env switches, an empty workspace and a home with nothing but the login. Managed settings in the job image still apply, as under `--bare` (accepted by the contract). Whether 2.1.326 honours these together is L-Q7.
- TOCTOU, advertised vs run: bound by the digest over the argv; an expiry between the two fails before start (Q7-REQ-09). Decision vs copy: one read in `PrepareWorkIntakeHome`. Home vs argv inside `Generate`: correct in code (`generation.go:171` uses `intakeHome.LongLived`), but not guarded by a daemon test (Q7-N1).
- Host file handling: symlink, 0640 and oversize are refused by `readPrivateCredential`; unparsable gives a pre-start failure without a home.
- Doctor rows: as specified; the predicate is the same function the run uses.

#### Findings

**Q7-F1 (blocking, Q7-REQ-11).** `docs/configuration.md:596-599` says: "Claude work-intake consultation receives only the `.credentials.json` login, and only when it is a long-lived login". The code does not do that. Without a usable long-lived login, `PrepareWorkIntakeHome` falls back to `PrepareHome` (`work_intake_home.go:25-27, 37-38, 47-48`), which copies the narrowed `claudeAiOauth` login, refresh token included, and `.claude.json` into the intake home (`home.go:52-65`). `TestPrepareWorkIntakeHomeWithoutALongLivedLoginEqualsPrepareHome` confirms this with a refreshing login. `--bare` means the CLI never reads that copy, but the doc tells operators that a refreshing login never reaches the intake container, which is false on a security boundary. The same paragraph also has one line far over the file's wrap width.
- Required correction: rewrite that sentence to match the code. For example: "Claude work intake uses the copied login only when it is a long-lived login; then the job home receives only `.claude/.credentials.json` (see `job_network` above). Otherwise intake runs with `--bare`, which never reads the copied login, so it cannot sign in." Re-wrap the paragraph. If the planner prefers to stop copying a refreshing login into the intake home at all, that is a code and contract change for the planner (see Q7-N2), not part of this repair.
- Verification: read `docs/configuration.md` around `provider_environment` and confirm that every statement about the intake home matches `PrepareWorkIntakeHome` and `PrepareHome`, for long-lived, refreshing, keychain and missing logins.

**Q7-N1 (non-blocking, recommended in the same repair).** Nothing at daemon level ties the argv mode to the home that `PrepareWorkIntakeHome` produced. A mutation that took the mode in `Generate` from a second read (`advertisedClaudeLogin`) survived every daemon test. If that regression happened, a refreshing login copied by `PrepareHome` could run without `--bare`, against Q7-O1 (a). A test can kill it with no hooks: give the generator a `now` that returns a time before `expiresAt` on its first call and after it on later calls (or the reverse), run `Generate`, and assert that the argv mode and the job-home contents agree (long-lived argv only with the two-entry home; `--bare` otherwise).

**Q7-N2 (non-blocking, planner follow-up).** The rationale for Q7-O1 (a) says it "never puts a refreshing login near an unsynced container". Zero mode, unchanged from `34145c8`, still copies a refreshing login (with its refresh token) and `.claude.json` into the unsynced intake home. `--bare` and `--tools ""` mean it is never read, so nothing uses it. Since zero mode cannot sign in anyway, the planner may want zero mode to create an empty home. This is outside this contract ("PrepareHome unchanged").

**Q7-N3 (non-blocking).** In `TestWorkIntakeWithoutDockerRestrictedFailsBeforeReadingTheLogin`, an unparsable file would give the same result whether or not it was read. "Without reading the login" is therefore shown by code order (`generation.go:106-108` before `:148-150`), not by the test. I accept this, as the implementer recorded.

**Q7-N4 (non-blocking).** The new order runs `claudeLogins.beforeStart` (an approach-A refresh) before the digest comparison, so a stale digest can still cause a host refresh before the run is refused. This is the order the contract chose; a long-lived login makes it a no-op.

**Q7-N5 (scope note).** `internal/doctor/provider_cli_check_test.go` is outside the owned list. The one-string change (20 -> 22 options) follows directly from Q7-REQ-03. Accepted.

#### Not verified (out of scope)

- L-Q7: real sign-in through the copied login with no `.claude.json` in the home, structured output with `--safe-mode`, `--setting-sources ""` without `--restricted`, the hook, CLAUDE.md and skill canaries on 2.1.326, and the 2.1.326 behaviour of the two `CLAUDE_CODE_DISABLE_*` switches.
- Runtime on darwin (vet only).

### Q7 repair 1

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-03. This is the directed repair for Q7-F1 and Q7-N1 only. Nothing is committed. Q7-N2 to N5 were not acted on.

Changes:

- **Q7-F1** (`docs/configuration.md`, `provider_environment` paragraph). The false sentence is replaced and the paragraph is re-wrapped to the file's width. Each statement now matches `PrepareWorkIntakeHome` and `PrepareHome`:
  - **Long-lived login** that has not ended and carries `user:inference`: the job home gets only `.claude/.credentials.json`, without `.claude.json`. This is `work_intake_home.go:50-66`.
  - **Any other login**: intake prepares the same home as a provider job (`work_intake_home.go:35-38, 46-48` -> `home.go:30-129`). That covers a refreshing login, a long-lived login that has ended or lacks the scope, and a macOS Keychain login. The home gets the copied login and `.claude.json`, but the run uses `--bare`, which never reads the login, so intake cannot sign in.
  - **No usable login, or the copy fails**: when that preparation fails as it would for a provider job, intake fails before it starts. Two examples: a configured `CLAUDE_CONFIG_DIR` without `.credentials.json`, and no login and no `.claude.json` at all.
- **Q7-F1, a related wording fix** in the same file, in the `job_network` intake paragraph. Its earlier "Nothing else ... is copied" sentence read as if it applied to every intake home. It is now scoped to "With that login", and the cleanup and no-write-back statements are stated for every intake home. Both are true for every path, because the `defer CleanupHome` runs on all returns and no sync is registered.
- **Q7-N1** (`internal/daemon/work_intake_claude_login_test.go`): new `TestWorkIntakeArgvModeFollowsTheHomeItRunsWith` with helper `intakeHomeTree`.
  - It injects a `now` that returns one time on the first call and another on every later call, both ways: valid at the home and ended afterwards, then the reverse.
  - Each clock runs twice: once with the operation carrying the long-lived digest, once with the zero-mode digest.
  - When the advertised digest differs from the home's mode, the run must not start.
  - When it matches, the run must start. The argv mode (`--safe-mode` without `--bare`) must equal the home mode: exactly `.claude` and `.claude/.credentials.json`. A zero-mode home must contain `.claude.json`, which is the `PrepareHome` output.
  - The test passes on the existing code, so it exposed no defect. `Generate` already takes the mode from `intakeHome.LongLived` (`work_intake_proposal_generation.go:171`). No product code changed.

Mutation check: in `Generate`, the argv mode was taken from `generator.advertisedClaudeLogin()`, a second read, instead of `intakeHome.LongLived`.
- Result: killed. All four subtests of `TestWorkIntakeArgvModeFollowsTheHomeItRunsWith` fail. The mismatched runs started, with `--bare` and a long-lived home, or with `--safe-mode` and a zero-mode home, and the matched runs were refused.
- The mutation was then reverted. `grep -c advertisedClaudeLogin internal/daemon/work_intake_proposal_generation.go` gives 0.

Evidence (2026-12-03, Linux host):

| Command | Result |
|---|---|
| `go test -race -count=1 -timeout 25m ./internal/daemon/ -run 'WorkIntake\|ModelExecutionConfig\|ProviderGeneration\|Proposal\|ClaudeLogin'` | ok |
| `go test -race -count=1 ./internal/isolation/...` | ok (`isolation`, `isolation/claudeoffline`) |
| `gofmt -l internal api cmd` | no output |
| `go build ./...` | ok |
| `go vet ./...` | ok |
| `GOOS=darwin GOARCH=arm64 go vet ./...` | ok |
| `sh scripts/check.sh format vet` | exit 0 |

Secrets: only the existing fake `sk-ant-oat01-FAKE...` values. No real login was read, and `claude` was not run.

### Re-review (Q7, repair 1)

Reviewer: a second fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-03. I checked the full contract, not only the repair, against the source, the tests and the docs; I did not rely on the implementer's summary. Diff: `git diff` against `34145c8` plus the four untracked files. No product code or doc outside this record was changed. L-Q7 is out of scope.

#### Verdict

`changes_requested`. Q7-F1 (`docs/configuration.md`) and Q7-N1 (missing test) are resolved, and the code for every ID is sound. One blocking doc finding remains: `docs/security.md` still describes the intake home in the long-lived shape without scoping it (Q7-F2). It is the same kind of statement that Q7-F1 fixed in `docs/configuration.md`. The fix is one sentence.

#### Commands run (2026-12-03, linux/amd64, one package at a time)

| Command | Result |
|---|---|
| `go test -race -count=1 ./internal/provider/...` | ok |
| `go test -race -count=1 ./internal/isolation/...` | ok (`isolation`, `isolation/claudeoffline`) |
| `go test -race -count=1 ./internal/doctor/...` | ok |
| `go test -race -count=1 ./internal/claudelogin/...` | ok |
| `go test -race -count=1 -timeout 25m ./internal/daemon/ -run 'WorkIntake\|ModelExecutionConfig\|ProviderGeneration\|Proposal\|ClaudeLogin'` | ok, 116 tests |
| `go test -race -count=1 ./cmd/meltora-runner/` (whole package) | ok |
| `go vet ./...` and `GOOS=darwin GOARCH=arm64 go vet ./...` | clean |
| `gofmt -l internal api cmd` | no output |
| `go build ./...` | ok |
| `sh scripts/check.sh format vet` | exit 0 |
| `git status --short internal/provider/testdata` | empty (golden files untouched) |

#### Q7-N1 mutation (on a copy of the tree in the reviewer's scratchpad, deleted afterwards)

In `Generate`, `ClaudeLogin` was taken from `generator.advertisedClaudeLogin()`, a second read, instead of `promptOnlyClaudeLogin(intakeHome.LongLived)` (`work_intake_proposal_generation.go:171`). Result: killed. All four subtests of `TestWorkIntakeArgvModeFollowsTheHomeItRunsWith` failed:

- with a mismatched clock, runs started with `--bare` on a two-entry long-lived home, and with `--safe-mode` on a `PrepareHome` home;
- with a matching clock, the runs were refused (`provider_unavailable`, 0 starts).

The other daemon Q7 tests (`...RunsInsideTheClosedContainer`, `...NeverWritesTheLoginBack...`, `...DigestFollowsTheLoginKind`) still pass under this mutation, so the new test is the one that guards this link. It is not vacuous. The operation digest is computed with one clock (`advertised`), and `Generate` runs with a clock that changes after its first call. That first call is `PrepareWorkIntakeHome` (`:150-157`). The test then compares the argv mode with the walked home tree (`intakeHomeTree`), and a zero-mode home must contain `.claude.json`.

#### Q7-F1 check: every statement about the intake home, per login kind

Source of truth: `PrepareWorkIntakeHome` (`internal/isolation/work_intake_home.go:24-67`), `PrepareHome` / `PrepareHomeWithLogin` (`internal/isolation/home.go:30-132`), and `Generate` (`work_intake_proposal_generation.go:147-162`).

| Login | Code | `docs/configuration.md` (`job_network` :552-564, `provider_environment` :596-609) | `docs/security.md` :379-393 |
|---|---|---|---|
| Long-lived, ready | Only `.claude/.credentials.json` (narrowed `claudeAiOauth`), 0700/0600; no `.claude.json`; argv without `--bare` | Matches | Matches |
| Refreshing (approach A) | `PrepareHome`: narrowed login with its refresh token, plus `.claude.json` when present; `--bare` | Matches ("same job home as a provider job ... `--bare`") | **Not scoped**: "The job home holds only `.claude/.credentials.json`" (Q7-F2) |
| Long-lived, ended or without `user:inference` | As refreshing | Matches | Not scoped (Q7-F2) |
| macOS Keychain (no file, no `CLAUDE_CONFIG_DIR`) | `PrepareHome` copies the narrowed Keychain login and `~/.claude.json` | Matches | Not scoped (Q7-F2) |
| Missing, `CLAUDE_CONFIG_DIR` set | `copyConfiguredClaudeLogin` fails, so intake fails before start | Matches ("When that preparation fails ... fails before it starts"; the later `CLAUDE_CONFIG_DIR` sentence) | Not stated; nothing false |
| Missing, no `CLAUDE_CONFIG_DIR`, Linux | `PrepareHome` copies `~/.claude.json` if present (then a home with only that file, `--bare`), else fails before start | Not false. The case is not listed, but the failure sentence covers "no login and no `.claude.json`" | Not scoped (Q7-F2) |
| 0640, symlink, oversized, unparsable | Error with the path and fixed text only; no home; pre-start failure | Matches (the `CLAUDE_CONFIG_DIR` sentence; the unparsable case is not stated) | Not stated |
| Every path | Home removed by `defer` (`:162`); no `SyncsLogin` home, no sync job, nothing copied back | Matches | Matches ("removed after the run without being copied back") |

`docs/configuration.md` is now correct for every case and wrapped to 80 columns. Q7-F1 is resolved.

#### Requirement status

| ID | Status | Evidence |
|---|---|---|
| Q7-REQ-01 | implemented | `claude_prompt_only.go` unchanged since the first review. `TestClaudePromptOnlyArgvPerLoginMode` and `TestOtherPromptOnlyAdaptersIgnoreTheClaudeLoginMode` pass. The zero-mode argv is still the baseline golden argv with `--bare` (the mutation log above shows the full zero-mode argv). |
| Q7-REQ-02 | implemented | `TestClaudePromptOnlyEnvironmentPerLoginMode`, `TestDockerWrapAcceptsOnlyTheThreeWorkIntakeClaudeSwitches` and `TestBuildAndPlanSpecsNeverCarryTheIntakeEnvironment` pass. The Docker args in the mutation log carry exactly the three `-e CLAUDE_CODE_DISABLE_*=1` entries in long-lived mode and none in zero mode. |
| Q7-REQ-03 | implemented | `cli_options.go` and its tests are unchanged and pass. |
| Q7-REQ-04 | implemented | `TestPrepareWorkIntakeHomeDecidesTheMode`, `TestWorkIntakeLoginModeDecision`, `TestWorkIntakeUnparsableLoginFailsBeforeStartWithoutAHome` and the other-adapter tests pass. |
| Q7-REQ-05 | implemented | `TestPrepareWorkIntakeHomeCopiesOnlyTheLongLivedLogin` and `...WithoutALongLivedLoginEqualsPrepareHome` pass. The new daemon test also checks, end to end, the two-entry tree in long-lived mode and `.claude.json` in zero mode. |
| Q7-REQ-06 | implemented | `TestWorkIntakeLongLivedLoginRunsInsideTheClosedContainer` (both config-dir cases) and `...WithoutDockerRestrictedFailsBeforeReadingTheLogin` pass. The second is shown by code order, as accepted in Q7-N3. |
| Q7-REQ-07 | implemented | `TestWorkIntakeNeverWritesTheLoginBackAndAlwaysCleansUp` passes on all five paths. There is still no `PrepareHomeWithLogin` or sync registration on the intake path. |
| Q7-REQ-08 | implemented | `assertNoIntakeDisclosure` passes on all paths. The new test adds no logging or output. |
| Q7-REQ-09 | implemented | `TestWorkIntakeExecutionConfigDigestFollowsTheLoginKind` passes. `TestWorkIntakeArgvModeFollowsTheHomeItRunsWith` now also binds the run's argv mode to the home it was prepared with (Q7-N1 resolved). |
| Q7-REQ-10 | implemented | The doctor tests pass. `claude_login_check.go` is unchanged since the first review. |
| Q7-REQ-11 | **partial** | `CHANGELOG.md`: accurate. `docs/configuration.md`: accurate for every login kind (table above). `docs/security.md:391-393`: see Q7-F2. No doc says intake needs an API key (grep of `docs/*.md` and `README.md`). |
| Q7-REQ-12 | implemented | Golden files untouched. The Codex and OpenCode tests and the daemon intake subset pass (116 tests), and `cmd/meltora-runner` passes. |

#### Findings

**Q7-F2 (blocking, Q7-REQ-11).** `docs/security.md:391-393` ends the intake paragraph with "The job home holds only `.claude/.credentials.json` with the `claudeAiOauth` login, and it is removed after the run without being copied back." That paragraph covers both modes: its second sentence is "Without a usable long-lived login it also passes `--bare`". The sentence is not scoped to the long-lived login, so it says that every intake home holds only the login file.

- That is false for zero mode. For a refreshing login, an ended or scope-less long-lived login, a Keychain login, or no login with a `~/.claude.json`, `PrepareWorkIntakeHome` falls back to `PrepareHome`. The home then holds the narrowed login, with its refresh token where there is one, and `.claude.json` when present (`work_intake_home.go:35-38, 46-48`; `home.go:52-65, 67-117`).
- This is the security document, on the same boundary as Q7-F1: which credential material reaches the intake container. The repair fixed this ambiguity in `docs/configuration.md` ("Nothing else ... is copied", now scoped to "With that login") but not the matching sentence here.
- Required correction: scope the sentence, for example: "With a long-lived login the job home holds only `.claude/.credentials.json` with the `claudeAiOauth` login. Otherwise it is the same home as a provider job (the copied login and `.claude.json`), which `--bare` never reads. Every intake home is removed after the run without being copied back, and no login sync runs for it." Keep the 80-column wrap of the new lines.
- Verification: re-read `docs/security.md` :379-395 against the table above. Every sentence about the home must be true for a long-lived, refreshing, ended, scope-less, Keychain and missing login.

**Q7-N6 (non-blocking, wording).** `docs/configuration.md:558` says that for every intake home "no login refresh or sync runs for it". No sync runs, and the home is never refreshed. But `Generate` calls `claudeLogins.beforeStart` (`work_intake_proposal_generation.go:147-149`) for every Claude intake run, before the home is prepared. With an approach-A login whose refresh is due, that refreshes the host login (`claude_login_refresh.go:80-89`), even though the run then uses `--bare`. That is the contract's chosen order (Q7-N4) and is harmless, but "no login refresh ... runs" can be read as "intake never triggers a refresh". Suggested wording, in the same edit: "nothing in it is written back to the host, and no login sync runs for it". Not required for `done`.

**Q7-N7 (non-blocking, precision).** `docs/configuration.md:605` says "with the copied login and `.claude.json`". `.claude.json` is copied only when present (`home.go:173-184`, and the skip at `:87-90`). "and `.claude.json` when present" would be exact. Not required for `done`.

Q7-N2 to N5 from the first review still stand as recorded (non-blocking).

#### Still not verified (out of scope)

- L-Q7 (owner sitting, image 2.1.326).
- Runtime on darwin (vet only), including the Keychain path.

### Q7 planner takeover

Repair 1 failed re-review on Q7-F2, so the coordinating planner (Opus 5.5) made the corrections itself on 2026-12-03. Docs only; no code or test changed.

- Q7-F2, `docs/security.md` (intake paragraph): the job-home sentence is limited to the long-lived login. Otherwise the home is the same as a provider job's (the copied login and `.claude.json` when present), which `--bare` never reads. Every intake home is removed after the run without being copied back, and no login sync runs for it.
- Q7-N6, `docs/configuration.md` (`job_network` intake paragraph): "no login refresh or sync" is now "no login sync", because `claudeLogins.beforeStart` may refresh a refreshing host login before the run.
- Q7-N7, `docs/configuration.md` (`provider_environment`): "the copied login and `.claude.json`" now ends with "when present".
- Other intake statements checked: `CHANGELOG.md` (Fixed line) describes only the long-lived case and is correct; `docs/operations.md:300` is unrelated to the home.

### Review (Q7 planner takeover)

Reviewer: a third fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-03. I did not write any of this code or these docs. I judged from the contract, the source and the tests, not from the takeover notes. Diff: `git diff` against `34145c8` plus the four untracked files (`internal/provider/claude_prompt_only.go`, `internal/isolation/work_intake_home.go`, `internal/isolation/work_intake_home_test.go`, `internal/daemon/work_intake_claude_login_test.go`). No product code or doc outside this record was changed by the review. Nothing under `/home/omar/.config/meltora-test` or `/var/lib/meltora-runner` was read, and `claude` was not run.

#### Verdict

`done` for the runner side of Q7. Every in-scope ID (Q7-REQ-01 to 12) is implemented, Q7-F2 is resolved, and no blocking finding remains. L-Q7 (live run with the owner, image 2.1.326) is out of scope and still pending. Two new non-blocking notes (Q7-N8, Q7-N9) follow.

#### Commands run (2026-12-03, linux/amd64, one package at a time)

| Command | Result |
|---|---|
| `go test -race -count=1 ./internal/provider/...` | ok, 245 tests |
| `go test -race -count=1 ./internal/isolation/...` | ok, 299 tests in 2 packages |
| `go test -race -count=1 ./internal/doctor/...` | ok, 161 tests |
| `go test -race -count=1 -timeout 25m ./internal/daemon/ -run 'WorkIntake\|ModelExecutionConfig\|ProviderGeneration\|Proposal\|ClaudeLogin'` | ok, 116 tests |
| `go vet ./...` | exit 0, no output |
| `gofmt -l internal api cmd` | no output |
| `go build ./...` | ok |
| `sh scripts/check.sh format vet` | exit 0 |
| `git status --short internal/provider/testdata` | empty (golden files untouched) |

#### Takeover diff: every intake-home statement, per login kind

Source of truth: `PrepareWorkIntakeHome` (`internal/isolation/work_intake_home.go:24-67`), `PrepareHome` / `PrepareHomeWithLogin` / `copyConfiguredClaudeLogin` (`internal/isolation/home.go:30-185`), `Generate` (`internal/daemon/work_intake_proposal_generation.go:147-176`).

| Login | Code | `docs/security.md` :379-395 | `docs/configuration.md` `job_network` :552-564 and `provider_environment` :596-612 | `CHANGELOG.md` Fixed |
|---|---|---|---|---|
| Long-lived, ready | Home with only `.claude/.credentials.json` (`JobCredentials`, 0700/0600), no `.claude.json`; argv without `--bare` plus `--safe-mode`, `--setting-sources ""`, `--disable-slash-commands`, three env switches | Matches | Matches | Matches |
| Refreshing (approach A) | `PrepareHome`: narrowed login with refresh token, `.claude.json` when present; `--bare`; `beforeStart` may refresh the host login before the home exists | Matches ("same home as a provider job ... when present, which `--bare` never reads") | Matches; "no login sync" (Q7-N6) is now exact | Not mentioned; nothing false |
| Long-lived, ended or scope-less | As refreshing (`LongLivedReady` false) | Matches ("Without a usable long-lived login") | Matches (listed explicitly) | Not mentioned |
| macOS Keychain (no file) | `ErrNotExist` -> `PrepareHome` -> Keychain copy, `~/.claude.json` when present; `--bare` | Matches | Matches | Not mentioned |
| Missing, `CLAUDE_CONFIG_DIR` set | `PrepareHome` -> `copyConfiguredClaudeLogin` fails -> pre-start failure, no home | Matches (no false claim) | Matches ("When that preparation fails ... before it starts", and the `CLAUDE_CONFIG_DIR` sentence) | n/a |
| Missing, default dir, Linux | `PrepareHome` copies `~/.claude.json` if present, else fails before start | Matches ("same home as a provider job") | Matches | n/a |
| Unreadable (0640, symlink, over 1 MiB) or unparsable, `CLAUDE_CONFIG_DIR` set | Error with path and fixed text; no home; pre-start failure | Imprecise in the safe direction (Q7-N8) | Matches (the `CLAUDE_CONFIG_DIR` sentence) | n/a |
| Unreadable or unparsable, default dir | Same error, no home. A provider job would instead skip that file and continue | Imprecise in the safe direction (Q7-N8) | Not stated; "any other login" lists the kinds it means | n/a |
| Every path | `defer CleanupHome` right after the home exists; no `SyncsLogin` home, no sync job, nothing copied back | Matches | Matches | Matches ("never written back") |

Q7-F2 is resolved: the security sentence is now scoped to the long-lived login and the fallback home is described correctly. Q7-N6 and Q7-N7 are resolved as recorded. No doc outside this record says intake needs an API key (grep of `docs/*.md` and `README.md`).

#### Full-contract sanity pass

| ID | Status | Evidence |
|---|---|---|
| Q7-REQ-01 | implemented | `claude_prompt_only.go:22-58`: unknown mode rejected; zero mode appends `--bare`; long-lived appends `--safe-mode --setting-sources "" --disable-slash-commands`; argv order as in Design. `TestClaudePromptOnlyArgvPerLoginMode`, `TestOtherPromptOnlyAdaptersIgnoreTheClaudeLoginMode` pass. |
| Q7-REQ-02 | implemented | Long-lived env adds the three switches only (`claude_prompt_only.go:16-20, 48`); `ContainerEnvironment` allowlist `provider.go:403-406`; `containerEnvironmentKey` exact names (`isolation.go:247`). Tests pass. |
| Q7-REQ-03 | implemented | `cli_options.go:13-18`: sorted, `--bare` kept, two new options. Tests pass. |
| Q7-REQ-04 | implemented | One predicate `WorkIntakeClaudeLongLived` (`work_intake_home.go:19-22`) for the advertised digest (`work_intake_proposal_execution_config.go:32-41`) and doctor; `PrepareWorkIntakeHome` uses the same millisecond rule. Mode tests in `isolation` and `daemon` pass. |
| Q7-REQ-05 | implemented | Long-lived branch `work_intake_home.go:50-66`; single `readPrivateCredential` read (`:34`). `TestPrepareWorkIntakeHomeCopiesOnlyTheLongLivedLogin` and `...WithoutALongLivedLoginEqualsPrepareHome` pass. |
| Q7-REQ-06 | implemented | `Generate` returns before `beforeStart` and `PrepareWorkIntakeHome` for non-Docker or non-restricted (`generation.go:106-108`). `TestWorkIntakeLongLivedLoginRunsInsideTheClosedContainer` passes. Order-based proof accepted (Q7-N3). |
| Q7-REQ-07 | implemented | `defer CleanupHome` at `generation.go:162`, immediately after the home exists; no `PrepareHomeWithLogin` or sync registration on this path. `TestWorkIntakeNeverWritesTheLoginBackAndAlwaysCleansUp` passes. |
| Q7-REQ-08 | implemented | Errors in `work_intake_home.go:40-53` carry the path and fixed text only. `assertNoIntakeDisclosure` passes on all paths. |
| Q7-REQ-09 | implemented | Argv mode from `intakeHome.LongLived` (`generation.go:171`), digest over that spec (`:174-177`). `TestWorkIntakeExecutionConfigDigestFollowsTheLoginKind` and `TestWorkIntakeArgvModeFollowsTheHomeItRunsWith` pass. |
| Q7-REQ-10 | implemented | `claude_login_check.go:45-66`, rows 1 to 5 in contract order; row only when the status read succeeds. Doctor tests pass. |
| Q7-REQ-11 | implemented | `CHANGELOG.md` Fixed line under Unreleased / v0.5.3; `docs/security.md` names the replacement flags and the switches and now scopes the home sentence; `docs/configuration.md` states long-lived only, per-run copy, no write-back, no refreshing login or API key, `api.anthropic.com`. See the table above. |
| Q7-REQ-12 | implemented | Golden files untouched; Codex/OpenCode tests and the daemon intake subset pass (116). The takeover changed docs only; the code matches what the re-review verified. |

#### Findings

No blocking finding.

**Q7-N8 (non-blocking, precision, safe direction).** `docs/security.md:392-394` says that without a long-lived login the intake home "is the same home as a provider job". For an unreadable (0640, symlink, over 1 MiB) or unparsable `.credentials.json`, `PrepareWorkIntakeHome` returns an error and creates no home (`work_intake_home.go:39-46`), so intake fails before start. Without `CLAUDE_CONFIG_DIR`, a provider job would instead skip that file and continue with `~/.claude.json` (`home.go:86-90`). The doc overstates what reaches the container, never understates it, so it is not a security misstatement. Optional wording: "Otherwise, when the login file is readable or absent, it is the same home as a provider job ...; an unreadable or unparsable login file fails the run before it starts."

**Q7-N9 (non-blocking, wrap).** Edited paragraphs, checked line by line:
- `docs/security.md:387` is 81 columns (`` `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`, `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` ``). It dates from the implementation, not the takeover. The file already has 15 lines over 80 at `34145c8`.
- `docs/configuration.md:607` is a ragged 8-column line ("in. When") left by the Q7-N7 edit, and `:558` ("... no login sync runs for it. Work intake") is short after the Q7-N6 edit. Both render correctly in Markdown and stay under 80.

A re-wrap of those two paragraphs would tidy them. Not required for `done`.

Q7-N2 to N5 from the first review still stand as recorded (non-blocking).

#### Remaining (out of scope)

- L-Q7 live check with the owner (image 2.1.326): real sign-in through the copied login without `.claude.json`, structured output with `--safe-mode` and `--json-schema`, `--setting-sources ""` without `--restricted`, the hook, CLAUDE.md and skill canaries, the two `CLAUDE_CODE_DISABLE_*` switches on 2.1.326, no `sk-ant-` in `journalctl` or `docker logs`, doctor OK.
- Runtime on darwin, including the Keychain path (vet only).
- `fallow audit` before the commit (nothing committed).

## Part 3 implementation record

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-03. Uncommitted on top of `effeb02`. Status: `review_ready`. The reviewer decides each requirement.

### Execution notes and decisions

- P3-D1. Go renders both systemd files from templates embedded in `internal/herdrservice`. A test checks that the embedded copies equal `packaging/systemd/meltora-runner-herdr.service` and `packaging/systemd/meltora-runner.service.d/herdr.conf` byte for byte. The unit has two placeholders, `{{HERDR_BINARY}}` and `{{RUNNER_UID}}`. Neither file is added to the release archive, because configure writes them.
- P3-D2. The offer runs in the packaged root wrapper (`runPackagedRootCommand`), as root, before it drops to the service user. On yes it adds `--supervisor herdr` to the configure arguments, and configure saves `supervisor: herdr` in `runner.local.yaml`.
- P3-D3. `supervisor` is a new key in `runner.local.yaml` (`omitempty`), and the merge step applies it. `configure --supervisor auto|herdr|tmux|direct` sets it. `auto` is stored as an empty value. A later configure keeps it.
- P3-D4. New flag `--remove-herdr`. It disables and removes the unit and the drop-in, runs `daemon-reload`, and resets a saved `supervisor: herdr` to auto. It keeps the group and prints the `groupdel` command. It conflicts with `--supervisor` and `--no-herdr`. This is how P3-REQ-07 (uninstall) is met for a configured runner. README Uninstall also removes the herdr unit and keeps the group.
- P3-D5. The offer is skipped when:
  - `--non-interactive`, `--no-herdr` or `--supervisor` is given;
  - stdin is not a terminal;
  - the OS is not Linux, or a non-default `--state-dir` is given;
  - the runner is not enrolled.

  When the runner uses an API key, configure explains that herdr is refused in API-key mode and does not ask. When the unit is already installed, it does not ask again and points to `--remove-herdr`.
- P3-D6. Binary checks. The path is resolved with `LookPath` and `EvalSymlinks`. The file must be regular, owned by root, executable by others, and have no group or world write. Every folder above it must be a directory owned by root, with no group or world write and with `o+x`. So a binary under `/home` is refused. A missing or unsafe binary ends configure with an error that ends in "; nothing was changed".
- P3-D7. Install order: create the group if it is missing (`groupadd --system`), write the unit, write the drop-in, `daemon-reload`, `enable --now meltora-runner-herdr`. Files are written atomically (temp file and rename, mode 0644), and a target that is not a regular file is refused. If a write or the start fails, both files are removed and `daemon-reload` runs again. The group stays.
- P3-D8. The answer is read one byte at a time (at most 256 bytes), so the rest of stdin is left for configure. Only `y` or `yes` (any case) installs.
- P3-D9. Unit content beyond the contract:
  - `SHELL=/bin/sh`, so panes do not need a login shell.
  - `BindPaths=-/run/user/<uid>` and `Wants=`/`After=user@<uid>.service`, so a rootless Docker socket stays reachable from panes. This matches the runner unit's Docker drop-in.
  - No `StateDirectory=`, because the runner unit owns `/var/lib/meltora-runner`.

  The same hardening as the runner unit, checked line by line in `systemd_test.sh`.
- P3-D10. Doctor rows `herdr-service`, `herdr-socket` and `herdr-viewers-group` are shown only when the unit is installed or `supervisor: herdr` is set.
  - A missing or inactive service fails under `supervisor: herdr` and warns under `auto`.
  - A path that is not a socket fails.
  - A socket that every user can reach fails.
  - Otherwise the socket row is OK, shows the mode, uid and gid, and repeats the warning that viewers can type into job terminals.
- P3-D11. `install.sh` is unchanged. A new install test proves that a re-install and an upgrade (including a failed one) keep the herdr unit and drop-in, and do not create them.
- P3-D12. `TestSelectSupervisorModes` now asserts the exact existing error text "herdr supervisor configured but its Unix socket is unavailable" (P3-REQ-04). The runtime code did not change.
- P3-D13. Accepted: if configure fails after the herdr install, `auto` still picks herdr through the drop-in's socket. The doctor shows it, and `--remove-herdr` undoes it.
- P3-D14. `UMask=0007` also applies to direct-isolation agents that run inside herdr panes, so their new files can be read by the viewers group. Viewers can already type into those panes, so their access is already equal to the runner user's (P3-REQ-06). This does not change the security model.

### Changed paths

- New:
  - `internal/herdrservice/`, which has `unit.go`, `binary.go` and `state.go`, the embedded templates, and tests;
  - `cmd/meltora-runner/herdr_offer.go` and `herdr_offer_test.go`;
  - `cmd/meltora-runner/configure_supervisor_test.go`;
  - `internal/doctor/herdr_check.go` and `herdr_check_test.go`;
  - `internal/remoteconfig/supervisor_test.go`;
  - `packaging/systemd/meltora-runner-herdr.service`;
  - `packaging/systemd/meltora-runner.service.d/herdr.conf`.
- Changed:
  - `cmd/meltora-runner/configure_command.go`, `main.go`, `packaged_root.go` and `doctor_command.go`;
  - `internal/remoteconfig/local.go` and `merge.go`;
  - `internal/doctor/doctor.go` and `setup.go`;
  - `internal/daemon/new_test.go`;
  - `packaging/tests/systemd_test.sh` and `install_test.sh`;
  - `docs/configuration.md` (the `### Supervisor` section and the host-kept `supervisor` key);
  - `README.md` (Uninstall).
- Not touched: Q7 work-intake files and `install.sh`.

### Test evidence (2026-12-03, linux/amd64)

| Command | Result |
|---|---|
| `gofmt -l .` | no output |
| `go build ./...` | OK |
| `go vet ./...` | OK |
| `GOOS=darwin GOARCH=arm64 go vet ./...` | OK |
| `go test -race -count=1 ./cmd/meltora-runner/ ./internal/herdrservice/ ./internal/remoteconfig/ ./internal/doctor/` | 676 passed |
| `go test -race -count=1 -timeout 25m -run 'Supervisor\|Herdr\|NewFailureGates' ./internal/daemon/ ./internal/supervisor/ ./internal/config/` | 60 passed |
| `sh scripts/check.sh format vet names` | format and vet OK. names fails only on `internal/isolation/runner_helper_test.go:32` ("our-runner"). That line predates this part (last change `c09e505`), and the file is not touched. |
| `sh packaging/tests/systemd_test.sh` | "systemd boundary tests passed", including `systemd-analyze verify` on the rendered herdr unit |
| `sh packaging/tests/install_test.sh` | "service installation tests passed", including the new `herdr-kept` case |

Not run: the full `./...` race suite (memory limit, as instructed), `postinstall_test.sh` (not touched), `fallow audit` (nothing committed). No `sudo`, `systemctl`, `groupadd`, `usermod` or real configure was run on this host.

### Candidate status (Part 3; the reviewer decides)

| ID | Candidate | Evidence |
|---|---|---|
| P3-REQ-01 | met | `docs/configuration.md` `### Supervisor` and "Watching jobs on a packaged install"; error texts are copied from `selectSupervisor` |
| P3-REQ-02 | met | `systemd_test.sh` (lines, hardening parity, no `/home`, `systemd-analyze verify`), `herdrservice` unit tests |
| P3-REQ-03 | met in unit tests | `herdr_offer_test.go`, `configure_supervisor_test.go`; on a real host, not run |
| P3-REQ-04 | met | `TestSelectSupervisorModes`, `TestNewFailureGatesCloseResources`, the drop-in's `HERDR_SOCKET_PATH` |
| P3-REQ-05 | partly; needs a live check | unit `RuntimeDirectoryMode=0770`, `UMask=0007`, `Group=`; the doctor fails a socket that every user can reach. That herdr creates the socket with these bits, and that a user outside the group cannot connect, is not verified (H1). |
| P3-REQ-06 | met | `herdrViewerWarning` in the offer and in the doctor row, docs |
| P3-REQ-07 | met by `--remove-herdr` and README | removal tests in `herdr_offer_test.go`, `install_test.sh` `herdr-kept` |

### Open risks and live checks

- H1: a viewer in the group attaches with `HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock herdr` and sees a running job. This also checks the socket mode and that a user outside the group is refused.
- H2: the runner, under `ProtectSystem=strict`, connects to the socket.
- H3: a Docker-isolated job under herdr finishes as it does under `direct`.
- Not verified on a real host:
  - that `herdr server` honours `HERDR_SOCKET_PATH` and `HERDR_CLIENT_SOCKET_PATH`;
  - that herdr runs under `PrivateDevices=true` and `MemoryDenyWriteExecute=true`. If it does not, relax only those lines in the herdr unit.
- After an updater rollback to a runner without Part 3, the older runner rejects a `supervisor:` key in `runner.local.yaml`, because it reads with known fields only. The fix is to run `configure --supervisor auto` before the rollback, or to remove the key.
- Pre-existing problem, not changed here: `startingLocal` in `configure_command.go` does not keep `ProviderAPIKeys`, so configure may drop saved API keys. This is a follow-up.

### Review (Part 3)

Reviewer: fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-03. Reviewed the uncommitted diff and untracked files on top of `effeb02` against "Part 3: supervisor docs and the herdr offer (P3)", F3 to F5, D10, D16, the Exclusions and P3-D1 to P3-D14. The code, tests and checks were read and run again; the implementer's summary was not taken as evidence. No sudo, systemctl, groupadd, usermod or real configure was run, and nothing under /etc, /run, /var/lib or /opt was touched. PRODUCT.md (lines 22 and 159: herdr for "persistence, local observation, and human attachment, not workflow authority") is consistent with the contract; the planner left nothing out.

Verdict: `changes_requested`. Two blocking findings (P3-F1, P3-F2).

#### Checks run again (2026-12-03, linux/amd64)

| Command | Result |
|---|---|
| `gofmt -l .` | no output |
| `go build ./...` | OK |
| `go vet ./...`; `GOOS=darwin GOARCH=arm64 go vet ./...` | OK; OK |
| `go test -race -count=1` for `./cmd/meltora-runner/`, `./internal/herdrservice/`, `./internal/remoteconfig/`, `./internal/doctor/` (one package at a time) | all ok |
| `go test -race -count=1 -timeout 25m -run 'Supervisor\|Herdr\|NewFailureGates'` for `./internal/daemon/`, `./internal/supervisor/`, `./internal/config/` | ok, ok, ok (config: no tests match) |
| `sh scripts/check.sh format vet` | OK |
| `sh packaging/tests/systemd_test.sh` | passed. `systemd-analyze` 255 is present, so the verify step ran. A scratch run showed that verify loads the drop-in and that the test's grep catches an unknown key in the unit or in a drop-in. |
| `sh packaging/tests/install_test.sh` | passed, including `herdr-kept` |
| Mutation run on a scratch copy (deleted afterwards), 29 mutants | 28 killed. Killed: root owner of the file, `go-w` on the file, the parent walk, `o+x` on parents, the path regex, uid 0, not-regular, skipping `EvalSymlinks`, the terminal gate, the API-key gate, default answer, `--no-herdr`, `--non-interactive`, not-enrolled, rollback file removal, `Lstat` symlink refusal, file mode 0644, idempotent group creation, `--remove-herdr` keeping tmux, keeping the saved supervisor, `--supervisor` value check, `--remove-herdr` conflicts, `Local.Validate`, a remote `supervisor` key, `Merge` ignoring the key, doctor `required`, removal `disable`, warning text. Survived: the doctor socket check `&0o007` changed to `&0o002` (harmless, connect needs write). |
| herdr probe (local herdr 0.9.0, as the reviewer's user, `HOME` and the socket folder in the scratchpad, `umask 0007`, 4 s) | `herdr server` created `run/h.sock` and `run/h-client.sock` with mode `srw-------` (0600). It ignored `HERDR_CLIENT_SOCKET_PATH=run/c.sock` and derived the client socket from the API socket name. It checked for updates over the network and fetched agent manifests from herdr.dev. See P3-F1 and P3-N5. |

#### Per requirement

| ID | Status | Evidence |
|---|---|---|
| P3-REQ-01 | implemented | `docs/configuration.md` `### Supervisor`: the order herdr, tmux, direct and both error texts match `selectSupervisor` (`internal/daemon/daemon.go:483-521`); "socket exists" matches `HerdrSupervisor.Available` (Lstat plus `ModeSocket`, `internal/supervisor/herdr.go:119-125`); the API-key text matches `config/provider_api_keys.go:48` and the runtime refusal in `daemon/job_provider_api_key.go:26`; `HERDR_SOCKET_PATH` and the home fallback match `herdr.go:52-61`; isolation and the direct-under-herdr note match F5. The packaged-install subsection will need one more sentence once P3-F1 is fixed. |
| P3-REQ-02 | implemented | `packaging/systemd/meltora-runner-herdr.service` and `meltora-runner.service.d/herdr.conf`, byte-equal to the embedded copies (`TestEmbeddedTemplatesMatchThePackagingFiles`). User, Group, RuntimeDirectory, RuntimeDirectoryMode 0770, UMask 0007, both socket variables, `ReadWritePaths=/var/lib/meltora-runner` and every hardening line of the runner unit are asserted line by line in `systemd_test.sh`; no `/home` in either file; `systemd-analyze verify` runs on the rendered unit with the drop-in. |
| P3-REQ-03 | partial | Prompt conditions, default no, `--no-herdr`, `--non-interactive`, no terminal, not enrolled, other state dir, API key, missing binary, unsafe binary, group created once, idempotent re-install and `--supervisor herdr` are implemented and covered (`herdr_offer_test.go`, mutants killed). The start-failure rollback that P3-D7 claims does not work for the failures that matter (P3-F2). |
| P3-REQ-04 | implemented | The drop-in sets `HERDR_SOCKET_PATH`; `TestSelectSupervisorModes` now asserts the exact message; `auto` falls back through `selectSupervisor` unchanged. |
| P3-REQ-05 | partial (blocking) | Unit side: `RuntimeDirectoryMode=0770`, `Group=meltora-runner-viewers`, `UMask=0007`. A user outside the group cannot pass the 0770 folder. But herdr 0.9.0 makes its sockets 0600 whatever the umask (probe above), so a viewer in the group cannot connect either, and the Outcome "viewers get access through a group" fails (P3-F1). Owner and group on a real host remain `unverified` until H1; that alone would not block a code-side verification, P3-F1 does. |
| P3-REQ-06 | implemented | `herdrViewerWarning` (`cmd/meltora-runner/herdr_offer.go:59`) is printed before the question and after install; the doctor socket row and the docs **Warning** say the same; mutant on the text killed. |
| P3-REQ-07 | implemented | `--remove-herdr` disables and removes both files, reloads, keeps the group and prints `groupdel` (`herdr_offer.go:190-214`, `TestRemoveHerdr...`); README Uninstall removes the unit and the drop-in folder and keeps the group; `install_test.sh` `herdr-kept` proves re-install, failed and good upgrade keep the herdr files and do not recreate removed ones. |

Security review points with no finding:

- Binary check: `LookPath` on root's PATH, `EvalSymlinks`, then `Lstat` on the resolved file and every real parent up to `/`: root owner, no `go-w`, `o+x`, regular file. The unit's `ExecStart` takes the resolved path, so between the check and any later start only root can swap the file or a parent. No TOCTOU an unprivileged user can use.
- Unit injection: the path must match `^/[A-Za-z0-9._/+-]+$` (Go `$` is end of text, so no newline), be clean and not `/`; `%` specifiers, spaces and `..` are refused; the uid is an int above 0. The drop-in is static.
- File writes: temp file in the target folder, mode 0644, fsync, rename; a non-regular target is refused. Only root writes `/etc/systemd/system`.
- `supervisor` cannot be set remotely: `remoteFields` (`internal/remoteconfig/delivery.go:63`) rejects the key; `Merge` takes it from `runner.local.yaml` only; `Local.Validate` accepts only the five values.
- D10 holds: nothing downloads herdr.
- P3-D9 `SHELL=/bin/sh`: acceptable; panes run the runner's launch script, and a viewer's own pane would run as the runner user anyway.
- P3-D9 `BindPaths=-/run/user/<uid>`: not a widening of what viewers can reach. Under `ProtectSystem=strict` the folder is already visible read-only, and connecting to the rootless Docker socket works on a read-only mount. Viewers who can type into a pane already drive that Docker daemon, which can write anywhere the runner user can. See P3-N2 for the unconditional `Wants=user@<uid>.service`.
- P3-D14 `UMask=0007`: files created by panes in `/var/lib/meltora-runner` get group `meltora-runner-viewers` read and write, but that tree is 0700 (`StateDirectoryMode=0700` in the runner unit), so viewers cannot reach them except through the socket they already control. Agreed.

#### Blocking findings

- **P3-F1 (P3-REQ-05, Outcome, H1). Viewers in the group cannot connect: herdr makes its sockets 0600.**
  - Evidence: local `herdr 0.9.0` run with `umask 0007` and a 0770 socket folder created `h.sock` and `h-client.sock` as `srw-------`. Under the unit, the sockets would be `meltora-runner:meltora-runner-viewers 0600`, so only the runner user can connect. The doctor socket row (`internal/doctor/herdr_check.go`) reports that as OK, and the printed instructions and docs promise an attach that cannot work. The probe ran outside systemd, but `UMask=` only sets the same umask that the probe set.
  - Correction: make both herdr sockets group read-write after herdr creates them, and prove it. For example, `ExecStartPost=` with a bounded wait for `/run/meltora-runner-herdr/herdr.sock` and `herdr-client.sock` (herdr names the client socket after the API socket and ignores `HERDR_CLIENT_SOCKET_PATH`), then `chmod 0660` on both. If herdr has a setting for the socket mode, use that instead. Make the doctor socket row fail or warn when the group bits lack `rw` (`mode & 0o060 != 0o060`) or the gid is not `meltora-runner-viewers`, and say that viewers cannot attach. Correct the record's F3/H1 note on `HERDR_CLIENT_SOCKET_PATH` (herdr 0.9.0 ignores it), and keep the drop-in and docs naming only `HERDR_SOCKET_PATH`.
  - Verification: `systemd_test.sh` asserts the new `ExecStartPost` line or lines and `systemd-analyze verify` still passes; doctor tests for a 0600 socket (not OK) and a 0660 socket with the viewers gid (OK); then H1 on a host: a group member attaches, and a user outside the group gets permission denied.

- **P3-F2 (P3-REQ-03, P3-D7). A herdr that fails to start is not rolled back, and `supervisor: herdr` is saved anyway.**
  - Evidence: the unit is `Type=simple`, so `systemctl enable --now` returns success once systemd forks, before herdr runs. A failed exec, or herdr exiting at once (a binary hidden by `ProtectHome=tmpfs`, such as a root-owned folder under `/home` that `CheckBinary` accepts; or herdr refusing `PrivateDevices`/`MemoryDenyWriteExecute`, which the record lists as unverified), is not seen. `writeHerdrUnits` returns nil, configure saves `supervisor: herdr`, and after the printed restart the runner stops with "herdr supervisor configured but its Unix socket is unavailable". The same gap allows a boot race: the drop-in's `After=` waits only for the fork, so the runner can call `selectSupervisor` before the socket exists. Under `supervisor: herdr` it restarts until the socket is there; under `auto` it quietly picks tmux or direct until the next restart. The rollback also does not run `systemctl disable`, so an `enable` that succeeded and a start that failed leave the `multi-user.target.wants` link behind.
  - Correction: let start succeed only once the socket exists. The bounded `ExecStartPost=` wait from P3-F1 does this, or use `Type=exec` plus that wait. Run `systemctl disable` (errors ignored) in the rollback before the files are removed. Refuse a resolved herdr path under `/home`, `/root` or `/run/user` with a clear message, because `ProtectHome=tmpfs` hides them from the unit.
  - Verification: an offer test where `enable --now` fails asserts `disable` in the rollback calls and no `--supervisor herdr`; a `CheckBinary` test for a root-owned `/home/shared/herdr`; `systemd_test.sh` asserts the start-wait line; on a host (H2), point the unit at a binary that exits 1 and check that configure removes the files and does not save `herdr`.

#### Non-blocking findings

- P3-N1. The herdr step runs before configure checks its flags (`packaged_root.go:63-69`). `configure --remove-herdr --supervisor herdr` removes the service and then fails on the conflict, and an interactive `configure --tpyo` can install herdr and then fail on the unknown flag. Call `parseConfigureFlags(args)` at the top of `herdrConfigureStep` and return its error first.
- P3-N2. The herdr unit always has `Wants=`/`After=user@<uid>.service` and the `/run/user/<uid>` bind, also on hosts installed with `--no-rootless-docker`, where the runner unit has no such drop-in. On those hosts starting herdr also starts a user manager for `meltora-runner`. That is no new power for viewers (rootful Docker access is already root-equivalent), but it is a process the runner does not otherwise run. Render these lines only when `meltora-runner.service.d/docker-host.conf` exists, or say in the docs why they are unconditional.
- P3-N3. API-key mode with `auto` and the herdr service: the drop-in makes `auto` pick herdr, and every job that needs the key fails with "provider API key is not available on the runner host". The docs say this in general terms. Add a doctor warning when `provider_api_keys` is set and the herdr service is installed, pointing to `configure --supervisor direct` or `--remove-herdr`.
- P3-N4. Rollback risk (implementer's note): an older runner rejects `supervisor:` because `LoadLocal` uses `KnownFields(true)` (`internal/remoteconfig/local.go:95`). An automatic updater rollback right after the update to this version comes before any configure that writes the key, so the realistic risk is a manual downgrade after the owner set a supervisor. The runner then fails to start with a clear unknown-field error. Acceptable, but put it in the release notes or `docs/operations.md`, not only in this record.
- P3-N5. herdr 0.9.0 checks for updates and fetches agent detection manifests over the network at start (probe log: "update available ... waiting for explicit install", fetches from herdr.dev). It does not install, so D10 holds, but the herdr service makes outbound requests as the runner user. Document it, and turn the check off if herdr has a setting for that.
- P3-N6. The pre-existing `startingLocal` problem (configure drops `ProviderAPIKeys`) is real: `cmd/meltora-runner` never copies `ProviderAPIKeys` outside the herdr offer. Part 3 does not make it worse. The offer reads the saved file before configure runs, so it refuses correctly on the first run. A later run may offer herdr because the keys were already dropped, but the runner is then no longer in API-key mode. Keep it as a separate follow-up.

#### Required before `done`

P3-F1 and P3-F2 fixed and covered as described, the checks above run again, and a fresh review. H1 to H3 stay pending live checks after that and do not block a code-side `verified (Part 3 runner)` status once P3-F1 has its doctor and unit evidence.

### Part 3 repair 1

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-03, one directed repair pass, uncommitted on top of `effeb02`. Scope: P3-F1, P3-F2, P3-N1, P3-N3, P3-N4, P3-N5. P3-N2 and P3-N6 left as they are, as directed. No sudo, systemctl, groupadd, usermod or real configure was run, and nothing under /etc, /run, /var/lib or /opt was touched. The Q7 work-intake files were not touched.

#### Probe (local herdr 0.9.0, scratch HOME, relative socket path because of the 108-byte `sun_path` limit)

- `herdr server` creates `<sock>` and `<stem>-client.sock` as 0600 whatever the umask; `HERDR_CLIENT_SOCKET_PATH` is ignored. herdr has no setting for the socket mode.
- `chmod 0660` on both sockets after creation sticks while herdr runs.
- `HERDR_CONFIG_PATH` is honoured. With `[update] version_check = false` and `manifest_check = false` the log shows no update check and no manifest is fetched; without them the log showed "update available 0.9.5" and manifests were fetched into `~/.local/state/herdr`.
- herdr writes `$HOME/.config/herdr/herdr-server.log` and a plugins lock; for the service, HOME is `/var/lib/meltora-runner`, which the unit can write.

#### Changes per finding

- **P3-F1.**
  - Both unit copies (`packaging/systemd/meltora-runner-herdr.service`, `internal/herdrservice/meltora-runner-herdr.service`) drop `HERDR_CLIENT_SOCKET_PATH` and gain an `ExecStartPost=/bin/sh -c '...'` that waits for `herdr.sock` and `herdr-client.sock` to be sockets (up to 100 tries of `sleep 0.1`, failing at once when `$MAINPID` is gone), then `chmod 0660` on both. `TimeoutStartSec=30` bounds the whole start.
  - `herdrservice.ClientSocketPath` names the client socket.
  - Doctor socket row (`internal/doctor/herdr_check.go`) fails when the group bits lack rw (`mode&0o060 != 0o060`), and when the group `meltora-runner-viewers` is missing or its gid differs from the socket's gid; both say viewers cannot attach. `herdrservice.State` gains `GroupID`, and `Probe.Group` returns the gid.
  - Tests: `start_wait_test.go` runs the exact `ExecStartPost` script from the embedded unit against a scratch folder (waits for both sockets, then both are 0660; fails fast when `MAINPID` has exited; the bound is present). `unit_test.go` asserts the new lines and the absence of `HERDR_CLIENT_SOCKET_PATH`. Doctor cases: 0600, 0640, wrong gid, group gone, and the healthy 0660 case. `systemd_test.sh` asserts the exact `ExecStartPost` line, `TimeoutStartSec=30`, `Type=simple`, `HERDR_CONFIG_PATH` and no `HERDR_CLIENT_SOCKET_PATH`; `systemd-analyze verify` still passes.
- **P3-F2.**
  - With `Type=simple`, systemd reports the unit active only after `ExecStartPost` succeeds, so `systemctl enable --now` fails when herdr exits or the sockets never appear.
  - `writeHerdrUnits` treats any failure after the first write as failure and rolls back: `systemctl disable --now meltora-runner-herdr.service` (errors ignored), remove the unit, the drop-in and the settings file, then `daemon-reload`. The group stays and `supervisor: herdr` is not saved.
  - `CheckBinary` refuses a resolved path under `/home`, `/root` or `/run/user` (prefix with a `/` boundary, so `/homebrew` and `/opt/root` pass), naming `ProtectHome` hiding and `/usr/local/bin`.
  - Tests: start-failure rollback expects `[daemon-reload, enable --now X, disable --now X, daemon-reload]`, all three files gone, the group kept and no `--supervisor herdr`; a write failure expects `[disable --now X, daemon-reload]`; `TestCheckBinaryRefusesFoldersTheServiceCannotSee` covers root-owned `/home/shared/herdr`, `/home/herdr`, `/root/bin/herdr`, `/run/user/0/herdr`, `/run/user/1000/bin/herdr`, and accepts `/homebrew/bin/herdr`, `/opt/root/herdr`, `/run/herdr/herdr`, `/usr/local/bin/herdr`; offer-level cases for a root-owned home folder, root's home and a user runtime folder.
  - Boot race: closed for ordering. The drop-in's `After=meltora-runner-herdr.service` now waits until `ExecStartPost` has seen both sockets, so on a normal boot the runner starts after the sockets exist. Not closed for a herdr that fails to start: the runner still starts; under `auto` it picks tmux or direct until the next restart, under `herdr` it stops with the existing socket error. `docs/configuration.md` says this.
- **P3-N1.** `herdrConfigureStep` calls `parseConfigureFlags(args)` first and returns its error before anything changes; it then reads the parsed options instead of scanning args. Test `TestHerdrStepChecksTheConfigureFlagsBeforeChangingAnything`: `--remove-herdr --supervisor herdr`, `--remove-herdr --no-herdr`, `--tpyo`, `--supervisor screen`; nothing changed, no systemctl call, no argv.
- **P3-N3.** `doctor.Options.ProviderAPIKeys` (set from `len(cfg.ProviderAPIKeys) > 0` in `doctor_command.go`). Check `herdr-api-key` warns when keys are set and the supervisor resolves to herdr: `herdr`, or `auto`/empty with the herdr socket present as a socket. The text names `configure --supervisor direct` and `configure --remove-herdr`. Tests cover explicit herdr, auto and empty with the service, empty with a manual herdr socket, empty without a socket, direct, tmux, and no keys; `configure_supervisor_test.go` asserts the option is passed.
- **P3-N4.** `CHANGELOG.md` Unreleased / v0.5.3 Upgrade notes and `docs/operations.md` "Updates and the updater": an older runner refuses `supervisor:`; before a manual downgrade run `configure --supervisor auto` (saves it empty) or remove the key; the automatic rollback right after an update comes before any configure that writes the key.
- **P3-N5.** New embedded `internal/herdrservice/herdr.toml` (`version_check = false`, `manifest_check = false`) is written to `/etc/meltora-runner-herdr.toml` (root, 0644) and set with `Environment=HERDR_CONFIG_PATH=`. `TestConfigTurnsOffHerdrNetworkChecks` covers it. `docs/configuration.md` says what herdr does without the file and that it installs nothing. `--remove-herdr` and the rollback remove the file; README Uninstall lists it.

#### Decisions

- Settings file at `/etc/meltora-runner-herdr.toml`, not in `/etc/meltora-runner/`: that folder is 0750 `root:meltora-runner`, and the herdr unit runs with `Group=meltora-runner-viewers`, so it may not be able to read it.
- `ExecStartPost` bound: 100 × 0.1 s (about 10 s), inside `TimeoutStartSec=30`. `kill -0 $MAINPID` makes an exiting herdr fail the start at once.
- Rollback uses `disable --now`, so a unit that started and then failed is also stopped.
- The doctor socket rule checks group rw and gid; the old `&0o007` other-bits rule stays.

#### Commands and results (2026-12-03, linux/amd64)

| Command | Result |
|---|---|
| `gofmt -l .` | no output |
| `go build ./...` | OK |
| `go vet ./...`; `GOOS=darwin GOARCH=arm64 go vet ./...` | OK; OK |
| `go test -race -count=1` for `./cmd/meltora-runner/`, `./internal/herdrservice/`, `./internal/remoteconfig/`, `./internal/doctor/` (one package at a time) | ok, ok, ok, ok |
| `go test -race -count=1 -timeout 25m -run 'Supervisor\|Herdr\|NewFailureGates'` for `./internal/daemon/`, `./internal/supervisor/`, `./internal/config/` | 60 passed in 3 packages |
| `sh scripts/check.sh format vet` | OK |
| `sh packaging/tests/systemd_test.sh` | systemd boundary tests passed |
| `sh packaging/tests/install_test.sh` | service installation tests passed |

#### Not verified here

- H1 to H3 on a real host: `ExecStartPost` under the unit's hardening, a group member attaching, a user outside the group refused, herdr under `PrivateDevices`/`MemoryDenyWriteExecute`, and a binary that exits 1 being rolled back (H2).
- That `/bin/sh` `sleep` accepts `0.1` on the target host (GNU coreutils and busybox do; strict POSIX `sleep` takes integers only).

### Re-review (Part 3, repair 1)

Reviewer: a second fresh `develop-reviewer`, Opus 5.5 (`claude-opus-5-5`), 2026-12-03. Reviewed the whole uncommitted diff plus the untracked files on top of `effeb02` against the full Part 3 contract (design, P3-REQ-01 to P3-REQ-07, H1 to H3), F3 to F5, D10, D16, P3-D1 to P3-D14, "Review (Part 3)" and "Part 3 repair 1". The code was read; the record was not taken as evidence. No sudo, systemctl, systemd-run, groupadd, usermod or real configure was run, and nothing under /etc, /run, /var/lib or /opt was touched. PRODUCT.md lines 22 and 159 (herdr for persistence, local observation and human attachment, not workflow authority) still match the contract.

#### Verdict

`done` on the code side. P3-F1 and P3-F2 are resolved. No blocking finding remains. H1 to H3 stay pending live checks; the parts that need them are marked `unverified` below and do not block the code-side status, as agreed in "Review (Part 3)". P3-RR-N1 is a real but rare, fail-closed race; fixing it in the same commit is recommended (a two-condition change to the start wait).

#### Commands and results (2026-12-03, linux/amd64)

| Command | Result |
|---|---|
| `go test -race -count=1` for `./cmd/meltora-runner/`, `./internal/herdrservice/`, `./internal/remoteconfig/`, `./internal/doctor/` (one at a time) | ok, ok, ok, ok |
| `go test -race -count=1 -timeout 25m -run 'Supervisor\|Herdr\|NewFailureGates'` for `./internal/daemon/`, `./internal/supervisor/`, `./internal/config/` | ok, ok, ok (config: no tests match) |
| `go vet ./...`; `GOOS=darwin GOARCH=arm64 go vet ./...` | OK; OK |
| `gofmt -l .`; `go build ./...` | no output; OK |
| `sh scripts/check.sh format vet` | OK |
| `sh packaging/tests/systemd_test.sh` | passed (includes `systemd-analyze verify` on the rendered unit with the drop-in) |
| `sh packaging/tests/install_test.sh` | passed |
| `/bin/sh -c 'sleep 0.1'` (`/bin/sh` is dash, `sleep` is GNU coreutils) | OK |
| herdr 0.9.0 probe 1, own user, scratch HOME and a 0770 socket folder, `umask 0007`, `HERDR_CONFIG_PATH` set to the shipped settings, `strace` on socket calls, 6 s, process gone afterwards | Syscall order per socket: `bind`, `listen`, then `chmod(path, 0600)`: API socket bind at .386158, chmod at .387963; client socket bind at .548512, chmod at .548614. Both sockets 0600; after `chmod 0660` both stayed `srw-rw----` while herdr ran. No `update`/`manifest` lines in the log, no `~/.local/state/herdr`, and zero `AF_INET`/`AF_INET6` sockets in the trace. |
| herdr 0.9.0 probe 2, no settings file, plus the classic TUI client under a pty with `strace -e connect` | Without the settings file the log shows `update.check.start`, "update available 0.9.5 ... waiting for explicit install" and a manifest fetch; so the two keys are honoured through `HERDR_CONFIG_PATH`. The TUI client connects to `herdr-client.sock` first, then `herdr.sock`: a viewer needs both sockets. |
| Mutation run on a scratch copy (deleted afterwards), 26 mutants | 23 killed: start wait without `kill -0`, without the 100-try bound, without waiting for the client socket (killed by `systemd_test.sh` only), without chmod of the client socket, chmod 0640, no `TimeoutStartSec`, `HERDR_CLIENT_SOCKET_PATH` re-added, `HERDR_CONFIG_PATH` dropped, `version_check = true`, no `/home` refusal, no `/run/user` refusal, prefix without the `/` boundary, rollback without `disable`, rollback without `daemon-reload`, settings file not in the removal list, settings file not written, enable failure not rolled back, flags not checked first, `--remove-herdr` keeping the settings file, doctor gid check off, doctor `herdr-api-key` ignoring `auto`, doctor command not passing API keys, probe not reading the gid. 3 survived: doctor `&0o060 != 0o060` changed to `&0o020 == 0` (equivalent: connecting needs only write); doctor `!GroupExists ||` dropped (equivalent: a missing group leaves `GroupID` at -1, which never equals a socket gid); `resolvesToHerdr` dropping `IsSocket` (test gap, P3-RR-N3). |

#### Per requirement

| ID | Status | Evidence |
|---|---|---|
| P3-REQ-01 | implemented | `docs/configuration.md` `### Supervisor`: order herdr, tmux, direct and both error texts match `selectSupervisor`; `HERDR_SOCKET_PATH` and the home fallback match `internal/supervisor/herdr.go`; API-key refusal matches `config/provider_api_keys.go` and `remoteconfig` `Merge` (`TestMergeRefusesHerdrWithAProviderAPIKey`). The packaged-install part now names both sockets, the 0600-then-0660 step, that herdr ignores `HERDR_CLIENT_SOCKET_PATH`, the boot order and the settings file. Boot-order claim checked: the drop-in's `After=` waits for the herdr start job, which includes `ExecStartPost`, and the drop-in has no `Requires=`, so a failed herdr does not keep the runner down. Network claim checked by probe 1 (no INET socket with the settings file) and probe 2 (checks without it). |
| P3-REQ-02 | implemented | Both unit copies byte-equal (`TestEmbeddedTemplatesMatchThePackagingFiles`). `systemd_test.sh` asserts User, Group, RuntimeDirectory, mode 0770, UMask, `HERDR_SOCKET_PATH`, `HERDR_CONFIG_PATH`, the exact `ExecStartPost` line, `TimeoutStartSec=30`, `Type=simple`, no `HERDR_CLIENT_SOCKET_PATH`, hardening parity with the runner unit line by line, no `/home`, a 4-line drop-in, and `systemd-analyze verify`. |
| P3-REQ-03 | implemented (code); live start failure `unverified` (H2) | Flags parsed first (`herdr_offer.go:64`, `TestHerdrStepChecksTheConfigureFlagsBeforeChangingAnything`, mutant killed). Yes path: group once, three files written atomically (temp, 0644, fsync, rename; non-regular target refused), `daemon-reload`, `enable --now`, then `--supervisor herdr`. Any failure after the first write runs `disable --now` (errors ignored), removes unit, drop-in and settings file, `daemon-reload`, keeps the group and returns no `--supervisor` (`TestHerdrOfferRollsBackWhenTheServiceDoesNotStart`, `...WhenAFileCannotBeWritten`). `enable --now` now reflects herdr's real start because `Type=simple` stays activating until `ExecStartPost` exits 0. `CheckBinary` refuses `/home`, `/root`, `/run/user` with a `/` boundary (`binary.go:36-40`; `/homebrew`, `/opt/root` accepted; mutants killed). Missing and unsafe binaries end with "nothing was changed". |
| P3-REQ-04 | implemented | The drop-in sets `HERDR_SOCKET_PATH`; `TestSelectSupervisorModes` asserts the exact message; `auto` fallback unchanged; daemon and supervisor tests pass. |
| P3-REQ-05 | implemented (code); host ownership and refusal of outsiders `unverified` (H1) | `ExecStartPost` waits for both sockets (100 × 0.1 s, `kill -0 "$MAINPID"` fails at once when herdr is gone; `TimeoutStartSec=30` bounds the whole start), then `chmod 0660` both. It runs inside the unit's sandbox as `meltora-runner`, the socket owner, in the unit's own writable `RuntimeDirectory`; `/bin/sh`, `sleep`, `chmod` and `/dev/null` are all reachable under the hardening; `$$` escaping and the single-quoted body are correct (`systemd-analyze verify` passes, and `start_wait_test.go` runs the exact embedded script). Owner `meltora-runner` and gid `meltora-runner-viewers` follow from `User=`/`Group=`. Doctor fails a socket without group rw, with another gid, or whose group is missing (`herdr_check.go:70-75`, tests for 0600, 0640, wrong gid, group gone, healthy 0660). See P3-RR-N1 and P3-RR-N2 for the remaining race and the client-socket blind spot. |
| P3-REQ-06 | implemented | `herdrViewerWarning` printed before the question and after install; doctor OK row and docs Warning say the same. |
| P3-REQ-07 | implemented | `--remove-herdr`: `disable --now` when the unit exists, removes unit, drop-in and `/etc/meltora-runner-herdr.toml`, `daemon-reload`, keeps the group, prints `groupdel`, and the service-user configure resets a saved `herdr` to auto (`TestRemoveHerdr...`, `TestConfigureSupervisorFlagSavesKeepsAndResetsTheSupervisor`). README Uninstall disables the herdr unit and removes all three files and keeps the group. `install_test.sh` `herdr-kept` covers re-install and upgrade. |

#### Checks the master asked for

- `ExecStartPost` script: bounded (about 10 s of sleeps plus `TimeoutStartSec=30`), fails at once when herdr exits (`kill -0` as the same user; `ProtectProc=invisible` does not affect `kill`; systemd also stops the start itself when the main process dies in `start-post`). `$MAINPID` is set by systemd for control processes such as `ExecStartPost` once the main PID is known, which is right after fork under `Type=simple`; if it were ever empty, `kill -0 ""` fails and the start fails closed (H2 confirms). Quoting is safe: no nested single quote (the test checks), every `$` doubled, no `%` specifier. `sleep 0.1` works with dash plus GNU coreutils (Debian and Ubuntu) and busybox. Race: see P3-RR-N1.
- `HERDR_CLIENT_SOCKET_PATH` is gone from both unit copies, the drop-in and the docs; the record's F3 note is corrected.
- `/etc/meltora-runner-herdr.toml`: written by root through `writeSystemdFile` (temp file in `/etc`, 0644, fsync, rename; a symlink or other non-regular target is refused), readable by the service (`ProtectSystem=strict` keeps `/etc` readable; 0644 needs no group). Removed by `--remove-herdr`, by the rollback and by README Uninstall. Placing it at the top of `/etc` adds no risk I can find: only root can create files there, the name is specific to this product, and the stated reason (the 0750 `root:meltora-runner` folder is unreadable to a process whose primary group is `meltora-runner-viewers`, and `meltora-runner` is not given supplementary groups by systemd beyond its own memberships) holds.
- Rollback sequence: `disable --now`, file removal, `daemon-reload`, group kept, supervisor not saved; all asserted by tests and mutants.
- Flags are validated before the herdr step; `--remove-herdr` conflicts are refused before anything changes.
- Doctor: socket group and gid checks and the `herdr-api-key` warning are present and tested (one test gap, P3-RR-N3).
- CHANGELOG `Unreleased / v0.5.3` and `docs/operations.md` carry the downgrade note; it matches `LoadLocal`'s known-fields read.

#### Non-blocking findings

- **P3-RR-N1. The start wait can lose a race with herdr's own `chmod 0600` (P3-REQ-05).** Probe 1 shows herdr does `bind`, `listen`, then `chmod 0600` on each socket. Between `bind` and herdr's chmod the socket already exists (mode 0770 under `UMask=0007`), so `[ -S ]` can pass, and if the script's `chmod 0660` lands before herdr's chmod, herdr's 0600 wins. The unit is then active with a 0600 socket. The window is about 0.1 ms for the client socket (the API socket is safe because the script also waits for the client socket, created about 160 ms later), and the script must fork `chmod` inside it, so it needs herdr's thread to stall; rare, and it fails closed (stricter, not wider). Fix (deterministic, recommended in the same commit): wait until both sockets exist and already have mode 0600, then chmod, for example `until [ -S A ] && [ -S B ] && [ "$$(stat -c %a A)" = 600 ] && [ "$$(stat -c %a B)" = 600 ]; do ...`. Update `start_wait_test.go` to create a socket with mode 0770, check the wait keeps waiting, then chmod it to 0600 and check it finishes with 0660; update the exact line in `systemd_test.sh`.
- **P3-RR-N2. Doctor checks only `herdr.sock`, not `herdr-client.sock`.** Probe 2 shows the classic TUI client connects to `herdr-client.sock` first, so a 0600 client socket (P3-RR-N1, or a later herdr change) blocks every viewer while doctor reports the socket row OK. Read `herdrservice.ClientSocketPath` in `Probe.Read` when the unit is installed and apply the same mode and gid rules to it (one more row or one combined row), with a test for a 0600 client socket next to a 0660 API socket.
- **P3-RR-N3. Test gap in `resolvesToHerdr`.** A path that exists but is not a socket would still raise `herdr-api-key` if `IsSocket` were dropped (mutant survived). Add one case: `auto`, API keys, `Socket{Present: true, IsSocket: false}` gives no warning.
- **P3-RR-N4. On older systemd the failed-start rollback may wait.** With `Restart=always`, systemd before v254 (for example Ubuntu 22.04, v249) keeps the start job running through automatic restarts until `StartLimitBurst=5` within 300 s is hit, so `systemctl enable --now` returns only after about five tries (each up to about 10 s of waiting plus `RestartSec=5`), roughly a minute; newer systemd fails the job at the first failure. I am not certain of the exact version boundary; H2 on the target distribution shows it. Either way the call returns an error and the rollback runs. If it is slow, mention the wait in the configure message or the docs.
- **P3-RR-N5. `--remove-herdr` with `--state-dir` does not touch the service.** `herdrConfigureStep` returns before the removal when `--state-dir` is given, but the service-user configure still resets the saved supervisor in that folder. Edge case (a non-default state dir is not the packaged runner); either refuse the combination in `parseConfigureFlags` or document it.
- P3-N2 (unconditional `user@<uid>.service`) and P3-N6 (`startingLocal` drops `ProviderAPIKeys`) stay open as directed in repair 1.

#### Still needs live checks (owner approval)

- H1: a group member attaches with `HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock herdr`; a user outside the group gets permission denied; `ls -l /run/meltora-runner-herdr` shows `meltora-runner meltora-runner-viewers` and 0660 on both sockets.
- H2: the runner connects under `ProtectSystem=strict`; `ExecStartPost` succeeds under the unit's hardening (`$MAINPID` set, `PrivateDevices`, `MemoryDenyWriteExecute`); a unit pointed at a binary that exits 1 makes configure roll back (and how long that takes, P3-RR-N4).
- H3: a Docker-isolated job under herdr finishes as under `direct`.

### Part 3 pre-commit fixes

Implementer: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-03, uncommitted on top of `effeb02`. Scope: P3-RR-N1, P3-RR-N2, P3-RR-N3, P3-RR-N5. P3-RR-N4, P3-N2 and P3-N6 left as directed. The Part 3 status is unchanged. No sudo or systemctl was run and nothing under /etc, /run, /var/lib or /opt was touched.

- **P3-RR-N1.** Both unit copies: the `ExecStartPost` loop now also waits until `stat -c %%a` reports `600` for `herdr.sock` and `herdr-client.sock`, so the script's `chmod 0660` runs only after herdr's own chmod. It keeps the 100 × 0.1 s bound and the `kill -0 $MAINPID` exit. `%` is doubled because `%a` is a systemd specifier; `systemd-analyze verify` passes. `start_wait_test.go` turns `%%` back into `%`, creates both sockets with mode 0770 and checks that the wait keeps going, sets `herdr.sock` to 0600 and checks that it still waits, sets `herdr-client.sock` to 0600 and expects both at 0660. The script tests skip on non-Linux hosts, because `stat -c` is GNU. `systemd_test.sh` asserts the new exact line.
- **P3-RR-N2.** `herdrservice.State.ClientSocket`, which `Probe.Read` fills from `ClientSocketPath` when the unit is installed. A new doctor row, `herdr-client-socket`, shown when the unit is installed, uses the same rules as `herdr-socket` through the shared `socketAccessCheck`: not a socket, open to other users, no group read and write, wrong or missing group. A missing client socket gives a Warn that says viewers cannot attach. Tests: the healthy case, a missing client socket, not a socket, mode 0666, mode 0600 under `auto` with the API socket at 0660, a wrong gid, the group gone, and no row without the unit. `state_test.go` covers the probe with and without the unit.
- **P3-RR-N3.** New case in `TestHerdrChecksWarnWhenAnAPIKeyRunnerWouldUseHerdr`: `auto`, API keys, and `Socket{Present: true, IsSocket: false}` give no `herdr-api-key` warning.
- **P3-RR-N5.** `herdrConfigureStep` refuses `--remove-herdr` with a `--state-dir` other than `/var/lib/meltora-runner/state`. The error names both folders, says nothing changed, and gives the command without `--state-dir`. Nothing changes: no systemctl, no file removed, no service-user configure. `--remove-herdr --state-dir /var/lib/meltora-runner/state` now removes the service, where it used to skip it. Tests `TestRemoveHerdrRefusesAnotherStateDirectory` and `TestRemoveHerdrAcceptsThePackagedStateDirectory`. `docs/configuration.md` states the refusal, the new doctor row and the wait for herdr's 0600.

Test-first evidence: the state test failed to build without `State.ClientSocket`. Both `RemoveHerdr` state-dir tests failed: the error was nil, and nothing was removed. The new start-wait test asserts a wait at mode 0770, which the old script, finishing on `[ -S ]` alone, does not do.

| Command | Result |
|---|---|
| `go test -race -count=1 ./internal/herdrservice/` | ok (the `StartWait` tests ran, not skipped, `-v` checked) |
| `go test -race -count=1 ./internal/doctor/` | ok |
| `go test -race -count=1 ./cmd/meltora-runner/` | ok |
| `gofmt -l .` | no output |
| `go build ./...` | OK |
| `go vet ./...`; `GOOS=darwin GOARCH=arm64 go vet ./...` | OK; OK |
| `sh scripts/check.sh format vet` | OK |
| `sh packaging/tests/systemd_test.sh` | systemd boundary tests passed |
| `sh packaging/tests/install_test.sh` | service installation tests passed |

## CONFIGURE-KEEPS-API-KEYS (3 December 2026)

Part 3 committed as `06e5565`. The reviewer's side finding reproduced: `startingLocal` in `cmd/meltora-runner/configure_command.go` copied every saved `runner.local.yaml` field except `provider_api_keys`, so re-running `configure` on an API-key runner dropped the key source and the next start fell back to the login.

- Failing test first: `cmd/meltora-runner/configure_api_keys_test.go` (`TestConfigureKeepsSavedProviderAPIKeys`) configures a runner, saves `provider_api_keys.claude.env`, re-runs `configure --non-interactive`, and asserts the source survives. Before the fix it failed with `map[]`.
- Fix: `startingLocal` keeps `ProviderAPIKeys`. Every other `Local` field was already carried.
- Docs: the host-kept list in `docs/configuration.md` names `provider_api_keys`; CHANGELOG has a Fixed entry.
- Checks: `go test -race ./cmd/meltora-runner/` 375 passed; `go vet ./...` OK; gofmt clean.

## Live sitting binary (3 December 2026)

rc.2 was never installed, so the whole live sitting runs on 0.5.3-rc.3 built from `91fba28` (runner sha256 `de6d45cb45f6de788743f98393cc6021391bee83d7dc15ef44b713cc10987822`, updater `81741b0afd84642ee8daea9a6c607d8192eaf1a5c6b80f7374a2d45d9c57d7d4`, trust roots `844b93fc…`). Order: L1–L6, L-Q7, H1–H3, L7 last. Before H1 the owner copies herdr from `~/.local/bin/herdr` to the root-owned `/usr/local/bin/herdr`, because the configure offer refuses a binary under `/home`.

## INSTALL-EMPTY-UPDATER-CONFIG (3 December 2026)

Found in step 0 of the live sitting: the owner ran `sudo sh packaging/install.sh --no-auto-update --version 0.5.3-rc.3 …` from the worktree. A source checkout has only `packaging/updater.yaml.tmpl`, so `sed` printed "can't read …/packaging/updater.yaml" twice. In `install_updater_config`, `with_enabled "$shipped" "$enabled" | replace_update_file updater.yaml` hid the `sed` failure, the pipeline's status was the successful write, and `/etc/meltora-runner/updater.yaml` became empty. The report line showed "automatic updates: off" without a channel. The master is repairing the host with a rendered file.

- Failing test first, in `packaging/tests/install_test.sh`: a package with only `updater.yaml.tmpl`, on a fresh host and on an upgrade from 1.2.3, must fail with the render instruction and leave `fake_snapshot` unchanged. A package whose `updater.yaml` still holds `__MELTORA_RUNNER_UPDATE_ENABLED__` must fail the same way. Before the fix the installer succeeded on the fresh host.
- Fix in `packaging/install.sh`: `check_shipped_updater_config` runs before any change (next to `check_rootless_prerequisites`). It refuses a missing or symlinked `updater.yaml`, a file with a `__MELTORA_RUNNER_UPDATE_` placeholder or no `channel`, and an `enabled` other than `true` or `false`, and says nothing was changed. `install_updater_config` renders into a variable, fails when `sed` fails or the result is empty, and only then writes.
- Docs: `docs/operations.md` explains how to render `updater.yaml` for a source-checkout install. CHANGELOG has a Fixed entry with the host repair.
- Checks: every `packaging/tests/*_test.sh` passes, except `release_artifacts_test.sh`, which needs a built release archive in `dist/` and does not run in a worktree.
- Follow-up `0a79eb9`: `.gitignore` lists `/packaging/updater.yaml`. Releases render into `.release/updater.yaml`.

## RUNNER-SIGTERM-EXIT-STATUS (3 December 2026)

Seen live: stopping 0.5.0 with `systemctl stop` logged `error: context canceled` and exit status 1/FAILURE. rc.3 had the same path: `cmdStart` cancels its context on SIGTERM or SIGINT, `transport.Client.Run` returns `ctx.Err()`, and `main` reports it as an error. The bug predates this branch. Master decision: fix it in the final v0.5.3 build, with no rc.4 for the sitting. The clean stop is checked when the host updates to v0.5.3.

- Test first: `TestStartCommandCancelsTheDaemonStartOnSIGTERM` now expects `nil`; it returned `context.Canceled` before. `TestStoppedBySignalOnlyClearsACancellationThatTheSignalCaused` covers a wrapped cancellation, another error after the signal, a cancellation without a signal, and a deadline.
- Fix: `stoppedBySignal` in `cmd/meltora-runner/main.go` returns `nil` only when the signal context is done and the error is `context.Canceled`. It wraps both `newStartDaemon` and `Daemon.Run`.
- Checks: `go test -race ./cmd/meltora-runner/` 376 passed; `go vet` for linux and darwin/arm64 OK; gofmt clean.

## SETUP-TOKEN-RENDERER-CAPTURE: L1 failed on rc.3 (3 December 2026)

L1 on rc.3: the browser sign-in succeeded and claude.ai issued a long-lived token, but `configure` printed `[hidden]` and failed with "the sign-in ended without a long-lived token". Nothing was saved. The issued token is orphaned and must be revoked at claude.ai/settings.

- Cause: Claude Code's renderer does not print spaces between words. It moves the cursor to an absolute column instead (`Welcome\x1b[9Gto\x1b[12GClaude`), and redraws frames differentially (`\r\x1b[1C\x1b[1A`) inside sync output (`\x1b[?2026h`/`l`). This was verified on the raw first-screen bytes of a local 2.1.335 `claude setup-token` run (no sign-in, no token). The capture matched the raw bytes "Long-lived authentication token created", which never occur in the stream, so it never started collecting. The token row itself has no spaces, so the raw `sk-ant-` check hid it and printed `[hidden]`.
- Why the tests missed it: there were no recorded 2.1.326 output fixtures. The fixtures were synthetic and printed the frame with literal spaces, as the record's L1 item already warned ("must find the token on a 2.1.326 run"). The screen layout came from the Claude Code bundle; the byte encoding was never checked.
- Reproduction: the rc.3 capture, fed a renderer-style stream with a fake token, returns `ErrSetupTokenNotShown` and forwards `[hidden]`. `TestClaudeSetupTokenReadsAFrameDrawnWithColumnMoves` fails on the rc.3 code with exit 1 and passes after the fix.
- Fix: `internal/claudelogin/terminal_screen.go` is a small terminal screen (cursor moves G, C, D, A, B, E, F, H, d, erase J, K, X, save and restore, `\x1b[r` homing, OSC and DCS strings skipped, UTF-8, at most 512 by 512 cells, no autowrap because the renderer places every row itself). `SetupTokenCapture` feeds every byte to it and, after each drawn character, checks that row with spaces removed for the success line, the "Your OAuth token (valid for" line or `sk-ant-`. From that byte on nothing is forwarded. It then forwards a reset for the terminal modes Claude Code had turned on (sync output, colour, hidden cursor, bracketed paste, focus events, modifyOtherKeys, the kitty keyboard push), because Claude Code's own reset on exit is no longer forwarded, followed by a line clear, or `[hidden]` when it stopped on `sk-ant-`. `Token()` reads the rendered rows between the "Your OAuth token (valid for …):" row and the "Store this token securely" row. After hiding it reads at most 256 KiB more.
- Tests: renderer-style fixtures with a fake token (column moves, sync output, OSC 8 with ids, differential redraw, the token row drawn contiguously, in 7-character pieces, and second half first, at widths 80 and 40), each fed in chunks of 1 to 97 bytes and larger. The earlier literal-space fixtures stay. Further tests cover the terminal reset, the bounds, and the screen's cursor handling.
- Checks: gofmt clean; `go vet ./...` for linux and darwin/arm64 OK; `go test -race -p 2 ./...` 8044 passed in 64 packages after the review fixes.
- Review (fresh develop-reviewer, 3 December 2026): approve, with five should-fix findings and three nits, all applied before the commit.
  - A drifted screen could yield a wrong token that still passed `CheckSetupToken`. `Token()` now requires the `sk-ant-` prefix and only `[A-Za-z0-9_-]`. Every token row except the last must have the same length, and the last row may not be longer.
  - `ESC[3J` cleared the captured frame; it now clears nothing, because it only clears the scrollback.
  - Terminals narrower than 36 columns failed. The intro line may now wrap, and the rows are matched by their start ("Your OAuth", "Store this"). Tested at widths 36, 35, 30, 20 and 12.
  - Marker matching allocated a string per drawn character. It now matches on the row's cells without allocating.
  - The reset also covers the alternate screen, mouse modes 1000/1002/1003/1005/1006/1015, cursor-key mode and keypad mode.
  - Nits: CAN and SUB cancel an escape sequence; cursor moves clamp at the last row, and only line feeds scroll; the ending clears to the end of the screen (`\r\x1b[J`).
  - Still open, as the reviewer recommended: a golden fixture recorded from a real success stream with a fake token substituted. Relative moves right after a full-width row are not modelled.
- The live sitting moves to rc.4. L1 is repeated first.

## Live sitting on rc.4 (3 December 2026)

Results as relayed by the master session from the owner's runs on the workstation runner (`0.5.3-rc.4`, image with Claude Code 2.1.326).

- L1: passed. `sudo meltora-runner configure --sign-in` captured the token from the 2.1.326 screen, printed "Long-lived Claude login saved" and "Signed in to Claude Code". Doctor was OK, with `claude-login-sync` long-lived for 364 days and the expected `auto-update` Warn. A long pause after "saved", while the sign-in container closed and doctor ran, led to wait messages in `fac33f4`.
- L2: passed. The stored login has mode 0600 and the runner's uid, prefix `sk-ant-oat01-`, length 108, only the expected characters, no `refreshToken`, scopes `[user:inference]` and `expiresAt` 364 days ahead.
- Note: `runner.local.yaml` still has a `CLAUDE_CONFIG_DIR` from an earlier sitting. The current code fills the provider directory only when the value is empty, so this is not a bug.
- L3, L4, L6, H1 to H3 and L7: pending.
- Finding (UX): the sitting steps passed `--state-dir /var/lib/meltora-runner`. On a packaged install the state is in `/var/lib/meltora-runner/state`, and plain `sudo meltora-runner doctor` already uses it. With the parent folder, doctor says "this runner is not enrolled; run meltora-runner enroll first", which sends the owner the wrong way. Follow-up: when the given state folder has no enrollment but a `state/` subfolder with one, name that path in the error.
- L5: not run. It needs a real subscription usage limit and stays open until one occurs.
- L-Q7: blocked. Prompt-only work intake needs `job_network: restricted` on a labelled, egress-enforced Docker network and a root policy agent at `/run/our-runner-egress/policy.sock` that holds the egress lease (`docs/operations.md`, "Restricted egress networks"). No such agent ships with the runner and none exists on this host, so intake fails closed there whatever the login. Decision (master, 3 December 2026): record it as blocked and ship v0.5.3 with intake not proven live. Follow-up ticket WORK-INTAKE-LIVE runs L-Q7 on a host with a verifier. The risk is bounded, because intake cannot be enabled in production without that verifier either.
- L7 expectation: `claude-login-sync` checks only the local file (expiry and scope), and no doctor check calls Anthropic, so doctor is expected to stay OK after a revoke. Decision (master, 3 December 2026): L7 passes when the job fails within seconds with a clear provider authentication failure. If doctor stays OK, that is recorded as a finding with a follow-up ticket, and no online check is added in v0.5.3.
