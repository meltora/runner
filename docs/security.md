# Security model in detail

This page describes the runner's trust boundaries, how a job runs, how Agent
Packs and prompts are handled, and how the job image sandbox works. For a short,
plain-language summary, see the [README](../README.md#security-model).

## Scope of the runner

Customer-hosted execution plane for the Autonomous Software Delivery Platform.
The runner connects outbound to the control plane, executes a single leased job
at a time in a constrained container, and reports authoritative progress through
a job-scoped MCP bridge. Customers keep their repositories, agent instructions,
Claude/Codex/OpenCode authentication, and build environment on infrastructure they own.

This repository implements the runner boundary. Jira, GitHub/GitLab/Bitbucket,
Slack, Sentry, workflow design, approvals, preview deployment, organization and
team management, and completion-state policy belong to the control plane and
its integrations.

Provider review-feedback content retrieval in protocol v1 is intentionally
limited to exact native GitHub change-request review bodies. GitLab and
Bitbucket reviewer-state events are derived, have no native content identifier,
and carry zero content bytes, so the control plane must never dispatch them for
content continuation. Those providers still support reviewer-state and comment
metadata observation; the runner does not guess a causal comment or fetch
content by matching an actor.

## Security and trust model

- The daemon opens no inbound TCP listener. Enrollment uses HTTPS and normal
  operation uses an outbound mTLS WebSocket.
- The runner identity key and certificate stay in its private state directory.
  Enrollment codes and MCP tokens are accepted from private files, not command
  arguments.
- Each job has a durable lease and monotonically checked fencing token. Duplicate
  control-plane commands, lease-renewal requests, and MCP tool calls are
  idempotent. Long-running jobs request renewal during the latter third of the
  current authority window and accept only a manifest-bound, fencing-checked
  extension from the control plane.
- Every job container runs under rootless Docker with a read-only root
  filesystem, a non-root UID/GID, PID/CPU/memory limits, private temporary
  filesystems, and either no network or the verified restricted network.
  At start the runner reads the daemon's user-namespace map from a short probe
  container on the pinned job image and picks the job user from it. Under
  rootless Docker the job user is the image's `runner` user, `10001:10001`
  (a subordinate host id such as 110000, never the runner's own uid). On an
  identity map (rootful development Docker or the Docker Desktop VM) the job
  user is the runner's own uid and gid. Any other map, a daemon owned by a
  different host user, or an image whose `runner` user is not `10001:10001`
  fails closed.
- Under rootless Docker the runner hands job trees to the job user before each
  job, check, consultation, or doctor container starts and re-owns them after
  the container has been removed. This is done by a short ownership helper
  container on the same pinned image. The helper runs as container root, which
  under rootless Docker is the runner's own unprivileged host uid. It drops
  every capability and adds back only `CHOWN` for the hand-off, plus
  `DAC_READ_SEARCH` for re-owning. It runs with `no-new-privileges`, no
  network, a read-only root filesystem, no logging, and PID and memory limits.
  It runs no job code, only a fixed `chmod`/`chown` argv over per-job
  directories under the state directory. The state directory itself, the
  identity, the journal, repository mirrors, and trusted result repositories
  are never mounted into it. Workspace roots keep group read for the runner
  while the job runs. Job homes and socket directories are owned by the job
  user alone, so the MCP token stays `0400`. A job that removes group and other
  read from its own files makes a mid-job artifact publication, check, or
  preview of those files fail closed. Re-owning runs on every exit path,
  including start failure, cancellation, timeout, lease loss, and emergency
  stop. If re-owning fails, the job is quarantined as a cleanup failure and
  the next start re-owns and removes the leftovers.
  Credential-free check and Git containers drop every capability and enforce
  `no-new-privileges`. Provider containers drop all capabilities and add back
  only `SYS_ADMIN`, `SYS_CHROOT`, `SETUID`, and `SETGID`, with an unconfined
  outer seccomp profile, so the mandatory inner Codex/Claude bubblewrap sandbox
  can start. OpenCode jobs do not receive those capabilities: the hardened
  adapter disables shell, LSP, web, custom-tool, and subagent execution and
  delegates tests to runner-owned checks. Both modes deny model tool access to
  provider credentials.
- Agent processes receive only their repository workspace, a job-specific home,
  and a read-only MCP socket/token mount. They do not receive the runner's mTLS
  identity or control-plane credentials. Under Docker isolation the job home
  receives private copies of the provider login, never a host mount: Claude
  Code's `.credentials.json` and `.claude.json` come from `CLAUDE_CONFIG_DIR`
  when `provider_environment.claude` sets it, otherwise from `~/.claude` and
  `~/.claude.json` (with the macOS Keychain as a fallback); Codex and OpenCode
  copy their default `auth.json`.
- Repository instructions such as `AGENTS.md`, `CLAUDE.md`, skills, commands,
  hooks, and MCP declarations are inventoried without execution. The provider
  may then use repository-native instructions as code owned by that repository.
  Platform overlays are delivered as signed, digest-pinned, read-only Agent
  Packs.
- Untrusted job workspaces never push directly. Git finalization occurs in a
  fresh credential-free container, produces a bundle, and the trusted host
  mirror verifies the exact commit before pushing with hooks disabled.
- Events and artifacts are written locally before upload. SQLite replay,
  monotonic keyset cursors, bounded spools, integrity checks, retry,
  acknowledgement, retention, and startup reconciliation protect against
  duplicate delivery, skipped pages, and crashes.
- Support bundles use an allowlist and exclude identities, journals,
  repositories, agent homes, tokens, and job contents.

The customer trusts its own repositories, selected agent instructions, installed
provider credentials, configured Git credentials, signed Agent Packs, job image,
and infrastructure administrators. Repository code and model output remain
untrusted with respect to the runner identity and control plane.

## Execution flow

1. The control plane sends a validated `start_job` command containing the exact
   project ID, lease ID, manifest ID/kind/digest, workflow revision, fencing
   token, ticket context, one to sixteen registered repository IDs, and
   an Agent Pack reference paired with its signed delivery authority. The
   runner rejects an unsigned, mismatched, untrusted, incompatible, or malformed
   pack before acquiring a lease or preparing a workspace, and preserves this
   immutable authority on every accepted progress, checkpoint, plan-publication,
   provider-capacity, terminal, and artifact event.
2. The daemon durably records immutable command content and a receipt state
   before applying any effect. Redelivery replays the original terminal
   acknowledgement; reuse of a command ID with changed content fails closed.
   An interrupted processing receipt is reclaimed after reconnect or restart,
   including exact-authority recovery for a start whose lease was installed
   before its acknowledgement was persisted. The daemon then acquires the
   single active lease. While the job remains active, it emits at most one durable
   `lease_renewal` request per authority window. A successful `renew_lease`
   command must repeat the owning attempt and fencing token and strictly extend
   the current expiration; the renewed window is persisted before execution
   continues.
3. Each repository is cloned from a trusted local mirror into a self-contained
   job workspace. No job receives mirror metadata or host Git credentials.
4. For each repository, the runner scans only the versioned catalog beneath the
   exact checkout and durably publishes one metadata-only
   `agent_config_discovery` event. It never executes discovered material,
   follows catalog symlinks, or publishes raw content. It then verifies the
   Agent Pack Ed25519 publication attestation, downloads the exact archive from
   an approved HTTPS origin, verifies its whole-archive SHA-256 digest, safely
   validates and extracts it, and exposes a read-only job view. Only after that
   succeeds does it prepare an isolated provider home and start a token-scoped
   Unix MCP bridge.
5. Codex, Claude, or OpenCode receives the ticket/approved plan and invokes platform MCP
   tools to publish plan revisions, progress, decisions, checkpoints, preview
   metadata, and artifact declarations. A plan-revision job retrieves the full
   reviewed base plan and structured feedback with `platform_get_job_context`;
   the potentially large context is not copied into process arguments. Provider
   hooks are non-authoritative telemetry only.

Planning tools publish the complete versioned plan content contract, not a
runner-local summary or revision number. Initial plans have no base revision;
revision plans must repeat the exact reviewed `base_revision_id` supplied in the
immutable manifest. The control plane remains the sole authority that assigns
revision numbers. Each planning attempt is durably bound to one stable event and
one idempotency key before publication, allowing crash recovery without emitting
a competing plan.
6. For build jobs, administrator-defined checks run in fresh, credential-free
   containers. Successful changes are committed and bundled in isolation, then
   imported and optionally pushed from the trusted mirror.
7. A strict `job_finished` event records only the manifest-bound authority,
   controlled terminal state/failure evidence, and optional provider session.
   It is durably queued before the local lease is released. The exact envelope
   that is journaled is also used for live delivery, so an acknowledgement loss
   cannot replay the same event ID with different bytes. Durable events replay in
   SQLite insertion order so preceding plan, progress, test, review, and artifact
   evidence cannot be overtaken by completion after reconnect. Each reconnect
   replays a finite sequence snapshot; acknowledgements may remove earlier rows
   without shifting later pages, while events appended during the pass remain
   queued for the next pass.
   Workspaces, job homes, sockets, tokens, and labeled containers are removed.
   Crash recovery reconciles an unfinished lease and queued uploads after restart.
8. Cancellation kills the complete supervised process tree. Emergency stop also
   persists the paused state so no new job starts until an explicit resume.

When a provider reports subscription-capacity exhaustion during a single-
repository build, trusted finalization commits and pushes the partial-work
branch before the runner emits recovery lineage. The capacity event includes
the exact retained lease and manifest authority, a bounded redacted provider
message, and that branch and full commit SHA plus the opaque current-attempt
checkpoint reference when a checkpoint exists. It omits recovery lineage if
finalization or publication fails. The event's resume policy is descriptive;
the control plane applies its stored project policy. Protocol v1 also omits
lineage for multi-repository jobs, because a single branch/commit pair cannot
safely represent their full change set; those attempts remain paused for manual
resolution until a versioned multi-repository lineage contract is available.
Capacity exhaustion is a resumable non-terminal condition and emits no competing
`job_finished` event; the capacity event itself is durably queued before the
runner releases its local lease.

The runner finishing a job or a merge request being merged does **not** mark a
feature Done. Merge may move the control-plane workflow to Ready for QA, but only
an authorized user action marks the work item Done.

## Signed Agent Packs

Agent Pack trust is administrator-owned runner configuration, never repository
configuration. `agent_pack_public_keys` maps an exact key ID to a canonical
base64-encoded Ed25519 SubjectPublicKeyInfo DER value. Configure
`allowed_artifact_origins` when packs are hosted somewhere other than the
control-plane HTTPS origin. Origins must be canonical HTTPS origins without a
path, query, credentials, fragment, uppercase host, trailing dot, explicit
default port, or raw Unicode hostname.

Before any provider process starts, the runner verifies the authority's exact
pack reference, provider, protocol, minimum runner version, publication digest,
and Ed25519 signature. It downloads without redirects or content transformation
under strict time/header/body limits, hashes while streaming, and publishes only
a complete 0400 archive into the private content-addressed cache. Concurrent
jobs converge through an OS-backed per-digest lock; corrupt and partial entries
are rejected or recovered, and bounded LRU pruning protects the active digest.

Extraction accepts one bounded gzip/tar stream containing only declared regular
ASCII-named files. Traversal, links, devices, FIFOs, sparse entries, set-ID bits,
duplicates, case collisions, file/directory collisions, unknown manifest fields,
digest mismatches, oversized input, and trailing payloads fail closed before the
job view is published. Docker jobs receive the resulting directory as an
explicit read-only bind mount. Direct isolation remains development-only.

## Prompt delivery

Planning, build and review-continuation prompts reach the provider CLI on
standard input, never as a command-line argument, so a prompt larger than
Linux's 128 KiB single-argument limit still starts. Claude runs with
`-p --input-format text`, Codex with a trailing `-`, and OpenCode `run` with no
message argument. The runner writes each prompt to a private file under
`<state_dir>/supervisor/prompts/` (directory `0700`, file `0600`, unique per
attempt) and points the supervisor at it: the direct supervisor opens it as the
process's standard input, and the tmux and herdr supervisors add a `<` redirect
to the command they launch. Under `isolation: docker` the `docker run -i`
client forwards that standard input; the prompt directory is never mounted into
the container. The file is removed when the agent exits or the start fails, and
leftover files are removed when the runner starts.

Before any workspace work, the runner refuses a job whose ticket summary
exceeds 1 KiB, description 256 KiB, acceptance criteria or human change request
128 KiB, required checks 64 entries, or review-feedback continuation content
its protocol limit. Before starting the provider, it refuses a built prompt
larger than 1 MiB.
Both refusals report `agent_start_failed` with the message
`agent prompt exceeds the runner size limit`, start no provider, and never log
or report prompt text.

## Internal job commands and tool names

`mcp-serve` and `hook-event` are internal job commands. Their bearer token is
read from a private file and must never be placed directly on a command line.
Hook telemetry is occurrence-only: event names come from a fixed allowlist and
provider-controlled hook payloads are consumed locally but never forwarded.
Hook events therefore carry no tool names.
Repository registration acquires the runner lock and therefore requires the
daemon to be stopped; normal repository definitions should be managed through
the root-owned configuration file.

Claude tool names reach the control plane only in sanitized logs with source
`tool_summary`. The runner reads them from Claude's `stream-json` output; Codex
and OpenCode output keeps the `agent_status` entries. An assistant event with
`tool_use` blocks becomes `Tool call: <name>` or `Tool calls: <name>, <name>`.
A user event with `tool_result` blocks becomes `Tool result: <name> <outcome>`
or `Tool results: …`. The outcome is `failed` when `is_error` is `true`,
`succeeded` when it is `false`, and `returned` otherwise. At most 8 blocks are
named; more add ` (+<k> more)` and mark the entry truncated. A name is shown
only when it exactly matches, case-sensitively, one of the Claude built-in
tools `Agent`, `Bash`, `BashOutput`, `CronCreate`, `CronDelete`, `CronList`,
`Edit`, `EnterWorktree`, `ExitPlanMode`, `ExitWorktree`, `Glob`, `Grep`,
`KillBash`, `KillShell`, `LS`, `ListAgents`, `MultiEdit`, `NotebookEdit`,
`NotebookRead`, `Read`, `ReportFindings`, `ScheduleWakeup`, `SendMessage`,
`Skill`, `SlashCommand`, `Task`, `TaskOutput`, `TaskStop`, `TodoWrite`,
`ToolSearch`, `WebFetch`, `WebSearch`, `Workflow` and `Write`, or
`mcp__platform__<tool>` for a public platform tool (not the internal hook and
tool-list tools). Any other name, including MCP tools from other servers,
shows as `unlisted tool`. A result whose call the runner did not see in the
same provider process shows as `unknown tool`. The runner matches results to calls
by `tool_use_id`, holds at most 512 IDs per job, and never forwards an ID. Tool
input, tool output, commands, file paths, exit codes and IDs are never
forwarded. They are counted as `command_argument` and `tool_output`
redactions (policy `runner-redaction-3`). Each provider output line still
produces at most one sanitized log, within the same 512-entry limit per job.
The local `agent event` log line shows the same names in a `tools` attribute,
with `name:outcome` for results.

## Standalone repository configuration discovery

The `agent_config_scan` control-plane command scans one existing project's
registered repository without creating a Work, WorkflowRun, job, or agent
process. It accepts a full `refs/heads/...` branch and control-plane identifiers;
it never accepts a repository URL, filesystem path, commit, executable, or
configuration content. The URL comes only from the administrator-managed
`repositories` map. HTTPS and SSH registrations are supported; unsafe local
repository mode does not enable this transport.

A runner advertises `agent_config_scan_transport_version: agent-config-scan-v1`
and a sorted, unique list of at most 256 eligible repository IDs only when Git
is available on Linux or macOS. Other platforms cannot advertise or execute
this command. The control plane must require this capability before dispatch.
The existing protocol version or local `scan-agent-config` CLI is not evidence
that a runner supports remote scans. The CLI remains a local inventory command.

Each attempt creates a disposable shallow bare clone, fetches the exact branch,
resolves its immutable commit, and reads raw Git tree/blob objects. No checkout,
archive attributes, repository hooks, filters, submodules, dependency installers,
or agent configuration are executed. Discovery reports metadata and hashes;
review-required and rejected entries do not grant execution approval.

Scans allow at most 512 catalog entries, 1 MiB per readable metadata file,
16 MiB total metadata reads, 16 MiB of tree output, and 100,000 tree entries.
Oversized metadata files are reported as rejected; other traversal or read
limits fail the whole scan rather than publish a partial inventory. Commands
expire within ten minutes. These are time, output, and parser bounds; they do
not impose a hard disk quota on a remote Git packfile. Operators must retain
adequate disk capacity for their trusted registered repositories.

A scan reserves the runner against jobs and other scans. Pause, emergency stop,
and shutdown cancel its context and Git transport process group. The first
result is durably journaled before command acknowledgment. Exact redelivery
reuses that result; a processing receipt without a result after interruption
finishes as `interrupted` (or `deadline_exceeded` after expiry) without repeating Git. A new explicit request is
required to scan again. Command and result digests bind the request, attempt,
project, repository, branch, lease, fence, and deadline. Repository diagnostics,
credentials, and file contents are excluded from failure results.

The runner advertises the `agent_config_content_capture_v1` protocol feature.
When an Organization has turned on content sync, the control plane adds an
unsigned `content_capture` object (`agent-config-content-v1`, 64 KiB per item,
512 KiB total) to the scan command. Only then does a discovered result carry
`item_contents`: `{path, text}` entries for accepted items, sorted by UTF-16
code units. Each text is the exact raw blob, so its SHA-256 equals the item's
reported digest. Items over the limits, items that are not UTF-8, and items
whose text changes under the runner's known-secret redaction are skipped, never
truncated. Entries are also dropped when they would push the result envelope
past 2 MiB. Without `content_capture`, results are unchanged.

## Job image and nested sandbox

The job image pins Claude Code `2.1.326`, the npm `stable` release on
26 November 2026. It declares every option the runner passes, and it knows the
current account default model (`2.1.299` logged `unrecognized_model` for
`claude-fable-5-2`). `2.1.299` was the first release with `--permission-prompts`
and `--restricted`; the earlier `2.1.221` pin rejected both, so every Claude job
exited at startup. The build fails if `claude --version` does not report the
pinned release. Build and plan jobs do not pass `--model`, so Claude uses the
default model of the signed-in account. The image also ships `ripgrep`, a dependency of the nested sandbox runtime
(`srt` refuses to start without `rg`), which Docker jobs require Claude to use.

The image carries two identical bubblewrap binaries. `/usr/bin/bwrap` stays
setuid and is the only set-ID file in the image; Codex's nested sandbox needs
it. A root-owned, non-setuid `0755` copy lives at
`/usr/local/lib/our-runner/unprivileged-bwrap/bwrap`. The build fails unless the
set-ID list is exactly `/usr/bin/bwrap` and the copy is byte-identical to it.
Setuid bwrap cannot start Claude's sandbox under the provider container's
capability set (`capset failed`), and Claude's strict mode cannot mount a fresh
`/proc` inside Docker. Claude Docker jobs therefore get the copy's directory
prepended to the container `PATH`, and the runner sets
`sandbox.enableWeakerNestedSandbox: true` in their Claude settings. Codex and
OpenCode jobs, direct isolation, and the probe and helper containers keep the
image `PATH`, and direct isolation keeps Claude's strict sandbox. The tradeoff
is that a command in Claude's weaker sandbox can see the container's process
list and command lines (paths and options, not credentials, which stay under
denied paths; agent prompts arrive on standard input, not on a command line). Other processes' environments, denied paths, `/proc/*/root`
paths into denied files, and writes outside the allowed paths remain refused,
and the outer container stays the primary boundary.
The in-image path keeps its old `our-runner` name on purpose: runner
configuration profiles pin older job image digests, and a new runner must find
its helpers where those images put them.

Claude Docker jobs also run without `CLAUDE_CODE_SUBPROCESS_ENV_SCRUB`. Claude
Code ignores `enableWeakerNestedSandbox` while that scrub is on and asks
bubblewrap for a fresh `/proc` mount, which Docker refuses (`Can't mount proc`),
so Bash could not run in any Claude Docker job. Without the scrub, Claude binds
the container's `/proc` instead. The tradeoff is that commands Claude runs
inherit its own environment; under Docker that environment holds no secret
values (`HOME`, `PATH`, the MCP socket and token file paths, and image
variables), the Claude login stays a file under denied paths, and other
processes' environments stay unreadable inside the sandbox. The scrub exists to
keep credentials delivered as environment variables, such as
`ANTHROPIC_API_KEY` or `CLAUDE_CODE_OAUTH_TOKEN`, from leaking to every command
Claude runs, so while it is off no credential may enter a Claude Docker job's
environment; today the container environment allowlist (`ContainerEnvironment`
and `containerEnvironmentKey`) enforces that. No runner job sets the scrub:
Docker jobs omit it, and direct isolation, which is development-only, runs
Claude without the hardened runtime and never set it. The provider still adds
the scrub to a hardened spec built without Docker isolation, but no runner code
path builds one.

Claude work intake runs with `--tools ""`, an empty `--mcp-config` with
`--strict-mcp-config`, and `--no-session-persistence`. Without a usable
long-lived login it also passes `--bare`, which ignores the OAuth login, so the
call cannot sign in. With a long-lived login it drops `--bare`, because `--bare`
reads only `ANTHROPIC_API_KEY` or an `apiKeyHelper`, and replaces it with
`--safe-mode` (no hooks, plugins, skills, custom commands, MCP servers,
CLAUDE.md or auto-memory), `--setting-sources ""` (no user, project or local
settings) and `--disable-slash-commands`, plus the container environment
`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`, `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`
and `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1`. These three names are the only
`CLAUDE_CODE_*` variables besides the subprocess scrub that the container
environment allowlist accepts. Managed settings in the job image still apply,
as under `--bare`. With a long-lived login the job home holds only
`.claude/.credentials.json` with the `claudeAiOauth` login. Otherwise it is the
same home as a provider job (the copied login and `.claude.json` when present),
which `--bare` never reads. Every intake home is removed after the run without
being copied back, and no login sync runs for it.

Under Docker isolation, `meltora-runner start` runs `claude --version` and
`claude --help` once in the pinned job image as the job user (no network,
read-only root, all capabilities dropped) for the configured provider and, when
enabled, the work intake proposal adapter. It refuses to start when the help
output does not declare every runner option, naming the image, the version and
the missing options, and a job whose provider and image pair was not verified
fails with `agent_start_failed` before any container starts. `doctor --config`
reports the same probe as the `job-image-provider-cli` row: OK when every
option is accepted, Fail with the missing options or the probe error, and Warn
for direct isolation or for providers without a declared option contract.
When a provider exits unsuccessfully, the `agent exited` log carries a
redacted, bounded tail of its unstructured output, and the job's failure
message names the option when the CLI reported `unknown option '<name>'`.

With a rootless Docker daemon, the Claude login exchange and the scheduled
login refresh mount the runner's own executable read-only into a container and
run it as the job user. `meltora-runner start` refuses to start, and `doctor
--config` reports the `job-runner-helper` row as Fail, when that executable is
not a regular file the job user can execute (for example a `0700` binary owned
by the runner's host user); the message names the path, its mode and owner, and
suggests `chmod 0755`. An installed runner is `0755`. The row is Skip for other
Docker user mappings, which do not use the helper.

## Preview blueprint drafts

A draft read (`preview_blueprint_draft.enabled`) looks at a repository branch
and returns a suggested preview blueprint. Nothing from the repository runs:

- Only `git` is executed, with the same fixed options as the agent
  configuration scan: a bare, depth-1 clone with an empty template and a pinned
  fetch, then `ls-tree` and `cat-file`. No working tree is written, and hooks,
  filter drivers, `core.fsmonitor`, submodules and LFS are never run or
  fetched. The temporary directory is removed after the result, on failure, on
  timeout and on panic.
- Only allowlisted setup files at most 3 directories deep are read. Symlinks,
  gitlinks, other non-regular entries and blobs over 256 KiB are counted and
  never read. A read stops at 200 files, 4 MiB or 30 seconds and then returns
  no draft at all.
- From `.env.example` and similar files only key names are kept. A key with a
  value gives a `secret_value_not_copied` finding with the key and file only.
  Every output string passes the app's live-credential detector; a match is
  dropped or turned into `needs_human`, never sent.
- Results carry a closed failure code and no Git output, URL or credential.

## Hosted preview stop and start

Stop and start (0.5.6, prepared as the never released 0.5.5) add no privilege,
mount, port, network, environment variable, image or credential:

- They run only `docker stop` and `docker start`. Each container name is
  derived from the runner ID, the preview ID and the restart plan's service
  names, then inspected. The call addresses the inspected container ID, and
  only after the container's runner and preview labels match. A container with
  a matching name and foreign labels is never touched.
- Containers keep the flags they were created with (`--cap-drop ALL`,
  `no-new-privileges`, the pids limit, the read-only app root and its tmpfs,
  mounts and networks); start never creates or recreates anything.
- The restart plan stored at deploy holds service names, health commands and
  app health checks only, never an env value, generated secret or secret
  reference.
- Results travel in the existing mTLS envelope and repeat the command's
  authority, operation and binding digests. A start reports only check ids,
  `passed` or `failed`, and times. No log line, journal row or result carries
  env values.
- The runner refuses a stop or start its signed capability does not advertise
  with `policy_denied` before it reads the preview's state.

### Run state check after a reboot

The run state check of 0.5.6 (see
[operations.md](operations.md#after-a-reboot-or-a-docker-restart)) adds no
privilege, mount, port, network, environment variable, image, credential,
capability action or configuration key:

- It is inspect only. It runs `docker inspect` on the gateway, the services and
  the app of a deployed hosted preview and nothing else: no `start`, `stop`,
  `run`, `rm`, `exec`, `port`, network or volume call.
- It inspects only names derived from the runner ID, the preview ID and the
  restart plan's validated service names. It never lists containers by a name
  pattern. A container is counted as the preview's only when its runner and
  preview labels match. A container with a matching name and foreign labels is
  inspected once and never stopped, started or removed, and it can never make
  the runner record the preview as stopped.
- It changes only the run state in the journal and, when it records
  `stopped`, writes one report record to the journal outbox in the same
  transaction. It never marks a preview
  uncertain, destroys it, or changes its expiry, restart plan or result.
- The `preview_hosted_run_state` event it sends to the app carries exactly the
  app's contract fields: `kind`, `schema_version` (1), `preview_id`,
  `organization_id`, `project_id`, `preview_key`, `idempotency_key`,
  `run_state` (always `stopped`) and `observed_at`. It carries no container ID,
  label, env value, plan content or Docker error text, and travels in the
  existing mTLS envelope. The runner validates it before storing it, and the
  app's frozen vectors pin its shape.
- Its log lines carry only the preview ID, the container roles, the old and new
  run state, a count of previews, an event ID and an answer code. They never
  carry the preview key, the idempotency key, the organization or project ID,
  plan text, a container ID, a label value or Docker error text.

## Assistant browser

The assistant browser (`assistant_browser.enabled`, Linux only) runs Chromium
on the runner host for the app's assistant.

### Isolation

- One Chromium process and one fresh profile directory per session, under
  `<state_dir>/assistant-browser/<random>/` with mode `0700`. The profile is
  deleted when the session ends and swept when the daemon starts. No host
  cookies, extensions, password stores or autofill are used.
- Chromium runs with its own sandbox; the runner never passes `--no-sandbox`
  and does not offer the browser when the sandboxed probe launch fails. The
  DevTools protocol runs over a pipe (file descriptors 3 and 4); there is no
  debugging port. The environment holds only `HOME`, `XDG_*` and `TMPDIR`
  inside the profile, `LANG` and a fixed `PATH`.
- The browser process runs as the runner's own user, in its own process group,
  which is killed when the session closes.
- Downloads and permission prompts are denied, JavaScript dialogs are
  dismissed, and popups and new windows are closed at once.
- A session ends at its deadline, on a close command, on daemon shutdown, and
  when the browser exits.

### Network policy

Two layers decide where the browser may connect:

- In the browser, every request is checked: documents and frames only to the
  preview origin, other requests only to the preview host or the subresource
  hosts the app allowed, `https` or `wss` on port 443. Anything else fails and
  is reported as a `blocked_by_policy` network error.
- Chromium can only reach the network through a loopback proxy that the runner
  starts for the session. The proxy accepts only `CONNECT` to an allowed
  host on port 443. It resolves the name itself, refuses the connection when
  any resolved address is loopback, private, link-local, shared
  (`100.64.0.0/10`), multicast, unspecified, reserved, special-use
  (`192.0.0.0/24`, benchmarking `198.18.0.0/15`, the documentation ranges
  `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24` and `2001:db8::/32`,
  discard-only `100::/64`, Teredo `2001::/32`) or an IPv6 form that embeds one
  of these, and then dials the checked address, so a DNS answer
  that changes between check and connect cannot redirect it. No production
  option allows a non-public address. The browser is always started with the
  fixed policy flags; no configuration key or code outside the browser
  package can add Chromium flags, replace the launcher or replace the proxy's
  resolver and dialer.

### Secret handling

- The preview access token is removed from every reported URL and masked in
  every text the runner sends, including its encoded forms.
- `sign_in` fills a test account only into a visible, enabled
  `input[type=password]` (and an optional text, email or tel input for the
  username) in a document with the preview origin; any other target fails with
  `sign_in_field_invalid` and nothing is filled. The field must hold focus
  (checked against its own document or shadow root) both before and after it
  is cleared; if page script moves focus, nothing is inserted. The text is
  inserted at once, without key events. If the password fill fails after the
  username was inserted, the runner clears the username field again.
- The username and password are added to the session's masker before the
  fill, so every later title, path, snapshot, console entry and network error
  in that session shows `[redacted]` instead. The runner's byte copies used
  for the fill are cleared afterwards. The credential is never logged,
  journaled, echoed in an acknowledgement or an event, or written to a support
  bundle. The command decodes it into ordinary Go strings, and the masker keeps
  string forms of it for the rest of the session; Go may keep these and other
  copies made while decoding until garbage collection.
- Screenshots are images and are not masked. A page that prints the
  credential as visible text shows it in a screenshot.
- An action that panics is reported as `page_crashed`; the runner logs only
  the session and action ids, never the panic value.

### Known limits

- Requests that only the proxy refuses (for example a connection Chromium
  opens without a page request) are logged by session id but are not reported
  to the app as network errors.
- On a hung page, an action's `action_timeout` result arrives about 2 seconds
  after its deadline, because reading the page title has its own 2-second
  limit. The app already fails the action at the deadline.
- After a click or submit the runner waits 500 ms for a navigation to start.
  This adds 500 ms to a click that navigates nowhere, and a navigation that
  starts later is not awaited (use `wait_for`).
- Element refs wrap to `e1` after `e999999`.
- A preview that resolves to a non-public address cannot be opened, including
  a local development edge.

Further hardening notes live in
[elevated-capabilities.md](elevated-capabilities.md) and
[preview-job-network.md](preview-job-network.md).
