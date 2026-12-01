# Runner configuration

This page describes configuration keys whose source is not obvious from
`config.example.yaml`. The packaged Linux install keeps its configuration in
`/etc/meltora-runner/config.yaml`, and the unit runs
`meltora-runner start --config /etc/meltora-runner/config.yaml`.

## job_image

`job_image` is the container image every job runs in when `isolation` is
`docker`. The runner refuses to start under Docker isolation unless the value is
pinned by a sha256 digest (`<registry>/<name>@sha256:<64 hex>`). A runner
started with `--state-dir` receives `job_image` from the dashboard; a packaged
host reads it from `/etc/meltora-runner/config.yaml`.

### Where the packaged default comes from

Every release builds the job image, pushes it, signs its digest with Cosign and
writes the digest-pinned reference to `.release/job-image.txt`. That one file is
the source of truth:

- it is published as the `job-image.txt` release asset and listed in
  `checksums.txt`, so the signed checksum bundle covers it;
- GoReleaser copies the same file into both Linux archives as
  `packaging/job-image.txt`, so the archive checksum covers that copy too;
- `packaging/tests/release_artifacts_test.sh` fails the release when the copy in
  either Linux archive differs from `.release/job-image.txt` by a single byte,
  or when an archive lacks it.

Nobody copies the reference by hand. A snapshot build writes
`unpublished-snapshot` instead, and an installer from a snapshot has no default.

### What the installer does

`packaging/install.sh` reads `packaging/job-image.txt` next to itself. The file
must be a regular file holding one digest-pinned reference (or
`unpublished-snapshot`); anything else stops the install with "download the
release archive again".

The installer sets `job_image` only when the configuration holds no operator
value:

| Configuration before the install | Result |
| --- | --- |
| No `config.yaml` (fresh install) | Copied from `config.example.yaml`, then `job_image` is set to the default |
| `job_image` is a `registry.example.com/...` placeholder (any case, quoted or not), including one kept from a 0.4.4 install | The placeholder is replaced; the old file is restored if the install fails |
| `job_image` holds any other value | Left byte for byte as it is, on reinstall and on adoption from 0.4.4 |
| No `job_image` key, or the placeholder on more than one line | Left as it is; the second case prints a warning |
| Placeholder and no default (snapshot package, no `--job-image`) | Left as it is with a warning that names the fix |

The installer never overwrites a `job_image` an operator set. To change one,
edit `/etc/meltora-runner/config.yaml` and run
`sudo systemctl restart meltora-runner`.

### Choosing a different image

Pass `--job-image <ref>` to `install.sh`, or set `MELTORA_RUNNER_JOB_IMAGE` for
the release `install.sh` (the bootstrap passes it on as `--job-image`):

```sh
sudo sh packaging/install.sh --job-image ghcr.io/example/job@sha256:<64 hex>
curl -fsSL <release>/install.sh | MELTORA_RUNNER_JOB_IMAGE=ghcr.io/example/job@sha256:<64 hex> sh
```

The value replaces the packaged default under the same rule: it is written only
on a fresh configuration or over the placeholder. When an operator value is
already set, the installer keeps it and warns that `--job-image` was not
applied.

The reference is checked before anything changes: an optional registry host
(letters of either case, with a dot or a port, or `localhost`), lowercase
repository path components, an optional tag of up to 128 characters, and a
required `sha256:` digest of 64 lowercase hex characters, at most 512
characters in all. Whitespace, newlines, quotes, `$`, backticks and other YAML
or shell syntax are refused, so the value cannot add keys to `config.yaml`.

The digest is required. `job_image` is used only under Docker isolation, and
the runner refuses a `job_image` without `@sha256:<digest>` there, so a
tag-only reference (`ghcr.io/example/job:1.2`) is refused by `install.sh` and by
the bootstrap before anything is downloaded or changed.

### Doctor

`meltora-runner doctor --config /etc/meltora-runner/config.yaml` reports a
`job-image` row that fails while `isolation` is `docker` and `job_image` is a
`registry.example.com` placeholder; other isolation modes get no row. Its
detail names the configuration file and the fix: set
`job_image` to the release's `job-image.txt` reference, or rerun the installer
with `--job-image <ref>`, then restart the service.
