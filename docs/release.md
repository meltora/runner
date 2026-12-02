# Releases

This page describes how Meltora Runner releases are built, signed and
published. Operators who only install the runner need the
[README](../README.md#install) and [operations.md](operations.md).

## Release integrity

Linux release archives contain matching `meltora-runner` and
`meltora-runner-updater` binaries. The curl installer uses the full service archive;
automatic updates use a separate minimal
`meltora-runner-update_<version>_linux_<arch>.tar.gz` containing exactly those two
top-level regular binaries, matching the privileged extractor's closed
allowlist. Release archives include SBOMs and checksums;
GoReleaser signs the checksum with
Cosign and publishes `checksums.txt.sigstore.json`. The checksum also covers the
published `install.sh`. Promotion and the installer require the bundle identity to match this
repository's tag-triggered `release.yml` workflow. Like every `curl | sh`
bootstrap, the first script is authenticated by the HTTPS installation domain;
the release payload is then cryptographically verified before privileged code
runs. Security-sensitive operators can download `install.sh`, the checksum, and
its Sigstore bundle separately, verify them, and execute the local script.
Package and self-update signing keys should be separated and protected by the
release system. Operators must test rollback in their environment.

Each release also ships the Agent Pack CLI as
`agentpack_<version>_<os>_<arch>.tar.gz` for `linux` and `darwin` on `amd64`
and `arm64`. Each archive contains exactly the `agentpack` binary, and
`checksums.txt` covers every archive, so the same Sigstore bundle verifies it.
`packaging/tests/release_artifacts_test.sh` fails when any of the four is
missing, holds anything else, or is absent from `checksums.txt`. The runner
archives do not contain `agentpack`.

## Update signing keys

The updater trusts the keys in the root-owned
`/etc/meltora-runner/update-trust.json`. Each entry holds an ECDSA P-256 public
key in `public_key_b64`. Operators manage each key's validity window
(`not_before`, `not_after`) and optional `revoked_at` timestamp in that file.
Keep the primary and secondary keys configured during a signing-key overlap,
and require the matching signature threshold before retiring the old key.

Use asymmetric KMS keys with key spec `ECC_NIST_P256`, usage `SIGN_VERIFY` and
algorithm `ECDSA_SHA_256`. Fill each trust entry's `public_key_b64` from the
matching KMS public key, for example with
`aws kms get-public-key --query PublicKey --output text`, and check the result
with `go run ./cmd/update-manifest check-trust packaging/update-trust.json`.

## Update promotion deployment contract

`.github/workflows/promote-update.yml` promotes a published GitHub release into
the update catalog and refreshes the signature of the current pointer. It never
promotes a draft release. Run it by hand with `mode: promote`, a `release_tag`,
the `channel`, `min_runner` and `min_updater` (both default to `0.5.0`), and
`halt: true` only to publish a version lower than the current pointer. A
schedule (`17 */12 * * *`) re-signs every channel's current pointer so it never
expires; each manifest is valid for 46 hours.

Both jobs run in the `update-production` GitHub environment. Configure these
environment variables:

    UPDATE_AWS_ROLE_ARN              arn:aws:iam::<aws-account-id>:role/meltora-runner-update-promote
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

## Release channels

A release belongs to exactly one channel, chosen by its tag:

| Tag | Channel | GitHub release |
| --- | --- | --- |
| `vX.Y.Z` | `production` | draft, then published by hand; "latest" |
| `vX.Y.Z-staging.N` | `staging` | draft prerelease |
| `vX.Y.Z-develop.N` | `develop` | draft prerelease |

Release builds stamp `internal/daemon.Channel` and
`internal/daemon.DefaultControlPlaneURL` with `-X` from the GoReleaser
environment inputs `MELTORA_RUNNER_CHANNEL` and `MELTORA_RUNNER_CONTROL_PLANE_URL`.
`prepare-release.sh` refuses a channel that does not match the tag and a URL
that is not an HTTPS origin. No control-plane URL is committed: the release
workflow reads it from the repository variables
`MELTORA_RUNNER_CONTROL_PLANE_URL_DEVELOP`, `MELTORA_RUNNER_CONTROL_PLANE_URL_STAGING`
and `MELTORA_RUNNER_CONTROL_PLANE_URL_PRODUCTION`. An empty variable builds that
channel without a default, so `enroll` then needs `--url`.

## Release workflow

`.github/workflows/release.yml` runs on a `v*` tag or by hand
(`workflow_dispatch`) on a tag ref. It only creates a draft release; publishing
stays a manual step. The repository (`github.repository`) and the GHCR
namespace (`ghcr.io/<repository owner>`) come from the workflow context, so a
repository rename needs no file change. A rename does change the signing identity:
`install.sh` verifies `checksums.txt` against the Cosign certificate identity
`https://github.com/<repository>/.github/workflows/release.yml@refs/tags/<tag>`,
so releases signed under the old repository name fail verification once the
installer points at the new name. This fails closed (nothing is installed);
re-release those versions under the new name instead of weakening the check.

Before anything is built, the release job refuses a tag whose commit is not on
`main`, runs `sh packaging/scripts/prepare-release.sh <tag> false preflight`
(the tag, channel, release-version and update-trust gates below, without the
job image), then runs `sh scripts/check.sh format vet test` on the tagged
commit. A tag that fails these gates publishes nothing. The job also runs
`packaging/scripts/refuse-published-tag.sh`, which refuses the tag when it
already has a GitHub release (draft or published) or when
`ghcr.io/<owner>/<repository>-job:<tag>` already exists, and refuses when it
cannot tell. A rerun on an existing tag therefore never pushes and signs a
second digest under that tag. To recover from a run that failed after the push,
cut the next tag (for example `-staging.N+1`, or the next patch version with a
`packaging/release-version` change), or, with the owner's approval, delete the
draft release and the job image version with its signature before rerunning.
Every release then builds the job image with `packaging/job-image/build.sh`,
pushes it to `ghcr.io/<owner>/<repository>-job:<tag>`, signs the digest with
Cosign, verifies that signature against the release workflow identity, and
writes the digest-pinned reference to `job-image.txt`. GoReleaser lists
`job-image.txt` in `checksums.txt`, so the reference is covered by the same
Cosign bundle as the archives. Put that reference in the dashboard's
`RUNNER_DEFAULT_JOB_IMAGE`. GoReleaser also copies the same file into each
Linux archive as `packaging/job-image.txt`, and
`packaging/tests/release_artifacts_test.sh` fails the release when that copy
differs from `.release/job-image.txt`. The job image is built for the release runner's
architecture (linux/amd64) only.

## Version and trust gates

`packaging/release-version` holds the next release version (`X.Y.Z`). The
source default of `internal/daemon.Version` must equal it (a unit test checks
this), and `prepare-release.sh` refuses a tag whose `X.Y.Z` core differs from
it. A production tag also needs a provisioned `packaging/update-trust.json`:
`go run ./cmd/update-manifest check-trust packaging/update-trust.json` must
pass, so at least `signature_threshold` P-256 keys are currently valid.
Staging and develop tags accept the empty file, which keeps automatic updates
disabled. Snapshot builds skip these gates and write the placeholder
`unpublished-snapshot` to `.release/job-image.txt`.

## Build the job image locally

Nothing is pushed without `--push`:

```sh
sh packaging/job-image/build.sh meltora-runner-job:local
```
