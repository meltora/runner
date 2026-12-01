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
| this one  | This record                                                                                   |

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
- Linux layout: `/opt/meltora-runner/versions/<v>/{meltora-runner,meltora-runner-updater}`, `/opt/meltora-runner/current`, `/opt/meltora-runner/updater-current`, `/usr/bin/meltora-runner`, config `/etc/meltora-runner/config.yaml`, `/etc/meltora-runner/updater.yaml`, `/etc/meltora-runner/update-trust.json`, state `/var/lib/meltora-runner`, updater state `/var/lib/meltora-runner-updater`, logs `/var/log/meltora-runner`, user and group `meltora-runner`.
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
- Linux: the installer adopts the host. It keeps the UID and GID and renames the user and group to `meltora-runner`, including the subuid/subgid entries and linger. It moves `/etc/our-runner`, `/var/lib/our-runner`, `/var/lib/our-runner-updater` and `/var/log/our-runner` to the `meltora-runner` paths, and rewrites the path prefixes in `config.yaml` and `updater.yaml`, keeping `.pre-meltora` backups. It also replaces the units, keeping their enabled state. The enrollment, runner ID and rootless Docker data move unchanged. `/opt/our-runner` stays for a manual rollback. A custom `state_dir` outside `/var/lib/our-runner` is kept and reported. A failure or interruption rolls the host back to its exact legacy state, and the next run rolls back an interrupted adoption first. The installer refuses, with no change, when a legacy unit is active or the host is in a state it cannot explain.
- Then run `sudo -u meltora-runner XDG_RUNTIME_DIR=/run/user/<uid> meltora-runner doctor --config /etc/meltora-runner/config.yaml` and `sudo systemctl start meltora-runner`.
- Do not run a 0.4.x installer after adoption: the 0.5.0 installer refuses a host where it finds recreated legacy paths next to a committed adoption.
- macOS and user-level runs: the installer replaces the binary, moves an old regular `/usr/local/bin/our-runner` to `our-runner.pre-meltora` and links `our-runner` to `meltora-runner`. It also points to an old `com.ourplatform.our-runner.plist` launchd job to unload. The state directory fallback keeps the enrollment.

## Uncertain or not verified here

- `usermod -l` and subuid/subgid: covered both ways in the harness, not on a real host. No real `usermod`, `groupmod`, `loginctl` or `systemctl` ran.
- Stopping `user@<uid>.service` before `usermod -l` is assumed to be enough for `usermod` to accept the rename on Ubuntu (it refuses while the user has processes). Not verified on a real host; the step fails closed and rolls back if `usermod` refuses.
- `goreleaser check` and `release_artifacts_test.sh` against a real `dist/` were not run.
- `plutil -lint` was not run (no macOS host); `xmllint` reports the plist well formed.

## Follow-up

- Remove the compatibility names in 0.6.0: `OUR_RUNNER_` fallback, legacy command warning, state directory fallback, `Alias=our-runner.service`, the `/usr/bin/our-runner` link, and the matching allowlist entries.
- Rename the REQ-08 protocol and in-image identifiers with dual-read in a later release.
- Optionally make the guard report allowlist entries that no longer match anything.
- `scripts/check.sh test` runs `go test -race ./...` with the default 10 m per-package timeout. `internal/daemon` alone takes about 430 to 450 s under `-race` on an idle 16-core host. That time is spread over 2216 tests with no slow or hanging test. Concurrent test runs from other worktrees can push it past 10 m, so pass an explicit `-timeout 20m` (not changed here).
- Run a real adoption once on a disposable Ubuntu VM before the production runner upgrade.
