# Setup-token login, parallel jobs and the herdr offer (RUNNER-SETUP-TOKEN-PARALLEL)

## Control

| Field | Value |
|---|---|
| ID | `runner-setup-token-parallel` |
| Kind | slice in three parts, one reviewed commit per part |
| Status | D19 change (P2-REQ-20, runner): `verified (D19 runner); live checks on a production host pending` after "D19 repair 1"; see "Re-review (D19, repair 1)", which confirms that D19-F1, D19-N1 and D19-N2 are resolved (D19-N3 accepted as a known CI caveat; D19-RR-N1 is a non-blocking follow-up in `safeio`), plus "Review (D19, P2-REQ-20)" and "D19 implementation record (runner side, P2-REQ-20)". D18 change (P2-REQ-19, runner): `verified (D18 runner)` after "D18 repair 1"; see "Re-review (D18, P2-REQ-19)", which confirms that D18-F1, D18-F2 and D18-N1 are resolved, plus "Review (D18, P2-REQ-19)" and "D18 implementation record (runner side, P2-REQ-19)". Part 2 runner before D18: `verified (Part 2 runner); live check L6 pending`: see "Re-review after repair 1 (Part 2 runner)", which confirms that R2-F1 to R2-F5 from "Review (Part 2 runner)" are resolved. Implementation record: "Part 2 implementation record (runner side)". Part 2 app side (step 11) is with another implementer. Part 1: `verified (Part 1 runner); live checks L1 to L7 pending`: see "Re-review after repair 1 (Part 1 runner)". The app side (P1-REQ-11 app schema, P1-REQ-12) and live checks L1 to L7 are not done. Q1 to Q7 were answered on 2026-12-02 (see Decisions D11 to D17). |
| Order | Part 1, then Part 2, then Part 3. Release v0.5.3 after Parts 1 and 2. |
| Risk | critical. Part 1 handles the owner's model login (a secret) and changes how it is captured and stored. Part 2 changes execution authority: leases, the journal, container cleanup and the app's dispatch gate. A defect could leak the token, kill one job when another ends, or run two jobs on one lease. Part 3 gives a Unix group control of the herdr socket, and that socket can type into job panes. |
| Complexity | complex. Part 1 adds a pty capture inside a container. Part 2 removes four single-job structures in the runner and changes the strict wire contract, a Prisma column and the runner page in the app. Part 3 adds a systemd unit and installer changes. |
| Product sources | App `PRODUCT.md`: `## Capability manifest` (line 3212, "CPU, memory, disk, and configured concurrency", "Boolean authentication readiness per agent runtime"); readiness "spare configured concurrency" (3301); RUN-01 (1765, runner capacity); lines 85-93 (Claude subscriptions on self-hosted runners, expired sign-in); line 22 and 159 (Herdr preferred supervisor, "persistence, local observation, and human attachment, not workflow authority"). No PRODUCT.md requirement ID covers `job_slots`, setup-token or live terminal watching. |
| Parent records | [runner-oauth-writeback.md](runner-oauth-writeback.md) (approach A, Q1 spike, approach B), [runner-api-key-credentials.md](runner-api-key-credentials.md) |
| Planner | Opus 5.5 (`claude-opus-5-5`), develop-planner, 2026-12-02 |
| Implementer | Part 1 runner side: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. Part 2 runner side: Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02. Both uncommitted in this worktree. D18 (P2-REQ-19): Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02, uncommitted on top of `58e3b41`. D19 (P2-REQ-20): Opus 5.5 (`claude-opus-5-5`), develop-implementer, 2026-12-02, uncommitted on top of `90e6e6f`. |
| Reviewer | Part 1 runner: fresh `develop-reviewer` (changes_requested, P1-REQ-05), then a second fresh `develop-reviewer` after repair 1 (verified), both Opus 5.5, 2026-12-02. Parts 2 and 3: pending. D18 (P2-REQ-19): fresh `develop-reviewer`, Opus 5.5, 2026-12-02, changes_requested, then a second fresh `develop-reviewer` after repair 1 (verified), Opus 5.5, 2026-12-02. D19 (P2-REQ-20): fresh `develop-reviewer`, Opus 5.5, 2026-12-02, changes_requested (D19-F1), then a second fresh `develop-reviewer` after repair 1 (verified), Opus 5.5, 2026-12-02. |
| Repair attempt | 1 (Part 1 runner, 2026-12-02); 1 (Part 2 runner, 2026-12-02) |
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
- herdr on this workstation is `herdr 0.9.0`, at `~/.local/bin/herdr`. Its binary contains `HERDR_SOCKET_PATH` and `HERDR_CLIENT_SOCKET_PATH`. It has `herdr server` (headless) and named sessions (`--session`).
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
  - `Environment=HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock` and `HERDR_CLIENT_SOCKET_PATH=/run/meltora-runner-herdr/herdr-client.sock`;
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
