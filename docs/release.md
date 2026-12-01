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
published `install.sh`. The installer requires the bundle identity to match this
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
`RUNNER_DEFAULT_JOB_IMAGE`. The job image is built for the release runner's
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
