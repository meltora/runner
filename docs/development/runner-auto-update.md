# Runner automatic updates (Task R)

Runner-side record for the RUNNER-AUTO-UPDATE contract. The acceptance
contract, requirement statuses and review evidence live in the platform
repository at `docs/development/runner-auto-update.md` (Task R section). This
file holds the runner-side decisions and the README text that is ready to merge.

## Status

Task R: verified (review approved at `e6b52d8`; see "Review verdict"). The
slice is not done: the live proof on a real host is still open. The README is
not edited in this slice. The two sections below
replace `## Updates and release integrity` and
`### Update promotion deployment contract` in `README.md` when the README rename
pass lands. They use the `meltora-runner` names. The second section replaces
the whole README section, including the line that recommends required
reviewers on `update-production`.

Directed repair (review of df9c073) is applied: the update command carries the
target version, the updater keys its transaction on the app's `update_id`, the
README text below is corrected and completed, and the low findings are fixed or
documented under "Known limits".

## Decisions

- `packaging/update-trust.json` is unchanged. `update-manifest check-trust`
  accepts it (1 key, threshold 1, 1 currently valid).
- Signing uses AWS KMS through GitHub OIDC: role
  `arn:aws:iam::869486771101:role/meltora-runner-update-promote`, environment
  `update-production`, key alias `alias/meltora-runner-update-2026` in
  `eu-central-1`. Objects go to the R2 bucket `meltora-runner-updates`, served at
  `https://updates.meltora.dev`.
- Automatic updates are on by default for new installs. `--no-auto-update`
  (installer) and `MELTORA_RUNNER_AUTO_UPDATE=off` (bootstrap) opt out. An
  upgrade of a 0.5 host keeps its current `enabled` value and keeps a
  customised `updater.yaml` unchanged. A 0.4.x default file (legacy digest) is
  replaced by the shipped file, so updates become on unless the operator opts
  out.
- `meltora-runner auto-update on` does not clear the suppression of a
  rolled-back release. Only a later healthy update clears it.
- `meltora-runner doctor` has no JSON output, so the new rows are text only.
- Prepare refusals report one of these `runner_update` error codes:

  | Code | Refusals |
  | --- | --- |
  | `manifest_signature_invalid` | unsigned envelope, untrusted key, foreign key under a trusted ID, threshold not met, key outside its validity window, revoked key |
  | `manifest_expired` | expired, lifetime over 48 hours, `issued_at` in the future beyond the clock skew |
  | `manifest_channel_mismatch` | manifest channel differs from the build channel |
  | `manifest_downgrade` | release older than the running version, sequence below the observed one, same sequence with a different payload, release ID reused at a new sequence |
  | `manifest_origin_not_allowed` | manifest or artifact URL outside the allowed origins, a redirect to another origin, a non-HTTPS URL |
  | `artifact_integrity` | size or digest mismatch, wrong archive members, corrupt archive |
  | `target_version_mismatch` | the signed manifest passed every check above but offers a different version than the command's `target_version` |
  | `already_installed`, `equivocation`, `transaction_mismatch`, `not_prepared`, `release_suppressed`, `rate_limited` | unchanged |
  | `update_failed` | everything else, including an unreachable catalog and a `min_runner` or `min_updater` gate |

  The app treats `target_version_mismatch` as a plain failure of that update.
  Artifact checks (`manifest_origin_not_allowed` for an artifact URL,
  `artifact_integrity`) run at download time, after the version match, so a
  command with the wrong target reports `target_version_mismatch` and nothing
  is downloaded.
- The update command is
  `{"command":"update","update_id":"…","target_version":"X.Y.Z","drain_deadline":"…"}`.
  `update_id` follows the shared ID rule (1 to 128 characters of
  `[A-Za-z0-9._-]`, starting with a letter or digit, not `.` or `..`).
  `target_version` is a strict `X.Y.Z` with no prefix, at most 32 characters and
  each part at most 2147483647. A command without either is refused. The
  runner's decoder still rejects unknown fields. `api/runner/v1/testdata/command--update.json`
  is a byte-identical copy of the app fixture
  `src/server/runner-protocol/v1/fixtures/valid/command--update.json`.
- The daemon stores `target_version` in the pending update record next to
  `update_id` and sends both in the IPC Prepare request:
  `{"schema_version":1,"request_id":"…","action":"prepare","update_id":"…","target_version":"X.Y.Z"}`.
  Other IPC actions reject `target_version`.
- A redelivered command with the same `update_id` coalesces with the running
  drain before the automatic-update gate, so turning updates off during a drain
  does not turn a redelivery into a refusal. A different `update_id`, or the
  same one with another target, is refused while a drain runs.
- The updater keys its transaction on the app's `update_id`, not on the signed
  manifest's `release_id`, which changes on every promote and on the 12 hour
  refresh. Prepare validates both inputs before any lock or state write, runs
  rate limiting and every manifest check (signature, expiry, channel,
  downgrade, origin, gates, suppression), then requires the manifest version to
  equal `target_version`. The release ID of the manifest that was prepared is
  kept as `pending_release_id`. A healthy update records `installed_update_id`;
  a rollback records `failed_update_id` with the failed release. Status reports
  both, so the daemon reconciles an update by its own ID.
- Reusing an `update_id` with a different target is refused with
  `transaction_mismatch` and changes nothing, whether the transaction is
  prepared, waiting for health, installed or rolled back. The same ID and target
  while prepared returns the prepared status.
- `meltora-runner auto-update on` refuses an `updater.yaml` that is not owned by
  root and points to the installer.
- `release.yml` passes `MELTORA_RUNNER_UPDATE_ORIGIN` (repository variable, default
  `https://updates.meltora.dev`) to the preflight step and to GoReleaser, whose
  hook renders `updater.yaml`.

## Known limits

- Moving a host from a staging build to a production build leaves automatic
  updates off, because the updater refuses a configuration whose channel
  differs from the build. Check with `meltora-runner auto-update status` after
  the reinstall and turn them on with `sudo meltora-runner auto-update on`.
- `inspect` changes nothing itself, but it reads status the same way as the
  runner, so if a health deadline has passed it completes that rollback.
- `auto-update off` during a drain or an update fails with "an update is in
  progress"; it does not cancel the update. Run it again when it finishes.
- An expired manifest is not re-signed by the updater. The scheduled refresh
  re-signs the current pointer; if the pointer has already expired, run a fresh
  `mode: promote` so hosts can update again.
- `packaging/tests/release_artifacts_test.sh` checks a real GoReleaser `dist/`
  directory and fails without one. It runs in `release.yml` after GoReleaser;
  locally, `release_artifacts_fixture_test.sh` covers the same checks.
- The platform contract (`docs/development/runner-auto-update.md` in the app
  repository) still recommends required reviewers on `update-production`; that
  must change there, because the scheduled refresh runs in that environment.
- A `target_version_mismatch` refusal increments `ConsecutiveFailures`
  (`internal/updater/coordinator.go`, the version match in `Prepare`), so the
  next valid Prepare on that host is backed off as if a real update had failed.
- A pending update in phase `draining` or `preparing` written by a runner
  without `target_version` is discarded at start once its drain deadline has
  passed, through the same expired-drain path (an `expired` event with
  `drain_deadline_exceeded`). Before the deadline the runner refuses to start
  and names the file and the deadline
  (`TestPendingUpdateWithoutTargetVersionIsDiscardedOnceItsDrainExpired`).

## Review verdict

Task R was approved by a fresh reviewer at `e6b52d8`: REQ-01 to REQ-13
verified, and the runner side of D-1 verified. Follow-ups from that review,
recorded in `docs(runner): record the approved update repair review and its
follow-ups`:

- `docs/TESTING.md` lists `internal/updater/update_id_test.go`,
  `internal/validation/update_command_test.go` and the daemon target-version and
  duplicate-coalescing tests.
- The manual-rollback README text below says the older tag must be `v0.5.0` or
  later, because `packaging/bootstrap.sh` refuses earlier tags.
- A pending update without `target_version` no longer blocks start once its
  drain expired (fixed in `8de7746`, see "Known limits").
- The `target_version_mismatch` back-off is listed under "Known limits".

## Directed repair evidence

Changed paths: `internal/validation/update_command.go`,
`internal/validation/update_command_test.go`, `internal/updateipc/{protocol,client,protocol_test}.go`,
`internal/updater/{types,coordinator,state,activate,server}.go` and their tests,
`internal/updater/update_id_test.go`, `api/runner/v1/jobs.go`,
`api/runner/v1/testdata/command--update.json`, `internal/daemon/update.go`,
`internal/daemon/update_test.go`, `cmd/meltora-runner/auto_update.go`,
`cmd/meltora-runner/auto_update_test.go`, `packaging/install.sh`,
`.github/workflows/release.yml`, `packaging/tests/prepare_release_test.sh`, this
record.

| Finding | Tests |
| --- | --- |
| Target version, update ID keying | `TestAppUpdateIDDrivesTheWholeTransactionIndependentOfReleaseID`, `TestTargetVersionMismatchRefusesWithoutTouchingTheInstallation`, `TestInstalledAndFailedUpdateIDsStayKeyedByUpdateID`, `TestSameUpdateIDAndTargetWhilePreparedIsANoOp`, `TestPreparePassesTheCommandTargetVersionToTheUpdater`, `TestPendingUpdateTargetVersionIsRequiredBeforePreparation`, `TestUpdateCommandRequiresAStrictTargetVersion`, the `target_version_mismatch` case in the refusal error-code table |
| Reused ID with another target leaves state unchanged | `TestReusingAnUpdateIDWithAnotherTargetLeavesTheTransactionUnchanged` (prepared, awaiting health, installed, rolled back; state bytes identical, no catalog call) |
| Downgrade, channel and expiry run before the version match | `TestManifestChecksRunBeforeTheTargetVersionMatch` (14 manifest refusals with a wrong target keep their own code; suppression wins over a mismatch) |
| 12 hour refresh mid-transaction | `TestManifestRefreshMidTransactionDoesNotBreakTheUpdate` |
| Bounded, safe update ID | `TestPrepareRejectsUnsafeUpdateIDsAndTargetsBeforeAnyWork`, `TestStateRejectsMalformedUpdateIDFields`, validation `update_command_test.go` |
| Golden app fixture | `TestGoldenAppUpdateCommandDecodesAndValidates` (byte-identical copy of the app fixture) |
| Duplicate drain before the gate | `TestDuplicateUpdateCoalescesBeforeTheAutoUpdateGate` |
| Root-owned config for `on` | `TestAutoUpdateOnRefusesAConfigThatIsNotRootOwned`, `TestSystemAutoUpdateHostRequiresRootOwnership` |
| Update origin in `release.yml` | `packaging/tests/prepare_release_test.sh` (failed before the workflow change, passes after) |
| Installer next steps | fresh-install output now reads 1, 2, 3 with doctor once; `install_test.sh` passes |

Candidate coverage: the daemon, updater, IPC and validation packages cover every
new branch above; the README text is documentation only.

Gates: `gofmt -l .` empty; `go vet ./...` clean;
`go test -race -count=1 -timeout 20m ./...` 7420 passed in 59 packages; every
`packaging/tests/*_test.sh` passes except `release_artifacts_test.sh`, which
needs a GoReleaser `dist/`; shellcheck finding counts on `install.sh` and
`prepare_release_test.sh` equal the base; actionlint clean on `release.yml`;
`scripts/check-legacy-names_test.sh` passes.

## README: Updates and release integrity

```markdown
## Updates and release integrity

Automatic updates are on by default. A new Linux install sets `enabled: true`
in `/etc/meltora-runner/updater.yaml` and follows the channel the binary was
built for. To install with updates off, pass `--no-auto-update` to
`packaging/install.sh` or set `MELTORA_RUNNER_AUTO_UPDATE=off` for the
bootstrap script. Reinstalling or upgrading a 0.5 host keeps its current
setting, and a customised `updater.yaml` is never overwritten. A host installed
by a 0.4.x installer has the old default file, so the upgrade replaces it with
the shipped one and updates are on unless you pass `--no-auto-update` or set
`MELTORA_RUNNER_AUTO_UPDATE=off`.

Automatic updates only cover the Linux system service. A 0.4.x host needs one
reinstall with the current bootstrap script before it can update itself. A
macOS install, and a runner started outside the system service (for example a
binary run from a user's home directory), never updates itself; upgrade it by
rerunning the bootstrap script.

The packaged Linux install uses these paths:

    /opt/meltora-runner                         version slots and the current link
    /etc/meltora-runner                         configuration, updater.yaml, update-trust.json
    /var/lib/meltora-runner                     home of the meltora-runner account
    /var/lib/meltora-runner/state               runner state
    /var/lib/meltora-runner-updater             updater transaction state (root only)
    /etc/systemd/system/meltora-runner.service.d/docker-host.conf
                                                Docker host for the system service

The service reads its Docker host from the drop-in, so `machinectl` is no
longer needed to start or inspect it.

Check or change the setting on a host:

    meltora-runner auto-update status
    sudo meltora-runner auto-update on
    sudo meltora-runner auto-update off

`status` prints whether updates are on, the channel and manifest origin, the
updater phase and installed version, and the last release that was rolled
back. `on` validates the configuration and the trust file before it writes
anything, then restarts `meltora-runner-updater.service`. `off` refuses while
an update is in progress, including while the runner drains work for one; it
does not cancel the update, so run it again when the update finishes. `on`
also refuses an `updater.yaml` that is not owned by root; rerun the installer
to repair it. Turning updates on again does not retry a release that was
rolled back on this host; that release stays suppressed until a newer one
installs and proves healthy.

To go back to an older release by hand, turn updates off first, then rerun the
bootstrap script with the older tag. The older tag must be `v0.5.0` or later;
the bootstrap script refuses earlier tags and points to that release's own
installer:

    sudo meltora-runner auto-update off
    curl -fsSL https://<installation domain>/install.sh | MELTORA_RUNNER_VERSION=<older tag> bash

The host stays on that release while updates are off. Turning them on again
moves it forward to the current release of its channel.

`meltora-runner doctor` reports three rows:

- `auto-update`: on or off, the channel and the manifest origin.
- `update-manifest`: the newest signed release, who signed it and until when
  the signature is valid, or why the manifest was refused.
- `updater`: idle with the installed version, an update in progress, the last
  rolled-back release, or that the updater is not answering.

An expired manifest or an unreachable update origin is a warning: updates
pause until the platform re-signs the manifest. An untrusted signature, a wrong
channel, a downgrade or a replayed manifest is a failure.

Updates run in a separate root-owned, socket-activated service. The runner may
request an update through `/run/meltora-runner-updater/control.sock`, but it
cannot write `/opt/meltora-runner`, `/etc/meltora-runner`, `/usr/bin` or the
updater's state. Each request names the platform's update ID and the version
it targets; the updater refuses a signed manifest that offers any other
version. The runner and root can also ask the updater for its state through an
`inspect` request. It changes nothing itself, but if a new runner missed its
health deadline, any status read, including `inspect`, completes that
rollback. The updater
receives the systemd listener on file descriptor 3, checks the signed release
policy, stages both executables in a new immutable version slot, preflights
them, drains active work and atomically moves `current`. The new runner must
become healthy within the configured deadline. Only after that does the updater
promote `updater-current` to the same slot. Until then, recovery keeps running
the previously proven updater binary, so a broken candidate cannot replace the
code responsible for rolling it back. On failure the updater restores the
previous runner slot, records the failed release and suppresses its artifact
digest under any later sequence. Interrupted transactions are recovered from
root-only state in `/var/lib/meltora-runner-updater`.

`/etc/meltora-runner/updater.yaml` and `/etc/meltora-runner/update-trust.json`
are owned by `root:meltora-runner` with mode `0640`. The updater refuses a
configuration whose channel or origin does not match the build. Threshold
signatures, key validity and revocation, manifest lifetime (at most 48 hours)
and sequence, target OS and architecture, size limits, content digests and
downgrade protection against the root-owned active runner slot are checked
before activation. Each refusal is reported to the platform with a specific
error code. Several slots are retained, so a rollback does not depend on
downloading an older release.

The updater service is enabled at installation for boot-time transaction
recovery. With `enabled: false` it exits without changing the installed
release.

Protocol upgrades that introduce new immutable lease or manifest fields require
the fleet to be drained before upgrading runners. Upgrade runners first, then
enable the matching control-plane dispatch contract. A pre-upgrade active lease
cannot be assigned trustworthy manifest authority after the fact, so the runner
migrates the local schema but fails closed with an operator-facing drain error
instead of recovering that lease under a guessed identity.

The updater service has only `CAP_SETUID`, `CAP_SETGID` and `CAP_KILL` in its
capability bounding set. The first two run candidate preflight checks as the
unprivileged runner account; `CAP_KILL` is used only to stop that preflight
process group if its timeout expires. It has no `CAP_SYS_PTRACE` or ambient
capabilities.
```

## README: Update promotion deployment contract

```markdown
### Update promotion deployment contract

`.github/workflows/promote-update.yml` promotes a published GitHub release into
the update catalog and refreshes the signature of the current pointer. It never
promotes a draft release. Run it by hand with `mode: promote`, a `release_tag`,
the `channel`, `min_runner` and `min_updater` (both default to `0.5.0`), and
`halt: true` only to publish a version lower than the current pointer. A
schedule (`17 */12 * * *`) re-signs every channel's current pointer so it never
expires; each manifest is valid for 46 hours.

Both jobs run in the `update-production` GitHub environment. Configure these
environment variables:

    UPDATE_AWS_ROLE_ARN              arn:aws:iam::869486771101:role/meltora-runner-update-promote
    UPDATE_AWS_REGION                eu-central-1
    UPDATE_KMS_KEY_ID_PRIMARY        alias/meltora-runner-update-2026
    UPDATE_SIGNING_KEY_ID_PRIMARY    meltora-update-2026
    UPDATE_KMS_KEY_ID_SECONDARY      optional, during a key overlap
    UPDATE_SIGNING_KEY_ID_SECONDARY  optional, during a key overlap
    UPDATE_BUCKET                    meltora-runner-updates
    UPDATE_PUBLIC_BASE_URL           https://updates.meltora.dev
    UPDATE_S3_ENDPOINT               https://<cloudflare-account-id>.r2.cloudflarestorage.com

and these environment secrets, an R2 API token:

    UPDATE_S3_ACCESS_KEY_ID
    UPDATE_S3_SECRET_ACCESS_KEY

Do not add required reviewers to `update-production`. The scheduled refresh
runs in the same environment, so a reviewer rule would hold it until someone
approves it and the current pointer would expire while it waits. Limit the
environment with a deployment branch rule for the default branch instead.

`UPDATE_PUBLIC_BASE_URL` is the HTTPS origin served by the bucket, with no path.
Catalogs are published at `updates/<channel>/manifest.json` with
`Cache-Control: no-store`; numbered manifests and artifacts under
`updates/artifacts/<tag>/` are immutable. The shipped runner configuration reads
`https://updates.meltora.dev/updates/<channel>/manifest.json`. The GitHub OIDC
role needs only `kms:Sign` and `kms:Verify` on the named signing keys. The R2
token is bucket-scoped Object Read & Write on `meltora-runner-updates`, the
narrowest R2 permission that can upload. R2 tokens cannot be limited to a
prefix and cannot exclude delete, so this token is able to delete objects;
nothing in the bucket is protected from it. What is guaranteed is that the
promote and refresh jobs never send a delete:
`packaging/tests/promote_update_test.sh` fails if the script or the workflow
contains a delete command or if a run sends one to the fake bucket. Keep the
token only in this environment.

Promotion rejects a manifest sequence that is not strictly greater than the
published one; there is no retry exception for the catalog pointer, and a rerun
signs a new sequence. Only immutable objects (numbered manifests and artifacts)
accept a retry, and only with byte-identical content; conflicting content fails
closed. Before anything is uploaded, the signed manifest is verified against
`packaging/update-trust.json` with `update-manifest verify`.

Use asymmetric KMS keys with key spec `ECC_NIST_P256`, usage `SIGN_VERIFY` and
algorithm `ECDSA_SHA_256`. Fill each trust entry's `public_key_b64` from the
matching KMS public key, for example with
`aws kms get-public-key --query PublicKey --output text`, and check the result
with `go run ./cmd/update-manifest check-trust packaging/update-trust.json`.
Each key has a validity window and an optional `revoked_at` timestamp. Keep the
primary and secondary keys configured during a key overlap, and require the
matching signature threshold before retiring the old key.

Linux release archives contain matching `meltora-runner` and
`meltora-runner-updater` binaries. The curl installer uses the full service
archive; automatic updates use a separate minimal
`meltora-runner-update_<version>_linux_<arch>.tar.gz` that contains exactly
those two top-level regular files, matching the updater's closed allowlist.
Release archives include SBOMs and checksums. GoReleaser signs the checksum
file with Cosign and publishes `checksums.txt.sigstore.json`; the checksums also
cover the published `install.sh`. Promotion and the installer require the
bundle identity to match this repository's tag-triggered `release.yml`
workflow. Like every `curl | sh` bootstrap, the first script is authenticated by
the HTTPS installation domain; the release payload is then verified
cryptographically before privileged code runs. Security-sensitive operators can
download `install.sh`, the checksums and the Sigstore bundle separately, verify
them and run the local script. Operators must test rollback in their
environment.

Each release also ships the Agent Pack CLI as
`agentpack_<version>_<os>_<arch>.tar.gz` for `linux` and `darwin` on `amd64`
and `arm64`. Each archive contains exactly the `agentpack` binary, and
`checksums.txt` covers every archive, so the same Sigstore bundle verifies it.
`packaging/tests/release_artifacts_test.sh` fails when any of the four is
missing, holds anything else, or is absent from `checksums.txt`. The runner
archives do not contain `agentpack`.
```
