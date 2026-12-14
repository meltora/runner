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

`packaging/install.sh` also accepts `--no-auto-update` (see
[updates](#updates-and-the-updater)) and `--job-image REF` (see
[configuration.md](configuration.md#job_image)). The bootstrap script passes
them on from `MELTORA_RUNNER_AUTO_UPDATE=off` and `MELTORA_RUNNER_JOB_IMAGE`.

A release archive ships a rendered `packaging/updater.yaml`. A source checkout
has only `packaging/updater.yaml.tmpl`, so render it before running
`install.sh` from the checkout:

```sh
sh packaging/scripts/render-updater-config.sh packaging/updater.yaml.tmpl \
  production false https://updates.meltora.dev > packaging/updater.yaml
```

Without a rendered file, or with one that still holds template placeholders,
`install.sh` stops before it changes anything on the host.

The packaged Linux install uses these paths:

```text
/opt/meltora-runner                         version slots and the current link
/etc/meltora-runner                         configuration, updater.yaml, update-trust.json
/var/lib/meltora-runner                     home of the meltora-runner account
/var/lib/meltora-runner/state               runner state
/var/lib/meltora-runner-updater             updater transaction state (root only)
/etc/systemd/system/meltora-runner.service.d/docker-host.conf
                                            Docker host for the system service
```

The service reads its Docker host from the drop-in, so `machinectl` is not
needed to start or inspect it. The drop-in also waits up to 90 seconds for the
rootless Docker API to answer before the runner starts.

`--setup-rootless-docker` needs `dockerd-rootless-setuptool.sh`, `newuidmap`,
`newgidmap`, `docker`, `runuser` and `loginctl` (Docker Engine with
`docker-ce-rootless-extras`, and the `uidmap` package). On Ubuntu 24.04,
`rootlesskit` may need an AppArmor profile; if the setup tool fails, the
installer rolls back and reports it.

### Enroll and start the service

Enrollment must run as the same user as the service so its identity remains
readable by the daemon and inaccessible to other users:

```sh
sudo install -o meltora-runner -g meltora-runner -m 0600 /path/to/code \
  /var/lib/meltora-runner/state/enrollment-code
sudo runuser -u meltora-runner -- /usr/bin/meltora-runner enroll \
  --state-dir /var/lib/meltora-runner/state \
  --code-file /var/lib/meltora-runner/state/enrollment-code \
  --url https://control-plane.example.com
sudo rm /var/lib/meltora-runner/state/enrollment-code

runner_uid=$(id -u meltora-runner)
sudo runuser -u meltora-runner -- env XDG_RUNTIME_DIR=/run/user/$runner_uid \
  DOCKER_HOST=unix:///run/user/$runner_uid/docker.sock \
  /usr/bin/meltora-runner doctor --config /etc/meltora-runner/config.yaml
sudo systemctl start meltora-runner
sudo systemctl status meltora-runner
```

`runuser` and `sudo -u` do not set the runner user's runtime directory, so
without these two variables `doctor` reaches the system Docker socket and
reports `docker-mode` as rootful or unavailable. The service sets the same
`DOCKER_HOST` in its `docker-host.conf` drop-in. For a manually configured
rootless daemon, confirm the drop-in's `DOCKER_HOST` matches the socket created
for the `meltora-runner` UID.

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
`docker-ce-rootless-extras`, `uidmap`), checks the
installer SHA-256, installs the pinned version with rootless Docker setup,
checks that the installed binary is that release build, enrolls with the
one-time code, and runs `doctor` with the runner user's rootless socket
(`--state-dir /var/lib/meltora-runner/state` by default, or `--config FILE`). It passes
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
not cross this rename: a 0.4.x host needs one reinstall with the current
bootstrap script before it can update itself. Upgrade an existing runner by
draining it in the dashboard, stopping it, and running the new installer.
The upgrade replaces the old default `updater.yaml` with the shipped one, so
automatic updates are on afterwards unless you pass `--no-auto-update` or set
`MELTORA_RUNNER_AUTO_UPDATE=off`.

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
new units. When the old `state_dir` was the default `/var/lib/our-runner`, the
runner state moves into `/var/lib/meltora-runner/state`, and
`/var/lib/meltora-runner` stays the home of the `meltora-runner` account with
its rootless Docker data and dot directories unchanged. A 0.4.4 packaged
install could not start because its `state_dir` was the runner user's home;
this layout fixes that. `our-runner.service` stays an alias of
`meltora-runner.service` until the next minor release. Each step is recorded first in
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

## Hosted preview stop and start

From 0.5.6 a runner with preview hosting on advertises `stop` and `start` in
`preview_hosting.actions` next to `deploy`, `extend`, `destroy` and `observe`
(the work was prepared as 0.5.5, which was never released).
The app shows the two actions only for runners that advertise them. There is no
new configuration key.

- **Stop** runs `docker stop` on the app container, then the service
  containers in reverse order, then the gateway. Containers, both preview
  networks, named volumes, the workspace directory and the journal row stay, so
  the database, files and address survive. The preview's route stays
  registered, but the edge answers it as unavailable (the app shows 503) and
  open streams are closed. Stopping a stopped preview succeeds and touches
  nothing. A paused runner still accepts a stop, because it only reduces
  activity.
- **Start** runs `docker start` on the gateway, then on each service followed
  by its health command, then on the app container, and then probes every app
  health check through the gateway. Each check is reported as `passed` or
  `failed`; a check that cannot be reached within the health phase is `failed`,
  never left out. The app shows "running" only when every check passed and
  "unhealthy" otherwise. Start never pulls, installs, builds, migrates, seeds
  or creates a container, network or volume. Starting a running preview
  re-probes the checks. A paused runner refuses a start with `runner_paused`.
- **Expiry wins.** Stop and start never move the expiry. An expired preview is
  destroyed whether it is running or stopped, and a start of an expired preview
  is refused with `policy_denied`. Emergency stop, expiry and a destroy cancel a
  start that is still waiting for its checks and then remove the preview.
- **Run state.** The journal records `run_state` (`running` or `stopped`) next
  to the host state. A start marks the preview `running` before it touches any
  container, so the journal never says `stopped` while a container may be
  running.
- **Restart plan.** At deploy the runner stores a restart plan with the service
  names, their health commands and the app health checks; it holds no env value
  or secret. Previews deployed by v0.5.2 or earlier have no plan, and stop or
  start of such a preview is refused with `redeploy_required` before any
  container is touched. The app then asks for a redeploy, after which stop and
  start work.
- **Refusals.** A preview that is absent, destroyed, failed or uncertain gives
  `resource_not_found`; one that is deploying or being destroyed gives a
  retryable `transient_resource_conflict`; a mismatched binding gives
  `resource_binding_mismatch`. A container that is missing or carries another
  runner's or preview's labels is never touched; the preview is marked
  uncertain so the app's destroy or expiry cleans it up. A runner whose
  capability does not list `stop` or `start` refuses them with `policy_denied`
  before any of these checks.
- **Known limits.** A stopped preview still counts toward `max_concurrent`,
  because its volumes still use disk and a start must never fail for lack of
  capacity. The app container's `/tmp` is a tmpfs and is empty after a start;
  persistent data belongs in a service volume. A preview whose containers were
  removed outside the runner (for example by `docker container prune`) is left
  unchanged by the run state check below; the next stop or start marks it
  uncertain, and the runner then removes what is left without telling the app.

### After a reboot or a Docker restart

Preview containers have no Docker restart policy. A host reboot, or a Docker
daemon restart without `live-restore`, therefore leaves every preview container
stopped, while containers, networks, volumes and the workspace stay. From 0.5.6
the runner notices this on its own:

- **What it checks.** At start, after its other preview recovery steps, and
  then every 5 minutes, the runner inspects the containers of each deployed,
  unexpired hosted preview that has a restart plan: the gateway, the services
  and the app. It only reads their state. It addresses them by the names it
  derives from the runner ID, the preview ID and the restart plan, and checks
  the runner's and the preview's labels. The interval is fixed; there is no
  configuration key.
- **What it records.** When every container exists, carries this preview's
  labels and is stopped, the runner records the preview as `stopped`. When at
  least one of its containers is running (for example after someone ran
  `docker start` by hand), it records `running`. A missing container, a
  container with another runner's or preview's labels, or an inspect error
  changes nothing. The check never marks a preview uncertain, never destroys
  it and never moves its expiry.
- **Nothing starts or stops on its own.** The check never runs `docker start`,
  `docker stop` or any other changing Docker command. A preview stays stopped
  after a reboot until someone starts it, and a container someone started by
  hand keeps running until the app stops the preview.
- **What the app sees.** For each preview the runner records as `stopped`, it
  sends one `preview_hosted_run_state` event to the app. The app then shows
  the preview as stopped with a notice, and the person, or an assistant
  through a preview lease, starts it again with one Start. The event is stored
  in the journal together with the run state and sent again until the app
  acknowledges it, also after a runner restart. A move back to `running` is
  recorded locally only; the edge keeps answering a preview the app holds as
  stopped as unavailable.
- **A runner restart alone changes nothing.** When only the runner restarts,
  the containers keep running and every preview stays `running`.
- **Docker not ready yet.** When the runner starts before Docker answers (for
  example a rootless Docker after a reboot), the first check writes nothing
  and the next check after Docker answers corrects the record.
- **Safety.** The check runs on its own loop and never holds up an emergency
  stop, an expiry or a person's stop, start, extend or destroy. An emergency
  stop cancels a check in progress, and a check never overwrites what such an
  action wrote meanwhile. A paused runner still checks and still tells the
  app; it keeps refusing a start.
- **Logs.** `hosted preview run state reconciled` (info) names the preview id
  and the old and new run state. `hosted preview run state unobservable`
  (warn, once per check) gives how many previews could not be inspected.
  `hosted preview containers missing or foreign` (warn, once per preview until
  its containers are complete again) names the preview id and the roles
  (`gateway`, `service`, `app`). `hosted preview run state report
  acknowledged` (info) and `hosted preview run state report rejected` (warn)
  carry only the event id and, for a rejection, the answer code. A rejected
  report stays in the journal, is sent again at the next check and on every
  reconnect, and counts under rejected events in `meltora-runner status` (see
  [Status and rejected events](#status-and-rejected-events)).

## Assistant browser

The assistant browser is off by default and runs on Linux only. To offer it to
the app:

1. Install Chromium or Google Chrome from a system package so that only root
   can change the binary and the directories that hold it. The runner refuses
   a binary that the runner user owns or can write, or that sits in (or is
   reached through a symbolic link in) a directory the runner user owns or can
   write. The assistant browser (prepared as the never released 0.5.4, first
   shipped in 0.5.6) was tested with Google Chrome 153.0.8010.36 from Google's apt repository (`/usr/bin/google-chrome`). A
   Debian `chromium` package (`/usr/bin/chromium`) is expected to work. A snap
   wrapper, such as Ubuntu's `chromium-browser`, was not tested.
2. Chromium's sandbox must be able to start on the host. If it cannot (for
   example because the host restricts unprivileged user namespaces and the
   package brings no profile that allows them), the probe fails at `launch`
   or `version`. Fix the host; the runner never turns the sandbox off. The
   packaged `meltora-runner.service` allows only the `user`, `pid` and `net`
   namespaces that the sandbox needs (`RestrictNamespaces=user pid net`) and
   keeps `MemoryDenyWriteExecute=true`; the browser runs with
   `--js-flags=--jitless`, so pages run JavaScript without a JIT and without
   WebAssembly. A unit installed before this change blocks every namespace:
   doctor then fails the `assistant-browser` row and names the service.
   Reinstall the runner to update the unit.
3. Add the block to `<state-dir>/runner.local.yaml` (see
   [configuration.md](configuration.md#assistant-browser)):

   ```yaml
   assistant_browser:
     enabled: true
     chromium_path: /usr/bin/google-chrome
     max_sessions: 1
   ```

4. Run `meltora-runner doctor --state-dir <state-dir>`. The `assistant-browser`
   row is OK with
   `Chromium <version> launched with the sandbox on; at most 1 sessions at once; offered to the app`,
   Skip when the block is off, and Fail with
   `probe failed at step <step>; the browser is not offered to the app`.
   The steps are `chromium_path` (missing, relative, not executable, owned
   or writable by the runner user, or in a directory, or behind a symbolic
   link in a directory, that the runner user owns or can write), `profile` (the profile directory under the
   state directory cannot be created), `proxy`, `launch`, `version` (Chromium
   started but did not answer) and `close` (it had to be killed). No path is
   printed. Doctor runs the probe as root outside the service sandbox, so it
   also reads the service's `RestrictNamespaces` with `systemctl show` and
   fails when the `user`, `pid` or `net` namespace is blocked.
5. Restart the service: `sudo systemctl restart meltora-runner`.

At start and after each configuration reload the daemon runs the same probe
and logs `assistant browser probe succeeded; the browser is offered to the app`
or `assistant browser probe failed; the browser is not offered to the app` with
the step. The browser reaches only public addresses, so a preview edge that
resolves to a loopback or private address cannot be opened. Each session's
profile lives under `<state-dir>/assistant-browser/` and is removed when the
session ends; leftovers are removed at the next start.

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
meltora-runner auto-update status|on|off           # on and off need sudo; Linux system service only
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

Check or change the setting on a host:

```sh
meltora-runner auto-update status
sudo meltora-runner auto-update on
sudo meltora-runner auto-update off
```

`status` does not need root, but it must be able to read `updater.yaml`, so
run it with `sudo` or as the `meltora-runner` user. It prints whether updates are on, the channel and manifest origin, the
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

```sh
sudo meltora-runner auto-update off
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_VERSION=<older tag> sh
```

The host stays on that release while updates are off. Turning them on again
moves it forward to the current release of its channel.

Going back from `v0.5.6` to `v0.5.2`, by hand or through the updater's
automatic rollback, drops the job leases the runner saved: `v0.5.6` moves them
to a new journal table that `v0.5.2` does not read. The platform then waits for
those leases to expire, and startup removes the runner's containers, so no job
runs twice. Before upgrading from `v0.5.2` to `v0.5.6`, and before going back
by hand, drain the recovered leases: let the platform reconcile every lease the
runner recovered after a restart, so none is left for `v0.5.2` to drop.

`v0.5.2` also refuses a `runner.local.yaml` or an
`/etc/meltora-runner/config.yaml` that holds a key it does not know, and does
not start. Before going back by hand, make both files hold none of the keys
added after `v0.5.2`:

- `supervisor` in `runner.local.yaml`, which `configure --supervisor` or the
  herdr offer saves: run `sudo meltora-runner configure --supervisor auto`,
  which saves it empty, or remove the key (`v0.5.2` already knows
  `supervisor` in `/etc/meltora-runner/config.yaml`);
- the job admission keys `max_jobs`, `job_memory_reservation_mb`,
  `job_cpu_reservation` and `host_memory_reserve_mb`: remove them from
  whichever file holds them;
- the `preview_blueprint_draft` and `assistant_browser` blocks: remove them
  from whichever file holds them.

The updater's automatic rollback right after an update comes before any
configure or edit on the new release, so it does not meet these keys.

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
rollback. The updater receives the systemd listener on file descriptor 3,
checks the signed release policy, stages both executables in a new immutable
version slot, preflights them, drains active work and atomically moves
`current`. The new runner must become healthy within the configured deadline.
Only after that does the updater promote `updater-current` to the same slot.
Until then, recovery keeps running the previously proven updater binary, so a
broken candidate cannot replace the code responsible for rolling it back. On
failure the updater restores the previous runner slot, records the failed
release and suppresses its artifact digest under any later sequence.
Interrupted transactions are recovered from root-only state in
`/var/lib/meltora-runner-updater`.

`/etc/meltora-runner/updater.yaml` and `/etc/meltora-runner/update-trust.json`
are owned by `root:meltora-runner` with mode `0640`. The updater refuses a
configuration whose channel or origin does not match the build. Threshold
signatures, key validity and revocation, manifest lifetime (at most 48 hours)
and sequence, target OS and architecture, size limits, content digests and
downgrade protection against the root-owned active runner slot are checked
before activation. This remains correct when `current` and the older
recovery-safe `updater-current` intentionally differ. Each refusal is reported
to the platform with a specific error code. Several slots are retained, so a
rollback does not depend on downloading an older release.

The updater service is enabled at installation for boot-time transaction
recovery. With `enabled: false` it exits without changing the installed
release. To check it:

```sh
sudo systemctl status meltora-runner-updater.service meltora-runner-updater.socket
```

Protocol upgrades that introduce new immutable lease or manifest fields require
the fleet to be drained before upgrading runners. Upgrade runners first, then
enable the matching control-plane dispatch contract. A pre-upgrade active lease
cannot be assigned trustworthy manifest authority after the fact, so the runner
migrates the local schema but fails closed with an operator-facing drain error
instead of recovering that lease under a guessed identity.

The updater service has only `CAP_SETUID`, `CAP_SETGID` and `CAP_KILL` in its
capability bounding set. The first two run candidate preflight checks as the
unprivileged runner account; `CAP_KILL` is used only to stop that different-UID
preflight process group if its timeout expires. It has no `CAP_SYS_PTRACE` or
ambient capabilities.
