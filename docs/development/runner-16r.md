# RUNNER-16R: preview blueprint draft and the assistant runner browser

## Control

| Field | Value |
| --- | --- |
| ID | RUNNER-16R `runner-16r` |
| Kind | feature (runner half of app features; six slices S1 to S6) |
| Status | in progress. S1 `done` (reviewed 8 December 2026; see "S1 review"); S2 `done` (re-reviewed 8 December 2026 after repair 1; F1 fixed, see "S2 re-review"); S3 per its own sections; S4 `done` (re-reviewed 8 December 2026 after repair 1; S4-R1-01 fixed, see "S4 re-review"; S5 must mask before truncating); S5 `done` (re-reviewed 8 December 2026 after repair 1 and the OQ-S5-1 planner correction; S5-F1 and S5-F2 fixed, see "S5 re-review"); S6 `done` (reviewed 8 December 2026, `changes_requested` with S6-F1; repaired 8 December 2026, see "S6 repair 1"; re-reviewed 8 December 2026: S6-F1 fixed, new blocking S6R-F1 on the exported `Config.ExtraArgs`, see "S6 re-review"; planner takeover 8 December 2026 corrected S6R-F1 and S6R-N1, see "S6 planner takeover"; takeover reviewed 8 December 2026 by a fresh reviewer, `done`, no blocking findings, see "S6 takeover review"); follow-ups FU-1 to FU-3 `done` (reviewed 8 December 2026 by a fresh reviewer, no blocking findings, see "Follow-ups review"); FU-4 `done` (re-reviewed 9 December 2026 after repair 1, no blocking findings, see "FU-4 re-review"); FU-5 `done` (re-reviewed 9 December 2026 after repair 1, no blocking findings, non-blocking FU5RR-1 to FU5RR-4, see "FU-5 re-review") |
| Risk | critical. S1 checks out untrusted customer repositories with a repository credential and must never run anything from them or copy a secret out of them. S2 to S6 run a real browser against untrusted preview pages, carry a short-lived preview access token and fake sign-in credentials, must keep both out of every log, journal row and report, and must enforce a network policy. |
| Complexity | complex. One new command with a deterministic detector and an exact Go port of a JavaScript credential detector (S1); a new browser engine integration with no existing code in the runner (S4, S5); an exact Go port of the app's linear-time redaction (S3). |
| Parent scope | App `docs/development/org-assistants-runner-browser.md` ("Runner protocol v1 additions", "16-R handoff", D-14, D-21, D-25, D-29 to D-31; 16a and 16b app sides `done`). App `docs/development/preview-blueprint-draft.md` ("Runner repo requirements (16-R)", items 1 to 12; PBD-01 to PBD-05, PBD-18; S5 live check waits for this release). App `docs/development/org-assistants-subscriptions.md` (14-R) and `org-assistants-preview-leases.md` (15-R): measured here and deferred (see "14-R and 15-R"). |
| Product sources | App `PRODUCT.md` via the two app records above: customer-owned execution, isolation baseline (egress denied by default, forced cleanup), DAT-02 (untrusted runner-reported data), secrets never in model, transcript or logs. |
| Planner | Opus 5.5 (`claude-opus-5-5`), `develop-planner` subagent, 8 December 2026 |
| Implementer | Opus 5.5 (`claude-opus-5-5`), `develop-implementer`; S1 implemented 8 December 2026 (`review_ready`); S2 implemented 8 December 2026 (`review_ready`); S4 implemented 8 December 2026 (`review_ready`); S5 implemented 8 December 2026 (`review_ready`); S6 implemented 8 December 2026 (`review_ready`) |
| Reviewer | Opus 5.5 (`claude-opus-5-5`), fresh `develop-reviewer` per slice; S1 reviewed 8 December 2026 (`done`, no blocking findings); S2 reviewed 8 December 2026 (`changes_requested`, F1), re-reviewed 8 December 2026 by a fresh reviewer after repair 1 (`done`, no blocking findings); S4 reviewed 8 December 2026 (`changes_requested`, S4-R1-01), re-reviewed 8 December 2026 by a fresh reviewer after repair 1 (`done`, no blocking findings); S5 reviewed 8 December 2026 (`changes_requested`, S5-F1 and S5-F2), re-reviewed 8 December 2026 by a fresh reviewer after repair 1 and the OQ-S5-1 planner correction (`done`, no blocking findings); S6 reviewed 8 December 2026 (`changes_requested`, S6-F1), re-reviewed after repair 1 (`changes_requested`, S6R-F1), planner takeover reviewed 8 December 2026 by a fresh reviewer (`done`, no blocking findings) |
| Repair attempt | S6: 1 (S6-F1, S6-N1 to S6-N4); repair failed re-review (S6R-F1), planner takeover done 8 December 2026 |
| Updated | 8 December 2026 |
| Baseline | Runner worktree `app-runner.worktrees/runner-16r`, branch `feat/runner-16r`, base `origin/main` `900b7f5` (v0.5.3 code; `packaging/release-version` and `internal/daemon.Version` still `0.5.2`). Clean apart from this record. App repository read only at `63e0d0baa` (`app/.worktrees/gitlab-integration`). |
| Release | 0.5.4 (master decision, 8 December 2026; D-01) |

## Outcome and current gap

Two app features are complete on the app side and wait for a runner that speaks their protocol:

1. **Preview blueprint draft (PBD).** A person asks for a draft blueprint from a repository; an eligible runner reads a fixed list of setup files from the repository's branch without running anything, and returns a partial blueprint plus metadata-only findings.
2. **Assistant runner browser (16a, 16b).** An organization assistant opens a real browser on the runner against the project's private preview (through the preview edge), performs bounded actions (open, click, type, select, wait, snapshot, screenshot, console, network errors, sign in with a fake test account), and receives bounded, masked results.

What exists in the runner at `900b7f5` (verified in code):

| Need | Exists today | Gap |
| --- | --- | --- |
| Protocol feature token in the signed manifest | `api/runner/v1/protocol_features.go` (`supportedProtocolFeatures`, sorted), `internal/capability/capability.go:161` sets `ProtocolFeatures` unconditionally from that list | Token list is static; PBD needs a token that depends on configuration and on the scan capability. |
| Repository scan capability and eligibility | `internal/capability/agent_config_scan.go`, `capability.go:238` (`agent_config_scan_transport_version`, `agent_config_scan_repository_ids`, Linux and macOS only), `internal/daemon/agent_config_scan_capability.go` | Reusable as is; PBD requires it. |
| Read-only repository read with a delivered credential | `internal/repo/scan_snapshot.go` (`ScanAgentConfigWithOptions`: fresh temp dir, bare shallow single-branch clone, origin check, pinned fetch, `ls-tree -r -l -z`, `cat-file blob`; hooks to `/dev/null`, attributes file `/dev/null`, no submodules, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_LFS_SKIP_SMUDGE=1`, `GIT_ALLOW_PROTOCOL`, askpass credential, bounded output, process group kill, directory removed by `defer`), `internal/repo/credential_read.go`, `internal/scanner/git_tree.go` | The tree walk and file allowlist are agent-config specific; PBD needs its own allowlist, limits and parsers on top of the same Git runner. |
| Command lifecycle precedent (lease, fence, digest, single result, stop) | `internal/daemon/agent_config_scan_command.go` (`beginAgentConfigScan`, admission reasons, deadline clamp, `finalizeAgentConfigScan`), `api/runner/v1/agent_config_scan.go`, `agent_config_scan_wire.go`, `internal/daemon/command_receipt.go` (durable receipt, content digest conflict, credential stripped from journal) | No `preview_blueprint_draft` command, event, types, validation or handler. |
| Credential detector (`looksLikeLiveCredential`) | none in Go | Full port (12 patterns, entropy rule, `$` exceptions, dialect rules). |
| Blueprint v1 validators | `api/runner/v1/preview_blueprint_v1.go` (strict v1 content, image and command rules for deploys) with pinned app vectors (`api/runner/v1/testdata/preview_blueprint_v1_vectors.json`, SHA-256 pin in `preview_blueprint_v1_test.go:52`) | Draft subset rules differ (draft command grammar, working-directory rule, registry host rule, findings); some helpers may be reusable, the draft validator is new. |
| YAML parser | `gopkg.in/yaml.v3` already in `go.mod` | Alias count and tag checks must be added on `yaml.Node`. |
| Browser engine, CDP client, browser network policy | none (`grep -ri chromium` finds only an unrelated reference in `internal/elevatedcapability/command_reference.go`) | Everything in S4 and S5. |
| Assistant browser capability fields | none in `api/runner/v1/capability.go` (the struct ends `ElevatedCapabilityTransportVersion`, `ProtocolFeatures`, ...) | Three fields at the position the app pins (D-05). |
| Browser commands and events | none | All of S2. |
| Runner-side redaction of filled values | `internal/redact` (known-secret string replacement only) | Full linear-time port of the app's REQ-47 redaction (S3). |
| Command journal | `internal/daemon/command_receipt.go` persists the envelope (minus `provider_credential` and `preview_secrets`) and rejects a reused id with different content (`command_conflict`) | Browser commands carry an access token, typed text and sign-in credentials that must never be persisted, and the open command is legitimately resent with the same id and a fresh token (app D-21). |

## Scope

In scope:

- S1 PBD runner requirements 1 to 12 of app `preview-blueprint-draft.md` (approach B: the runner reads the repository).
- S2 to S6 every item of the app "16-R handoff" (16a and 16b), including the N4 rule (same open message id twice uses the latest payload; repeated `action_id` is answered from the stored outcome).
- The release as runner 0.5.4: version, changelog, configuration and security docs.

Explicit exclusions:

- Any change to the app repository, its vectors or fixtures. A runner that disagrees with a vector is wrong; a vector that looks wrong is reported to the master, not edited.
- 14-R (assistant model steps through `claude` and `codex` CLIs) and 15-R (hosted preview stop and start): deferred, see "14-R and 15-R".
- Ecosystems other than Node.js and Docker Compose or Dockerfile detection (app PBD exclusion).
- Screenshot redaction (app D-30) and feeding pixels to a model (app D-11).
- macOS and Windows support for the browser in 0.5.4 (D-10). PBD follows the scan capability (Linux and macOS).
- A container image for the browser (D-10).
- Live end-to-end checks against the local app stack: the master runs them after the release (app PBD S5, browser V-LIVE). No implementer touches the dev database, dev Redis, `:3120` or `app.shortstack.dev`.
- Calling real GitHub, GitLab or any external service with real credentials in tests. Tests use local Git origins (`AllowLocal`), `httptest` TLS servers and fake CDP peers.

Dependencies: none on the GitLab branch (D-01). S2 to S6 depend on S2's types; S6 depends on S3, S4 and S5. S1 is independent.

## Decisions

- **D-01 Release and branch (master decision, 8 December 2026).** 16-R is built alone on `feat/runner-16r` from `origin/main` `900b7f5` and released as **0.5.4**. It is not built on `feat/gitlab-integration` (which stays separate and is rebased onto 16-R later as 0.6.0). S6 sets `packaging/release-version` and `internal/daemon.Version` to `0.5.4` (the unit test in `internal/daemon` already enforces equality) and adds a `v0.5.4` CHANGELOG section. Rebase note for the later 0.6.0 work: expect conflicts in `api/runner/v1/capability.go`, `internal/capability/capability.go`, `internal/daemon/daemon.go` (command dispatch), `api/runner/v1/protocol_features.go`, `docs/configuration.md`, `CHANGELOG.md` and `packaging/release-version`.
- **D-02 Approach B with the scan Git runner (PBD).** The draft reuses `repo.Manager`'s scan transport (`runScanGit`, `scanRemoteGit`, `scanTransport`) through a new `repo.Manager.ReadPreviewDraftSources` that performs the same bare shallow clone and pinned fetch, then lists the tree and reads allowlisted blobs with `cat-file blob`. No working tree is ever written. This satisfies runner requirement 4 ("shallow fetch of the exact `branch_ref` into a fresh empty directory", hooks off, no filters, no submodules, LFS skip, system and global config off, protocol restricted, only the delivered credential) more strictly than a checkout: no file from the repository reaches the filesystem, so smudge filters, checkout hooks and symlink materialization cannot happen at all. Requirement 5 maps to tree entries: mode `120000` is a symlink (counted in `symlinks_skipped`, never read), mode `160000` and any non-`100644`/`100755` entry is non-regular (counted in `files_skipped`), and a path is accepted only after the path checks of REQ-07, so "resolved real path outside the root" cannot occur. The item 12 symlink, loop and hostile-config tests are still written, against tree entries.
- **D-03 PBD gate.** New configuration `preview_blueprint_draft: { enabled: false }` (default off). The token is added to `protocol_features` only when enabled and the same manifest carries `agent_config_scan_transport_version` with a non-empty `agent_config_scan_repository_ids`. `SupportedProtocolFeatures()` stays the static list; the capability detector appends the conditional token and re-sorts. The key joins the runner configuration digest the same way `preview_hosting.enabled` does.
- **D-04 PBD choices the app leaves open.** (a) App `package.json`: the root one if present; else the only `package.json` at the smallest depth; if two or more share that depth, no app commands are drafted and `/app/working_directory` is reported `needs_human`. (b) Package manager: the lockfile in the chosen directory, else the nearest ancestor up to the root (workspace lockfiles), with the precedence pnpm > yarn > bun > npm; no lockfile means `npm`. (c) A draft that fails the runner's own validator before sending (REQ-12) is not sent; the result is `failed` `limit_exceeded`, the same code item 7 uses for a detector match that cannot be repaired. (d) Admission (paused, draining, busy) reuses the scan rules and reason codes, and a PBD read counts as the scan slot (one scan or draft at a time).
- **D-05 Browser capability field order.** The three Go fields go between `ElevatedCapabilityTransportVersion` and `ProtocolFeatures`, which is the app's pinned order (`go-v1-capability-signing-payload.ts`: `elevated_capability_transport_version`, then the three `assistant_model_step_*` keys, then the three `assistant_browser_*` keys, then `protocol_features`). The model-step fields do not exist in the runner yet (14-R); because all are `omitempty`, adding only the browser fields keeps the signed order identical, and 14-R later inserts its three fields directly before the browser fields.
- **D-06 Browser commands are memory only.** The durable command receipt for `assistant_browser_session_open`, `assistant_browser_action` and `assistant_browser_session_close` stores only `{id, command, browser_session_id, action_id?, kind?}` (a redacted record like the work-intake receipt). The content digest used for duplicate detection is computed over the payload with `access` removed (open) and with `credential` and `text` removed (actions). An open with an id already received and a different token therefore matches, is accepted, and the latest payload is used (app D-21); any other difference is `command_conflict`. Nothing a browser command carries beyond those routing fields ever reaches SQLite, logs or support bundles.
- **D-07 Repeated action ids.** The gateway never resends action commands (app 16-R handoff). The runner keeps the complete result event of the latest action of each session; a repeated `action_id` equal to the latest is answered by re-sending that stored event unchanged (same sequence); a repeated older `action_id` is acknowledged and ignored, because the app has already finished it. Memory is bounded to one result per session (at most 1.9 MiB times `max_sessions`).
- **D-08 Restart.** Browser sessions do not survive a daemon restart. At start the runner removes every leftover profile directory under `<state_dir>/assistant-browser/` before advertising the capability. After a restart, an action for an unknown `browser_session_id` is rejected `invalid_command`; a close for an unknown session is acknowledged `accepted` with no event (the app finalizes it after 30 s with `closeConfirmed = false`, and nothing is open on the runner).
- **D-09 Masking order and capture bound.** Text is masked before it is truncated, never after, so a cut cannot leave the prefix of a filled value. Each section is captured to at least its protocol limit plus 16 KiB (snapshot 80 KiB, console 48 KiB, network errors 48 KiB, title 4 KiB, each path 4 KiB), masked, then truncated to the protocol limit on a UTF-8 boundary with `truncated: true`. 16 KiB exceeds the longest encoded form of a 256-character value (triple percent encoding of four-byte characters), so any value that crosses the capture cut lies beyond the reported part. The total masked input per result stays under the app's 524,288-character bound; above it the section is dropped (empty, `truncated: true`), never reported unmasked.
- **D-10 Engine: host Chromium with its own sandbox, Linux only (proposed; the master may override before S4).** The operator installs Chromium; configuration `assistant_browser: { enabled: false, chromium_path: "", max_sessions: 1 }`. The runner launches one Chromium process per browser session, headless, with the Chromium sandbox on (the runner never passes `--no-sandbox`; a host where the sandbox cannot start does not advertise the capability), CDP over `--remote-debugging-pipe` (file descriptors 3 and 4, no TCP debugging port), an environment containing only `HOME`, `XDG_*` and `TMPDIR` pointing into the session profile directory plus `LANG=C.UTF-8`, and its own process group killed at close. Rejected alternative: a digest-pinned Chromium container image driven by the existing Docker isolation; it needs a new published image, a CDP transport across the container boundary and a second network path to the edge, for little gain over the Chromium sandbox plus the two network layers of REQ-42. Consequence: the browser parent process runs as the runner's own OS user (see "Open questions", OQ-02).
- **D-11 CDP client in house (proposed; may be overridden before S4).** A minimal typed CDP client over the pipe transport (NUL-delimited JSON) in a new package, covering only the methods listed in REQ-40 to REQ-56. Rejected: `chromedp` or `go-rod`, which add a large transitive dependency set to a binary that keeps six direct dependencies and gates on `govulncheck` and `gosec`. Consequence: more code to review; the CDP surface is small and fixed.
- **D-12 Network policy in two layers (proposed; may be overridden before S4).** Browser layer: `Fetch.enable` on every target intercepts every request at the request stage. Process layer: Chromium is started with `--proxy-server` pointing at a per-session runner-owned loopback CONNECT proxy and `--proxy-bypass-list=<-loopback>`, so every connection, including service workers, prefetch and requests the browser layer misses, must pass a proxy that allows only TLS on port 443 to the allowed host set. Also `--disable-quic`, `--force-webrtc-ip-handling-policy=disable_non_proxied_udp`, `--dns-prefetch-disable`, `--disable-background-networking`, `--disable-component-update`, `--disable-sync`, `--disable-extensions`, `--disable-default-apps`, `--no-first-run`, `--disable-breakpad`, `--metrics-recording-only` off and the password manager and autofill disabled through profile preferences written before launch.
- **D-13 Failure codes the app leaves open.** Browser process exit or a target crash: state `failed` with `page_crashed` (session) or action `failed` `page_crashed`. A result event that would fail the runner's own validator after bounding (should not happen): action `failed` `page_crashed` with `page: null`. Opening while `max_sessions` sessions are open: ack `rejected` `runner_busy`. A second action while one runs in the same session: ack `rejected` `runner_busy`. Open or action while paused: `runner_paused`; while draining: `runner_draining`. Close commands are always accepted, also while paused or halted (app D-18).
- **D-14 Credential detector `\s`.** JavaScript `\s` (with the `u` flag) is `[\t\n\v\f\r \u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000\ufeff]`; Go RE2 `\s` is only `[\t\n\f\r ]`. The Go port writes the JavaScript class explicitly wherever a pattern uses `\s` (`url_userinfo_password`, `query_password`, `password_assignment`). The app's dialect notes (a) to (d) do not mention this; the vectors may not cover it, so REQ-10 adds runner-own cases. Reported to the master as information (OQ-03); no app change is proposed.

- **D-15 Master answers to the open questions (relayed by the coordinator, 8 December 2026).** D-10, D-11, D-12 and OQ-02 are confirmed as recommended (host Chromium with its own sandbox on Linux, in-house CDP client, two-layer network policy, browser parent process runs as the runner's OS user). OQ-01: 0.5.3 is tagged before 0.5.4; in `CHANGELOG.md` the `v0.5.4` section follows `v0.5.3`, and `packaging/release-version` becomes `0.5.4` in S6. OQ-04: if S4 to S6 slip, S1 may ship alone as 0.5.4 and the browser as 0.5.5. 14-R and 15-R are deferred as accepted. S1 does not change.

## Acceptance contract

Verification for every requirement runs in this repository with `go test` (race detector through `sh scripts/check.sh test`). "Vectors" and "fixtures" are byte-for-byte copies of app files, pinned by SHA-256 (REQ-13, REQ-23).

### S1: preview blueprint draft (`preview_blueprint_draft`)

| ID | Source (app) | Required behavior and observable scenario | Verification |
| --- | --- | --- | --- |
| REQ-01 | PBD runner req. 1, PBD-05, D-2 | **Capability token.** With `preview_blueprint_draft.enabled: true`, a supported OS and at least one scan repository, the signed manifest's `protocol_features` contains `preview_blueprint_draft_v1`, sorted and unique with the static tokens. With the option off (default), or without the scan fields, the token is absent. Turning the option off removes it at the next manifest. The option changes the runner configuration digest. | Unit: capability detector table (on, off, on without scan repositories, on with 0 and 2 repositories); signature verifies over the payload; digest changes. |
| REQ-02 | PBD runner req. 2, PBD-01 | **Command parsing.** `api/runner/v1/preview_blueprint_draft.go` types plus strict wire validation: exactly the authority fields; unknown fields refused at every level (payload, authority, limits); `request_id` lowercase UUID v4; opaque ids `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$` and not `.` or `..`; `branch_ref` per the scan branch rule; `fencing_token` safe integer ≥ 1; `lease_expires_at` `YYYY-MM-DDTHH:MM:SSZ`; `limits` equal to `{200, 262144, 4194304, 30}`; envelope id `preview-blueprint-draft-command-<request_id>`; `command_digest` equal to SHA-256 of the tuple JSON, produced with `encoding/json` `SetEscapeHTML(false)` and no trailing newline. Every `commands` and `command_digests` vector gives the recorded verdict and digest; the valid command fixture parses; the three invalid command fixtures (`digest-mismatch`, `limits-differ`, `unknown-field`) are refused. A refused command is acknowledged `rejected` `invalid_command` and produces no event. | Unit: vector and fixture conformance. Daemon test: ack and no event. |
| REQ-03 | PBD runner req. 1 to 3, PBD-05 | **Admission and idempotency.** With the option off, the command is acknowledged `rejected` `unsupported_command` and nothing is read. A `lease_expires_at` that is not in the future, or more than 10 minutes ahead, is `rejected` `lease_rejected`. Paused, draining and busy (D-04 d) give `runner_paused`, `runner_draining`, `runner_busy`. A repository id the runner does not have in its configuration yields the result `failed` `repository_unavailable`. An accepted command is acknowledged with the envelope id; its journal record carries no `provider_credential`; the same id with different content is `command_conflict`; the same command replayed after a restart, once its result was sent, sends no second event. | Daemon tests with the fake transport and a restarted journal. |
| REQ-04 | PBD runner req. 3, PBD-01 | **Exactly one result event.** Envelope id `preview-blueprint-draft-result-<request_id>`; payload `kind`, every authority field echoed unchanged (including `limits` and `command_digest`), `command_message_id`, `observed_at` ≤ `lease_expires_at` (if the work ends after the lease, `observed_at` is clamped to the lease and the outcome becomes `failed` `deadline_exceeded`), and one outcome. The runner validates its own event with the Go result validator before sending. The two valid event fixtures pass that validator; the six invalid event fixtures (`after-deadline`, `draft-limits`, `finding-excerpt`, `scope-differs`, `unpinned-image`, `wrong-message-id`) fail it; every `results` vector gives its recorded verdict. | Unit: vectors and fixtures. Daemon test: one event per command, including after stop. |
| REQ-05 | PBD runner req. 3, 4 | **Failure codes, closed list, no detail.** Mapping: repository not configured or invalid input → `repository_unavailable`; Git failure → `checkout_failed`; no or expired usable credential for a credentialed origin → `repository_credential_unavailable`; provider refusal → `repository_access_denied`; lease or 30 s read deadline → `deadline_exceeded`; any limit or unrepairable detector match → `limit_exceeded`; no detector matched → `nothing_detected`; context cancelled → `interrupted`; runner stop or pause → `stopped`. No event, log line or error carries Git output, file content, a path from the repository or the credential. | Unit: mapping table; daemon tests for stop, pause, cancel, deadline. |
| REQ-06 | PBD runner req. 4 | **Nothing runs.** Only `git` is executed, with the scan Git runner's fixed options (D-02). No working tree is written. The temporary directory is removed after the result is sent, on failure, on timeout and on panic. Network use is only the Git fetch to the configured origin; no registry lookup. | Integration test with a hostile local origin: `core.hooksPath` and `.git/hooks/*` (post-checkout, post-merge), a filter driver in `.gitattributes` and repository config, a submodule, an LFS pointer, `core.fsmonitor`; each would create a marker file if run; after the draft no marker exists and the temp directory is gone. Same test with a deadline that expires mid-read. |
| REQ-07 | PBD runner req. 5 | **Tree walk safety.** Only entries at most 3 directories below the root; directories `.git`, `node_modules`, `vendor`, `dist`, `build`, `.next`, `coverage` skipped at any depth; only the 15 allowlisted file names; `bun.lockb` is presence only and never read; symlink entries counted in `symlinks_skipped` and never read; non-regular entries and oversize blobs (over 262,144 bytes, from the `ls-tree -l` size, never read) counted in `files_skipped`; paths with control characters, `\`, empty, `.` or `..` segments or over 256 UTF-8 bytes are skipped and counted. | Unit with synthetic `ls-tree` records; integration with a local origin containing `package.json -> /etc/passwd`, a link to a parent directory, a link loop, a FIFO-like gitlink, a 262,145-byte `package.json`, a `package.json` at depth 4. |
| REQ-08 | PBD runner req. 6 | **Limits.** At most 200 files read, 4 MiB total, 30 s of reading after the fetch, all inside the lease; exceeding any → `limit_exceeded` or `deadline_exceeded`, never a partial draft. JSON decoded with depth limit 32 (deeper → `limit_exceeded`). YAML decoded to `yaml.Node`: more than 100 alias nodes, any tag outside the YAML core schema (`!!str`, `!!int`, `!!float`, `!!bool`, `!!null`, `!!map`, `!!seq`, `!!merge`, `!!binary`, `!!timestamp`), or a document over 262,144 bytes → `limit_exceeded`; `extends` and `include` are never followed. | Unit: YAML alias bomb, custom tag, deep JSON (33 levels), 201 files, 4 MiB + 1 byte, fake clock for the 30 s read deadline. |
| REQ-09 | PBD runner req. 7 | **Secrets are never copied.** From `.env.example`, `.env.sample`, `.env.template` only key names are kept; a key with a non-empty value yields `secret_value_not_copied` (field and `source_path` only). Generated mapping exactly as item 7 (`DATABASE_URL`, `POSTGRES_URL` → `postgres_url` only with a drafted database service; `REDIS_URL` → `redis_url` only with a cache; `SMTP_URL` → `smtp_url` only with a mail sink; `APP_URL`, `PUBLIC_URL`, `NEXT_PUBLIC_APP_URL` → `preview_url`; `*_SECRET`, `*_PASSWORD`, `SECRET_KEY_BASE` → `random_secret`; anything else `secret`). Compose `environment` values are never read into the draft. No log line at any level contains file content or an env value. | Unit: mapping table. Integration: an origin whose `.env.example` and compose file hold sentinel values (`sk_live_` style and a plain sentinel); the event, the journal file bytes and a captured `slog` handler at debug level contain no sentinel. |
| REQ-10 | PBD runner req. 7 (detector, sweep, S3-D11, dialect notes) | **Credential detector, exact.** Go port of `looksLikeLiveCredential`: the 12 patterns, the high-entropy rule (split on `[^A-Za-z0-9+/=_-]+`; token ≥ 32 characters with upper, lower and digit; Shannon entropy ≥ 4.0 with `math.Log2`), the `$` exceptions implemented without look-ahead (dialect a), Unicode case folding for `i` patterns (dialect b, `U+212A`, `U+017F`), an ASCII word boundary (dialect c), and the JavaScript `\s` class (D-14). Every `credential_detector` vector gives its recorded verdict (54 cases). Runner-own cases: `pass=a\u00a0b` style values with U+00A0, U+2028 and U+FEFF inside `url_userinfo_password` and `query_password` give the JavaScript verdict. Sweep: whole-string over every draft string value and object key; per `/`-segment over finding `field`, `source_path` and `reference`. On a match: an env key is dropped with every finding naming it; an image falls back to `needs_human` without `reference`; a `working_directory` is dropped and exactly one `{field: "/app/working_directory", kind: "needs_human"}` is added; any other match → `failed` `limit_exceeded`. | Unit: vectors and runner-own cases; sweep table. |
| REQ-11 | PBD runner req. 8, D-04 | **Detection rules v1.** Package manager and `install` per item 8; `build`, `migrate`, `seed`, `start` as `<pm> run <script>` only for script names present in `package.json` from the fixed candidate lists, never the script body; `working_directory` from the chosen `package.json` (D-04 a) or omitted with `needs_human`; `port` from the final-stage Dockerfile `EXPOSE` or a compose `ports` target in 1024 to 65535, else `needs_human`; services from compose with the role table and the v1 service-name sanitization; images only when digest pinned and valid, else `unpinned_image` with `reference` or the `needs_human` fallback; app image only from a digest-pinned final-stage `FROM`; health check `home` `/` 200 with `default_value`; never `limits` or `egress`. Nothing detected → `failed` `nothing_detected`. | Fixture-repository tests: pnpm root app with pinned Dockerfile and `EXPOSE 3000`; compose with `postgres:16`, `redis:7`, `mailpit` unpinned; `registry.corp/app:1`; `${REGISTRY}/app:${TAG}`; `localhost:5000/app`; `Acme/App:1`; `apps/web` and `apps/my app`; two `package.json` at the same depth; workspace lockfile at the root; empty repository. |
| REQ-12 | PBD runner req. 9 to 11, S1-D8 | **Draft and findings validator.** Go validator for the draft shape (strict at every level, cardinalities, service name and role, env keys and generator prerequisites, command grammar, working-directory rule, pinned-image pattern ≤ 512, registry host rule with the internal suffix list, `JSON.stringify` size ≤ 32,768 bytes) and for findings (≤ 64, strict keys, kinds, field allowlist, `source_path` rule, `reference` iff `unpinned_image` and representable, `generator` only on env fields, pointer consistency with the draft). Every `drafts` (39), `findings` (40) and `command_grammar` (29) vector gives its recorded verdict. The size check uses the Go encoder without HTML escaping; Go escapes U+2028 and U+2029 as six bytes where JavaScript writes three, which only makes the runner's check stricter. A draft that fails the validator is not sent (D-04 c). | Unit: vectors; property test that every detector output passes the validator. |
| REQ-13 | PBD runner req. 12, PBD-18 | **Pinned vectors.** `api/runner/v1/testdata/preview_blueprint_draft_v1_vectors.json` is a byte copy of the app file (SHA-256 `9b3807e4d226b35ebbfcbf410c4171140007d8c9e190fbec01ecbe81f6e69fb3` at app `63e0d0baa`); the 12 PBD fixtures in the table under "Frozen app inputs" are copied to `api/runner/v1/testdata/preview_blueprint_draft_v1/` and pinned the same way. A changed file fails the test with "the app file changed, which is a contract change". | Unit; `sha256sum` comparison against the app paths. |

### S2: assistant browser protocol types, fixtures and journal secrecy

| ID | Source (app) | Required behavior and observable scenario | Verification |
| --- | --- | --- | --- |
| REQ-20 | REQ-01, D-05 | **Capability fields.** `AssistantBrowserTransportVersion int` (`assistant_browser_transport_version`), `AssistantBrowserEngines []string` (`assistant_browser_engines`), `AssistantBrowserMaxSessions int` (`assistant_browser_max_sessions`), `omitempty`, placed per D-05. Validator: all three or none; version 1; engines exactly `["chromium"]`; max sessions 1 to 4. The valid manifest fixture decodes and validates; the partial manifest fixture is refused. A test asserts the JSON key order of a fully populated manifest equals the app's pinned order for every key the runner has. Not advertised before REQ-64. | Unit. |
| REQ-21 | REQ-02, REQ-41, D-14 | **Commands.** Strict Go types and validators for `assistant_browser_session_open` (all fields of "Runner protocol v1 additions"; `browser_session_id` `^assistant_browser_[0-9a-f]{32}$`; engine `chromium`; profile `ephemeral`; viewport 1280 × 800; origin per D-14; `auth_path`; token per the app access-token schema; `navigation_origins` exactly one and equal to `preview.origin`; `subresource_hosts` 0 to 32 matching the egress approved host pattern; limits not above the app maxima), `assistant_browser_action` (`action_id` `^assistant_browser_action_[0-9a-f]{32}$`, `action_index` 1 to 200, the ten kinds with the REQ-19 input bounds, path rules of D-14, `sign_in` with `credential.username` 3 to 254 and `password` 8 to 256 characters) and `assistant_browser_session_close` (reasons of the close-reason list). The 12 valid command fixtures are accepted; the 14 invalid command fixtures are refused, each for its named rule. | Unit: fixtures plus table tests per rule. |
| REQ-22 | REQ-03, REQ-29, D-14 | **Events.** Strict Go types and an outgoing validator for `assistant_browser_session_state` (sequence ≥ 1; `opened` requires `engine_version` 1 to 64 `^[0-9A-Za-z.+-]+$` and `profile_fresh: true`; `failed` requires a runner failure code; nothing else) and `assistant_browser_action_result` (outcome, `duration_ms` ≤ 600,000, page origin and path rules with query allowed and no `#`, title ≤ 1024 bytes, snapshot ≤ 65,536 bytes, console ≤ 200 entries, 1 KiB each, 32 KiB total, network errors ≤ 200 entries, 32 KiB total, closed `error_code` list, screenshot strict padded base64 ≤ 1,048,576 decoded bytes with 64-hex `sha256`, `failure_code` from the 10 runner codes and present iff `failed`, compact JSON ≤ 1,992,294 bytes). The 8 valid event fixtures pass; the 7 invalid event fixtures fail. | Unit: fixtures plus bound tests at and over each limit. |
| REQ-23 | REQ-04 | **Pinned fixtures.** The 21 valid and 22 invalid assistant browser fixtures listed under "Frozen app inputs" are byte copies under `api/runner/v1/testdata/assistant_browser_v1/{valid,invalid}/`, each pinned by SHA-256. | Unit; `sha256sum` comparison. |
| REQ-24 | 16-R handoff "Secrets", N4, D-06 | **Journal and resend.** For every browser command the durable record holds only the routing fields of D-06. Duplicate detection: an open with a known id and a different `access` is accepted and the latest payload is used, no second browser starts; a known id with any other difference is `command_conflict`; an action with a different `credential` or `text` and the same id is treated as the same command. After an open and a `sign_in` with sentinel token and credential, the bytes of the journal database file (and its WAL), every captured log record at debug level and a generated support bundle contain neither sentinel. | Daemon tests with sentinels; file scan. |

### S3: runner-side masking (`internal/browsermask`)

| ID | Source (app) | Required behavior and observable scenario | Verification |
| --- | --- | --- | --- |
| REQ-30 | 16-R "Runner-side masking", REQ-47 | **Forms covered.** For each filled value, every occurrence in a text is replaced by `[redacted]` (overlapping or touching spans merged into one) in every form REQ-47 names: raw; `encodeURIComponent`; `encodeURI`; `application/x-www-form-urlencoded` with `+` or `%2B` for a space and `!'()~*` escaped or not; the WHATWG URL path and query forms (including `\` as `/` in an `https` path); UTF-8 percent escapes in either hex case; double and triple percent encoding; the JSON string escape (`\\`, `\"`, `\/`, short control escapes, `\uXXXX` with surrogate pairs) alone or combined with percent encoding; mixes of raw and escaped characters; `+` and space, and `\` and `/`, compared as equal after decoding. | Go table tests transcribing every case of the app tests `redact-browser-text.test.ts`, `browser-value-redactor.test.ts`, `browser-value-variants.test.ts`, `decode-browser-escapes.test.ts`, `literal-byte-matcher.test.ts`, `source-mapped-bytes.test.ts` (paths under `src/server/assistants/runner-browser/policies/`), same input, same expected output. |
| REQ-31 | B16-R4-01, B16-R5-01, B16-R7-01 | **Derived values and known over-redaction.** Derived values: edge-trimmed at either or both ends, without a trailing `\`, and decoded as a stray leading escape would decode (`b`, `f`, `n`, `r`, `t` as control characters; `u` plus four hex digits as that character), never by dropping characters; nothing derived for a value starting with `/`, `"` or `\`; derived values under 3 code points skipped; the raw value always kept. The runner reproduces the documented over-redactions (`billing\tomitted` with `tom`, `Status:\ninactive` with `nina`, `u0074est` deriving `test`, `u0032024` deriving `2024`) and the documented "Encoded form after a broken escape" gap; it does not "fix" either. `C:\u0074est%21` is masked. | Table tests with those exact strings. |
| REQ-32 | 16-R "Runner-side masking cost", B16-R2-01 | **Linear time, no value-built regexp.** Text is encoded to UTF-8 bytes with a source map; at most 3 decoding passes, each producing a canonical copy with the same map, stopping early when a pass changes nothing; one Aho-Corasick automaton over each value's raw, percent-decoded, JSON-decoded and fully decoded forms scans the raw text and every copy; spans are merged with a difference array. No `regexp` is compiled from a value. | Code review gate (`grep regexp` in the package limited to fixed patterns); benchmark-style test: 20 values of 256 characters against 512 KiB of adversarial text (`%2525` floods and value prefixes) finishes, and doubling the text at most triples the time (measured over 5 runs, median). |
| REQ-33 | 16-R "Runner-side masking cost", D-09 | **Fail closed.** Input over 524,288 characters per result, or a masker that cannot be built, means the affected section is dropped (empty with `truncated: true`; title and path, which are always under the bound, are still masked), never reported unmasked. | Unit. |

### S4: browser engine, isolation, network policy and session lifecycle

| ID | Source (app) | Required behavior and observable scenario | Verification |
| --- | --- | --- | --- |
| REQ-40 | 16-R "Capability and protocol", "Isolation", D-10, D-11 | **Engine.** Chromium from `assistant_browser.chromium_path` (absolute, regular file, executable, not writable by the runner user), launched per D-10 with CDP over the pipe; `engine_version` from `Browser.getVersion` reduced to the event pattern. CDP methods used, and no others: `Target.*` (setDiscoverTargets, setAutoAttach, attachToTarget, closeTarget, createTarget), `Page.*` (enable, navigate, setLifecycleEventsEnabled, captureScreenshot, getLayoutMetrics, handleJavaScriptDialog, setDownloadBehavior or `Browser.setDownloadBehavior`), `Fetch.enable`, `Fetch.continueRequest`, `Fetch.failRequest`, `Network.enable`, `Runtime.enable`, `Runtime.callFunctionOn` (fixed runner functions only, never model or page supplied source), `Log.enable`, `Accessibility.getFullAXTree`, `DOM.resolveNode`, `DOM.describeNode`, `DOM.getBoxModel`, `DOM.scrollIntoViewIfNeeded`, `DOM.focus`, `Input.dispatchMouseEvent`, `Input.dispatchKeyEvent`, `Input.insertText`, `Emulation.setDeviceMetricsOverride`, `Browser.getVersion`, `Browser.resetPermissions`, `Browser.close`. A CDP message over 8 MiB closes the session `page_crashed`. | Unit with a fake CDP peer on a pipe; launch-argument test asserts the exact flag set and the absence of `--no-sandbox` and `--remote-debugging-port`. |
| REQ-41 | 16-R "Isolation" | **Profile.** One Chromium process and one profile directory per session under `<state_dir>/assistant-browser/<random>/` (mode 0700), created empty, preferences written before launch with password manager, autofill and credential services off, deleted after the process exits at close, failure, deadline and daemon stop, and swept at daemon start (D-08). No host cookies, extensions or credential stores. Downloads denied; permissions denied (reset and never granted); JavaScript dialogs dismissed (`accept: false`); a popup or new window is closed at once and reported as a `warning` console entry (`popup blocked`, with the opener's path). Viewport 1280 × 800. | Unit with fake CDP; real-Chromium test (REQ-66): `profile_fresh` true, a download link yields no file, `window.open` yields a console entry and one target, `alert()` does not block. |
| REQ-42 | 16-R "Network policy", D-12, app D-06 | **Network policy.** Browser layer: document and frame requests are allowed only to the navigation origin (`https`, exact host, default port); other requests only to the edge host or a host matching `subresource_hosts` (exact, or `*.example.com` matching one or more labels below `example.com` and not `example.com` itself), `https` or `wss` on port 443; `data:` and `blob:` allowed (no network); everything else is failed with `BlockedByClient` and recorded as a network error `blocked_by_policy`. Process layer: the loopback proxy allows only `CONNECT <allowed host>:443` and refuses any other request; refusals are logged with the session id only and are not reported as network errors (amended per the S4 review, Q-S4-1: Chrome's own background traffic reaches the proxy, and page-initiated blocks are reported by the browser layer, Fetch plus `Network.webSocketCreated`). The policy is fixed at open and never widened. | Unit for the host matcher (table including uppercase, trailing dot, IP literals, IDN, ports); real-Chromium test: a page loading `https://blocked.example/x.js`, an `http:` image, a WebSocket to another host and a service-worker fetch shows each as `blocked_by_policy` and none reaches a counting test server. |
| REQ-43 | 16-R "Capability and protocol", N4, app D-17, D-21 | **Open.** On `assistant_browser_session_open` the runner starts the session, navigates to `origin + auth_path + "?t=" + token + "&r=/"`, and reports `opened` (sequence 1, `engine_version`, `profile_fresh: true`) only after the main frame has landed on the origin outside `auth_path`, within 20 s and before `access.expires_at`. Failures report state `failed`: launch failure `browser_launch_failed`, unsupported host `browser_unsupported`, edge unreachable or non-redirecting auth `preview_unreachable`, other navigation failure `navigation_failed`. A second open with the same message id before `opened` restarts the auth navigation with the latest token in the same browser; after `opened` it is acknowledged and ignored. No second browser starts in either case. The token is added to the session masker (defense in depth) and never appears in a reported path: any reported path equal to `auth_path` is reported without its query. | Daemon tests with fake CDP and fake edge; real-Chromium test with a TLS test edge that sets a cookie and redirects with 303. |
| REQ-44 | 16-R "Isolation" (deadline, close) | **Close and deadline.** A close command ends the session within 2 s (process group killed if `Browser.close` does not finish in 1 s) and reports `closed`. `limits.deadline_at` closes the session without a command and reports `closed`. Daemon shutdown closes every session and reports `closed`; the `closed` events are journaled and delivered on the next connection (amended per the S4 review: the app does not require delivery before disconnect). A Chromium process exit reports `failed` `page_crashed`. The pending action of a closing session gets no result. Open and action commands while paused or draining are rejected (D-13); close is always accepted. | Daemon tests with a fake clock; real-Chromium test measuring close latency. |
| REQ-45 | 16-R "Capability and protocol" | **Sequence.** One counter per session over both event kinds, starting at 1 and strictly increasing by 1; a re-sent stored result (D-07) keeps its sequence. | Unit. |

### S5: browser actions and results

| ID | Source (app) | Required behavior and observable scenario | Verification |
| --- | --- | --- | --- |
| REQ-50 | REQ-02, REQ-19 | **`open`.** Navigates to `origin + path`; a redirect or navigation to another origin is stopped and the action fails `navigation_blocked`; HTTP status of the main response in `page.status_code`; reported `page.path` is pathname plus query with any fragment removed. | Fake CDP; real Chromium. |
| REQ-51 | REQ-19, 16-R "Results" | **`snapshot`.** Accessibility tree as text with refs `e<n>` assigned to nodes that have a backend DOM node, numbered monotonically per browser session (the next snapshot continues after the previous one's highest number); only the latest snapshot's refs resolve, and an older ref fails `element_not_found`; after `e999999` numbering wraps to `e1` (amended by the planner, OQ-S5-1). Input values are included except for `input[type=password]`, whose value is never read. Masked, then truncated at `max_snapshot_bytes` on a UTF-8 boundary with `truncated`. | Unit over recorded AX trees; real Chromium on a form page. |
| REQ-52 | REQ-19 | **`click`, `type`, `select`.** Ref resolution: unknown or stale → `element_not_found`; hidden, zero-size, disabled or covered at its centre after `scrollIntoViewIfNeeded` → `element_not_interactable`. `click` dispatches press and release at the centre. `type` focuses, clears and inserts the text with `Input.insertText`; with `submit` presses Enter and waits for `load` like Playwright's `press`. `select` requires a `select` element (else `element_not_interactable`), matches each value by option value then label (an unmatched value fails `element_not_found`), sets the selection and dispatches `input` and `change`. | Fake CDP; real Chromium. |
| REQ-53 | REQ-19 | **`wait_for`.** Exactly one of `text` (in `document.body.innerText`), `ref` (present and visible) or `load_state` (`load`, or `networkidle` = no request in flight for 500 ms) within `timeout_ms`, else `action_timeout`. | Fake clock; real Chromium. |
| REQ-54 | REQ-03, app D-07 | **`screenshot`.** PNG of the viewport or, with `full_page`, of the page up to `max_full_page_height` at width 1280; if the PNG exceeds `max_screenshot_bytes` the runner retries at scale 0.75, 0.5, 0.35 and 0.25, then falls back to the viewport at 0.25 (at most 320 × 200, always under the limit); `width`, `height` of the image sent, `sha256` of the PNG bytes, standard padded base64. | Unit for the fallback ladder; real Chromium on a tall page. |
| REQ-55 | REQ-03, 16-R "Results" | **`console`, `network_errors`.** Buffers since the previous read of the same kind, bounded by `max_log_entries` and `max_log_bytes` (oldest dropped first, `truncated` set). Console levels `error`, `warning`, `info`, `log` (others mapped to `log`), uncaught exceptions as `error`, text ≤ 1 KiB per entry, `path` the page path at emission. Network errors: method, host, path (no query when the path is `auth_path`), `status` for HTTP ≥ 400 or `error_code` from a fixed mapping of Chromium net errors (`net::ERR_BLOCKED_BY_CLIENT` and proxy refusals → `blocked_by_policy`, `ERR_NAME_NOT_RESOLVED` → `dns`, connection errors → `connection`, certificate and TLS errors → `tls`, `ERR_TIMED_OUT` and `ERR_CONNECTION_TIMED_OUT` → `timeout` (amended in S5 repair 1), `ERR_ABORTED` → `aborted`, anything else → `connection`). | Unit for mapping; real Chromium. |
| REQ-56 | REQ-03, D-07, D-13 | **Action envelope.** Actions run one at a time per session in `action_index` order; at most `max_actions`; the action deadline gives `action_timeout`; `duration_ms` measured; `page` filled after every action that had a page (else `null`); every text field masked (REQ-62) and bounded (D-09); the event passes the REQ-22 validator before sending; repeated ids per D-07. | Daemon tests with fake CDP. |
| REQ-57 | 16-R "Strip the auth query" | **No token in reports.** Across a whole session (open, every action kind, console and network buffers that include the auth request), no reported string contains the access token or `t=<token>` in any REQ-30 form. | Sentinel test with fake CDP and real Chromium. |

### S6: sign-in, masking integration, advertising and release

| ID | Source (app) | Required behavior and observable scenario | Verification |
| --- | --- | --- | --- |
| REQ-60 | REQ-41, 16-R "`sign_in`", app D-30, D-31 | **`sign_in` checks and fill.** Fill only when the main frame origin equals the navigation origin. `password_ref` must resolve to a visible, enabled `input[type=password]` in the top-level document or a same-origin frame; `username_ref`, when given, to a visible, enabled `input` of type `text`, `email`, `tel` or without a type, under the same rules. Otherwise `failed` `sign_in_field_invalid` and nothing is filled. Fill = focus, clear, `Input.insertText` (no per-key events); the password goes only into the checked password input; then Enter in the password field when `submit`, and wait for `load`. Outcome `completed`; the runner never judges whether the login worked. | Fake CDP for every refusal case (wrong origin, `type=text` password ref, hidden, disabled, cross-origin frame, `textarea` username ref); real Chromium on a login page. |
| REQ-61 | 16-R "Secrets" | **Credential lifetime.** The credential is decoded into `[]byte` buffers, added to the session masker before any later text is captured, used for the fill, then zeroed and dropped. It is never logged, traced, persisted, echoed in an ack, an event or an error, at any level. Known limit: Go may keep copies made by `encoding/json` until garbage collection; the code holds no reference after the fill. | Sentinel test (REQ-63). |
| REQ-62 | 16-R "Runner-side masking" | **Masking everywhere.** After the first `sign_in`, every filled username and password is masked in every text the runner reports for the rest of the session, including the `sign_in` result itself: page title, page path, snapshot text including input values, console text and path, network error host and path. | Fake CDP page that echoes the sentinel in each field and in each REQ-30 form. |
| REQ-63 | 16-R "Secrets", app D-12 proof | **Sentinel proof.** One end-to-end test drives open, `sign_in` with sentinel credentials and every action kind against a page that reflects the credentials into its title, URL query, URL path (with `\`), `console.log(JSON.stringify(body))`, a failing fetch URL and an input value. Every event sent contains no raw or encoded sentinel; the journal database bytes, every log record at debug level, panic output of a forced panic in the action goroutine, and a support bundle contain neither the sentinels nor the access token. | Integration test (fake CDP by default; real Chromium when enabled). |
| REQ-64 | REQ-01, 16-R "Advertise ... only when" | **Advertising.** The three manifest fields are set only when `assistant_browser.enabled` is true, the OS is Linux, `chromium_path` is valid and a probe launch at start and at configuration reload succeeded with the sandbox on (launch, `Browser.getVersion`, close). Engines `["chromium"]`; max sessions from configuration, 1 to 4, default 1. Otherwise all three are absent. `doctor` gains an `assistant-browser` check that runs the same probe and names the failing step without printing paths from the environment. | Unit for the gate table; doctor test with a fake binary. |
| REQ-65 | D-01 | **Release 0.5.4.** `packaging/release-version` and `internal/daemon.Version` are `0.5.4`; CHANGELOG has a `v0.5.4` section naming both features and their default-off configuration; `config.example.yaml`, `docs/configuration.md` (`preview_blueprint_draft`, `assistant_browser`), `docs/security.md` (draft read guarantees, browser isolation, network policy, secret handling) and `docs/operations.md` (installing Chromium, enabling, doctor) are updated; `docs/development/release-0.5.4.md` follows the `release-0.4.4.md` shape (compatibility, release notes, operator guidance, known issues). | Version unit test; doc review. |
| REQ-66 | 16-R handoff overall | **Real-Chromium suite.** Tests that need Chromium run only when `MELTORA_RUNNER_REAL_CHROMIUM` names a Chromium binary, as the existing real Docker tests are gated, and use only local `httptest` TLS servers with a test-only host mapping; they never reach the internet. The suite covers REQ-41 to REQ-44, REQ-50 to REQ-55 and REQ-60 at least once each. | Run by the implementer on a host with Chromium; results recorded with the Chromium version. |
| REQ-67 | Master decision, 8 December 2026 (coordinator scope addition to S6; closes the S4 review private-address residual risk) | **Proxy refuses non-public destinations.** The CONNECT proxy resolves the allowed host itself and refuses (403, recorded as `blocked_by_policy`) when any resolved address is loopback, private (including `fc00::/7`), link-local (including `169.254.169.254` and `fe80::/10`), CGNAT `100.64.0.0/10`, unspecified, multicast or broadcast, including IPv4-mapped, IPv4-compatible, NAT64 and 6to4 forms. It then dials only the verified IP literal, so DNS rebinding between check and dial cannot pass. Refusals are logged by browser session id only. The resolver and dialer seam exists for tests only; no production flag, option or exception allows loopback or private targets. The app has no explicit exception for local or private preview hosts (checked before implementing). | Unit tests with a scripted resolver (each class, mixed answers, rebinding, ordered dial, IP-literal dial); production default has no seam; real Chromium through a scripted public mapping. |

Inapplicable dimensions: UI and prototype matching (no runner UI; the app owns the screens); persistence migrations (the runner journal schema does not change; only what is written to it); billing.

## Frozen app inputs

Copy these byte for byte; pin each by SHA-256 (values at app `63e0d0baa`). App fixture directory: `src/server/runner-protocol/v1/fixtures/`. App vector directory: `src/server/runner-protocol/v1/testdata/`.

PBD (REQ-13):

| File | SHA-256 |
| --- | --- |
| `testdata/preview_blueprint_draft_v1_vectors.json` | `9b3807e4d226b35ebbfcbf410c4171140007d8c9e190fbec01ecbe81f6e69fb3` |
| `valid/command--preview-blueprint-draft.json` | `6b2ff845d4f27b23a9ebe3d6d69aa5345711af77a030a89505a7ae7470304e2e` |
| `valid/event--preview-blueprint-draft-result.json` | `449bd5d885e1a8a987615a0cc6719e778820b0417e09acf59bc2abfcd42e9766` |
| `valid/event--preview-blueprint-draft-result-failed.json` | `4eae0f53a9b6b1213e288438f99f7de203411ff1d9338880ecdc8c115bb0f100` |
| `invalid/command--preview-blueprint-draft-digest-mismatch.json` | `47043366aed46144981f6dda2fd24800d4b0dfb84792505ac93206ddf381a877` |
| `invalid/command--preview-blueprint-draft-limits-differ.json` | `f7778fb01737b0b1dffb4688d5479dd626441a56caa85a9c3c94ad76543acff1` |
| `invalid/command--preview-blueprint-draft-unknown-field.json` | `9d50c428e76d93c21e1f6495af369a0ef0cda18a9e2d04a2328135242530a51e` |
| `invalid/event--preview-blueprint-draft-result-after-deadline.json` | `9383dcf8591f5a86f4081cc95ce0bc0b1566bf227b3b917b15a87714fd14128a` |
| `invalid/event--preview-blueprint-draft-result-draft-limits.json` | `99154e0d71ea671b54b97206312e3891f3c8a516ed19e963d58cefd88d354efb` |
| `invalid/event--preview-blueprint-draft-result-finding-excerpt.json` | `7c96a9a03f6d0b51d6c7a97dcec456f1e648665f4978b8d45a48da718392987a` |
| `invalid/event--preview-blueprint-draft-result-scope-differs.json` | `c056b0b0a10c18e03c513bfd7d57a669ed59f2fd0e9abe6230cc5dddcce473c4` |
| `invalid/event--preview-blueprint-draft-result-unpinned-image.json` | `f0a4ffd4a61f3a2ff219f36f0a0e6b092f632bfc4e4ffb46f9779986be06aca1` |
| `invalid/event--preview-blueprint-draft-result-wrong-message-id.json` | `0ea26d7912f3f75bd200d094dbc62ec83e74c2ee041467bb00d8f547f6d0badd` |

The vector file's sections and case counts: `constants`, `command_digests` (3), `commands` (12), `results` (35), `drafts` (39), `findings` (40), `command_grammar` (29), `credential_detector` (54). The app regenerates it with `pnpm previews:blueprint-draft-vectors` and checks it with `pnpm previews:blueprint-draft-vectors:check` (run read-only on 8 December 2026: "is current").

Assistant browser, valid (REQ-20 to REQ-23):

| File | SHA-256 |
| --- | --- |
| `valid/capability-manifest--assistant-browser.json` | `8f27a100f520ab605878aadee9aa88029c5aa1fbb33a9c89c592428339a6cc25` |
| `valid/command--assistant-browser-session-open.json` | `06d25e64cf7ef2bee5a0e05b2f9dd0f3bde5ac7d203edce96116e2aede2fdd93` |
| `valid/command--assistant-browser-session-close.json` | `5dd97aa0392ee4e049b97551e5939d0e0fa6913d501c448c1e1d2a9c044f0396` |
| `valid/command--assistant-browser-action-open.json` | `fe5d365a4c0572b0d2835175ae5135a2fee33b699b35fe46faeaf446159892cc` |
| `valid/command--assistant-browser-action-click.json` | `1ad170518d99fd464e3ec1493b79ff9d136ef0e93ab8fb368f6deb642e47a10d` |
| `valid/command--assistant-browser-action-type.json` | `16c13d7c6c43925aeff29bd1f536ebe293e761e2e3b65184456afdadfe2f3a0c` |
| `valid/command--assistant-browser-action-select.json` | `ca7631ad69216774e4f82f141beb8db11092edd757f52fe2d3a2b39ceae0ff99` |
| `valid/command--assistant-browser-action-wait-for.json` | `738b24f0074a07ec7595175e6a6e89e823761fca8bb3d3b195e3e97930802659` |
| `valid/command--assistant-browser-action-snapshot.json` | `a8fda3e18c1ddf7f243e815a3f0faea8626d91f5fc40036a96784a2ce867952a` |
| `valid/command--assistant-browser-action-screenshot.json` | `8fafca9f819c2cdea45859e1d6bfb4334ef8bbae91e7d520d65804cb36b0c23a` |
| `valid/command--assistant-browser-action-console.json` | `af95b54dfbcd0dc264894fbf6d4fc1baa920eeec61b33e4a584cf7815ab496a2` |
| `valid/command--assistant-browser-action-network-errors.json` | `4ee766b294f60e35819755a9be416ddf3e0ebe91fcf95484704c0d6d8020ec1a` |
| `valid/command--assistant-browser-action-sign-in.json` | `75c87966e205b9e8fc99e322f3d9cdb7d31fdd47c645319a8014b55e13adb318` |
| `valid/event--assistant-browser-session-state-opened.json` | `c200945e8693f617958698bc195cb5cc96ccd629d7d06b7515da4974159f7772` |
| `valid/event--assistant-browser-session-state-closed.json` | `67c6b77775945bacf53bece7c244985dbee4329b91b1e3a6e15141c458c21f9b` |
| `valid/event--assistant-browser-session-state-failed.json` | `36e6dd0441c03763e6794d676f7307fb02ab963585bc969c6216690584a68c88` |
| `valid/event--assistant-browser-action-result-completed.json` | `a7640de86d514760f3947502753ffff0dbbaf32e2698bbeda3e0648104607009` |
| `valid/event--assistant-browser-action-result-screenshot.json` | `a829c8bc2ce2e819a6a21f3d8cb88a9b02a2a65160143aba3d3acad862b7aebf` |
| `valid/event--assistant-browser-action-result-failed.json` | `f6b5f8fc755b74d643878f90c90e36f9e7fd514bb5b7ec60fa71944116a1c79c` |
| `valid/event--assistant-browser-action-result-sign-in-completed.json` | `dc9aef7d64e8e1fdf64725db8b7bbfd18b979a2a7f19b531b386c1ffdb8acfb3` |
| `valid/event--assistant-browser-action-result-sign-in-field-invalid.json` | `3225d86b915b3a8977941186b69b1460ac8513390fb61980736848ae65b33045` |

Assistant browser, invalid:

| File | SHA-256 |
| --- | --- |
| `invalid/capability-manifest--assistant-browser-partial.json` | `7a1ad748fd67447ecf723370ded6d20a8a263ffcdeeb513d590d786af06a9369` |
| `invalid/command--assistant-browser-action-open-absolute-url.json` | `3aecb161de2cc18374e991eecd187d4e5ab1d4286ef6c2dfac9b905dbc90ef88` |
| `invalid/command--assistant-browser-action-open-backslash.json` | `5e65c997ce72fd1cd75ed2196e26da8dfffcae53e8d1bcf17c8491c28efb8a5d` |
| `invalid/command--assistant-browser-action-open-missing-leading-slash.json` | `c37e3880bce1023dca2a0b9b5c9b4f6147d1d7152ea420154e3da1c32389cb73` |
| `invalid/command--assistant-browser-action-open-nul.json` | `bc2c00916afc97fc0eb4238bc0562daf8d4bb4a8e880ea107d12f7a3c77aa35d` |
| `invalid/command--assistant-browser-action-open-path-too-long.json` | `cd7705240cfe4ee5c1b8a9868ab53e90f5347ca183c13e077357884e7ef8f6d6` |
| `invalid/command--assistant-browser-action-open-protocol-relative.json` | `1d6aa1893d5e76193ecc3524b907aa082aceb97234fb0791be87a814f518955e` |
| `invalid/command--assistant-browser-action-open-scheme.json` | `b5cc06ae19a3405aab1ac2456854f448bbc393dddbd063ec34e6919f2827cba0` |
| `invalid/command--assistant-browser-action-sign-in-malformed-password-ref.json` | `131323aeff6081ae271a5ec4a766ff457e4b899eef4e3700ef84656295e57d1e` |
| `invalid/command--assistant-browser-action-sign-in-password-too-long.json` | `76d31e9c020e3d2494492e1ed0fa0deaa5f93e003b0240422caa0ef84a183fc8` |
| `invalid/command--assistant-browser-action-sign-in-unknown-key.json` | `87176aa49770c0329052e4905af1526c5493c5504674ea71cc94f36f06c3ab14` |
| `invalid/command--assistant-browser-action-sign-in-without-credential.json` | `fd2c61ce519a0f86d6e649aceb5ba1f669d1dbadac6e3f77770d3e0153975290` |
| `invalid/command--assistant-browser-action-sign-in-without-password-ref.json` | `be387ca024a28d1521a1ea975f0b2f4aab96662d51ad283b117afdc4ea282142` |
| `invalid/command--assistant-browser-action-unknown-kind.json` | `d6852b2ef74e1709a7ffbcbfa2ee55958c3571cb5188fab8704e0e4bd174c308` |
| `invalid/command--assistant-browser-session-open-foreign-navigation-origin.json` | `27d19818285c345ef3ae37cb99451007a7d0c60eac65a2cb4bf6e1b514e32ef7` |
| `invalid/event--assistant-browser-action-result-console-too-many-entries.json` | `97f4cf409cc9a3e972e6fd2b9eb28aea55906b31eefff3ff62190fd741af1aa2` |
| `invalid/event--assistant-browser-action-result-failed-without-code.json` | `b1c233c4cb627855a511c2fde3091577811f0591d67bce335acbad5cd420b970` |
| `invalid/event--assistant-browser-action-result-free-text.json` | `496b0a9b1e6731cf88ac2346df46ca354f94be50818ebf163a7e7d1aba33f8ce` |
| `invalid/event--assistant-browser-action-result-network-errors-too-large.json` | `b9092c811bc2881f8ee3de8f37e4ce5aeb30c4aea8dfbcf8a1c973e676a4c4bf` |
| `invalid/event--assistant-browser-action-result-screenshot-too-large.json` | `76ef016d709c70e00a1e9610ad6fe2ba67a4ae0fb152f19e6b61c5f8e4e7c615` |
| `invalid/event--assistant-browser-action-result-snapshot-too-large.json` | `5bb3d16aa63c2e694ca11f85b5164bd75714a5d3149873ab82c0c099e3c00834` |
| `invalid/event--assistant-browser-session-state-opened-without-profile-fresh.json` | `b051f0dbe62e6379a8d93aa347fbe6a153ee26f211ce53b1b918c9ff4ba4532f` |

The app's list of these fixtures and its accept and reject test: `src/server/runner-protocol/v1/fixtures/assistant-browser-fixtures.test.ts`. Masking reference implementation and tests to transcribe for REQ-30 to REQ-33: `src/server/assistants/runner-browser/policies/{utf8-code-point,source-mapped-bytes,decode-browser-escapes,literal-byte-matcher,browser-value-variants,browser-value-redactor,redact-browser-text}.ts` and their `.test.ts` files (about 560 lines of source, 740 of tests).

## Slices, order and size

Each slice is committed and reviewed separately, leaves every gate green, and changes nothing observable for an existing deployment, because both features stay unadvertised until their gate (REQ-01 for PBD, REQ-64 for the browser) is met.

| Order | Slice | IDs | Owned paths (new unless noted) | Size estimate | Risk |
| --- | --- | --- | --- | --- | --- |
| 1 | S1 PBD | REQ-01 to REQ-13 | `api/runner/v1/preview_blueprint_draft*.go`, `api/runner/v1/testdata/preview_blueprint_draft_v1*`; `internal/previewdraft/` (detector, credential detector, validator, parsers for `package.json`, Dockerfile, compose, `.env*`); `internal/repo/preview_draft_sources.go`; `internal/daemon/preview_blueprint_draft_command.go`; changed: `api/runner/v1/protocol_features.go`, `internal/capability/capability.go`, `internal/config/` (new key), `internal/daemon/daemon.go`, `internal/daemon/command_receipt.go` | 2,500 to 3,500 lines including tests; standard to complex | critical |
| 2 | S2 browser protocol | REQ-20 to REQ-24 | `api/runner/v1/assistant_browser*.go`, `api/runner/v1/testdata/assistant_browser_v1/`; changed: `api/runner/v1/capability.go`, `internal/daemon/command_receipt.go`, `internal/daemon/daemon.go` (dispatch to a handler that rejects `unsupported_command` until S4) | 1,200 to 1,800 lines; standard | critical |
| 3 | S3 masking | REQ-30 to REQ-33 | `internal/browsermask/` | 1,200 to 1,700 lines; standard | critical |
| 4 | S4 engine and lifecycle | REQ-40 to REQ-45 | `internal/cdp/` (pipe transport, typed methods), `internal/assistantbrowser/` (launcher, profile, proxy, policy, session manager), `internal/daemon/assistant_browser_command.go`, `internal/config/assistant_browser.go` | 2,500 to 3,500 lines; complex | critical |
| 5 | S5 actions | REQ-50 to REQ-57 | `internal/assistantbrowser/actions/` (one file per action kind), snapshot renderer, buffers, result builder | 2,000 to 3,000 lines; complex | critical |
| 6 | S6 sign-in and release | REQ-60 to REQ-66 | `internal/assistantbrowser/actions/sign_in.go`, masking integration, capability gate, `internal/doctor/` check, docs, `CHANGELOG.md`, `packaging/release-version`, `internal/daemon/daemon.go` (`Version`), `docs/development/release-0.5.4.md` | 1,000 to 1,500 lines; standard | critical |

Why PBD first: it is independent of the browser, reuses proven scan code, has the most precise frozen vectors, and unblocks the app's PBD S5 live check. S2 and S3 are pure, testable without a browser and can be built in parallel by two implementers with disjoint paths (S2 touches `command_receipt.go`; S3 touches nothing shared). S4 to S6 are sequential.

Implementation plan per slice (test first in every step):

- [x] S1 (`done`; reviewed 8 December 2026, see "S1 review"): copy and pin vectors and fixtures (REQ-13) → Go types and strict wire validation, digest (REQ-02) → credential detector against `credential_detector` vectors plus D-14 cases (REQ-10) → draft and findings validator against `drafts`, `findings`, `command_grammar` (REQ-12) → tree reader on the scan Git runner (REQ-06 to REQ-08) → parsers and detector (REQ-09, REQ-11) → daemon handler, admission, journal, single result (REQ-03 to REQ-05) → capability token and configuration (REQ-01) → `sh scripts/check.sh` → `review_ready`.
- [x] S2 (`done`, re-reviewed 8 December 2026 after repair 1; F1 fixed, see "S2 re-review"): copy and pin fixtures (REQ-23) → capability fields and order test (REQ-20) → command validators (REQ-21) → event validators (REQ-22) → journal redaction and resend digest (REQ-24) → checks → `review_ready`.
- [ ] S3: port with transcribed tests module by module in the app's order (code points, source map, decoder, matcher, variants, redactor, text redaction) → cost test → fail-closed → checks → `review_ready`.
- [x] S4 (`done`, re-reviewed 8 December 2026 after repair 1; S4-R1-01 fixed, see "S4 re-review"): CDP pipe transport with a fake peer → launcher flags and environment → profile lifecycle and start sweep → host matcher and loopback proxy → Fetch interception → open, close, deadline, crash, resend, sequence → real-Chromium tests → checks → `review_ready`.
- [x] S5 (`done`, re-reviewed 8 December 2026 after repair 1 and the OQ-S5-1 planner correction; S5-F1 and S5-F2 fixed, see "S5 re-review"): ref registry and snapshot renderer → each action kind → buffers and error mapping → result builder with D-09 order and the REQ-22 validator → no-token sentinel → real-Chromium tests → checks → `review_ready`.
- [ ] S6: `sign_in` refusal table → fill → masker wiring for every field → sentinel proof → advertising gate and doctor → docs, CHANGELOG, version 0.5.4 → full checks → `review_ready`.

## Verification plan and results

Commands (runner worktree root, Go toolchain from `go.mod`):

| Command | For | Result |
| --- | --- | --- |
| `go test -race ./api/runner/v1/...` | REQ-02, REQ-04, REQ-10, REQ-12, REQ-13, REQ-20 to REQ-23 | S1: passed 8 December 2026 (race; coverage 88.3%). S2: passed 8 December 2026 with `-race` (coverage 90.7%) |
| `go test -race ./internal/previewdraft/... ./internal/repo/... ./internal/capability/... ./internal/config/...` | S1 | passed 8 December 2026 with `-race`, together with `./internal/remoteconfig/... ./internal/validation/... ./cmd/meltora-runner/...`. Coverage: previewdraft 98.4%, repo 86.9%, validation 88.7%, capability 93.1% |
| `go test -race ./internal/browsermask/...` | S3 | S6: passed 8 December 2026 with `-count=1 -race -cover` (99.2%, including the `WithBytes` tests) |
| `go test -race ./internal/cdp/... ./internal/assistantbrowser/...` | S4, S5, S6 (fake CDP) | S4: passed 8 December 2026 with `-race` (cdp 14 tests, assistantbrowser 68 tests; the 3 real-Chromium tests skip without the variable). S5: passed 8 December 2026 with `-count=1 -race -cover` together with `api/runner/v1` (90.7%), `internal/browsermask` (99.1%) and `internal/daemon`: cdp 93.1%, assistantbrowser 105 tests, 83.9% (the 4 real-Chromium tests skip without the variable). S6: passed 8 December 2026 with `-count=1 -race -cover`: cdp 93.1%, assistantbrowser 85.7% (77.8 s) |
| `MELTORA_RUNNER_REAL_CHROMIUM=<path> go test -race -run Real ./internal/assistantbrowser/...` | REQ-66 | S4: ran and passed 8 December 2026 with `/usr/bin/google-chrome` (engine 153.0.8010.36), 3 of 3 tests, about 0.7 s each; rerun after the gosec fixes also passed. S5: ran through `heavy` and passed 8 December 2026 with `/usr/bin/google-chrome` (engine 153.0.8010.36), 4 of 4 tests, including `TestRealChromiumActions` (19 actions, 2.29 s). S6: ran through `heavy` and passed 8 December 2026 on Google Chrome 153.0.8010.36, 6 of 6 tests (8.5 s), including `TestRealChromiumSignInFillsSubmitsAndMasksTheCredential` (1.10 s) |
| `go test -race ./internal/daemon/...` | REQ-03 to REQ-05, REQ-24, REQ-43 to REQ-45, REQ-56, REQ-63 | S1: passed 8 December 2026 with `-race` (333 s). Draft handler functions are 67% to 100% covered. S2: passed 8 December 2026 with `-race` (283 s, coverage 88.0%), including the three REQ-24 tests. S4: passed 8 December 2026 with `-race` (302.9 s), including the eight new assistant browser session tests. S5: passed 8 December 2026 with `-race` (283.8 s, coverage 88.0%), including `TestAssistantBrowserManagerExecutesActions`. S6: passed 8 December 2026 with `-race` (285.9 s, coverage 88.0%), including the readiness, sentinel (REQ-63) and version tests |
| `sh scripts/check.sh` (format, vet, test, govulncheck, gosec) | every slice | S1: `format names vet vuln sec` passed 8 December 2026. The `test` step was replaced by `heavy go test -count=1 ./...` (61 packages ok) plus `-race` over the touched packages. S2: `format names vet vuln sec` passed 8 December 2026 after two gosec G101 false positives on rule names were fixed by renaming. `heavy go test -count=1 ./...` passed for all packages, with S3's `internal/browsermask` present in the tree. S4: `format names vet vuln sec` passed 8 December 2026 after gosec G302 and G204 were fixed in code (no `#nosec`); `test` replaced by `-race` over the touched packages. S5: `format names vet vuln sec` passed 8 December 2026 at the first run (0 reachable vulnerabilities); `test` replaced by `-race` over the touched packages. S6: `format names vet vuln sec` passed 8 December 2026 (exit 0, 0 reachable vulnerabilities); `test` replaced by `-race -cover` over the ten touched packages |
| `go test -coverpkg=./... -coverprofile=coverage.out ./... && go tool cover -func=coverage.out` | coverage ≥ 80% for new packages | not run |
| `sha256sum` of each copied file against the app path | REQ-13, REQ-23 | S1: passed 8 December 2026. The vectors and 12 of 12 fixtures equal the app files at `63e0d0baa`. S2: passed 8 December 2026. `cmp` of 43 of 43 assistant browser fixtures (21 valid, 22 invalid) against `src/server/runner-protocol/v1/fixtures/{valid,invalid}/` at `63e0d0baa` found no difference, and `TestAssistantBrowserFixturesArePinnedCopiesOfTheAppFiles` pins each SHA-256. |
| App side, read only: `pnpm previews:blueprint-draft-vectors:check` in the app worktree | proves the copied PBD vector file is the app's current one | passed 8 December 2026 at `63e0d0baa` ("is current") |

There is no app-side Go interop test for these contracts; conformance is the runner's tests over the pinned copies. Live checks on the local stack (app PBD S5, browser V-LIVE) are the master's after release and are out of this record's verification.

## Risk register

- **Repository content (S1).** A malicious repository targets Git (hooks, filters, config) and the parsers (YAML bombs, deep JSON, huge files). Controls: D-02 no working tree, fixed Git options, bounded output, alias and depth limits, file limits, REQ-06 to REQ-08 tests.
- **Secret copying (S1).** `.env*` and compose values, credential-like strings. Controls: keys only, detector port with vectors, sweep, D-14, sentinel scans of events, journal and logs.
- **Browser compromise (S4).** Untrusted pages run JavaScript in a real Chromium. Controls: Chromium sandbox mandatory, pipe instead of a debugging port, scrubbed environment, per-session profile, process group kill, popups, downloads, dialogs and permissions off. Residual: the browser parent process runs as the runner user (OQ-02).
- **Egress (S4).** Pages try to reach other hosts, exfiltrate through DNS, WebRTC, QUIC or service workers. Controls: two layers (D-12), QUIC and non-proxied UDP off, DNS prefetch off, deny by default. Residual: DNS resolution of allowed hosts goes through the proxy host's resolver only.
- **Token and credential leakage (S2, S5, S6).** Journal, logs, panics, support bundles, reported paths and page echoes. Controls: D-06 memory-only commands, D-09 mask before truncate, masker includes the token, REQ-24 and REQ-63 sentinel scans.
- **Masking divergence (S3).** A weaker port leaks; a different over-redaction changes results. Controls: transcribed app test cases, documented derived values and gaps kept identical, cost test. The app redacts again (REQ-47), but the runner does not rely on it.
- **Detector divergence (S1).** RE2 versus JavaScript semantics. Controls: dialect rules (a) to (d), D-14, vectors. A divergence loses a draft but never stores a credential, because the app re-runs the sweep.
- **Operational.** Chromium availability and sandbox support differ per distribution (AppArmor restrictions on unprivileged user namespaces on recent Ubuntu). Controls: advertise only after a successful probe; doctor names the failing step.

## 14-R and 15-R

Measured on 8 December 2026; both are **deferred** to separate runner tickets.

- **14-R (assistant model steps, app `org-assistants-subscriptions.md`).** Not fully specified: the app contract says the exact CLI flags for disabling the built-in tools of `claude` and `codex`, setting the system prompt and stopping after the first tool request "are not verified and belong to 14-R". The runner has none of it today (no `assistant_model_step*` fields in `api/runner/v1/capability.go`, no command, no event). It needs non-interactive CLI runs in an empty directory with the customer's login, the offered tools through `internal/mcpbridge`, refusal of built-in file, shell and web tools per CLI version, progress and result events, cancel within 2 s and failure mapping. Estimate: 3 to 4 slices, complex, critical (customer subscription logins and tool authority), plus a research step per CLI. Frozen inputs exist (`fixtures/valid/*assistant-model-step*`, 4 files; `fixtures/invalid/*assistant-model-step*`, 6 files).
- **15-R (hosted preview stop and start, app `org-assistants-preview-leases.md`).** Fully specified (REQ-12, D-02 to D-05; vectors `src/server/previews/hosting/test-support/hosted-preview-stop-start-v1-vectors.json` with `stop-request`, `stop-result-succeeded`, `start-request`, `start-result-passed`, `start-result-failed-check`), but not small: two new lifecycle actions on the hosted lifecycle authority (`internal/daemon/preview_hosted_lifecycle_command.go`, 235 lines; `internal/previewhost/docker.go`, 622 lines), container stop and start that keeps volumes, network and route registration, re-running the blueprint's required checks with signed per-check observations, capability actions, and real Docker tests. Estimate: 1 to 2 slices, standard, critical (signed readiness and container control). Independent of 16-R; can follow 0.5.4 as its own release.

## Open questions

Decided, not open: release 0.5.4 built alone on `feat/runner-16r` (D-01). OQ-01, OQ-02 and OQ-04 were answered by the master on 8 December 2026 (D-15); OQ-03 remains information only.

- **OQ-01 v0.5.3 tag.** `origin/main` carries the v0.5.3 changes (`CHANGELOG.md` "Unreleased / v0.5.3") but `packaging/release-version` is still `0.5.2` and there is no `v0.5.3` tag. S6 assumes 0.5.3 is released from `main` before 0.5.4 and adds a separate `v0.5.4` section. If 0.5.3 is never tagged on its own, S6 instead renames the unreleased section to `v0.5.4` and merges both lists. Affects only S6.
- **OQ-02 Browser OS user (D-10).** The Chromium parent process runs as the runner's OS user, protected by Chromium's renderer sandbox and a scrubbed environment. A browser-process exploit would reach what that user can read (runner identity key, journal). Running the browser as a separate unprivileged user, or in a container, is stronger and costs packaging work (a new system user and sudoers-free launch, or a new image). The plan proceeds with D-10 unless the master asks for the stronger option before S4; the stronger option would add about one standard slice to S4.
- **OQ-03 Information only (D-14).** The app's dialect notes (a) to (d) omit JavaScript `\s` versus RE2 `\s`. The runner implements the JavaScript class. No app change is proposed; the master may want the app record to mention it for other runner ports.
- **OQ-04 Release grouping.** The plan releases PBD and the browser together in 0.5.4 (D-01). If S4 to S6 take long, S1 alone could be released earlier as 0.5.4 and the browser as 0.5.5; this changes only S6's version step. The plan keeps one release unless the master says otherwise.

## Implementation report

### S1 implementation

Status: `review_ready` (8 December 2026, `develop-implementer`, Opus 5.5). Not committed. Every step was written test-first; each red run below failed before the code it names existed.

Red and green evidence, in build order:

| Step | REQ | Tests | Red | Green |
| --- | --- | --- | --- | --- |
| Pins, types, digest, ids, wire shape, `JSON.stringify` length | REQ-02, REQ-13 | `api/runner/v1/preview_blueprint_draft_test.go` | build failed, undefined symbols | 8 passed |
| Strict command, result, draft, findings and command-grammar validators; every vector section and the 12 fixtures; credential detector cases | REQ-02, REQ-04, REQ-10, REQ-12 | `internal/validation/preview_blueprint_draft_test.go` | undefined symbols | 244 passed |
| Tree selection (depth, skipped directories, allowlist, `bun.lockb` presence, symlinks, oversize, bad paths, 201 files, 4 MiB + 1) | REQ-07, REQ-08 | `internal/previewdraft/tree_test.go` | undefined `SelectTree` | 3 passed |
| Git reader on the scan transport with a hostile local origin (hooks, `core.hooksPath`, filter driver, fsmonitor, submodule, LFS pointer: no marker; temp directory gone), read deadline mid-read, failures, SHA-256 origin | REQ-06, REQ-08 | `internal/repo/preview_draft_sources_test.go` | undefined symbols | 6 passed |
| Parsers (JSON depth 32, YAML aliases, tags, size), Dockerfile, compose, `.env*`, detector, sweep repairs, bounds, sanitization; property test that every detector output passes the validator | REQ-08 to REQ-12 | `internal/previewdraft/*_test.go` | undefined symbols | 34 passed plus the property test |
| Capability token gate and signed payload | REQ-01 | `internal/capability/preview_blueprint_draft_test.go` | undefined field `PreviewBlueprintDraft` | 107 passed in the package |
| Configuration key in `config.yaml`, `runner.local.yaml` and the merge | REQ-01 | `internal/config/preview_blueprint_draft_test.go`, `internal/remoteconfig/preview_blueprint_draft_test.go` | undefined symbols | 359 passed across both packages |
| `configure` keeps the local option | REQ-01 | `cmd/meltora-runner/configure_preview_blueprint_draft_test.go` | "configure dropped the saved preview blueprint draft option" | 11 passed (with the preview hosting tests) |
| Daemon: boundary, refused commands, option off, platform, admission on the shared scan slot, one validated result, replay, content conflict, restart, uncertain recovery, failure-code table, stop, pause, cancel, lease deadline, clamping, sentinel scan of events, journal files and debug logs, capability publication | REQ-01, REQ-03 to REQ-05, REQ-09 | `internal/daemon/preview_blueprint_draft_command_test.go` | `go vet`: undefined `previewBlueprintDraftReadFunc`, `validatePreviewBlueprintDraftCommandBoundary` and the other handler symbols | 44 tests and subtests passed; `-run 'PreviewBlueprintDraft\|AgentConfigScan'` 110 passed |

Per requirement:

| ID | Status | Evidence |
| --- | --- | --- |
| REQ-01 | implemented, one deviation | Detector table (off by default; on with 0, nil, 1, 2 repositories; on without git), sorted and unique token, signature verifies; daemon publishes the token only when enabled. Deviation 1 below (digest). |
| REQ-02 | implemented | Vectors (`commands`, `command_digests`) and the 4 command fixtures; daemon refusals (digest mismatch, limits differ, unknown authority, limits and payload fields, uppercase request id, wrong envelope id) are `rejected` `invalid_command` with no read and no event. |
| REQ-03 | implemented | Option off and non-Linux/macOS platform `unsupported_command`; expired and 11-minute leases `lease_rejected`; paused, draining, job, proposal, running scan give `runner_paused`, `runner_draining`, `runner_busy`; unknown repository `repository_unavailable` with no read; journal command record has no `provider_credential`; same id with other content is `journal.ErrCommandContentConflict` and is not read again; replay after a stored result sends no second event. |
| REQ-04 | implemented | Result id `preview-blueprint-draft-result-<request_id>`, authority echoed, `command_message_id`, `observed_at` ≤ lease, late success clamped to `failed` `deadline_exceeded`; the runner validates its own event; event fixtures and `results` vectors. |
| REQ-05 | implemented | Failure table in the daemon test (every code, GitHub and non-GitHub origins); results carry no transport diagnostic or token. |
| REQ-06 | implemented | Hostile local origin integration test; no working tree; temp directory removed. |
| REQ-07 | implemented | Synthetic tree and local origin tests. |
| REQ-08 | implemented | 201 files, 4 MiB + 1, read deadline, JSON depth 33, alias bomb, custom tag, oversize YAML. |
| REQ-09 | implemented | Env mapping table; sentinel test over events, every state-dir file and a debug `slog` handler. |
| REQ-10 | implemented | `credential_detector` vectors and the D-14 runner-own cases; sweep table. |
| REQ-11 | implemented | Fixture-repository detector tests named in the contract. |
| REQ-12 | implemented | `drafts`, `findings`, `command_grammar` vectors; property test. |
| REQ-13 | implemented | Pin test plus `sha256sum`: vectors `9b3807e4…69fb3` equal to the app file at `63e0d0baa`; 12 of 12 fixtures equal to `src/server/runner-protocol/v1/fixtures/`. |

Changed paths.

New:

- `api/runner/v1/preview_blueprint_draft.go` and `_test.go`
- `api/runner/v1/testdata/preview_blueprint_draft_v1_vectors.json`
- `api/runner/v1/testdata/preview_blueprint_draft_v1/` (12 fixtures)
- `internal/validation/preview_blueprint_draft_authority.go`, `_content.go`, `_finding.go`, `_tree.go` and `preview_blueprint_draft_test.go`
- `internal/previewdraft/` (tree, JSON, YAML, package, Dockerfile, compose, env, services, sweep, draft, with tests)
- `internal/repo/preview_draft_sources.go` and `_test.go`
- `internal/capability/preview_blueprint_draft.go` and `_test.go`
- `internal/config/preview_blueprint_draft.go` and `_test.go`
- `internal/remoteconfig/preview_blueprint_draft_test.go`
- `internal/daemon/preview_blueprint_draft_command.go`, `preview_blueprint_draft_recovery.go` and `preview_blueprint_draft_command_test.go`
- `cmd/meltora-runner/configure_preview_blueprint_draft_test.go`

Changed:

- `api/runner/v1/jobs.go`: the `preview_blueprint_draft` payload field.
- `internal/capability/capability.go`: the detector option.
- `internal/config/config.go`: the key.
- `internal/remoteconfig/local.go` and `merge.go`: the local key and its merge.
- `cmd/meltora-runner/configure_command.go`: keep the saved block.
- `internal/repo/scan_snapshot.go`: `scanPinnedOrigin` is shared with the draft reader.
- `internal/daemon/agent_config_scan_command.go`: `beginAgentConfigScanSlot` and `endAgentConfigScanSlot` are shared by scan and draft; scan behavior is unchanged.
- `internal/daemon/command_receipt.go`: the strict draft wire check runs before the struct decode, and the draft field is refused on other commands.
- `internal/daemon/daemon.go`: dispatch, boundary and capability input.
- `docs/configuration.md`: the option.

Decisions and deviations for the reviewer:

1. **REQ-01 digest.** The runner configuration digest is the dashboard delivery digest. `preview_blueprint_draft` is host-local, like `preview_hosting`, so it cannot change that digest without changing the delivery protocol. Instead, the test proves that the signed manifest payload digest changes when the option changes and that the signature verifies. Open question Q-S1-1.
2. **No `configure` flag.** The option is set by editing `runner.local.yaml` or `config.yaml` (documented); `configure` keeps it. A `--preview-blueprint-draft on|off` flag is a follow-up.
3. **Validators location.** The validators live in `internal/validation` (next to the other protocol validators) rather than `internal/previewdraft`. The credential detector reuses, unchanged, the existing Go port in `internal/validation/preview_blueprint_v1.go`. That port already uses the JavaScript `\s` class (D-14). The `credential_detector` vectors and the U+00A0, U+2028 and U+FEFF cases run against it.
4. **Size check.** The 32,768-byte check uses the existing preview blueprint canonical JSON writer. Its byte length matches `JSON.stringify` (`TestPreviewBlueprintDraftJSONByteLengthUsesJavaScriptStringify`). It is therefore exact, rather than the stricter Go encoder length that the contract allowed.
5. **SHA-256 commits.** A commit id that is not 40 lowercase hex characters (a SHA-256 repository) gives `failed` `checkout_failed`, because the result validator accepts only 40-character commit ids.
6. **Lenient parsing.** A malformed `package.json` or compose file is ignored (no draft from it, no failure). A depth or alias limit, or a non-core YAML tag, still gives `limit_exceeded`.
7. **Detection details the contract leaves open.**
   - The first matching candidate script is used per slot.
   - Service names are sanitized to lowercase `[a-z0-9-]`, trimmed, and deduplicated with a numeric suffix.
   - Caps: 8 services, 128 env keys, and 64 findings kept by priority (`needs_human`, `unpinned_image`, `secret_value_not_copied`, `default_value`, `detected`).
   - Env files are read in the order `.env.example`, `.env.sample`, `.env.template`; compose files in the order `compose.yaml`, `compose.yml`, `docker-compose.yaml`, `docker-compose.yml`.
   - A compose service with `build` is the app.
   - A repository with only an env file drafts an app with env only.
   - A tie between two `package.json` files at the same depth gives `{schema_version: 1}` plus `needs_human`.
8. **Credential-like path.** A credential-like `source_path` segment that the sweep cannot repair gives `limit_exceeded`, following the REQ-10 "any other match" rule. Open question Q-S1-2.
9. **Shared scan slot (D-04 d).** The draft holds the scan's cancel slot, active-command set and wait group. Emergency stop, pause, job admission, update drain, proposal admission and shutdown therefore stop or wait for it without new code paths.
10. **Validator order.** Some validator helpers were written slightly ahead of their vector tests, within the same red/green step.

Verification run on 8 December 2026:

- `gofmt -l .`: empty.
- `go vet ./...` and `GOOS=darwin go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec`: passed. govulncheck: 0 reachable vulnerabilities. gosec: no findings.
- `~/.local/bin/heavy go test -count=1 ./...`: 61 packages ok, 0 failures. The full output was kept in the session scratchpad.
- `heavy go test -race -count=1` over `api/runner/v1`, `previewdraft`, `repo`, `capability`, `config`, `remoteconfig`, `validation`, `daemon` and `cmd/meltora-runner`: all passed.
- Coverage: previewdraft 98.4%, repo 86.9%, validation 88.7%, capability 93.1%, `api/runner/v1` 88.3%.
- `check.sh test` (race over the whole repository, 40-minute budget) was not run in full. Race was run over the touched packages instead.

Open questions:

- **Q-S1-1.** Should REQ-01's "changes the runner configuration digest" be read as the signed manifest digest? Making a host-local key change the delivery digest would be a protocol change.
- **Q-S1-2.** Is `limit_exceeded` the intended outcome for an unrepairable credential-like path in a finding, rather than dropping the finding?

### S2 implementation

Status: `review_ready` (8 December 2026, `develop-implementer`, Opus 5.5). Not committed. Nothing is advertised: the capability fields exist, but no code sets them until S6 (REQ-64).

Red and green evidence:

| Step | REQ | Tests | Red | Green |
| --- | --- | --- | --- | --- |
| Fixtures copied and pinned; capability fields, all-or-none validator, manifest key order; command and event validators; digest and routing | REQ-20 to REQ-23, REQ-24 (pure part) | `api/runner/v1/assistant_browser_{fixtures,capability,command,event,receipt}_test.go` (19 test functions, table tests per rule) | All five API test files were written before any implementation. The first run was a build failure: `unknown field AssistantBrowserTransportVersion in struct literal of type CapabilityManifest`, `undefined: ValidateAssistantBrowserCapability`, and so on, then `FAIL [build failed]`. | `heavy go test -count=1 -run 'AssistantBrowser\|CapabilityManifestKeyOrder' ./api/runner/v1/`: ok |
| Daemon intake: valid commands are refused with `unsupported_command`; invalid and hybrid commands with `invalid_command`; resend semantics; secrets absent from journal, logs and support bundle | REQ-21, REQ-24 | `internal/daemon/assistant_browser_command_test.go` (3 test functions) | Not shown red. These tests were written after the daemon intake code and passed on their first run. The sentinel assertions were checked by reading the code, not by a failing run. | `heavy go test -count=1 -run 'AssistantBrowser\|OnCommand\|CommandReceipt\|Durable' ./internal/daemon/`: ok |

Changed paths:

- New: `api/runner/v1/assistant_browser.go` (constants, kinds, codes), `assistant_browser_field_error.go`, `assistant_browser_wire.go`, `assistant_browser_text.go`, `assistant_browser_session_open.go`, `assistant_browser_sign_in.go`, `assistant_browser_action.go`, `assistant_browser_command.go`, `assistant_browser_session_state_event.go`, `assistant_browser_action_result_event.go`, `assistant_browser_capability.go`, `assistant_browser_receipt.go`, plus the five `_test.go` files.
- New: `api/runner/v1/testdata/assistant_browser_v1/{valid,invalid}/` (43 byte copies).
- Changed: `api/runner/v1/capability.go` (three `omitempty` fields after `ElevatedCapabilityTransportVersion`, per D-05).
- Changed: `api/runner/v1/jobs.go` (three pointer fields on `CommandPayload`).
- Changed: `internal/daemon/command_receipt.go` (browser digest, redacted durable record, decode routing).
- New: `internal/daemon/assistant_browser_command.go` and `internal/daemon/assistant_browser_command_test.go`.

Requirement status (implementer view; the reviewer decides):

- **REQ-20 (capability fields).** Implemented. The fields, validator and key-order test match the app's pinned order. The valid manifest fixture validates and the partial one is refused (`all_or_none` at `assistant_browser`). Nothing sets the fields.
- **REQ-21 (commands).** Implemented. There are strict parsers for open, action (ten kinds) and close. The 12 valid command fixtures are accepted and round-trip; the 14 invalid fixtures are refused at their named path and rule. Table tests cover each bound at and over its limit, the D-14 path rules, credential and trim rules, UTF-16 lengths, malformed JSON and duplicate keys.
- **REQ-22 (events).** Implemented. `ValidateAssistantBrowserSessionStateEvent` and `ValidateAssistantBrowserActionResultEvent` marshal and re-parse strictly. The 8 valid event fixtures pass and the 7 invalid ones fail. Bound tests cover console, network, screenshot, title, snapshot, `failure_code` presence and the 1,992,294-byte total.
- **REQ-23 (pinned fixtures).** Implemented: 43 of 43 byte-equal and SHA-256 pinned.
- **REQ-24 (journal and resend).** Partly implemented. Done:
  - The durable record for any browser command holds only `assistant_browser_command_receipt: {routing, content_digest}`. Routing is command, `browser_session_id`, `action_id` and `kind`, each kept only if it matches its pattern.
  - The digest drops `access` (open) and `action.credential` and `action.text` (action), so a resend with a new token, credential or text is the same command. Any other change is a conflict.
  - A sentinel scan covers every file in the state directory (journal database and WAL, after close), debug-level logs and a generated support bundle. It runs after open, `sign_in`, `type`, invalid commands, a hybrid payload and a case-variant payload.

  Deferred to S4: "the latest payload is used, no second browser starts". There is no browser yet. A resend after the terminal receipt re-sends the durable acknowledgement.

Decisions and deviations:

1. **`daemon.go` not changed.** A valid browser command decodes and then reaches the existing `executeCommand` default, which rejects it as `unsupported_command`. S4 adds the dispatch case.
2. **`internal/daemon/assistant_browser_command.go` created in S2.** The slice table lists it under S4. It holds only the intake helpers (probe, digest, redacted record, decode), and S4 extends it.
3. **`jobs.go` changed.** The slice table did not list it. The three pointer fields let `decodeCommandPayload` return the parsed operation.
4. **One first refusal in a fixed order.** For each object, the check order is: missing required keys, then unknown keys (sorted), then fields in schema order, then cross-field rules (navigation origin, state fields, `failure_code` presence, total size). Errors carry a path and a rule, never a value.
5. **Capability zero values.** A zero version, empty engines or zero max sessions count as absent, because `omitempty` cannot tell them apart on the wire.
6. **Hybrid and case-variant payloads.** A non-browser command that carries a browser field is refused as `invalid_command`. Any payload that carries browser fields, under any key case, is journaled in the redacted form.
7. **Secrets redacted when formatted.** `AssistantBrowserAccess` and `AssistantBrowserSignInCredential` implement `String`, `GoString` and `LogValue` as `[redacted]`.

8. **Sign-in rule names.** The rules are `sign_in_length` and `sign_in_control_character`, because gosec G101 flagged the earlier `credential_*` names. These names are internal to the runner. No fixture or app contract uses them.

Verification run on 8 December 2026:

- `gofmt -l .`: empty.
- `go vet ./...`: clean.
- `heavy go test -race -count=1 -cover ./api/runner/v1/... ./internal/daemon/...`: ok. Coverage: `api/runner/v1` 90.7%, `internal/daemon` 88.0%.
- `heavy go test -count=1 ./...`: exit 0. All packages ok, including S3's `internal/browsermask`.
- `sh scripts/check.sh format names vet vuln sec`: passed. govulncheck: 0 reachable vulnerabilities. gosec: 0 issues after the rename. The targeted `-race` tests were re-run after the rename and passed.
- `cmp` of the 43 fixtures against the app at `63e0d0baa`: 43 equal.

Open question:

- **Q-S2-1.** REQ-24's "the latest payload is used" for a resent open is S4 behaviour. In S2, a resend after the terminal receipt re-sends the stored acknowledgement. S4 must keep the latest `access` in memory when it starts the browser.

#### S2 repair 1

Status: `review_ready` (8 December 2026, `develop-implementer`, Opus 5.5, the one directed repair pass for F1). Not committed.

- **Cause.** `abBoundedUnits` counted UTF-16 code units, but the app's zod 4.6.7 `z.string().min/max` counts Unicode code points.
- **Correction.** The helper is now `abBoundedCodePoints` in `api/runner/v1/assistant_browser_wire.go`. It uses `utf8.RuneCountInString`, and the minimums are unchanged. That fixes the `type` text (0 to 2000), each `select` value (1 to 200) and the `wait_for` text (1 to 200).
- **Every other S2 text limit checked.** All app limits for these fields are zod `.min/.max`, so code points are the right unit everywhere. The same helper therefore now also serves:
  - the access token (`.max(4096)`), egress hosts (255) and the origin (261), through `abPattern`;
  - the screenshot base64 (4 to the maximum).

  Their patterns are ASCII-only, so their verdicts do not change. Other limits already used the right unit: sign-in credentials count code points through `Array.from`; `boundedText` fields (title, snapshot, console, network path) count UTF-8 bytes, as the app does.
- **Constant names.** The length constants were renamed from `...Units` to `...Characters`, matching the app's `MAX_..._CHARACTERS` names.
- **Tests.** In `api/runner/v1/assistant_browser_command_test.go` (`TestAssistantBrowserActionRules`), the two old astral cases encoded the UTF-16 count (1000 emoji accepted, 1000 + `a` refused). They were replaced with: `type` 2000×U+1F600 accepted and 2001 refused; a `select` value and the `wait_for` text 200×U+1F600 accepted and 201 refused.
- **Red.** `heavy go test -count=1 -run AssistantBrowser ./api/runner/v1/` FAILed on `type_astral_at_limit`, `select_astral_at_limit` and `wait_for_astral_at_limit`, each with `too_long`.
- **Green.**
  - Same command: ok.
  - `gofmt -l .`: empty. `go vet ./...`: clean.
  - `heavy go test -count=1 -race -cover ./api/runner/v1/...`: ok (coverage 90.7%).
  - `go test -run 'AssistantBrowser|OnCommand' ./internal/daemon/`: ok.
  - `sh scripts/check.sh format names vet vuln sec`: passed. govulncheck found 0 reachable vulnerabilities; gosec reported no issues.
- **Reviewer boundary harness.** The harness was rebuilt against the worktree and re-run (`r16r-s2-review/enumerate.ts` with `goharness/harness`): `{"cases":125715,"accepted":8555,"mismatches":0}`. Before the repair it found 8,535 accepted and 20 mismatches.
- **Changed paths:** `api/runner/v1/assistant_browser_wire.go`, `assistant_browser.go`, `assistant_browser_text.go`, `assistant_browser_action.go`, `assistant_browser_session_open.go`, `assistant_browser_action_result_event.go` and `assistant_browser_command_test.go`.

### S3 implementation

S3 status: review_ready

8 December 2026, `develop-implementer`, Opus 5.5. Not committed. The work stayed inside `internal/browsermask`; no shared file was edited. The app and this record agree on every masking claim checked (16-R handoff, B16-R4-01, B16-R5-01, B16-R7-01), so nothing was escalated.

Red: before any implementation, `go test ./internal/browsermask/...` failed to build with undefined `mappedBytes`, `escapeKinds`, `newLiteralMatcher`, `valueVariants`, `newValueRedactor`, `valuePatterns`, `RedactText`, `Replacement` and `NewMasker`.

| REQ | Status | Tests | Evidence |
| --- | --- | --- | --- |
| REQ-30 | implemented | `redact_text_test.go`, `value_redactor_test.go`, `value_variants_test.go`, `decode_escapes_test.go`, `literal_matcher_test.go`, `source_mapped_test.go` | Every case of the six named app tests transcribed with the same input and output; expected strings for encoded forms were generated by running the app module under node. Source spans are Go byte offsets instead of UTF-16 indices (see decisions). A scratch differential run (not committed) of 8,000 random texts and values built from 12 app-side encoders compared `RedactText` with the app's `redactBrowserText`: 0 mismatches, before and after the gosec refactor. |
| REQ-31 | implemented | `redact_text_test.go`, `value_variants_test.go` | Real tab, newline, backspace, form feed and carriage return; `billing\tomitted`/`tom`, `Status:\ninactive`/`nina`, `u0074est`, `u0032024`; `C:\u0074est%21` with `u0074est!` masked. The B16-R7-01 gap is kept: `C:\ucafe%2Bword` and `x%25ab12%2520pass` stay unmasked, `C:\ucafe word` gives `C:\u[redacted]`. Values starting with `/`, `"` or `\` derive nothing. |
| REQ-32 | implemented | `cost_test.go`, `regexp_gate_test.go` | 20 values of 256 characters against 512 KiB of `%2525`, `%25` and value-prefix floods: median of 5 runs, 512 KiB at most 3 times 256 KiB, under a 2 s bound (about 14 ms at 256 KiB and 28 ms at 512 KiB without race). The redactor alone, 512 KiB against 1 MiB, also at most 3 times. The app's three 256 KB floods run under 250 ms. A value hidden in a flood is masked once. The AST gate allows only one `regexp.MustCompile` of a string literal in a package-level variable (the fixed preview-secret pattern). |
| REQ-33 | implemented | `masker_test.go`, `redact_text_test.go` | Text over 524,288 UTF-16 code units returns `ErrTextLimit`; `Result.Section` returns `"", false` for a section over the remaining budget and still masks later, smaller sections (title, path); a nil or unbuildable masker drops every section; `Masker.With` refuses invalid UTF-8, a value over 4096 bytes and more than 64 values. `fmt` verbs and `slog` JSON at debug level never print a sentinel value. |

Changed paths (all new): `internal/browsermask/source_mapped.go`, `decode_escapes.go`, `literal_matcher.go`, `value_variants.go`, `value_redactor.go`, `redact_text.go`, `masker.go`, and the tests `source_mapped_test.go`, `decode_escapes_test.go`, `literal_matcher_test.go`, `value_variants_test.go`, `value_redactor_test.go`, `redact_text_test.go`, `masker_test.go`, `cost_test.go`, `regexp_gate_test.go`, `race_test.go`, `norace_test.go`.

Decisions and deviations:

- Source index is the Go string byte offset, not the app's UTF-16 index. Outputs are identical; only the internal span numbers differ, so `source_mapped_test.go` states spans in bytes.
- An invalid UTF-8 byte maps to U+FFFD, the Go analogue of the app's lone surrogate.
- The 524,288 budget counts UTF-16 code units, as the app's `length` does, and is checked before any work.
- `MaxValues` is 64 and `MaxValueBytes` is 4096 (the app's sign-in token maximum). Distinct values are counted by SHA-256 digest.
- `Masker` and `Result` implement `fmt.Formatter` and `slog.LogValuer` so they print only the type name.
- `RedactValue` walks map keys in sorted order; the budget depends only on the total, so the outcome is unchanged.
- JavaScript `\s` is written out in the secret pattern (D-14); U+0085 is not whitespace, matching V8.
- Timing bounds are multiplied by 12 under `-race` (`race_test.go`, `norace_test.go`).
- gosec G115 was cleared by typed arithmetic (hex digits as `byte`, code units as `rune`) and a checked `int32` conversion that panics above `math.MaxInt32`, which the budget makes unreachable; no `#nosec`.

Verification on 8 December 2026:

- `gofmt -l internal/browsermask`: empty. `go vet ./internal/browsermask/...`: clean.
- `~/.local/bin/heavy go test -count=1 -race -cover ./internal/browsermask/...`: ok, coverage 99.1%. Without race: 160 tests passed.
- `sh scripts/check.sh names vuln sec`: passed (gosec no findings). `format` and `vet` fail only on S2's in-progress files: `api/runner/v1/assistant_browser_fixtures_test.go` is not gofmt-clean and `api/runner/v1/assistant_browser_command_test.go:262:85` has an illegal byte order mark.

Open questions:

- **Q-S3-1.** S5 and S6 must route every reported section through `Result.Section` and turn a `false` into an empty section with `truncated: true`; the type for that flag belongs to S2.
- **Q-S3-2.** Values are `string`; if REQ-61 keeps sign-in values as `[]byte` to zero them, `With` needs a `[]byte` variant.

#### S3 repair 1

Fixes S3-R1-01 (REQ-33). `redactValueWith` in `internal/browsermask/redact_text.go` returned every type other than `string`, `[]any` and `map[string]any` unchanged, so typed Go containers passed secrets through. It now fails closed: `nil`, `bool`, `float64` and `json.Number` pass through, and any other type, at any depth, returns `nil` and the new exported `ErrUnsupportedValue`. `RedactValue` keeps its signature.

Decision: `int` and every other integer type return `ErrUnsupportedValue`. Results reach `RedactValue` as decoded JSON, where numbers are `float64` or `json.Number`; an `int` means a caller built the value by hand, and the safe outcome is to refuse rather than guess which Go types can hold text.

Tests: `TestRedactValueRefusesUnsupportedTypes` in `redact_text_test.go` covers `[]string`, `map[string]string`, a struct, a `*string`, a `map[int]any`, `int(5)`, `[]byte`, and the `[]string`, `map[string]string` and struct cases nested inside `map[string]any` and `[]any`. Each must return `ErrUnsupportedValue` and a `nil` value. `TestRedactValuePassesThroughAllowedScalars` checks `nil`, `true`, `false`, `float64(1.5)` and `json.Number("42")` alone and nested, with a string in the same slice still masked.

- Red: `go test -count=1 -run TestRedactValue ./internal/browsermask/` failed all 10 refusal cases with "no error, value = ..." showing the secret returned unchanged; the scalar test passed (existing behavior).
- Green: the same run passed (13 passing tests and subtests).
- `gofmt -l internal/browsermask`: empty. `go vet ./internal/browsermask/...`: clean.
- `~/.local/bin/heavy go test -count=1 -race -cover ./internal/browsermask/...`: ok in 47.9 s, coverage 99.1%.

S3 status: review_ready

### S4 implementation

S4 status: review_ready

8 December 2026, `develop-implementer`, Opus 5.5. Not committed. Built to D-10 (host Chromium with its own sandbox, Linux only), D-11 (in-house CDP client over `--remote-debugging-pipe`) and D-12 (Fetch interception plus a loopback CONNECT proxy). The capability is not advertised (S6). Shared files touched: `internal/daemon/daemon.go` (one field, one constructor line, one dispatch case, the reopen hook and one shutdown line), `internal/config/config.go`, `internal/remoteconfig/local.go`, `internal/remoteconfig/merge.go` and `cmd/meltora-runner/configure_command.go` (one line each for the new `assistant_browser` local option).

Red: each test file was written before its code and first failed to build on the missing symbols (`internal/cdp`: `Dial`, `ErrMessageTooLarge`, `AllowedMethods`; `internal/assistantbrowser`: `NewPolicy`, `StartProxy`, `CreateProfile`, `NewManager`, `launchArgs`; `internal/config`: `AssistantBrowserConfig`; `internal/daemon`: `d.assistantBrowser`, `newAssistantBrowserSessions`, `assistantBrowserManagerConfig`, `emitAssistantBrowserEvent`). The real-Chromium test then failed on the first real run (`browser_launch_failed`, then a page-effects timeout); both causes are under decisions.

| REQ | Status | Tests | Evidence |
| --- | --- | --- | --- |
| REQ-40 | implemented | `internal/cdp/conn_test.go` (14 tests), `launch_test.go`, `manager_open_test.go` (`TestEngineVersionIsReducedToTheEventPattern`, `TestOpenConfiguresTheBrowserBeforeNavigating`), real-Chromium tests | NUL-delimited JSON over fds 3 and 4; `TestAllowedMethodsAreExactlyTheContractList` pins the method allowlist and a call outside it is refused before writing; an incoming message over 8 MiB closes the connection (`TestAMessageAtTheLimitIsAccepted` and the limit+1 case), which the session reports as `page_crashed`. Launch flags are asserted exactly, without `--no-sandbox` or `--remote-debugging-port`. `ValidateChromiumPath` refuses a relative, missing, non-executable, non-regular or runner-writable path. The real run reported engine version `153.0.8010.36`. |
| REQ-41 | implemented | `profile_test.go` (7), `manager_lifecycle_test.go` (`TestDialogsAreDismissed`, `TestPopupsAreClosedAndReported`, `TestTargetsThatExistBeforeThePageAreClosed`), daemon `TestAssistantBrowserManagerExistsOnlyWhenEnabledAndSweepsLeftovers`, real-Chromium `TestRealChromiumSessionIsolationPolicyAndClose` | Profile `<state_dir>/assistant-browser/<32 hex>` and its short TMPDIR are 0700, created fresh (an existing directory is refused), preferences written before launch, both removed after the process exits at close, failure, deadline and shutdown, and swept at daemon start. Real Chromium: `profile_fresh` true, the download link leaves no `dl.bin` or `.crdownload` under the profile, `window.open` produced one `warning` console entry `popup blocked` with path `/`, and the fetch after `alert()` reached the edge. |
| REQ-42 | implemented, with two deviations (see decisions) | `policy_test.go` (6, host table with uppercase, trailing dot, IP literals, IDN, ports, wildcards), `proxy_test.go` (5), `manager_network_test.go` (2), `TestFetchInterceptionEnforcesThePolicy`, real-Chromium test | Real Chromium: the blocked script, the iframe to another host, the WebSocket to another host and the service-worker fetch are reported `blocked_by_policy` for exactly `{blocked, frame, ws, sw}.example.com`; the counting TLS server saw zero connections; no reported path carries the token. |
| REQ-43 | implemented | `manager_open_test.go` (14), daemon `TestAssistantBrowserResentOpenHandsTheLatestTokenToTheRunningSession`, real-Chromium tests | `opened` (sequence 1, `engine_version`, `profile_fresh`) only after the main frame lands on the origin outside `auth_path`; 20 s and `access.expires_at` bounds use the injected clock. Failure codes: `browser_unsupported` (non-Linux and the daemon test with an unsupported launcher), `browser_launch_failed`, `preview_unreachable` (real Chromium: unreachable edge, and an auth path that answers 404), `navigation_failed`. A resent open with the same message id is a terminal receipt in the daemon; the daemon re-sends the stored ack and passes the latest token to `Reopen`, which re-navigates before `opened` and is ignored after it; the fake manager saw one `Open` and one `Reopen`. The token is added to the session masker and paths equal to `auth_path` drop the query. |
| REQ-44 | implemented | `manager_lifecycle_test.go` (close, kill after the grace, close before opened, deadline, process exit, target crash, shutdown), daemon `TestAssistantBrowserPausedOrDrainingRunnerRefusesOpenAndActionButClosesSessions`, `TestAssistantBrowserShutdownClosesSessionsBeforeTheJournalCloses`, real-Chromium close latency | `Browser.close`, then the process group is killed after 1 s; `closed` within 2 s. Real Chromium: close latency about 51 ms, `closed` with sequence 2, profile removed. Open and action are rejected `runner_paused` or `runner_draining`; close is always accepted. Daemon shutdown calls `Shutdown` before the journal closes, so the `closed` events are queued. |
| REQ-45 | implemented | `TestActionResultsShareTheSessionSequence`, `TestARepeatedLatestActionResendsTheStoredResult`, lifecycle tests | One counter per session across both event kinds, starting at 1; a re-sent stored result keeps its sequence. |

Daemon ack mapping: no manager (option off) keeps `unsupported_command`; `ErrSessionLimit` and `ErrSessionBusy` give `runner_busy`; `ErrStopped` gives `runner_draining`; `ErrActionsUnsupported` gives `unsupported_command`; `ErrSessionExists`, `ErrInvalidOperation`, `ErrUnknownSession` give `invalid_command`.

Changed paths:

- New `internal/cdp`: `conn.go`, `errors.go`, `frame_reader.go`, `methods.go`, `cdptest/peer.go`, `conn_test.go`.
- New `internal/assistantbrowser`: `clock.go`, `launch_spec.go`, `launcher_linux.go`, `launcher_other.go`, `manager.go`, `observations.go`, `policy.go`, `process.go`, `profile.go`, `proxy.go`, `report_text.go`, `session.go`, `session_action.go`, `session_events.go`, `session_start.go`, and the tests `fake_browser_test.go`, `fake_clock_test.go`, `launch_test.go`, `manager_action_test.go`, `manager_harness_test.go`, `manager_lifecycle_test.go`, `manager_network_test.go`, `manager_open_test.go`, `policy_test.go`, `profile_test.go`, `proxy_test.go`, `real_chromium_test.go`.
- New `internal/config/assistant_browser.go`, `internal/config/assistant_browser_test.go`, `internal/remoteconfig/assistant_browser_test.go`, `cmd/meltora-runner/configure_assistant_browser_test.go`, `internal/daemon/assistant_browser_session.go`, `internal/daemon/assistant_browser_session_test.go`.
- Edited `internal/config/config.go`, `internal/remoteconfig/local.go`, `internal/remoteconfig/merge.go`, `cmd/meltora-runner/configure_command.go`, `internal/daemon/daemon.go`.

Decisions and deviations:

- **REQ-42 deviation 1: proxy refusals are logged, not reported.** The contract says process-layer refusals "are recorded the same way". In the real run Chrome's own background traffic (account, update and component hosts) reached the proxy despite the disabling flags and filled the session's network errors with hosts the page never asked for. Refusals are now logged at debug with the session id only. Page-initiated traffic is still reported by the browser layer: Fetch for HTTP(S) and `Network.webSocketCreated` for WebSockets (Fetch does not see WebSockets). The reviewer should decide whether this is acceptable; the proxy still refuses every disallowed CONNECT (`TestProxyRefusalsAreNotPageNetworkErrors`, `TestProxyRefusesDisallowedTargetsWithoutDialing`).
- **REQ-42 deviation 2: no `http:` image case.** Current Chrome upgrades an `http:` image on an `https` page to `https` before any request, so the image becomes an allowed request to the edge and the case cannot be shown. The real test uses an iframe to another host instead; plain `http` is still refused by the policy unit tests.
- TMPDIR is `<os.TempDir()>/meltora-ab-<profile id>` (0700), outside the state dir, because Chrome's `SingletonSocket` path must stay under about 108 bytes. It is removed with the profile and swept at start by profile id; unrelated `meltora-ab-*` entries are left alone. The launch environment also sets a fixed `PATH=/usr/local/bin:/usr/bin:/bin`, because distribution `google-chrome` is a shell wrapper.
- New local option `assistant_browser` (`enabled`, `chromium_path`, `max_sessions` 1 to 4, 0 means the default 1) in `runner.local.yaml`, kept by `configure`, off by default. Unknown keys are refused. The manager exists only when enabled; if the start sweep finds an unsafe profile root (for example a symlink) the daemon logs a warning and leaves the browser off rather than failing to start.
- `--disable-popup-blocking`, so a popup becomes a target that is closed and reported; `waitForDebuggerOnStart: false`, because `Runtime.runIfWaitingForDebugger` is not on the allowlist.
- An open for an existing session id under another message id is `invalid_command`. Actions are `unsupported_command` until S5 supplies the executor. An open resent after a daemon restart only re-sends the stored ack (D-08; nothing is open).
- Trailing-dot hosts are refused. Observations keep the latest 200 entries. Unreachable navigation errors, including `ERR_HTTP_RESPONSE_CODE_FAILURE` (an edge 404), map to `preview_unreachable`.
- S4 emits no free page text, so Q-S3-1 is met trivially; the path of a blocked request keeps its query and S5 masks it. `engine_version` comes from the browser binary, not the page.
- Real-Chromium tests use hosts under `example.com` (covered by the httptest certificate), a Dial route map to local httptest servers, and `--ignore-certificate-errors-spki-list` for that certificate only. Nothing external is contacted.

Verification on 8 December 2026:

- `gofmt -l .`: empty. `go vet ./...`: clean. `GOOS=darwin go vet ./internal/assistantbrowser/ ./internal/daemon/`: clean.
- `~/.local/bin/heavy go test -count=1 -race ./api/runner/v1/... ./internal/daemon/... ./internal/cdp/... ./internal/assistantbrowser/... ./internal/config/... ./internal/remoteconfig/... ./cmd/meltora-runner/...`: all ok (daemon 302.9 s). The existing `TestAssistantBrowserCommandsAreValidatedButNotYetSupported` still passes: with the option off there is no manager and the commands stay `unsupported_command`.
- Daemon red: `go vet ./internal/daemon/` failed on the undefined `d.assistantBrowser`, `newAssistantBrowserSessions`, `assistantBrowserManagerConfig` and `emitAssistantBrowserEvent`; green: `go test -race -run 'AssistantBrowser|Shutdown' ./internal/daemon/` ok.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome go test -race -run Real ./internal/assistantbrowser/`: 3 of 3 passed; without the variable all 3 skip.
- `sh scripts/check.sh format names vet vuln sec`: exit 0. The first run found gosec G302 (two `os.Chmod` 0700 calls on the profile root and temp directory) and G204 (`exec.Command` with the configured path). Fixed without `#nosec`: the directory is opened, checked with `os.SameFile` against the earlier `Lstat`, and restricted with `File.Chmod`; the browser command is built as an `exec.Cmd` with the validated absolute path.

Open questions:

- **Q-S4-1 (for review).** REQ-42 deviation 1 above.
- **Q-S4-2.** A launch that fails very quickly emits `failed` from the session goroutine and may reach the app before the command ack. The app should accept a state event for a session whose open ack it has not seen yet; if it does not, S6 should hold state events until the ack is sent.

#### S4 repair 1

S4 status: review_ready

8 December 2026, `develop-implementer`, Opus 5.5, the one directed repair pass for S4-R1-01 (repair attempt 1). Not committed.

Cause: `start` and `configureBrowser` ran under one 10 s `browserCallTimeout` context derived from `s.ctx` and never watched `closeSignal`, so `Manager.Close` and `Manager.Shutdown` during start waited for the timeout and then reported `failed browser_launch_failed`.

Correction:

- `start` derives a start context from `s.ctx` and cancels it when `closeSignal` closes; a watcher goroutine ends when the start context ends (`defer cancel()`), so nothing is left running. `configureBrowser` takes that context. A close that arrives before launch skips the launch.
- When `start` fails and a close was requested, `run` reports `closed` with no failure code instead of `failed`. `finish` now takes an explicit `kill` flag: after any start failure the process group is killed at once (no `Browser.close` grace against a browser that never finished configuring); after landing the old rule stays (kill only on `page_crashed`, otherwise `Browser.close` then kill after the grace).
- `run` still calls `finish` exactly once, so a close racing the end of start yields one terminal event: if start already succeeded, `awaitLanding` sees the close signal and reports `closed`.
- REQ-42 and REQ-44 contract text amended per the S4 review (proxy refusals logged by id only; shutdown `closed` events journaled and delivered on the next connection). The S5 obligation (mask before truncating console and path text) stays open as the reviewer recorded it.

Changed paths: `internal/assistantbrowser/session_start.go`, `internal/assistantbrowser/session.go`, new `internal/assistantbrowser/manager_start_close_test.go`, this record.

Red, then green (`go test -count=1 -race -run 'DuringStart|RacingTheEndOfStart' ./internal/assistantbrowser/`):

- Red before the fix: `TestCloseDuringStartReportsClosedPromptly` failed with "no 1 state events within 2s, have []"; `TestShutdownDuringStartReturnsPromptlyAndReportsClosed` failed with "shutdown returned after 11.003995928s". The race test passed (it guards the outcome, see below).
- Green after the fix: all pass (close and shutdown about 0.1 s each, including the leak check; race test 1.57 s for 3 × 20 iterations).
- Tests: a `stalledProcess` whose `Call` blocks until its context ends, with production close timings (`CloseGrace` 1 s, `CloseLimit` 2 s). Close during start and Shutdown during start each assert one `closed` (sequence 1, no failure code) within 2 s, `Shutdown` returning within 2 s, the process killed, the profile and its temp directory removed, the session removed, no further events, and the goroutine count back at its pre-test baseline. `TestCloseRacingTheEndOfStartReportsOneClosed` closes during the last start call, right after it, and at the first navigation (20 iterations each) and asserts exactly one terminal event, that it is `closed` and last, the browser exited and the profile removed.
- The reviewer's overlay probe now reports `closed` after about 0.4 ms (close) and 0.3 ms (shutdown).

Checks (8 December 2026):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `go test -p 2 -count=1 -race ./internal/assistantbrowser/... ./internal/cdp/... ./internal/daemon/...`: ok, 2,490 tests passed in 4 packages. It was run without `heavy`, because another session's `pnpm test` held the host lock for the whole 25-minute wait.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome go test -count=1 -race -run Real ./internal/assistantbrowser/`: 3 of 3 pass.
- `sh scripts/check.sh format names vet vuln sec`: exit 0 (0 reachable vulnerabilities).

## Reviewer requirement review

### S1 review

Reviewed 8 December 2026 by a fresh `develop-reviewer` (Opus 5.5).

- **Scope.** The uncommitted S1 tree on `feat/runner-16r`, against:
  - the S1 contract;
  - the app record `docs/development/preview-blueprint-draft.md`: runner items 1 to 12, PBD-01 to PBD-05, and S3-D11;
  - the app's vectors and fixtures at `63e0d0baa`, which win over both records.
- I did not change any product code.

**App validators on runner output.**

- *Method.* A scratch overlay test (`go test -overlay`, not committed) sent 23 scenarios through `Daemon.OnCommand`. It saved the stored result envelope bytes from the journal.
- *Scenarios.*
  - The REQ-11 fixture list.
  - A credential-like env key, image tag, working directory and service name.
  - Unicode and U+2028 directory names.
  - 140 env keys, and a compose file with 12 services.
  - A final Dockerfile stage built from an earlier stage alias.
  - A real local Git origin containing:
    - symlinks to `/etc/passwd`;
    - a `package.json` at depth 4;
    - `node_modules/x/Dockerfile`;
    - an `.env.example` holding the live sentinel.
- *Check.* A scratch `tsx` script in the app worktree ran each envelope through the app's `parseEnvelope`, `previewBlueprintDraftResultEventSchema` and `checkPreviewBlueprintDraftBoundary`.
- *Result.*
  - **23 of 23 envelopes pass**, with 0 failures, and no envelope carries a sentinel.
  - The real-Git result read 5 files, skipped 2 symlinks, and never read the depth-4 or `node_modules` entry.
  - It mapped `DATABASE_URL` to `postgres_url`, reported `secret_value_not_copied`, and copied no value.

**REQ-13 copies.**

- `pnpm previews:blueprint-draft-vectors:check` reports "is current".
- The vectors SHA-256 equals `9b3807e4…6e69fb3`.
- `cmp` shows that all 12 fixtures are byte-identical to the app files.

**Checks.** `gofmt -l .` is empty. The vet, test and `check.sh` results are under "S1 review check run" below.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-01 | implemented | `internal/capability/preview_blueprint_draft.go` (`withPreviewBlueprintDraftFeature`: needs the option, the scan transport and repositories; output sorted). `internal/config/preview_blueprint_draft.go` (off by default). `remoteconfig` local and merge. `cmd/meltora-runner/configure_command.go` keeps the option. `daemon.publishCapability`. | The capability table and signature tests. `TestPreviewBlueprintDraftCapabilityIsPublishedOnlyWhenEnabled`. Config tests for off by default and for loading. `TestConfigureKeepsTheLocalPreviewBlueprintDraftOption`. The digest clause is decided in the Q-S1-1 ruling below. |
| REQ-02 | implemented | `api/runner/v1/preview_blueprint_draft.go`. `internal/validation/preview_blueprint_draft_authority.go`. `validatePreviewBlueprintDraftWireFields`, called in `decodeCommandPayload`. | The `commands` and `command_digests` vectors, and the fixture tests. `TestPreviewBlueprintDraftRefusedCommandIsInvalidWithoutAnEvent` covers a digest mismatch, differing limits, unknown authority, limits and payload fields, an uppercase id and a wrong envelope id. Each is `rejected` `invalid_command`, with no read and no event. |
| REQ-03 | implemented | `beginAgentConfigScanSlot`. `completePreviewBlueprintDraftCommand`. The receipt and content digest in `daemon.OnCommand`. | `OptionOffIsUnsupported`, the unsupported-platform test and `AdmissionSharesTheScanSlot` (paused, draining, job, proposal, scan, expired lease, lease more than 10 minutes ahead). The failure-code table maps an unknown repository to `repository_unavailable`. Also: the replay and conflict test, `RestartAfterTheResultSendsNoSecondEvent`, and a check that the journal holds no `provider_credential`. |
| REQ-04 | implemented | `previewBlueprintDraftResultEvent` (echoes the authority, clamps to the lease, falls back after validation). `internal/validation/preview_blueprint_draft_*.go`. | The `results` vectors. 2 valid and 6 invalid event fixtures. The round-trip test. `SendsOneValidatedResultAndReplayIsANoOp`. The stop, pause and shutdown subtests each see exactly 1 event, and the late-success clamp holds. All 23 runner envelopes pass the app schema. |
| REQ-05 | implemented | `previewBlueprintDraftReadFailure`. `endAgentConfigScanSlot`. | `FailureCodes`. `StopPauseCancelAndDeadline`: stop and pause give `stopped`, shutdown gives `interrupted`, and the lease gives `deadline_exceeded`. Logs carry only the id, and the no-secret test finds no sentinel in debug logs. Every emitted code is in the app's closed list, and the app schema accepts the failed envelopes. |
| REQ-06 | implemented | `internal/repo/preview_draft_sources.go`: a bare `--depth=1` clone with `--template=` and a pinned fetch, then only `ls-tree` and `cat-file`, with the fixed options of `runScanGit`. The temp directory is removed by `defer`. | `TestReadPreviewDraftSourcesRunsNothingFromAHostileOrigin` covers hooks, an included `hooksPath`, a filter driver with `required`, an LFS pointer, a submodule gitlink, fsmonitor and a build script. No marker exists afterwards, the temp directory is gone, and no `checkout`, `submodule` or `lfs` command ran. Separate tests cover a global template and filter set through `GIT_CONFIG_COUNT`, a deadline that expires mid-read, and cleanup after failures. |
| REQ-07 | implemented | `internal/previewdraft/tree.go` (`SelectTree`) | Tree unit tests for the allowlist, depth, skipped directories and malformed records. The hostile-origin integration test covers a link to `/etc/passwd`, a parent link and a link loop (4 symlinks skipped), a 262,145-byte blob and a gitlink (2 files skipped), depth 4, and `bun.lockb` as presence only. My real-Git scenario agrees. |
| REQ-08 | implemented | The `SelectTree` limits, `json.go`, `yaml.go` and the 30 s `ReadDeadline` | Tests for an alias bomb, custom tags, document bounds, 33-level JSON, 201 files, 4 MiB + 1 byte and the read deadline. `DraftLimitsPropagate` gives `limit_exceeded`. |
| REQ-09 | implemented | `envfile.go` keeps keys only. `env.go` holds the mapping. Compose `environment` is never read. | The mapping and generator-prerequisite tests. `LeavesNoSecretInEventsJournalOrLogs` checks the event, the stored event, all state-directory bytes and debug `slog` output. The property test checks for the sentinel. |
| REQ-10 | implemented | The detector port and `sweep.go`, plus the sweep in the final validator | 54 `credential_detector` vectors. The JavaScript `\s` test (D-14). `TestDraftSweepRepairs`. Runner output confirms each sweep outcome: a credential-like env key is dropped with its findings; a credential-like tag falls back to `needs_human`; a credential-like working directory gives `needs_human`; a credential-like service name gives `limit_exceeded`. |
| REQ-11 | implemented | `draft.go`, `package.go`, `dockerfile.go`, `services.go`, `compose.go` | The `previewdraft` draft tests cover each REQ-11 fixture scenario. My 23 scenarios gave the expected drafts. For example: the pnpm root app gives 8 services with `unpinned_image` and `needs_human` fallbacks; `apps/my app` omits `working_directory` and reports `needs_human`; a tie gives `{schema_version:1}` with `needs_human`; an empty repository gives `nothing_detected`. |
| REQ-12 | implemented | `internal/validation/preview_blueprint_draft_content.go`, `_finding.go`, `_tree.go` | The `drafts` (39), `findings` (40) and `command_grammar` (29) vectors. The property test shows that every detector output validates. A draft that fails validation becomes `limit_exceeded` and is not sent. |
| REQ-13 | implemented | `api/runner/v1/testdata/…` | The pin test, plus `sha256sum` and `cmp` against the app files at `63e0d0baa`. The app's vector check reports "is current". |

#### Rulings

**Q-S1-1: accepted.**

- App item 1 asks for only two things: a runner config option that is off by default, and the token "published in the signed capability manifest". This record added the "changes the runner configuration digest" clause itself.
- `runner_configuration_digest` is the digest the app computes over dashboard-delivered configuration.
- `preview_blueprint_draft` is host-local and merged from the local file, like `preview_hosting`. Adding it to that digest would be a protocol change.
- Turning the option on or off changes the signed manifest bytes, and so its signature and digest. `TestPreviewBlueprintDraftTokenIsCoveredByTheManifestSignature` covers this.
- REQ-01 holds under that reading. The planner should reword the clause at the next edit of this record.

**Q-S1-2: `limit_exceeded` is correct.**

- The sweep in app item 7 says "any other match fails the command with `limit_exceeded`, never a partial result".
- S3-D11 makes only the working directory an extra repairable field.
- Dropping the finding silently would hide a detected field from the person.

**Deviation 2 (no configure flag): accepted for REQ-01.**

- The app asks for "a runner config option, default off".
- The YAML key `preview_blueprint_draft.enabled` meets that:
  - It is documented in `docs/configuration.md`.
  - It survives `meltora-runner configure`, as the test above shows.
  - Remote merge does not overwrite it.
- A `--preview-blueprint-draft` flag would be a follow-up, not a requirement.

#### Non-blocking notes

These are follow-ups. None of them breaks the contract.

1. With no lockfile, `install` is `npm ci`, which fails without `package-lock.json`. This follows app item 8 literally. A different fallback needs an app rule change first.
2. `DATABASE_URL` maps to `postgres_url` whenever there is a service with the `database` role, including MySQL and MariaDB. This follows app item 7.
3. A final Dockerfile stage built `FROM` an earlier stage alias gives no `/app/image` finding. Item 11 does not require one, but a `needs_human` finding would be more helpful.
4. A tree listing over 16 MiB (`MaxTreeBytes`) gives `limit_exceeded`. That is reasonable, but the contract does not name this limit, so this record should.
5. If the final event validation or the send fails, `completePreviewBlueprintDraftCommand` returns without finishing the receipt.
   - On the next delivery or restart, the command takes the uncertain path and sends `interrupted`.
   - This is safe, and recorded here for awareness only.
6. `repository_credential_unavailable` and `repository_access_denied` are only produced for GitHub origins, the same as the scan path.
7. A credential-like segment in the working directory usually also appears in other findings' `source_path`, so the S3-D11 repair rarely saves the draft.
   - The outcome is then `limit_exceeded`, as in the scenario `credential-workdir-with-scripts`.
   - The repair helps only when the other findings point at root files, for example a root lockfile.
8. Compose YAML that `yaml.v3` cannot parse is ignored, like malformed JSON. One example is a raw U+2028 inside a double-quoted key. This can produce `nothing_detected`.
9. The "same id, different content" test checks two things: that the journal returns `journal.ErrCommandContentConflict`, and that the repository is not read again. It does not check the `command_conflict` ack reason through `OnCommand`. That reason comes from the shared receipt path, which earlier slices cover.

S1 review check run (8 December 2026, reviewer):

- `gofmt -l .` printed nothing. `go vet ./...` was clean.
- `heavy go test -count=1` over `api/runner/v1`, `previewdraft`, `validation`, `repo`, `capability`, `config`, `remoteconfig`, `cmd/meltora-runner` and `daemon`: all 9 packages ok (`daemon` took 236.6 s).
- `sh scripts/check.sh format names vet vuln sec` passed. govulncheck found 0 reachable vulnerabilities, and gosec reported no findings.

**S1 verdict: `done`.** All 13 requirements are implemented and verified.

### S2 review

Reviewed 8 December 2026 by a fresh `develop-reviewer` (Opus 5.5). It checked the work against the S2 contract, D-05, D-06, D-07 and D-14, the app's "16-R handoff", and the app schemas under `src/server/runner-protocol/v1/`. The app worktree was `gitlab-integration` at head `63e0d0baa`, read only. Scope: the uncommitted S2 files in `api/runner/v1/`, `internal/daemon/assistant_browser_command*.go` and the `command_receipt.go` diff. The review did not rely on the implementer's summary.

Independent evidence (scratch harnesses outside the repository; nothing in the repository changed):

- **Harness.** A Go harness calls `ParseAssistantBrowserCommandPayload`, the event parsers and validators, and `ValidateAssistantBrowserCapability`. tsx drives it and compares each verdict with the app's own `parseEnvelope` and `capabilityManifestSchema`.
- **Random fuzz.** Random mutations of the 43 app fixtures, seeds 1 to 4, about 63,000 cases. No verdict differed between Go and the app for commands, session state events or action result events. When the app accepts a case, it also accepts the Go re-encoding, which is deep-equal to the input. The only re-encoding differences are lone UTF-16 surrogates, which Go's JSON decoder turns into U+FFFD. That is harmless.
- **Boundary enumeration.** Every leaf of each valid command and event fixture was replaced by about 400 boundary values. They covered lengths at and around each limit in `a`, `é`, U+1F600, space and `/`, plus dates, hosts, ids and numbers. That made 125,715 cases: 8,535 accepted by both sides and 20 mismatches, all of them F1 below.
- **Capability signing order.** The base was the app's `go-capability-signature.fixture.json` manifest. Four variants were compared:
  - with `elevated_capability_transport_version`, the three browser fields and `protocol_features`;
  - with the browser fields and without `protocol_features`;
  - without the browser fields;
  - the app's browser manifest fixture (see the first non-blocking note).

  For the first three, Go `json.Marshal` of `v1.CapabilityManifest` with an empty signature is byte-equal to the app's `goV1CapabilitySigningPayload`. The three fields come right after `elevated_capability_transport_version` (or the field before them) and before `protocol_features`, as D-05 requires.
- **Fixture copies.** `cmp` of all 43 app assistant browser fixtures against `api/runner/v1/testdata/assistant_browser_v1/{valid,invalid}/`: all byte-identical, none missing.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-20 | implemented | `api/runner/v1/capability.go` (three `omitempty` fields after `ElevatedCapabilityTransportVersion`); `assistant_browser_capability.go` `ValidateAssistantBrowserCapability`; `assistant_browser_capability_test.go` | Go and the app both accept the valid manifest fixture and refuse the partial one. The key-order test passes, and the signing bytes equal the app's for the three complete manifests. Nothing sets the fields and no non-test code calls the validator, so nothing is advertised before REQ-64. |
| REQ-21 | partial | `assistant_browser_session_open.go`, `assistant_browser_action.go`, `assistant_browser_sign_in.go`, `assistant_browser_wire.go`, `assistant_browser_command.go` | The 12 valid fixtures are accepted and the 14 invalid ones refused, each for its named rule. The fuzz found no mismatch. Fails F1: three text limits count UTF-16 units where the app counts code points. |
| REQ-22 | implemented | `assistant_browser_session_state_event.go`, `assistant_browser_action_result_event.go`, `assistant_browser_event_test.go` | The 8 valid fixtures pass and the 7 invalid ones fail. Neither the fuzz nor the enumeration of every event leaf found a mismatch with the app. The screenshot also goes through the UTF-16 count, but base64 is ASCII, so the count is the same. |
| REQ-23 | implemented | `api/runner/v1/testdata/assistant_browser_v1/`; `assistant_browser_fixtures_test.go` | All 43 files are byte-identical to the app (`cmp`), and the fixture test pins each one with a SHA-256 (43 hashes). |
| REQ-24 | implemented (S2 scope) | `api/runner/v1/assistant_browser_receipt.go`; `internal/daemon/assistant_browser_command.go`; `internal/daemon/command_receipt.go`; `internal/daemon/assistant_browser_command_test.go` | See the REQ-24 notes after the table. |

REQ-24 notes:

- **Durable record.** It holds only the routing fields and the content digest. The routing fields are the command, session id, action id and kind, and each is kept only if it matches its pattern.
- **Resend.** The digest leaves out `access`, `action.credential` and `action.text`. A resend with a new token, credential or text is therefore the same command; any other difference is `command_conflict`.
- **Key case and hybrid payloads.** The payload probe decodes through structs, so case-variant keys such as `Access` and `CREDENTIAL` are caught and redacted too. Hybrid payloads are refused with `invalid_command`.
- **Logs and errors.** Decode errors are not logged, and error text names only keys, never values.
- **Sentinel test.** After `journal.Close` it scans every state-dir file (database and WAL), the debug logs and the support bundle.
- **Forward obligation to S4.** "The latest payload is used and no second browser starts" needs a real browser. S4 REQ-43 owns it explicitly, so Q-S2-1 is accepted.

Findings:

- **F1 (REQ-21, blocking): three text limits count the wrong unit.**
  - *Evidence.* `abBoundedUnits` in `api/runner/v1/assistant_browser_wire.go` measures text with `len(previewBlueprintUTF16(text))`, which counts UTF-16 units. Three command limits use it:
    - `type` text (`assistant_browser_action.go:114`, 0 to 2000);
    - each `select` value (`:175`, 1 to 200);
    - `wait_for` text (`:197`, 1 to 200).

    The app's zod 4.6.7 `z.string().min/max` counts Unicode code points (`node_modules/zod/v4/core/checks.js`, `util.codePointLength`). The enumeration found cases the app accepts and Go refuses as `too_long`: a `type` text of 1023, 1024, 1025, 1999 or 2000 copies of U+1F600, and a `select` value or `wait_for` text of 127 to 200 copies.
  - *Impact.* A command that types emoji or other characters above U+FFFF can be valid for the app and still be refused by the runner with `invalid_command`.
  - *Required correction.* Count Unicode code points for these three limits and keep the same minimums. `assistant_browser_sign_in.go` already counts code points for the credential.
  - *Verification.* Table tests in `assistant_browser_command_test.go`:
    - a `type` text of 2000 copies of U+1F600 is accepted and 2001 is refused;
    - a `select` value and a `wait_for` text of 200 copies are accepted and 201 are refused.

    Then rerun the boundary enumeration, which must report zero mismatches.

Deviation judgments ("S2 implementation", items 1 to 8): all accepted.

- `daemon.go` needs no change, because a validated browser command already falls through to `unsupported_command` (1).
- Creating `assistant_browser_command.go` in the daemon and changing `jobs.go` both serve S2's purpose (2, 3).
- Items 4 to 8 change no observable app contract: the refusal order, treating capability zero values as absent, refusing and redacting hybrid and case-variant payloads, the `String`/`GoString`/`LogValue` redaction, and the rule names changed for gosec.
- Note for later slices: `LogValue` redaction does not cover a parent struct logged through a JSON handler. S4 to S6 should keep logging only ids.

Non-blocking notes:

- **App manifest fixture.** The app's `capability-manifest--assistant-browser.json` fixture lacks fields that Go always emits (`agent_pack_delivery_authority_version`, `trusted_agent_pack_key_ids`), so the Go signing bytes for it differ from the app's. This predates S2 and is outside its scope; the runner builds the manifest itself and always sends those fields.
- **Case-variant secret keys.** A case-variant secret key such as `Access` is part of the digest input. The journal stores only the SHA-256, never the value.

S2 review check run (8 December 2026, reviewer):

- `gofmt -l .` printed nothing. `go vet ./...` was clean.
- `heavy go test -count=1 -race ./api/runner/v1/... ./internal/daemon/...`: both packages ok (`api/runner/v1` 7.0 s, `daemon` 283.3 s).
- `sh scripts/check.sh format names vet vuln sec` passed (exit 0). govulncheck found 0 reachable vulnerabilities, and gosec reported no findings.

S2 status: changes_requested

### S2 re-review

Re-reviewed 8 December 2026 by a fresh `develop-reviewer` (Opus 5.5) after repair 1. It checked the full S2 contract (REQ-20 to REQ-24), D-05, D-06 and D-14 against the app worktree `gitlab-integration` at `63e0d0baa` (read only): the schemas under `src/server/runner-protocol/v1/assistant-browser/`, `commands/`, `events/` and `shared/protocol-limits.ts`, and the 43 frozen fixtures. Scope: the uncommitted S2 change on `feat/runner-16r` at `ccf2c15`. The review did not rely on the implementer's summary.

**F1 check: every caller of the shared length helper against the app schema.** `abBoundedCodePoints` (`api/runner/v1/assistant_browser_wire.go`) counts with `utf8.RuneCountInString`. zod `.min`/`.max` count code points, so this is the right unit wherever the app uses them.

| Runner field and call | App rule | Unit agreement |
| --- | --- | --- |
| `type` text, `assistant_browser_action.go:114`, 0 to 2000 | `z.string().max(2000)` | code points on both sides (F1 fixed) |
| `select` values, `:175`, 1 to 200 each | `z.string().min(1).max(200)` | code points on both sides (F1 fixed) |
| `wait_for` text, `:197`, 1 to 200 | `.min(1).max(200)` | code points on both sides (F1 fixed) |
| access token, `assistant_browser_session_open.go:163`, through `abPattern`, at most 4096 | `.max(4096).regex(ASCII)` | code points; the pattern is ASCII only |
| subresource host, `:202`, at most 255 | `egressApprovedHostSchema` `.max(255).regex(ASCII)` | code points; ASCII only |
| origin (`abOrigin`), at most 261 | `.max(8 + 253).regex(ASCII)` | code points; ASCII only |
| network error host, `assistant_browser_action_result_event.go:345`, 1 to 253 | `.min(1).max(253).regex(/^[\x21-\x7e]+$/)` | code points; ASCII only |
| `engine_version`, `assistant_browser_session_state_event.go:52`, 1 to 64 | `.min(1).max(64).regex(ASCII)` | code points; ASCII only |
| screenshot base64, `assistant_browser_action_result_event.go:232`, 4 to 1,398,104 | `.min(4).max(...)` and a strict base64 pattern; the decoded-size refine uses `value.length` after the pattern | code points; ASCII only |
| sign-in username 3 to 254 and password 8 to 256, `assistant_browser_sign_in.go:50` (not through the helper) | refine with `Array.from(value).length` | code points on both sides |
| title, snapshot, console text and path, network path (`abBoundedText`) | `boundedText` refine with `TextEncoder` byte length | UTF-8 bytes on both sides |
| page and command paths (`abPathRule`) | path refine with `utf8ByteLength` at most 2048 | UTF-8 bytes on both sides |

For the ASCII-only fields a non-ASCII value fails both sides; only the Go rule name can differ (`too_long` or `pattern`), and no app contract reads the runner's rule names outside the fixtures.

Independent evidence (scratch harnesses under the session scratchpad `r16r-s2-rereview/`; nothing in the repository changed):

- **Boundary enumeration, rerun.** The first reviewer's `enumerate.ts`, with the Go harness rebuilt against the worktree, reproduces `{"cases":125715,"accepted":8555,"mismatches":0}`.
- **Astral and combining cases added.** Nine more units were repeated at all 39 boundary lengths on every leaf of every valid command and event fixture: `e` + U+0301, U+1D538, U+10FFFF, U+1F44D U+1F3FD, a ZWJ sequence, `a` + U+1F600, a lone U+0301, U+D55C and U+20000. Byte boundaries were added too: 341, 342, 512, 513, 682 and 683 copies of U+1F600, `é`, U+D55C and `e` + U+0301; 16,384 and 16,385 copies of U+1F600 (snapshot 65,536 bytes); 21,845 and 21,846 copies of U+D55C; paths of 511 to 1,024 astral or combining characters; and leading or trailing marks next to spaces and U+00A0 (trim rules). Result: `{"cases":229245,"accepted":13086,"mismatches":0}`.
- **Screenshot data.** The enumeration skips the `data_base64` leaf, so 15 cases were checked separately: astral, combining and `é` inside base64, and the length and decoded-size edges at 1,398,104 and 1,398,108 characters. 0 mismatches.
- **Random fuzz, seeds 1 to 6** (20,043 cases each). Command, session-state and action-result verdicts: 0 mismatches. All 32 to 39 differences per seed are on the `capability` kind and come from the harness, which decodes the manifest with lenient `json.Unmarshal`: the app refuses unknown manifest keys, and the runner never parses a manifest from the wire. Re-encoding differences (1 to 9 per seed): 20 hold a lone UTF-16 surrogate, which Go turns into U+FFFD, as the first review recorded. The other 6 re-encode to exactly the serialized input; the difference exists only in memory (most likely the fuzz's `-0`, which JSON writes as `0`; not traced further). The app accepts every Go re-encoding.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-20 | implemented | `api/runner/v1/capability.go:77-79`; `assistant_browser_capability.go`; `assistant_browser_capability_test.go` | `signing.ts` rerun: Go signing bytes equal the app's `goV1CapabilitySigningPayload` for the three complete manifests (with `elevated_capability_transport_version` and `protocol_features`, without `protocol_features`, without the browser fields). The app browser manifest fixture still differs only by the two always-emitted agent-pack fields, as the first review noted. A grep of non-test code finds no writer of the three fields and no caller of the validator, so nothing is advertised. |
| REQ-21 | implemented | `assistant_browser_wire.go` (`abBoundedCodePoints`), `assistant_browser_action.go`, `assistant_browser_session_open.go`, `assistant_browser_sign_in.go`, `assistant_browser_command.go`; `assistant_browser_command_test.go:201-206` | F1 fixed: code points for `type`, `select` and `wait_for`, and every other caller checked in the table above. The 12 valid and 14 invalid command fixtures give their verdicts. Enumeration and fuzz: 0 command mismatches, including astral and combining marks at 199 to 201 and 1,999 to 2,001 characters. |
| REQ-22 | implemented | `assistant_browser_session_state_event.go`, `assistant_browser_action_result_event.go`, `assistant_browser_event_test.go` | The 8 valid event fixtures pass and the 7 invalid ones fail. Byte limits (title, snapshot, console, network, paths) match the app at astral and 3-byte boundaries. Screenshot cases: 0 mismatches. |
| REQ-23 | implemented | `api/runner/v1/testdata/assistant_browser_v1/`; `assistant_browser_fixtures_test.go` | The pinned SHA-256 test passes. The repair touched no fixture. |
| REQ-24 | implemented (S2 scope) | `assistant_browser_receipt.go`; `internal/daemon/assistant_browser_command.go`; `command_receipt.go` | No change since the first review. The digest leaves out only `access`, `action.credential` and `action.text`; the durable record holds only the routing fields and the digest. `TestAssistantBrowserResendWithTheSameIDIsTheSameCommand` covers a new token and a new credential as the same command, and a different session id as `command_conflict`. `TestAssistantBrowserSecretsNeverReachTheJournalLogsOrSupportBundle` scans the state files (database and WAL), the debug logs and the support bundle. Both pass under `-race`. Forward obligation kept: S4 REQ-43 still states "restarts the auth navigation with the latest token in the same browser ... No second browser starts". |

Findings: none blocking.

Non-blocking notes:

- **Rule names for non-ASCII input to ASCII-only fields.** The Go rule can be `too_long` where the app's first issue would be the pattern. Both refuse, and no app contract reads the runner's rule names.
- **Capability fuzz noise.** The harness's lenient capability decode explains every capability difference. A future harness should compare capability verdicts only for the fields the runner emits.

S2 re-review check run (8 December 2026, reviewer):

- `gofmt -l .` printed nothing. `go vet ./...` was clean.
- `~/.local/bin/heavy go test -count=1 -race ./api/runner/v1/... ./internal/daemon/...`: both packages ok (`api/runner/v1` 6.9 s, `internal/daemon` 291.6 s).
- `sh scripts/check.sh format names vet vuln sec`: exit 0. govulncheck found 0 reachable vulnerabilities, and gosec reported no findings.

S2 status: done

### S3 review

Reviewed 8 December 2026 by a fresh `develop-reviewer` (Opus 5.5) against the S3 contract, D-09, D-14, the app modules under `src/server/assistants/runner-browser/policies/` (app worktree `gitlab-integration`, head `63e0d0baa`) and the app record's "16-R handoff" masking and cost bullets. Scope: the uncommitted `internal/browsermask/` at runner head `fc1ff59`. S2's in-progress `api/runner/v1` files were ignored.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-30 | implemented | `source_mapped.go`, `decode_escapes.go`, `literal_matcher.go`, `value_variants.go`, `value_redactor.go`, `redact_text.go` | Line-by-line port of `source-mapped-bytes.ts`, `decode-browser-escapes.ts`, `literal-byte-matcher.ts`, `browser-value-variants.ts`, `browser-value-redactor.ts`, `redact-browser-text.ts`. The tests transcribe the six app test files (including the `forms` and `floods` tables). Reviewer differential: a tsx generator ran the app's `redactBrowserText` and `redactBrowserValue` on random texts built from 25 encoders (raw, `encodeURIComponent`, `encodeURI`, lower and mixed hex case, form-urlencoded with `+` and `%2B`, WHATWG path and query, double and triple percent, JSON escape, Go-style `\u003c` JSON, all-`\uXXXX` with surrogate pairs, JSON+percent in both orders, double JSON, `\`→`/`, space→`+`, trims, prefixes, per-character mixes of raw and escaped) mixed with adversarial noise (stray `\`, `\u`, `\u00`, `%`, `%25`, `%2525`, `%5C`, `\u005c`, lone surrogates, U+2028, U+FFFD, the token and cookie patterns) and overlapping values. A Go overlay test compared `RedactText`, `NewMasker(...).Result().Section` and `RedactValue`. With the values as the runner can receive them (well-formed after JSON transport): 240,000 texts and 1,200 nested values over six seeds, **0 mismatches**. |
| REQ-31 | implemented | `value_variants.go`; `redact_text_test.go` rows `B16-R4-01`, `B16-R5-01`, `B16-R7-01`, `N16b-10/14/15` | Exact strings: `billing\tomitted`/`tom`, `Status:\ninactive`/`nina`, `u0074est`→`la[redacted]`, `u0032024`, `C:\u0074est%21` masked, `C:\ucafe%2Bword` and `x%25ab12%2520pass` left unmasked (gap kept), `C:\ucafe word` → `C:\u[redacted]`; values starting with `/`, `"`, `\` derive nothing (`withStrayEscapeDecoded` only acts on a leading `u` or control letter; trimming and stripping match the app's `[\u0000- ]` and trailing `\`); under 3 code points skipped, raw kept. Confirmed by the differential above. |
| REQ-32 | implemented | `value_redactor.go` (`maxDecodePasses = 3`, early stop on unchanged length, difference array), `literal_matcher.go` (Aho-Corasick with failure links, longest match per position), `regexp_gate_test.go`, `cost_test.go` | Only regexp: the fixed literal `secretPattern` in a package variable (AST gate, and `grep regexp` on non-test files). Reviewer timing (no race, median of 5): 3 value sets (random 256-char, `a`×255 shared prefix, `%25`×85) × 8 floods (`%2525`, deep `%25`, `\u00`, `\\`, `%5C%255C`, value-prefix, `aaaa`, mixed): 256 KiB → 512 KiB ratio 1.51 to 2.18, worst 44 ms at 512 KiB; the redactor alone at 2 MiB at most 130 ms. Build: 20 × 256 mixed (4-byte included) 8 ms; 64 distinct × 4096 bytes 0.3 s. `-race` package run ok (47.8 s). |
| REQ-33 | partial | `masker.go`, `redact_text.go` | Verified: text over 524,288 UTF-16 units → `ErrTextLimit` before any work (262,144 astral characters accepted, one more refused); `Result.Section` returns `"", false` without consuming budget, later small sections (title, path) still masked; nil masker, nil result, invalid UTF-8 value, value over 4,096 bytes, 65th distinct value → unavailable, every section dropped; `fmt` and `slog` print only the type name. **Not met:** `RedactValue` returns typed Go containers unmasked (finding S3-R1-01). |

Findings:

- **S3-R1-01 (REQ-33, blocking).** `redactValueWith` in `redact_text.go` walks only `string`, `[]any` and `map[string]any`; every other type falls through `return value, nil`. Reviewer overlay test: `RedactValue(map[string]any{"a": []string{"hunter22"}, "b": map[string]string{"x": "hunter22"}, "c": struct{ S string }{"hunter22"}}, []string{"hunter22"})` returned all three containers with `hunter22` intact and `err == nil`. The app's `redactBrowserValue` walks every array and object, so the Go port is not equivalent, and an S5/S6 caller passing a typed slice, map, struct or pointer would report a filled value unmasked, which REQ-33 forbids. Required correction: make `RedactValue` fail closed — return an error for any value that is not `string`, `[]any`, `map[string]any`, `nil`, `bool`, `float64` or `json.Number` (or remove the exported `RedactValue` if S5/S6 will use only `Result.Section`). Verification: a table test with `[]string`, `map[string]string`, a struct, a pointer to a string and an `int`-keyed map, each giving an error (or, if walked, masked output), never the value unchanged; the existing `TestRedactValue` cases still pass.

Non-blocking notes:

- **Byte offsets instead of UTF-16 indices.** Spans are internal only; every merge boundary is a rune boundary in both ports. The differential shows no output difference.
- **U+FFFD for invalid UTF-8 and lone surrogates.** Output differs from the app only when a value holds a lone surrogate, which Go cannot represent: the gateway's JSON carries it as `\udXXX` and `encoding/json` turns it into U+FFFD before the runner sees it. In the reviewer's raw-value runs (lone surrogates kept on the app side) 9 of 240,000 cases differed, all with a value starting `u` plus a high-surrogate hex (`ud83d`) followed by a lone low surrogate: the app's `\u`-decoded derived value forms a valid pair, the Go one gives two U+FFFD. Some of those cases mask less, some more. The runner fills the U+FFFD form, so the page never holds the lone-surrogate value and the runner masks what it filled; the server redacts again with the original. Not a runner defect. Information for the app: `assistantBrowserSignInCredentialSchema` accepts non-well-formed strings; refusing them (`isWellFormed`) would remove the difference.
- **`RedactValue` map order.** Keys walked sorted, not in insertion order; the budget error aborts the whole call, so the outcome is unchanged.
- `MaxValues` 64 and `MaxValueBytes` 4096 are far above the app's 10 accounts × 2 values and 256 or 254 characters (at most 1,024 bytes).
- **Forward obligations (S5, S6).** Q-S3-1: every reported section (title, path, snapshot, console text and path, network host and path) must go through one `Result` per action result and `Result.Section`; `false` becomes an empty section with `truncated: true`, masking happens before truncation (D-09), and nothing falls back to the raw text. Q-S3-2: if REQ-61 keeps credentials as `[]byte` to zero them, add a `[]byte` variant of `With`; until then the `string` copies inside `Masker` (digests and patterns hold folded forms of the value) live for the session and must never be logged. S6 also builds the masker after a sign-in and keeps it for the rest of the session, as the 16-R handoff requires.

S3 review check run (8 December 2026, reviewer):

- `gofmt -l internal/browsermask`: empty. `go vet ./internal/browsermask/...`: clean.
- `~/.local/bin/heavy go test -count=1 -race -cover ./internal/browsermask/...`: ok, 99.1% coverage.
- `sh scripts/check.sh names vuln sec`: `names` and `vuln` pass (0 reachable vulnerabilities); `sec` fails only on two G101 findings in S2's in-progress `api/runner/v1/assistant_browser_field_error.go:31-32`, none in `internal/browsermask`.
- Reviewer scratch files (not committed): generator `gen.ts`, overlay tests `zz_diff_test.go` and `zz_cost_test.go` under the session scratchpad `r16r-s3-review/`.

S3 status: changes_requested

### S3 re-review

Re-reviewed 8 December 2026 by a fresh `develop-reviewer` (Opus 5.5), after repair 1, against the full S3 contract, D-09, D-14 and the app modules under `src/server/assistants/runner-browser/policies/` (app head `63e0d0baa`). Scope: uncommitted `internal/browsermask/` at runner head `fc1ff59`; S2's `api/runner/v1` files ignored.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-30 | implemented | `source_mapped.go`, `decode_escapes.go`, `literal_matcher.go`, `value_variants.go`, `value_redactor.go`, `redact_text.go` | Unchanged by the repair apart from `redactValueWith`. New differential with the first reviewer's `gen.ts` (25 encoders, adversarial noise, overlapping values) on four fresh seeds (123, 9001, 65537, 271828), well-formed values: 160,000 texts through `RedactText` and `NewMasker(...).Result().Section`, and 800 nested values through `RedactValue` against the app's `redactBrowserText` and `redactBrowserValue`: **0 mismatches**. A fifth seed (424242) with raw lone-surrogate values: 1 of 40,000 differs, the known lone-surrogate case already recorded as non-blocking (value `ud83d` + lone low surrogate). |
| REQ-31 | implemented | `value_variants.go`; `redact_text_test.go` B16-R4-01, B16-R5-01, B16-R7-01 rows | Code unchanged since the first review; the exact-string tests pass in the race run and the differential above covers derived values (`u` + hex, leading control letters, trims, trailing `\`). |
| REQ-32 | implemented | `value_redactor.go`, `literal_matcher.go`, `regexp_gate_test.go`, `cost_test.go` | Only regexp in non-test code: the fixed `secretPattern` literal (`redact_text.go:22`). Reviewer timing rerun (no race, median of 5), 3 value sets × 8 floods: 256 KiB → 512 KiB ratio 1.73 to 2.24, worst 47 ms at 512 KiB; redactor alone at 2 MiB at most 133 ms. Build: 20 × 256 mixed 5 ms; 64 × 4096 bytes 0.26 s. |
| REQ-33 | implemented | `redact_text.go` `redactValueWith` (type switch: `string`, `[]any`, `map[string]any`, `nil`/`bool`/`float64`/`json.Number`, else `nil, ErrUnsupportedValue`), `masker.go` | S3-R1-01 fixed. Reviewer overlay probe `zz_probe_test.go`: 29 unsupported types, each at top level, inside `map[string]any` beside a masked string, inside `[]any`, and four levels deep — `*map[string]any`, `[]map[string]any`, `(*map[string]any)(nil)`, `(*string)(nil)`, typed nil `[]string`, named `type M map[string]any`, named `[]any`, named `string`/`bool`/`float64`, `float32`, `int`, `int64`, `uint8`, `[]byte`, `[]rune`, `*string`, `[1]string`, `[1]any`, `chan`, `func`, struct, `*struct`, `json.RawMessage`, `error`, `map[any]any`, `map[string]string`, `*any`, `complex128` — all return `nil` and `ErrUnsupportedValue`, never the value. Allowed scalars pass alone and nested; `json.Decoder.UseNumber` output is masked; the result does not alias the input; the text budget is shared across values (`ErrTextLimit`, `nil`). Earlier REQ-33 evidence re-confirmed: 262,144 astral characters accepted, one more refused; 65th value, 4,097-byte value, invalid UTF-8, nil `With`, nil `Result` all unavailable; `Section` returns `"", false` and later small sections still mask; `fmt` prints only type names. |

Findings: none blocking.

Non-blocking notes:

- The repair's `TestRedactValueRefusesUnsupportedTypes` does not include named types, pointer-to-map, `[]map[string]any` or typed nil pointers; the reviewer probe shows they are refused, because a Go type switch matches only the exact types listed. Adding a few such rows would guard against a future switch to reflection.
- Map keys are not masked, the same as the app's `redactBrowserValue`. S5/S6 should not put filled values in keys.
- The first review's notes (lone surrogates, sorted key walk, limits, forward obligations Q-S3-1 and Q-S3-2) still apply.

S3 re-review check run (8 December 2026, reviewer):

- `gofmt -l internal/browsermask`: empty. `go vet ./internal/browsermask/...`: clean.
- `~/.local/bin/heavy go test -count=1 -race -cover ./internal/browsermask/...`: ok in 48.3 s, coverage 99.1%.
- Reviewer scratch (not committed): `r16r-s3-rereview/zz_probe_test.go`, `overlay.json` and the generated case files, under the session scratchpad; applied with `go test -overlay`, so no source file was touched.

S3 status: done

### S4 review

Reviewed 8 December 2026 by a fresh `develop-reviewer` (Opus 5.5) against REQ-40 to REQ-45, D-07 to D-12 and D-15, and the app's 16-R handoff, `browser-state-transition.ts`, `command-ack-payload.schema.ts` and `browser-ack-disposition` (app head `63e0d0baa`; where they differ, the app wins). Scope: the uncommitted S4 change on runner head `59b12f1` (`internal/cdp`, `internal/assistantbrowser`, `internal/config/assistant_browser.go`, `internal/daemon/assistant_browser_session.go`, the `daemon.go`, `remoteconfig` and `configure_command` edits).

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-40 | implemented | `internal/cdp/conn.go`, `frame_reader.go`, `methods.go`; `assistantbrowser/launch_spec.go`, `launcher_linux.go` | CDP over `--remote-debugging-pipe` (fds 3/4, NUL-delimited), method allowlist matches REQ-40, 8 MiB message limit, bounded event queue whose overflow fails the connection, separate dispatch goroutine (no deadlock on nested calls), errors carry codes only. Real Chromium (`/usr/bin/google-chrome` 153.0.8010.36), sampled by pgid over 6 runs: no `--no-sandbox`, no `--remote-debugging-port`; zygotes in new user and pid namespaces, sandboxed children with `Seccomp: 2`; one process group per session. `ValidateChromiumPath` requires absolute, regular, executable and not writable by the runner. Token never in argv; environment limited to HOME, XDG_*, TMPDIR, LANG, PATH. |
| REQ-41 | implemented | `profile.go`, `session_start.go`, `manager.go` | Per-session profile `<state_dir>/assistant-browser/<32hex>` (0700) and TMPDIR `meltora-ab-<id>`; preferences deny passwords, autofill, downloads and permissions; `setDownloadBehavior deny`, `resetPermissions`. Sweep at daemon start removes leftovers and refuses a symlinked root (browser then disabled with a warning). Real run: no leftover profiles, temp dirs or processes. |
| REQ-42 | implemented, with accepted deviations (below) | `policy.go`, `proxy.go`, `session_events.go`, `launch_spec.go` | Browser layer: `Fetch.enable "*"` on the page and on auto-attached iframe, worker and service-worker sessions; Document requests use the exact navigation host, others https/wss :443 to exact or wildcard subresource hosts; `data:`/`blob:` allowed; userinfo, opaque URLs, IP literals, trailing dots, uppercase and IDN refused (`TestHostMatching`). Process layer: loopback CONNECT proxy, only `CONNECT <allowed>:443`, else 403 without dialing (`TestProxyRefusesDisallowedTargetsWithoutDialing`), `--proxy-bypass-list=<-loopback>`, QUIC and non-proxied UDP off. Real Chromium: ws, blocked host, frame and `sw.example.com` each reported `blocked_by_policy`. Popups closed with a console warning; dialogs dismissed. |
| REQ-43 | implemented | `manager.go` `Reopen`, `session.go` `awaitLanding`/`reopen`, `daemon/assistant_browser_session.go`, `daemon.go` `OnCommand` | A resent open with a terminal receipt calls `Manager.Reopen` only when the message id matches; the latest token replaces the old one and is added to the masker; one browser per session. A reused session id maps to the same message id, a terminal receipt with no live session, so nothing is opened again. Daemon tests cover resend and reuse. |
| REQ-44 | partial | `session.go` `run`, `session_start.go` `start`/`configureBrowser`/`stopProcess`, `manager.go` `Shutdown` | Close after landing: real Chromium `closed` in 67 ms, `Browser.close` then kill within `CloseLimit`, profile removed. Pause/drain reject open and action (`runner_paused`/`runner_draining`), close is always accepted; `ErrStopped` → `runner_draining`. But close and shutdown during start are not honoured: F1. |
| REQ-45 | implemented | `internal/config/assistant_browser.go`, `remoteconfig` local/merge, `configure_command`, `api/runner/v1` capability fields | Off by default, `max_sessions` default 1, range 0 to 4; no manager is built when disabled; the capability fields are not set anywhere outside `api/runner/v1`, so nothing is advertised. Session limit maps to `runner_busy`, which the app maps to `browser_runner_busy`. |

Findings:

- **S4-R1-01 (REQ-44, blocking).** Close and shutdown are ignored while a session is starting.
  - Evidence: reviewer overlay probe `review_probe_test.go` with a `BrowserProcess` whose `Call` blocks until its context ends. `Manager.Close` during `start()` produced no state event within 10 s. `Manager.Shutdown` during `start()` blocked and then emitted `failed browser_launch_failed` after 10.2 s, not `closed` within 2 s. Cause: `start`/`configureBrowser` run under one `browserCallTimeout` (10 s) context derived from `s.ctx` and never watch `closeSignal`; `awaitLanding` only sees the close afterwards. Daemon shutdown waits on the same path.
  - Required correction: make `requestClose` (and `Shutdown`) interrupt start, for example by cancelling a start context on `closeSignal`; then kill the process, remove the profile and emit `closed` (not `failed`) within 2 s of the close command.
  - Verification: fake-process tests with a hanging `Call`, one for `Close` and one for `Shutdown` issued during start, asserting a single `closed` state within 2 s, the profile and temp dir removed, the process killed and `Shutdown` returning within 2 s; keep the existing real-Chromium close test.

Decisions:

- **Q-S4-1 (proxy refusals not reported): accepted, as a documented deviation; amend the REQ-42 text.** The app requires the process layer only "where available" and asks for blocks to be reported as `blocked_by_policy`; page-initiated blocks are reported by the browser layer (Fetch, plus `Network.webSocketCreated` for WebSockets, which Fetch does not see). Reporting Chrome's own background hosts from the proxy would mislead the model. Residual gap, to record in S6 docs: requests that only the proxy catches go unreported (a popup's first navigation before it is closed, worker requests before `Fetch.enable` on the worker session).
- **Q-S4-2 (`failed` before the open ack): accepted, no finding.** The app sets `DELIVERED` at claim time (`markDelivered`) before any ack and accepts state events in `DELIVERED`, `OPEN` and `CLOSE_REQUESTED`; a `failed` event fails the session, and the later open ack for a `FAILED` session is ignored harmlessly (`FAILED` is not in `OPEN_ACK_STATUSES`).
- **REQ-42 deviation 2 (iframe instead of an http image in the real test): accepted.** Chrome auto-upgrades mixed-content images, so the image cannot exercise the block; http remains refused by the policy unit tests and by the proxy.

Non-blocking notes:

- Allowed hostnames that resolve to loopback or private addresses are not refused; neither the app nor the contract requires it, and a local edge may itself be on loopback. Record as a residual risk in S6 docs.
- Daemon-shutdown `closed` events go through the journal (`sendEvent`) after `client.Run` returns, so they are replayed at the next connection rather than sent "while connected". The app does not require delivery before disconnect; amend the REQ-44 wording.
- Forward obligation for S5: `consoleEntry` truncates text to 1 KiB and `addNetworkError`/`reportedPath` truncate paths to 2 KiB at capture, before masking. That contradicts D-09 and Q-S3-1 (mask, then truncate); S5 must capture to limit + 16 KiB and mask before truncating.
- `Pdeathsig` depends on the launching OS thread staying alive (minor; the pgid kill and `conn.Done` kill cover normal paths). A configuration reload does not rebuild the manager (S6, REQ-64).

S4 review check run (8 December 2026, reviewer):

- `gofmt -l` on the changed packages: empty. `go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec`: pass (0 reachable vulnerabilities).
- `go test -p 2 -count=1 -race` over `api/runner/v1`, `internal/cdp`, `internal/assistantbrowser`, `internal/config`, `internal/remoteconfig`, `internal/daemon`, `cmd/meltora-runner`: ok, 3,797 tests passed in 8 packages. It was run without `heavy`, because the host lock was held for more than 40 minutes by another session's run; `-p 2` was used instead, with 34 GB free.
- Real Chromium (`MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome`, race-built test binary): 3 of 3 pass; isolation test repeated 6 times under a pgid process sampler, no leaks.
- Reviewer scratch (not committed): `review_probe_test.go`, `overlay.json`, `real.sh`, `real2.sh` under the session scratchpad `r16r-s4-review/`; probes applied with `go test -overlay`, so no source file was touched.

S4 status: changes_requested

### S4 re-review

Re-reviewed 8 December 2026 by a fresh `develop-reviewer` (Opus 5.5) after S4 repair 1, against the full S4 contract (REQ-40 to REQ-45 with the REQ-42 and REQ-44 amendments), D-10 to D-13 and D-15, and the app's 16-R handoff, `policies/browser-state-transition.ts` and the close services (app head `63e0d0baa`). Scope: the uncommitted S4 change on runner head `59b12f1`. The repair touched `session_start.go` (`start` derives a cancellable context watched against `closeSignal`; `finish` takes an explicit `kill` flag), `session.go` (`run` reports `closed` when start fails after a close request; start failures kill at once) and the new `manager_start_close_test.go`.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-40 | implemented | `internal/cdp/*`, `launch_spec.go`, `launcher_linux.go`, `session_start.go` `configureBrowser` | Unchanged by the repair apart from `configureBrowser` taking the start context. `TestAllowedMethodsAreExactlyTheContractList`, the launch-flag tests and the 8 MiB limit tests pass. Real Chromium 153.0.8010.36: 3 of 3 pass. |
| REQ-41 | implemented | `profile.go`, `session_start.go` `teardown` | Every terminal path, including the new interrupted-start path, runs `teardown`: `assertStartInterruptedCleanly` checks profile and temp removal, and a reviewer probe over 200 random close or shutdown points found no leftover profile. A close before `CreateProfile` leaves a zero `Profile` whose `Remove` skips empty paths. |
| REQ-42 | implemented (amended text) | `policy.go`, `proxy.go`, `session_events.go` | Unchanged by the repair. The amendment (proxy refusals logged by session id only; page-initiated blocks reported by the browser layer, Fetch plus `Network.webSocketCreated`) agrees with the app handoff: process layer "where available", blocks reported as `blocked_by_policy`. Real-Chromium policy test passes. |
| REQ-43 | implemented | `manager.go` `Reopen`, `session.go` `reopen`/`awaitLanding`, daemon `TestAssistantBrowserResentOpenHandsTheLatestTokenToTheRunningSession` | Not regressed. Reviewer probe `TestRereviewReopenDuringStartThenClose`: two reopens queued during a stalled start, then a close: one `closed` (sequence 1), no second browser, goroutines back at baseline; a reopen after the end emits nothing. `TestReopenForAnotherMessageOrUnknownSessionIsIgnored` passes. |
| REQ-44 | implemented | `session.go` `run`, `session_start.go` `start`/`finish`/`stopProcess`, `manager.go` `Close`/`Shutdown` | S4-R1-01 fixed. First reviewer's probe rerun: close during start reports `closed` after 0.37 ms and shutdown during start after 0.27 ms (were: no event within 10 s; `failed browser_launch_failed` after 10.2 s). The new tests run with production timings (the harness's 0 values fall back to `CloseGrace` 1 s and `CloseLimit` 2 s in `NewManager`) and assert one `closed` with sequence 1 and no failure code within 2 s, `Shutdown` returning within 2 s, the process killed, profile and temp removed, the session removed, no further events and the goroutine count back at baseline; `-count=10` (60 tests) passes under `-race`. Regression probes: a start failure (`Browser.getVersion` error) kills at once without any `Browser.close` call and reports `failed browser_launch_failed` in about 1 ms; 200 random close or shutdown points during and after start gave exactly one terminal event each, always `closed` and last, with contiguous sequences (21 `closed` only, 179 `opened` then `closed`; the app treats `opened` in `CLOSE_REQUESTED` as `sequence_only` and `closed` as `finalize`), goroutines back at baseline; a close before launch skips the launch and reports `closed`; a process exit during start still reports `failed`. Real Chromium close latency 56 ms. The amended wording (shutdown `closed` events journaled and delivered on the next connection) agrees with the app: `closed` on a `DELIVERED` row becomes `lost`, on `CLOSE_REQUESTED` `finalize`, and on a terminal unconfirmed row sets `closeAcknowledgedAt`. |
| REQ-45 | implemented | `session.go` `emitState`, `session_action.go` | One counter under `s.mu` across both event kinds; `TestActionResultsShareTheSessionSequence` and `TestARepeatedLatestActionResendsTheStoredResult` pass; the 200-iteration probe saw contiguous sequences from 1 on every path. |

Findings: none blocking. S4-R1-01 is fixed and no regression was found.

Non-blocking notes:

- `start` watches `closeSignal` but not `limits.deadline_at`. A deadline that passes during start is honoured only when start ends (at most the 10 s `browserCallTimeout`), when `awaitLanding` sees the fired timer and reports `closed`. App deadlines are minutes after open, so this is theoretical; S6 may add the deadline timer to the start watcher.
- A Chromium exit during start reports `failed browser_launch_failed`, not `page_crashed`. Before `opened` the launch code is the more accurate one, and the app accepts both. Unchanged by the repair.
- A genuine start failure that coincides with a close request is reported `closed`. Acceptable, because the app asked for the close.
- Forward obligation for S5 (kept from the S4 review): `consoleEntry` and `addNetworkError`/`reportedPath` truncate at capture, before masking. S5 must capture to limit + 16 KiB and mask before truncating (D-09, Q-S3-1).
- The first review's REQ-45 row described configuration evidence; the sequence evidence is in the row above.

S4 re-review check run (8 December 2026, reviewer):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec`: exit 0 (0 reachable vulnerabilities).
- `go test -p 2 -count=1 -race` over `api/runner/v1`, `internal/cdp`, `internal/assistantbrowser`, `internal/config`, `internal/remoteconfig`, `internal/daemon`, `cmd/meltora-runner`: ok, 3,803 tests passed in 8 packages. Run without `heavy`, because the host lock queue held other sessions' jobs, one waiting over 30 minutes.
- `go test -count=10 -race -run 'DuringStart|RacingTheEndOfStart' ./internal/assistantbrowser/`: 60 passed.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome go test -count=1 -race -run Real ./internal/assistantbrowser/`: 3 of 3 pass (close latency 56 ms).
- Reviewer scratch (not committed): the first reviewer's `r16r-s4-review/review_probe_test.go` and the new `r16r-s4-rereview/rereview_probe_test.go` with `overlay.json` under the session scratchpad, applied with `go test -overlay`; no source file was touched.

S4 status: done

### S5 implementation

S5 status: review_ready

8 December 2026, `develop-implementer`, Opus 5.5. Not committed. Review baseline is `ca0ac4f`. `sign_in` and capability advertising are not built (S6): `Manager.Action` still answers `ErrActionsUnsupported` (`unsupported_command`) for `sign_in`, and the manifest has no browser fields.

| REQ | Status | Tests | Evidence |
| --- | --- | --- | --- |
| REQ-50 | implemented | `action_navigation_test.go` (`TestOpenNavigatesWithinThePreviewAndReportsTheStatus`, `TestOpenMapsNavigationErrors`, `TestOpenTimesOutWhenThePageNeverLoads`, `TestOpenReportsARedirectToABlockedOriginAsBlocked`), `TestTheActionDeadlineEndsAnActionWithATimeout`, real `TestRealChromiumActions` | `Page.navigate` to `origin + path`. It waits for the `load` of the new loader, a different committed loader, or a blocked main-frame document. A blocked document gives `navigation_blocked`. `ERR_BLOCKED_BY_CLIENT` from `Page.navigate` also gives `navigation_blocked`. Other errors map to `preview_unreachable` or `navigation_failed`. `status_code` comes from the main document response of that loader. Real Chromium: `/nowhere?k=<token>` gives 404 with the token masked, `/out` (302 to `evil.example.com`) gives `navigation_blocked`, and `/` gives 200. |
| REQ-51 | implemented | `action_interaction_test.go` (render with refs, truncation, password value never read), real test | It reads `Accessibility.getFullAXTree`. Refs `e<n>` go only to nodes with a backend DOM node, numbered from 1 per snapshot, and a new snapshot replaces the registry. `describeNode` identifies password inputs, and their value is never rendered. The text is masked, then truncated on a UTF-8 boundary. Real Chromium: no `hunter2` value and no typed password in the snapshot. |
| REQ-52 | implemented | `TestClickWaitsForTheNavigationItStarts`, `TestSubmitWaitsForTheNewDocumentToCommitAndLoad`, `TestClickFailsForMissingAndUnusableElements`, type and select tests, real test | `DOM.resolveNode`, then one probe function (`scrollIntoViewIfNeeded`, size, visibility, disabled, covered at the centre via `elementFromPoint`), then mouse moved, pressed and released at the centre. `type` focuses, clears, uses `Input.insertText`, and with `submit` sends Enter. `select` matches by value, then by label. After a click or a submit, the action waits 500 ms for a main-frame document request, then for that document to commit and load. A document request that ends without committing (download, 204) settles at once. |
| REQ-53 | implemented | `TestWaitForConditions`, real test | `text` uses `document.body.innerText.includes`, evaluated in the main frame's default context. `ref` checks present and visible, and an unknown ref fails `element_not_found` at once. `networkidle` means no tracked request for 500 ms. The default timeout is 5 s; past it, `action_timeout`. |
| REQ-54 | implemented | `action_capture_test.go` (viewport, full page capped, scale ladder, viewport fallback at 320 × 200, failures, PNG header), real test | PNG clip at width 1280. Full page uses `cssContentSize.height` capped by `max_full_page_height` and 8192. The scale ladder is 1, 0.75, 0.5, 0.35 and 0.25, then the viewport at 0.25. Width and height are read from the PNG IHDR. The budget is `min(max_screenshot_bytes, 1 MiB)`. Real Chromium: viewport 1280 × 800, full page taller than 800. |
| REQ-55 | implemented | `TestConsoleDrainsCollectedMessages`, `TestConsoleKeepsTheNewestEntriesWithinTheLimits`, `TestNetworkErrorsReportFailuresAndHTTPErrors`, `TestNetworkErrorsReplaceAnUnreportableHost`, `TestNetworkErrorCodes`, real test | Each read drains its buffer. The newest entries are kept within `max_log_entries` and `max_log_bytes`, with `truncated` set. Network errors cover HTTP status ≥ 400 and mapped `loadingFailed` codes. Real Chromium: console `saved …` with the token masked, `/missing` 404, `blocked.example.com` `blocked_by_policy`. |
| REQ-56 | implemented | `action_envelope_test.go` (max actions, index past the limit, `sign_in` unsupported, deadline, invalid result), daemon `TestAssistantBrowserManagerExecutesActions` | Actions run one at a time per session in index order. The `max_actions` limit answers `invalid_command`, and a re-sent stored result still works. The deadline sets `action_timeout`. `duration_ms` is measured. `page` is null when off-origin. Every result runs through `v1.ValidateAssistantBrowserActionResultEvent`, and a result that fails becomes `failed` `page_crashed` without a page. Every harness result is also parsed by `v1.ParseAssistantBrowserActionResultEvent`. |
| REQ-57 | implemented | `TestNoActionResultOrLogCarriesTheAccessToken`, real test `assertNoSecret` | The token appears in the URL path, the title, the body, AX names, a link value with a percent-encoded token, console text (including one placed across the 1 KiB cut), an exception, a network path and a blocked host's label. No event and no debug JSON log line contains it in any form. |

Red and green: the S5 helpers (`captured_text`, page state, network codes) were written test-first and first failed `go vet` on undefined symbols. The action tests were mostly written after the action code, with the fake harness. That is stated plainly here. The first heavy run of those tests was red on eight tests. Five were real defects:

- `open` treated the old loaded page as "landed" before the new loader committed.
- The blocked counter was read after `Page.navigate`.
- Click and submit settled on the old loader's `load`. Real Chromium showed it: `type` with `submit` returned on `/`.
- A Fetch-intercepted request was reported twice. The second report came from Chrome's `loadingFailed` with `blockedReason: "inspector"` and `ERR_FAILED`, and showed as `connection`.
- The daemon config had no executor (`TestAssistantBrowserManagerExecutesActions` failed: "the manager has no action executor").

The other three were wrong test expectations: the bounded-console input was below the new capture margin, a JSON-escape check failed on newlines, and a zero probe was replaced by the default. Each defect has a test, and all are green now.

Changed paths:

- New in `internal/assistantbrowser`:
  - `action_run.go`, `action_navigation.go`, `action_snapshot.go`, `action_elements.go`, `action_screenshot.go`, `action_logs.go`;
  - `captured_text.go`, `page_state.go`, `page_events.go`, `network_error_code.go`, `runtime_functions.go`, `session_limits.go`;
  - tests: `action_harness_test.go`, `action_interaction_test.go`, `action_navigation_test.go`, `action_capture_test.go`, `action_envelope_test.go`, `captured_text_test.go`, `observation_report_test.go`, `real_chromium_actions_test.go`.
- Edited in `internal/assistantbrowser`:
  - `manager.go`, `observations.go`, `report_text.go`, `session.go`, `session_action.go`, `session_events.go`;
  - tests: `fake_browser_test.go`, `manager_lifecycle_test.go`, `manager_network_test.go`, `real_chromium_test.go`.
- Edited in `internal/daemon`: `assistant_browser_session.go` (`ExecuteAction: assistantbrowser.ExecuteAction`) and `assistant_browser_session_test.go`.

Decisions and differences from the record (the app wins where they differ):

- **Package layout.** The record names `internal/assistantbrowser/actions/` with one file per kind. The actions need session internals (refs, page state, masker, CDP session), so they live in the same package as `action_*.go` files, one concept per file.
- **D-09, mask before truncate.** Console text, console path, network host and network path are captured up to limit + 16 KiB (`captureMargin`). They are masked through one `browsermask.Result` per action result, then truncated on a UTF-8 boundary. A `false` from `Section` becomes an empty section with `truncated: true` (Q-S3-1). The old 1 KiB and 2 KiB capture truncation is gone (S4 forward obligation closed).
- **Blocked requests reported once.** A request stopped by Fetch interception is recorded as `blocked_by_policy` in `onRequestPaused`. The later `loadingFailed` (`ERR_BLOCKED_BY_CLIENT`, or `blockedReason: "inspector"`) is ignored.
- **Masked hosts.** A masked network host such as `[redacted].evil.example` is reported as masked, because the app's host rule is printable ASCII. Only a host that fails that rule (for example an IDN in Unicode) is reported as `invalid`.
- **Byte limits.** (Corrected in S5 repair 1.) `max_log_bytes` counts text only for console entries and host plus path for network entries, as the app schemas and the Go validator count them. Before the repair, console entries also counted the path, which the validator does not.
- **Error mapping.** `ERR_CONNECTION_TIMED_OUT` maps to `timeout`, and other unknown `net::` errors map to `connection`. In the snapshot, control characters (including NUL) become spaces. A single `select` keeps the first match.
- **Failure mapping.** An AX tree or screenshot failure gives `page_crashed`. The `max_actions` limit answers `invalid_command`. A `wait_for` with an unknown ref fails at once.
- Logs carry ids only. Map keys are not masked (as S3 noted). No result puts filled values in keys.

Verification on 8 December 2026 (all heavy runs through `~/.local/bin/heavy`; the lock was waited for and never bypassed):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `heavy go test -count=1 -race -cover ./api/runner/v1/... ./internal/browsermask/... ./internal/cdp/... ./internal/assistantbrowser/... ./internal/daemon/...`: all ok. Coverage: v1 90.7%, browsermask 99.1%, cdp 93.1%, assistantbrowser 83.9%, daemon 88.0% (283.8 s).
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race -v -run Real ./internal/assistantbrowser/`: 4 of 4 pass on engine 153.0.8010.36. `TestRealChromiumActions` takes 2.29 s; the slowest action is a click at 503 ms (the navigation window). The S4 isolation test no longer shows the duplicate `connection` entry.
- `sh scripts/check.sh format names vet vuln sec`: exit 0.

S5 open questions: none blocking. For review: the 500 ms window after a click or submit (Playwright-like) adds 500 ms to every click that starts no navigation.

### S5 review

Reviewed 8 December 2026 by a fresh `develop-reviewer` (Opus 5.5) against the S5 contract (REQ-50 to REQ-57), D-07, D-09, D-13, the forward obligations Q-S3-1 and Q-S3-2, and the app's 16-R handoff, action result schema, `browser-result-transition.ts`, `png-image-check.ts` and `accept-browser-event.ts` (app head `63e0d0baa`). Scope: the uncommitted S5 change on runner head `ca0ac4f`. Reviewer probes ran through `go test -overlay` against a local `httptest` TLS server; no source file was touched.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-50 | implemented | `action_navigation.go`, `page_state.go` | Implementer tests and `TestRealChromiumActions` pass. Reviewer real-Chromium `open /` gives `completed`, status 200, and the event parses with the app's `assistantBrowserActionResultEventSchema`. |
| REQ-51 | implemented (masking edge under S5-F1) | `action_elements.go`, `action_snapshot.go` | Refs `e1`… go only to nodes with a backend node and are numbered per snapshot. Password values are never rendered, and `describeNode` fails closed. A reviewer snapshot of a form page parses with the app schema. The snapshot text goes through `capturedText.report`, so S5-F1 applies to it as well. |
| REQ-52 | implemented | `action_elements.go`, `runtime_functions.go` | Every value reaches the page as a `Runtime.callFunctionOn` argument and is never interpolated. Reviewer `select` with the value `a"]);x` completes and selects the option. A click on an element below the fold scrolls to it and completes in 510 ms. |
| REQ-53 | implemented | `action_navigation.go` `waitFor` | Reviewer `wait_for` with the text ``Probe `${1}`"');``, which is not in the body, fails `action_timeout` after 300 ms with no script error and no crash. `load` completes. |
| REQ-54 | partial | `action_screenshot.go` `capture` | S5-F2: after the page scrolls, a viewport screenshot captures document rows 0 to 800 instead of the visible viewport. Size, ladder, IHDR dimensions and sha256 are otherwise correct, and the event parses with the app schema. |
| REQ-55 | implemented | `observations.go`, `action_logs.go`, `network_error_code.go` | Draining, keeping the newest entries, levels, paths and the error mapping are verified. The reviewer console result parses with the app schema. See notes 1 and 2. |
| REQ-56 | partial | `action_run.go`, `session_action.go`, `captured_text.go` | Verified: one action at a time, `max_actions`, D-07 re-emission, the deadline and the REQ-22 validator. All 10 reviewer events, two of them `action_timeout`, parse with the app schema. The contract's "every text field masked and bounded (D-09)" fails at the capture boundary (S5-F1). |
| REQ-57 | partial | `captured_text.go` `report` | `TestNoActionResultOrLogCarriesTheAccessToken` and the real `assertNoSecret` pass, and no whole token leaks. A long run of back-to-back tokens leaks up to 41 of 49 token characters (S5-F1). |

Findings:

- **S5-F1 (REQ-57, REQ-56, D-09, Q-S3-1; blocking).** Redaction can make the masked capture shorter than the limit. That pulls the unmasked partial token at the end of the capture (limit + 16 KiB) into the report. `report` keeps `commonPrefix(mask(capture), mask(head))`. When back-to-back tokens collapse into `[redacted]`, both strings end with an unmasked partial token at the same output offset, and the shared prefix of those two partials survives.
  - Evidence: reviewer probe `TestReviewProbeCutSummary` builds console text of `x`×shift followed by the token, repeated past 1 KiB + 16 KiB, for every shift.
    - Raw token: 41 of 49 shifts leak; the longest leak is `tok_sentinel_` plus 17 characters (30 of 49).
    - Single percent-encoded: 123 of 147 shifts leak, up to 26 characters.
    - Double percent-encoded: 369 of 441 shifts leak, up to 41 characters.
    - Tokens separated by spaces do not leak.
  - Reach: the same `report` serves console text, the network host and path, the page path, the title and the snapshot, so a page title or one console call is enough. For the app token `meltora-preview-browser-v1.<b64url>.<b64url>`, this exposes most of the signature.
  - Required correction: when the capture was cut, no part of the report may come from the end of the capture where an unfinished token form could sit. Two ways to do this:
    - drop any trailing suffix of the masked result that is a non-empty prefix of a REQ-30 token form; or
    - keep only masked output whose source offset lies at least the length of the longest encoded form before the capture end.
    Add a unit test.
  - Verification: the probe sweep (every shift, encodings 0 to 2, back-to-back tokens beyond limit + 16 KiB) for console text, title, path and snapshot finds no output that contains a prefix of four or more token characters in any decoded form. `TestNoActionResultOrLogCarriesTheAccessToken` and the real tests still pass.
- **S5-F2 (REQ-54; blocking).** `capture` always clips at `x: 0, y: 0` in document coordinates. An action that scrolls the page, such as a click or type below the fold that runs `scrollIntoViewIfNeeded`, leaves later viewport screenshots showing rows 0 to 800 of the document rather than what is on screen. Chromium renders the part outside the current viewport blank.
  - Evidence: reviewer real-Chromium probe on a page with 800 px of red, then 1,600 px of blue with a `Deep` button. After a click on `Deep`, the viewport screenshot (1280 × 800, valid for the app) has a blank white upper half and a red lower half, and its centre pixel is (255,255,255). The visible viewport held the end of the red region and the blue region around the button.
  - Required correction: for a viewport screenshot, clip at the visual viewport's page offset (`Page.getLayoutMetrics` `cssVisualViewport.pageX` and `pageY`), or capture without a document clip. Full page keeps `y: 0` with `captureBeyondViewport`. The fallback at scale 0.25 must use the viewport offset too.
  - Verification: a real-Chromium test on a tall two-colour page clicks an element below the fold, takes a viewport screenshot and asserts that the centre pixel has the colour of the region scrolled to. The existing capture tests still pass.

Non-blocking notes:

1. Console `max_log_bytes` counts text plus path (`action_logs.go` line 33). The Go validator (`assistant_browser_action_result_event.go` line 269) and the app schema count text only. This is stricter, so it is safe, but it drops entries sooner than necessary. The "Byte limits" line in "S5 implementation" ("matching the validator's counting") is wrong for the console. Correct the code or the record.
2. `ERR_CONNECTION_TIMED_OUT` maps to `timeout`. The contract names only `ERR_TIMED_OUT` for `timeout` and maps connection errors to `connection`. Either amend REQ-55 or map it to `connection`.
3. On a hung page, the deadline result arrives about 2 s late, because the page-title `Runtime.evaluate` has a 2 s timeout. Reviewer probe: a 3 s deadline on a page in a 15 s busy loop gives `failed action_timeout` 2.01 s after the deadline (`duration_ms` 4850, title empty). This is harmless: the app fails the action at the deadline itself and its sequence check rejects the late result. S6 may skip page reporting once the deadline has passed.
4. A navigation that starts more than 500 ms after a click is not awaited. Reviewer probe: a click whose handler navigates after 900 ms completes in 516 ms with path `/`, and the next snapshot shows `/later`. Accepted, because `wait_for` covers this case.
5. Refs restart at `e1` for every snapshot, so a stale `e3` resolves to the new snapshot's `e3` rather than failing `element_not_found` as the REQ-51 text suggests. The contract itself numbers refs per snapshot, so this is a contract ambiguity for the planner, not an implementation defect.
6. Runtime functions run in the page's main world, where page scripts can override globals such as `Element.prototype.scrollIntoViewIfNeeded`. This affects fidelity, not security, because user values are passed as arguments. An isolated world is an option for S6.
7. Accepted deviations:
   - flat `action_*.go` files in `internal/assistantbrowser` instead of an `actions/` package;
   - an unreportable network host replaced by `invalid`;
   - `sign_in` refused with `ErrActionsUnsupported`, with no capability advertised: `internal/capability` and `api/` are unchanged, and grep finds no new capability field.
8. Logs carry ids, kind and outcome only (`session_action.go` `runAction`). The order (mask, then truncate) is correct whenever the capture was not cut. A token split across sections or console arguments behaves as the app's per-string redaction does.

S5 review check run (8 December 2026, reviewer):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `~/.local/bin/heavy go test -count=1 -race ./api/runner/v1/... ./internal/browsermask/... ./internal/cdp/... ./internal/assistantbrowser/... ./internal/daemon/...`: all ok (daemon 283.6 s).
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome ~/.local/bin/heavy go test -count=1 -race -run Real ./internal/assistantbrowser/`: 4 of 4 pass (Google Chrome 153.0.8010.36).
- `sh scripts/check.sh format names vet vuln sec`: exit 0 (0 reachable vulnerabilities).
- App schema: the 10 reviewer real-Chromium events, parsed with `assistantBrowserActionResultEventSchema` through `tsx`, are all ok.
- Reviewer scratch (not committed): `r16r-s5-review/zz_review_probe_test.go` with `overlay.json`, `parse.ts` and the dumped events, all under the session scratchpad.

S5 status: changes_requested

#### S5 repair 1

S5 status: review_ready

8 December 2026, `develop-implementer`, Opus 5.5, the one directed repair pass for S5-F1 and S5-F2 and review notes 1, 2 and 5. Not committed. Baseline is still `ca0ac4f`.

Causes:

- **S5-F1 (a token prefix leaked at the capture boundary).** `capturedText.report` masked the cut capture and the head separately and kept `commonPrefix(mask(capture), mask(head))`. When tokens follow each other, the masker joins them into one `[redacted]` in both texts. The common prefix then ends after that `[redacted]` and keeps the raw, percent-encoded or escaped start of the token that the cut split. Title, page path, snapshot, console text, network host and network path all used this path.
- **S5-F2 (a viewport screenshot ignored scrolling).** The clip always started at x 0, y 0 with `captureBeyondViewport: false`, so a scrolled page returned the top of the document. The full-page fallback to the viewport had the same fault.

Correction:

- **S5-F1.** New `browsermask.Result.PrefixSection`, in `prefix_section.go` and `origin_mapped_text.go`. A cut capture is masked with every output byte mapped back to its source offset. The literal matcher's automaton depth after the last certain byte gives the earliest start of a pattern prefix that is still unfinished.
  - This is checked on the raw level and on each of the three decode levels.
  - A `%` or `\` in the last 11 certain bytes of a level makes the rest of that level uncertain for the next level, because a decoder reads up to 12 bytes ahead.
  - The output is cut before the first byte whose source is at or past the earliest unfinished start. A replacement is mapped to the start of its span. The cut never splits a rune.
  - `capturedText.report` uses `PrefixSection` when the capture was cut and `Section` otherwise, then truncates to the limit. `commonPrefix` is gone.
  - `literalMatcher` keeps its state depths for this; `replaceCovered` now runs on a shared `walkCovered`, with no change in behaviour.
- **Why not a fixed tail?** Dropping a fixed tail was rejected. The true worst case is a 400-character pattern triple-percent-encoded, about 86 KB, so a fixed tail would blank every cut report. The precise rule drops only a real unfinished match, so a cut text without secrets keeps its whole limit. A complete value that ends exactly at the cut may also be held back; that is conservative and harmless.
- **S5-F2.** `screenshot` reads `Page.getLayoutMetrics` once and fails `page_crashed` if it cannot.
  - Viewport frames clip at `cssVisualViewport.pageX` and `pageY`.
  - Full-page frames keep x 0 and y 0, with the height from `cssContentSize.height` capped as before.
  - The 0.25 viewport fallback clips at the scrolled offset.

Decisions on the review notes:

- **Note 1 (console bytes).** The runner now counts console text only toward `max_log_bytes`, as the app's console schema and `v1` validator do. Network entries still count host plus path. The S5 implementation "Byte limits" bullet is corrected.
- **Note 2 (`ERR_CONNECTION_TIMED_OUT`).** The mapping stays `timeout`, and REQ-55 is amended to name it. The app's error-code enum (`blocked_by_policy`, `dns`, `connection`, `tls`, `timeout`, `aborted`) gives `timeout` no narrower meaning, and a connection that timed out is a timeout to the reader.
- **Note 5 (stale refs).** The code is unchanged. The app's ref schema is `^e[0-9]{1,6}$`, which leaves no room for a snapshot generation marker, and REQ-51 numbers refs from 1 per snapshot. The open question is recorded below for the planner.

Changed paths:

- New: `internal/browsermask/prefix_section.go`, `internal/browsermask/origin_mapped_text.go`, `internal/browsermask/prefix_section_test.go`, `internal/assistantbrowser/captured_text_sweep_test.go`.
- Edited:
  - `internal/browsermask/literal_matcher.go`, `internal/browsermask/value_redactor.go`;
  - `internal/assistantbrowser/captured_text.go`, `internal/assistantbrowser/action_screenshot.go`, `internal/assistantbrowser/action_logs.go`;
  - tests: `internal/assistantbrowser/action_harness_test.go`, `internal/assistantbrowser/action_capture_test.go`, `internal/assistantbrowser/real_chromium_actions_test.go`;
  - this record.

Red, then green. Red runs used `go test -overlay` with the pre-repair copies of `captured_text.go`, `action_screenshot.go` and `action_logs.go`, so the new tests ran against the old code:

- `TestNoTokenPrefixLeaksAtTheCaptureBoundary` sweeps every shift of each token form for each field: title, console text, network host, snapshot and page path. The forms are raw, percent upper and lower, double percent upper and lower, triple percent, JSON escape lower and upper, JSON escape then percent, and percent then JSON escape. The test asserts that no prefix of 4 or more token characters survives full decoding.
  - Red: every field failed. The longest leaks per form were raw 30, percent 26, double percent 41, JSON escape 35, JSON escape then percent 38, percent then JSON escape 38, and triple percent 30 (snapshot), with the same pattern for host and path.
  - Green: no leak of 4 or more characters in any field, form or shift.
- `TestCutTextWithoutSecretsKeepsTheWholeLimit`: red with length 985 instead of 1024; green.
- `browsermask` `TestPrefixSection*`: red at compile (`PrefixSection` undefined); green.
- `TestViewportScreenshotsFollowTheScrolledViewport`: red with clips `[{X:0 Y:0 Height:800 Scale:1}]`; green with X 12, Y 1500.5.
- `TestFullPageScreenshotsStartAtTheTopAndFallBackToTheScrolledViewport`: red with fallback `{X:0 Y:0 Height:800 Scale:0.25}`; green with five full-page clips at y 0 and a fallback at y 2400, scale 0.25.
- `TestConsoleByteLimitCountsTextOnly`: red (one entry kept, `truncated: true`); green (both 1024-byte entries kept within 2048).
- Real Chromium, `TestRealChromiumViewportScreenshotShowsTheScrolledViewport`: a red block (800 px), then a blue block. The test clicks a button deep in the blue block, which scrolls the page. The viewport screenshot's centre pixel must be blue, and a full-page shot (1280 × 3200) must show red at the same point.
  - Red, through the overlay with the old `action_screenshot.go`: "viewport centre rgb(255,255,255), want the blue region".
  - Green: 5 of 5 real tests pass.

The reviewer's probe, rerun through `r16r-s5-review/overlay.json` with `MELTORA_RUNNER_REAL_CHROMIUM`, passes. `TestReviewProbeCutSummary` finds 0 leaking cases at every encoding depth: 49, 147, 441 and 1,323 cases for 0 to 3 encodings, so the longest leaked prefix is 0 of 49 characters. A plain repeated token gives 1,024 bytes of `[redacted]`. `TestReviewProbeCutCompression` passes. `TestReviewProbeRealChromium` reports a scrolled viewport centre of rgb(0,0,255), 1280 × 800.

Checks (8 December 2026):

Every heavy run went through `~/.local/bin/heavy`; the lock was waited for and never bypassed.

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `heavy go test -count=1 -race ./api/runner/v1/... ./internal/browsermask/... ./internal/cdp/... ./internal/assistantbrowser/... ./internal/daemon/...`: all ok (assistantbrowser 74.6 s, daemon 267.8 s).
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race -run Real ./internal/assistantbrowser/`: 5 of 5 pass.
- `sh scripts/check.sh format names vet vuln sec`: exit 0 (0 reachable vulnerabilities).

#### S5 planner correction (OQ-S5-1)

S5 status: review_ready

8 December 2026, `develop-planner`, Opus 5.5. A bounded correction of the planner decision behind REQ-51, done test-first. Not committed. Baseline is still `ca0ac4f`. Repair 1 is preserved.

Change:

- Snapshot refs `e<n>` are numbered monotonically per browser session. The session keeps the last number it assigned (`session.lastRef`). Each snapshot continues from it, and after `e999999` the next number is `e1`. A collision then needs a ref almost a million numbers old. The pattern stays `^e[0-9]{1,6}$` (app REQ-19).
- Each successful snapshot replaces the session registry (`session.refs`), so only the latest snapshot's refs resolve. A ref from an earlier snapshot fails `element_not_found`. A failed snapshot (`page_crashed`) leaves the registry and the counter unchanged.
- A number is used up when its `[ref=…]` is written into the text, including a line cut at the capture bound. That number is not registered and is never reused before the wrap.
- One registry for every ref. `click`, `type` and `select` resolve through `actionRun.lookup` via `interactable`. `wait_for {ref}` checks `session.refs` first and then polls `lookup`. Nothing else reads refs.
- Fresh snapshots on other actions (app REQ-20): the runner attaches a snapshot only to `snapshot` results. The app's `withInlineSnapshot` in `browser-tool-result.ts` inlines a snapshot only when the result carries one, so today no other action adds one. If a later slice attaches a snapshot to other actions, it must use `actionRun.snapshot()` so that snapshot becomes the latest registry.

Paths:

- `internal/assistantbrowser/session.go`: `lastRef` field.
- `internal/assistantbrowser/action_snapshot.go`: `renderSnapshot` takes and returns the last number; `nextRef` wraps after `maxSnapshotRefs`.
- `internal/assistantbrowser/action_elements.go`: `snapshot()` reads and stores `lastRef` with the registry under the session lock.
- `internal/assistantbrowser/action_refs_test.go` (new): continuation, stale refs for `click`, `type`, `select` and `wait_for`, latest refs resolve, wrap at `e999999` (and `e1000000` not found).
- `internal/assistantbrowser/real_chromium_actions_test.go`: after the second snapshot, its refs must continue from the first snapshot's highest number. The first snapshot's `Save` ref fails `element_not_found` for `click` and `wait_for` while the button is still on the page, and the new `Save` ref passes `wait_for`. `Search` is taken from the second snapshot. No existing unit test assumed per-snapshot numbering across two snapshots.

Evidence:

- Red, with only the `lastRef` field added: all four new unit tests fail. The second snapshot starts at `e1`. The stale `click e3` completes. `click e9` fails `element_not_found`. The wrapped snapshot starts at `e1`.
- Red, real Chromium, with the implementation forced to start each snapshot at 0: `ref 0 is e1, want e20 after first snapshot ending at e19`.
- Green: the unit tests and 5 of 5 real tests pass.

Checks (8 December 2026; heavy runs through `~/.local/bin/heavy`, the lock was waited for and never bypassed):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `heavy go test -count=1 -race ./internal/assistantbrowser/...`: ok (75.4 s).
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race -run Real ./internal/assistantbrowser/`: 5 of 5 pass.
- `sh scripts/check.sh format names vet vuln sec`: exit 0 (0 reachable vulnerabilities).

S5 open questions:

- **OQ-S5-1 (planner; resolved 8 December 2026, see "S5 planner correction (OQ-S5-1)").** Decision: the app's REQ-19 wins. Ref numbers are monotonic per browser session, only the latest snapshot's refs resolve, older refs fail `element_not_found`, the pattern stays `^e[0-9]{1,6}$`, and numbering wraps to `e1` after `e999999`. REQ-51 is amended. Original question: a stale ref from an earlier snapshot resolves to the current snapshot's ref with the same number, instead of failing `element_not_found`. The app's ref pattern `^e[0-9]{1,6}$` cannot carry a generation. The only runner-side remedy is numbering that continues across snapshots in a session. That conflicts with REQ-51's "numbered from 1 per snapshot" and would exhaust the 999999 cap in a long session. The app is not changed. The planner decides whether to amend REQ-51 or the app schema.
- For review, unchanged from S5: the 500 ms window after a click or submit adds 500 ms to every click that starts no navigation.

### S5 re-review

8 December 2026, fresh `develop-reviewer`, Opus 5.5. Scope: S5 repair 1 (S5-F1, S5-F2, notes 1 and 2), the planner correction OQ-S5-1, and regressions in REQ-50 to REQ-57. Judged from the contract, the app (`app/.worktrees/gitlab-integration` at `63e0d0baa`, read only), the source and runtime probes, not from the implementer's summary. Uncommitted tree on `ca0ac4f`. Reviewer probes lived only in the session scratchpad and were applied with `go test -overlay`; no source was changed.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-50 | implemented | `action_navigation.go`, `page_state.go` | `TestRealChromiumActions` (`open` 200, 404 with masked token, `navigation_blocked` for the 302 off-origin) and the reviewer probe pass. Reviewer `open` events parse with the app's `assistantBrowserActionResultEventSchema`. |
| REQ-51 | implemented | `action_snapshot.go` (`renderSnapshot`, `nextRef`), `action_elements.go` (`snapshot`, `lookup`), `session.go` (`lastRef`) | Amended contract met (see OQ-S5-1 below). `action_refs_test.go` passes. Reviewer probes `TestReReviewRefsFailedSnapshotKeepsRegistryAndCounter` and `TestReReviewRefsTruncatedRenderConsumesCutNumber` pass. Real Chromium: the first snapshot's `Save` ref fails `element_not_found` for `click` and `wait_for` while the button is on the page; the second snapshot continues the numbering. Reviewer snapshots at shifts 0, 7, 23 and 41 are `truncated`, show only `[redacted]` where the tokens were, and parse with the app schema. |
| REQ-52 | implemented | `action_elements.go` (`interactable`, `lookup`), `runtime_functions.go` | Stale refs from an earlier snapshot fail `element_not_found` for `click`, `type` and `select` without dispatching input (`TestRefsFromAnEarlierSnapshotFailElementNotFound` asserts no `Input.dispatchMouseEvent`). Reviewer `select` with the value `a"]);x` completes; a click below the fold scrolls and completes. |
| REQ-53 | implemented | `action_navigation.go` `waitFor` | `wait_for {ref}` checks `session.refs` under the session lock first and fails `element_not_found` for a stale or unknown ref, then polls `lookup`. The text-injection probe fails `action_timeout` cleanly. |
| REQ-54 | implemented | `action_screenshot.go` | S5-F2 fixed. Viewport clips use `cssVisualViewport.pageX/pageY`; full page starts at 0,0 with `captureBeyondViewport`. Real Chromium: after scrolling to `Deep`, the viewport screenshot is 1280 × 800 with a blue centre (`TestRealChromiumViewportScreenshotShowsTheScrolledViewport`, reviewer probe, first reviewer's probe). With `max_screenshot_bytes` 60000 and a noise canvas, the full page falls back to 320 × 200 at the scrolled offset (blue centre). |
| REQ-55 | implemented | `action_logs.go`, `observations.go`, `network_error_code.go` | Note 1: console counts text bytes only, matching `assistant-browser-console.schema.ts`; network counts host plus path, matching `assistant-browser-network-errors.schema.ts`. Note 2: `ERR_TIMED_OUT` and `ERR_CONNECTION_TIMED_OUT` map to `timeout`, which is in the app enum. Reviewer console and network events parse with the app schema. |
| REQ-56 | implemented | `action_run.go`, `session_action.go`, `captured_text.go` | D-09 now holds at the capture boundary: a cut capture goes through `Result.PrefixSection`, an uncut one through `Section`, then truncation to the limit. One action at a time per session (`s.running`, `ErrSessionBusy`). All 19 reviewer events from real Chromium parse with the app schema. |
| REQ-57 | implemented | `internal/browsermask/prefix_section.go`, `origin_mapped_text.go`, `literal_matcher.go` | S5-F1 fixed. First reviewer's probe rerun: 0 leaking cases out of 1960 across 0 to 3 encodings (was up to 41 of 49 token characters); a plain repeated token gives only `[redacted]`. Reviewer real-Chromium probe at shifts 0, 7, 23, 41 across title, snapshot, console, `console.error` (percent-encoded) and a double-encoded long path: no `tok_` or `ok_sen` in any decoded event. Masking oracle probe: see S5-F1 below. |

S5-F1 (fixed). `PrefixSection` holds back, per decoding level, from the earliest start of any unfinished literal match (automaton depth over the certain bytes) and from a pending `%` or `\` escape within the last 11 bytes, and cuts the origin-mapped masked output before that point, never mid-rune. By induction over the levels the result is a prefix of `Section` of the full text, so no part of a value can appear that the full mask would redact. The `secretPattern` path uses the same origin map. It is linear: one automaton pass per level plus the mapped redaction. It fails closed on the budget and on a decode error. The held-back tail is a side effect by design: a capture cut inside a partial match loses at most that partial match, and the output is still truncated to the limit afterwards. Reviewer oracle probe (`TestReReviewPrefixSectionIsAPrefixOfTheFullMask`, every rune-boundary cut of 600 random texts up to 1200 bytes across 10 value sets with percent, JSON and plus/backslash encodings, asserting `PrefixSection(text[:cut])` is valid UTF-8 and a prefix of `Section(text)`): not completed. The first attempt, on texts of up to about 23 KB, ran into the 10 minute `go test` timeout while still in the loop over every cut; that cost comes from the probe itself, which does one full mask per cut, not from `PrefixSection`. The rerun capped at 1200 bytes then waited more than an hour behind another session's heavy run and was withdrawn without bypassing the lock. This probe adds evidence and is not required. The verdict rests on the source argument above, the first reviewer's probe (0 leaks), and the real-Chromium probe.

S5-F2 (fixed). See REQ-54.

Notes 1 and 2 (fixed). See REQ-55.

OQ-S5-1 planner correction (reviewed, accepted):

- Matches app REQ-19 (`docs/development/org-assistants-runner-browser.md`: a stale ref fails `element_not_found`) and keeps the `^e[0-9]{1,6}$` pattern.
- Counter: `snapshot()` reads `lastRef` under `s.mu`, renders outside it, and stores `refs` and `lastRef` together under `s.mu`. The unlocked window is safe because actions in a session are serialized by `s.running` (a second action gets `ErrSessionBusy`) and nothing else writes `lastRef`.
- Failed snapshot: when `Accessibility.getFullAXTree` fails the action returns `page_crashed` before touching the session, so the registry and counter stay as they were and the previous snapshot's refs still resolve (reviewer probe: `lastRef` 6 and 6 refs after the failure, `click e3` completes, the next snapshot starts at `e7`). A failed snapshot is not a snapshot, so this is consistent with "only the latest snapshot's refs resolve".
- Truncated snapshot: the number of the line cut at the capture bound is consumed but not registered (reviewer probe: from 10, `e11` and `e12` registered, `e13` consumed, the next render starts at `e14`). Lines inside the 16 KiB capture margin that the final truncation drops stay registered but are never shown; harmless, since a model cannot name them.
- Wrap: `nextRef` returns 1 after `maxSnapshotRefs` (999999). `TestSnapshotRefNumbersWrapAfterTheLargestRef` covers `e999998`, `e999999`, `e1`, and `e1000000` failing `element_not_found`. A collision needs a ref about a million numbers old; acceptable.
- One registry for every ref path: `click`, `type` and `select` via `interactable` and `lookup`; `wait_for {ref}` via `s.refs`, then `lookup`. No other reader.

Non-blocking, unchanged from the first review: a deadline result on a hung page arrives about 2 s late (title `Runtime.evaluate` timeout; reviewer probe 2.02 s), and the 500 ms post-click window.

Checks (8 December 2026; every heavy run went through `~/.local/bin/heavy`; the lock was held by other sessions for long periods and was waited for, never bypassed):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `heavy go test -count=1 -race ./api/runner/v1/... ./internal/browsermask/... ./internal/cdp/... ./internal/assistantbrowser/... ./internal/daemon/...`: all ok (before the OQ-S5-1 correction; the correction only touches `internal/assistantbrowser`).
- After the correction: `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race -overlay <reviewer probes> -v ./internal/assistantbrowser/`: ok (110.8 s), 0 failures. This run covers the whole package race suite, `action_refs_test.go`, all 5 `Real` tests, the reviewer probes and the first reviewer's probe.
- App schema: 19 of 19 reviewer real-Chromium events parse with `node_modules/.bin/tsx --tsconfig tsconfig.json` from the app directory.
- `sh scripts/check.sh format names vet vuln sec`: exit 0, 0 reachable vulnerabilities.

S5 status: done

### S6 implementation

S6 status: review_ready

8 December 2026, `develop-implementer`, Opus 5.5. Not committed, not tagged, not pushed. Before REQ-67 was built, the app was checked for an explicit exception for local or private preview hosts. None was found. A local V-LIVE edge host that resolves to loopback or private addresses is now refused by the proxy (`blocked_by_policy`).

| REQ | Status | Tests | Evidence |
| --- | --- | --- | --- |
| REQ-60 | implemented | `action_sign_in_test.go` (`TestSignInFillsTheCheckedFieldsAndSubmits`, `TestSignInWithoutUsernameOrSubmitFillsOnlyThePassword`, `TestSignInRefusesFieldsItCannotTrustAndFillsNothing`, `TestSignInFailsWhenTheFieldLosesFocusBeforeTheFill`), `TestSignInWithoutACredentialFillsNothing`, real `TestRealChromiumSignInFillsSubmitsAndMasksTheCredential` | `action_sign_in.go`. The main frame origin must equal the navigation origin. Each ref is checked by `signInFieldFunction` (tag, type, visible, enabled, same-origin document). Every refusal case answers `sign_in_field_invalid` and fills nothing: wrong origin, a `type=text` password ref, hidden, disabled, cross-origin frame, a `textarea` username ref. The fill is focus, then clear, then `Input.insertText`. After focus, `activeElementFunction` confirms that the checked element holds focus, and if it does not, nothing is inserted. With `submit`, the action sends Enter in the password field and waits as a click does. The outcome is `completed`. Real Chromium: a textarea username and an email password are both refused and nothing reaches the server; a correct `sign_in` lands on `/welcome/`, and the server got both values. |
| REQ-61 | implemented | `TestMaskerWithBytesMasksLikeWithAndKeepsNoReferenceToTheBuffers`, `TestMaskerWithBytesRefusesValuesItCannotMask`, `secret_text_test.go`, REQ-63 tests | Corrected in S6 repair 1 (S6-N2): the credential decodes into the v1 `string` fields of `v1.AssistantBrowserSignInCredential` (`api/runner/v1/assistant_browser_sign_in.go`), not into `SecretText`. That is the limit accepted under Q-S3-2. `sign_in` takes the pointer off the operation, copies the two values into `[]byte` buffers, and clears those buffers with a deferred `clear` when it returns. `secretText` is only the `Input.insertText` parameter type (`String`, `GoString` and `Format` print `[redacted]`). `browsermask.Masker.WithBytes` (Q-S3-2) adds the values to the masker before the fill; the masker converts them to `string` and keeps those forms for the session. The session swaps in the new immutable masker under `s.mu`. Known limit, documented in `docs/security.md`: the decoded strings, the masker's string forms and `encoding/json` copies may stay in memory until garbage collection. |
| REQ-62 | implemented | `TestSignInMasksTheCredentialInEveryLaterReport` | The fake page echoes both values in title, path, snapshot (input value), console text and path, and network host and path. The `sign_in` result and every later result are masked: snapshot, console, network_errors, wait_for, screenshot, click, type (with the password as the text), select and open (`/echo/<user>?p=<pass>`). |
| REQ-63 | implemented | `TestAPanickingActionReportsPageCrashedWithoutItsMessage`, `TestSignInMasksTheCredentialInEveryLaterReport`, daemon `TestAssistantBrowserReadyRunnerKeepsSentinelsOutOfTheJournalWALLogsAndSupportBundle`, real `TestRealChromiumSignInFillsSubmitsAndMasksTheCredential` | This is a composition of three layers. Package level, fake CDP: events and debug logs, plus a forced panic in the action goroutine. `executeGuarded` recovers, logs ids only and answers `failed` `page_crashed`. The panic value (`Pan1cSentinel-7f3a`) is in no log or event, and the next action is still accepted. Daemon level, with a fake session manager that records the credential: open, `sign_in`, `type` and a re-sent open with sentinels and the token. No sentinel and no token appear in the live state directory (including the `-wal` file), the closed journal, the debug logs or the support bundle. Real Chromium: the page reflects the credentials into its title, URL path (with `\`), query, `console.log(JSON.stringify(body))`, a failing fetch URL and an input value. No raw, query-escaped, path-escaped, HTML-escaped, JSON-escaped or base64 form appears in any event or debug log line. |
| REQ-64 | implemented | `TestAssistantBrowserFieldsFollowTheReadinessGate`, `TestCollectAdvertisesTheAssistantBrowserOnlyWhenReady`, `probe_test.go`, daemon `TestAssistantBrowserIsAdvertisedOnlyAfterASuccessfulProbe`, `TestAssistantBrowserOpenIsRefusedWhileTheProbeFails`, `TestReloadProbesTheAssistantBrowserAgainBeforePublishing`, `doctor/assistant_browser_test.go` | `assistantbrowser.Probe` launches with the sandbox on, reads `Browser.getVersion`, closes the browser and removes the profile. Its proxy refuses every destination. The daemon keeps `assistantBrowserReady` (atomic). It is set at start and set again by each configuration reload before the manifest is published. The three manifest fields are set only when the browser is enabled, the OS is Linux, the path is valid and the probe has passed. `open` is refused while the probe fails. The `doctor` `assistant-browser` check runs the same probe and names the failing step without printing paths; a fake binary test runs the real probe code. |
| REQ-65 | implemented | `TestSourceVersionIsTheDeclaredReleaseVersion` | `packaging/release-version` and `internal/daemon.Version` are `0.5.4`. Also updated: `CHANGELOG.md` (`v0.5.4`), `config.example.yaml` (commented `assistant_browser` block), `docs/configuration.md`, `docs/security.md` ("Preview blueprint drafts", "Assistant browser" with known limits), `docs/operations.md` (install, enable, doctor, log lines), and the new `docs/development/release-0.5.4.md`. |
| REQ-66 | implemented | `real_chromium_test.go`, `real_chromium_actions_test.go`, `real_chromium_sign_in_test.go` | The tests are gated on `MELTORA_RUNNER_REAL_CHROMIUM` and use local `httptest` TLS servers only. With REQ-67, they reach the loopback server through a scripted public mapping in the test seam. Results are under Verification below. |
| REQ-67 | implemented | `proxy_address_test.go`, `proxy_test.go` (`TestProxyRefusesAllowedHostsThatResolveToNonPublicAddresses`, `TestProxyRefusesTheWholeRequestWhenAnyResolvedAddressIsNotPublic`, `TestProxyDialsTheVerifiedPublicAddressNotTheHostname`, `TestProxyTriesEachVerifiedAddressInOrder`, `TestProxyCannotBeRedirectedByARebindingResolver`, `TestProxyAnswersBadGatewayWhenTheHostDoesNotResolve`, `TestProductionProxyNetworkHasNoTestSeams`, `TestPublicAddressRefusesSpecialUseRanges` (repair 1)), daemon `TestProductionAssistantBrowserHasNoLaunchSeam` (renamed in repair 1) | `proxy_target.go` resolves once. A single non-public answer refuses the whole request: 403, `blocked_by_policy`, logged by session id. Then only the verified IP literals are dialled, in order. `proxy_address.go` refuses these classes: loopback, private (including `fc00::/7`), link-local (including `169.254.169.254` and `fe80::/10`), site-local `fec0::/10`, CGNAT, `0.0.0.0/8`, `240.0.0.0/4` (which includes broadcast), multicast, unspecified, and local-use NAT64 `64:ff9b:1::/48`; since repair 1 (S6-N4) also `192.0.0.0/24`, `198.18.0.0/15`, `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `2001:db8::/32`, `100::/64` and Teredo `2001::/32`. The IPv4 inside an IPv4-mapped, IPv4-compatible, NAT64 `64:ff9b::/96` or 6to4 address is unwrapped and checked by the same rules. Corrected in S6 repair 1 (S6-F1): as first implemented, the seam was exported (`Config.Network ProxyNetwork`, `ProxyNetwork`, `ResolveFunc`, `DialFunc`, `StartProxy`), contrary to what this row said. It is now the unexported `Config.network proxyNetwork` field with unexported `proxyNetwork`, `resolveFunc`, `dialFunc` and `startProxy`; only in-package `_test.go` files set it, and production always uses the system resolver and dialer. |

Red and green:

- `WithBytes` and `SecretText` were written test-first. They first failed `go vet` on undefined symbols.
- The two guard tests were red before the fix:
  - `TestTheDeadlineDuringStartReportsClosedPromptly` failed with "no 1 state events within 2s", because `start` ignored `deadline_at`;
  - `TestAPanickingActionReportsPageCrashedWithoutItsMessage` crashed the test binary, and its output contained the sentinel.
- `start` now watches the deadline and the close signal, and an action panic is recovered. Both tests are green.
- The first real `sign_in` run failed: the action completed on `/` with the title "Sign in". The test page had two text-like fields and no submit button, so HTML implicit submission did not happen. This was a test page defect, and adding a submit button fixed it. The runner sends Enter and does not judge whether the login worked (REQ-60).
- The red runs of the proxy, probe, capability, readiness and doctor tests are not recorded separately here; only their green runs are. The extended REQ-62 coverage, the daemon sentinel test and the real sign-in test were added after `sign_in` worked.

Changed paths:

- New:
  - `internal/assistantbrowser/`: `action_sign_in.go`, `secret_text.go`, `probe.go`, `proxy_address.go`, `proxy_target.go`;
  - tests in `internal/assistantbrowser/`: `action_sign_in_test.go`, `secret_text_test.go`, `probe_test.go`, `proxy_address_test.go`, `session_guard_test.go`, `real_chromium_sign_in_test.go`;
  - `internal/browsermask/masker_bytes_test.go`;
  - `internal/capability/assistant_browser.go` and its test;
  - `internal/daemon/assistant_browser_readiness.go` and its test, `internal/daemon/assistant_browser_sentinel_test.go`;
  - `internal/doctor/assistant_browser.go` and its test;
  - `docs/development/release-0.5.4.md`.
- Edited:
  - `internal/assistantbrowser/`: `action_elements.go`, `action_run.go`, `manager.go`, `proxy.go`, `runtime_functions.go`, `session.go`, `session_action.go`, `session_start.go`; tests `action_envelope_test.go`, `proxy_test.go`, `real_chromium_test.go`;
  - `internal/browsermask/masker.go`, `internal/capability/capability.go`;
  - `internal/daemon/`: `assistant_browser_session.go`, `configuration_reload.go`, `daemon.go`, and the test `assistant_browser_session_test.go`;
  - `internal/doctor/doctor.go`, `internal/doctor/setup.go`, `cmd/meltora-runner/doctor_command.go`;
  - `packaging/release-version`, `CHANGELOG.md`, `config.example.yaml`, `docs/configuration.md`, `docs/security.md`, `docs/operations.md`, and this record.

Decisions:

- **Configuration reload.** The browser's local options are fixed when the runner starts. A reload only runs the probe again and updates the readiness gate. The manager is not rebuilt. Older runners refuse the new local keys because `KnownFields` is strict, which `release-0.5.4.md` states.
- **The REQ-63 proof is a composition.** No single test drives a real browser through the daemon journal. Events, logs and the panic are proved with fake CDP. The journal, the WAL and the support bundle are proved with a daemon-level fake session manager. Events and logs are proved again with real Chromium.
- **`hasFocus()` removed from `activeElementFunction`.** Headless and background windows report `document.hasFocus() === false` even when the element is the active element, so typing would fail. The check is now `ownerDocument.activeElement === this` (replaced in S6 repair 1 by `getRootNode().activeElement === this`, see S6-N3).
- **A deadline during start reports `closed`.** If the deadline passes during start, the session reports `closed` and kills the browser. If it passes just as start succeeds, the session reports one `closed` and no `ready`.
- **An action panic reports `page_crashed`.** It logs ids only, and the session stays usable.
- **Documented limits**, not changed, per the coordinator, in `docs/security.md` "Known limits":
  - requests that only the proxy refuses are not reported;
  - the deadline result arrives about 2 s late on a hung page;
  - the 500 ms wait after a click or submit;
  - refs wrap after `e999999`;
  - Linux only;
  - non-public addresses are refused;
  - screenshots are not masked;
  - `encoding/json` copies may remain until garbage collection.

Candidate coverage, for the reviewer (statement coverage, `-race -cover`, fake CDP, the real tests skip): api/runner/v1 90.7%, browsermask 99.2%, cdp 93.1%, assistantbrowser 85.7% (S5: 83.9%), config 93.7%, remoteconfig 93.4%, daemon 88.0%, capability 93.2%, cmd/meltora-runner 82.0%, doctor 92.3%. Every package is at or above 80%. Paths with no dedicated test, worth probing:

- `sign_in` when the frame navigates between the field check and the fill;
- a configuration reload whose probe fails while a session is already open;
- an AAAA-only resolution where every answer is a NAT64-wrapped public IPv4.

Verification on 8 December 2026. Every heavy run went through `~/.local/bin/heavy`; the lock was waited for and never bypassed.

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `heavy go test -count=1 -race -cover ./api/runner/v1/... ./internal/browsermask/... ./internal/cdp/... ./internal/assistantbrowser/... ./internal/config/... ./internal/remoteconfig/... ./internal/daemon/... ./internal/capability/... ./cmd/meltora-runner/... ./internal/doctor/...`: all ok (assistantbrowser 77.8 s, daemon 285.9 s). Coverage is listed above.
- `heavy go test -count=1 -race -run 'AssistantBrowser|SourceVersion' ./internal/daemon/`: ok. This includes `TestSourceVersionIsTheDeclaredReleaseVersion` (0.5.4) and the sentinel test.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race -v -run Real ./internal/assistantbrowser/`: 6 of 6 pass on Google Chrome 153.0.8010.36 (engine 153.0.8010.36), 8.5 s in total:
  - `TestRealChromiumActions`: 2.40 s;
  - viewport screenshot: 2.07 s;
  - sign-in: 1.10 s, and `sign_in` itself took 26 ms;
  - isolation: 0.68 s;
  - auth without redirect: 0.62 s;
  - unreachable edge: 0.62 s.
- `sh scripts/check.sh format names vet vuln sec`: exit 0. govulncheck: 0 vulnerabilities reachable from the code. gosec: clean.

S6 open questions: none blocking. For review: the daemon-level REQ-63 test uses a fake session manager (see Decisions).

### S6 review

8 December 2026, fresh `develop-reviewer`, Opus 5.5. Scope: the uncommitted S6 tree on `e810c22` (`git diff e810c22` plus the untracked files), REQ-60 to REQ-67, the master's scope items for S6 and regressions in S1 to S5. Judged from the contract, the app record (`app/.worktrees/gitlab-integration` at `63e0d0baa`, read only; "16-R handoff" `sign_in` rule, D-30, D-31), the source and reviewer probes, not from the implementer's summary. Reviewer probes lived only in the session scratchpad and ran with `go test -overlay`; no source file was changed.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-60 | implemented | `internal/assistantbrowser/action_sign_in.go` (`signIn`, `checkSignInField`, `fillSignInField`, `pressEnter`), `runtime_functions.go` (`signInFieldFunction`, `activeElementFunction`), `action_run.go:95`, `manager.go:160` (the S5 `sign_in` refusal removed) | Origin check `policy.DocumentAllowed(currentURL)` is the app's "current page origin equals the navigation origin". Both refs are checked before any fill (tag `input` in the XHTML namespace, `type` attribute and IDL type, size, `visibility`, `display`, `:disabled`, `readOnly`, frame chain to `top` with the same origin, cross-origin access caught). Fill is `DOM.focus`, focus check, clear, `Input.insertText`; Enter in the password field and the click settle when `submit`; outcome `completed`. `TestSignInRefusesFieldsItCannotTrustAndFillsNothing` (16 cases incl. wrong origin, `type=text` password, hidden, disabled, read-only, `textarea` username, cross-origin frame) asserts no focus, clear, insert or key event. Real Chromium (`TestRealChromiumSignInFillsSubmitsAndMasksTheCredential`): textarea username and email-as-password refused with nothing posted; the real sign-in posts both values and lands on `/welcome/`. See note S6-N3 for shadow-DOM fields. |
| REQ-61 | implemented | `action_sign_in.go:22-31` (credential pointer dropped from the run, `[]byte` copies, deferred `clear`), `secret_text.go` (`secretText` marshals for CDP, prints `[redacted]` through `fmt` and `slog`), `internal/browsermask/masker.go` `WithBytes` | Masker extended under `s.mu` before any fill (`addSecrets`). No ack, event, log or error path carries the value (REQ-63 evidence). The decoded credential is still the S2 `v1.AssistantBrowserSignInCredential` with `string` fields (`api/runner/v1/assistant_browser_sign_in.go:5-8`), held by the operation until `runAction` returns, and `WithBytes` converts to `string` for the masker, which keeps it for the session as Q-S3-2 foresaw. This sits inside the contract's stated known limit; the implementation record's wording is corrected by S6-N2. |
| REQ-62 | implemented | `session.go` masker swap, S5 `Result.Section` and `PrefixSection` wiring | `TestSignInMasksTheCredentialInEveryLaterReport`: title, path (path- and query-escaped), snapshot input value (raw and query-escaped), console JSON body and exception text, network error path, and the `sign_in` result itself, then snapshot, console, network_errors, wait_for, screenshot, click, type, select and open; events and debug logs carry no fragment. The form coverage of the masker itself is S3's transcribed app tests. |
| REQ-63 | implemented (composition accepted) | `session_action.go` `executeGuarded`, daemon `assistant_browser_sentinel_test.go`, `daemon.go:867-894` | See "REQ-63 judgment" below. Panic: `TestAPanickingActionReportsPageCrashedWithoutItsMessage` recovers, logs ids only, answers a valid `page_crashed`, keeps the session usable. Daemon: journal, `-wal`, closed state, debug logs and support bundle free of token, username, password and typed text. Real Chromium: no raw, query, path, HTML, JSON or base64 form in events or debug logs. |
| REQ-64 | implemented | `internal/assistantbrowser/probe.go`, `internal/daemon/assistant_browser_readiness.go`, `daemon.go:484,746-748`, `configuration_reload.go:206`, `assistant_browser_session.go:78-80`, `internal/capability/assistant_browser.go`, `internal/doctor/assistant_browser.go` | Fields only when enabled (manager non-nil), probe passed (launch with sandbox, `Browser.getVersion`, close, profile removed; its proxy has an empty policy), Linux and `max_sessions` 1 to 4 (default 1 in `internal/config/assistant_browser.go`). Probe runs in `newDaemon` and after each applied reload, before `publishCapability`. `open` refused `unsupported_command` while not ready. Doctor names only the step. Reload ruling: see "REQ-64 reload" below. |
| REQ-65 | implemented | `packaging/release-version` `0.5.4`, `internal/daemon/daemon.go:46`, `CHANGELOG.md` `## v0.5.4` above `## Unreleased / v0.5.3` (D-15), `config.example.yaml`, `docs/configuration.md` (`preview_blueprint_draft` from S1 at line 881, new "Assistant browser"), `docs/security.md`, `docs/operations.md`, `docs/development/release-0.5.4.md` | `release-0.5.4.md` has the `release-0.4.4.md` sections (Compatibility, Release notes, Tests, Operator guidance, Known issues). No `v0.5.3` or `v0.5.4` tag exists; branch is 5 commits ahead of `origin/main` and not pushed. |
| REQ-66 | implemented | `real_chromium_test.go`, `real_chromium_actions_test.go`, `real_chromium_sign_in_test.go` | Gated on `MELTORA_RUNNER_REAL_CHROMIUM`; local TLS `httptest` servers reached through a scripted public mapping and an SPKI pin; reviewer run under "Checks". |
| REQ-67 | implemented (master item "unexported seam" not met, S6-F1) | `proxy_target.go` (`verifiedTargets`, `connect`), `proxy_address.go` (`publicAddress`), `proxy.go:120-130` | One resolution; any non-public answer refuses the whole request with 403 and the `blocked_by_policy` refusal path (session id only); only verified IP literals are dialled, in order. Reviewer probe `TestReviewerS6PublicAddressClasses`: 47 addresses refused, including `169.254.169.254`, `100.64.0.1`, `fd00:ec2::254`, `fe80::1%eth0`, `255.255.255.255`, `::ffff:169.254.169.254`, `::127.0.0.1`, `::ffff:0:127.0.0.1`, `64:ff9b::a9fe:a9fe`, `64:ff9b:1::8.8.8.8`, `2002:a9fe:a9fe::1`. `TestReviewerS6ProxyEdgeCases`: public plus `::ffff:10.0.0.1` answer 403, public plus NAT64 metadata answer 403, port 8443 403, IP literals `127.0.0.1` and `[::1]` 403 (host rule), zero dials. `TestReviewerS6EmptyAnswerDoesNotDial`: empty answer is 502 and never dials. |

Master scope items:

| Item | Verdict | Evidence |
| --- | --- | --- |
| 1 credential only as call arguments; sentinel proof | met | `Input.insertText` params only (`secretText`); REQ-61, REQ-63. |
| 2 `[]byte` `With` variant | met | `Masker.WithBytes`, `masker_bytes_test.go`; refuses values over `MaxValueBytes`. |
| 3 advertising gate, default off, doctor | met | REQ-64. |
| 4 reload rebuilds the manager | not required by REQ-64 as written; accepted | See "REQ-64 reload". |
| 5 `deadline_at` during start | met | `session_start.go` `start(deadline)`, `session.go:142-154`; `TestTheDeadlineDuringStartReportsClosedPromptly`, `TestTheDeadlineAtTheEndOfStartReportsOneClosed` (exactly one `closed`). |
| 6 proxy resolves, refuses classes incl. mapped forms, any-refused refuses all, dials verified IP, logs by id | met | REQ-67 probes. |
| 6 seam unexported, tests only, no production exception | partly met | No production flag or option, and `TestProductionAssistantBrowserHasNoNetworkSeam` guards the daemon, but the seam is exported: `Config.Network ProxyNetwork`, `ProxyNetwork`, `ResolveFunc` (`manager.go:48`, `proxy_target.go:15-20`). S6-F1. |
| 7 `activeElementFunction` | accepted with note | `ownerDocument.activeElement === this` after `DOM.focus` cannot route text to a cross-origin document (frame chain checked; cross-origin documents cannot load under REQ-42). S6-N3. |
| 8 docs, version, CHANGELOG, no tag or push | met | REQ-65. |
| 9 S1 to S5 regressions | no regression found | Reviewer race run below (refs, `PrefixSection` masking, close, deadline, crash, close during start). |

REQ-63 judgment. The contract asks for one end-to-end test; the implementation proves it in three layers. The composition is sufficient for the current code, because the only path from the browser manager to durable state is `Config.Emit` → `emitAssistantBrowserEvent` → `sendEventWithID`, which journals `json.Marshal` of the emitted payload unchanged (`daemon.go:874-884`), and the emitted payloads are proved masked with fake CDP and real Chromium; command receipts hold only routing fields (S2, re-checked by the daemon sentinel test with the WAL); logs are checked at both layers. The residual gap is that no test runs a real `Manager` inside the daemon, so a future change in that seam (for example logging a validation error with the event) would not be caught. Recorded as S6-N1, not blocking.

REQ-64 reload. REQ-64 requires the probe "at start and at configuration reload", which the code does. It does not require rebuilding the manager, and a rebuild would change nothing: the reload is a remote delivery reload, and `remoteconfig.Reloader` keeps the `Local` block it was built with (`internal/remoteconfig/reload.go:30,38-40,75`), so `assistant_browser.*` cannot change without a restart. `docs/configuration.md` says "Changing the block itself needs a restart." Accepted.

Findings:

- **S6-F1 (blocking; master scope item 6).** Evidence: `internal/assistantbrowser/manager.go:48` `Network ProxyNetwork` is an exported field of the exported `Config`, and `ProxyNetwork` and `ResolveFunc` are exported (`proxy_target.go:15-20`). Any package in the module can install a resolver or dialer that reaches loopback or private targets; only a daemon test notices. The S6 implementation table says the seam "is unexported", which is not true. Required correction: make the seam unreachable outside `internal/assistantbrowser` (for example an unexported `network proxyNetwork` field on `Config` set only by in-package tests, with unexported types), keep `StartProxy`'s production default the system resolver and dialer, and correct the record. Verification: `go doc ./internal/assistantbrowser Config` shows no network seam; `grep -rn 'Resolve\|proxyNetwork' internal --include='*.go'` outside `internal/assistantbrowser` finds nothing; the proxy and real-Chromium tests still pass through `heavy`.
- **S6-N1 (non-blocking).** No single daemon-level test drives a real `Manager` with reflected credentials through the journal and WAL. Suggested follow-up: one daemon test that builds `assistantBrowserManagerConfig`, runs the real-Chromium login page (gated like REQ-66) and scans the state directory, logs and support bundle.
- **S6-N2 (non-blocking, record accuracy).** The S6 REQ-61 row says the credential values "decode into `SecretText`". They decode into the `string` fields of `v1.AssistantBrowserSignInCredential`; `secretText` is only the CDP parameter type, and `WithBytes` converts back to `string`. Correct the row.
- **S6-N3 (non-blocking).** `activeElementFunction` compares `ownerDocument.activeElement`, which is retargeted to the shadow host for a field inside a shadow root, so `sign_in` on a web-component login form always fails `sign_in_field_invalid` (safe direction). The focus check also runs before `clearFunction`, whose `input` event lets page script move focus before `Input.insertText`; the text can then reach another element of the same page or a `data:`/`blob:` frame that the page itself created, never a different network origin. A fill-time failure after the username was inserted leaves the username filled. Suggested: compare `this.getRootNode().activeElement`, and check focus again after the clear.
- **S6-N4 (non-blocking).** `publicAddress` accepts special-use ranges outside the contract list: `192.0.0.0/24`, `198.18.0.0/15`, the TEST-NETs, `2001:db8::/32`, `100::/64` and Teredo `2001::/32` (whose embedded IPv4 is not unwrapped). Consider refusing them.

Checks (8 December 2026; heavy runs only through `~/.local/bin/heavy`, the lock was waited for and never bypassed):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec`: exit 0, 0 reachable vulnerabilities, gosec clean.
- Reviewer probes: `go test -count=1 -overlay <scratchpad overlay> -run TestReviewerS6 ./internal/assistantbrowser/`: 3 of 3 pass.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race ./internal/assistantbrowser/... ./internal/browsermask/... ./internal/capability/... ./internal/doctor/... ./internal/daemon/... ./cmd/meltora-runner/...`: all ok (assistantbrowser 83.8 s including the real-Chromium tests, browsermask 7.2 s, capability 1.7 s, doctor 1.2 s, daemon 279.0 s, cmd/meltora-runner 8.1 s). The run waited for another session's heavy lock and did not bypass it.

S6 status: changes_requested

### S6 repair 1

8 December 2026, `develop-implementer`, Opus 5.5, one directed repair pass on the uncommitted S6 tree on `e810c22`. Not committed, not tagged, not pushed. Scope: S6-F1, S6-N1 to S6-N4 only.

| Finding | Change | Where |
| --- | --- | --- |
| S6-F1 (blocking) | The proxy network seam is unexported. `Config.Network ProxyNetwork` is now the unexported field `Config.network proxyNetwork`. `ProxyNetwork`, `ResolveFunc`, `DialFunc` and `StartProxy` are now `proxyNetwork` (fields `resolve`, `dial`), `resolveFunc`, `dialFunc` and `startProxy`. Production code never sets the field, so `startProxy` always applies `withDefaults` (the system resolver and a `net.Dialer`). The probe passes `proxyNetwork{}`. Only in-package `_test.go` files set it (`scriptedNetwork.seam()`, `realManager`). The daemon test can no longer see the field: it is renamed `TestProductionAssistantBrowserHasNoLaunchSeam` and checks only `Launch`. Coverage of the production default stays in the package (`TestProductionProxyNetworkHasNoTestSeams`). No exported setter, option or build tag was added. | `manager.go:56`, `proxy_target.go:15-32,57,63`, `proxy.go:28,33,42`, `probe.go:59`, `session_start.go:47`; tests `proxy_address_test.go:75-82,220-229`, `proxy_test.go:61`, `real_chromium_test.go:145`, `internal/daemon/assistant_browser_readiness_test.go:121-127` |
| S6-N1 (record only) | No daemon-level test runs a real `Manager` with real Chromium through the journal, WAL, logs and support bundle. REQ-63 stays a three-layer composition (fake CDP, daemon fake session manager, real Chromium at package level). Not built, as directed; carried as a follow-up. | this record |
| S6-N2 (record) | The REQ-61 row in "S6 implementation" is corrected. The credential decodes into the v1 `string` fields, not into `SecretText`, which is the limit accepted under Q-S3-2. `docs/security.md` "Secret handling" now says the same: the decoded strings and the masker's string forms may stay in memory until garbage collection. | REQ-61 row; `docs/security.md` |
| S6-N3 | The focus check is now `this.getRootNode().activeElement===this`, so fields inside a shadow root work. `fillSignInField` checks focus after `DOM.focus` and again after `clearFunction`, immediately before `Input.insertText`. If focus moved, it answers `sign_in_field_invalid` and inserts nothing. Cheap extra: if a later fill fails after the username was inserted, `clearSignInFields` runs `clearFunction` on the fields already filled. | `runtime_functions.go:36`, `action_sign_in.go:49-54,100-127` |
| S6-N4 | `publicAddress` now also refuses `192.0.0.0/24`, `198.18.0.0/15`, `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `2001:db8::/32`, `100::/64` and Teredo `2001::/32`. `240.0.0.0/4` was already refused and stays. Teredo is matched as a prefix before any embedded-IPv4 unwrapping, so it is refused outright. Proxy test fixtures that used TEST-NET-3 (`203.0.113.x`) and `2001:db8::10` as "public" now use `93.184.216.x` and `2606:4700::10`. The dialler is scripted, so nothing is contacted. | `proxy_address.go:5-19`; `proxy_address_test.go:124-209,232`, `proxy_test.go:78` |

Red and green:

- **S6-N4.** I added `TestPublicAddressRefusesSpecialUseRanges` first: one table case per range, with addresses at the start and end of each range and IPv4-mapped forms. It failed on `192.0.0.0`, `198.18.0.0`, `192.0.2.0`, `198.51.100.0`, `203.0.113.0`, `2001:db8::`, `100::` and `2001::`, all `accepted`. Its `240.0.0.0/4` case passed, because that range was already refused. After the prefixes were added, six existing proxy tests failed with 403, because their fixtures used TEST-NET-3 addresses as public ones. I moved those fixtures to public addresses. `TestPublicAddress*` and `TestProxy*` then passed, 15 of 15. `TestPublicAddressAcceptsTheNeighboursOfTheSpecialUseRanges` guards the range edges.
- **S6-N3.**
  - I wrote the tests first: `TestSignInInsertsNothingWhenTheClearHandlerMovesFocus` (the username's clear moves focus) and `TestSignInClearsTheFilledUsernameWhenThePasswordFillFails` (the password's clear moves focus). The fake page reports lost focus once `clearFunction` has run on a field marked `clearMovesFocus`.
  - Both failed: `sign_in` returned `completed` and the text was inserted.
  - After the fix, all 8 `TestSignIn*` tests pass.
  - The first test asserts no `Input.insertText` and no key event.
  - The second test asserts that only the username was inserted and that the username was cleared twice: once before its fill and once after the failed password fill.
- **Shadow DOM, real Chromium.** `TestRealChromiumSignInFillsFieldsInsideAShadowRoot` fills an email and password field inside an open shadow root and submits; it expects `/welcome/` and both values posted. Red run with the old `ownerDocument` check restored through a scratchpad `-overlay`: `sign_in -> failed sign_in_field_invalid`, `--- FAIL: TestRealChromiumSignInFillsFieldsInsideAShadowRoot (0.85s)`. Green with the new check: see Checks.
- **S6-F1.** This is a refactor with no behaviour change. The proof is structural (below).

Checks (heavy runs only through `~/.local/bin/heavy`; the lock was waited for and never bypassed):

- `go doc ./internal/assistantbrowser Config`: fields `ChromiumPath`, `MaxSessions`, `ProfileRoot`, `TempRoot`, `Launch`, `Clock`, `Emit`, `Logger`, `ExecuteAction`, `ExtraArgs`, `OpenTimeout`, `CloseGrace`, `CloseLimit`, then "Has unexported fields". There is no network seam. `go doc -all` lists no `ProxyNetwork`, `ResolveFunc`, `DialFunc` or `StartProxy`.
- `grep -rln 'proxyNetwork\|ProxyNetwork\|StartProxy\|assistantbrowser\.ResolveFunc\|assistantbrowser\.DialFunc\|\.Network\.Resolve\|\.Network\.Dial' --include='*.go' .` outside `internal/assistantbrowser`: only `internal/daemon/job_proxy_test.go` and `internal/validation/run_provider_proxy_test.go`, whose unrelated test names contain `ProviderProxyNetwork`. There is no use of the seam.
- `gofmt -l .`: empty. `go vet ./...`: clean.
- Targeted: `go test -count=1 -run 'TestPublicAddress|TestProxy|TestSignIn|TestProductionAssistantBrowser|TestProductionProxy|TestProbe' ./internal/assistantbrowser/ ./internal/daemon/`: ok.
- `sh scripts/check.sh format names vet vuln sec`: exit 0. The legacy name check passed; govulncheck found 0 vulnerabilities reachable from the code; gosec is clean.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race ./internal/assistantbrowser/... ./internal/browsermask/... ./internal/capability/... ./internal/doctor/... ./internal/daemon/... ./cmd/meltora-runner/...`: all ok (assistantbrowser 84.4 s including the real-Chromium tests, browsermask 7.2 s, capability 1.7 s, doctor 1.2 s, daemon 282.0 s, cmd/meltora-runner 9.1 s). The runs waited about 1.5 hours for the heavy lock behind other sessions, including a `node` script that held it for over an hour; the lock was not bypassed.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race -v -run Real ./internal/assistantbrowser/`: 7 of 7 pass on Google Chrome (9.2 s): actions 2.40 s, viewport screenshot 2.04 s, sign-in 1.09 s, shadow-root sign-in 0.78 s, isolation 0.67 s, auth without redirect 0.61 s, unreachable edge 0.62 s.

Follow-ups (out of scope, not acted on):

- S6-N1: one daemon-level test that drives a real `Manager` with real Chromium through the journal, WAL, logs and support bundle.
- `Config.Launch` and `Config.ExtraArgs` are still exported. Both date from S4, and S6-F1 did not name them. `ExtraArgs` could add Chromium flags such as `--proxy-server`. Production sets neither, and the daemon test guards `Launch`. Consider giving them the same unexported treatment.

S6 status: review_ready (repair 1)

### S6 re-review

8 December 2026, fresh `develop-reviewer`, Opus 5.5. Scope: the full S6 contract (REQ-60 to REQ-67) on the uncommitted tree on `e810c22` (`git diff e810c22` plus untracked files), S6-F1 and S6-N1 to S6-N4, the master's question about `Config.Launch` and `Config.ExtraArgs`, and regressions in S1 to S5. Judged from the contract, the source and reviewer probes, not from the repair summary. Probes lived only in the session scratchpad and ran with `go test -overlay`; no source file was changed. Real-Chromium probes ran only through `heavy`.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-60 | implemented | `action_sign_in.go:21-63` (`signIn`), `:87-99` (`checkSignInField`), `:101-121` (`fillSignInField`, `focused`), `:123-127` (`clearSignInFields`); `runtime_functions.go:22-36` | Origin check before any fill (`:41`); both refs checked before either fill (`:44-48`); fill is `DOM.focus`, focus check, `clearFunction`, focus check again, `Input.insertText` (`:103-115`); a later failure clears fields already filled (`:51`). `TestSignInRefusesFieldsItCannotTrustAndFillsNothing`, `TestSignInInsertsNothingWhenTheClearHandlerMovesFocus`, `TestSignInClearsTheFilledUsernameWhenThePasswordFillFails`, real `TestRealChromiumSignInFillsSubmitsAndMasksTheCredential` and `TestRealChromiumSignInFillsFieldsInsideAShadowRoot` pass (heavy run below). |
| REQ-61 | implemented | `action_sign_in.go:22-31`, `secret_text.go`, `browsermask/masker.go` `WithBytes` | Credential pointer dropped from the operation, `[]byte` copies cleared by `defer`, masker extended under `s.mu` before any fill. Record and `docs/security.md` now state the Q-S3-2 limit correctly (S6-N2 closed). |
| REQ-62 | implemented | `session.go` masker swap; S5 `Result.Section`/`PrefixSection` | `TestSignInMasksTheCredentialInEveryLaterReport` passes; the real sign-in test finds no raw, query, path, HTML, JSON or base64 form in events or debug logs. |
| REQ-63 | implemented (three-layer composition, accepted in the first review) | `session_action.go:101-115` `executeGuarded`; daemon `assistant_browser_sentinel_test.go` | Panic, daemon journal/WAL/logs/support bundle and real-Chromium tests pass. S6-N1 remains a follow-up. |
| REQ-64 | implemented | `capability/assistant_browser.go`, `daemon/assistant_browser_readiness.go`, `daemon.go:484,746-748`, `configuration_reload.go:206`, `assistant_browser_session.go:78-80`, `doctor/assistant_browser.go` | Gate off by default (manager nil unless `enabled`), probe at start and after each applied reload before publishing, Linux and 1 to 4 only, `open` refused while not ready, doctor names only the step. Tests pass. |
| REQ-65 | implemented | `packaging/release-version` `0.5.4`, `daemon.go:46`, `CHANGELOG.md:3` `## v0.5.4`, docs, `docs/development/release-0.5.4.md` | No `v0.5.3`/`v0.5.4` tag; no remote `feat/runner-16r` branch; 5 commits ahead of `origin/main`, S6 uncommitted. |
| REQ-66 | implemented | `real_chromium_test.go`, `real_chromium_actions_test.go`, `real_chromium_sign_in_test.go` | Gated on `MELTORA_RUNNER_REAL_CHROMIUM`; local `httptest` TLS only; all pass in the heavy run below. |
| REQ-67 | partial (S6R-F1) | `proxy_target.go`, `proxy_address.go`, `proxy.go:120-126`, `session_events.go:161-163`; `manager.go:52`, `launch_spec.go:43`, `session_start.go:57` | Proxy rules hold (see below) and the resolver/dialer seam is now unexported (S6-F1 fixed). But the exported production `Config.ExtraArgs` is appended after the policy flags and lets a caller replace the proxy entirely: reviewer probe `TestReviewerS6RExtraArgsBypassProxy` opened a session against a loopback `httptest` server with an empty proxy route table by adding `--proxy-server=direct://` and `--host-resolver-rules` (result `opened`). That is a production option that allows a loopback target, which REQ-67 forbids. |

S6-F1 verification:

- `go doc ./internal/assistantbrowser Config` lists `ChromiumPath`, `MaxSessions`, `ProfileRoot`, `TempRoot`, `Launch`, `Clock`, `Emit`, `Logger`, `ExecuteAction`, `ExtraArgs`, `OpenTimeout`, `CloseGrace`, `CloseLimit` and "Has unexported fields". No network seam; `go doc -all` shows no `ProxyNetwork`, `ResolveFunc`, `DialFunc` or `StartProxy`.
- Every `assistantbrowser.` symbol used outside the package: `BrowserProcess`, `Config`, the `Err*` values, `ExecuteAction`, `LaunchSpec`, `NewManager`, `Probe`, `ProbeConfig`, `ProbeError`, `ProbeStep*`, `ProfileRootName`, `SweepProfiles`. None reaches the proxy network. `startProxy` always applies `withDefaults` (system resolver, `net.Dialer`); production never sets `Config.network`; the probe passes `proxyNetwork{}`. The S4 exported `Config.Dial` is also gone. **S6-F1 fixed.**

`Config.Launch` and `Config.ExtraArgs` (master question):

- Production builds `assistantbrowser.Config` only in `internal/daemon/assistant_browser_session.go:22-32`, and `ProbeConfig` in `daemon/assistant_browser_readiness.go:30` and `doctor/assistant_browser.go:16`; none sets `Launch` or `ExtraArgs`. `config.AssistantBrowserConfig` has only `enabled`, `chromium_path` and `max_sessions`, and YAML decoding is strict, so no operator or remote configuration can reach either field.
- `ExtraArgs` is a test seam (its only user is `real_chromium_test.go:147`, for the SPKI pin), yet it is an exported field of the production `Config`. It is appended after `--proxy-server` and `--proxy-bypass-list` (`launch_spec.go:43`), and no test guards that production leaves it empty. It can disable the proxy (`--proxy-server=direct://`, proved above), add `--no-sandbox`, or open `--remote-debugging-port`. This is the same exposure the first review ruled blocking for S6-F1, with a stronger effect (it removes the proxy rather than redirecting it), and REQ-67 says no production option may allow loopback or private targets. Ruled **blocking** as S6R-F1.
- `Launch` is equally powerful in principle. But it is the process seam that cross-package daemon tests need (`daemon/assistant_browser_session_test.go:265`), it was accepted in S4, and `TestProductionAssistantBrowserHasNoLaunchSeam` guards that production leaves it nil. `ProbeConfig.Launch` is unguarded, but the probe's proxy has an empty policy and the probe never navigates. Ruled non-blocking (S6R-N1).

S6-N3 verification:

- `activeElementFunction` is `function(){return this.getRootNode().activeElement===this}` (`runtime_functions.go:36`).
- Focus is checked after `DOM.focus` and again after `clearFunction`, immediately before `Input.insertText` (`action_sign_in.go:106-115`).
- A failed later fill clears the fields already filled (`:49-54`, `:123-127`); `TestSignInClearsTheFilledUsernameWhenThePasswordFillFails` passes.
- `TestRealChromiumSignInFillsFieldsInsideAShadowRoot` exists and passes on real Chrome.
- Paths where the text could reach another element: (a) a field in a same-origin iframe whose page moves focus to the parent document after the clear would still pass the iframe-local check. Reviewer probe `TestReviewerS6RFrameFocusMove` shows the snapshot gives no refs inside iframes (`- Iframe [ref=e5]` only), so this is unreachable today. (b) Page script on a timer can move focus between the last focus check and `Input.insertText`. This cannot be made atomic with `Input.insertText`, and the target is always in the same allowed origin (REQ-42 blocks cross-origin documents). Recorded as S6R-N2, non-blocking.

S6-N4 verification:

- `proxy_address.go:5-19` adds `192.0.0.0/24`, `192.0.2.0/24`, `198.18.0.0/15`, `198.51.100.0/24`, `203.0.113.0/24`, `100::/64`, `2001::/32` and `2001:db8::/32`. The prefix loop (`:40-44`) runs before the embedded-IPv4 unwrap (`:48-54`), so Teredo is refused outright.
- Reviewer probe `TestReviewerS6RAddressClasses`: 36 addresses refused, including range edges, `::ffff:192.0.2.1`, `64:ff9b::c000:0201`, `2002:c612:0001::1`, `::ffff:0:192.0.2.1` and `2001:0:0a00:1::`. Neighbours accepted: `191.255.255.255`, `192.0.1.0`, `198.17.0.1`, `198.20.0.1`, `100:0:0:1::1`, `2001:1::1`, `2001:200::1`, `2001:4860:4860::8888`, `2606:4700:4700::1111`, `2a00:1450:4001::1`, `2400:cb00::1`, `64:ff9b::808:808`, `2002:0808:0808::1` and `::ffff:1.1.1.1`. No legitimate public range is over-refused; the only global addresses refused are the `192.0.0.9` and `192.0.0.10` anycast addresses inside `192.0.0.0/24`, which is acceptable.
- Fixtures `93.184.216.x` and `2606:4700::10`: the scripted dialler (`proxy_address_test.go:56-67`) returns "no route" for any address without a route, and otherwise dials only the mapped local `echoServer`. The real-Chromium tests map through `publicTestNetwork` to the loopback `httptest` listener. These fixtures are never dialled for real.

Master proxy rules, all of which hold:

- The proxy resolves names itself: `verifiedTargets` does one lookup per request (`TestProxyCannotBeRedirectedByARebindingResolver`).
- Any refused answer refuses the whole request with 403 and zero dials. `TestReviewerS6RTeredoAndNat64ProxyRefusals`: a public answer paired with Teredo, NAT64 metadata, `198.18.0.1` or `::ffff:0:10.0.0.1` gives 403, 0 dials and `blocked_by_policy`.
- Only verified IP literals are dialled (`TestProxyDialsTheVerifiedPublicAddressNotTheHostname`). A NAT64-only public answer is dialled as `[64:ff9b::5db8:d80a]:443`.
- IPv4-mapped, -compatible, -translated, NAT64 and 6to4 forms are unwrapped or refused.
- Refusals log only `browser_session_id` (`session_events.go:162`).

Regressions (S1 to S5 and the rest of S6): none found. All of these pass or check out:

- `sign_in` sentinel and masking, refs and `PrefixSection` masking;
- close, deadline and crash each giving one `closed`;
- a deadline during start (`session_start.go` watcher; `TestTheDeadlineDuringStartReportsClosedPromptly`, `TestTheDeadlineAtTheEndOfStartReportsOneClosed`);
- the advertising gate (off by default) and the reload probe;
- the docs, and version 0.5.4 with its CHANGELOG.

Findings:

- **S6R-F1 (blocking; REQ-67, master rule on test seams).**
  - Evidence: `manager.go:52` is an exported `Config.ExtraArgs []string`, passed through `session_start.go:57` and appended after the policy flags at `launch_spec.go:43`, with no production guard. Reviewer probe `TestReviewerS6RExtraArgsBypassProxy` (real Chrome, through heavy) added `--proxy-server=direct://` and `--host-resolver-rules=MAP edge.example.com 127.0.0.1:<port>` with an empty proxy route table; the session reached the loopback server and reported `opened`.
  - Correction: make the field unexported (for example `extraArgs`, set only by in-package tests such as `realManager`), or replace it with an unexported in-package test hook. Add an in-package test that `NewManager` with a production-shaped config launches with exactly the policy flags and no extra arguments. Keep `docs/security.md` "No production option allows a non-public address" true.
  - Verification: `go doc ./internal/assistantbrowser Config` shows no `ExtraArgs`; `grep -rn ExtraArgs --include='*.go' .` finds only `launch_spec.go` internals and in-package tests; the real-Chromium suite, which needs the SPKI pin, still passes through `heavy`.
- **S6R-N1 (non-blocking).** `Config.Launch` and `ProbeConfig.Launch` are exported seams that could start a browser without the policy flags. `Config.Launch` is guarded by `TestProductionAssistantBrowserHasNoLaunchSeam`. `ProbeConfig.Launch` is not, but the probe never navigates and its proxy refuses everything. Suggested: guard the probe configs built in `daemon` and `doctor`, or move the daemon test that needs a failing launch behind a fake session manager so that `Launch` can become unexported.
- **S6R-N2 (non-blocking).** The focus check cannot be atomic with `Input.insertText`: a page timer can move focus in between, and a same-origin iframe field is checked only against its own document. Both cases stay within the allowed origin, and iframe fields get no refs today (probe above). If snapshots ever descend into frames, the focus check must also confirm that the field's frame chain is the focused frame chain.
- **S6R-N3 (non-blocking, maintainability).** `proxy_address.go` repeats most of the existing `internal/netclass` (`DeniedSpecialRanges`, `Public`), with slightly different NAT64 and 6to4 handling. Consider one shared classifier.
- S6-N1 remains an open follow-up (a daemon-level sentinel test with a real `Manager`).

Checks (8 December 2026). Heavy runs waited for the lock behind other sessions and never bypassed it.

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec`: exit 0. govulncheck: 0 reachable vulnerabilities. gosec: clean.
- Targeted (no race): `go test -count=1 -run 'TestPublicAddress|TestProxy|TestSignIn|TestProductionAssistantBrowser|TestProductionProxy|TestProbe|TestMasker|TestSecret|TestAPanicking|TestTheDeadline|TestAssistantBrowser|TestSourceVersion|TestCollect' ./internal/assistantbrowser/ ./internal/daemon/ ./internal/browsermask/ ./internal/capability/ ./internal/doctor/`: 158 passed.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race ./internal/assistantbrowser/... ./internal/browsermask/... ./internal/capability/... ./internal/doctor/... ./internal/daemon/... ./cmd/meltora-runner/...`: all ok (assistantbrowser 84.2 s, browsermask 7.3 s, capability 1.7 s, doctor 1.2 s, daemon 284.4 s, cmd/meltora-runner 7.9 s).
- Reviewer probes, run through the overlay:
  - with plain `go test`: `TestReviewerS6RAddressClasses`, `TestReviewerS6RTeredoAndNat64ProxyRefusals`, `TestReviewerS6RNat64OnlyPublicIsDialledAsIPv6`;
  - with real Chrome through heavy: `TestReviewerS6RFrameFocusMove`, `TestReviewerS6RExtraArgsBypassProxy`.

S6 status: changes_requested

### S6 planner takeover

8 December 2026, `develop-planner`, Opus 5.5. Repair 1 failed re-review on S6R-F1, so the planner made the corrections itself on the uncommitted S6 tree on `e810c22`. Not committed, not tagged, not pushed. A fresh reviewer must verify this diff; this section does not mark S6 `done`.

| Finding | Change | Where |
| --- | --- | --- |
| S6R-F1 (blocking) | `Config.ExtraArgs []string` and `LaunchSpec.ExtraArgs` are removed. They are replaced by one unexported, typed field `testCertificatePin string`, on both `Config` and `LaunchSpec`. It can produce only the single argv element `--ignore-certificate-errors-spki-list=<pin>`, placed before `about:blank`. It is set only by `realManager` in `real_chromium_test.go`. The session builds its spec through the unexported `Config.launchSpec`. There is no exported setter, option or build tag. | `manager.go:42-57,98-100`, `launch_spec.go:14-19,43-45`, `session_start.go:57`; tests `launch_test.go` (`policyLaunchArgs`, `TestTheTestCertificatePinIsTheOnlyLaunchArgumentBeyondThePolicy`), `production_seams_test.go` (`TestProductionConfigLaunchesChromiumWithOnlyThePolicyFlags`, `TestTheProbeLaunchesWithOnlyThePolicyFlags`), `real_chromium_test.go:140-148` |
| S6R-N1 | `Config.Launch` and `ProbeConfig.Launch` are now the unexported `launch` fields. `ProbeConfig.withDefaults` sets the probe defaults, and `NewManager` and `withDefaults` both default to `LaunchChromium`. The only test outside the package that used the seam was `TestAssistantBrowserUnsupportedHostFailsTheSessionWithoutKeepingTheToken`. It now drives the real `LaunchChromium` with a Chromium path that does not exist, which returns `ErrUnsupportedHost` before anything is executed. The test is closer to production and needs no seam. The daemon guard `TestProductionAssistantBrowserHasNoLaunchSeam` could no longer see the field. It is replaced by `TestProductionAssistantBrowserConfigComesOnlyFromHostLocalKeys`. In-package tests set `launch` directly. | `manager.go:54,68-70`, `probe.go:21-27,41-55,69`; `internal/daemon/assistant_browser_session_test.go:260-265`, `internal/daemon/assistant_browser_readiness_test.go:122-132`; `production_seams_test.go` (`TestProductionProbeLaunchesChromium`); `manager_harness_test.go`, `manager_start_close_test.go`, `session_guard_test.go`, `probe_test.go` |
| S6R-N2 (record only) | Recorded, no code. The focus check cannot be atomic with `Input.insertText`. If snapshots ever give refs inside frames, the focus check must also confirm that the field's frame chain is the focused frame chain. | this record |
| S6R-N3 (record only) | Recorded as a follow-up, not refactored. `proxy_address.go` and `internal/netclass` treat NAT64 and 6to4 differently. Merging them would change the behaviour of the other `netclass` callers, so it is not a trivial and safe change for this pass. | this record |
| `docs/security.md` | "No production option allows a non-public address" stays true. It now also says that the browser always starts with the fixed policy flags, and that nothing outside the browser package can add Chromium flags, replace the launcher, or replace the proxy resolver and dialer. | `docs/security.md` "Network policy" |

Decision on flag order versus refusing flags. Neither is needed. The generic argument list is gone, and the only remaining channel is one typed value that becomes one argv element. Even in-package code therefore cannot pass `--proxy-server`, `--proxy-bypass-list`, `--host-resolver-rules`, `--no-sandbox` or `--remote-debugging-port` through it. A value such as `abc --proxy-server=direct://` stays inside the value of the SPKI switch, as `TestTheTestCertificatePinIsTheOnlyLaunchArgumentBeyondThePolicy` shows. Moving the policy flags last would depend on Chromium's rule that the last duplicate switch wins, and it would still not stop new flags. A deny-list of prefixes can never be complete. The typed field is both simpler and stricter than either option.

Audit of the remaining exported fields. Every production value comes from the three host-local keys or from fixed defaults:

- `Config`:
  - `ChromiumPath` comes from `assistant_browser.chromium_path` and is checked by `ValidateChromiumPath`.
  - `MaxSessions` comes from `assistant_browser.max_sessions`, which is 1 to 4.
  - `ProfileRoot` is `state_dir` plus the fixed `ProfileRootName`.
  - `TempRoot` is `os.TempDir()`.
  - `Emit` and `Logger` are the daemon's own.
  - `ExecuteAction` is the package's own `ExecuteAction`.
  - `Clock`, `OpenTimeout`, `CloseGrace` and `CloseLimit` are left unset, so the fixed defaults apply.
  - None of these fields reaches the launch arguments, the launcher or the proxy network. `TestProductionAssistantBrowserConfigComesOnlyFromHostLocalKeys` pins the daemon values. `TestAssistantBrowserManagerExecutesActions` now asserts that the executor is exactly `assistantbrowser.ExecuteAction`, not merely non-nil.
- `ProbeConfig`: `ChromiumPath`, `ProfileRoot` and `TempRoot` come from the same sources, and `CloseLimit` is left unset, in both `daemon/assistant_browser_readiness.go:30` and `doctor/assistant_browser.go:16`.
- `ExecuteAction`, `Clock` and the timings stay exported because the daemon wires them or production leaves them at their defaults. They affect only action behaviour and timing, not where the browser can connect.
- Uncertainty, flagged. `Page.Call` sends a CDP method on the page's target session. I did not verify whether Chromium refuses browser-level `Target.createBrowserContext` (which accepts a `proxyServer`) on a page-attached session. Only `ExecuteAction` reaches `Page.Call`, and production pins it to the package's own executor, which never sends that method. A follow-up could add a method allowlist to `Page.Call`.

Red and green:

- Outside-package probe, run with `go test -overlay` and a scratchpad file in package `daemon` that sets `assistantbrowser.Config{ExtraArgs: ...}`, `Config{Launch: ...}`, `ProbeConfig{Launch: ...}` and `LaunchSpec{ExtraArgs: ...}`.
  - Before the change it compiled and passed (`ok internal/daemon`), so the bypass could be built from outside the package.
  - After the change the build fails with `unknown field ExtraArgs in struct literal of type assistantbrowser.Config`, `unknown field Launch ... but does have unexported launch`, the same for `ProbeConfig`, and `unknown field ExtraArgs in struct literal of type assistantbrowser.LaunchSpec`.
  - The reviewer's probe `reviewer_s6r_real_test.go` is in package `assistantbrowser`, so it cannot show this from outside. It no longer compiles, because `ExtraArgs` is gone.
- New in-package tests, written first. They failed to build before the change: `unknown field testCertificatePin in struct literal of type LaunchSpec`, `manager.cfg.launch undefined`, `manager.cfg.launchSpec undefined`, `ProbeConfig{…}.withDefaults undefined`. After the change they pass.
- Mutation. With a scratchpad overlay in which `launchSpec` adds a pin in production, `TestProductionConfigLaunchesChromiumWithOnlyThePolicyFlags` fails (`spec {... testCertificatePin:mutant}`).

Checks (heavy runs only through `~/.local/bin/heavy`; the lock was waited for and never bypassed):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `go doc ./internal/assistantbrowser Config` lists `ChromiumPath`, `MaxSessions`, `ProfileRoot`, `TempRoot`, `Clock`, `Emit`, `Logger`, `ExecuteAction`, `OpenTimeout`, `CloseGrace` and `CloseLimit`, then "Has unexported fields". `ProbeConfig` lists `ChromiumPath`, `ProfileRoot`, `TempRoot` and `CloseLimit`. `LaunchSpec` lists `ChromiumPath`, `Profile` and `ProxyAddr`.
- Targeted: `go test -count=1 -run 'TestProduction|TestTheProbeLaunches|TestTheTestCertificatePin|TestLaunchArguments|TestProbe|TestAssistantBrowser' ./internal/assistantbrowser/ ./internal/daemon/ ./internal/doctor/`: 51 passed.
- `sh scripts/check.sh format names vet vuln sec`: exit 0. The legacy name check passed. govulncheck found 0 reachable vulnerabilities. gosec is clean.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race ./internal/assistantbrowser/... ./internal/browsermask/... ./internal/capability/... ./internal/doctor/... ./internal/daemon/... ./cmd/meltora-runner/...`: all ok. Times: assistantbrowser 84.8 s, browsermask 7.2 s, capability 1.7 s, doctor 1.2 s, daemon 284.0 s, cmd/meltora-runner 9.2 s. The run waited for another session's heavy lock, held by a `node` flaky-loop script, and did not bypass it.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome heavy go test -count=1 -race -v -run Real ./internal/assistantbrowser/`: 7 of 7 pass on Google Chrome 153.0.8010.36 (9.3 s). These tests reach their local TLS servers only through `testCertificatePin`, so the pin path works end to end.

Follow-ups (out of scope, not acted on):

- S6-N1: one daemon-level sentinel test with a real `Manager` and real Chromium.
- S6R-N3: a single shared address classifier for `proxy_address.go` and `internal/netclass`.
- Consider a CDP method allowlist on `Page.Call` (see the audit above).

S6 status: review_ready (planner takeover)

### S6 takeover review

8 December 2026, fresh `develop-reviewer`, Opus 5.5. Scope: the full S6 contract (REQ-60 to REQ-67) on the uncommitted tree on `e810c22` (`git diff e810c22` plus untracked files), S6R-F1, S6R-N1, the CDP allowlist question, and regressions in S1 to S6. Judged from the contract, the source and reviewer probes, not from the takeover summary. Probes lived only in the session scratchpad and ran through `go test -overlay`; no source file was changed. Heavy runs went only through `~/.local/bin/heavy`; both waited behind another session's `node flaky-loop.cjs` lock and did not bypass it.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| REQ-60 | implemented | `action_sign_in.go:21-63,87-127`; `runtime_functions.go` `signInFieldFunction`, `activeElementFunction` (`getRootNode().activeElement`), `clearFunction` | Unchanged by the takeover. Origin check (`:41`) and both field checks (`:44-48`) come before any fill. Focus is checked after `DOM.focus` and again after the clear (`:103-114`). Filled fields are cleared on a later failure (`:49-53`). `TestSignIn*` (fake CDP, every refusal case) pass. Real `TestRealChromiumSignInFillsSubmitsAndMasksTheCredential` and `TestRealChromiumSignInFillsFieldsInsideAShadowRoot` pass. |
| REQ-61 | implemented | `action_sign_in.go:22-33`, `secret_text.go`, `browsermask/masker.go` `WithBytes` | The credential pointer is dropped from the operation, the `[]byte` copies are cleared by `defer`, and the masker is extended under `s.mu` before any fill. The Q-S3-2 limit is documented in `docs/security.md`. `TestMasker*` and `TestSecret*` pass. |
| REQ-62 | implemented | `session.go` masker swap; S5 `Result.Section` and `PrefixSection` | `TestSignInMasksTheCredentialInEveryLaterReport` passes. The real sign-in test finds no raw or encoded form in events or debug logs. |
| REQ-63 | implemented (three-layer composition, accepted in the first review) | `session_action.go` `executeGuarded`; `internal/daemon/assistant_browser_sentinel_test.go` | The panic, daemon journal, WAL, logs and support bundle, and real-Chromium sentinel tests pass. S6-N1 stays a follow-up. |
| REQ-64 | implemented | `capability/assistant_browser.go`, `daemon/assistant_browser_readiness.go`, `daemon/assistant_browser_session.go:34-36` (nil unless `enabled`), `probe.go`, `doctor/assistant_browser.go` | The gate is off by default. The probe runs at start and after each applied reload, before publishing. `open` is refused while not ready, and doctor names only the step. The probe still launches with `LaunchChromium` by default (`probe.go:41-44`) and an empty-policy proxy (`:64`). `TestAssistantBrowser*`, `TestCollect*`, `TestProbe*` and the doctor tests pass. |
| REQ-65 | implemented | `packaging/release-version` `0.5.4`, `daemon.go:46`, `CHANGELOG.md:3` `## v0.5.4`, `docs/security.md:481-485`, `docs/development/release-0.5.4.md` (Compatibility, Release notes, Operator guidance, Known issues) | No `v0.5.3` or `v0.5.4` tag exists, and there is no remote `feat/runner-16r`. The branch is 5 commits ahead of `origin/main`; S6 is uncommitted. `TestSourceVersionIsTheDeclaredReleaseVersion` passes. |
| REQ-66 | implemented | `real_chromium_test.go`, `real_chromium_actions_test.go`, `real_chromium_sign_in_test.go` | Gated on `MELTORA_RUNNER_REAL_CHROMIUM`. Local `httptest` TLS only, reached through `publicTestNetwork` and `testCertificatePin`. 7 of 7 pass on Google Chrome 153.0.8010.36. |
| REQ-67 | implemented | `proxy_address.go`, `proxy_target.go`, `proxy.go`; `manager.go:42-57,98-100`; `launch_spec.go:14-19,43-45`; `probe.go:21-27,41-44` | The proxy rules are unchanged since the re-review: one resolution; any non-public answer refuses with 403 and `blocked_by_policy`; only verified IP literals are dialled; the full special-use set, including mapped, compatible, NAT64, 6to4 and Teredo forms. S6R-F1 is fixed: no production option can add flags, replace the launcher or replace the resolver and dialer (see below). `TestPublicAddress*`, `TestProxy*` and `TestProductionProxyNetworkHasNoTestSeams` pass. |

S6R-F1 verification:

- **Outside-package probe (compile failure).** A scratchpad file overlaid as `internal/daemon/zz_reviewer_outside_test.go` sets `Config{ExtraArgs}`, `Config{Launch}`, `Config{launch}`, `Config{testCertificatePin}`, `Config{network}`, `ProbeConfig{launch}`, `ProbeConfig{Launch}`, `LaunchSpec{testCertificatePin}` and `LaunchSpec{ExtraArgs}`, and assigns `c.testCertificatePin`. `go vet -overlay` fails on every line with `unknown field ExtraArgs`, `unknown field Launch ... but does have unexported launch`, or `cannot refer to unexported field launch|testCertificatePin|network`.
- **No other entry.** In `go doc -all ./internal/assistantbrowser`, no exported function accepts a `Launcher`, a `LaunchSpec` or a proxy network, and none returns a `Config` or `ProbeConfig`. `LaunchChromium` is exported, but calling it builds a separate browser and cannot change a `Manager` or the probe. The exported fields are:
  - `Config`: `ChromiumPath`, `MaxSessions`, `ProfileRoot`, `TempRoot`, `Clock`, `Emit`, `Logger`, `ExecuteAction`, `OpenTimeout`, `CloseGrace`, `CloseLimit`;
  - `ProbeConfig`: `ChromiumPath`, `ProfileRoot`, `TempRoot`, `CloseLimit`;
  - `LaunchSpec`: `ChromiumPath`, `Profile`, `ProxyAddr`.
- **Pin confinement.** `launchArgs` appends exactly one element, `"--ignore-certificate-errors-spki-list="+pin`, before `about:blank` (`launch_spec.go:43-45`). `LaunchChromium` passes argv directly through `exec.Cmd.Args` with a fixed environment (`launcher_linux.go:43-44`), so nothing re-tokenizes the value. Reviewer probe `TestReviewerTakeoverPinStaysOneArgument` (in-package overlay) tried pins with spaces, `a=b=c --proxy-server=direct://`, a leading `--proxy-server=direct://`, `-- --no-sandbox`, embedded newlines, a NUL byte, and a tab with `--remote-debugging-port`. Each gives exactly the policy flags plus one argument, with the policy prefix unchanged. Pass.
- **Set only by in-package tests.** `grep -rn testCertificatePin --include='*.go'`: production code only declares and forwards it (`manager.go:56,99`, `launch_spec.go:18,43-44`). It is set only in `real_chromium_test.go:147` and `launch_test.go:52`, and read in `production_seams_test.go:40`.
- **Production shape.** `TestProductionConfigLaunchesChromiumWithOnlyThePolicyFlags` and `TestTheProbeLaunchesWithOnlyThePolicyFlags` pass. Reviewer probe `TestReviewerTakeoverProductionDaemonShapeHasNoSeams` builds the daemon's config shape and confirms there is no pin and no network seam, and that both the manager and the probe use `LaunchChromium`. Pass.

S6R-N1 verification:

- `Config.launch` and `ProbeConfig.launch` are unexported and default to `LaunchChromium` (`manager.go:68-70`, `probe.go:42-44`).
- The daemon test `TestAssistantBrowserUnsupportedHostFailsTheSessionWithoutKeepingTheToken` now uses the real `LaunchChromium` with a missing path. `LaunchChromium` returns `ErrUnsupportedHost` from `ValidateChromiumPath` before it creates pipes or calls `exec` (`launcher_linux.go:29-32`), so nothing runs.
- `TestProductionAssistantBrowserConfigComesOnlyFromHostLocalKeys` and `TestAssistantBrowserManagerExecutesActions` (the executor is pinned by function pointer) pass.
- Closed.

Remaining exported surface (S6R-N1 audit):

- `Clock`, `OpenTimeout`, `CloseGrace`, `CloseLimit`: timing only. Production leaves them unset, which `TestProductionAssistantBrowserConfigComesOnlyFromHostLocalKeys` guards.
- `Emit`, `Logger`: daemon-owned. They receive already-masked events and id-only logs.
- `ChromiumPath`, `ProfileRoot`, `TempRoot`, `MaxSessions`: from the three host-local keys. `ChromiumPath` is validated at launch; `ProfileRoot` is swept with symlink refusal.
- `ExecuteAction` is the one exported field that hands code a `*Page`, and `Page.Call` sends a CDP method on the page session. It cannot add flags, replace the launcher or replace the resolver or dialer (see the allowlist below). Production pins it to `assistantbrowser.ExecuteAction`.
- `internal/cdp` exports `Conn`, `NewConn`, `AllowedMethods` and error values. `Conn.Call` enforces the allowlist itself (`conn.go:93-96`), so no exported path bypasses it.

CDP method allowlist:

- **What is true.** Both earlier statements are partly right.
  - `internal/cdp` has a fixed allowlist (`methods.go:5-38`). `Conn.Call` enforces it before anything is written (`conn.go:93-96`, `ErrMethodNotAllowed`).
  - The real launcher's `chromiumProcess.Call` goes only through `conn.Call` (`launcher_linux.go:77-79`).
  - `Page.Call` (`session_action.go:26-31`) has no list of its own, but it can send only allowlisted methods.
- **Blocked methods.** `Conn.Call` refuses these, and every other unlisted method:
  - `Target.createBrowserContext`;
  - `Browser.*`, except `close`, `getVersion`, `resetPermissions` and `setDownloadBehavior`;
  - `Network.setRequestInterception`;
  - `Fetch.disable`.

  No allowed method can carry a proxy or a command-line change.
- **Reachable from production?** No.
  - Every `Page.Call` and `r.call` site in the actions passes a string-literal method: `Accessibility.getFullAXTree`, `DOM.*`, `Input.*`, `Page.captureScreenshot`, `Page.getLayoutMetrics`, `Page.navigate`, `Runtime.callFunctionOn`.
  - No protocol field and no page content selects a method.
  - Not blocking.
- **Residual risk (Go code only).** A custom `ExecuteAction` could do either of these:
  - re-send the allowlisted `Fetch.enable` with a pattern that matches nothing;
  - use `Target.createTarget` to open a tab outside the page session's interception.

  Either would lift the CDP-level document and path policy. The proxy's host allowlist and its refusal of non-public addresses would still hold. Production cannot do this. Recorded as S6T-N1.

Regressions: none found.

- `sign_in`: masking, the double focus check, shadow-root fields and clearing filled fields on failure. The code is unchanged, and the fake and real tests pass.
- Proxy: refusal classes, dialling only verified IPs, and rebinding. Unchanged, and the tests pass.
- S1 to S5: refs, `PrefixSection` masking, exactly one `closed` on close, deadline and crash, close during start, and a deadline during start. The tests pass in the race run.
- The advertising gate is off by default. Also confirmed above: the reload probe, the docs, 0.5.4 with its CHANGELOG entry, no tag and no push.

Findings:

- No blocking findings.
- **S6T-N1 (non-blocking, follow-up).**
  - Evidence: `session_action.go:26-31` `Page.Call` forwards any method on the cdp allowlist, which includes `Fetch.enable` and `Target.createTarget`. `Config.ExecuteAction` is exported. Only Go code in the module that installs its own executor could use these to narrow the document interception. Production pins the executor (`TestAssistantBrowserManagerExecutesActions`).
  - Correction: give `Page.Call` a page-action allowlist (the literal methods the actions use), or make `ExecuteAction` unexported and have the daemon use the package default.
  - Verification: an in-package test shows that `Page.Call` refuses `Fetch.enable` and `Target.createTarget` without reaching the process.
- S6-N1, S6R-N2 and S6R-N3 stay open follow-ups as recorded.

Checks (8 December 2026):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec`: exit 0. govulncheck: 0 reachable vulnerabilities. gosec: clean.
- Targeted (no race): `go test -count=1 -run 'TestPublicAddress|TestProxy|TestSignIn|TestProduction|TestTheProbe|TestTheTestCertificatePin|TestLaunch|TestProbe|TestMasker|TestSecret|TestAPanicking|TestTheDeadline|TestAssistantBrowser|TestSourceVersion|TestCollect|TestClose|TestRef|TestPrefix' ./internal/assistantbrowser/ ./internal/daemon/ ./internal/browsermask/ ./internal/capability/ ./internal/doctor/`: 185 passed.
- Reviewer probes: the outside-package overlay fails to compile, as required. In-package `TestReviewerTakeover*`: 2 of 2 pass.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome ~/.local/bin/heavy go test -count=1 -race ./internal/assistantbrowser/... ./internal/browsermask/... ./internal/capability/... ./internal/doctor/... ./internal/daemon/... ./cmd/meltora-runner/...`: all ok. Times: assistantbrowser 84.7 s, browsermask 7.4 s, capability 1.7 s, doctor 1.2 s, daemon 287.3 s, cmd/meltora-runner 24.5 s.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome ~/.local/bin/heavy go test -count=1 -race -v -run Real ./internal/assistantbrowser/`: 7 of 7 pass on Google Chrome 153.0.8010.36 (9.3 s): actions, viewport screenshot, sign-in, shadow-root sign-in, isolation, auth without redirect, unreachable edge.

S6 status: done

### Follow-ups before 0.5.4

8 December 2026, `develop-implementer`, Opus 5.5, on `be5fdc0` (uncommitted). The three items share only this record; their source files do not overlap.

Contract:

- **FU-1 (S6T-N1).** `Page.Call` cannot send CDP methods that could narrow or lift the document policy. At minimum `Fetch.*`, `Target.*`, `Network.setRequestInterception` and `Browser.*` are refused before they reach the browser process. A test proves `Fetch.enable` and `Target.createTarget` cannot be sent.
- **FU-2 (S6R-N3).** The browser proxy and `internal/netclass` share one address classifier core. Every existing `netclass` caller (`previewgateway`, `previewhost`, `previewobserver`) keeps exactly its current results. The proxy keeps its full S6 refusal set. All existing table tests stay green, and a parity test is added.
- **FU-3 (S6-N1).** A daemon sentinel test gated on `MELTORA_RUNNER_REAL_CHROMIUM` drives a real `assistantbrowser.Manager` and real Chromium against a local TLS login page. It runs `open`, then `sign_in` with a unique sentinel, then more actions. It scans the state dir (journal, WAL, closed state), the debug logs and the support bundle for the sentinel and its encoded forms, with no production exception. A red proof uses an overlay that logs the credential.

#### FU-1 decision and evidence

- Decision: `Page.Call` has its own allowlist of the 12 methods the page actions use (`internal/assistantbrowser/page_methods.go:9-22`). It is checked first in `Page.Call` (`session_action.go:26-29`) and refuses with `cdp.ErrMethodNotAllowed` (`page_methods.go:24-29`). This was chosen over unexporting `Config.ExecuteAction`:
  - it closes the path for any executor, including one inside the package;
  - every action call site already goes through `Page.Call`, while session start and event handling call the process directly and are unaffected;
  - it is one new file plus three lines, whereas unexporting would change about 12 test sites and the daemon config.
- Tests (`page_methods_test.go`):
  - `TestThePageRefusesMethodsThatCouldLiftTheDocumentPolicy` (`:20`) covers 22 methods, including `Fetch.enable`, `Fetch.disable`, `Target.createTarget`, `Target.createBrowserContext`, `Network.setRequestInterception`, `Browser.*` and `Page.setDownloadBehavior`. Each one must return `ErrMethodNotAllowed`, and the browser call count must not change.
  - `TestThePageAllowsOnlyTheMethodsTheActionsUse` (`:60`) pins the exact set, which is a subset of `cdp.AllowedMethods()` with no `Fetch.`, `Target.`, `Browser.` or `Network.` prefix.
  - `TestAnAllowedPageCallStillReachesThePageSession` (`:89`).
- Red:
  - first, the build failed with `undefined: pageMethods`;
  - with the map present but not enforced, every refused method returned `<nil>` and "refused page calls reached the browser: 15 calls before, 28 after".
- Green: `go test ./internal/assistantbrowser/ ./internal/daemon/` passed (2602).
- Changed paths:
  - `internal/assistantbrowser/page_methods.go` (new)
  - `internal/assistantbrowser/page_methods_test.go` (new)
  - `internal/assistantbrowser/session_action.go`

#### FU-2 decision and evidence

- Decision: one classifier is not possible without changing `netclass.Public`, because the two callers treat embedded IPv4 forms differently. So there is one shared core with two policies:
  - `policy.public` in `internal/netclass/policy.go:31-48` does the shared checks: unmap, zone, the special classes, `IsGlobalUnicast` and the denied ranges. It then unwraps the policy's embedded IPv4 forms recursively.
  - `netclass.Public` (`netclass.go:32-34`) uses the denied ranges from `DeniedSpecialRanges` (the same set, now built as `specialUseRanges` plus NAT64 and 6to4) and no unwrapping, so its results are exactly as before.
  - `netclass.PublicUnwrappingIPv4` (`policy.go:27-29`) adds `fec0::/10` and unwraps IPv4-compatible, IPv4-mapped, IPv4-translated, NAT64 `/96` and 6to4. Teredo stays refused through `2001::/32`.
  - The proxy's `publicAddress` (`proxy_address.go:9`) is now a thin call to it.
- Only behaviour change: the proxy now refuses a zoned IPv6 literal such as `2606:4700::1111%eth0`. Before, it stripped the zone and accepted it. This is stricter and not user-visible. `netclass.Public` already refused zones.
- Tests (`internal/netclass/policy_test.go`):
  - `TestDeniedSpecialRangesKeepTheirExactSet` (`:10`).
  - `TestPublicKeepsItsBehaviourOnTheFormsThePoliciesTreatDifferently` (`:27`) pins today's `Public` results on every form where the policies differ.
  - `TestPublicUnwrappingIPv4RefusesTheBrowserProxyClasses` (`:51`).
  - `TestPublicUnwrappingIPv4AcceptsPublicAddressesAndTheirEmbeddedForms` (`:74`).
  - Parity test `TestThePoliciesAgreeOutsideTheEmbeddedFormsAndSiteLocal` (`:145`) uses a seeded PCG with 200 random addresses per prefix. Outside the embedded forms and `fec0::/10` the two policies agree. Inside an embedded form, the unwrapping result equals `Public(inner)`.
  - The existing `TestPublicAddress*`, `TestProxy*` and netclass tables are unchanged and pass.
- Red and characterization:
  - The build failed with `undefined: PublicUnwrappingIPv4`.
  - Against the original `netclass.go`, with a stub `PublicUnwrappingIPv4` overlaid, every netclass and characterization test passed. Only the new-API tests failed, which proves the pinned `Public` values are the pre-change behaviour.
  - With the old proxy algorithm overlaid verbatim, every table and the parity test passed, except the zoned literal above.
- Mutation proofs (`go test -overlay`):
  - With `Public` routed through the unwrapping policy, `TestPublicKeepsItsBehaviour...` fails.
  - With the IPv4 guard removed and the proxy denied set swapped for `DeniedSpecialRanges`, `TestPublicAddressAcceptsOrdinaryPublicAddresses`, `TestProxyRefusesAllowedHostsThatResolveToNonPublicAddresses`, both `TestPublicUnwrappingIPv4*` and the parity test fail.
- Green: `go test ./internal/netclass/ ./internal/previewgateway/ ./internal/previewobserver/ ./internal/previewhost/` passed (215). `-run 'TestPublicAddress|TestProxy' ./internal/assistantbrowser/` passed (24).
- Netclass questions, not acted on because `Public` must stay unchanged. Today `netclass.Public` accepts:
  - IPv4-compatible `::a.b.c.d` with a non-public inner address (`::127.0.0.1`, `::10.0.0.1`);
  - IPv4-translated `::ffff:0:a.b.c.d` (`::ffff:0:127.0.0.1`);
  - site-local `fec0::/10`;
  - a zoned IPv4-mapped literal (`::ffff:93.184.216.34%eth0`), because `Unmap` drops the zone.

  Switching the preview callers to `PublicUnwrappingIPv4` would close all four, and it is a one-line change per caller. That is for the owner to decide.
- Changed paths:
  - `internal/netclass/netclass.go`
  - `internal/netclass/policy.go` (new)
  - `internal/netclass/policy_test.go` (new)
  - `internal/assistantbrowser/proxy_address.go`

#### FU-3 decision and evidence

- Test: `TestRealChromiumDaemonKeepsTheSignInSentinelOutOfStateLogsAndSupportBundle` (`internal/daemon/assistant_browser_real_sentinel_test.go:276`, `//go:build linux`). It skips without `MELTORA_RUNNER_REAL_CHROMIUM`.
- Setup: the test builds the real manager with `newAssistantBrowserSessions` and asserts it is an `*assistantbrowser.Manager`. Readiness runs through the real probe.
- Commands: `open`, then the actions `open /`, `snapshot`, `type` (unique non-credential text), `sign_in` (submit). It checks that the server received all three values. Then it runs `snapshot` (must contain `[redacted]`), `console`, `network_errors`, `screenshot` and `wait_for`, followed by `close`.
- Sentinel: a unique 12-byte value in an edge-token-shaped string, the username and the password (with `&`, `"`, `<` and `/`). The search forms are raw, query, path, HTML and JSON escapes, four base64 variants and hex, plus the bare unique part.
- Where it scans:
  - the live state dir, outside the profile root (the WAL must exist);
  - the journaled events;
  - the closed state dir after shutdown;
  - the profile temp root;
  - the debug logs;
  - a `supportbundle.Create` archive.
- Failures report only the form index, never the value.
- The login page echoes the credentials in the title, the body, an input value, the URL, `console.log`, `console.error` and a fetch.
- Decision on reaching the local server without a production exception: `chromium_path` points at a 0500 wrapper script that passes `ValidateChromiumPath`. Chromium honours the last duplicate switch, so the wrapper appends `--proxy-server=direct://`, a host-resolver rule for `edge.example.com` and the test SPKI pin. No code seam or exported option was added. The limitation is that the runner proxy is bypassed in this test. The proxy has its own tests, and the CDP document policy still applies.
- Red, each overlay making exactly one production change:
  - `sign_in` debug-logs the password: fails with "debug logs carry a form of the sentinel".
  - `sign_in` emits the username in an event: fails with the journal, WAL and closed state carrying forms 1 and 5.
  - The daemon command handler debug-logs `credential.Username` and `credential.Password`: fails with "debug logs carry a form of the sentinel" (forms 1 and 5). A first variant that logged `%+v` of the credential passed, because `AssistantBrowserSignInCredential.String` masks it. That is a production defence, not a gap in the test.
- Green: 1 of 1 pass on Google Chrome through heavy (1.8 s).
- Changed paths: `internal/daemon/assistant_browser_real_sentinel_test.go` (new).

#### Checks

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec`: exit 0. govulncheck: 0 reachable vulnerabilities. gosec: clean.
- `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome ~/.local/bin/heavy go test -count=1 -race ./internal/assistantbrowser/... ./internal/netclass/... ./internal/previewgateway/... ./internal/previewobserver/... ./internal/previewhost/... ./internal/daemon/... ./internal/browsermask/... ./internal/capability/... ./internal/doctor/... ./cmd/meltora-runner/...`: all ok, no data race. Times: assistantbrowser 89.1 s, netclass 1.0 s, previewgateway 2.5 s, previewobserver 1.7 s, previewhost 3.1 s, daemon 271.1 s, browsermask 7.5 s, capability 1.7 s, doctor 1.2 s, cmd/meltora-runner 9.5 s.
- Every heavy run waited behind other sessions' `pnpm` jobs, for up to about 70 minutes in total. The lock was never bypassed.

CHANGELOG: no change. The only behaviour change (FU-2, a zoned IPv6 literal refused by the browser proxy) is not user-visible.

Follow-ups status: done (reviewed 8 December 2026; see "Follow-ups review")

### Follow-ups review

8 December 2026, fresh `develop-reviewer`, Opus 5.5. Scope: FU-1 to FU-3 on the uncommitted tree on `be5fdc0` (`git diff be5fdc0` plus the untracked files), plus regressions in S1 to S6. The verdict is based on the contract, the source and my own probes, not on the implementation summary. Probes lived only in the session scratchpad and ran with `go test -overlay`. No source file was changed. Real-Chromium and race runs went only through `heavy`. The lock waited about 73 minutes behind another session's `pnpm test`, whose workers were still active, and it was never bypassed.

| ID | Status | Source | Evidence |
| --- | --- | --- | --- |
| FU-1 (S6T-N1) | implemented | `internal/assistantbrowser/page_methods.go:9-29`; `session_action.go:26-29` | See below. |
| FU-2 (S6R-N3) | implemented | `internal/netclass/policy.go:10-48`; `netclass.go:8-43`; `assistantbrowser/proxy_address.go:9-11` | See below. |
| FU-3 (S6-N1) | implemented | `internal/daemon/assistant_browser_real_sentinel_test.go:276-392` | See below. |

FU-1:

- The allowlist holds 12 methods and has no `Fetch.`, `Target.`, `Browser.` or `Network.` entry. The check runs before the process is read (`session_action.go:26-29`), so a refused method never reaches the browser.
- I listed every CDP method literal in the non-test package files. The page actions (`action_elements.go`, `action_navigation.go`, `action_run.go`, `action_screenshot.go`, `action_sign_in.go`) use exactly the 12 allowlisted methods. Session start (`session_start.go`), the event handlers (`session_events.go:71`), the probe (`probe.go`) and the landing navigation (`session.go:240`) call `s.process` directly and do not go through `Page`, so none of them needs a method that is missing from the list.
- Other ways out of an executor: `Page` exposes only `Call`, `Origin`, `Policy`, `CurrentURL`, `ReportedPath` and `Masker`.
  - `Policy` is a value whose fields are all unexported (`policy.go:17-21`). An executor outside the package therefore cannot reach the session, the process, the connection or the proxy, and it cannot mutate the policy.
  - `Runtime.callFunctionOn` runs page JavaScript, which has no access to CDP.
  - Code inside the package can still reach `s.process`. That is code authority, not an attack surface.
- Tests: `page_methods_test.go` passes, and the full assistantbrowser race run passes with real Chromium (84.1 s).

FU-2:

- `netclass.Public` is unchanged. I overlaid the `be5fdc0` `Public` verbatim as `oldPublic` and compared it with the new one on 199,588 addresses:
  - the edges and 5,000 random addresses of 33 seed prefixes;
  - every embedded form (compatible, mapped, translated, NAT64, 6to4 and Teredo) around nine inner IPv4 ranges;
  - zoned variants and the zero `Addr`.

  There were 0 differences.
- Proxy parity: I overlaid the `be5fdc0` proxy `publicAddress` verbatim on the same set. The only differences were 6,355 zoned IPv6 literals, which the new code refuses and the old code accepted. There was no other difference, and nothing the old code refused is now accepted.
  - Teredo `2001::/32` is refused before any unwrapping (`specialUseRanges`, `policy.go:15`, checked at `:33-35` before the embedded loop).
  - NAT64, 6to4, compatible, mapped and translated forms unwrap to their inner IPv4 address, which is classified by the same rules.
  - `fec0::/10` and the special-use ranges are refused.
- Zone refusal is correct and harmless. The proxy dials `addr.WithZone("").Unmap()` (`proxy_target.go:47`), so a zone never selected an interface. The hosts are allowlisted DNS names, and a zone on a global address has no meaning for a public target. The new code also adds an `IsGlobalUnicast` guard. It removes `IsInterfaceLocalMulticast`, but `IsMulticast` covers that case. Neither changes a result outside zones, as the comparison shows.
- The parity test is not a tautology. It checks a relation between two implementations whose denied sets differ, and the implementer's mutation (swapping the proxy set for `DeniedSpecialRanges`) makes it fail. It does not compare against the old code; the characterization test `TestPublicKeepsItsBehaviour...` and my overlay cover that.
- The `Public` gaps the implementer lists (compatible and translated forms with a non-public inner address, `fec0::/10`, and a zoned mapped literal) are real today and unchanged. Changing them is a decision for the owner, as recorded.

FU-3:

- The test uses the real `newAssistantBrowserSessions`, checks for `*assistantbrowser.Manager`, runs the real readiness probe and drives real Chromium. The diff contains no production change.
- Coverage of the scan:
  - the live state dir outside the profile, with the WAL required;
  - the journaled events;
  - the whole closed state dir, including the profile root, after shutdown;
  - the temp root;
  - the debug logs;
  - a real `supportbundle.Create` archive;
  - 34 forms (raw, query, path, HTML, JSON, four base64 variants and hex for each value, plus the token parts).
- My mutants, which differ from the implementer's:
  - (A) `sign_in` registers only the password with the masker. The test fails because the journaled events, the live journal and WAL, and the closed state carry forms 1, 5 and 6.
  - (B) `sign_in` debug-logs `hex(password)`. The test fails because the debug logs carry form 24, the hex encoding, so encoded forms are caught.
  - The unchanged baseline passes (1.8 s).
- Wrapper ruling: this is acceptable test design, not a production weakness.
  - `chromium_path` is host-local only. It comes from `runner.local.yaml` (`remoteconfig/local.go:37`), and `remoteconfig.Merge` copies `local.AssistantBrowser` (`merge.go:62`). No remote field sets it.
  - An operator who controls it already controls the binary that is executed.
  - The proxy bypass is limited to this one test. The proxy sees only `CONNECT host:443`, so it cannot observe the path or the form values, and it has its own tests.

Findings:

- No blocking findings.
- **FU-N1 (non-blocking, pre-existing since S4).**
  - Evidence: `ValidateChromiumPath` (`launch_spec.go:63-75`) checks only `access(W_OK)` on the file. The FU-3 wrapper shows that a runner-owned 0500 file in a runner-writable directory passes. The owner can `chmod` it, or replace it through the directory.
  - Impact: this is host-local only and needs runner-uid code execution on the host. In practice that means direct isolation, where the runner uid can already do most things.
  - Correction: also refuse a file owned by the runner uid, and a parent directory the runner can write to.
  - Verification: a test where a 0500 file owned by the runner uid in a `t.TempDir()` is refused, while `/usr/bin/google-chrome` still passes.
- **FU-N2 (non-blocking, cosmetic).** In the FU-3 test, `indexOf` reports the first equal form, so the username's query, path and HTML forms all report as form 5. This only makes diagnosis less precise.

Checks (8 December 2026):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec`: exit 0, with 0 reachable vulnerabilities.
- Targeted tests:
  - `go test ./internal/netclass/ ./internal/previewgateway/ ./internal/previewobserver/ ./internal/previewhost/`: 215 passed.
  - `-run 'TestThePage|TestAnAllowedPage|TestPublicAddress|TestProxy' ./internal/assistantbrowser/`: 27 passed.
- Race run with `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome` through `heavy`, on the contract's package list: all ok, no data race. Times: assistantbrowser 84.1 s, netclass 1.0 s, previewgateway 2.5 s, previewobserver 1.9 s, previewhost 3.1 s, daemon 289.8 s, browsermask 7.4 s, capability 1.8 s, doctor 1.3 s, cmd/meltora-runner 7.9 s.
- No regressions in S1 to S6 in this run.
- CHANGELOG unchanged. This is correct: FU-1 is internal hardening, FU-3 is a test, and the zoned-literal refusal in FU-2 is not observable through the hosts on the allowlist.
- There is no tag, `feat/runner-16r` is not on the remote, and the follow-ups are uncommitted.

Verdict: `done`.

### FU-4 preview address policy

9 December 2026, `develop-implementer`, Opus 5.5, on `d3e5887` (uncommitted). The owner chose option A from the FU-2 netclass questions.

Contract:

- `previewgateway` (default `AllowAddress`) and `previewhost` (`checkRegistryHost`) use `netclass.PublicUnwrappingIPv4` instead of `netclass.Public`.
- Through both callers, tested at the caller level, these forms are refused:
  1. IPv4-compatible (`::127.0.0.1`, `::10.0.0.1`);
  2. IPv4-translated (`::ffff:0:127.0.0.1`);
  3. site-local `fec0::/10` (`fec0::1`);
  4. zoned IPv4-mapped literals (`::ffff:93.184.216.34%eth0`, `::ffff:10.0.0.1%eth0`).
- A public IPv4 address (`93.184.216.34`) and a public IPv6 address (`2606:4700::1111`) still work through both callers. The tests use the existing fakes and redirecting dialers and never reach a real network.
- Existing `previewgateway`, `previewhost` and `previewobserver` tests stay green. `previewobserver` uses only `InDeniedSpecialRange` and is unchanged.
- `netclass.Public` is removed only if nothing uses it and dead-code reasoning applies.

Decision, amended in repair 1 (coordinator): preview egress must be at least as strict as both policies. Both preview callers use `netclass.PublicForPreview`, which is `Public(address) && PublicUnwrappingIPv4(address)`. They now also refuse IPv4-compatible and IPv4-translated addresses that embed a non-public IPv4 address, site-local `fec0::/10` addresses and zoned IPv4-mapped addresses. NAT64 (`64:ff9b::/96`) and 6to4 (`2002::/16`) addresses stay refused. IPv4-compatible and IPv4-translated addresses that embed a public IPv4 address (`::8.8.8.8`, `::ffff:0:8.8.8.8`) are still accepted, because both policies accept them. See "FU-4 repair 1".

Decision: the caller switch alone did not close form 4.

- Both policies call `Unmap` before the zone check (`policy.go:32-33`), and `Unmap` drops the zone of an IPv4-mapped address. FU-2 pinned `::ffff:93.184.216.34%eth0` as accepted by `PublicUnwrappingIPv4`. The FU-2 note that the switch "would close all four" was therefore wrong for form 4.
- The gateway also called `address.Unmap()` before `allowAddress`, so the policy never saw the zone.
- Two changes were needed:
  - `PublicUnwrappingIPv4` refuses any zoned address before it unwraps (`internal/netclass/policy.go:28`). `netclass.Public` and the shared `policy.public` are unchanged, so `TestPublicKeepsItsBehaviour...` still pins today's `Public` results.
  - The gateway checks the policy on the resolved address as returned and unmaps only addresses it keeps (`internal/previewgateway/gateway.go:400-406`). The dial address is unchanged.
- Side effect: the assistant browser proxy (`proxy_address.go:10`, the only other `PublicUnwrappingIPv4` caller) now also refuses a zoned IPv4-mapped literal. FU-2 already made it refuse zoned IPv6 literals. This is stricter, has no meaning for a public DNS answer, and no existing proxy test changes.
- Superseded by repair 1: `netclass.Public` now has a production caller through `PublicForPreview`. Original note: `netclass.Public` is kept. After the switch it has no non-test caller, but `internal/netclass` tests use it as the reference policy (`TestPublicRefusesEveryDeniedClass`, `TestEveryDeniedSpecialRangeIsRefused`, `TestPublicKeepsItsBehaviour...` and the parity test). `scripts/check.sh` has no dead-code step. Removing it would mean deleting those FU-2 tests, so that is left to the owner.

Changes (first pass; repair 1 replaced `PublicUnwrappingIPv4` with `PublicForPreview` in both callers and renamed `TestCheckRegistryHostAppliesTheUnwrappingPolicy` to `TestCheckRegistryHostAppliesThePreviewPolicy`):

- `internal/previewgateway/gateway.go:196`: default `allowAddress = netclass.PublicUnwrappingIPv4`.
- `internal/previewgateway/gateway.go:400-406`: policy check before `Unmap`.
- `internal/previewhost/registry.go:44`: `netclass.PublicUnwrappingIPv4(address)`.
- `internal/netclass/policy.go:28`: `address.Zone() == "" && unwrappingPolicy.public(address)`.
- `internal/netclass/policy_test.go:63,79`: `::ffff:93.184.216.34%eth0` moves from the accept list to the refuse list. `::ffff:10.0.0.1%eth0`, `::ffff:0:8.8.8.8%eth0` and `::8.8.8.8%eth0` are added to the refuse list.

Tests:

- `internal/previewgateway/address_policy_test.go`:
  - `TestConnectRefusesEmbeddedSiteLocalAndZonedFormsUnderTheDefaultPolicy` (`:11`): an allowlisted host resolving to each form gets 403, nothing is dialled, and the log says "no public address".
  - `TestConnectTunnelsToPublicIPv4AndIPv6UnderTheDefaultPolicy` (`:35`): `93.184.216.34`, `::ffff:93.184.216.34` and `2606:4700::1111` tunnel and echo, and exactly `93.184.216.34:443` or `[2606:4700::1111]:443` is dialled.
- `internal/previewhost/registry_address_policy_test.go`:
  - `TestDeployRefusesARegistryThatResolvesToAnEmbeddedSiteLocalOrZonedForm` (`:30`): `Docker.Deploy` fails in the pull phase, tears down and pulls nothing.
  - `TestDeployPullsFromARegistryWithAPublicIPv4OrIPv6Address` (`:45`): deploy succeeds and images are pulled.
  - `TestCheckRegistryHostAppliesTheUnwrappingPolicy` (`:62`): the same forms directly on `checkRegistryHost`. Public IPv4, IPv6 and mapped IPv4 are accepted.

Red, then green:

- Against `d3e5887`: all four forms (five literals, `::127.0.0.1`, `::10.0.0.1`, `::ffff:0:127.0.0.1`, `fec0::1` and `::ffff:93.184.216.34%eth0`) failed in both callers. The gateway returned `status = 200`, `Deploy` returned `Kind:deployed`, and `checkRegistryHost` accepted them. `::ffff:10.0.0.1%eth0` was already refused, and the public cases passed.
- After the caller switch only: forms 1 to 3 passed. `::ffff:93.184.216.34%eth0` still failed in both callers.
- After the netclass zone check, `previewhost` and `netclass` passed. The gateway still returned 200 for the zoned mapped literal until the policy check moved before `Unmap`. This intermediate state doubles as a mutation proof for each of the two fixes.
- The netclass test change failed first (`PublicUnwrappingIPv4(::ffff:93.184.216.34%eth0) accepted`) and passed after the `policy.go:28` change.
- Green: `go test -count=1 ./internal/netclass/... ./internal/previewgateway/... ./internal/previewhost/... ./internal/previewobserver/...` passed (237). `-run 'TestPublicAddress|TestProxy|TestThePage|TestAnAllowedPage' ./internal/assistantbrowser/` passed (27).

Other `netclass.Public` callers (before repair 1): none. The only non-test references were `previewgateway/gateway.go:196` and `previewhost/registry.go:44`. `assistantbrowser/proxy_address.go:10` already used `PublicUnwrappingIPv4`.

Checks:

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec`: exit 0. govulncheck: 0 reachable vulnerabilities. gosec: clean.
- Race through `heavy` (`go test -count=1 -race` on netclass, previewgateway, previewhost, previewobserver, assistantbrowser and daemon): all ok, no data race. Times: netclass 1.0 s, previewgateway 2.5 s, previewhost 3.0 s, previewobserver 1.7 s, assistantbrowser 75.4 s, daemon 285.8 s. The lock first waited behind another session's `pnpm test` and was not bypassed. `MELTORA_RUNNER_REAL_CHROMIUM` was not set, so the real-Chromium tests skipped. FU-4 does not touch the browser.

CHANGELOG: one `### Changed` entry under v0.5.4, mirrored as "Preview address policy" in `release-0.5.4.md`.

Changed paths:

- `CHANGELOG.md`
- `docs/development/release-0.5.4.md`
- `docs/development/runner-16r.md`
- `internal/netclass/policy.go`
- `internal/netclass/policy_test.go`
- `internal/previewgateway/gateway.go`
- `internal/previewgateway/address_policy_test.go` (new)
- `internal/previewhost/registry.go`
- `internal/previewhost/registry_address_policy_test.go` (new)

FU-4 status: `done` (reviewed 9 December 2026 as `changes_requested`; repaired the same day; re-reviewed the same day as `done`; see "FU-4 review", "FU-4 repair 1" and "FU-4 re-review")

### FU-4 review

9 December 2026, fresh `develop-reviewer`, Opus 5.5. Scope: FU-4 on the uncommitted tree on `d3e5887` (`git diff d3e5887` plus the two untracked test files), plus regressions in the assistant browser proxy and S1 to S6. The verdict is based on the owner's option A, the source and my own probes, not on the implementation summary. Probes lived only in the session scratchpad and ran with `go test -overlay`. No source file was changed.

| Requirement | Status | Source | Evidence |
| --- | --- | --- | --- |
| Gateway default policy is `PublicUnwrappingIPv4` | implemented | `internal/previewgateway/gateway.go:194-197` | Mutant M1 (default back to `netclass.Public`) fails `TestConnectRefusesEmbeddedSiteLocalAndZonedFormsUnderTheDefaultPolicy` with `status = 200` on 5 of 6 forms. |
| Registry check uses `PublicUnwrappingIPv4` | implemented | `internal/previewhost/registry.go:43-46` | Mutant M2 (back to `netclass.Public`) fails `TestDeployRefuses...` on all five forms that `Public` accepted, and `TestCheckRegistryHostAppliesTheUnwrappingPolicy`. |
| Four forms refused through both callers | implemented | gateway `address_policy_test.go:11-33`; previewhost `registry_address_policy_test.go:12-19,30-43,62-70` | IPv4-compatible (`::127.0.0.1`, `::10.0.0.1`), translated (`::ffff:0:127.0.0.1`), site-local (`fec0::1`), zoned mapped (`::ffff:93.184.216.34%eth0`, `::ffff:10.0.0.1%eth0`). The gateway asserts 403, no dial and the log reason; the host asserts a pull-phase failure, teardown and no pull. |
| Public IPv4 and IPv6 still work through both callers | implemented | gateway `address_policy_test.go:35-53`; previewhost `registry_address_policy_test.go:45-60,71-78` | The gateway tunnels and echoes for `93.184.216.34`, `::ffff:93.184.216.34` and `2606:4700::1111` and dials exactly the unmapped form. Deploy succeeds and pulls for `93.184.216.34` and `2606:4700::1111`. |
| One accurate CHANGELOG 0.5.4 line | partial | `CHANGELOG.md:29-33`; `release-0.5.4.md:28-30` | Present, but incomplete and partly imprecise. See FU4-F1. |
| `netclass.Public` unchanged | implemented | `netclass.go` has no diff; `policy.go` changes only the `PublicUnwrappingIPv4` wrapper (`:28`) | Overlay probe: `Public` compared with a verbatim d3e5887 reconstruction on 45,130 addresses (13 inner IPv4 addresses in every embedded form, with and without zones, plus 3,000 random addresses in each of eight prefixes, zoned and not): 0 differences. `TestPublicKeepsItsBehaviour...` still passes. |
| `previewobserver` unchanged | implemented | `git diff d3e5887 -- internal/previewobserver` is empty; it still uses only `InDeniedSpecialRange` (`target.go:113`) | |
| No real network access in tests | implemented | `gateway_test.go:52-65` (`redirectDialer` records the address and dials the loopback echo server); `docker_test.go:111-165` (fake engine, fake lookup, `httptest` health server) | The new tests use only fake resolvers and lookups. |

Decision 1, the zone refusal in `PublicUnwrappingIPv4` (`policy.go:28`): correct, and it breaks nothing legitimate.

- It is needed. `Unmap` drops the zone of an IPv4-mapped address, so `policy.public` (`:32-33`) never saw it. Mutant M3, without the zone check, fails `TestPublicUnwrappingIPv4RefusesTheBrowserProxyClasses`, the gateway zoned-mapped case, both previewhost zoned-mapped cases and `TestCheckRegistryHost...`.
- My probe shows the only change to `PublicUnwrappingIPv4` against d3e5887 is the zoned IPv4-mapped class (for example `::ffff:93.184.216.34%eth0`). Every other zoned address was already refused after `Unmap`.
- A resolver does not return a zone for a public DNS answer. Go's resolver sets a zone only from an IPv6 scope ID, which glibc fills in for scoped (link-local) results, or from a literal zone in `/etc/hosts`. A zoned IPv4-mapped entry would be an odd local hosts entry, and refusing it is a safe failure.
- Browser proxy: it already stripped zones before dialling (`proxy_target.go:47`, `addr.WithZone("").Unmap()`), so a zone never chose an interface there. After FU-4 that `WithZone("")` cannot see a zone, but it is harmless defence in depth. `TestPublicAddress*` and `TestProxy*` (27) pass, and M3 passes the assistantbrowser tests. The proxy therefore has no own test for zoned mapped literals; the netclass table covers it (FU4-N2).

Decision 2, check before unmap in the gateway (`gateway.go:399-407`): correct.

- Every address that the gateway stores in `kept` has passed `g.allowAddress` in the form the resolver returned it. `Unmap` only turns a checked, zone-free mapped address into its IPv4 form, which the policy has already classified because it unmaps internally.
- `checkedAddresses` is the only producer of addresses for `dialFirst`, which the CONNECT path (`:308-312`) and the plain-HTTP forward path (`:358-363`) both use. The only other dial is the configured `IngressTarget` (`:273`), which is not resolved. No path dials or stores an unchecked address.
- Mutant M4 (unmap before the check, as before) fails the gateway zoned-mapped case with `status = 200`. Mutant M5 (no unmap of kept addresses) fails `TestConnectTunnelsToPublicIPv4AndIPv6...` with `dialed = [[::ffff:93.184.216.34]:443]`, so the mapped public IPv4 case is pinned to the unmapped dial.
- The custom `AllowAddress` test seams (`gateway_test.go:224,550,615,822`, `egress_only_test.go:20`, `egress_listen_test.go:135`) compare with plain addresses that the fake resolvers return unmapped, so the order change does not affect them. All 237 tests in the four preview and netclass packages pass.

Findings:

- **FU4-F1 (blocking, documentation).**
  - Evidence: the preview callers' accept set also grew, and nothing says so. My probe compared `Public` (the old preview policy) with `PublicUnwrappingIPv4` and found these differences:
    - now refused: zoned mapped, IPv4-compatible and translated forms with a non-public inner address, and site-local;
    - now accepted: NAT64 `64:ff9b::/96` and 6to4 `2002::/16` addresses whose embedded IPv4 address is public, for example `64:ff9b::5db8:d822` and `2002:808:808::1`. `Public` refused both prefixes as a whole through `DeniedSpecialRanges`.

    So the gateway now dials `[64:ff9b::808:808]:443`, and a registry that resolves to one of these addresses now passes. The risk is low, because the inner IPv4 address is classified by the same rules, so `64:ff9b::a9fe:a9fe` and `2002:a00:1::1` are still refused. It is still a loosening of an egress policy. The CHANGELOG line (`CHANGELOG.md:31-33`), the release note (`release-0.5.4.md:30`) and the FU-4 decision do not mention it. The CHANGELOG also says that "IPv4-compatible, IPv4-translated" addresses are refused, but `::8.8.8.8` and `::ffff:0:8.8.8.8` are still accepted. Only those forms with a non-public inner address are refused.
  - Correction: reword the CHANGELOG line and the release note, for example: "The preview gateway and the preview image registry check now classify addresses like the assistant browser proxy. They refuse site-local and zoned addresses and IPv4-compatible or IPv4-translated addresses whose embedded IPv4 address is not public. They now accept NAT64 (`64:ff9b::/96`) and 6to4 (`2002::/16`) addresses whose embedded IPv4 address is public; before, they refused them." Record the loosening in the FU-4 decision. Add caller-level cases for it in the gateway test: `64:ff9b::808:808` tunnels and dials `[64:ff9b::808:808]:443`, and `64:ff9b::a00:1` and `2002:a9fe:a9fe::1` are refused. If the owner does not want the loosening for the preview callers, the alternative is a preview wrapper that also refuses `64:ff9b::/96` and `2002::/16`. That is a decision for the owner; option A as written implies the loosening.
  - Verification: the CHANGELOG and release note name both the refused and the newly accepted classes. The new gateway cases fail under mutant M1 (`netclass.Public` refuses `64:ff9b::808:808`, so the status is not 200) and pass on the fixed tree.
- **FU4-N1 (non-blocking).** `netclass.Public` has no non-test caller after FU-4. Recommendation: remove it after 0.5.4 rather than keep it. A second, weaker exported policy invites a future caller to choose the wrong one. Keep `DeniedSpecialRanges` and `InDeniedSpecialRange`, which `previewobserver` uses. Move the reference behaviour that the FU-2 tests need into an unexported test helper, or retire those characterization tests. Keeping it for 0.5.4 is acceptable.
- **FU4-N2 (non-blocking).** No assistant browser test covers the new refusal of zoned mapped literals; M3 passes `./internal/assistantbrowser/`. The netclass table covers it, so a proxy-level case (for example `verifiedTargets` with `::ffff:93.184.216.34%eth0` returns `errNonPublicAddress`) would be optional.
- **FU4-N3 (context, non-blocking).** `previewobserver` still refuses `64:ff9b::/96` and `2002::/16` as a whole through `InDeniedSpecialRange`, while the gateway now accepts them with a public inner address. The two serve different targets, so this is not a defect. Settle it together with FU4-F1.

Mutants (overlay, one production change each, all killed):

- M1: gateway default `netclass.Public`. Fails the gateway refusal test with `status = 200` on 5 of 6 forms.
- M2: registry `netclass.Public`. Fails `TestDeployRefuses...` on 5 forms and `TestCheckRegistryHost...`.
- M3: no zone check in `PublicUnwrappingIPv4`. Fails netclass, gateway and previewhost tests on the zoned mapped literal.
- M4: gateway unmaps before the check. Fails the gateway zoned-mapped case with `status = 200`.
- M5: gateway keeps the mapped form. Fails the public tunnel test with `dialed = [[::ffff:93.184.216.34]:443]`.

Checks (9 December 2026):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec`: exit 0. govulncheck: 0 reachable vulnerabilities.
- `go test -count=1 ./internal/netclass/... ./internal/previewgateway/... ./internal/previewhost/... ./internal/previewobserver/...`: 237 passed. `-run 'TestPublicAddress|TestProxy|TestThePage|TestAnAllowedPage' ./internal/assistantbrowser/`: 27 passed.
- Race run through `heavy` with `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome` on netclass, previewgateway, previewhost, previewobserver, assistantbrowser and daemon: all ok, with no data race. The real-Chromium tests ran. Times: netclass 1.0 s, previewgateway 2.5 s, previewhost 3.1 s, previewobserver 2.0 s, assistantbrowser 92.4 s, daemon 284.3 s. The run first waited for another session's `pnpm test` to release the lock, and the lock was never bypassed.
- No regressions in the assistant browser proxy or S1 to S6 in this run. There is no tag and no commit; FU-4 is uncommitted.

Verdict: `changes_requested`. Only FU4-F1 blocks, and it needs a documentation fix and tests. The code changes for option A are correct.

### FU-4 repair 1

9 December 2026, `develop-implementer`, Opus 5.5, one directed repair pass for FU4-F1 on the uncommitted tree on `d3e5887`.

Decision (coordinator): the loosening for NAT64 and 6to4 is not wanted. Preview egress must be at least as strict as both `Public` and `PublicUnwrappingIPv4`. The reviewer's alternative (a preview wrapper) was chosen, written as the conjunction of the two policies.

Changes:

- `internal/netclass/preview_policy.go:5-7` (new): `PublicForPreview(address) = Public(address) && PublicUnwrappingIPv4(address)`. `Public` and `PublicUnwrappingIPv4` are unchanged.
- `internal/previewgateway/gateway.go:196`: default `allowAddress = netclass.PublicForPreview`. The FU-4 rule stays: the policy sees the address exactly as resolved, before `Unmap` (`:400-406`).
- `internal/previewhost/registry.go:44`: `netclass.PublicForPreview(address)`.
- The assistant browser proxy still uses `PublicUnwrappingIPv4` (`internal/assistantbrowser/proxy_address.go:10`).
- `CHANGELOG.md:31-36` and `docs/development/release-0.5.4.md:30-31` now state exactly what is refused and that NAT64 and 6to4 stay refused. They say that IPv4-compatible and IPv4-translated forms with a public inner address (`::8.8.8.8`) are still accepted. `Public` accepts `::8.8.8.8` and `::ffff:0:8.8.8.8` (pinned in `TestPublicKeepsItsBehaviour...`), and `PublicUnwrappingIPv4` accepts them too, so the conjunction accepts them. The FU-4 decision above has an amended paragraph.

Tests:

- `internal/netclass/preview_policy_test.go` (new):
  - `TestPublicForPreviewRefusesNAT64And6to4AndTheUnwrappedForms`: `64:ff9b::808:808`, `2002:808:808::1`, `64:ff9b::a00:1`, `2002:a9fe:a9fe::1`, `::127.0.0.1`, `::10.0.0.1`, `::ffff:0:127.0.0.1`, `fec0::1`, `::ffff:93.184.216.34%eth0`, `::ffff:10.0.0.1%eth0` and the invalid address are refused.
  - `TestPublicForPreviewAcceptsPublicAddresses`: `93.184.216.34`, `::ffff:93.184.216.34`, `2606:4700::1111`.
  - `TestPublicForPreviewAcceptsOnlyWhatBothPoliciesAccept`: property check over the seeded `parityAddresses` sample (PCG seed 16, 5), each address bare and with zone `eth0`: `PublicForPreview == Public && PublicUnwrappingIPv4`.
- `internal/previewgateway/address_policy_test.go:19-20`: `64:ff9b::808:808` and `2002:808:808::1` added to `TestConnectRefusesEmbeddedSiteLocalAndZonedFormsUnderTheDefaultPolicy` (403, no dial, "no public address" logged). The public IPv4, mapped and IPv6 tunnel cases are unchanged.
- `internal/previewhost/registry_address_policy_test.go:19-20`: the same two addresses added to the shared list, so `TestDeployRefuses...` (pull-phase failure, teardown, no pull) and `TestCheckRegistryHostAppliesThePreviewPolicy` (renamed from `...TheUnwrappingPolicy`) cover them.

Red, then green:

- Against the FU-4 tree: netclass did not compile (`undefined: PublicForPreview`). The gateway returned `status = 200` for `64:ff9b::808:808` and `2002:808:808::1`. `TestDeployRefuses...` failed for both, and `checkRegistryHost` accepted both.
- Mutant `PublicForPreview = PublicUnwrappingIPv4`: the refusal table failed on `64:ff9b::808:808` and `2002:808:808::1`, and the property check failed.
- Mutant `PublicForPreview = Public`: the refusal table failed on `::127.0.0.1`, `::10.0.0.1`, `::ffff:0:127.0.0.1`, `fec0::1` and `::ffff:93.184.216.34%eth0`, and the property check failed.
- Green with the conjunction: `go test -count=1 ./internal/netclass/... ./internal/previewgateway/... ./internal/previewhost/... ./internal/previewobserver/...` passed (244). `-run 'TestPublicAddress|TestProxy|TestThePage|TestAnAllowedPage' ./internal/assistantbrowser/` passed (27).

Checks:

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `sh scripts/check.sh format names vet vuln sec` (with `pipefail`): exit 0. govulncheck: 0 reachable vulnerabilities. gosec: clean.
- Race run through `heavy` (`go test -count=1 -race` on netclass, previewgateway, previewhost, previewobserver and assistantbrowser): exit 0, all ok, no data race. Times: netclass 1.0 s, previewgateway 2.5 s, previewhost 3.0 s, previewobserver 1.5 s, assistantbrowser 74.5 s. The run waited about 1 h 10 min behind two other sessions' `pnpm test` runs and was never bypassed. `MELTORA_RUNNER_REAL_CHROMIUM` was not set, so the real-Chromium tests skipped. The repair does not touch the browser.

Notes:

- FU4-N1: `netclass.Public` is kept. It now has a production caller through `PublicForPreview`, so the reviewer's removal recommendation no longer applies.
- FU4-N2: the optional assistant browser proxy test for a zoned IPv4-mapped literal was not added. The netclass table still covers it.
- FU4-N3: `previewobserver` refuses `64:ff9b::/96` and `2002::/16` as a whole through `InDeniedSpecialRange`. The preview gateway and registry check now refuse them too, so the preview components agree.

Changed paths in this repair:

- `CHANGELOG.md`
- `docs/development/release-0.5.4.md`
- `docs/development/runner-16r.md`
- `internal/netclass/preview_policy.go` (new)
- `internal/netclass/preview_policy_test.go` (new)
- `internal/previewgateway/gateway.go`
- `internal/previewgateway/address_policy_test.go` (new in FU-4)
- `internal/previewhost/registry.go`
- `internal/previewhost/registry_address_policy_test.go` (new in FU-4)

FU-4 status: `review_ready (repair 1)`

### FU-4 re-review

9 December 2026, fresh `develop-reviewer`, Opus 5.5. Scope: the full FU-4 contract (option A as amended by the coordinator in repair 1) on the uncommitted tree on `d3e5887` (`git diff d3e5887` plus the four untracked files), and regressions in the assistant browser proxy and S1 to S6. Judged from the source, the tests and my own probes, not from the repair summary. Probes and mutants lived only in the session scratchpad and ran through `go test -overlay`. No source file was changed.

| Requirement | Status | Source | Evidence |
| --- | --- | --- | --- |
| `PublicForPreview` is at least as strict as both d3e5887 policies | implemented | `internal/netclass/preview_policy.go:5-7` | Overlay probe: d3e5887 `netclass.go` and `policy.go` copied verbatim (checked with `diff`) into a separate package, compared on 2,034,342 addresses (20,000 random in each of 33 prefixes covering every denied, private, embedded and global range; 6 embedded forms including `64:ff9b:1::/48` with 3,019 inner IPv4 addresses each; every IPv6 address also with zones `eth0` and `1`; every IPv4 address also as mapped and zoned mapped). `PublicForPreview` accepted 193,617, and 0 of them were refused by the old `Public` or the old `PublicUnwrappingIPv4`. |
| The four forms are refused | implemented | same | Addresses the old `Public` accepted and `PublicForPreview` now refuses fall into exactly four classes: IPv4-compatible with a non-public inner address (3,240), IPv4-translated with a non-public inner address (3,253), site-local `fec0::/10` (20,029), zoned IPv4-mapped (56,864). Nothing else became stricter. |
| Gateway uses `PublicForPreview`, checks before `Unmap`, dials only checked addresses | implemented | `internal/previewgateway/gateway.go:194-197,398-407`; dials at `:312`, `:363` via `dialFirst` (`:424-428`) only from `checkedAddresses`; the only other dial is the configured `IngressTarget` (`:273`), which is never resolved | Mutants M-C and M-E below. |
| Registry check uses `PublicForPreview` | implemented | `internal/previewhost/registry.go:44`, called from `docker.go:280` | Mutants M-F and M-G below. |
| Each refusal tested through both callers | implemented | gateway `address_policy_test.go:11-33` (403, no dial, "no public address"); previewhost `registry_address_policy_test.go:12-21,30-43` (pull-phase failure, teardown, no pull) and `:62-70` (`checkRegistryHost`) | Cases: `::127.0.0.1`, `::10.0.0.1`, `::ffff:0:127.0.0.1`, `fec0::1`, `::ffff:93.184.216.34%eth0`, `::ffff:10.0.0.1%eth0`, plus NAT64 `64:ff9b::808:808` and 6to4 `2002:808:808::1`. |
| Public IPv4 and IPv6 still work | implemented | gateway `address_policy_test.go:35-53`; previewhost `registry_address_policy_test.go:45-60,71-78` | `93.184.216.34` dials `93.184.216.34:443`, `::ffff:93.184.216.34` dials the unmapped `93.184.216.34:443`, `2606:4700::1111` dials `[2606:4700::1111]:443`, all tunnel and echo. Deploy pulls for public IPv4 and IPv6; `checkRegistryHost` also accepts the mapped form. |
| `Public` and `PublicUnwrappingIPv4` unchanged except the zone refusal | implemented | `netclass.go` has no diff; `policy.go:28` is the only change | Same probe: `Public` differs from d3e5887 on 0 addresses. `PublicUnwrappingIPv4` differs on 56,864 addresses, all zoned, all now refused, all IPv4-mapped (every other zoned address was already refused after `Unmap`). |
| CHANGELOG 0.5.4 and release note accurate | implemented | `CHANGELOG.md:29-36`; `release-0.5.4.md:28-31` | Each claim matches the probe: the four new refusals, NAT64 and 6to4 still refused, `::8.8.8.8` and `::ffff:0:8.8.8.8` still accepted (probe spot checks). The proxy's own zone refusal needs no line, because the assistant browser is new in 0.5.4. |
| No real network access in tests | implemented | new tests use the existing fake resolvers, the recording `redirectDialer` and the fake engine and lookup | |
| previewobserver unchanged | implemented | `git diff d3e5887 -- internal/previewobserver internal/assistantbrowser` is empty | |
| Assistant browser proxy keeps `PublicUnwrappingIPv4` | implemented | `internal/assistantbrowser/proxy_address.go:10` | The only non-test callers of the three policies are this line, `gateway.go:196` and `registry.go:44`. |

Mutants (overlay, one production change each, all killed):

- M-A `PublicForPreview = Public`: fails `TestPublicForPreviewRefuses...`, the parity property test, the gateway refusal test, `TestDeployRefuses...` and `TestCheckRegistryHost...`.
- M-B `PublicForPreview = PublicUnwrappingIPv4`: fails the same five tests (on NAT64 and 6to4).
- M-C gateway unmaps before the check: fails `TestConnectRefusesEmbeddedSiteLocalAndZonedFormsUnderTheDefaultPolicy` (zoned mapped case).
- M-D zone check removed from `PublicUnwrappingIPv4`: fails `TestPublicUnwrappingIPv4RefusesTheBrowserProxyClasses`, `TestPublicForPreviewRefuses...`, the gateway refusal test, `TestDeployRefuses...` and `TestCheckRegistryHost...`.
- M-E gateway default `netclass.Public`: fails the gateway refusal test.
- M-F registry `netclass.PublicUnwrappingIPv4`: fails `TestDeployRefuses...` and `TestCheckRegistryHost...`.
- M-G registry `netclass.Public`: fails the same two.

Checks (9 December 2026):

- `gofmt -l .`: empty. `go vet ./...`: clean.
- `go test -count=1` on netclass, previewgateway, previewhost and previewobserver: ok. `-run 'TestPublicAddress|TestProxy|TestThePage|TestAnAllowedPage' ./internal/assistantbrowser/`: ok.
- `sh scripts/check.sh format names vet vuln sec` with `pipefail`: exit 0; govulncheck reports 0 reachable vulnerabilities.
- Through `heavy`, `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome go test -count=1 -race` on netclass, previewgateway, previewhost, previewobserver, assistantbrowser and daemon: exit 0, all ok, no data race. Times: 1.0 s, 2.5 s, 3.1 s, 1.8 s, 85.5 s, 299.2 s. The run waited behind another session's `pnpm test` and the lock was not bypassed. The run was not verbose, so I did not count the real-Chromium tests individually. The assistantbrowser time (85.5 s, compared with 74.5 s in repair 1 without Chromium) suggests they ran.

Findings:

- **FU4R-N1 (non-blocking, record hygiene).** The original "FU-4 preview address policy" contract and "Changes" list still name `netclass.PublicUnwrappingIPv4` for both callers and `TestCheckRegistryHostAppliesTheUnwrappingPolicy`. The note "`netclass.Public` is kept ... no non-test caller" is also stale. The amended decision paragraph and "FU-4 repair 1" supersede these lines. Correction: when committing, mark those lines as superseded or update them to `PublicForPreview`. Verification: a reader of that section alone finds the current policy name.
- **FU4R-N2 (non-blocking, carried over from FU4-N2).** No assistant browser test covers the zoned IPv4-mapped refusal; mutant M-D passes `./internal/assistantbrowser/`. The netclass table covers it.

No blocking findings. FU4-F1 is resolved: the NAT64 and 6to4 loosening is gone, and the documentation now matches the behaviour.

Verdict: `done`.

FU-4 status: `done` (re-reviewed 9 December 2026 after repair 1; see "FU-4 re-review")

### FU-5 chromium path ownership

9 December 2026, `develop-implementer`, Opus 5.5, on `b93426d` (uncommitted). Source: review notes FU-N1 and FU4R-N2.

Contract:

- **FU5-01.** `ValidateChromiumPath` refuses a binary owned by the runner's effective uid. Unit test first.
- **FU5-02.** `ValidateChromiumPath` refuses a binary whose directory the runner can write, so the runner cannot swap the file. Decide and record whether only the parent or every ancestor is checked, and how symbolic links are handled. A root-owned binary in root-owned directories (`/usr/bin/google-chrome` when present) still passes; the test skips when no such binary exists.
- **FU5-03.** An assistant browser proxy test proves that a CONNECT to a zoned IPv4-mapped literal (`[::ffff:93.184.216.34%eth0]:443`) is refused before any dial.
- **FU5-04.** The FU-3 daemon sentinel test, whose `chromium_path` is a runner-owned 0500 wrapper, keeps running without any production exception, exported seam, environment override or flag that could loosen the check.
- **FU5-05.** `CHANGELOG.md` 0.5.4 and the operator docs that describe `chromium_path` say that the binary must not be owned or writable by the runner user, nor sit in a directory the runner can write. Doctor and probe messages stay non-secret.

Decisions:

- **Every directory, not only the parent (FU5-02).** The runner can replace a file through any directory on its path that it can write or that it owns (an owner can `chmod` a 0555 directory back to writable). Checking only the parent would leave a writable grandparent able to rename the whole subtree. So `/` and every directory the lookup steps into must be neither owned by the effective uid nor writable (`access(W_OK)`) by the runner.
- **No sticky-bit exception.** A sticky directory such as `/tmp` stays refused. A sticky bit would only stop the runner from renaming entries it does not own; it does not stop it from creating a missing entry, and a Chromium binary has no reason to live under a world-writable directory. The strict rule is simpler and loses nothing for a system package.
- **Ownership means the effective uid.** `runnerControls` (`launcher_linux.go:25-31`) returns true when the `Stat_t` owner equals `os.Geteuid()`, when `access(W_OK)` succeeds, or when the owner cannot be read. On other platforms it always returns true, so the path is always refused there, as before (the browser is Linux-only).
- **Symbolic links: every directory a link passes through.** The contract named `EvalSymlinks` plus the resolved target's ancestors. That alone misses the directory that holds an intermediate link: `/usr/bin/google-chrome` points to `/etc/alternatives/google-chrome`, which points to `/opt/google/chrome/google-chrome`, and a writable `/etc/alternatives` would let the runner retarget the middle link while the final target and its ancestors still look safe. `resolveChromiumPath` (`chromium_path.go`) therefore resolves the path one component at a time with `Lstat` and `Readlink`, checks `/` and every directory it steps into (including the directory of each link and every ancestor of the final target), refuses more than 40 links, and requires the final entry to be a regular, executable file that the runner does not control. `ValidateChromiumPath` (`launch_spec.go:62-72`) then also runs `filepath.EvalSymlinks` and refuses unless both resolutions agree. Launch still execs the configured path; because every directory the lookup passes through is safe, the runner cannot change what it resolves to.
- **The check is shared.** `LaunchChromium` and `Probe` both call `ValidateChromiumPath`, so the session launch, the daemon readiness probe and `doctor` apply the same rule. The probe and doctor still report only the step name `chromium_path`, never a path or the reason. The error text (`launch_spec.go:11`) names the rule and is never shown with a path.
- **Test seam.** `resolveChromiumPath` takes an unexported `chromiumPathHost` (`inspect`, `readlink`) so the unit tests can model a root-owned tree without root. Production code only passes `systemChromiumPathHost`; the seam is unexported and not reachable from another package.

FU5-04: resolved with the coordinator's option 1, a build-tag seam. See "FU-5 decision (FU5-04)" below.

Tests:

- `internal/assistantbrowser/chromium_path_test.go` (fake tree, all platforms):
  - `TestChromiumPathAcceptsARootOwnedBinaryInRootOwnedDirectories`: `/usr/bin/chromium`, the alternatives chain `/usr/bin/google-chrome` → `../../etc/alternatives/gc` → `/opt/google/chrome/gc`, and `/usr/bin/../bin/chromium`, each with the expected resolved path.
  - `TestChromiumPathRefusesABinaryOwnedByTheRunner` (FU5-01): a runner-owned, not writable, executable binary in root-owned directories.
  - `TestChromiumPathRefusesABinaryTheRunnerCanWrite`.
  - `TestChromiumPathRefusesABinaryInADirectoryTheRunnerControls` (FU5-02): writable parent, runner-owned parent, writable grandparent, runner-owned ancestor, writable `/`.
  - `TestChromiumPathChecksEveryDirectoryALinkPassesThrough`: link target in a writable directory, link target ancestor runner-owned, intermediate link in a writable `/etc/alternatives`, runner-owned link target, a link into the runner's home, and a link in the runner's home pointing to a safe binary.
  - `TestChromiumPathRefusesMalformedTargets`: empty, relative, a directory, a trailing slash, missing, not executable, a link loop, a non-regular file, a dangling link, and a path below a regular file.
- `internal/assistantbrowser/chromium_path_linux_test.go` (real filesystem):
  - `TestRunnerControlsARunnerOwnedFileItCannotWrite` (FU5-01): a runner-owned 0500 file and a runner-owned 0555 directory count as runner-controlled even though `access(W_OK)` fails.
  - `TestValidateChromiumPathRefusesARunnerOwnedReadOnlyBinary`: the FU-N1 case, a 0500 file in `t.TempDir()`.
  - `TestValidateChromiumPathRefusesALinkInARunnerWritableDirectory`: a symlink in `t.TempDir()` to a system executable is refused while the target itself passes.
  - `TestValidateChromiumPathAcceptsARootOwnedBrowserInRootOwnedDirectories`: the first root-owned binary among `/usr/bin/google-chrome`, `/usr/bin/chromium` and `/usr/bin/chromium-browser` passes. It skips when none exists or when the tests run as root.
- `internal/assistantbrowser/launch_test.go`: `TestValidateChromiumPath` now uses a root-owned system executable as the good path and adds the runner-owned 0555 file to the refused cases.
- `internal/assistantbrowser/probe_test.go`: `probeChromium` returns a root-owned system executable (`/usr/bin/true`, `/bin/true`, `/usr/bin/env` or `/bin/sh`, the first that passes) instead of a file in `t.TempDir()`. Launch is faked in these tests, so the binary never runs. The helper skips when the tests run as root, because a root runner controls every file.
- `internal/assistantbrowser/proxy_zone_test.go` (FU5-03):
  - `TestProxyRefusesAConnectToAZonedIPv4MappedLiteralBeforeAnyDial`: `CONNECT [::ffff:93.184.216.34%25eth0]:443` gets 403 with one `blocked_by_policy` refusal, and the raw form `[::ffff:93.184.216.34%eth0]:443` gets 400 (the request line is not a valid URI). Neither dials, even though the scripted network answers both literals with the zoned address and routes the public address to an echo server.
  - `TestProxyRefusesAnAllowedHostThatResolvesToAZonedIPv4MappedAddressBeforeAnyDial` (FU4R-N2): the allowlisted `cdn.assets.test` resolving to `::ffff:93.184.216.34%eth0` gets 403, one refusal and no dial.

Red, then green:

- Before the implementation the package did not compile (`undefined: pathKind`).
- Mutants (`go test -overlay`, one production change each):
  - M1, `runnerControls` without the uid comparison: `TestRunnerControlsARunnerOwnedFileItCannotWrite` fails ("a runner-owned 0500 file is not treated as runner-controlled").
  - M2, directories not checked in `resolveChromiumPath`: `TestChromiumPathRefusesABinaryInADirectoryTheRunnerControls`, `TestChromiumPathChecksEveryDirectoryALinkPassesThrough` and `TestValidateChromiumPathRefusesALinkInARunnerWritableDirectory` fail.
  - M3, the `b93426d` `ValidateChromiumPath` (stat plus `access(W_OK)` only): `TestValidateChromiumPathRefusesARunnerOwnedReadOnlyBinary`, `TestValidateChromiumPathRefusesALinkInARunnerWritableDirectory` and `TestValidateChromiumPath` ("runner-owned accepted") fail. This is the pre-change behaviour, so these tests are red against `b93426d`.
  - Proxy M-Z, zone check removed from `PublicUnwrappingIPv4`: the allowed-host test fails with status 200. The literal test still passes because the host policy refuses an IP literal first.
  - Proxy M-L, host policy accepts any IPv6 literal: both proxy tests pass, because the address check refuses the zone.
  - Proxy M-Z plus M-L: both fail with status 200. The literal is therefore refused by two independent layers.
- Green: see Checks.

#### FU-5 decision (FU5-04)

Decision (coordinator, 9 December 2026): option 1, a build-tag seam. Reason: it keeps the FU-3 coverage of the daemon journal, its WAL, the closed state directory and the support bundle against a real Chromium, and a release binary contains no seam because no release path passes the tag.

What was built:

- `internal/assistantbrowser/realchromium_seam.go`, first line `//go:build meltora_realchromium`, exports one function: `WithRealChromiumTestRoutes(cfg Config, routes map[string]string, certificatePin string) (Config, error)`. It returns a copy of `cfg` with an in-memory network (each routed host resolves to its own public `93.184.216.x` address, and only those addresses dial their local target) and the test certificate pin. It does not set `launch`, so the session still runs `LaunchChromium` with the real binary and the full `ValidateChromiumPath` check. It reads no environment and has no runtime switch. It refuses an empty route set, more than 250 routes, a route without a port, an IP-literal route host and a target that is not `host:port`.
- `internal/assistantbrowser/realchromium_seam_test.go` (same tag) tests the routing, the copy semantics and the refusals.
- The daemon sentinel test no longer writes a wrapper. Its `chromium_path` is the real `MELTORA_RUNNER_REAL_CHROMIUM` binary, so the daemon readiness probe runs the real `Probe` against it. `realSentinelSessions` builds the manager:
  - `internal/daemon/assistant_browser_real_seam_test.go` (`//go:build linux && meltora_realchromium`) takes the production `assistantBrowserManagerConfig`, sweeps profiles as `newAssistantBrowserSessions` does, applies `WithRealChromiumTestRoutes` for `edge.example.com:443` and the login server's SPKI pin, and calls `assistantbrowser.NewManager`;
  - `internal/daemon/assistant_browser_real_noseam_test.go` (`//go:build linux && !meltora_realchromium`) skips with "the real-Chromium daemon sentinel needs a test build with -tags meltora_realchromium; release builds never carry that tag".
- The stale skip message is gone. When `MELTORA_RUNNER_REAL_CHROMIUM` names a binary that fails the path check, the test now says it "must name an executable Chromium binary that the test user neither owns nor can write, in directories it neither owns nor can write".

Release guard (form chosen: a Go test, not a `check.sh` step):

- Release paths checked: `.goreleaser.yml` has no `tags` or `flags`; `.github/workflows/*.yml`, `scripts/` and `packaging/` never pass `-tags`, and there is no Makefile.
- `internal/assistantbrowser/realchromium_release_guard_test.go` (untagged) has two tests:
  - `TestTheRealChromiumSeamOnlyBuildsWithItsTag` parses the seam's `//go:build` line with `go/build/constraint` and fails if it is satisfied without `meltora_realchromium`;
  - `TestNoReleaseOrPackagingPathPassesTheRealChromiumTag` reads every regular file under `.goreleaser.yml`/`.goreleaser.yaml`, `Makefile`, `.github/`, `scripts/` and `packaging/` and fails on any line that names the tag.
- Why a test: `check.sh test` runs it in `checks.yml` and in `release.yml` before GoReleaser. A new `check.sh` step would need `release.yml` changed, and `packaging/tests/published_tag_test.sh` pins that workflow line. A `go tool nm` check cannot work on the release binary, because GoReleaser links with `-s -w`, so it has no symbol table.
- Mutants: with the constraint changed to `meltora_realchromium || linux`, the first test fails ("the seam builds without the meltora_realchromium tag"). With a temporary `packaging/scripts/zz-fu5-guard-mutant.sh` that runs `go build -tags meltora_realchromium`, the second test fails and names the file and line. Both mutants were reverted; the temporary file was removed.

The options considered before the decision:

The FU-3 sentinel test (`internal/daemon/assistant_browser_real_sentinel_test.go`) reached the local TLS login page only because its `chromium_path` was a wrapper that appended `--proxy-server=direct://`, a host-resolver rule and the test SPKI pin. The wrapper was a runner-owned 0500 file in a runner-owned temporary directory, so FU5-01 and FU5-02 refuse it, and the test skipped.

No option inside package `daemon` keeps the test without changing production code:

- The real `chromium_path` passes the check, and the daemon readiness probe can run against it. But a session launched by the real manager uses only the policy flags and the runner proxy, whose real resolver refuses any non-public address. The local login page is on loopback, so the session cannot reach it.
- The only seams that redirect the browser are unexported fields of `assistantbrowser.Config` (`launch`, `network`, `testCertificatePin`). Package `daemon` cannot set them, and `export_test.go` files are visible only to the package's own tests.
- A wrapper that passes the check would need to be owned by another user, for example root, outside the test.

Options given to the coordinator (option 1 was chosen):

1. **Build-tag seam.** A file in `internal/assistantbrowser` with `//go:build meltora_realchromium` exports one function that returns a `Config` with the test network and certificate pin set. The daemon test file gets the same tag, and the real-Chromium runs add `-tags meltora_realchromium`. Release builds do not set the tag, so the symbol does not exist in a production binary, and there is no runtime switch. It is still an exported seam when the tag is set, and a check that the release workflow never passes the tag would be needed.
2. **Root-owned test wrapper installed once per host.** An administrator installs a fixed wrapper, for example `/usr/local/libexec/meltora-runner-test-chromium`, owned by root, that appends fixed flags: a fixed loopback port, a fixed host-resolver rule and the SPKI pin of a test-only certificate embedded in the test. The test listens on that port with that certificate. There is no production change, but it needs `sudo` once per host, a free fixed port and a test key in the repository, and CI cannot run it.
3. **Move the scan into `internal/assistantbrowser`.** That package can set its own unexported fields. A sentinel test there can cover the manager's events and debug logs, but not the daemon journal, WAL, closed state or support bundle. That loses most of what FU-3 proved, so it is listed only for completeness.
4. **Accept the skip.** The test keeps skipping until one of the options above is chosen. The FU-3 evidence applies to `b93426d`. FU-5 changes only the path check, which runs before launch and does not touch the sign-in, masking, journal or logging code that the sentinel test covers.

`go:linkname` from the daemon test into an unexported variable was considered and rejected: it depends on unsupported linker behaviour and is no clearer than option 1.

#### FU-5 checks

- `go build ./...`, `go vet ./...` and `GOOS=darwin GOARCH=arm64 go vet ./...`: clean. `gofmt -l .`: empty.
- `sh scripts/check.sh format names vet`: exit 0.
- gosec (the cached `~/go/bin/gosec`, run with `GOPROXY=off`, same flags as `check.sh sec`): 0 issues. The first run flagged G115 on `uint32(os.Geteuid())`; the comparison now widens both sides to `int64`.
- govulncheck was not run. It queries the external vulnerability database, and this task does not allow calls to external services. FU-5 adds no dependency.
- `go test -count=1 ./...` (no race): exit 0 (64 packages ok). One run made at the same time as the heavy race run failed `browsermask` `TestRedactTextIsLinearOnAdversarialInput` on timing ("doubling the text took 72.8ms after 23.9ms"). FU-5 does not touch `browsermask`, and a rerun on an idle CPU passed every package.
- Through `heavy`, `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome go test -count=1 -race` on assistantbrowser, netclass, daemon, doctor, capability, browsermask and cmd/meltora-runner: exit 0, no data race. Times: 94.5 s, 1.0 s, 388.8 s, 1.2 s, 1.7 s, 7.3 s, 21.8 s. The lock was never bypassed.
- Through `heavy`, `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome go test -count=1 -race -v -run Real ./internal/assistantbrowser/ ./internal/daemon/`:
  - all 7 assistantbrowser real-Chromium tests pass on Google Chrome 153.0.8010.36, so the real `/usr/bin/google-chrome` (through `/etc/alternatives` to `/opt/google/chrome`) passes the new check at launch;
  - the daemon sentinel test SKIPped with "the Chromium wrapper is writable by this user" (before the FU5-04 decision);
  - the other daemon `Real` tests (npm, composition) pass.
- FU5-04 checks, after the build-tag seam:
  - `gofmt -l .`: empty. `go build ./...`: clean. `go vet ./...` and `GOOS=darwin GOARCH=arm64 go vet ./...`, each with and without `-tags meltora_realchromium`: clean. `sh scripts/check.sh format names`: exit 0.
  - gosec (cached `~/go/bin/gosec`, `GOPROXY=off`, `-quiet -exclude-generated`) on `./...` with and without the tag: 0 issues, exit 0.
  - `go test -count=1 ./...` (untagged, no race): exit 0, 9,186 tests in 69 packages. Without the tag the daemon sentinel skips with the build-tag message; with `MELTORA_RUNNER_REAL_CHROMIUM` unset it skips with the "set MELTORA_RUNNER_REAL_CHROMIUM" message.
  - Through `heavy`, `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome ~/.local/bin/heavy go test -count=1 -race -tags meltora_realchromium -v -run 'Real|WithRealChromium|RealChromiumSeam|RealChromiumTag' ./internal/daemon/ ./internal/assistantbrowser/`: exit 0, no data race. Daemon `ok` (7.1 s): `TestRealChromiumDaemonKeepsTheSignInSentinelOutOfStateLogsAndSupportBundle` PASS (1.99 s) on Google Chrome 153.0.8010.36, plus the npm and composition `Real` tests. Assistantbrowser `ok` (9.3 s): all 7 real-Chromium tests, both seam tests and both release-guard tests pass. The lock was not bypassed.
  - Not run: the whole daemon and assistantbrowser race suites with the tag. The tag adds only the seam, its test and the daemon helper, and all of them ran above. The earlier untagged race run covers the rest.
- Side effect: `internal/doctor` `TestAssistantBrowserCheckRunsTheRealProbeAgainstAFakeBinary` still passes, but its fake binary in `t.TempDir()` now fails at `chromium_path` instead of `launch`. The test accepts any step and still checks that no path is printed.

CHANGELOG and docs (FU5-05):

- `CHANGELOG.md` v0.5.4 Added has a new bullet with the ownership and directory rule. The assistant browser is new in 0.5.4, so the rule belongs under Added.
- `docs/configuration.md` (the `chromium_path` bullet), `docs/operations.md` (install step 1 and the `chromium_path` doctor step) and `docs/development/release-0.5.4.md` (Platform) state the rule.
- Doctor and the daemon still report only `probe failed at step chromium_path`, with no path or reason.

Changed paths:

- `CHANGELOG.md`
- `docs/configuration.md`
- `docs/operations.md`
- `docs/development/release-0.5.4.md`
- `docs/development/runner-16r.md`
- `docs/TESTING.md` (FU5-04: new "Gated real-Chromium tests" section)
- `internal/assistantbrowser/realchromium_seam.go` (new, FU5-04, tag-only)
- `internal/assistantbrowser/realchromium_seam_test.go` (new, FU5-04, tag-only)
- `internal/assistantbrowser/realchromium_release_guard_test.go` (new, FU5-04)
- `internal/daemon/assistant_browser_real_sentinel_test.go` (FU5-04: wrapper removed, real binary, accurate skip)
- `internal/daemon/assistant_browser_real_seam_test.go` (new, FU5-04, tag-only)
- `internal/daemon/assistant_browser_real_noseam_test.go` (new, FU5-04, untagged skip)
- `internal/assistantbrowser/chromium_path.go` (new)
- `internal/assistantbrowser/chromium_path_test.go` (new)
- `internal/assistantbrowser/chromium_path_linux_test.go` (new)
- `internal/assistantbrowser/proxy_zone_test.go` (new)
- `internal/assistantbrowser/launch_spec.go`
- `internal/assistantbrowser/launcher_linux.go`
- `internal/assistantbrowser/launcher_other.go`
- `internal/assistantbrowser/launch_test.go`
- `internal/assistantbrowser/probe_test.go`

Candidate coverage for review: FU5-01, FU5-02, FU5-03 and FU5-05 are implemented with tests. FU5-04 uses the coordinator's build-tag seam. With `-tags meltora_realchromium`, the daemon sentinel passes against real Google Chrome. Without the tag, it skips with an accurate message. Two untagged tests guard the seam's build constraint and the release and packaging paths. The FU5-04 contract text above ("without any ... exported seam") was written before the decision. The decision replaces that clause with "an exported seam only under a tag that no release path passes".

FU-5 status: `review_ready` (FU5-01 to FU5-05)

### FU-5 review

9 December 2026, fresh `develop-reviewer`, Opus 5.5, on `b93426d` plus the uncommitted FU-5 tree. Judged from the contract, source, tests and runs below, not from the implementation report.

Verdict: `changes_requested` (one blocking finding, FU5-04).

| ID | Status | Evidence |
| --- | --- | --- |
| FU5-01 | implemented | `launcher_linux.go:25-31` `runnerControls` returns true when `Stat_t.Uid == os.Geteuid()` or the owner cannot be read; `chromium_path.go:49,100` applies it to the final regular file. Tests: `chromium_path_test.go:83` (fake tree), `chromium_path_linux_test.go:12,36` (real 0500 file and 0555 directory), `launch_test.go` "runner-owned". |
| FU5-02 | implemented | `chromium_path.go:57-109` resolves one component at a time with `Lstat`/`Readlink`, checks `/` and every directory stepped into (including the directory of each intermediate link and the final target's ancestors), handles relative targets against the link's directory, `..` against the already resolved real path, caps links at 40, refuses non-regular, non-executable, trailing-slash and below-a-file paths; `launch_spec.go:62-72` also requires `filepath.EvalSymlinks` to agree. Tests: `chromium_path_test.go:97,112,147`, `chromium_path_linux_test.go:44,58`. Root-owned `/usr/bin/google-chrome` passes (`TestValidateChromiumPathAcceptsARootOwnedBrowserInRootOwnedDirectories` ran, not skipped, and the real-Chromium run below launched it). |
| FU5-03 | implemented | `proxy_zone_test.go:12` (percent-encoded zone: 403, one `blocked_by_policy`, no dial; raw zone: 400, no dial) and `:47` (allowlisted host resolving to the zoned mapped address: 403, no dial). |
| FU5-04 | partial | The seam (`realchromium_seam.go`) only replaces the resolver/dialer and the test pin; it leaves `launch` unset, so `LaunchChromium` still runs the full `ValidateChromiumPath` (`launcher_linux.go:34`) and the proxy still applies its host and address policy to the routed public answers (`proxy_target.go:57`). No release path passes the tag (`.goreleaser.yml` has no `tags`/`flags`; `release.yml:103` runs `check.sh format vet names test`, no `-tags`; `scripts/`, `packaging/` clean). The daemon sentinel passes with the tag against real Chrome. But the build-constraint guard does not catch a whole class of regressions, see FU5R-1. |
| FU5-05 | implemented | `CHANGELOG.md` 0.5.4 Added bullet; `docs/configuration.md` `chromium_path`; `docs/operations.md` install step 1 and the `chromium_path` doctor step; `docs/development/release-0.5.4.md` Platform and Tests; `docs/TESTING.md` "Gated real-Chromium tests". Doctor still prints only `probe failed at step chromium_path; ...` (`internal/doctor/assistant_browser_test.go:85`); the error text in `launch_spec.go:11` names the rule, never a path. |

Bypass probes (reviewer overlay test `zz_review_probe_test.go` added with `go test -overlay` from the scratchpad, no tree change), real filesystem as uid 1000:

- Accepted: `/usr/bin/google-chrome` (via `/etc/alternatives` to `/opt/google/chrome`), `/opt/google/chrome/google-chrome`, `/bin/true` (`/bin` is a link to `usr/bin`), `/usr/bin/./true`, `//usr//bin//true`, `/../../usr/bin/true`.
- Refused: `/usr/bin/true/`, `/proc/self/exe`, `/proc/self/root/usr/bin/true`, `/proc/1/root/usr/bin/true`, `/dev/fd/0` (each steps into a runner-owned `/proc/<pid>`), `/tmp`, `/tmp/../usr/bin/true` and `/usr/bin/../../tmp/../usr/bin/true` (stepping into sticky `/tmp` is refused, conservatively), a two-link loop, a runner-owned temporary directory. Config validation (`internal/config/assistant_browser.go:29`) already refuses an unclean path, so `..` can only arrive through link targets.
- TOCTOU: `LaunchChromium` revalidates immediately before exec (`launcher_linux.go:34`) and execs the configured path. Between validation and exec only a principal other than the runner user can change a checked directory or file; that is the accepted boundary.
- Bind mounts, read-only mounts and other owners: a bind mount needs root; `access(W_OK)` returns `EROFS` on a read-only mount, so that case is refused-safe only when combined with ownership. A directory owned by another unprivileged user that the runner cannot write is accepted; the docs say "a system package qualifies" and do not promise more. FUSE needs `/dev/fuse` and a setuid `fusermount`; the packaged service has `PrivateDevices=true` and `NoNewPrivileges=true`.
- Non-Linux: `launcher_other.go` `runnerControls` returns true, so every path is refused, as before. `GOOS=darwin GOARCH=arm64 go vet ./internal/assistantbrowser/` is clean.
- Root runner: euid 0 owns `/usr/bin/google-chrome`, so a root runner can never use the browser. That matches `docs/operations.md:15` (root runner refused) and is fail-closed.

Findings:

- **FU5R-1 (FU5-04, blocking).** `TestTheRealChromiumSeamOnlyBuildsWithItsTag` (`realchromium_release_guard_test.go:16-32`) evaluates the constraint under exactly one assignment: every tag other than `meltora_realchromium` true. Any negated term therefore evaluates false and hides a constraint that builds in release. Evidence (reviewer program in the scratchpad using `go/build/constraint` with the test's exact predicate): `meltora_realchromium || !race`, `meltora_realchromium || !cgo` and `!meltora_noseam` all give `guard_fails=false` yet evaluate true for a release-like set (`linux`, `amd64`, no `race`, no `cgo`). With an overlay that changes only the seam's first line to `//go:build meltora_realchromium || !race`, `go list` includes `realchromium_seam.go` in the untagged package and `CGO_ENABLED=0 go build ./internal/assistantbrowser/` succeeds, so a GoReleaser build (`CGO_ENABLED=0`, no race) would ship `WithRealChromiumTestRoutes` while both guard tests stay green. Required fix: make the guard prove that the expression is false whenever `meltora_realchromium` is false for every assignment of the other tags (collect the tags in the expression and enumerate, or require the expression to be exactly `meltora_realchromium` or an `AndExpr` that contains it as a positive term). Verification: the test fails for `meltora_realchromium || linux`, `meltora_realchromium || !race`, `!meltora_noseam` and a file with no constraint, and passes for `meltora_realchromium` and `linux && meltora_realchromium`; record the mutants in the record.
- **FU5R-2 (FU5-04, non-blocking).** The guard inspects only `realchromium_seam.go`. An exported setter for `Config.network` or `Config.testCertificatePin` added to any other untagged non-test file would not be caught. Suggested: an untagged test that parses the package's non-test files and fails if a file whose constraint does not require the tag assigns `network` or `testCertificatePin` outside `manager.go`'s existing reads.
- **FU5R-3 (non-blocking).** `check.sh vet` never vets with `-tags meltora_realchromium`, so CI never compiles the tagged files and they can rot unseen. Suggested: add the tagged `go vet` to `check_vet` (it does not change the release command line, so `published_tag_test.sh` is unaffected).
- **FU5R-4 (non-blocking).** `runnerControls` uses `unix.Access`, which checks the real uid and, for a non-root real uid, drops effective capabilities. The owner check uses the effective uid. With the packaged service (no setuid, empty `AmbientCapabilities`) both agree. `unix.Faccessat(unix.AT_FDCWD, path, unix.W_OK, unix.AT_EACCESS)` would make the write check use the same effective credentials the exec uses.

Commands run by the reviewer (worktree `app-runner.worktrees/runner-16r`):

- `go build ./...`: clean. `go vet ./...` and `go vet -tags meltora_realchromium ./...`: clean. `GOOS=darwin GOARCH=arm64 go vet ./internal/assistantbrowser/`: clean. `gofmt -l .`: empty.
- `go test -count=1 ./internal/assistantbrowser/ ./internal/daemon/ ./internal/doctor/`: exit 0, 2,812 tests passed in 3 packages.
- Through `heavy` (queued behind another worktree's run, lock not bypassed), `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome ~/.local/bin/heavy go test -count=1 -race -tags meltora_realchromium -v -run 'Real|RealChromium' ./internal/daemon/ ./internal/assistantbrowser/`: exit 0, no data race. Daemon `ok` (7.7 s): `TestRealChromiumDaemonKeepsTheSignInSentinelOutOfStateLogsAndSupportBundle` PASS (2.27 s), plus the npm and composition `Real` tests. Assistantbrowser `ok` (9.8 s): all 7 real-Chromium tests, both seam tests and both release-guard tests PASS.
- Reviewer probes: `go test -overlay` with a scratchpad-only test for the path cases above; a scratchpad `go/build/constraint` program and `go list`/`go build -overlay` for FU5R-1. No product file was changed.

FU-5 status: `changes_requested` (FU5-04 partial; FU5-01, FU5-02, FU5-03, FU5-05 implemented).

### FU-5 repair 1

9 December 2026, `develop-implementer`, Opus 5.5, one directed repair pass on `b93426d` plus the uncommitted FU-5 tree (kept in full, still uncommitted).

Changes:

- **FU5R-1 (blocking).** `internal/assistantbrowser/realchromium_release_guard_test.go` was rewritten.
  - `buildConstraint` finds the `//go:build` line before `package`; a file without one has no constraint.
  - `constraintTags` collects every tag the expression names. `falseWheneverTagIs(expr, tag, value)` enumerates every assignment of the other tags with `tag` fixed to `value` and returns true only when the expression is false for all of them. More than 16 other tags is refused (`TestFalseWheneverTagIsRefusesTooManyTags`).
  - `requiresRealChromiumTag` holds when the constraint exists, is false for every assignment with `meltora_realchromium=false`, and is satisfiable with the tag (so `tag && !tag` does not count). `excludedByRealChromiumTag` holds when the constraint is false for every assignment with the tag set.
  - `TestRequiresRealChromiumTagProvesTheConstraintFalseWithoutTheTag` (table, the permanent mutants): PASS cases `meltora_realchromium`, `linux && meltora_realchromium`, `meltora_realchromium && !race`, a constraint after a header comment; FAIL cases `meltora_realchromium || linux`, `meltora_realchromium || !race`, `meltora_realchromium || !cgo`, `!meltora_noseam`, `!meltora_realchromium`, `tag || !tag`, `tag && !tag`, no constraint, a constraint after `package`, an empty file. `TestExcludedByRealChromiumTag` covers the complement.
  - `TestTheRealChromiumSeamOnlyBuildsWithItsTag` now applies the guard to every file in `realChromiumTaggedFiles`: `internal/assistantbrowser/realchromium_seam.go`, `internal/assistantbrowser/realchromium_seam_test.go` and the daemon helper `internal/daemon/assistant_browser_real_seam_test.go` (`linux && meltora_realchromium`).
  - New `TestEveryFileThatNamesTheRealChromiumTagRequiresOrExcludesIt` walks every `.go` file in the repository (skipping `.git` and `vendor`). A file whose constraint names the tag must either require it (and then be listed) or be excluded by it (today only `internal/daemon/assistant_browser_real_noseam_test.go`, `linux && !meltora_realchromium`). Every listed file must be found with a requiring constraint, so a listed file that loses its constraint also fails.
- **FU5R-2.** New untagged `internal/assistantbrowser/test_seam_writes_guard_test.go`. `TestOnlyTheTaggedSeamWritesTheTestNetworkOrPin` parses every non-test `.go` file of the package with `go/parser` (every build variant, since it reads the directory), except `realchromium_seam.go`. It reports each syntactic write of a field named `network` or `testCertificatePin`: an assignment (including tuple assignments), taking its address, a keyed composite-literal element, and any unkeyed `Config{...}` or `LaunchSpec{...}` literal. Each site is keyed by file, enclosing function (with receiver) and form, and counted; a count above the allowlist fails. The check is syntactic, so it also sees same-named fields of other types; those are listed explicitly rather than type-checking the package. Allowed sites and why each is safe:
  - `action_run.go (*actionRun).execute actionOutput{network:}` (1): `actionOutput.network` is the captured report of a `network_errors` action, not the proxy network.
  - `manager.go (Config).launchSpec LaunchSpec{testCertificatePin:}` (1): copies `Config.testCertificatePin` into the launch spec. It forwards the value, which is empty unless the tagged seam set it, so it adds no way to set the pin.
  - `observations.go (*observations).addNetworkError o.network =` (2) and `observations.go (*observations).takeNetworkErrors o.network =` (1): `observations.network` is the buffer of observed network errors.
  - `proxy.go startProxy Proxy{network:}` (1): stores the `proxyNetwork` that `session_start.go` passes from `cfg.network`, with defaults filled in. It forwards the value; it does not set it.
  - Unit tests: `TestTestSeamWritesFindsEveryWriteForm` (setter, pin method, tuple, keyed `Config` and `LaunchSpec` literals, unkeyed literal, address-of, package-level var; read-only and other-field negatives) and `TestUnexpectedTestSeamWritesCountsEachSite` (a second write in an allowed function is reported).
- **FU5R-3.** `scripts/check.sh` `check_vet` now also runs `go vet -tags meltora_realchromium ./...`, so `checks.yml` and `release.yml` (both run `check.sh ... vet ...`) compile the tagged files. The release command line is unchanged, and `sh packaging/tests/published_tag_test.sh` still passes. `TestNoReleaseOrPackagingPathPassesTheRealChromiumTag` would otherwise flag that line, so it now allows exactly the trimmed line `go vet -tags meltora_realchromium ./...` in `scripts/check.sh` (`allowedRealChromiumTagLines`); vet builds nothing that ships, and any other line in a release or packaging path that names the tag still fails. New `TestTheVetCheckCompilesTheRealChromiumBuild` fails if `check_vet` loses the tagged vet (red before the `check.sh` edit: "check_vet does not vet the meltora_realchromium build"). The `docs/TESTING.md` `vet` row is updated.
- **FU5R-4.** `runnerControls` (`internal/assistantbrowser/launcher_linux.go`) now uses `unix.Faccessat(unix.AT_FDCWD, path, unix.W_OK, unix.AT_EACCESS)` (x/sys v0.47.0: `faccessat2`, with the glibc-style fallback on old kernels), so the write check uses the same effective credentials as the owner check and the exec. New `TestRunnerControlsUsesTheEffectiveWriteCheckForAnotherOwner` (`chromium_path_linux_test.go`): root-owned, world-writable `/dev/null` is runner-controlled; root-owned `/` is not; skips as root or when either is missing or not root-owned. It proves the write check still runs for another owner. It cannot tell `AT_EACCESS` from a real-uid check, because that needs a process whose real and effective uids differ (setuid or root), which a unit test cannot create.

Mutants (each reverted; the seam and helper first lines are back to `meltora_realchromium` and `linux && meltora_realchromium`, and the temporary file is gone):

- Seam `meltora_realchromium || !race` and helper `linux && (meltora_realchromium || !cgo)`: `TestTheRealChromiumSeamOnlyBuildsWithItsTag` fails for both files ("builds without the meltora_realchromium tag"); `TestEveryFileThatNamesTheRealChromiumTagRequiresOrExcludesIt` fails for both ("neither requires nor excludes it", "was not found with a constraint that requires").
- Seam `!meltora_noseam` and helper constraint removed: both tests fail for both files.
- Temporary `internal/assistantbrowser/zz_fu5r_mutant.go` with `//go:build meltora_realchromium || linux` and an exported `SetTestNetwork` writing `cfg.network` and `cfg.testCertificatePin`: `TestEveryFileThatNamesTheRealChromiumTagRequiresOrExcludesIt` fails ("neither requires nor excludes it"), and `TestOnlyTheTaggedSeamWritesTheTestNetworkOrPin` fails naming both writes. File removed.
- Evaluator replaced (scratchpad overlay) by the old single-assignment predicate (every other tag true): the table test fails on `tag and negated race`, `or not race` and `or not cgo`.
- `runnerControls` write check forced false (scratchpad overlay): `TestRunnerControlsUsesTheEffectiveWriteCheckForAnotherOwner` fails ("runnerControls(/dev/null) = false, want true").

Evidence:

- `gofmt -l .`: empty.
- `go build ./...`: clean. `go vet ./...`, `go vet -tags meltora_realchromium ./...` and `GOOS=darwin GOARCH=arm64 go vet ./internal/assistantbrowser/`: clean.
- `sh scripts/check.sh format names vet`: exit 0 (now includes the tagged vet).
- `sh packaging/tests/published_tag_test.sh`: "Published tag tests passed".
- `go test -count=1 ./...`: 9,223 passed, 38 skipped, 1 failed in 69 packages. The failure was `browsermask` `TestValueRedactorIsLinearBeyondTheTextBound` on timing ("doubling the text took 79.2ms after 25.9ms"), the same CPU-load flake noted in FU-5 checks; FU-5 does not touch `browsermask`. Rerun `go test -count=1 ./internal/browsermask/`: 178 passed, exit 0.
- Through `heavy` (lock not bypassed), `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome ~/.local/bin/heavy go test -count=1 -race -tags meltora_realchromium -v -run 'Real|RealChromium' ./internal/daemon/ ./internal/assistantbrowser/`: exit 0, no data race. Daemon `ok` (7.8 s): `TestRealChromiumDaemonKeepsTheSignInSentinelOutOfStateLogsAndSupportBundle` PASS (2.86 s), plus the npm and composition `Real` tests. Assistantbrowser `ok` (10.4 s): all 7 real-Chromium tests, both seam tests and all six release-guard tests PASS.

Changed paths in this pass:

- `internal/assistantbrowser/realchromium_release_guard_test.go`
- `internal/assistantbrowser/test_seam_writes_guard_test.go` (new)
- `internal/assistantbrowser/launcher_linux.go`
- `internal/assistantbrowser/chromium_path_linux_test.go`
- `scripts/check.sh`
- `docs/TESTING.md`
- `docs/development/runner-16r.md`

Candidate coverage: FU5R-1 to FU5R-4 addressed. FU5-04 now has a constraint guard that enumerates every tag assignment and covers every file carrying the tag, a write guard for the test-only fields, and CI compilation of the tagged files.

FU-5 status: `review_ready` (after repair 1 for FU5R-1 to FU5R-4)

### FU-5 re-review

9 December 2026, fresh `develop-reviewer`, Opus 5.5, on `b93426d` plus the uncommitted FU-5 tree (13 modified and 10 untracked files, all read). Judged from the contract, source, tests and the runs below, not from the repair report. Every probe ran through `go test -overlay`, `go list -overlay` or `go vet -overlay` with files in the reviewer scratchpad; no product file was changed and the worktree is as found.

Verdict: `done`. Every FU-5 ID is `implemented`. FU5R-1 to FU5R-4 are fixed. Four non-blocking findings follow; none lets a release build carry the seam today.

| ID | Status | Evidence |
| --- | --- | --- |
| FU5-01 | implemented | `launcher_linux.go:25-31` `runnerControls` is true when `Stat_t.Uid` equals the effective uid, when the owner cannot be read, or when `Faccessat(..., W_OK, AT_EACCESS)` succeeds; `chromium_path.go:49,100` applies it to the final regular file. Tests: `chromium_path_test.go:83` (fake tree), `chromium_path_linux_test.go:12` (real 0500 file and 0555 directory), `:58` (FU-N1 case), `launch_test.go` "runner-owned". All pass. |
| FU5-02 | implemented | `chromium_path.go:57-109` checks `/` and every directory stepped into, one component at a time through `Lstat`/`Readlink`, including every directory an intermediate link sits in; at most 40 links; final entry must be a regular executable with nothing pending; `launch_spec.go:62-72` also requires `filepath.EvalSymlinks` to agree. Both `LaunchChromium` (`launcher_linux.go:34`) and `Probe` (`probe.go:56`) call it. Tests: `chromium_path_test.go:97,112,147`, `chromium_path_linux_test.go:66,80`; `:80` ran (not skipped) and `/usr/bin/google-chrome` (through `/etc/alternatives` to `/opt/google/chrome`) launched in the real-Chromium run below. Decision (every ancestor, every link directory, no sticky exception) is recorded above. |
| FU5-03 | implemented | `proxy_zone_test.go:12` (encoded zone: 403, one `blocked_by_policy`, no dial; raw zone: 400, no dial) and the allowlisted host resolving to `::ffff:93.184.216.34%eth0` (403, no dial). Pass. |
| FU5-04 | implemented | Seam `realchromium_seam.go:1` `//go:build meltora_realchromium`; untagged `go list` of `./internal/assistantbrowser/` does not include it. The seam sets only `network` and `testCertificatePin`, never `launch`, so the real `ValidateChromiumPath` still runs. Release paths: `release.yml:103` runs `sh scripts/check.sh format vet names test` then GoReleaser; `.goreleaser.yml` has no `tags`/`flags`; the only tag occurrence in `scripts/`, `packaging/`, `.github/` is the vet line in `check.sh` (allowlisted, builds nothing). Guards: `realchromium_release_guard_test.go:69-102` enumerates every assignment of the other tags (FU5R-1 fixed; the table at `:104-132` includes `|| !race`, `|| !cgo`, `!meltora_noseam`, tautology and contradiction); `:194-239` walks every `.go` file in the repository; `test_seam_writes_guard_test.go:153` guards writes. The daemon sentinel passes with the tag against real Chrome and skips with an accurate message without it (`assistant_browser_real_noseam_test.go:12`). Residual guard gaps: FU5RR-1, FU5RR-2. |
| FU5-05 | implemented | `CHANGELOG.md` 0.5.4 Added bullet; `docs/configuration.md` `chromium_path`; `docs/operations.md` install step 1 and the `chromium_path` doctor step; `docs/development/release-0.5.4.md` Platform and Tests; `docs/TESTING.md` "Gated real-Chromium tests" and the `vet` row. Error text `launch_spec.go:11` names the rule and never a path; doctor still prints only the step name (`internal/doctor` passes). Small wording drift: FU5RR-4. |

FU5R-1 probes (seam first line replaced by an overlay; "Go builds untagged" is from `go list -e -overlay` of the untagged package, "guard" is `requiresRealChromiumTag` on the same content through an overlay test):

| Header variant | Go builds the seam untagged | Guard verdict | Other gate |
| --- | --- | --- | --- |
| constraint after `// Copyright` and a blank line | no | requires (correct) | none needed |
| `//go:build meltora_realchromium &&` split over two lines | load error (`unexpected end of expression`) | not required, fails | build and vet fail |
| two `//go:build` lines | load error (`multiple //go:build comments`) | requires | build and vet fail |
| `// +build linux meltora_realchromium` only | yes | not required, seam test fails | `gofmt -l` dirty (`check.sh format`) |
| `//go:build tag` plus `// +build linux tag` | no (`//go:build` wins) | requires | tagged vet: "+build lines do not match //go:build" |
| `//GO:BUILD tag`, `// go:build tag` | yes | not required, seam test fails | none needed |
| `//go:build MELTORA_REALCHROMIUM` | no | not required, seam test fails | tagged vet fails (`undefined: WithRealChromiumTestRoutes`) |
| `//go:build ignore && tag` | no | requires | tagged vet fails |
| `/* header */` then `//go:build tag` | no | requires (correct) | `gofmt -l` dirty |
| `/* header */ //go:build tag` on one line | yes | not required, seam test fails | gofmt dirty |
| CRLF line end | no | requires | gofmt dirty |
| `/*` newline `//go:build tag` newline `*/` | **yes** | **requires (fooled)** | `go vet` (untagged and tagged): "misplaced //go:build comment", exit 1 |

Other channels: a file in another package with the tag is found by the repository walk (`:197`), which skips only `.git` and `vendor`. A `testdata` or `_`/`.`-prefixed file is ignored by Go, so it cannot leak. Tag names are case-sensitive, so a case variant is a different tag that release never sets. Filenames cannot widen a constraint: `_linux.go`/`_amd64.go` suffixes only add an AND, custom tags cannot come from a filename, and `_test.go` files never enter a non-test build; renaming the seam makes the listed path disappear and `TestTheRealChromiumSeamOnlyBuildsWithItsTag` fail.

Findings (all non-blocking):

- **FU5RR-1 (FU5-04, non-blocking).** `buildConstraint` (`realchromium_release_guard_test.go:30-46`) is not Go's header parser: it accepts a `//go:build` line inside a `/* */` block comment, which Go ignores. With the seam header `/*\n//go:build meltora_realchromium\n*/`, `go list` puts `realchromium_seam.go` into the untagged package while `requiresRealChromiumTag` returns true, so all six guard tests stay green. Today the release step is still safe because `go vet` reports "misplaced //go:build comment" and exits 1, and `release.yml:103` runs `check.sh ... vet ...` before GoReleaser; but the guard on its own does not prove what Go builds. Correction: derive the constraint the way Go does, for example by asking `go/build` (a `build.Context` with `ReadDir`/`OpenFile` over the file content, `MatchFile` under every assignment, or reusing the header rules of `go/build`'s `parseFileHeader`: stop at the first non-comment line, ignore lines inside `/* */`, reject a second `//go:build`), or require the `//go:build` line to be the first non-blank line and refuse any `/*` before `package`. Verification: add the block-comment variant above to the FAIL rows of `TestRequiresRealChromiumTagProvesTheConstraintFalseWithoutTheTag`; it must fail before the change and pass after.
- **FU5RR-2 (FU5-04, non-blocking).** `testSeamSelector` (`test_seam_writes_guard_test.go:59-65`) only looks at the outermost selector name, and the guarded fields omit `launch`. Overlay probe through `parseTestSeamSource`: `func (c *Config) SetResolver(f resolveFunc) { c.network.resolve = f }` and `c.network.dial = f` report nothing; `c.launch = l` (which would replace `LaunchChromium` and skip `ValidateChromiumPath` entirely) reports nothing; `*dst = src`, an unkeyed literal of a `type shadow Config`, and `reflect.NewAt(..., unsafe.Pointer(f.UnsafeAddr()))` report nothing. `&c.network`, promoted `w.network =` and `cs[0].network =` are caught. Release impact today: none. No untagged non-test file writes `launch` except the `NewManager`/`Probe` defaults (`manager.go:69`, `probe.go:43`), no file writes `network.resolve`/`network.dial`, and the package imports neither `reflect` nor `unsafe` in non-test code; the fields are unexported, so another package needs `unsafe` to reach them, which is outside what a syntactic guard can or should prove. Correction: walk the whole selector chain of each assignment, address-of and inc/dec target (flag any chain that passes through `network`, `testCertificatePin` or `launch`), add `launch` to `testSeamFields` with the two default writes allowlisted, and flag non-test imports of `unsafe` in the package. Verification: the probe sources above (`SetResolver`, `SetDial`, `SetLauncher`) become rows of `TestTestSeamWritesFindsEveryWriteForm` with a reported site, and `TestOnlyTheTaggedSeamWritesTheTestNetworkOrPin` still passes on the tree.
- **FU5RR-3 (FU5R-4, non-blocking, note).** x/sys v0.47.0 `Faccessat` with `AT_EACCESS` calls `faccessat2` (kernel 5.8 or later, as here on 6.17); there the kernel uses the effective uid, effective capabilities, ACLs, LSMs and returns `EROFS` on a read-only mount, so the write check now matches the owner check and the exec. Only on `ENOSYS` (kernel before 5.8) or `EPERM` (a seccomp filter that denies `faccessat2`) does it fall back to the glibc-style emulation (`syscall_linux.go:2264-2319`): mode bits, effective uid/gid and supplementary groups, `CAP_DAC_OVERRIDE` treated as root. That emulation ignores POSIX ACLs, so a directory whose ACL grants the runner write but whose mode bits do not would be accepted, where the old `unix.Access` (raw `faccessat`, kernel-checked) caught it. The packaged unit sets no `SystemCallFilter` (`packaging/systemd/meltora-runner.service`), and the docs name Ubuntu 24.04, so the fallback is not expected. Correction (optional): treat the path as runner-controlled when either `Faccessat(..., AT_EACCESS)` or the kernel-checked `unix.Access(path, W_OK)` succeeds, or document kernel 5.8 as the minimum for the browser. Verification: a unit test with a fake access function proves that either check reporting writable refuses the path.
- **FU5RR-4 (FU5-05, non-blocking, docs).** `docs/TESTING.md` "Gated real-Chromium tests" says `TestNoReleaseOrPackagingPathPassesTheRealChromiumTag` fails if the tag appears in `scripts/`; `scripts/check.sh` now carries it in the allowlisted vet line. Correction: say "passes the tag to anything other than the allowlisted `go vet` line in `scripts/check.sh`". Verification: read-through. Fixed by the coordinator on 9 December 2026 before commit: the TESTING.md paragraph now names the allowlisted vet line and says the constraint must not hold without the tag. FU5RR-1 to FU5RR-3 stay open as follow-ups after 0.5.4.

Regression and consistency checks:

- FU5R-3: `release.yml:103` still reads `sh scripts/check.sh format vet names test`, which `packaging/tests/published_tag_test.sh:124` pins; `sh packaging/tests/published_tag_test.sh`: "published tag tests passed". `checks.yml:33` runs `check.sh vet`, so CI compiles the tagged files. `TestTheVetCheckCompilesTheRealChromiumBuild` pins the line.
- The pre-existing `browsermask` linearity timing flake (`TestRedactTextIsLinearOnAdversarialInput`, `TestValueRedactorIsLinearBeyondTheTextBound`) was not reproduced here because `browsermask` was not in the requested runs; it stays a known CPU-load flake outside FU-5.

Commands run by the reviewer (worktree `app-runner.worktrees/runner-16r`):

- `go build ./...`: clean. `go vet ./...`: clean. `go vet -tags meltora_realchromium ./...`: clean. `GOOS=darwin GOARCH=arm64 go vet ./internal/assistantbrowser/`: clean. `gofmt -l .`: empty.
- `sh scripts/check.sh format names vet`: exit 0.
- `go test -count=1 ./internal/assistantbrowser/ ./internal/daemon/ ./internal/doctor/`: exit 0, 2,850 passed in 3 packages.
- Through `heavy` (it waited for another worktree's run; the lock was not bypassed), `MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome ~/.local/bin/heavy go test -count=1 -race -tags meltora_realchromium -v -run 'Real|RealChromium' ./internal/daemon/ ./internal/assistantbrowser/`: exit 0, no data race, nothing skipped. Daemon `ok` (6.9 s): `TestRealChromiumDaemonKeepsTheSignInSentinelOutOfStateLogsAndSupportBundle` PASS (1.93 s), three npm `Real` tests and the composition test PASS. Assistantbrowser `ok` (9.3 s): all 7 real-Chromium tests, both seam tests and all six release-guard tests PASS.
- `sh packaging/tests/published_tag_test.sh`: passed.
- Probes: 13 seam-header overlays with `go list -e -overlay`, `CGO_ENABLED=0 go build -overlay`, `go vet -overlay` (untagged and tagged) and `gofmt -l`; an overlay test that evaluates `requiresRealChromiumTag`/`excludedByRealChromiumTag` on the same contents; an overlay test that feeds nine dodge sources to `parseTestSeamSource`.

FU-5 status: `done` (re-reviewed 9 December 2026 after repair 1; FU5-01 to FU5-05 implemented; non-blocking FU5RR-1 to FU5RR-4)

## Review findings and repair

S1: no blocking findings. A repair pass is not needed (repair attempt 0).

## Completion

- Decision: not complete.
- Remaining parent-feature work: 14-R and 15-R (separate runner tickets); app PBD S5 live check and browser V-LIVE after the 0.5.4 release.
