# Runner automatic updates (Task R)

Runner-side record for the RUNNER-AUTO-UPDATE contract. The acceptance
contract, requirement statuses and review evidence live in the platform
repository at `docs/development/runner-auto-update.md` (Task R section). This
file holds the runner-side decisions and the README text that is ready to merge.

## Status

review_ready. The README is not edited in this slice. The two sections below
replace `## Updates and release integrity` and
`### Update promotion deployment contract` in `README.md` when the README rename
pass lands. They use the `meltora-runner` names.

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
  upgrade keeps the host's current `enabled` value and keeps a customised
  `updater.yaml` unchanged.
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
  | `already_installed`, `equivocation`, `transaction_mismatch`, `not_prepared`, `release_suppressed`, `rate_limited` | unchanged |
  | `update_failed` | everything else, including an unreachable catalog and a `min_runner` or `min_updater` gate |

## README: Updates and release integrity

```markdown
## Updates and release integrity

Automatic updates are on by default. A new Linux install sets `enabled: true`
in `/etc/meltora-runner/updater.yaml` and follows the channel the binary was
built for. To install with updates off, pass `--no-auto-update` to
`packaging/install.sh` or set `MELTORA_RUNNER_AUTO_UPDATE=off` for the
bootstrap script. Reinstalling or upgrading keeps the host's current setting,
and a customised `updater.yaml` is never overwritten.

Check or change the setting on a host:

    meltora-runner auto-update status
    sudo meltora-runner auto-update on
    sudo meltora-runner auto-update off

`status` prints whether updates are on, the channel and manifest origin, the
updater phase and installed version, and the last release that was rolled
back. `on` validates the configuration and the trust file before it writes
anything, then restarts `meltora-runner-updater.service`. `off` refuses while
an update is in progress; run it again when the update finishes. Turning
updates on again does not retry a release that was rolled back on this host;
that release stays suppressed until a newer one installs and proves healthy.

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
updater's state. The runner and root can also ask the updater for its state
through a read-only `inspect` request that never changes it. The updater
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

and these environment secrets, an R2 API token with bucket-scoped Object Read &
Write on `meltora-runner-updates` (the narrowest R2 token; it can delete, and
the promotion scripts never do):

    UPDATE_S3_ACCESS_KEY_ID
    UPDATE_S3_SECRET_ACCESS_KEY

Required reviewers on `update-production` also hold the scheduled refresh until
someone approves it. Use a deployment branch rule instead of reviewers, or the
pointer expires while it waits.

`UPDATE_PUBLIC_BASE_URL` is the HTTPS origin served by the bucket, with no path.
Catalogs are published at `updates/<channel>/manifest.json` with
`Cache-Control: no-store`; numbered manifests and artifacts under
`updates/artifacts/<tag>/` are immutable. The shipped runner configuration reads
`https://updates.meltora.dev/updates/<channel>/manifest.json`. The GitHub OIDC
role needs only `kms:Sign` and `kms:Verify` on the named signing keys. The R2
token is bucket-scoped Object Read & Write on `meltora-runner-updates`: R2
tokens cannot be limited to a prefix and cannot exclude delete, so the token
can delete objects. The promote and refresh jobs never issue a delete, and
`packaging/tests/promote_update_test.sh` fails if the script or the workflow
contains one or if a run sends one to the fake bucket. Promotion
rejects a sequence that is not strictly greater than the published one, except
for a byte-identical retry. Immutable objects also accept only byte-identical
retries; conflicting content fails closed. Before anything is uploaded, the
signed manifest is verified against `packaging/update-trust.json` with
`update-manifest verify`.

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
