# meltora-runner rename (runner side, Task A)

Status: `review_ready`

The contract is the app record `docs/development/meltora-runner-rename.md` in the app repository (branch `feat/release-proof`). This file holds the runner-side evidence, decisions and the facts the README rewrite needs. It does not restate the requirements.

Coordinator decisions applied: the app wizard shows the one-liner (Q1 b, app side); old names stay for one release and go in 0.6.0 (Q2 a); Cloudflare is named in the `curl | sh` trust path (Q3 a, docs); release `v0.5.0`, signing identity `meltora/runner`. README.md is not edited in this task (coordinator, 1 December 2026); the README worker uses the facts below.

## Commits

| Commit    | Scope                                                                                         |
| --------- | --------------------------------------------------------------------------------------------- |
| `251fcc8` | Stale trust-store assertion in `install_test.sh` (pre-existing failure, fixed first)          |
| `09c3921` | A1: `internal/legacyenv` resolver, `MELTORA_RUNNER_` settings with `OUR_RUNNER_` fallback      |
| `16b2e67` | A3: legacy user state directory fallback and warning; REQ-15 Go test                           |
| `1034914` | A2: `cmd/meltora-runner`, `cmd/meltora-runner-updater`, strings, legacy invocation warning     |
| `33b970e` | A5: `bootstrap.sh` names, tag stamping and pinning, pre-0.5.0 refusal; `prepare-release.sh`; `release.yml` |
| `07c044e` | A4: renamed units, tmpfiles, launchd; `install.sh` fresh layout and legacy adoption           |
| `0d6c7e9` | A4: `.goreleaser.yml` and the release artifact tests                                          |
| `ea92a53` | A7: fresh-host doctor, pre/postinstall, job image and check image builds                      |
| `4c6f616` | A7: `config.example.yaml`, `docs/TESTING.md`, `packaging/release-version` 0.5.0                |
| `67ba5e1` | A6: `scripts/check-legacy-names.sh`, its test, `check.sh names`, workflow wiring               |
| `315f55c` | A6: `published_tag_test.sh` expects the names gate                                            |
| `b62ae94` | Shellcheck findings in `prepare-release.sh` and `install_fakes.sh`                            |
| `ccc00c5` | Source `Version` 0.5.0, matching `packaging/release-version`                                  |
| `5088ea0` | R2 token wording in the update docs (bucket-scoped Object Read & Write)                        |
| `2a57835` | Defects A to E: packaged home and state split, `runner.local.yaml` rewrite, rootless setup, unit drop-in, mode restore |
| `ab8a3d7` | Fresh-host doctor and postinstall use the state directory; `machinectl` dropped                |
| `5ac2c01` | Root never follows runner-owned paths: work under the home runs as the runner, verified by `stat` |
| `df9c073` | This record, `docs/TESTING.md` state paths                                                    |
| `c1185cb` | Planner takeover: fresh-host doctor writes and removes the enrollment code as the runner, no root fallback |
| `e3770f9` | Planner takeover: `install.sh` attribute restore, subids by UID, runner sync, old-journal refusal, socket wait, doctor next step, link message |
| `13c0587` | Planner takeover: `postinstall.sh` state as the runner, drop-in, no recursive chown                |
| `8de7746` | Task R follow-up: expired pending update without `target_version` is discarded at start            |
| `f64058c` | `browser_starter_test.go` expects `/var/lib/meltora-runner/state`                                  |
| `ef57b12` | Task R review verdict and follow-ups; `docs/TESTING.md` lists the new tests                        |
| `9b1459a` | Doctor fails a placeholder `job_image` with the fix command                                         |
| `c8f71a3` | Option A: release stamps `packaging/job-image.txt`, `install.sh` writes it over a placeholder only, `--job-image` |
| `8372549` | `docs/configuration.md`, `docs/TESTING.md`, this record: the job_image decision and README block      |
| `c67bf41` | Adoption journal written with `version=2` in one atomic step; an empty journal is removed             |
| `fb2b078` | Fresh-host doctor creates the enrollment code exclusively; a planted link is never followed           |
| `0e7914a` | A pending update without `target_version` is bounded by the maximum drain window                     |
| `058eaa3` | This record: the job_image and low-finding commits and their tests                                   |
| `2495a2e` | Directed repair F1, F3, INFO: tag-only job image refused by `install.sh` and `bootstrap.sh`; uppercase registry host; `cmp` checks |
| `b16043e` | Directed repair F2: doctor `job-image` row only under Docker isolation                                |
| `afebbe9` | VM defect 1: drop-in waits for a Docker API answer; daemon start retries the Docker probe for 60 s    |
| `3d22fe2` | VM defect 2: explicit bounded job image pull in daemon start and doctor; `--pull=never` on every probe |
| `532fa29` | VM defect 3: adoption starts the updater socket it enables; rollback stops it                        |
| `78e5ba3` | VM defect 4: doctor skips the host `runtime-<provider>` lookup under docker isolation                |
| `4b4c115` | VM defect 5: the installer names the `job_image` it kept                                              |
| `5f3325a` | This record: the VM startup defects                                                                    |
| repair    | Directed repair: SIGTERM during the Docker wait or the first pull cancels the start (commit after `5f3325a`) |

The bug fixes `ae69e93`, `ec66500` and `5951b3c` are below these commits and unchanged.

## Requirement evidence

| REQ    | State                    | Evidence                                                                                                                                                                                                                                                                                                                         |
| ------ | ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| REQ-01 | met, README pending      | `git mv` of both commands; usage, version and hint tests in `cmd/meltora-runner`. `scripts/check-legacy-names.sh` passes for every in-scope path except `README.md` (73 lines, owned by the README worker).                                                                                                                       |
| REQ-02 | met                      | `internal/legacyenv/lookup_test.go` (new only, legacy only with one warning, equal, differing refusal). `bootstrap.sh` `renamed_setting` has the same four cases in `bootstrap_test.sh`.                                                                                                                                          |
| REQ-03 | met                      | `prepare-release.sh`, `.goreleaser.yml` ldflags and `release.yml` read `MELTORA_RUNNER_*`; `release.yml` falls back to `vars.OUR_RUNNER_CONTROL_PLANE_URL_<CHANNEL>`. `prepare_release_test.sh`, `release_artifacts_fixture_test.sh`.                                                                                             |
| REQ-04 | met                      | `install_test.sh`: exact layout, modes, owner names, units enabled, alias link, user created by `useradd`, nothing named `our-runner` except the alias link, no usermod/loginctl/subuid/journal, output names only `meltora-runner`; idempotent rerun gives an identical tree snapshot; failure cases restore the snapshot.        |
| REQ-05 | met                      | `systemd_test.sh` asserts `Alias=our-runner.service` under `[Install]`; the fake `systemctl enable` creates the alias link and `install_test.sh` checks it. Updater trust-file and user validation and the archive-name check are Go tests from `1034914`.                                                                         |
| REQ-06 | met                      | `internal/config/legacy_state_dir_test.go`, `cmd/meltora-runner/state_dir_legacy_test.go`, `internal/doctor/state_dir_check_test.go`.                                                                                                                                                                                             |
| REQ-07 | met                      | String tests from `1034914`; the guard finds no operator-visible `our-runner` in `cmd/` or `internal/`.                                                                                                                                                                                                                          |
| REQ-08 | met                      | `scripts/check-legacy-names.sh` (75 exact `path:pattern` entries, plus the README worker's 5 `compat-docs` README entries on rebase; `--help` prints each with its reason) and `scripts/check-legacy-names_test.sh` (new line fails, a second occurrence on an allowlisted line fails, an allowlisted pattern in another file fails, README and workflows are in scope, untracked files ignored). |
| REQ-09 | met, `goreleaser check` not run | `.goreleaser.yml` names; the fixture test now also checks the config (project name, mains exist, env names, every packaged file exists, plist shipped, no legacy name) and the job image build (`bin/meltora-runner-linux` from `./cmd/meltora-runner`, in-image path unchanged). `goreleaser` and its image are not on this host. |
| REQ-10 | met, README pending      | `docs/TESTING.md`, `config.example.yaml`, the plist (`xmllint --noout` and `python3 -I` minidom: well formed; `plutil` absent), `postinstall.sh`, `preinstall.sh`, `fresh-host-doctor.sh` (`fresh_host_doctor_test.sh`), `packaging/release-version` `0.5.0`. README is the README worker's.                                         |
| REQ-11 | met                      | `prepare_release_test.sh` (stamped tokens, the `env -i` run of the produced installer reaching the stamped download URL) and `bootstrap_test.sh` (unstamped template fails on both guards). The guards keep the split-literal spelling.                                                                                         |
| REQ-12 | met                      | `bootstrap_test.sh`: Linux path and output, macOS link and `.pre-meltora` backup, launchd hint, pre-0.5.0 refusal.                                                                                                                                                                                                                 |
| REQ-13 | met                      | `bootstrap_test.sh` asserts the `meltora/runner`-shaped identity; `prepare_release_test.sh` asserts the stamped identity.                                                                                                                                                                                                          |
| REQ-14 | met                      | `legacy_adoption_test.sh`: refusals with no change and no journal (active unit, both state dirs, existing meltora user, symlinked legacy dir, other filesystem, custom `trust_file`, missing legacy user); full adoption on an A/B host and a regular-binary host; custom `state_dir` kept and reported.                          |
| REQ-15 | met                      | `assert_adopted` compares every moved file byte for byte, checks UID/GID, home, subuid/subgid, linger and config rewrites; `internal/daemon/state_dir_rename_integration_test.go` keeps the runner ID across the rename.                                                                                                           |
| REQ-16 | met                      | Failure matrix: steps 1–7 × `recorded`/`done` plus `step-4-partial`, each restoring the exact legacy snapshot with no meltora path. Kill matrix `1-recorded 1-done 2-done 3-done 4-partial 4-done 5-done 6-done 7-recorded 7-done`: kill, rerun with an active unit (rolls back, then refuses with the exact legacy snapshot), kill again, clean rerun adopts. Unexplained state refused with "manual recovery". |
| REQ-17 | met                      | Rerun after adoption prints the same output as a plain upgrade on a fresh host and leaves an identical snapshot; committed journal plus a recreated `/etc/our-runner` is refused; a fresh host never touches subuid, linger or any `our-runner` path (`install_test.sh`).                                                       |
| REQ-18 | met                      | `cmd/meltora-runner/legacy_command_name_test.go`, `cmd/meltora-runner-updater/main_test.go`.                                                                                                                                                                                                                                      |
| REQ-19 | runner part met          | Updater disabled as before; the new updater rejects old archive names (Go test). README and DEPLOYMENT.md wording belongs to the README worker and the app task.                                                                                                                                                                  |

## Verification (1 December 2026)

| Command                                                         | Result                                                                                                  |
| --------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `gofmt -l .`                                                    | empty                                                                                                   |
| `go vet ./...` and `GOOS=darwin GOARCH=arm64 go vet ./...`      | pass                                                                                                    |
| `GOPROXY=off go test -count=1 ./...`                            | before `ccc00c5` only `TestSourceVersionIsTheDeclaredReleaseVersion` failed (source 0.4.4, declared 0.5.0); after it the test passes and the whole suite passes under `-race` in `check.sh test` below |
| `RUNNER_REQUIRE_NPM_TESTS=1 go test -race -count=1 -v ./internal/daemon/` | pass, 449 s package time (457 s wall) on a 16-core host at load 5 to 7; 2216 tests, slowest 15.4 s, `TestBuildJobEndToEnd` 1.37 s |
| every `packaging/tests/*_test.sh`                               | pass, except `release_artifacts_test.sh`: it inspects `dist/` from a goreleaser build, which needs goreleaser (not on this host); its fixture test passes |
| `sh scripts/check-legacy-names_test.sh`                         | pass                                                                                                    |
| `sh scripts/check-legacy-names.sh`                              | fails only on 73 `README.md` lines (README worker)                                                      |
| `sh scripts/check.sh format vet names test`                     | `format vet test` pass (440 s; `internal/daemon` 431 s under `-race`); `names` fails only on `README.md` lines until the README worker's commits land |
| `shellcheck` on the new and changed scripts                     | clean except the pre-existing `CDPATH= cd` style (SC1007)                                               |
| `goreleaser check`                                              | not run: no goreleaser binary or image; pulling one needs the network                                   |

## Decisions

- Adoption precondition (a) also checks `our-runner-updater.socket`, since an active socket would restart the updater mid-move.
- Adoption requires the legacy user and group to exist. A host with legacy paths and no user is refused, not half-adopted.
- Extra preconditions, all checked before any change: no `/opt/meltora-runner`, `/usr/bin/meltora-runner`, meltora units, meltora tmpfiles entry or meltora subuid/subgid entry, and no leftover `.pre-meltora` config backups.
- Adoption enables the new units without `--now`, mirroring the legacy enabled state. The operator starts the runner after `doctor`, as the output says.
- `/usr/bin/our-runner` exists only on adopted hosts that had one (now a link to `/opt/meltora-runner/current/meltora-runner`). A fresh install never creates it.
- `usermod -l` renames the subuid/subgid entries on some shadow-utils versions and not on others. The installer checks after `usermod` and renames them itself only if they still carry the old name. Both variants are tested (`FAKE_USERMOD_RENAMES_SUBIDS`).
- The cross-filesystem precondition uses `stat -c %d`; the harness stubs `stat` for one path.
- `INSTALL_TEST_HOOK=<point>:fail|kill` is honoured only when `DESTDIR` is set, so it cannot act on a real host.
- `/opt/our-runner` is kept after adoption (old slots, for a manual rollback) and is not treated as a recreated legacy path. The output says it can be removed.
- The test fakes live in a new sourced helper `packaging/tests/install_fakes.sh`, shared by `install_test.sh` and `legacy_adoption_test.sh` (not in the contract file list).
- The Darwin archive now ships `packaging/launchd/dev.meltora.runner.plist`, because `bootstrap.sh` tells macOS users to load it from the archive.
- The job image keeps `/usr/local/bin/our-runner` inside the image (REQ-08); only the build artefact is `bin/meltora-runner-linux`. Before this change `packaging/job-image/build.sh` still built the removed `./cmd/our-runner`; the fixture test now guards it.
- The names guard runs in `check.sh names`, the checks workflow and the tagged-release gate. The tagged-release packaging step now also runs `install_test.sh` and `legacy_adoption_test.sh` (about 22 seconds together).
- The guard searches `our-runner` only, as the contract says. `OUR_RUNNER_` fallbacks are covered by the resolver tests, not by the guard.

## Facts for the README rewrite

Commands and paths

- Binaries: `meltora-runner`, `meltora-runner-updater`. Subcommands are unchanged (`enroll`, `doctor`, `start`, `status`, `configure`, `support-bundle`, `scan-agent-config`, `version`, …).
- Linux layout: `/opt/meltora-runner/versions/<v>/{meltora-runner,meltora-runner-updater}`, `/opt/meltora-runner/current`, `/opt/meltora-runner/updater-current`, `/usr/bin/meltora-runner`, config `/etc/meltora-runner/config.yaml`, `/etc/meltora-runner/updater.yaml`, `/etc/meltora-runner/update-trust.json`, runner user home `/var/lib/meltora-runner` (rootless Docker data under `~/.local/share/docker`, user units under `~/.config/systemd/user`), state `/var/lib/meltora-runner/state` (`state_dir` in `config.yaml` and `runner.local.yaml`), unit drop-in `/etc/systemd/system/meltora-runner.service.d/docker-host.conf` (the runner UID's `XDG_RUNTIME_DIR` and `DOCKER_HOST`), updater state `/var/lib/meltora-runner-updater`, logs `/var/log/meltora-runner`, user and group `meltora-runner`.
- Units: `meltora-runner.service` (with `Alias=our-runner.service`), `meltora-runner-updater.service`, `meltora-runner-updater.socket`; tmpfiles `meltora-runner-updater.conf` (`/run/meltora-runner-updater`).
- Logs: `journalctl -u meltora-runner`, `journalctl -u meltora-runner-updater`.
- macOS (development only): `/usr/local/bin/meltora-runner`; sample launchd job `packaging/launchd/dev.meltora.runner.plist` (Label `dev.meltora.runner`, `meltora-runner start --config /etc/meltora-runner/config.yaml`, working directory `/var/lib/meltora-runner`, logs `/var/log/meltora-runner/{stdout,stderr}.log`). Production runners require Linux.
- Release archives: `meltora-runner_<v>_<os>_<arch>.tar.gz`, update archives `meltora-runner-update_<v>_linux_<arch>.tar.gz`, `agentpack_<v>_<os>_<arch>.tar.gz`, `checksums.txt` plus `checksums.txt.sigstore.json`, `install.sh`, `job-image.txt`. Job image `ghcr.io/meltora/runner-job`.
- Reference check image tag example: `meltora-runner-check-go:v1`.

Install

- One-liner: `curl -fsSL https://meltora.dev/install.sh | sh`. Trust rests on TLS to meltora.dev (terminated at Cloudflare's edge when the zone is proxied, so Cloudflare is in the trust path), the app's SHA-256 check of the served script, and the script's cosign verification of everything it downloads.
- Verified form: download `install.sh`, compare its SHA-256 with the value in the dashboard (or the signed `checksums.txt`), then `sh install.sh`.
- The release's `install.sh` installs its own tag by default. `MELTORA_RUNNER_VERSION=vX.Y.Z` picks another release; `latest` resolves the latest release. Tags before `v0.5.0` are refused with a link to that release's own installer.
- Installer settings: `MELTORA_RUNNER_VERSION`, `MELTORA_RUNNER_RELEASE_REPOSITORY`, `MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=1`.
- Cosign identity: `https://github.com/meltora/runner/.github/workflows/release.yml@refs/tags/<tag>`, issuer `https://token.actions.githubusercontent.com`.
- After a Linux install: enroll as the runner user, run `doctor`, then `sudo systemctl start meltora-runner`.

Environment names

- Runtime: `MELTORA_RUNNER_DEVELOPMENT_TRUST_ROOTS_FILE`.
- Build and release: `MELTORA_RUNNER_CHANNEL`, `MELTORA_RUNNER_CONTROL_PLANE_URL`, `MELTORA_RUNNER_RELEASE_REPOSITORY`; repository variables `MELTORA_RUNNER_CONTROL_PLANE_URL_{DEVELOP,STAGING,PRODUCTION}` (the `OUR_RUNNER_` variables are read as a fallback).

Legacy names until 0.6.0

- Every `OUR_RUNNER_X` setting still works and prints `OUR_RUNNER_X is deprecated; use MELTORA_RUNNER_X` once. If both are set and differ, the command stops with `set only MELTORA_RUNNER_X; OUR_RUNNER_X is deprecated and differs`.
- Running the binary as `our-runner` (the adopted `/usr/bin/our-runner` link, the macOS link or a copy) works and prints `our-runner is now meltora-runner; the our-runner name will be removed in the next minor release`. Same for `our-runner-updater`.
- `systemctl status|restart our-runner` works through the unit alias.
- Without `--state-dir` or `state_dir`, a user-level run falls back to `<UserConfigDir>/our-runner` when `<UserConfigDir>/meltora-runner` does not exist and prints `using legacy state directory <path>; stop the runner and rename it to <new path>`.
- Not renamed (protocol or in-image contracts, REQ-08): `com.ourplatform.*` Docker labels, `our-runner-` container names, `/run/our-runner-egress/policy.sock`, update manifest and digest domains, `our-runner.check-install.v2`, and the in-image paths `/usr/local/bin/our-runner`, `/opt/our-runner-helper/our-runner`, `/usr/local/lib/our-runner/unprivileged-bwrap`.

Upgrade path (0.4.x to 0.5.0)

- Signed auto-update does not cross this rename. Upgrade by draining the runner in the dashboard, stopping it (`sudo systemctl stop our-runner our-runner-updater our-runner-updater.socket`), and running the 0.5.0 installer.
- Linux: the installer adopts the host. It keeps the UID and GID and renames the user and group to `meltora-runner`, including the subuid/subgid entries and linger. It moves `/etc/our-runner`, `/var/lib/our-runner`, `/var/lib/our-runner-updater` and `/var/log/our-runner` to the `meltora-runner` paths, and rewrites the path prefixes in `config.yaml` and `updater.yaml`, keeping `.pre-meltora` backups. When the 0.4.4 `state_dir` was the default `/var/lib/our-runner` (the runner user's home), it moves the runner files into `/var/lib/meltora-runner/state`, leaves the dot directories (`.local`, `.config`, `.claude`, …) in the home, and rewrites `state_dir` to `/var/lib/meltora-runner/state` in `config.yaml` and in the state directory's `runner.local.yaml` (backup `runner.local.yaml.pre-meltora`), all in the same journaled run. It also replaces the units, keeping their enabled state. The enrollment, runner ID and rootless Docker data move unchanged. `/opt/our-runner` stays for a manual rollback. A custom `state_dir` outside `/var/lib/our-runner` is kept and reported. A failure or interruption rolls the host back to its exact legacy state, and the next run rolls back an interrupted adoption first. The installer refuses, with no change, when a legacy unit is active or the host is in a state it cannot explain.
- Then run `sudo runuser -u meltora-runner -- env XDG_RUNTIME_DIR=/run/user/<uid> DOCKER_HOST=unix:///run/user/<uid>/docker.sock meltora-runner doctor --config /etc/meltora-runner/config.yaml` and `sudo systemctl start meltora-runner`. The installer prints this command with the real UID after both a fresh install and an adoption.
- Do not run a 0.4.x installer after adoption: the 0.5.0 installer refuses a host where it finds recreated legacy paths next to a committed adoption.
- macOS and user-level runs: the installer replaces the binary, moves an old regular `/usr/local/bin/our-runner` to `our-runner.pre-meltora` and links `our-runner` to `meltora-runner`. It also points to an old `com.ourplatform.our-runner.plist` launchd job to unload. The state directory fallback keeps the enrollment.

## Packaged systemd layout fix (defects A to E)

No packaged systemd install of 0.4.4 could start: the system user's home and `state_dir` were both `/var/lib/our-runner`, and `internal/config` (`config.go`) and `internal/identity` (`identity.go`) refuse a state directory equal to the home. Those checks are unchanged.

Layout decision: the home stays `/var/lib/meltora-runner` and the state moves to `/var/lib/meltora-runner/state`.

- On an adopted host the home path does not change, so rootless Docker data (which stores absolute paths), `~/.config/systemd/user` and provider login state stay valid.
- The state stays inside the unit's `ReadWritePaths=/var/lib/meltora-runner`. A home under `/home` would be hidden by `ProtectHome`.
- The Go checks need no change: the state directory differs from the home, and the runner creates nothing above it.
- Rejected: a home under `/home/meltora-runner` (`ProtectHome` and a second move of the rootless Docker data) and a new state root such as `/var/lib/meltora-runner-state` (a second `StateDirectory=` and `ReadWritePaths` entry, and the home would still be the old state root).

| Defect | Change | Evidence |
| ------ | ------ | -------- |
| B, home equals state | Fresh install: `useradd --home-dir /var/lib/meltora-runner`, both directories 0700 `meltora-runner`, `config.example.yaml` `state_dir: /var/lib/meltora-runner/state`. Adoption step 5 moves the non-dot entries of the legacy home into `state/` when the legacy `state_dir` was the default; undo moves them back. Refused with no change when `/var/lib/our-runner/state` already exists. | `internal/config/packaged_layout_test.go` (the shipped example loads for a runner whose home is `/var/lib/meltora-runner`; a state dir equal to the home is still refused). `install_test.sh` asserts home and state modes and owners and the shipped `state_dir`. `legacy_adoption_test.sh` `assert_adopted` compares every runner file byte for byte under `state/` and every dot-directory file in the home. |
| A, `runner.local.yaml` | Adoption step 6 rewrites `config.yaml`, `updater.yaml` and the state directory's `runner.local.yaml` in one journaled step, each with a `.pre-meltora` backup kept 0600 and owned by the runner. Preconditions: regular file, no existing backup. | `assert_adopted` checks the exact rewritten file (`state_dir` and a `provider_binaries` path in the home), the backup content, and 0600 991:991 on both. Refusal test for an existing backup. |
| C, rootless setup | `--setup-rootless-docker` checks its tools, allocates the first free 65536-wide range at or above 100000 in both `/etc/subuid` and `/etc/subgid` when the user has none (`usermod --add-subuids S-E --add-subgids S-E`), enables linger if needed, starts `user@<uid>.service` and waits for `/run/user/<uid>`, runs `dockerd-rootless-setuptool.sh install` as the runner unless the user unit already exists, and requires `docker info` to report `name=rootless`. Any failure rolls back the ranges, linger, user manager and setup it added. `machinectl` is no longer used or required. | `install_test.sh`: allocation on empty files (100000), after busy ranges (501000), no allocation when ranges exist, no reinstall when `docker.service` exists, setup tool failure and a non-rootless daemon each roll back to the exact snapshot and log the release of the range, fail points `step-8-subids` and `step-8-docker-host`. `legacy_adoption_test.sh`: rootless adoption allocates 165536, setup tool failure and the `step-8-subids` fail point restore the legacy host, a kill at `step-8-subids` journals the range and the next run releases it. |
| D, `%U` | The unit no longer sets `DOCKER_HOST` (`%U` is 0 in a system unit) and uses `ProtectHome=tmpfs`. The installer writes `/etc/systemd/system/meltora-runner.service.d/docker-host.conf` (0644 root) with `Wants=`/`After=user@<uid>.service`, `XDG_RUNTIME_DIR=/run/user/<uid>`, `DOCKER_HOST=unix:///run/user/<uid>/docker.sock` and `BindPaths=-/run/user/<uid>`. The updater unit runs as root and uses no runner socket; it needs no change. | `systemd_test.sh` refuses `%U` in all three units and any `DOCKER_HOST`/`XDG_RUNTIME_DIR` in the runner unit. `install_test.sh` and `assert_dropin` check the exact drop-in for UID 991; failure tests leave no `meltora-runner.service.d`. |
| E, directory modes | `ensure_real_directory` records the prior mode of an existing directory before `install -d -m` changes it (journal on adoption, memory on a plain install); rollback restores them in reverse order. | `install_test.sh` first-install failure with `etc/tmpfiles.d` 0700, `usr/bin` 0750 and `etc/systemd/system` 0750 restores each mode. `legacy_adoption_test.sh` fails at `step-8-docker-host` with `etc/tmpfiles.d` and `etc/systemd/system` at 0750 and compares the full snapshot, modes included. |

Adoption is now eight journaled steps (journal `version=2`): units, linger off and user manager stopped, account rename, directory moves, state split, config rewrites, linger on, install. The failure matrix covers steps 1 to 8 × `recorded`/`done` plus `step-4-partial`, `step-5-partial` and `step-8-docker-host`. The kill matrix adds `5-recorded 5-partial 5-done 8-recorded 8-docker-host 8-done`; each kill is followed by an active-unit rerun that must roll back to the exact legacy snapshot, then a clean adoption.

The new tests fail against the previous installer (scratch copy of `HEAD` with the new tests): `install_test.sh` (no state directory), `systemd_test.sh` (`ProtectHome=true`), `legacy_adoption_test.sh` (no state directory), `fresh_host_doctor_test.sh` (requires `machinectl`), and the Go test (the example config does not load).

## Root and runner-owned paths (security review finding, HIGH)

The state directory sits inside the home, which the runner user owns. The previous installer checked `[ -L ]` and then ran `chown` and `chmod` as root on `state`. In between, the runner user (or a compromised job) could replace `state` with a symlink and have root change the owner and mode of any target.

Rule: root never follows a link under a runner-owned parent.

- Root touches only `RUNNER_HOME` and `LOG_DIR`, whose parent directories are root-owned. Every `chown`, including the rollback in `restore_attributes`, uses `chown -h`.
- Everything under the home runs as the runner user through `as_runner`: `runuser -u meltora-runner --`, or `setpriv --reuid --regid --init-groups` with a numeric UID and GID when `runuser` is missing. `su` is not used, because it passes the command through a shell string and the paths would need quoting.
- This covers the fresh-install state directory (`install -d -m 0700`), the adoption state split (step 5, `mkdir` and `mv -T`), the `runner.local.yaml` rewrite (step 6: `cp -p` to the backup and a temporary file, the rewrite through `tee`, `mv -fT` into place), their undo steps, the step 8 rollback `rmdir`, and the rootless `docker.service` check.
- After each operation `verify_runner_owned` runs `stat -c '%F %u %a'`, which does not follow links, and stops the install unless the type, owner and mode are what was asked for.
- Adoption now also refuses, before any change, a `runner.local.yaml` that is not a regular file or not owned by the legacy user.

Tests (the fakes track ownership in a `user.fake_owner` xattr; the fake `runuser` refuses a path that resolves through a link to something the runner does not own, as the kernel would; `FAKE_SWAP` replaces a path with a link once, right after a named `install`, `mkdir` or `cp` and before the next command):

- `install_test.sh`: for a root-owned `etc/victim-dir` (0755) and `etc/victim-file` (0600, known content), a reinstall with `state` planted as a link fails; a swap right after the state `install -d` fails with "refusing to continue"; a swap just before root's `chown` leaves the targets unchanged. Each case asserts owner, mode and content of both targets.
- `legacy_adoption_test.sh`: swaps of `state` after its `mkdir` (to the directory and to the file) and of `runner.local.yaml` after its backup copy each fail, roll back to the legacy snapshot and leave both targets unchanged. A planted `runner.local.yaml` link and a root-owned `runner.local.yaml` are refused with no change.
- Against the previous installer (`2a57835`, scratch copy with the new tests): `install_test.sh` fails ("a reinstall succeeded without a real meltora-runner state directory") and `legacy_adoption_test.sh` fails ("root followed a runner-owned link and changed etc/victim-dir").

## Planner takeover after the failed directed repair (1 December 2026)

The fresh review of the directed repair (`2a57835`, `ab8a3d7`, `5ac2c01`, `df9c073`) returned changes_requested. The planner made these fixes test-first. Each new test was run against the previous script in a scratch copy and failed there; each fix was also reverted alone in a scratch copy to confirm that its test catches it.

| Finding | Decision and change | Tests (failure before the fix) |
| --- | --- | --- |
| Fresh-host doctor wrote the enrollment code into `state/` as root and fell back to a root `rm -f` | Coordinator decision: root never writes there. The runner writes the code with `runuser ... tee` and `chmod 0600`; `stat -c '%F %u %a'` must read `regular file <uid> 600` before enroll; removal is `runuser ... rm -f` only, and a failed removal stops with the manual `sudo -u meltora-runner rm -f` command (`c1185cb`) | `fresh_host_doctor_test.sh`: `assert_root_kept_out`, a swap to a link, a root-owned file, a 0644 file and a directory are each refused with "refusing to enroll"; a failed runner removal prints the manual command |
| Rollback restored modes but not owners of pre-existing directories | `record_directory_attributes` keeps `MODE:UID:GID:PATH` for every pre-existing directory; rollback restores both with `chown -h` and `chmod` in reverse order | `install_test.sh` `first-install-failure-owners` ("did not restore the mode and owner of etc/meltora-runner: 755 0:991") |
| A failed upgrade restored the drop-in as 0644 root | The original mode, owner and group are recorded and restored | `failed-upgrade-restores-dropin` ("restored the drop-in as 644 0:0, not 0640 root:meltora-runner") |
| Subordinate ids matched only by name | Matched by name or UID | `rootless-existing-ids-by-uid` ("allocated ids although the runner UID already has entries") |
| Step 5 synced `state/` as root | `as_runner sync -f`, falling back to a plain `sync` | `legacy_adoption_test.sh` ("the state directory was not synced as meltora-runner") |
| An unfinished version 1 journal was rolled back with version 2 step meanings | An unfinished journal without `version=2` is refused with no change and manual-recovery text; a committed journal is unaffected | the `missing` and `1` journal loop ("an unfinished journal with version missing was accepted") |
| shellcheck findings on the changed scripts | `set --` builds the `usermod` options, `tee` replaces `sh -c`, `CDPATH=''`; no directive needed | `shellcheck` on `install.sh`, `fresh-host-doctor.sh`, `postinstall.sh`: exit 0 |
| `postinstall.sh` created `state/` as root, used `chown -R` on logs, wrote no drop-in and told root to write the code | Kept, because `README.md` and `docs/TESTING.md` run `sh -n` on it (nothing in `.goreleaser.yml` packages it). It now honours `DESTDIR` for tests, refuses links for the home, log and state paths, creates `state/` with `runuser install -d`, writes the same drop-in, uses `chown -h` only, and prints next steps in which the runner writes, protects and removes the code (`13c0587`) | new `postinstall_test.sh` (failed against the old script: it ignored `DESTDIR`) |
| `browser_starter_test.go` expected `state_dir: /var/lib/meltora-runner` | Expects `/var/lib/meltora-runner/state`, matching the app fixture changed in the app commit `05c2079d7` | skipped without the app fixture; `go vet` clean |

Defects from the preliminary VM proof of `df9c073` (Ubuntu 24.04), fixed in `e3770f9`:

- Fresh-install next steps printed `meltora-runner doctor` without the runner user and Docker socket. Both outputs now print `sudo runuser -u meltora-runner -- env XDG_RUNTIME_DIR=/run/user/<uid> DOCKER_HOST=unix:///run/user/<uid>/docker.sock meltora-runner doctor --config /etc/meltora-runner/config.yaml` with the real UID, numbered 1 to 3 (fresh) and 1 to 2 (adoption). `install_test.sh` asserts the exact fresh next steps; `legacy_adoption_test.sh` the adoption line.
- Boot race: `After=user@<uid>.service` does not wait for the user's `docker.service` (on the VM the runner started at 47.8 s and the socket appeared at 69.3 s, costing one of five restarts). The drop-in now adds `TimeoutStartSec=120` and `ExecStartPre=/usr/bin/timeout 90 /bin/sh -c 'until test -S /run/user/<uid>/docker.sock; do sleep 1; done'`. It has no `$`, so systemd does no variable expansion, and it runs as the unit user under the existing `BindPaths`. `install_test.sh`, `legacy_adoption_test.sh` and `postinstall_test.sh` assert the exact drop-in. `systemd-analyze verify` accepts the unit with this drop-in. A transient `systemd-run --user` unit with the same `ExecStartPre` form exits 0 when the socket exists and fails when it does not. It is not yet proven on a real boot.
- A state path swapped for a link was reported as "could not create". It now reads "`/var/lib/meltora-runner/state` is a symbolic link; refusing to continue", or "exists as '<type uid mode>' and meltora-runner cannot use it" (`install_test.sh` asserts the link message and the absence of "could not create").

Gates after the takeover: `gofmt -l .` empty; `go vet ./...` clean; `go test -race -count=1 -timeout 20m ./...` 7423 passed in 59 packages; every `packaging/tests/*_test.sh` passes except `release_artifacts_test.sh` (needs a GoReleaser `dist/`); `shellcheck` on `install.sh`, `fresh-host-doctor.sh` and `postinstall.sh` exit 0 with no directives; `scripts/check-legacy-names_test.sh` passes.

Documented limits (not changed):

- A `kill -9` of a plain install (not an adoption) leaves no rollback record on disk, because the plain install keeps it in memory. The next run does not roll back; it installs over the partial state. That run is expected to converge because the steps are idempotent, but a kill of a plain install is not tested.
- A rolled-back plain install restores the files and attributes it changed, but leaves the directories it created (except the drop-in directory), the `meltora-runner` user and any state that already existed.
- A host with an earlier `meltora-runner` layout (pre-release builds with `state_dir: /var/lib/meltora-runner`) keeps its `config.yaml` on reinstall, because the installer never overwrites an operator's config. The runner then refuses the state directory equal to the home until `state_dir` is changed to `/var/lib/meltora-runner/state` by hand.
- Units and the tmpfiles entry are restored at 0644 root on rollback, whatever their original mode.
- Adoption turns automatic updates on when the legacy `updater.yaml` is the shipped 0.4.4 default (by design, it replaces a legacy default file).
- The updater socket is enabled without `--now` during adoption and starts with `meltora-runner` through `Wants=`.
- `job_image` (resolved, see "Packaged job_image default"): a packaged host now gets the release's signed job image on a fresh install or over the placeholder, never over an operator value. A config with no `job_image` key, or with the placeholder on more than one line, is left as it is.

## Packaged job_image default (Option A, 1 December 2026)

Coordinator decision: Option A, the installer writes the release's job image. Conditions and how each is met:

| Condition | Change | Tests (failure before the change) |
| --- | --- | --- |
| The release stamps the digest from `job-image.txt`; a check fails on a mismatch | `.goreleaser.yml` copies `.release/job-image.txt` into the `linux` archive as `packaging/job-image.txt` (`src`/`dst`/`strip_parent`, like `updater.yaml`). `release_artifacts_test.sh` requires the entry in both Linux archives and `cmp`s it against `.release/job-image.txt`, which it already checks against the `job-image.txt` entry in `checksums.txt`; Darwin archives must not carry it | `release_artifacts_fixture_test.sh`: missing copy (amd64, arm64), a different digest, a copy with a trailing newline, a Darwin copy, the GoReleaser entry and its place in the `linux` block (17 failures against `9b1459a`) |
| `install.sh` writes `job_image` only on a fresh config or over the `registry.example.com` placeholder; never over an operator value, on reinstall or on adoption | `apply_job_image` after the config is in place: placeholder test is a case-insensitive `registry.example.com/` prefix (covers 0.4.4's `our-runner/job` and the current `meltora-runner/job` placeholder); an existing config is backed up through `back_up_update_file` (`config.yaml` joined `UPDATE_CONFIG_FILES`) and rolled back on failure | `install_job_image_test.sh`: fresh, fresh with flag, fresh without default (warning), snapshot package, placeholder replaced, quoted placeholder, reinstall keeps operator value, reinstall with flag warns; `legacy_adoption_test.sh`: `adopt-operator-job-image`, `adopt-operator-job-image-flag`, `adopt-placeholder-job-image`, `fail-placeholder-job-image` |
| `--job-image <ref>` with strict OCI validation; digest required (changed from "digest preferred, tag accepted with a warning" by the directed repair below) | Validated right after argument parsing, before any change: domain, lowercase path components, tag up to 128, `sha256:` digest of 64 lowercase hex, at most 512 bytes, no newline. `bootstrap.sh` passes `MELTORA_RUNNER_JOB_IMAGE` on as `--job-image` | `install_job_image_test.sh`: valid digest and registry-with-port references, tag-only references refused on fresh and placeholder hosts with no change, 22 invalid references including newline YAML injection, `$(id)`, backticks, quotes, spaces, uppercase path, short digest; missing flag value; a packaged file that is a link, oversized, tag-only or two lines. `bootstrap_test.sh`: "chosen job image" with and without `--no-auto-update` |
| Doctor fails a placeholder row | `9b1459a` | `internal/doctor/job_image_check_test.go`, `cmd/meltora-runner/doctor_check_images_test.go` |
| Docs | `docs/configuration.md#job_image`, `docs/TESTING.md`, the README block below | not applicable |

Why stamping through the archive: the installer runs from the archive (`packaging/install.sh`) both under the bootstrap and on a manual tarball install, so a file beside it reaches both paths; the archive checksum is in the signed `checksums.txt`, so the default is covered by the same signature as the binary; the GoReleaser `src`/`dst` pattern already ships the rendered `updater.yaml` the same way; and the value is never typed by hand, because `release.yml` writes `.release/job-image.txt` from the `pinned:` line of the signed and verified job image build. Rejected: baking the digest into `install.sh` or `config.example.yaml` at build time (needs a templating step and a second source), and resolving it at install time from the `job-image.txt` asset (a network fetch the manual install does not do).

Regression guards that cannot fail against the old installer, because the old installer never changed `job_image`: reinstall without the flag keeps the operator value, a config without a `job_image` key is untouched, adoption without the flag keeps the operator value, the two rollback cases (install and adoption with a placeholder) restore the snapshot, and the missing flag value (the old parser already refused unknown and incomplete arguments).

`postinstall.sh` does not write `config.yaml`, so the rule does not apply to it; it was not changed, and the drop-in copies stay identical.

Resolved conflict: `internal/config` refuses a non-digest `job_image` under Docker isolation (`job_image must be pinned by sha256 digest for docker isolation`), and Docker isolation is the only mode that uses `job_image`. A tag-only `--job-image` or `MELTORA_RUNNER_JOB_IMAGE` is therefore refused before any change (directed repair below).

## Low findings fixed after the job_image work (1 December 2026)

| Finding | Change | Tests (failure before the change) |
| --- | --- | --- |
| `install.sh` created the adoption journal empty and appended `version=2` afterwards; a kill in between left a journal the next run refused as "written by an older installer" | The journal is staged as `.new` with `version=2`, owner root, mode 0600, synced and moved into place. A journal with no `key=` line and no `committed` line is removed with a message, because no step had started (`c67bf41`) | `legacy_adoption_test.sh`: an empty journal ("was refused ... written by an older installer"), kills at `journal-staged` and `journal-created` ("reported success") |
| `fresh-host-doctor.sh` ran `tee` and `chmod` as the runner on an existing `enrollment-code`, following a planted link before `stat` refused it | The runner removes the path, then creates the file with `sh -c "set -C; umask 077; cat > \"\$1\""`; a failed create stops before enrollment (`fb2b078`) | `fresh_host_doctor_test.sh` now runs the runner's file commands against a real directory: a pre-planted link to an existing file and to a missing file ("the link target outside state/ was written: one-time-code", "a file was created outside state/"), and a link planted right after the removal ("enrollment ran after a link ... was planted") |
| `restorePendingUpdate` skipped `maximumUpdateDrain` for records without `target_version` | The same bound applies; the error names the file to remove (`0e7914a`) | `TestPendingUpdateWithoutTargetVersionBeyondTheMaximumDrainIsRefused` (draining and preparing) |

## Directed repair after review of 058eaa3 (1 December 2026)

| Finding | Change | Tests (failure against `058eaa3`) |
| --- | --- | --- |
| F1 MEDIUM: a tag-only `--job-image` was accepted with a warning, but the runner refuses it under Docker isolation, the only mode that uses `job_image` | `install.sh` refuses any reference without `@sha256:` before any change: "--job-image must be pinned by @sha256:<digest>". `bootstrap.sh` refuses a `MELTORA_RUNNER_JOB_IMAGE` that is not `<name>@sha256:<64 lowercase hex>` before downloading. `docs/configuration.md`, `docs/TESTING.md` and the README block no longer say a tag is usable (`2495a2e`) | `install_job_image_test.sh`: `ghcr.io/acme/runner-job:v0.5.0`, `ghcr.io/acme/runner-job` and `registry.mirror.test:5000/team/runner-job:latest`, each on a fresh and a placeholder host, must fail, print the message and leave `fake_snapshot` unchanged (18 failures). `bootstrap_test.sh`: `:v1`, no tag, and a short digest must be refused with the message and no download (12 failures) |
| F2 LOW: the doctor `job-image` row failed a placeholder under any isolation | `checkPlaceholderJobImage` returns no row unless `opts.Isolation == "docker"` (`b16043e`) | `TestPlaceholderJobImageIsReportedOnlyUnderDockerIsolation` (`direct` and empty): "isolation \"direct\" reported a job-image row" before the fix |
| F3 LOW: an uppercase registry host was refused | The domain is labels of `A-Za-z0-9` and `-` with a dot, a port, or `localhost`; the path stays lowercase (`2495a2e`) | valid `Registry.Mirror.TEST:5000/team/runner-job@sha256:...` (4 failures); refused `Acme/runner-job@sha256:...` and `ghcr.io_/runner-job@sha256:...` |
| INFO: rollback checks used `$(cat ...)`, which drops a final newline | `expect_config` compares `config.yaml` with `cmp` byte for byte; the placeholder rollback runs with and without a final newline; a reinstall over an operator config without a final newline keeps it byte for byte (`2495a2e`) | regression guards: they pass against `058eaa3`, whose rollback already restored the file byte for byte, so they cannot fail there |

The invalid-reference list now uses digest forms (`ghcr.io/Acme/...@sha256:...`, `ghcr.io//...`, `/runner-job@sha256:...`, `@sha256:...`, an oversized name with a digest), so each case still checks the part it names rather than the missing digest; those are regression guards too.

RED was run by overlaying the new tests on a `git archive` of `058eaa3`, with `fail` changed to keep going: `install_job_image` 22 failures, all in the new tag-only and uppercase-host cases. `bootstrap` had 14 failures: the 12 new tag-only cases, plus "invalid signature was accepted" and "invalid signature: release installer ran". Those two come from the keep-going harness running on after the new cases failed. The same case passes in the real suite at `058eaa3` and at `2495a2e`.

## Startup defects from the 9974e68 VM proof

The VM proof of `9974e68` (fresh Ubuntu host, packaged install, reboot) found five defects. Each is fixed test-first in its own commit. Every new or changed test was run against `9974e68` by overlaying the `HEAD` test files on a `git archive` of `9974e68`; the failures below come from that run and from the per-defect RED runs before each fix.

| Defect | Fix | Tests | Failure before the fix |
| --- | --- | --- | --- |
| 1. Boot race: the drop-in `ExecStartPre` waited only for `/run/user/<uid>/docker.sock` to exist, which happens before the daemon answers; the runner probed Docker once and refused start | `afebbe9`. The drop-in (`install.sh` and `postinstall.sh`, byte-identical) now runs `until /usr/bin/timeout 10 docker --host unix:///run/user/<uid>/docker.sock version >/dev/null 2>&1; do sleep 2; done` under the existing `timeout 90`, below `TimeoutStartSec=120`. `isolation.WaitForDocker` retries the probe with backoff 500 ms, 1 s, 2 s, 4 s, 8 s, 8 s ... for at most `DockerStartupWindow` (60 s), returns at once when Docker answers, honours the context, and the daemon logs each retry | Exact drop-in in `install_test.sh`, `postinstall_test.sh`, `legacy_adoption_test.sh`; `internal/isolation/docker_wait_test.go` (fake clock: backoff sequence, immediate return, the 60 s bound with slow probes, cancellation, `sleepContext`); `TestNewWaitsForARootlessDockerDaemonThatIsStillStarting` (first two `docker info` calls fail) | The three shell tests: "docker-host.conf does not name the runner UID or wait for a Docker API answer" and "drop-in content differs" (old `until test -S` line). `TestNewWaitsFor...`: "start refused while the Docker API was still starting: production Docker isolation requires an available rootless Docker daemon". `docker_wait_test.go`: does not build (`undefined: DockerWaiter`, `DockerStartupWindow`, `sleepContext`) |
| 2. The first start pulled the 3.15 GB job image implicitly inside the 60 s user-mapping probe and refused start | `3d22fe2`. `isolation.EnsureJobImage` runs `docker image inspect` (30 s bound) and, when the image is missing, `docker pull --quiet` under `JobImagePullTimeout` (30 min), reporting "pulling the job image <ref>; it is not on this host yet, and a first pull can take several minutes (at most 30m0s)" and "pulled the job image <ref> in <n>s". Daemon start calls it after the container cleanup and before the first probe and logs the progress; doctor runs it as the new `job-image-pull` row (between `docker-mode` and `docker-user-mapping`) and streams progress to stderr; a failed pull fails the mapping row without running a container. All probe containers run with `--pull=never`: user mapping, provider CLI, ownership hand-off and reclaim, nested sandbox (`Policy.PullNever`), and the work-intake provider version | `internal/isolation/job_image_pull_test.go`; argv tests `TestResolveUserMappingRunsOneFixedProbeContainer`, `TestProviderCLIProbeRunsOneHardenedContainerAsTheJobUser`, `TestOwnershipHandOffArgvIsExactlyTheContract`, `TestOwnershipReclaimArgvAddsOnlyDACReadSearch`; `TestNestedSandboxProbeNeverPullsTheJobImage`; `TestContainerProviderVersionNeverPullsTheJobImage`; `TestNewPullsAMissingJobImageExplicitlyBeforeTheProbes`, `TestNewRefusesWithTheReasonWhenTheJobImagePullFails`, and the call order in `TestNewResolvesTheRootlessJobUser...` (`info network ps image run run`); `internal/doctor/job_image_pull_check_test.go`; `TestRunExecutesCompleteConfiguredPreflight` (16 rows, new order); `TestDoctorCommandStreamsJobImagePullProgressToItsProgressWriter` | Argv tests: the expected `--pull=never` is missing. `TestContainerProviderVersion...`: "Unable to find image locally" exit 125 from the fake. `TestNewPulls...`: "docker calls = info network ps run"; `TestNewRefusesWith...`: "err = <nil>". `job_image_pull_test.go`, `job_image_pull_check_test.go` and the cmd test do not build (`undefined: JobImagePuller`, `checkJobImagePull`, `ensureJobImage`; unknown field `Progress`, `progress`) |
| 3. Adoption mirrored the legacy enabled units with plain `systemctl enable`, so the updater socket stayed stopped and the printed doctor step reported the updater as not answering | `532fa29`. The adoption loop runs `systemctl enable --now` for a `.socket` unit and plain `enable` for services. `undo_step_8` stops `meltora-runner-updater.socket` during an adoption rollback before it disables and removes the units | `legacy_adoption_test.sh`: the only `--now` allowed is `systemctl enable --now meltora-runner-updater.socket`, and it is required, with plain `enable` for both services; a pre-A/B host whose legacy socket was not enabled sees no `--now`; a failure injected at `step-8-done` must log `systemctl stop meltora-runner-updater.socket` after the start | "adoption enabled the updater socket without starting it, so the printed doctor step reports the updater as not answering"; with only the rollback stop removed: "a rollback after adoption started the updater socket did not stop it" |
| 4. Under docker isolation doctor looked up the provider CLI on the host and failed `runtime-codex` on a healthy packaged host | `78e5ba3`. `checkConfiguredRuntime` returns `Skip` for `runtime-<provider>` under docker isolation, naming `job-image-provider-cli` as the check that covers the CLI in the image. Direct (and unset) isolation keeps the host lookup; an unsupported provider still fails `selected-runtime` | `internal/doctor/configured_runtime_test.go`: `TestDockerIsolationSkipsTheHostRuntimeLookup`, `TestDockerIsolationStillFailsAnUnsupportedProvider`, `TestDirectIsolationKeepsTheHostRuntimeLookup` (`direct` and empty). `TestDoctorCommandPassesProviderEnvironmentNamesWithoutValues` now sets `Isolation: direct`, since it relies on a missing host runtime failing | Each provider subtest: "doctor looked up the provider CLI on the host ..." with the runtime row `Fail` |
| 5. The installer kept an operator's `job_image` silently | `4b4c115`. When `job_image` is set and is not the placeholder, and no `--job-image` warning was printed, `apply_job_image` prints `kept job_image <ref> in /etc/meltora-runner/config.yaml`, adding `; this release ships <ref>` when the packaged image differs | `install_job_image_test.sh`: reinstall over an operator image (line with "this release ships"), reinstall with `--job-image` (warning only, no kept line), reinstall over the released image (kept line without "this release ships"), no `job_image` key (no line). `legacy_adoption_test.sh`: adoption over an operator image prints the exact line and no replaced, set or warning line; the plain-upgrade comparison removes the kept line after asserting it | "reinstall: output is missing 'kept job_image registry.operator.test/jobs/runner@sha256:1111... in /etc/meltora-runner/config.yaml; this release ships ghcr.io/acme/runner-job@sha256:0123...'" and "adoption kept the operator's job_image silently" |

### Decisions

- The job image is pulled by the runner (daemon start and doctor), not by `install.sh`. The installer stays fast and its rollback stays file-only; an operator can add registry credentials for the runner user after install; layers already downloaded survive a restart, so a pull cut short by the 30 minute bound resumes. The bound is long enough for the 3.15 GB image on a slow link and still ends a hung pull.
- One shared helper (`isolation.EnsureJobImage`) owns the pull; the probes only add `--pull=never`, so a missing image fails fast with Docker's "No such image" instead of pulling under a short probe timeout.
- Daemon start waits for Docker for 60 s on top of the drop-in's 90 s wait: the drop-in covers boot, the in-process retry covers a restart of `docker.service` while the runner restarts. A rootful daemon that answers is returned at once and still refused by `dockerDaemonRefusal`.
- The `ExecStartPre` calls a bare `docker`, so it resolves through the service's default `PATH` the same way the runner's own `exec "docker"` does. It contains no `$` or `%`, so systemd does no substitution.
- The new rollback stop of the updater socket is limited to adoption, where the meltora socket did not exist before the run. A fresh install or upgrade already stops it on rollback when it was not active before (`SOCKET_WAS_ACTIVE`).
- `login_refresh` and `login_exchange` still run job-time containers without `--pull=never`; they run after start has ensured the image, so they are not probes (follow-up below). The repair below left them unchanged. A `job_image` change requires a restart (`RestartRequiredChanges`), so the running image is always the one start ensured. But an image pruned while the runner runs would make those logins fail fast instead of pulling under the login timeout, which is a behaviour change outside the reviewed finding.

### Directed repair: stop and restart during the Docker wait or the first pull (2 December 2026)

A fresh review of `afebbe9..5f3325a` verified requirements 1 to 5 and found one defect. `cmdStart` registers `signal.NotifyContext(..., SIGTERM)` before it builds the daemon, but `daemon.New` passed `context.Background()` to `isolation.WaitForDocker` and to `ensureDockerJobImage`. A `systemctl stop` or `restart` during the 60 s Docker wait or the 30 minute first pull therefore waited until SIGKILL after `TimeoutStopSec` (about 90 s).

- **Fix.** `daemon.NewContext(ctx, cfg, logger)` threads the start context. `New` and `NewWithExternalOperationDependencies` keep their signatures and pass `context.Background()`, so every existing caller compiles unchanged. `cmdStart` builds the daemon through `newStartDaemon = daemon.NewContext` with its signal context. Under docker isolation the start context now reaches:
  - the Docker wait; when the wait ends because of the cancellation, start returns "start stopped while waiting for the Docker daemon: context canceled";
  - the container cleanup context;
  - the job image inspect and pull. These already ran through `exec.CommandContext`, so a cancellation kills `docker pull`. `JobImagePuller.Ensure` now reports a pull ended by the parent context as "stopped before it finished (layers already downloaded are kept)", wrapping the context error, rather than as a failed or timed-out pull.
- **Tests.**
  - `TestNewContextStopsWaitingForDockerWhenTheStartIsCancelled`: `docker info` always fails, and the context is cancelled after the first `info`.
  - `TestNewContextKillsTheJobImagePullWhenTheStartIsCancelled`: the fake `pull` runs `exec sleep 60`, and the context is cancelled once `pull` is logged.
  - Both require `errors.Is(err, context.Canceled)`, a return within 15 s, and no `docker run` in the call log.
  - `TestEnsureJobImageReportsACancelledPullAsTheCancellation`.
  - `TestStartCommandCancelsTheDaemonStartOnSIGTERM`: the replaced `newStartDaemon` sends SIGTERM to the test process, and `cmdStart` must return `context.Canceled`.
- **Failure before the fix.**
  - The daemon and cmd tests did not build (`undefined: NewContext`, `undefined: newStartDaemon`).
  - With `NewContext` added but ignoring its context, the wait test ran the full 60 s window and failed with "err = production Docker isolation requires an available rootless Docker daemon". The pull test waited for the 60 s fake pull and then ran the probes ("err = <nil>, want the start cancellation").
  - `TestEnsureJobImageReportsACancelled...` failed with the plain "pull the job image ...: signal: killed" error.
- **After the fix.** Each of the two daemon tests returns in about 0.04 s, and the cmd test in under 0.01 s.
- **Scope.** The user-mapping, provider CLI and check image probes after the pull keep their own bounded timeouts (60 s and less). They do not take the start context yet (follow-up).

### Verification (2 December 2026, `4b4c115`)

- `gofmt -l .`: empty. `go vet ./...`: passes.
- `go test -race -count=1 -timeout 20m ./...`: 7461 tests passed in 59 packages.
- Every `packaging/tests/*_test.sh` passes, except `release_artifacts_test.sh`, which fails only with "no archive matched meltora-runner_[0-9]*_linux_amd64.tar.gz" (no `dist/` here).
- `shellcheck -x -P SCRIPTDIR` on `packaging/install.sh`, `packaging/bootstrap.sh`, `packaging/scripts/postinstall.sh` and `packaging/scripts/fresh-host-doctor.sh`: clean.
- `sh scripts/check-legacy-names_test.sh`: passes.
- `systemd-analyze verify` on `meltora-runner.service` (with `ExecStart=/bin/true`) plus the drop-in generated by `dropin_lines 991`: exit 0, and the drop-in path is loaded.
- Each intermediate commit was checked from its staged tree (`git checkout-index`): build, vet, the isolation, doctor and cmd packages, the daemon `TestNew*` tests, and the four install shell tests.

### Candidate coverage

Every changed line in `docker_wait.go`, `job_image_pull.go` and `job_image_pull_check.go` is reached by the unit tests above, including the deadline, failure and progress branches. The daemon wiring is covered through `New` against the fake `docker`. The shell changes are covered by the exact drop-in assertions and the adoption, rollback and job_image cases above.

### Only provable on a real VM

- Boot timing: a real reboot of the packaged unit with the new `ExecStartPre`, showing the runner starts once the rootless daemon answers, with no refused start in the journal.
- A real first pull of the 3.15 GB job image under the daemon and under `meltora-runner doctor`, with the progress lines in the journal and on stderr, and the probes passing afterwards with `--pull=never`.
- After a real adoption, `systemctl is-active meltora-runner-updater.socket` is `active` and the printed doctor step reports the updater as answering.
- `meltora-runner doctor` exits 0 on a healthy packaged host under docker isolation (`runtime-codex` skipped).

### Verification of the directed repair (2 December 2026, `9da6954`)

A fresh reviewer re-checked the stop and restart repair as FIXED. `go test -race -count=1 -timeout 20m ./...` passed on `9da6954`.

### VM proof of `9da6954` (2 December 2026): PASS

The proof used a `git archive` build of `9da6954` with the goreleaser Linux archive layout, including `packaging/job-image.txt`. It ran on Ubuntu 24.04 cloud-image VMs with Docker 29.10.1 and containerd 2.4.2. The legacy base was provisioned from the cosign-verified 0.4.4 release, and its legacy identity key was written as SEC1, the format 0.4.4 writes. The VMs and both bases were deleted afterwards.

- **Fresh install and reboot.**
  - The installer exited 0 and set `job_image` from the packaged file.
  - After the reboot, `meltora-runner.service` was `active (running)` with `NRestarts=0`.
  - The `ExecStartPre` Docker wait started at 48.7 s after boot, the rootless API listened at 68.6 s, and the unit started at 68.9 s.
  - "requires an available rootless Docker daemon" did not appear in the journal.
- **First start without the job image.**
  - The journal logged "pulling the job image … (at most 30m0s)", then "pulled the job image … in 2m24s", then "starting daemon".
  - The unit stayed `active` with `NRestarts=0`, and only one `docker pull` ran.
  - `meltora-runner doctor` failed only `control-plane-dns` and `control-plane-tcp`, because the VM has no gateway. `job-image-pull` was OK, and `runtime-codex` was SKIP under docker isolation.
  - All four doctor `docker run` probes carried `--pull=never`.
- **Restart during the first pull.**
  - The stop took 0.09 s and the whole restart 1.25 s, with no timeout or SIGKILL.
  - The journal logged "stopped before it finished (layers already downloaded are kept): context canceled".
  - The next start pulled again and ended `active` with `NRestarts=0`.
- **Adoption from 0.4.4, legacy placeholder `job_image`.**
  - The installer exited 0 and replaced the placeholder with the release job image.
  - Right after the installer, `meltora-runner-updater.socket` was enabled and active.
  - Doctor reported `updater OK idle` and `runner-certificate OK`; all probe rows were OK and only the control-plane rows failed.
  - `identity.json` and `runner-id` were byte-identical, and UID, GID and subordinate IDs were kept.
- **Adoption from 0.4.4, operator `job_image`.**
  - The installer printed "kept job_image …" and left the operator value unchanged.
  - The updater socket was active, doctor reported `updater OK idle`, and the identity was byte-identical.

Observations that do not block the tag:

- Every normal stop of a running runner logs `error: context canceled` and exits with status 1, so systemd records `Result=exit-code`. It does not restart the unit or change `NRestarts`.
- Probe containers are still named `our-runner-<hex>` and labelled `com.ourplatform.*`.
- The proof did not directly confirm that the cancelled `docker pull` process exited. The next start's single pull completed normally.

## README: Job image on packaged hosts

Replace the sentence "Put that reference in the dashboard's `RUNNER_DEFAULT_JOB_IMAGE`." in the release section with the paragraph below, and add the second block to the Linux install section after the install command.

```markdown
Put that reference in the dashboard's `RUNNER_DEFAULT_JOB_IMAGE`. GoReleaser
also copies the same file into each Linux archive as `packaging/job-image.txt`,
and `packaging/tests/release_artifacts_test.sh` fails the release when that
copy differs from `.release/job-image.txt`.
```

```markdown
### Job image

The installer sets `job_image` in `/etc/meltora-runner/config.yaml` to the job
image of the release it came from (`packaging/job-image.txt`, the same value as
the signed `job-image.txt` release asset). It does this only on a fresh install
or when `job_image` still holds the `registry.example.com` placeholder, for
example after an upgrade from 0.4.4. It never changes a `job_image` you set.

To use another image, pass `--job-image <ref>` to `install.sh`, or set
`MELTORA_RUNNER_JOB_IMAGE=<ref>` for the one-line install. Pin it by digest
(`<registry>/<name>@sha256:<64 hex>`). The runner refuses a `job_image` without
a digest under Docker isolation, so the installer refuses a tag-only reference
before it changes anything.

Under Docker isolation, `meltora-runner doctor` fails the `job-image` row while
the placeholder is still set. See [docs/configuration.md](docs/configuration.md#job_image).
```

## Release steps

- Release notes for v0.5.0 must include: "0.4.4 packaged systemd installs could not start (state_dir equal to the runner user's home); v0.5.0 fixes the layout."

## Uncertain or not verified here

- `usermod -l` and subuid/subgid: covered both ways in the harness, not on a real host. No real `usermod`, `groupmod`, `loginctl` or `systemctl` ran.
- Stopping `user@<uid>.service` before `usermod -l` is assumed to be enough for `usermod` to accept the rename on Ubuntu (it refuses while the user has processes). Not verified on a real host; the step fails closed and rolls back if `usermod` refuses.
- `goreleaser check` and `release_artifacts_test.sh` against a real `dist/` were not run.
- `plutil -lint` was not run (no macOS host); `xmllint` reports the plist well formed.
- Rootless Docker setup ran only against fakes. On Ubuntu 24.04 the AppArmor restriction on unprivileged user namespaces can stop `rootlesskit`; the setup tool then fails, the installer rolls back and reports it, but it does not install the AppArmor profile itself.
- The drop-in's bounded Docker API wait (`ExecStartPre`, up to 90 s) is checked by `systemd-analyze verify` and by a real reboot in the VM proof of `9da6954`.
- After the state split, `journal.db` and other state files may hold absolute paths under `/var/lib/our-runner`. The runner ID, certificate and key are read relative to `state_dir`; other stored paths were not audited.

## Follow-up

- Remove the compatibility names in 0.6.0: `OUR_RUNNER_` fallback, legacy command warning, state directory fallback, `Alias=our-runner.service`, the `/usr/bin/our-runner` link, and the matching allowlist entries.
- Rename the REQ-08 protocol and in-image identifiers with dual-read in a later release.
- Optionally make the guard report allowlist entries that no longer match anything.
- `scripts/check.sh test` runs `go test -race ./...` with the default 10 m per-package timeout. `internal/daemon` alone takes about 430 to 450 s under `-race` on an idle 16-core host. That time is spread over 2216 tests with no slow or hanging test. Concurrent test runs from other worktrees can push it past 10 m, so pass an explicit `-timeout 20m` (not changed here).
- README.md (README worker): state the home and state split, the drop-in, and that `machinectl` is no longer needed. README.md:1411 described the R2 token in a way that does not match a bucket-scoped Object Read & Write token; align it with `5088ea0`.
- Resolved: a packaged host gets a real `job_image` from the installer (Option A); see "Packaged job_image default". The README worker applies the "README: Job image on packaged hosts" block.
- Treat a SIGTERM cancellation as a clean exit in `cmdStart`, so `systemctl stop` no longer records `Result=exit-code`.
- Rename the probe container prefix `our-runner-` and the `com.ourplatform.*` labels, with the REQ-08 identifiers.
- Pass `--pull=never` to the `login_refresh` and `login_exchange` containers, pass the start context to the probes that run after the pull, and pre-pull a `job_image` changed at runtime.
- `install.sh` and `postinstall.sh` each write the same drop-in; the three tests keep them equal, but a change must be made in both.
- Add `--pull=never` to the job-time `login_refresh` and `login_exchange` containers, for consistency with the probes. First decide how a job image pruned while the runner runs should be handled.
- Pass the start context to the post-pull start probes (`resolveDockerJobUser`, `verifyDockerProviderCLIs`, `verifyDockerCheckImages`), so a stop during those bounded probes also returns at once.