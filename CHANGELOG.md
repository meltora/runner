# Changelog

## Unreleased / v0.5.2

### Added

- Job network `provider_proxy`. Under Docker isolation the runner creates a
  private job network with no route out, plus a small proxy that joins it and
  lets jobs reach only the coding agent's own hosts over HTTPS. Claude Code
  may reach `api.anthropic.com`, `platform.claude.com`,
  `console.anthropic.com` and `claude.ai`; Codex may reach `api.openai.com`,
  `chatgpt.com`, `ab.chatgpt.com` and `auth.openai.com`. Telemetry and update
  checks to any other host are blocked on purpose. The scheduled Claude login
  refresh also runs through the proxy.
- Before each job the runner checks that the proxy is running. If it is not,
  the job fails with a message that names
  `sudo systemctl restart meltora-runner`; the restart starts a new proxy.
- `doctor` has a `job-network-proxy` check: it passes when both networks and
  the proxy are up and a test connection reaches the provider's API host but
  not a package registry, and its line says what jobs can and cannot reach.
- The capability report lists `job_network_modes` and, once the proxy check
  passed, `job_network_verified`.
- When the runner stops, it removes its proxy container, the proxy probe and
  both proxy networks, so stopping or uninstalling the runner leaves no proxy
  containers or networks behind.
- Every configuration fetch sends the `Meltora-Runner-Features` header with
  `job_network_provider_proxy`, so the Meltora app can choose `provider_proxy`
  on the first `configure`, before the runner has sent a capability report.
- `configure --no-doctor` saves the configuration without running the host
  checks, prints that the checks were skipped and which `doctor` command to
  run, and exits 0. Without the flag `configure` still runs `doctor` and
  fails when a check fails.

### Fixed

- With Docker CLI 29, removing a network or container that was already gone
  failed, because Docker 29 adds an `exit status 1` line after "not found" or
  "No such container". The runner now ignores that line. This affected the
  provider proxy shutdown and preview teardown.

### Changed

- `provider_proxy` is the default job network for Claude Code and Codex,
  including configurations that do not set `job_network`. OpenCode keeps
  `none`, and `restricted` works as before.
- Upgrading with the installer no longer asks you to enroll again. An
  enrolled runner is told to run `configure` and `start`, and an enrolled and
  configured runner only to restart the service.
- The `.deb`/`.rpm` post-install message shows the same `sudo meltora-runner
  enroll`, `configure` and `start` steps, and `sudo meltora-runner` works for
  a binary installed at `/usr/bin/meltora-runner`.

### Known limits

- Package registries such as npm and PyPI are blocked, so jobs install only
  dependencies already in the runner's cache.
- Tools that ignore `HTTPS_PROXY` and resolve host names themselves fail.

## v0.5.1

Setting up a runner now takes four commands, with no file to edit and no
environment variables to type:

```sh
curl -fsSL https://meltora.dev/install.sh | sh
sudo meltora-runner enroll
sudo meltora-runner configure
sudo meltora-runner start
```

### Added

- `sudo meltora-runner enroll`, `configure`, `doctor`, `status`, `pause`,
  `resume`, `register-repository` and `support-bundle` switch to the
  `meltora-runner` user, its state folder and its private rootless Docker by
  themselves on a packaged install.
- `sudo meltora-runner start` checks the host, enables and starts the
  service, and waits until it runs. When a check fails, nothing is started
  and the output names the fix.
- `configure` signs the runner in to Claude Code or Codex with its own login,
  kept in the runner's state folder (mode 0700). The sign-in runs in a
  short-lived container from the job image, so the host needs no Claude or
  Codex install, and your own login on the host is never touched. Run
  `configure --sign-in` to sign in again or switch accounts.
- Under Docker isolation, `configure` no longer asks for a program path, and
  every remaining question explains itself and offers a default.
- `configure` runs `doctor` before it prints the start command.
- The capability report always lists the `direct` supervisor, and it reports
  the provider CLIs inside the job image, with whether the runner is signed
  in, under Docker isolation.
- [docs/setup.md](docs/setup.md): a step-by-step guide for people who are not
  Linux administrators, with recipes and what each failed check means. The
  installer links to it.

### Changed

- The installer sets up rootless Docker by default. Opt out with
  `--no-rootless-docker`, or `MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=0` for the
  one-line installer. When `docker-ce-rootless-extras` or `uidmap` is missing
  and the download.docker.com apt source is configured, the installer adds
  them before it changes anything else.
- The installer's next steps show only `enroll`, `configure` and `start`.
- The service runs from the dashboard configuration (`--state-dir`) once
  `configure` has saved it, and from `/etc/meltora-runner/config.yaml`
  otherwise.
- The `claude-login-sync` check tells you to run
  `sudo meltora-runner configure --sign-in` when the runner is not signed in.

### Fixed

- The one-line installer downloads Cosign under a 256 MiB limit and checks its
  pinned size, so verifying a release no longer fails on the current Cosign
  build.

## v0.5.0

The first release under the Meltora Runner name (earlier releases were called
`our-runner`).

- Renamed the binary, user, folders, units and settings to `meltora-runner`.
  The installer moves an `our-runner` host to the new names, keeps its
  enrollment, and puts the old install back if a step fails.
- Automatic updates are on by default for the Linux service. The root-owned
  `meltora-runner-updater` verifies each signed release, switches to it
  atomically and rolls back when the new runner is not healthy.
  `meltora-runner auto-update status|on|off` controls it, and `doctor` reports
  its state.
- The installer sets `job_image` to the release's signed job image when it is
  unset or still the placeholder, and refuses an image without a `sha256`
  digest.
- The service waits for a working rootless Docker API before the runner
  starts, and the runner pulls the job image explicitly instead of inside a
  probe.
