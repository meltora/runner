# Testing the runner

## Automated gates

`scripts/check.sh` is the enforced gate. CI runs it in `.github/workflows/checks.yml`
(`format`, `vet`, `test`) and `.github/workflows/security.yml` (`vuln`, `sec`), and
contributors run the same script locally from any directory:

```sh
sh scripts/check.sh
```

With no argument it runs `all`. Each subcommand can also run on its own, and several
can be given in order (for example `sh scripts/check.sh format vet`):

| Subcommand | What it runs | Fails when |
| --- | --- | --- |
| `format` | `gofmt -l .` | any file is listed (the script prints them) |
| `vet` | `go vet ./...`, then `GOOS=darwin GOARCH=arm64 go vet ./...`, then `go vet -tags meltora_realchromium ./...` (compiles the tag-only real-Chromium test files) | any vet run reports a problem |
| `test` | `go test -race -count=1 ./...` | any test fails |
| `vuln` | govulncheck, pinned in the script | the code reaches a known vulnerability |
| `sec` | gosec `-quiet -exclude-generated ./...`, pinned in the script, with no rule or path exclusions | gosec reports any issue |
| `all` | `format`, `vet`, `test`, `vuln`, `sec` in that order | any step fails |

The govulncheck and gosec versions are defined once, at the top of the script. An
unknown subcommand prints usage and exits with status 2. A gosec finding is fixed in
code; a `#nosec` annotation is allowed only with a `-- reason` that justifies it.

Coverage and the packaging checks are run separately:

```sh
go test -coverpkg=./... -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
sh -n packaging/bootstrap.sh packaging/install.sh packaging/scripts/preinstall.sh packaging/scripts/postinstall.sh packaging/tests/postinstall_test.sh packaging/tests/bootstrap_test.sh packaging/tests/install_fakes.sh packaging/tests/install_test.sh packaging/tests/install_job_image_test.sh packaging/tests/legacy_adoption_test.sh packaging/tests/systemd_test.sh packaging/tests/release_artifacts_test.sh packaging/tests/release_artifacts_fixture_test.sh packaging/scripts/prepare-release.sh packaging/tests/prepare_release_test.sh packaging/job-image/build.sh packaging/check-image-go/build.sh packaging/scripts/fresh-host-doctor.sh packaging/tests/fresh_host_doctor_test.sh packaging/scripts/refuse-published-tag.sh packaging/tests/published_tag_test.sh packaging/tests/check_image_go_build_test.sh
sh packaging/tests/bootstrap_test.sh
sh packaging/tests/install_test.sh
sh packaging/tests/install_job_image_test.sh
sh packaging/tests/legacy_adoption_test.sh
sh packaging/tests/systemd_test.sh
sh packaging/tests/prepare_release_test.sh
sh packaging/tests/published_tag_test.sh
sh packaging/tests/release_artifacts_fixture_test.sh
sh packaging/tests/fresh_host_doctor_test.sh
sh packaging/tests/postinstall_test.sh
sh packaging/tests/promote_update_test.sh
sh packaging/tests/check_image_go_build_test.sh
docker run --rm -v "$PWD:/work" -w /work \
  -e MELTORA_RUNNER_RELEASE_REPOSITORY=example/app-runner -e MELTORA_RUNNER_CHANNEL=develop -e MELTORA_RUNNER_CONTROL_PLANE_URL=https://control.example.test \
  goreleaser/goreleaser:v2.17.1 check
docker run --rm -v "$PWD:/work" -w /work \
  -e MELTORA_RUNNER_RELEASE_REPOSITORY=example/app-runner -e MELTORA_RUNNER_CHANNEL=develop -e MELTORA_RUNNER_CONTROL_PLANE_URL=https://control.example.test \
  goreleaser/goreleaser:v2.17.1 release --snapshot --clean --skip=publish,sign,sbom
sh packaging/tests/release_artifacts_test.sh dist snapshot
./dist/meltora-runner-darwin-development_darwin_arm64_v8.0/meltora-runner version
```

Integration tests use a mock control plane and fake provider process. They cover
enrollment, mTLS transport/replay, plan and build jobs, multi-repository jobs,
checks, trusted Git finalization, artifacts, leases, emergency stop, Agent Pack
verification, and self-update. Production release CI must additionally exercise
Linux rootless Docker, the real immutable job image, restricted egress,
certificate rotation, upgrade/rollback, and recovery after forced termination.

## Gated rootless Docker tests

These tests start real containers, so they are skipped unless the gate is set.
Point `DOCKER_HOST` at a rootless daemon owned by the user running the tests and
`JOB_IMAGE` at the pinned job image:

```sh
DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock \
RUN_DOCKER_SANDBOX_PROBE=1 \
JOB_IMAGE=<registry>/<image>@sha256:<digest> \
go test ./internal/isolation/ ./internal/daemon/ \
  -run 'Integration|Container|Ownership|TestRecoveryReclaimsJobOwnedLeftoversOnARootlessDaemon|TestPlanCheckoutCarryForwardOnARootlessDaemon' -v -count=1
```

They cover the user-namespace map, ownership hand-off and re-owning of job
trees (including symlinks, a `000` directory, a `0600` file and a FIFO made by
the job user), the job user's security properties inside a nested provider
container, Agent Pack read-only mounts, the nested sandbox probe, recovery of
job-owned leftovers after a simulated crash, and hand-off timing on a
100 000-entry tree.

`TestPlanCheckoutCarryForwardOnARootlessDaemon` skips on a daemon that is not
rootless. It proves that the real hand-off changes ctime but not the plan
checkout identity, that plan checkout verification still passes after the
baseline is carried forward and the job user runs a read-only
`git rev-parse HEAD`, and that a write by the job user is refused.

The provider CLI probe tests run in the same package under the same gate:

```sh
DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock \
RUN_DOCKER_SANDBOX_PROBE=1 \
JOB_IMAGE=<registry>/<image>@sha256:<digest> \
INCOMPATIBLE_JOB_IMAGE=<older image>@sha256:<digest> \
go test ./internal/isolation/ \
  -run 'ProviderCLIProbeIntegration|TestJobImageSandboxRuntimeStartsUnderTheNestedSandboxFlags|TestClaudeBash' -v -count=1
```

The `TestClaudeBash` cases run the image's real `claude` offline: no
credentials, `--network none`, and a local fake Messages API on loopback that
asks for one Bash call. The argv, settings file and container environment come
from `Claude.BuildSpec` for a Docker build job, under the job flags and the
unprivileged bubblewrap `PATH`, with a logging `bwrap` wrapper earlier on
`PATH`. Without `CLAUDE_CODE_SUBPROCESS_ENV_SCRUB`, Bash must run in a nested
PID namespace with `--bind /proc /proc`, unable to read a denied canary or
write outside the allowed paths. The control case sets the scrub and expects
`--proc /proc` and `Can't mount proc`. Claude did not use a wrapper owned by
the job user under its home directory (cause not verified), so the test mounts
the wrapper read-only from a directory that the rootless daemon maps to root.

`TestClaudeBashToolSummaryNamesASucceededCallInDocker` and
`TestClaudeBashToolSummaryNamesAFailedCallUnderTheEnvironmentScrubInDocker`
reuse the same offline run. They pass each line of Claude's real
`stream-json` output through `internal/toolsummary`, the code the daemon uses
for `tool_summary` sanitized logs. The first expects `Tool call: Bash` and then
`Tool result: Bash succeeded`. The second sets the scrub and expects
`Tool result: Bash failed`. To run only these two cases, use
`-run 'ToolSummary'`.

They probe `claude --version` and `claude --help` inside `JOB_IMAGE` as the
job user and require every runner option to be declared, start `srt` as the
job user with the nested-sandbox flags and expect `sandbox-ok`, check that
`rg --version` runs, and check that `/usr/bin/bwrap` is the only set-ID file.
`INCOMPATIBLE_JOB_IMAGE` is optional; when set it names an image whose Claude
Code release predates `--permission-prompts` and `--restricted`, and the test
requires the probe to report exactly those two options as missing.

The stdin prompt probes run under the same gate:

```sh
DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock \
RUN_DOCKER_SANDBOX_PROBE=1 \
JOB_IMAGE=<registry>/<image>@sha256:<digest> \
go test ./internal/isolation/ -run 'StdinInTheJobImage' -v -count=1
```

`TestClaudeReadsALargePromptFromStdinInTheJobImage` and
`TestOpenCodeReadsALargePromptFromStdinInTheJobImage` build a Docker build-job
spec for a prompt over 256 KiB, first show that passing it as one argument fails
with `E2BIG` (Claude case), then run the image's real CLI offline under
`--network none` with the prompt file as `docker run -i` standard input. A fake
Messages or Chat Completions API on loopback records the size and SHA-256 of each
user text block; the first request must carry the exact prompt. Containers get
unique names and the `fr08-stdin-prompt` runner label, and the tests fail if any
labelled container remains.

The harness-state and check-image tests run under the same gate. `CHECK_IMAGE`
names a digest-pinned Go check image, for example the reference image built by
`sh packaging/check-image-go/build.sh meltora-runner-check-go:<tag>` on the rootless
daemon (use the printed pinned reference; on a classic image store the script
prints one only with `--push`):

```sh
DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock \
RUN_DOCKER_SANDBOX_PROBE=1 \
JOB_IMAGE=<registry>/<image>@sha256:<digest> \
CHECK_IMAGE=<pinned reference printed by build.sh> \
go test ./internal/isolation/ ./internal/daemon/ \
  -run 'TestClaudeCreatesAPrivateStagingDirectoryInTheHandedOffWorkspace|TestIterativeSnapshotSkipsHarnessStateDuringARootlessHandOff|TestGoCheckImageRunsGoTestUnderTheProductionPolicy' -v -count=1
```

`TestClaudeCreatesAPrivateStagingDirectoryInTheHandedOffWorkspace` runs the
job image's real `claude` offline in a handed-off workspace and records that
`.claude/.cc-writes` is a 0700 directory owned by the job user that the runner
cannot read. `TestIterativeSnapshotSkipsHarnessStateDuringARootlessHandOff`
creates that directory as the job user after a rootless hand-off and requires
the iterative snapshot to publish the work product without it. The ungated
tests in `internal/daemon/agent_harness_state_test.go` cover the same rule for
a `.claude/.cc-writes` entry at any depth (for example
`src/i18n/locales/.claude/.cc-writes`): untracked, unreadable, a symbolic
link, tracked at the base commit, and an unreadable sibling such as `other/`
that is still refused.
`TestGoCheckImageRunsGoTestUnderTheProductionPolicy` runs `platform_run_check`
for `go test ./...` on a fixture module through the production check path:
it passes in `CHECK_IMAGE` (the fixture test itself asserts uid and gid 10001, a
read-only root, a noexec `/tmp` and no network), prints its `ok` line, fails
with `exit_nonzero` when a test fails, and still fails in `JOB_IMAGE` when the
check sets no image. `CHECK_IMAGE` is required only by the last test.

`TestRealDockerClaudeSandboxReachesPreviewIngress` checks that Claude's own Bash
sandbox can reach a hosted preview and nothing else. It deploys a real busybox
preview with `previewhost` and builds the job container with
`isolation.Docker.Wrap` and the production policy: nested sandbox, rootless
ownership hand-off, read-only root and an internal base network. It runs the
image's real `claude` against the offline Messages API stub in
`internal/isolation/claudeoffline`. The stub holds its one Bash call until
`our-preview` resolves, and the test calls `AttachJob` only after the stub
reports that it is waiting. The preview is therefore attached mid-session, as
it is when the daemon handles `platform_deploy_preview`. The Bash call runs a
node probe inside the sandbox. The probe
authenticates to the sandbox proxy with the credentials from `HTTP_PROXY` and
never prints them. With `PreviewReach`:

- `http://our-preview:8080/index.html` returns `200 preview ok` on a private address;
- `http://example.com/` returns `403`;
- a direct TCP connect to the preview address fails;
- a plain node `fetch` of `http://our-preview:8080/index.html`, with no proxy
  code, returns `200 preview ok` because the runner sets
  `NODE_USE_ENV_PROXY=1` for hardened Claude jobs, and a plain `fetch` of
  `http://example.com/` is refused by the sandbox proxy.

Without `PreviewReach`, `our-preview` also returns `403`. The test fails rather
than skips when the daemon is not rootless, because bubblewrap cannot start
there ("Failed to make / slave"). Load the job image into the rootless daemon
first, for example
`docker save local/meltora-runner-job:<tag> | DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock docker load`:

```sh
DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock RUN_PREVIEW_HOST_DOCKER=1 \
JOB_IMAGE=local/meltora-runner-job:<tag> \
go test ./internal/previewhost/ -run TestRealDockerClaudeSandboxReachesPreviewIngress -v -count=1
```

The hosted preview stop and start tests run under the same
`RUN_PREVIEW_HOST_DOCKER=1` gate on any Docker daemon. They use only the pinned
busybox image the other preview tests use and a small service image built
`FROM` it, labelled `com.ourplatform.test-image=runner-15r` and removed in
cleanup; nothing else is pulled.

- `TestRealDockerStopStartKeepsEveryObjectAndState` deploys a preview with a
  service, stops it (every container `exited`; containers, networks, volumes
  and the workspace kept), extends it while stopped, starts it again (same
  container ids, same security settings and environment digest, the service's
  file still there, both checks `passed`, the gateway answers 200 on a possibly
  new host port), then stops and destroys it and checks that nothing is left.
- `TestRealDockerStopStartReportsFailedChecksWithoutTearingDown` starts a
  stopped preview whose restart plan has one check that answers 404 and a
  service health command that never passes: the start still succeeds with that
  check `failed`, the other `passed`, and every container running and kept.
- `TestRealDockerStopStartWithAnAppThatExitsReportsEveryCheckFailed` makes the
  app container exit as soon as it is started again: every check is `failed`,
  the app container stays (exited), and nothing is removed.
- `TestRealDockerRecoverRemovesAStoppedPreview` removes a stopped preview the
  way expiry and the reaper do.
- `TestRealDockerStopAndStartNeverTouchAForeignContainer` checks that a
  container with the preview's name but foreign labels is never stopped or
  started.
- `TestRealDockerObserveRunStateAfterAnOutOfBandReboot` (0.5.6) simulates a
  host reboot without restarting Docker or the host: it deploys a preview with
  one service and acts on that preview's own labelled containers from the
  test. It checks the run state observation after each step: all running;
  after `docker stop` of all three containers, all stopped; after
  `docker kill` (exit code 137), all stopped; after `docker start` of the
  gateway only, the gateway running and the rest stopped. It then starts the
  preview from a journal `stopped` and expects the same container ids and the
  check `passed`. After `docker rm -f` of the app container, the app is
  `missing`. A container with the app's name but another runner's labels is
  `foreign` and keeps running with the same id. Only `docker inspect` is used
  for the observation.

```sh
RUN_PREVIEW_HOST_DOCKER=1 \
go test ./internal/previewhost/ -run 'TestRealDocker(ObserveRunState|StopStart|Recover|StopAndStart)' -v -count=1
docker ps -a --filter name=our-preview-
docker network ls --filter name=our-preview-
docker volume ls --filter label=com.ourplatform.preview-host
docker images --filter label=com.ourplatform.test-image
```

The last four commands must list nothing but their header lines after the run.

The reconcile and the report around that observation are covered without
Docker by the normal `go test ./...` run, with a fake controller and a real
journal:

- `internal/daemon/preview_host_run_state_reconcile_test.go`: the transition
  rule from `running` and from `stopped`, a runner restart against a reboot,
  no start or stop, startup order and the 5 minute tick, host selection, the
  tunnel reset, failure and recovery, and safe log fields.
- `internal/daemon/preview_host_run_state_concurrency_test.go`: emergency
  stop, expiry, stop, start, extend and destroy while a check observes, and a
  clean shutdown. Run it with `-race` as well.
- `internal/daemon/preview_host_run_state_report_test.go`: one
  `preview_hosted_run_state` report only for a committed `running` to
  `stopped`, stored with the run state before delivery, replayed with the same
  id and bytes after a restart, resent until acknowledged, and never left
  behind by an emergency stop, a destroy or an expiry.
- `internal/journal/preview_host_run_state_report_test.go`: the run state and
  the report are written in one transaction or not at all.
- `api/runner/v1/hosted_preview_run_state_report_vectors_test.go` and
  `internal/validation/preview_hosted_run_state_report_test.go`: the app's
  frozen vectors (`hosted_preview_run_state_report_v1_vectors.json`, SHA-256
  `829fa31498bda37968622d08201c6ad6e68721f38f94b610c8df00ba1bfb68c3`). A
  changed file is a contract change: ask the app owner, never edit the copy.

`TestImageStoreResolvesALocallyBuiltImageByDigest` records how each image store
names a locally built image. It builds a throwaway `FROM scratch` image with one
small file and no network, tagged `meltora-runner-classic-probe:<random>` with a
unique `meltora-runner-classic-probe` label, removes it in cleanup and fails if any
image with that label remains. Under `RUN_DOCKER_CLASSIC_STORE_PROBE=1` it runs
on the classic-store daemon named by `CLASSIC_DOCKER_HOST` and requires that
`<tag>@<image ID>` does not resolve (`InspectImage` returns
`ErrImageResolvesOnlyByID`) while the bare `sha256:<image ID>` does. Under
`RUN_DOCKER_SANDBOX_PROBE=1` it runs on `DOCKER_HOST`, which must use the
containerd image store, and requires that `<tag>@<image ID>` resolves to the ID:

```sh
CLASSIC_DOCKER_HOST=unix:///var/run/docker.sock RUN_DOCKER_CLASSIC_STORE_PROBE=1 \
go test ./internal/isolation/ -run TestImageStoreResolvesALocallyBuiltImageByDigest -v -count=1
DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock RUN_DOCKER_SANDBOX_PROBE=1 \
go test ./internal/isolation/ -run TestImageStoreResolvesALocallyBuiltImageByDigest -v -count=1
```

`packaging/tests/check_image_go_build_test.sh` runs the real
`packaging/check-image-go/build.sh` against a fake `docker` for the containerd
and classic stores, with and without `--push`: a pinned reference only when it
resolves to the built ID, the classic-store refusal, repository digest
selection (another repository first, a registry with a port), push failure, a
missing, uppercase or mismatched repository digest, usage errors, and never a
pull.

The Codex stdin smoke runs the host's `codex` against a local refusing endpoint,
once for a new session and once resuming that session's real thread ID:

```sh
RUN_PROVIDER_STDIN_SMOKE=1 go test ./internal/provider/ -run StdinSmoke -v -count=1
```

Agent Pack tests cover the cross-language canonical publication digest,
Ed25519-SPKI trust validation, exact authority/reference/provider/version
binding, pre-network rejection, HTTPS origin policy, redirects, response
encoding, size limits, cancellation, streaming archive digests, corrupt-cache
recovery, concurrent cache convergence, LRU pruning, and provider-start
blocking. Malicious archive cases include traversal, absolute paths, links,
devices, FIFOs, sparse metadata, set-ID modes, duplicate and case-colliding
paths, file/directory collisions, unsafe characters, excessive depth/count/
size, unknown or multi-document manifests, internal digest mismatches, multiple
gzip members, and trailing payloads. Materialized job views are checked for
0444 files and 0555 directories; production Docker execution adds a read-only
bind mount.
The production update-promotion test must use the protected
`update-production` environment, publish only after a draft release becomes a
published release, reject a non-increasing sequence, and confirm that the OIDC
role cannot use unrelated KMS keys. The R2 token is bucket-scoped Object Read &
Write on `meltora-runner-updates`, so it can delete update objects; the
promotion scripts never issue a delete, and `promote_update_test.sh` fails if
`promote-update.sh` or `promote-update.yml` contains one or a run sends one to
the fake bucket.
`packaging/tests/promote_update_test.sh` runs `promote-update.sh` against fake
`gh`, `cosign`, `aws` and KMS boundaries. It covers promotion of a published
release with immutable artifacts and numbered manifests, a `no-store` pointer
and a 46-hour lifetime, an identical retry, the refresh of the current pointer
without changing its artifacts, and refusal of a non-increasing sequence, a
conflicting immutable object, an untrusted KMS signature, a downgrade without
the halt marker, a draft or pre-0.5.0 release, a tag for another channel, an
unsigned or mismatched checksum file, a base URL with a path, an HTTP S3
endpoint and invalid inputs. Refusals leave the pointer unchanged and no run
prints a secret. The release workflow runs it with the other packaging tests.
Automatic-update coverage in Go:
`internal/updater/refusal_regression_test.go` drives every supply-chain
refusal (unsigned or untrusted signatures, revoked or out-of-window keys,
expired or over-long manifests, wrong channel, downgrade, replay and
equivocation, disallowed manifest or artifact origins, redirects, size and
digest mismatches, and wrong archive members) through `Coordinator.Prepare`
over TLS and proves that the installation is unchanged.
`internal/updater/refusal_error_code_test.go` maps each refusal to the error
code the runner reports in its `runner_update` event.
`internal/updater/artifact_suppression_test.go` proves that a rolled-back
artifact stays suppressed under any later sequence.
`internal/updater/server_inspect_test.go` and `internal/updateipc/inspect_test.go`
cover the read-only `inspect` action. `cmd/meltora-runner/auto_update_test.go`
covers `meltora-runner auto-update status|on|off`, and
`internal/doctor/auto_update_check_test.go` covers the doctor `auto-update`,
`update-manifest` and `updater` rows. The fresh-host doctor test refuses a
production host whose doctor does not report `auto-update: on`.
`internal/updater/update_id_test.go` keys the whole updater transaction by the
app's update ID, refuses a target-version mismatch or a reused update ID with
another target without touching the installation, runs manifest checks before
the target match, and rejects unsafe IDs and targets before any work.
`internal/validation/update_command_test.go` checks the update ID rule shared
with the app and the strict `X.Y.Z` target version. In `internal/daemon/update_test.go`,
`TestUpdateCommandRequiresAStrictTargetVersion`,
`TestPreparePassesTheCommandTargetVersionToTheUpdater` and
`TestPendingUpdateTargetVersionIsRequiredBeforePreparation` cover the target
version from command to Prepare;
`TestDuplicateUpdateCoalescesBeforeTheAutoUpdateGate`,
`TestUpdateCommandBoundaryAndDuplicateCoalescing` and
`TestConcurrentDuplicateUpdateIDsCoalesceRaceFree` cover duplicate coalescing;
and `TestPendingUpdateWithoutTargetVersionIsDiscardedOnceItsDrainExpired` and
`TestPendingUpdateWithoutTargetVersionBeyondTheMaximumDrainIsRefused` cover a
pending update written by an older runner without a target version.
`packaging/tests/fresh_host_doctor_test.sh` runs the runner's enrollment-code
commands against a real directory: a link planted before or right after the
runner clears the path never sends the code outside the state directory.
`legacy_adoption_test.sh` kills the adoption before and after the journal is
moved into place and accepts an empty journal left by an interrupted run.
`packaging/tests/postinstall_test.sh` runs the package `postinstall.sh` against
the install fakes: it creates the state directory as `meltora-runner`, writes
the exact `docker-host.conf` drop-in, leaves log files untouched, is idempotent,
and refuses planted or swapped links for the home, log and state paths.
The packaged job image default (see [configuration.md](configuration.md#job_image))
is covered in four places. `packaging/tests/install_job_image_test.sh` runs
`packaging/install.sh` against the install fakes: a fresh install writes the
packaged `packaging/job-image.txt` into `job_image` and changes no other line;
`--job-image` overrides it; a package without the file, or with the snapshot
value `unpublished-snapshot`, keeps the placeholder and warns; an existing
placeholder (quoted or with a comment) is replaced and the backup is removed; a
failed install restores the placeholder config, with and without a final
newline, compared with `cmp`; a reinstall keeps an operator's `job_image` byte
for byte, with or without `--job-image` (which then warns) and without a final
newline; a config without `job_image` is untouched. It also accepts digest
references (registry with port, an uppercase registry host, tag plus digest,
underscores and dots in the path), refuses tag-only references on a fresh and a
placeholder host with no change, and refuses before any change an empty value,
a newline YAML injection, a comment, quotes, `;`, `$(...)`, backticks, `|`, `&`,
a backslash, spaces, a tab, a short or uppercase digest, an uppercase path or
single-label host, an empty path component, a missing name, a leading `-`, more
than 512 characters, and a packaged `job-image.txt` that is multi-line,
tag-only or not a reference.
`legacy_adoption_test.sh` adopts a 0.4.4 host whose config holds an operator
`job_image` (kept, also with `--job-image`, which warns), one whose config holds
the 0.4.4 placeholder (replaced after the path rewrite, original kept in
`config.yaml.pre-meltora`), and fails such an adoption after the replacement to
prove the legacy host is restored byte for byte. `bootstrap_test.sh` forwards
`MELTORA_RUNNER_JOB_IMAGE` as `--job-image`, passes no flag without it, and
refuses a value without a `@sha256:` digest before any download.
`release_artifacts_fixture_test.sh` fails the release check when a Linux archive
lacks `packaging/job-image.txt`, when its copy differs from `.release/job-image.txt`
(another digest, or a trailing blank line), or when the Darwin archive ships it,
and fails when `.goreleaser.yml` stops archiving `.release/job-image.txt` as
`packaging/job-image.txt` in the `linux` archive. In Go,
`internal/doctor/job_image_check_test.go` fails a `registry.example.com`
placeholder `job_image` with the fix command and leaves real references alone.
The startup path found by the 9974e68 VM proof is covered as follows. The
install, postinstall and adoption tests assert the exact drop-in, whose
`ExecStartPre` waits up to 90 s for `docker version` to answer on the runner's
rootless socket, not only for the socket file. `internal/isolation/docker_wait_test.go`
drives the daemon's Docker retry with a fake clock: backoff 500 ms, 1 s, 2 s up
to 8 s, an immediate return for a daemon that answers, a 60 s bound even when
each probe is slow, and a cancelled context. `TestNewWaitsForARootlessDockerDaemonThatIsStillStarting`
starts the daemon against a fake `docker` whose first two `info` calls fail.
`internal/isolation/job_image_pull_test.go` covers the explicit job image pull:
an image already on the host is only inspected, a missing one is pulled with
`docker pull --quiet` under the 30 minute bound with "pulling" and "pulled"
progress, a failed or timed-out pull names the image, and an invalid reference
never reaches `docker`. The probe argv tests (user mapping, provider CLI,
ownership hand-off and reclaim) and `TestNestedSandboxProbeNeverPullsTheJobImage`
and `TestContainerProviderVersionNeverPullsTheJobImage` require `--pull=never`
on every probe container. `TestNewPullsAMissingJobImageExplicitlyBeforeTheProbes`
and `TestNewRefusesWithTheReasonWhenTheJobImagePullFails` cover daemon start;
`internal/doctor/job_image_pull_check_test.go` covers the doctor
`job-image-pull` row, including that a failed pull starts no probe container.
`internal/doctor/configured_runtime_test.go` skips the host `runtime-<provider>`
lookup under docker isolation and keeps it under direct isolation.
`legacy_adoption_test.sh` requires adoption to run `systemctl enable --now` for
the updater socket only, and a rollback after step 8 to stop it again; it and
`install_job_image_test.sh` require the "kept job_image <ref>" line when the
installer keeps an operator's `job_image`, with "this release ships <ref>" when
the release pins another image.
The bootstrap test uses a fake signed release boundary to cover pinned and
latest Linux installs plus the macOS development path. It proves that a valid
two-binary Linux archive installs, while a missing updater, checksum mismatch,
or failed Cosign verification stops before the packaged installer runs. The
service-installer test exercises legacy migration, preservation of configuration
and state, immutable slots, idempotency, atomic-link rollback, independent
`current` and proven `updater-current` links, and symlink/path boundary rejection
without modifying the host. The systemd test keeps the privilege boundary
explicit: only the root updater can write the installation tree, its service
executes from `updater-current` rather than the candidate runner slot, and the
runner reaches it through a group-restricted socket. The release
artifact test validates the real GoReleaser archive contents and confirms that
the minimal update archive contains exactly the two executables, while
`install.sh` is present in the checksum manifest signed by the release workflow.

## Gated real-Chromium tests

The assistant browser tests that start a real Chromium skip unless
`MELTORA_RUNNER_REAL_CHROMIUM` names a Chromium or Google Chrome binary. The
binary must pass the same `chromium_path` check as a runner: the test user may
neither own nor write it or any directory on the way to it, so a system
package such as `/usr/bin/google-chrome` qualifies and a copy in your home
directory does not. The tests reach only local `httptest` TLS servers and never
the internet.

The daemon sign-in sentinel test also needs the `meltora_realchromium` build
tag. That tag compiles a test-only seam into `internal/assistantbrowser`, which
maps `edge.example.com` to the local login server and pins its certificate.
Without the tag the daemon test skips and says so. Release builds never pass the
tag: `TestNoReleaseOrPackagingPathPassesTheRealChromiumTag` fails if it appears
in `.goreleaser.yml`, `.github/`, `scripts/` or `packaging/`, except the one
tagged `go vet` line in `scripts/check.sh`, and
`TestTheRealChromiumSeamOnlyBuildsWithItsTag` fails if the seam's build
constraint can hold without the tag. Run the suite through the shared heavy lock:

```sh
MELTORA_RUNNER_REAL_CHROMIUM=/usr/bin/google-chrome \
heavy go test -count=1 -race -tags meltora_realchromium -v -run Real \
  ./internal/assistantbrowser/ ./internal/daemon/
```

## Local mock-control-plane test

Local testing deliberately opts into unsafe direct execution. Use only disposable
repositories and credentials:

```sh
go run ./cmd/mock-cp
```

In a second terminal, create a private state directory and enroll using the URL
printed by the mock server:

```sh
install -d -m 0700 /tmp/meltora-runner-dev
printf '%s\n' 'dev-code' > /tmp/meltora-runner-dev/enrollment-code
chmod 0600 /tmp/meltora-runner-dev/enrollment-code

go run ./cmd/meltora-runner enroll \
  --code-file /tmp/meltora-runner-dev/enrollment-code \
  --url http://127.0.0.1:PORT \
  --state-dir /tmp/meltora-runner-dev
```

Use a configuration equivalent to the following, substituting the exact
WebSocket URL and a disposable local repository:

```yaml
control_plane_url: ws://127.0.0.1:PORT/v1/runners/stream
control_plane_http_url: http://127.0.0.1:PORT
state_dir: /tmp/meltora-runner-dev
transport: websocket
isolation: direct
allow_unsafe_direct: true
supervisor: direct
provider: codex
repositories:
  demo:
    url: /absolute/path/to/disposable/repository
```

Then run:

```sh
go run ./cmd/meltora-runner doctor \
  --url http://127.0.0.1:PORT \
  --state-dir /tmp/meltora-runner-dev
go run ./cmd/meltora-runner start --config /tmp/runner-config.yaml
```

Use the mock control plane's test API or the integration-test fixtures for a
valid `start_job` payload. Job specs now reference `repositories` by registered
ID; arbitrary `repository_url` and free-form environment fields are not part of
the protocol. A valid payload also carries the exact `project_id`, `lease_id`,
`manifest_id`, `manifest_digest`, and `workflow_revision` issued by the control plane. Revision
planning fixtures must include the immutable request, reviewed base plan, and
structured feedback. Contract tests assert that passive evidence repeats that
authority exactly and that legacy active-lease databases fail closed after their
schema is migrated.

Discovery tests cover the exact catalog, canonical ordering, deterministic scan
identity, one event per repository, durable replay identity, and rejection of
secrets, authentication caches, binaries, devices, oversized files, and catalog
symlinks without content or digest leakage.

Planning integration tests publish all required plan sections and assert the
strict `plan_published` shape. They also cover both crash windows around durable
event publication, reject a second idempotency key for the same attempt, and
bind a revision event to the exact reviewed base revision ID.

Provider-capacity tests assert the strict manifest-bound wire shape, local
fail-closed validation, UTF-8 byte limits, exact single-repository recovery
lineage, and omission of unsafe or incomplete lineage. The end-to-end build
fixture proves the capacity event repeats the retained lease, manifest, attempt,
and fencing authority accepted by the control plane, emits no competing terminal
outcome, and releases local authority only after durable recording.

Terminal-outcome tests assert the strict manifest-bound `job_finished` shape,
state-to-failure-code consistency, bounded failure detail, and omission of build
provenance that belongs in dedicated evidence events. Journal tests insert
multiple event IDs with one timestamp and prove reconnect replay follows durable
SQLite insertion order instead of lexical ID order. Keyset tests acknowledge a
full first page while replaying 101 events and prove the last event is not
skipped. They also cover finite replay snapshots, send interruption and
reconnect, corrupt-row advancement, legacy schema migration, and monotonic
sequence allocation after acknowledged rows are pruned.

Lease-renewal tests prove the runner waits until the latter third of the current
authority window, emits one stable manifest-bound request per window, rejects
non-increasing or incorrectly fenced extensions, and persists the new window.
The integration fixture runs an agent beyond its original expiry, delivers a
strict `renew_lease` command, and proves that the job completes under renewed
authority. Transport tests also assert that live delivery sends the exact
journaled envelope rather than rebuilding mutable metadata such as `sent_at`.

Inbound-command recovery tests cover durable receive/claim/terminal receipt
transitions, canonical content-digest conflicts, concurrent duplicate delivery,
legacy pending-command adoption, acknowledgement replay, journal pruning, and
effect-before-outcome crash windows. The integration fixture sends the same
command ID with refreshed delivery metadata, verifies the exact accepted
acknowledgement is replayed, and confirms that changed content under that ID is
rejected without applying its effect.

## Troubleshooting

```sh
meltora-runner status --state-dir /var/lib/meltora-runner/state
meltora-runner support-bundle --state-dir /var/lib/meltora-runner/state
meltora-runner scan-agent-config --config /path/to/repository
journalctl -u meltora-runner
journalctl -u meltora-runner-updater
systemctl status meltora-runner-updater.socket
```

- No commands: confirm outbound DNS/TLS and the mTLS certificate with `doctor`.
- Agent cannot reach its provider: `job_network: none` blocks all network. Check
  the restricted network identity, discovery labels, and root egress-policy
  verifier; do not switch to unrestricted bridge networking.
- Agent starts but publishes nothing: inspect MCP socket/token mounting and the
  signed Agent Pack. Hook events are telemetry and cannot replace MCP results.
- Build passes but cannot push: verify the service user's trusted Git credential
  helper or SSH agent and the registered repository URL.
- Runner stays paused: use `resume` only after resolving the emergency-stop cause.
- Repeated restart: inspect the previous systemd logs before changing state; the
  durable journal and lease reconciliation are designed to survive a restart.
