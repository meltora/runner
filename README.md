# Meltora Runner

Meltora Runner is a small service that runs Meltora's coding jobs on a machine
you control.

Meltora plans and tracks the work, but the code is written, built and tested
on your own host. Your repositories, your agent instructions, and your
Claude, Codex or OpenCode credentials stay with you. The runner only connects
out to Meltora; it never opens a port for anyone to connect in.

## How it works

```mermaid
flowchart LR
    app["Meltora app<br/>(control plane)"]
    runner["meltora-runner<br/>on your host"]
    job["Job container<br/>(rootless Docker)"]
    app <-- "outbound mTLS connection" --> runner
    runner -- "starts one job at a time" --> job
```

1. You install the runner and enroll it with a one-time code from the Meltora
   app. The runner gets its own certificate.
2. The runner opens an outbound, encrypted connection to Meltora and waits for
   work.
3. For each job it starts a locked-down container under rootless Docker, runs
   the coding agent inside it, and reports progress back.

## Quick start

On a Linux host with rootless Docker:

```sh
curl -fsSL https://meltora.dev/install.sh | sh
```

The installer checks the release signature and checksum before it installs
anything. Then set your control plane address, enroll with the one-time code
from the Meltora app, check the host, and start the service:

```sh
sudoedit /etc/meltora-runner/config.yaml
sudo runuser -u meltora-runner -- meltora-runner enroll --state-dir /var/lib/meltora-runner/state
runner_uid=$(id -u meltora-runner)
sudo runuser -u meltora-runner -- env XDG_RUNTIME_DIR=/run/user/$runner_uid \
  DOCKER_HOST=unix:///run/user/$runner_uid/docker.sock \
  meltora-runner doctor --config /etc/meltora-runner/config.yaml
sudo systemctl start meltora-runner
```

`enroll` asks for the code without showing it on screen. `doctor` prints one
line per check; fix every `[FAIL]` line before you start the service.

## Requirements

- Linux on amd64 or arm64, with systemd. This is the only production target.
- Rootless Docker owned by the runner's own user. The installer can set it up
  for you (see below); that needs `dockerd-rootless-setuptool.sh`, `docker`,
  `newuidmap`, `newgidmap`, `runuser` and `loginctl` (from
  `docker-ce-rootless-extras` and `uidmap`). On Ubuntu 24.04, rootlesskit may
  need an AppArmor profile; if the setup fails, the installer rolls back.
- `curl`, `tar` and `sudo`.
- Git 2.29 or newer for preview deploys.
- Outbound HTTPS access to your Meltora control plane.
- macOS on amd64 or arm64 works for development only.

## Install

### One-line installer

```sh
curl -fsSL https://meltora.dev/install.sh | sh
```

The script detects your system, downloads the release archive, verifies it,
and installs it under `/opt/meltora-runner`. It links the command to
`/usr/bin/meltora-runner`, creates the `meltora-runner` system user (home
`/var/lib/meltora-runner`, state in `/var/lib/meltora-runner/state`), and
installs the systemd units. Your existing configuration and state are kept.

Options, passed as environment variables:

```sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_VERSION=v0.5.0 sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=1 sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_AUTO_UPDATE=off sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_JOB_IMAGE=REF sh
```

The service gets its rootless Docker socket from the drop-in
`/etc/systemd/system/meltora-runner.service.d/docker-host.conf`, which also
waits up to 90 seconds for the Docker API before the runner starts.

### Job image

On a fresh install, or when `job_image` still holds the `registry.example.com`
placeholder, the installer sets it to the release's own job image
(`packaging/job-image.txt`). It never changes a `job_image` you set. To use
another image, pass `--job-image <ref>` to `install.sh` or set
`MELTORA_RUNNER_JOB_IMAGE=<ref>`, pinned by `@sha256:` digest. See
[docs/configuration.md](docs/configuration.md#job_image).

### Verify signatures

Every release signs `checksums.txt` with Cosign. The installer checks that
signature, then the SHA-256 of the archive, and stops if either check fails.
To check `install.sh` itself before it runs, use the command from the
enrollment wizard in the Meltora app. See
[docs/operations.md](docs/operations.md#install-on-linux).

### Manual install from the archive

Download and verify a release archive yourself, then run the packaged
installer from it:

```sh
sudo packaging/install.sh --setup-rootless-docker --version 0.5.0 \
  ./meltora-runner ./meltora-runner-updater
```

Add `--no-auto-update` to install with automatic updates off, and
`--job-image REF` to choose the job image.

### macOS (development only)

The same one-line installer puts the binary at `/usr/local/bin/meltora-runner`.
The release archive includes a sample launchd job,
`packaging/launchd/dev.meltora.runner.plist`. See
[docs/operations.md](docs/operations.md#install-on-macos-development-only).

## Enroll and run as a service

1. Open `/etc/meltora-runner/config.yaml` and set `control_plane_url`.
2. Create a one-time enrollment code in the Meltora app.
3. Enroll as the service user, so only that user can read the runner's
   identity:

   ```sh
   sudo runuser -u meltora-runner -- meltora-runner enroll --state-dir /var/lib/meltora-runner/state
   ```

   For scripts, put the code in a private file and pass
   `--code-file FILE --url URL` instead. A code is never accepted as a
   command-line argument.
4. Run `doctor` as shown in the [quick start](#quick-start).
5. Start the service and check it:

   ```sh
   sudo systemctl start meltora-runner
   sudo systemctl status meltora-runner
   ```

The service is enabled at install time, so it starts again after a reboot.
Full details, including proving a fresh host with
`packaging/scripts/fresh-host-doctor.sh`, are in
[docs/operations.md](docs/operations.md#enroll-and-start-the-service).

## Everyday commands

| Command | What it does |
| --- | --- |
| `meltora-runner doctor --config FILE` | Checks the host, Docker, network and job image |
| `meltora-runner status` | Shows enrollment and unsent or rejected events |
| `meltora-runner pause` | Lets running jobs finish and starts no new ones |
| `meltora-runner resume` | Starts taking jobs again after a pause |
| `meltora-runner register-repository --url REPO` | Mirrors a repository for jobs |
| `meltora-runner scan-agent-config` | Lists the agent configuration found in a repository |
| `meltora-runner support-bundle` | Collects diagnostics to share with support |
| `meltora-runner version` | Prints the version, release channel and default control plane |
| `sudo meltora-runner auto-update status` | Shows whether automatic updates are on |

On a service host, add `--state-dir /var/lib/meltora-runner/state` and run the
command as the `meltora-runner` user. The full list is in
[docs/operations.md](docs/operations.md#commands).

## Updates

Automatic updates are on by default for the Linux system service. The
root-owned `meltora-runner-updater` service installs each signed release in its
own folder, switches to it atomically, and rolls back if the new runner does
not become healthy. Check or change the setting with:

```sh
sudo meltora-runner auto-update status
sudo meltora-runner auto-update off
sudo meltora-runner auto-update on
```

To install with updates off, pass `--no-auto-update` to `install.sh` or set
`MELTORA_RUNNER_AUTO_UPDATE=off`. A reinstall keeps the current setting, and a
customised `/etc/meltora-runner/updater.yaml` is never overwritten.

- A 0.4.x host needs one reinstall with the current installer. After that,
  automatic updates are on unless you chose to turn them off.
- macOS installs and runners started outside the system service never update
  themselves. Run the installer again to update them.
- `doctor` reports the `auto-update`, `update-manifest` and `updater` rows.

To roll back by hand, turn updates off and install an older release
(`v0.5.0` or later):

```sh
sudo meltora-runner auto-update off
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_VERSION=<older tag> sh
```

The host stays on that release until you turn updates on again. Details are in
[docs/operations.md](docs/operations.md#updates-and-the-updater).

### Upgrade from our-runner

Versions before v0.5.0 were called `our-runner`. Drain the runner in the
Meltora app, stop the old services, and run the new installer:

```sh
sudo systemctl stop our-runner our-runner-updater our-runner-updater.socket
curl -fsSL https://meltora.dev/install.sh | sh
```

The installer moves the old user, folders and settings to the new names and
keeps the runner's enrollment. If any step fails, it puts the old install back.
On macOS it replaces the binary, and the runner keeps using its old state
folder, with a warning, until you rename it. See [docs/operations.md](docs/operations.md#upgrade-from-our-runner).

## Uninstall

There is no uninstall script yet. On Linux, remove the runner by hand:

```sh
sudo systemctl disable --now meltora-runner meltora-runner-updater meltora-runner-updater.socket
sudo rm -f /etc/systemd/system/meltora-runner.service \
  /etc/systemd/system/meltora-runner-updater.service \
  /etc/systemd/system/meltora-runner-updater.socket \
  /etc/tmpfiles.d/meltora-runner-updater.conf /usr/bin/meltora-runner
sudo rm -rf /etc/systemd/system/meltora-runner.service.d
sudo systemctl daemon-reload
sudo rm -rf /opt/meltora-runner /etc/meltora-runner /var/lib/meltora-runner \
  /var/lib/meltora-runner-updater /var/log/meltora-runner
```

This deletes the runner's identity and job history. Remove the
`meltora-runner` user only after you have stopped its rootless Docker daemon
and turned off its lingering (`sudo loginctl disable-linger meltora-runner`).

## Troubleshooting

1. **`doctor` says `docker-mode` is rootful or unavailable.** `runuser` does
   not set the runner user's runtime folder. Pass `XDG_RUNTIME_DIR` and
   `DOCKER_HOST` as in the [quick start](#quick-start).
2. **`enroll requires --url (this build has no default control plane)`.** Your
   build has no built-in control plane address. Add `--url` with your control
   plane address.
3. **The service does not start and logs `startup certificate rotation: ...`.**
   The runner's certificate expired while it was off. Enroll the runner again.
4. **The installer stops with `our-runner.service is active`.** Drain the
   runner, stop the old services, and run the installer again (see
   [Upgrade from our-runner](#upgrade-from-our-runner)).
5. **`doctor` fails the `job-image` row with the `registry.example.com`
   placeholder.** No job can start. Rerun the installer, or set a pinned
   `job_image` (see [Job image](#job-image)).

For anything else, start with:

```sh
sudo runuser -u meltora-runner -- meltora-runner status --state-dir /var/lib/meltora-runner/state
sudo journalctl -u meltora-runner
sudo runuser -u meltora-runner -- meltora-runner support-bundle --state-dir /var/lib/meltora-runner/state
```

More tips are in [docs/TESTING.md](docs/TESTING.md#troubleshooting).

## Security model

- **Outbound only.** The runner opens no listening port. It enrolls over HTTPS
  and then talks to Meltora over a mutually authenticated (mTLS) connection.
- **Your secrets stay local.** The runner's private key, your provider
  credentials and your Git credentials live on your host, in files only the
  runner can read.
- **Each job is boxed in.** Jobs run in containers under rootless Docker, as a
  non-root user, with a read-only system, resource limits, and no network
  unless you set up a restricted, verified one.
- **Nothing runs unverified.** Releases, updates and Agent Packs are signed,
  and the runner checks the signatures before it uses them.
- **It fails closed.** When a check cannot be proven, the runner refuses to run
  the job instead of guessing.

Read [docs/security.md](docs/security.md) for the full model,
[docs/elevated-capabilities.md](docs/elevated-capabilities.md) and
[docs/preview-job-network.md](docs/preview-job-network.md) for specific cases.

## Configuration

The service reads `/etc/meltora-runner/config.yaml`. Start from
[`config.example.yaml`](config.example.yaml). The main keys:

| Key | Meaning |
| --- | --- |
| `control_plane_url` | Address of your Meltora control plane |
| `state_dir` | Where the runner keeps its identity and journal |
| `provider` | Which coding agent to use: `codex`, `claude` or `opencode` |
| `job_image` | The job container image, pinned by `sha256` digest; set by the installer |
| `job_network` | `none` (default) or `restricted` |
| `job_memory_mb`, `job_cpus`, `job_pids` | Limits for each job container |

An enrolled runner can also fetch its settings from the Meltora app with
`meltora-runner configure`. Every key, including repositories, previews,
local checks and provider settings, is described in
[docs/configuration.md](docs/configuration.md).

## Contributing

You need Go 1.26. Build, then run the same checks as CI:

```sh
go build ./cmd/meltora-runner ./cmd/meltora-runner-updater
sh scripts/check.sh
```

`scripts/check.sh` runs gofmt, vet, the tests with the race detector,
govulncheck and gosec. Releases are built by `.github/workflows/release.yml`
from a `vX.Y.Z` tag and published by hand.

- [docs/development.md](docs/development.md): tests, package map
- [docs/TESTING.md](docs/TESTING.md): test setup and the mock control plane
- [docs/release.md](docs/release.md): release channels, signing and gates

## License

This repository does not include a license file yet.
