# Operating the runner

This page is for the people who install and run Meltora Runner on their own
hosts. It covers installation in detail, enrollment, upgrading from the old
`our-runner` name, restricted networks, certificates, every command, and the
updater. For a short overview, see the [README](../README.md). Configuration
keys are described in [configuration.md](configuration.md).

## Current production boundary

The supported production target is Linux with systemd and a rootless Docker
daemon owned by the runner's own user. A Docker daemon configured with
`userns-remap` is not supported yet: the runner's host user is not mapped into
that daemon's user namespace, so `meltora-runner start` and `doctor` fail closed
with a message that names the reason. A runner process running as host root is
refused for Docker isolation. macOS and direct process isolation are
development-only. Firecracker isolation is a future hardening layer and is not
implemented here.

A production deployment also needs:

- an immutable job image pinned by `sha256`;
- a runner-owned Git credential helper or SSH agent, never credentials in URLs;
- a pre-created, externally enforced Docker egress network for cloud-backed
  Claude, Codex, or OpenCode jobs;
- control-plane enrollment, Agent Pack, artifact, and update signing keys;
- release checksum/signature verification and tested backup/recovery procedures.

`job_network: none` is the secure default, but cloud-backed agent CLIs cannot
operate without an administrator-provisioned restricted egress network. The
runner verifies that network identity and labels match its configured policy
ID. Prompt-only consultation additionally requires a fresh effective-policy
attestation from the root-owned verifier described below.

## Install on Linux

The recommended installation path is the release installer. The release build
generates `install.sh` from `packaging/bootstrap.sh` with the repository
identity and the release tag baked in (`packaging/scripts/prepare-release.sh`,
run by GoReleaser) and includes it in the signed checksum manifest.

The short form is:

```sh
curl -fsSL https://meltora.dev/install.sh | sh
```

It trusts the HTTPS installation domain for the first script; the release
payload is still verified before it runs. The custom domain must serve or
redirect to the generated release asset, not the unreplaced source template;
meltora.dev serves the configured release's `install.sh` only after its SHA-256
matches the expected value.

The dashboard's enrollment wizard shows the exact command for its configured
release: it downloads `install.sh` into a temporary directory, checks it against
the SHA-256 recorded in the signed checksum manifest, and runs it only if the
check passes, so no unverified code runs:

```sh
(
  set -e
  meltora_runner_dir=$(mktemp -d)
  trap 'rm -rf "$meltora_runner_dir"' EXIT
  cd "$meltora_runner_dir"
  curl --proto '=https' --tlsv1.2 -fsSLo meltora-runner-install.sh 'https://github.com/meltora/runner/releases/download/v0.5.0/install.sh'
  echo '<install.sh SHA-256 from checksums.txt>  meltora-runner-install.sh' | sha256sum -c -
  MELTORA_RUNNER_VERSION='v0.5.0' sh ./meltora-runner-install.sh
)
```

On macOS (development only) use `shasum -a 256 -c -` instead of
`sha256sum -c -`.

The script detects the operating system (Linux or macOS) and the architecture
(amd64 or arm64). It installs the release it was published with, unless
`MELTORA_RUNNER_VERSION` names another tag; the value `latest` resolves the
latest release. It refuses a version older than `v0.5.0` before downloading
anything: "meltora-runner releases start at v0.5.0; for <tag> use that
release's own installer: https://github.com/<repository>/releases/download/<tag>/install.sh".
It downloads the archive, the signed checksum file and the Sigstore bundle,
verifies the GitHub Actions signing identity with Cosign, verifies the archive
SHA-256, and only then invokes the packaged service installer as root (through
`sudo` when it is not already root). If Cosign is unavailable, the script
downloads the pinned Cosign v3.0.6 binary and verifies its embedded SHA-256
before using it. The downloader itself permits only HTTPS, HTTPS redirects, and
TLS 1.2 or newer; users do not need to repeat those internal policy flags in the
public command. Pin a runner version or optionally configure rootless Docker:

```sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_VERSION=v0.5.0 sh

curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=1 sh
```

The installer also reads the old names `OUR_RUNNER_VERSION`,
`OUR_RUNNER_RELEASE_REPOSITORY` and `OUR_RUNNER_SETUP_ROOTLESS_DOCKER` for one
release. It prints `<old name> is deprecated; use <new name>` when only the old
name is set, and stops with `set only <new name>; <old name> is deprecated and
differs` when both are set to different values.

On Linux, the verified archive contains both the unprivileged runner and the
privileged updater. Installation creates an immutable slot under
`/opt/meltora-runner/versions`, atomically switches `/opt/meltora-runner/current`,
and links `/usr/bin/meltora-runner` to `/opt/meltora-runner/current/meltora-runner`.
The root-owned `/opt/meltora-runner/updater-current` link is initialized
directly to the versioned updater binary and is independent of `current`.
Existing configuration and state are preserved during migration. The manual
signed-release path remains available:

```sh
sudo packaging/install.sh --setup-rootless-docker --version 0.5.0 \
  ./meltora-runner ./meltora-runner-updater
sudoedit /etc/meltora-runner/config.yaml
```

### Enroll and start the service

Enrollment must run as the same user as the service so its identity remains
readable by the daemon and inaccessible to other users:

```sh
sudo install -o meltora-runner -g meltora-runner -m 0600 /path/to/code \
  /var/lib/meltora-runner/enrollment-code
sudo -u meltora-runner /usr/bin/meltora-runner enroll \
  --state-dir /var/lib/meltora-runner \
  --code-file /var/lib/meltora-runner/enrollment-code \
  --url https://control-plane.example.com
sudo rm /var/lib/meltora-runner/enrollment-code

runner_uid=$(id -u meltora-runner)
sudo -u meltora-runner env XDG_RUNTIME_DIR=/run/user/$runner_uid \
  DOCKER_HOST=unix:///run/user/$runner_uid/docker.sock \
  /usr/bin/meltora-runner doctor --config /etc/meltora-runner/config.yaml
sudo systemctl start meltora-runner
sudo systemctl status meltora-runner
```

`sudo -u` does not set the runner user's runtime directory, so without these
two variables `doctor` reaches the system Docker socket and reports
`docker-mode` as rootful or unavailable. The service sets the same
`DOCKER_HOST` in its unit. For a manually configured rootless daemon, confirm
the service's `DOCKER_HOST` matches the socket created for the `meltora-runner` UID.

Preview deploys from a build job (`platform_deploy_preview`) need host Git 2.29
or newer. The runner imports unpushed job commits into the repository mirror
under `refs/our-preview/` and protects them from the mirror's
`fetch --prune` with the negative refspec `^refs/our-preview/*`, which older Git
does not support. `doctor` reports this as the `git-version` row and warns on
an older or missing Git; other job types are unaffected. On such a host a
preview deploy of commits the mirror does not already have fails with
`commit_import_failed`.

### Prove a fresh host

To prove the release path on a fresh Ubuntu host, download the release
`install.sh`, then run `packaging/scripts/fresh-host-doctor.sh` as root:

```sh
sudo sh packaging/scripts/fresh-host-doctor.sh --version v0.5.0 \
  --installer ./install.sh --installer-sha256 <published install.sh SHA-256> \
  --url https://control-plane.example.com --enrollment-code-file ./code
```

It requires Ubuntu and the rootless prerequisites (`docker-ce`,
`docker-ce-rootless-extras`, `uidmap`, `systemd-container`), checks the
installer SHA-256, installs the pinned version with rootless Docker setup,
checks that the installed binary is that release build, enrolls with the
one-time code, and runs `doctor` with the runner user's rootless socket
(`--state-dir /var/lib/meltora-runner` by default, or `--config FILE`). It passes
only when `doctor` exits 0, prints no `[FAIL]` line, and reports
`docker-mode: rootless docker`. Warnings are listed but do not fail it. It
hashes and runs a private root-owned copy of the installer, and removes that
copy and the enrollment code copy even when interrupted.

## Install on macOS (development only)

On macOS the installer verifies the release the same way and installs
`/usr/local/bin/meltora-runner`. It prints that macOS is supported for
development only; production runners require Linux. If an old binary exists at
`/usr/local/bin/our-runner`, the installer moves it to
`/usr/local/bin/our-runner.pre-meltora` and makes `/usr/local/bin/our-runner` a
link to `meltora-runner`.

The release archive carries a sample launchd job,
`packaging/launchd/dev.meltora.runner.plist` (label `dev.meltora.runner`). It
runs `/usr/local/bin/meltora-runner start --config /etc/meltora-runner/config.yaml`
in `/var/lib/meltora-runner` and writes `/var/log/meltora-runner/stdout.log` and
`/var/log/meltora-runner/stderr.log`. The installer never installs it. If a job
for the old name (`com.ourplatform.our-runner.plist`) is installed in
`/Library/LaunchDaemons` or `~/Library/LaunchAgents`, the installer prints the
`launchctl bootout` command that unloads it; load `dev.meltora.runner.plist` in
its place.

## Upgrade from `our-runner`

Releases before v0.5.0 used the name `our-runner`. Signed automatic updates do
not cross this rename. Upgrade an existing runner by draining it in the
dashboard, stopping it, and running the new installer.

On Linux, `packaging/install.sh` adopts an existing `our-runner` install
(`/etc/our-runner`, `/var/lib/our-runner`, `/opt/our-runner`,
`our-runner.service` or the `our-runner` user). It first checks that the old
services are stopped:

```sh
sudo systemctl stop our-runner our-runner-updater our-runner-updater.socket
```

It then renames the user and group to `meltora-runner` with the same UID and
GID, moves `/var/lib/our-runner`, `/var/lib/our-runner-updater`,
`/var/log/our-runner` and `/etc/our-runner` to their `meltora-runner` paths,
updates the path prefixes in `config.yaml` and `updater.yaml`, and installs the
new units. `our-runner.service` stays an alias of `meltora-runner.service` until
the next minor release. Each step is recorded first in
`/var/lib/meltora-runner-adoption.journal`, so a failure rolls the host back to
the exact old layout, and an interrupted run is rolled back before the next
attempt. The enrollment identity moves unchanged, so the runner keeps its
runner ID and needs no new enrollment. `/opt/our-runner` stays as the rollback
source, and `/usr/bin/our-runner` runs `meltora-runner`. A custom `state_dir`
outside `/var/lib/our-runner` is kept as it is; the installer prints a note to
check that the `meltora-runner` user can still use it. If an old directory is
on a different filesystem than its new parent, the installer stops instead of
copying it: move it by hand, then rerun the installer. Start the runner again
with `sudo systemctl start meltora-runner` after `doctor` passes.

On macOS and for user-level runners, the installer only replaces the binary;
the state directory fallback below keeps the enrollment.

For one release the old names keep working, with a warning on standard error:

- Running the binary as `our-runner` prints `our-runner is now meltora-runner;
  the our-runner name will be removed in the next minor release`.
- Without `--state-dir` or `state_dir`, the runner uses
  `<user config dir>/meltora-runner`. If only the old `<user config
  dir>/our-runner` directory exists, it uses that one and prints `using legacy
  state directory <path>; stop the runner and rename it to <new path>`;
  `doctor` reports it as a `state-dir` warning. The runner never moves the
  directory itself.
- `OUR_RUNNER_DEVELOPMENT_TRUST_ROOTS_FILE` is read when
  `MELTORA_RUNNER_DEVELOPMENT_TRUST_ROOTS_FILE` is not set, with the same rules
  as the installer variables.

Some identifiers keep the old name on purpose, because they are protocol or
in-container contracts: the `com.ourplatform.*` Docker labels, the
`our-runner-` container name prefix, the egress verifier socket
`/run/our-runner-egress/policy.sock`, the check provenance schema
`our-runner.check-install.v2`, and paths inside the job image.

## Restricted egress networks

Before enabling restricted network access, create the egress-enforced network and apply the discovery
labels checked by the runner:

```text
com.ourplatform.egress-enforced=true
com.ourplatform.egress-policy=<configured egress_policy_id>
```

These mutable Docker labels are not proof of effective egress enforcement.
`meltora-runner doctor` therefore reports a restricted network whose topology and
labels match as `restricted-egress` Warn ("labels are not proof that egress is
enforced on this host"), which does not change its exit code; a missing network,
a label mismatch or an ineligible topology is a Fail. Prompt-only work-intake consultation also requires a root-authenticated policy
agent at `egress_policy_verifier_socket` (default
`/run/our-runner-egress/policy.sock`). Immediately before a provider start, the
runner acquires a nonce-bound enforcement lease over that authenticated Unix
connection. The root agent must atomically pin the immutable Docker network ID,
configured policy ID, enforcement/rules identity, and blocked unauthorized
reachability for the full lease lifetime; it must close the connection if that
guarantee is lost. The runner holds the lease until the provider exits and kills
the provider/container if the verifier disconnects, revokes, or expires it.
Provider output is accepted only after the agent acknowledges that enforcement
was held through the runner's nonce-bound release request. Missing, stale,
mismatched, or ineffective leases fail closed.

This requires a separately deployed root policy agent that is the exclusive
authority for the applicable host firewall/proxy rules. No such agent is bundled
with the runner repository; consultation cannot be enabled until one implements
this lease contract and is provisioned at the configured socket.
Kernel-authenticated verifier IPC is Linux-only; consultation must remain
disabled on other operating systems.

Every agent job on a restricted Docker network also asks the same verifier for
job egress rules immediately before the provider starts. The request
(`schema_version` 2, `kind` `acquire_job_rules`) names the attested network ID,
network name, policy ID, the job container name and `approved_hosts`: the
sorted, normalized hosts from approved network-access grants that apply to the
job (possibly empty), with `approved_hosts_digest`, the lowercase hex SHA-256 of
the compact JSON array of those hosts. The verifier must allow that container
to reach exactly those hosts in addition to the policy's base rules, keep every
other destination denied, and answer with `kind` `job_rules_held`, echoing the
nonce, network ID, policy ID, container name and hosts digest, plus its
`enforcement_id`, the `rules_digest` of the effective rule set including the
job rules, a `lease_id`, `effective: true`,
`unauthorized_reachability_blocked: true` and `observed_at`. The rules stay
applied while the authenticated connection is open, with no fixed expiry; the
verifier must remove them and close the connection if it can no longer hold
them, and must acknowledge the runner's version 2 `release` with
`held_through_release` before removing them. The runner kills the provider if
the connection ends early and fails the job with "host egress rules were not
held through the run" when the release is not acknowledged. When no verifier
answers, or it rejects the request, the job still runs: approved hosts stay
denied at host egress (they remain only in the agent CLI sandbox allowlist), and
the run reports no verified rules. Control planes that announce run guardrails
schema version 2 (offered only to runners that advertise the
`run_network_egress_rules` protocol feature) receive the held enforcement ID,
rules digest and approved hosts in the `egress_rules` field of the
`run_network_policy` event.

## Certificate renewal

Runner certificates are valid for 30 days. The daemon renews its certificate
over its existing mTLS connection (`POST /v1/runners/rotate` on the gateway)
without a new enrollment code. It checks at start and every 15 minutes.

Files in the state directory, all private (`0600`) and written by atomic rename:

- `identity.json`: the key, certificate and CA bundle the runner uses now.
- `pending-identity.json`: the key for the next certificate. It is written
  before the renewal request is sent, so a lost response or a crash resends the
  same key and the control plane returns the same certificate. The certificate
  and CA are added once a valid response arrives.
- `previous-identity.json`: the certificate the runner used before its last
  switch. It is deleted after the gateway first accepts a session with the new
  certificate.

Switch policy: once less than half of the certificate lifetime remains, the
runner obtains the new certificate and switches to it when it holds no active
job lease. With less than 72 hours left it switches even while a lease is
active; that lease ends when the new certificate is activated. A `rotate_cert`
command from the dashboard is acknowledged first, then renews and switches
immediately.

The control plane activates the new certificate when the runner opens its
stream with it; from then on the old certificate is refused. If the gateway
answers that stream upgrade with 401 and the previous certificate is still
valid, the runner logs `certificate rotation was not accepted; continuing with
the previous certificate`, goes back to the previous certificate once, discards
the pending one, and tries again at the next check. A 401 on the previous
certificate is an identity failure as before.

A failed renewal at start is logged, and the daemon keeps running with its
current certificate while that certificate is valid. If the current certificate
has already expired and no renewed certificate is pending, the daemon does not
start (`startup certificate rotation: ...`), and the runner must be enrolled
again.

## Commands

```text
meltora-runner enroll [--url URL] [--state-dir DIR]                # masked code prompt
meltora-runner enroll --code-file FILE [--url URL] [--state-dir DIR]
meltora-runner configure [--gateway URL] [--state-dir DIR] [--non-interactive] [--provider-env NAME=VALUE]
    [--provider-binary PATH] [--acknowledge-direct] [--preview-hosting on|off]
meltora-runner doctor --state-dir DIR               # diagnostics with the fetched configuration
meltora-runner doctor --config FILE
meltora-runner doctor --url URL [--state-dir DIR]  # limited enrollment diagnostics
meltora-runner start [--state-dir DIR]             # fetch the configuration, then start
meltora-runner start --config FILE
meltora-runner status [--state-dir DIR]
meltora-runner pause [--state-dir DIR]
meltora-runner resume [--state-dir DIR]
meltora-runner register-repository --url URL [--state-dir DIR]
meltora-runner scan-agent-config [--config REPOSITORY_PATH]
meltora-runner support-bundle [--state-dir DIR]
meltora-runner version                             # version, release channel, default control plane
meltora-runner help
```

`--url` is optional only for a release build that carries a default control
plane for its channel (see [release channels](release.md#release-channels));
`--url` always overrides it. A source build, or a release built without a
channel URL, stops with
`enroll requires --url (this build has no default control plane)`.

`mcp-serve`, `hook-event` and `plan-command-guard` are spawned by agent CLIs
inside jobs and are not for people to run; see
[security.md](security.md#internal-job-commands-and-tool-names).

### Status and rejected events

`meltora-runner status` prints the state directory, whether the runner is enrolled
and its runner ID, then reads the local journal without changing it:

```text
unacknowledged events: 3
rejected events: 2
rejected for more than 24 hours (may never be accepted): 1
last rejection: runner_event_rejected at 2026-09-29T11:00:00Z
gateway closed the session: invalid_envelope ×2 (last 2026-09-29T10:30:00Z)
```

- `unacknowledged events` are events the control plane has not yet
  acknowledged.
- `rejected events` are unacknowledged events the gateway answered with an
  error. A rejected event stays in the journal and is sent again on every
  reconnect. The runner cannot tell whether the gateway will ever accept it.
- `rejected for more than 24 hours` counts the rejected events first rejected
  more than a day ago. They are the likely permanent ones. Nothing is deleted
  automatically.
- `last rejection` shows the most recent rejection code, when there is one.
- `gateway closed the session` lines count session-level errors that are not
  tied to one event, such as an envelope the gateway could not parse, for the
  last 7 days.

Before the daemon first creates the journal, `status` prints
`journal: not created yet`. If the journal cannot be read, it prints
`journal: unavailable (<reason>)`. Neither case fails the command.
If `journal.db-wal` exists without `journal.db-shm`, `status` prints
`journal: unavailable (wal index missing)` instead of recreating the index; the
daemon rebuilds it on its next start.

## Updates and the updater

Automatic updates use a separate root-owned, socket-activated service. The
runner may request an update through
`/run/meltora-runner-updater/control.sock`, but it cannot write `/opt/meltora-runner`,
`/etc/meltora-runner`, `/usr/bin`, or the updater's state. The updater receives the
systemd listener on file descriptor 3, checks the signed release policy, stages
both executables in a new immutable version slot, preflights them, drains active
work, and atomically moves `current`. The new runner must become healthy within
the configured deadline. Only after that proof does it atomically promote
`updater-current` to the same slot. Until then, recovery continues executing the
previously proven updater binary, so a broken candidate cannot replace the code
responsible for rolling it back. On failure the updater restores the previous
runner slot without promoting the candidate updater. Interrupted transactions
are recovered from root-only state in `/var/lib/meltora-runner-updater`.

Updates are deliberately disabled after installation. Provision the required
trusted release keys in `/etc/meltora-runner/update-trust.json`, review the allowed
origin and channel in `/etc/meltora-runner/updater.yaml`, then set `enabled: true`.
Both files are root-owned and mode `0600`. Threshold signatures, key validity
and revocation, manifest lifetime and sequence, target OS/architecture, size
limits, content digests, and downgrade protection against the root-owned active
runner slot are checked before activation. This remains correct when
`current` and the older recovery-safe `updater-current` intentionally differ.
Multiple slots are retained so rollback does not depend on downloading an older
release.

After provisioning trust and enabling the updater, start its persistent recovery
process so an interrupted activation or missed health deadline is handled even
when the runner cannot reconnect:

```sh
sudo systemctl restart meltora-runner-updater.service
sudo systemctl status meltora-runner-updater.service meltora-runner-updater.socket
```

The service is enabled at installation for boot-time transaction recovery. With
`enabled: false` it exits cleanly without changing the installed release.

Protocol upgrades that introduce new immutable lease or manifest fields require
the fleet to be drained before upgrading runners. Upgrade runners first, then
enable the matching control-plane dispatch contract. A pre-upgrade active lease
cannot be assigned trustworthy manifest authority after the fact, so the runner
migrates the local schema but fails closed with an operator-facing drain error
instead of recovering that lease under guessed identity.

The updater service has only `CAP_SETUID`, `CAP_SETGID`, and `CAP_KILL` in its
capability bounding set. The first two run candidate preflight checks as the
unprivileged runner account; `CAP_KILL` is used only to terminate that
different-UID preflight process group if its timeout expires. It has no
`CAP_SYS_PTRACE` or ambient capabilities.

Automatic updates that are on by default, with a
`sudo meltora-runner auto-update on|off|status` switch, are planned for v0.5.0
and are not in this release yet. Until then, the runner does not ask the
updater for an update by itself: updates are scheduled through the
authenticated control plane after the daemon drains active work, and no
control plane schedules them today. Upgrade by rerunning the installer.
