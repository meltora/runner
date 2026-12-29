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

On a Linux host with Docker installed from Docker's own packages:

```sh
curl -fsSL https://meltora.dev/install.sh | sh
sudo meltora-runner enroll
sudo meltora-runner configure
sudo meltora-runner start
```

1. The installer checks the release signature and checksum, then sets up the
   runner's own user, its private rootless Docker and the service.
2. `enroll` asks for the one-time code from the Meltora app, without showing
   it on screen.
3. `configure` downloads the settings you chose in the app and signs the
   runner in to Claude Code or Codex with the account that should pay for its
   jobs.
4. `start` checks the host and starts the service.

[docs/setup.md](docs/setup.md) walks through each step and covers changing
the account, turning off updates, removing the runner, and what each failed
check means.

## Requirements

- Linux on amd64 or arm64, with systemd. This is the only production target.
- Docker from Docker's own packages. The installer sets up a rootless Docker
  owned by the runner's own user. That needs `dockerd-rootless-setuptool.sh`,
  `docker`, `newuidmap`, `newgidmap`, `runuser` and `loginctl`; when
  `docker-ce-rootless-extras` or `uidmap` is missing and the
  download.docker.com apt source is configured, the installer adds them. On
  Ubuntu 24.04, rootlesskit may need an AppArmor profile; if the setup fails,
  the installer rolls back.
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
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_VERSION=v0.5.1 sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=0 sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_AUTO_UPDATE=off sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_JOB_IMAGE=REF sh
```

`MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=0` skips the rootless Docker setup when
you provide it for the `meltora-runner` user yourself.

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
sudo packaging/install.sh --version 0.5.1 ./meltora-runner ./meltora-runner-updater
```

Add `--no-auto-update` to install with automatic updates off,
`--no-rootless-docker` to skip the rootless Docker setup, and
`--job-image REF` to choose the job image.

### macOS (development only)

The same one-line installer puts the binary at `/usr/local/bin/meltora-runner`.
The release archive includes a sample launchd job,
`packaging/launchd/dev.meltora.runner.plist`. See
[docs/operations.md](docs/operations.md#install-on-macos-development-only).

## Enroll and run as a service

1. Create a one-time enrollment code in the Meltora app and run
   `sudo meltora-runner enroll`. With `sudo`, the runner switches to the
   `meltora-runner` user and its private Docker by itself, so only that user
   can read the runner's identity. For scripts, put the code in a private
   file and pass `--code-file FILE --url URL` instead. A code is never
   accepted as a command-line argument.
2. Run `sudo meltora-runner configure`. It downloads the settings chosen in
   the app, signs the runner in to its coding agent (`--sign-in` repeats the
   sign-in later), and runs `doctor`.
3. Run `sudo meltora-runner start`. It runs `doctor`, enables and starts the
   service, and waits until it is running, so it starts again after a
   reboot.
Full details, including proving a fresh host with
`packaging/scripts/fresh-host-doctor.sh`, are in
[docs/operations.md](docs/operations.md#enroll-and-start-the-service).

## Pause and resume

```sh
sudo meltora-runner pause
sudo meltora-runner resume
```

While the runner is paused, jobs that are already running finish and no new
jobs start. After `resume`, the runner takes new jobs again.

## Everyday commands

| Command | What it does |
| --- | --- |
| `sudo meltora-runner doctor` | Checks the host, Docker, network and job image |
| `sudo meltora-runner configure --sign-in` | Signs the runner in to another Claude or Codex account |
| `sudo meltora-runner status` | Shows enrollment and unsent or rejected events |
| `sudo meltora-runner pause` | Lets running jobs finish and starts no new ones |
| `sudo meltora-runner resume` | Starts taking jobs again after a pause |
| `sudo meltora-runner register-repository --url REPO` | Mirrors a repository for jobs |
| `meltora-runner scan-agent-config` | Lists the agent configuration found in a repository |
| `sudo meltora-runner support-bundle` | Collects diagnostics to share with support |
| `meltora-runner version` | Prints the version, release channel and default control plane |
| `sudo meltora-runner auto-update status` | Shows whether automatic updates are on |

On a packaged install, `sudo` runs these as the `meltora-runner` user with its
state folder and private Docker. The full list is in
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
sudo systemctl disable --now meltora-runner-herdr 2>/dev/null || true
sudo rm -f /etc/systemd/system/meltora-runner.service \
  /etc/systemd/system/meltora-runner-herdr.service \
  /etc/systemd/system/meltora-runner-updater.service \
  /etc/systemd/system/meltora-runner-updater.socket \
  /etc/tmpfiles.d/meltora-runner-updater.conf /etc/meltora-runner-herdr.toml \
  /usr/bin/meltora-runner
sudo rm -rf /etc/systemd/system/meltora-runner.service.d
sudo systemctl daemon-reload
sudo rm -rf /opt/meltora-runner /etc/meltora-runner /var/lib/meltora-runner \
  /var/lib/meltora-runner-updater /var/log/meltora-runner
```

Stopping the service also removes the runner's provider proxy container and
its two Docker networks. This deletes the runner's identity and job history. Remove the
`meltora-runner` user only after you have stopped its rootless Docker daemon
and turned off its lingering (`sudo loginctl disable-linger meltora-runner`).
If you set up herdr to watch jobs, the `meltora-runner-viewers` group stays,
because it may hold people; remove it with `sudo groupdel meltora-runner-viewers`
when nobody needs it. To remove only herdr and keep the runner, run
`sudo meltora-runner configure --remove-herdr` (see
[docs/configuration.md](docs/configuration.md#supervisor)).

## Troubleshooting

1. **`doctor` says `docker-mode` is rootful or unavailable.** Run the
   command with `sudo meltora-runner …` so it uses the runner's private
   Docker. If it still fails, rerun the installer; it repairs the rootless
   Docker setup. Every failed check is explained in
   [docs/setup.md](docs/setup.md#what-a-failed-check-means).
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
sudo meltora-runner status
sudo journalctl -u meltora-runner
sudo meltora-runner support-bundle
```

More tips are in [docs/TESTING.md](docs/TESTING.md#troubleshooting).

## Security model

- **Outbound only.** The runner opens no listening port. It enrolls over HTTPS
  and then talks to Meltora over a mutually authenticated (mTLS) connection.
- **Your secrets stay local.** The runner's private key, your provider
  credentials and your Git credentials live on your host, in files only the
  runner can read.
- **Each job is boxed in.** Jobs run in containers under rootless Docker, as a
  non-root user, with a read-only system and resource limits. By default a job
  can reach only its coding agent's service, through a proxy the runner starts
  for it; see [What jobs can reach](docs/setup.md#what-jobs-can-reach).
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
| `job_network` | `provider_proxy` (default for Claude Code and Codex: only the coding agent's hosts), `none` (default for OpenCode) or `restricted` |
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
