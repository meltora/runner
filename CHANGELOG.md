# Changelog

## v0.7.5

The minimum app is unchanged from v0.6.0: commit 19aad8255 or later. No
protocol, configuration or job image change. Upgrade from v0.7.4 when it suits
you; upgrade soon if assistants test previews that need signing in.

### Fixed

- The assistant browser could send a test account's password in the address
  of a page. When a preview page had not finished loading its scripts, its
  sign-in form still worked as a plain HTML form, and pressing Enter sent the
  email and password as part of the address. The browser now never sends a
  form with a filled password field that way. This applies to signing in, to
  typing with submit and to clicking.
  - Signing in first waits up to 10 seconds for the page to load. If the form
    would still be sent that way, the runner empties the fields, fills them
    again and tries again for up to 15 seconds, so a slow first load does not
    fail at once.
  - Typing with submit and clicking do not wait. The form is not sent, the
    password field is emptied and the step fails with
    `element_not_interactable`.
  - The fields are also emptied when a step runs out of time.
  - The runner log records why the form was not sent, without the page
    address, the account name or the password.
  - Forms without a filled password field, such as search forms, and forms
    that send with POST work exactly as before.

## v0.7.4

The minimum app is unchanged from v0.6.0: commit 19aad8255 or later. No
protocol, configuration or job image change. Upgrade from v0.7.3 right away.

### Fixed

- v0.7.3 could not update an existing repository copy with the repository's
  access token and could not push with it. Every such job failed with
  `workspace_preparation_failed` and the message `credential fetch refused:
  mirror Git config sets gc.auto`, and every push failed with `credential push
  refused`. The runner's safety check on its repository copy mistook the
  runner's own settings for settings stored in the copy. The check now reads
  only what is stored in the copy, and still refuses a copy whose stored
  settings are not on its short list of allowed ones.

## v0.7.3

The minimum app is unchanged from v0.6.0: commit 19aad8255 or later. No
protocol, configuration or job image change.

### Fixed

- Planning, builds and previews no longer fail at random with
  `workspace_preparation_failed` while copying the repository. Before, an
  update of the runner's repository copy could start Git's automatic cleanup
  in the background, and that cleanup deleted files while the next job was
  still copying them. The cleanup now runs only while the runner holds the
  repository copy for itself, and only when the copy needs it, which takes
  about a second or two for a repository of a few hundred megabytes. Jobs on
  the same repository wait for it the same way they already wait for each
  other.
- If copying the repository into a job's workspace still fails, the runner
  removes the half-made copy and tries once more before the job fails.

## v0.7.2

The minimum app is unchanged from v0.6.0: commit 19aad8255 or later. App
commit 8d00481b3 or later answers the runner's `lease_reconciliation_required`
event and ends the interrupted attempt at once; an older app rejects the event,
which this runner also treats as the end of the recovered lease. No
configuration or job image change.

### Fixed

- A runner that restarts during a job, for example after a crash, a host
  reboot or a service restart, takes work again by itself. Before, the job's
  recovered lease stayed until the next restart, the heartbeat kept saying
  `reconciliation_required` and the runner took no jobs and no update. Now the
  recovered lease ends as soon as the app answers the
  `lease_reconciliation_required` event, and at the latest when the lease
  expires. The runner first removes the job's containers, preview network and
  the job directories it recorded for that attempt, and only then clears the
  durable lease and returns the heartbeat to idle, so it takes no new work for
  that attempt while it cleans up and never removes another job's files. The
  cleanup runs in the background and does not hold up the connection to the
  app; a dropped connection does not stop it. If Docker does not answer, the
  runner tries again after a growing pause, up to every 5 minutes, and keeps
  the lease until the containers are gone. Job files it cannot remove after 5
  tries are left for the next startup instead of keeping the runner out of
  work.
- A `start_job` for an attempt whose recovered lease has not ended yet is
  refused as busy.
- The `lease_reconciliation_required` event is sent once per recovered lease.
  Before, every connection added another copy.

### Added

- A build that installs its dependencies first sends a progress event with the
  milestone `installing_dependencies` just before the install starts, so the
  app can show that the build is installing dependencies. It is sent only when
  there is something to install. The milestone was `provisioning` before.

## v0.7.1

The minimum app is unchanged from v0.6.0: commit 19aad8255 or later. Upgrade
from v0.7.0 straight away; no configuration or job image change.

### Fixed

- A job whose repository gives a start notice, for example a `.nvmrc` or a
  `packageManager` the job image does not list, no longer hangs right after it
  starts. On v0.7.0 the runner stopped reading the agent's output after
  `job_started`, so the job sent no logs and no result and stayed running in
  the app, its time limit never started and a cancel had no effect. The start
  notices are now sent after the job has started, still after `job_started`.
- Stopping the memory-limit watch at the end of a job can no longer wait
  forever when the `docker` command is a wrapper whose child keeps running.

## v0.7.0

The minimum app is unchanged from v0.6.0: commit 19aad8255 or later. App
commit 255e0a392 or later shows the limit messages below in plain words; an
older app shows the raw message. Set the runner's job image to this release's
`job-image.txt` to get the Node.js choice; a job image without the labels
keeps its own Node.js.

### Added

- The job image carries Node.js 22, 24 and 26. Under Docker isolation each job
  uses the version the project asks for in `.nvmrc`, `.node-version`,
  `package.json` (`devEngines.runtime`, `volta.node`, `engines.node`), with 24
  as the default. The image lists its versions in the
  `com.ourplatform.node-versions` and `com.ourplatform.package-managers`
  labels, and the runner chooses only among the listed versions. A version the
  image lacks does not stop the job: the closest listed major is used, and the
  job log, the agent's prompt and a runner status line say which version was
  asked for and which was used. A `packageManager` the label does not list
  gets a warning. An older or custom job image without the labels keeps its
  own Node.js and `PATH`; the runner claims no version and says a newer job
  image is needed to choose. See
  [Node.js in the job image](docs/configuration.md#nodejs-in-the-job-image).
- Build agents are told to run only the tests for the files they changed,
  because the project's own CI runs the full tests, and to say plainly when the
  full tests were not run.
- The job image installs `libatomic1`, which Node.js 26 needs to start.
- When a job stops because its container hit the memory or process limit, the
  failure message is `job_memory_limit_reached: <MB> MB` or
  `job_process_limit_reached: <count>`, and a runner status line says where to
  raise it. See
  [When a job reaches a limit](docs/configuration.md#when-a-job-reaches-a-limit).

### Changed

- The wall-clock stop message is now
  `agent_wall_clock_limit_reached: <minutes> minutes` (it was "wall-clock limit
  reached: the agent ran for N minutes"), with a runner status line. The
  failure code is unchanged.

## v0.6.3

The minimum app is unchanged from v0.6.0: commit 19aad8255 or later.

### Fixed

- Previews and checks no longer fail with "has an entry the runner cannot
  read" when Claude Code leaves its private `.claude/.cc-writes` folder below
  the repository root, for example in `src/i18n/locales/.claude/.cc-writes`
  next to a nested settings file. Claude Code creates this staging folder with
  mode 0700 for the job user, so the runner cannot read it. Until now the
  runner left it out only at the root of the checkout, so
  `platform_deploy_preview` failed with `commit_set_unavailable` and
  `platform_run_check` was refused when Claude Code created it in a
  subdirectory. The runner now leaves a `.cc-writes` entry directly inside any
  `.claude` folder out of every snapshot: checks, previews, pause checkpoints
  and the build result. It does so only when the start commit does not track
  that path, and it never follows the entry as a symbolic link. A tracked path
  is still read and compared, and any other entry the runner cannot read is
  still refused with the same message.

## v0.6.2

The minimum app is unchanged from v0.6.0: commit 19aad8255 or later.

### Fixed

- A build no longer needs a second preview just because of the empty
  placeholder files the agent's sandbox leaves in the checkout while it runs
  (such as `.mcp.json`, `.bashrc` or `.claude/commands`). The preview commit
  used to include them and the final commit did not, so the same work got two
  different commits and the final preview redeploy competed with the live
  preview. On a host with room for one preview that redeploy failed with
  `capacity_exhausted`. The runner now leaves such a file out of every result
  commit when it is on the known placeholder list, is empty and is not in the
  start commit. `.mcp.json` and the `.claude/` placeholders are left out in any
  directory of the checkout, because the sandbox also creates them in the
  directory the agent works from; the shell dotfiles only at the repository
  root. A file with content, or one the repository already tracks, is
  committed as before.
- The runner logs the placeholder paths it left out at info level. It logs a
  warning when a result commits an empty, untracked file at the repository root
  that is not on the list, so a new placeholder is noticed.

## v0.6.1

The minimum app is unchanged from v0.6.0: commit 19aad8255 or later.

### Fixed

- The runner now notices a dead control connection within about 60 seconds,
  also while a job is running, and reconnects. It pings the gateway every 15
  seconds and drops the connection when no pong arrives within 45 seconds.
  Before, a connection that died silently stayed open for about 16 minutes,
  so commands such as a publish request reached the runner that much later.
  Running jobs and unacknowledged events survive the reconnect as before.

## v0.6.0

The minimum app for the new fields is commit 19aad8255 or later. Older apps
keep working: they never send the new fields.

### Added

- Job specs may carry `visit_id`, the workflow run node visit the job belongs
  to. The runner reports the `job_spec_visit_id` protocol feature so the app
  sends it only to runners that accept it.
- Job specs may carry `agent_limits` for an agent run node: step ceiling, step
  index, wall-clock minutes and retry ceiling. The runner reports the
  `job_spec_agent_limits` protocol feature so the app sends it only to runners
  that accept it.
- The runner enforces the wall-clock limit as an absolute deadline from the
  moment the agent starts, independent of lease renewal. When it passes, the
  runner stops the agent and finishes the job failed with
  `agent_wall_clock_limit_reached`; a build keeps its partial work as for any
  failed agent exit. The step ceiling is informational on the runner; the app
  enforces it.

## v0.5.8

The minimum app is unchanged from v0.5.7: commit 357dce568 or later.

### Fixed

- An assistant browser full-page screenshot of a long page finishes within
  the step time. It no longer tries scales whose image would be larger than
  three viewports of pixels, so a page of 8192 pixels starts at half scale
  instead of using up the 30 second step before the viewport fallback.
- An assistant browser page snapshot no longer lists inline text boxes, empty
  line breaks or text lines that repeat their parent's name, so a long page
  fits the tool result further, down to its footer.

## v0.5.7

v0.5.7 is the first release since v0.5.2. The work prepared as 0.5.3, 0.5.4,
0.5.5 and 0.5.6 was never tagged or released; it ships in v0.5.7 and is listed
below under its own headings. Install the app first: this runner needs an app
at or after commit 357dce568.

### Added

- A build job whose checkout has a pnpm 9 lockfile installs its dependencies
  before the agent starts. `pnpm install --frozen-lockfile --ignore-scripts
  --ignore-pnpmfile` runs in its own container with no Git credentials,
  provider login or job secrets, and reaches only the registry hosts the
  lockfile resolves to, through a per-attempt proxy on its own internal
  network that is removed after the install. The job image ships pnpm 10.29.3
  from the locked agent tools.
- Pull requests get the description the app puts in the source publication
  command (the new optional `body` field, up to 60000 characters) on GitHub,
  GitLab and Bitbucket. Without it the description stays as before.

### Changed

- An agent job's `/tmp` is a private directory in the job home instead of a
  256 MiB tmpfs. A test suite no longer fills it, and it no longer counts
  against the job's memory limit. It is removed with the job home.
- A job lease is renewed once half its window has passed, so half the lease
  is left as headroom for a gateway outage.
- Preview blueprint drafts read lockfiles by presence only, so a large pnpm
  lockfile no longer falls back to `npm ci`. They find a Dockerfile under
  `docker/`, draft a compose service built from a database or cache image as a
  supporting service, ask a person for the image of an app that has none,
  name each repository by its path, mark only sensitive env keys as secret and
  draft a migrate step.
- Agent result commits for review feedback and requested changes name the
  action and the round instead of reusing the implement message.

### Fixed

- A rejected repository file no longer fails workspace preparation. This
  covers a symlink in an agent configuration path, such as
  `.claude/skills/<name>`, a file with secret-like content, and every other
  file the scanner rejects. The runner still reports the file as rejected and
  never imports it. It removes the file from the job workspace, hides that
  removal from Git so it is never committed, writes a warning with the path and
  the reason to the runner log and continues. Its content never reaches the
  agent, and the agent cannot follow a removed link.
- Repository configuration that is not rejected no longer needs an approved
  runtime snapshot before a job starts, because the approval gate is gone.
- An env template (`.env.example`, `.env.sample`, `.env.template`,
  `.env.dist`) whose secret-looking values are obvious placeholders, such as
  `replace-me`, `change-me`, `your_key`, `example`, `placeholder` or `xxx`, is
  no longer rejected as secret content. A real-looking value is still rejected
  and kept out of the workspace.
- A multi-repository job gives the agent every repository checkout, not only
  the first.
- The workspace fingerprint and the plan baseline are recorded after rejected
  files are removed, and every repository is recorded again after the
  dependencies are installed, so the installed files are not counted as the
  agent's changes.
- A hidden rejected repository file, such as a symlink under `.claude`, is no
  longer deleted by the pull request. The build commit restores it from the
  start commit when the agent did not change it.
- A file that the agent replaces with a write and rename stays readable by the
  runner while the job runs, so preview evidence can be collected mid-job.
- A preview app's `/tmp` is mounted with exec, so a blueprint install such as
  `npx -y pnpm@x install` no longer fails with "Permission denied". The
  container stays read-only, `nosuid` and `nodev`.
- A container removal that Docker reports as already in progress is waited out
  instead of quarantining the job output.

### Upgrade notes

- Install the app at or after commit 357dce568 before this runner.
- 0.5.7 adds no configuration key and no journal schema change over the 0.5.6
  preparation. Coming from v0.5.2, the journal moves and the optional keys of
  0.5.3 to 0.5.6 below apply, and going back to v0.5.2 by hand follows the
  0.5.6 upgrade notes below unchanged.
- The release's job image changes (pnpm 10.29.3), so its pinned digest
  changes with this release.
- v0.5.2 rejects a source publication command that carries the new `body`
  field, because it refuses unknown fields. After going back to v0.5.2, pull
  request publication fails until the app stops sending `body`.

### Included from 0.5.6 (never released; ships in v0.5.7)

#### Added

- Hosted previews after a Docker host reboot or a Docker daemon restart. Such a
  restart stops every preview container, while the runner still recorded the
  preview as running. The runner now checks each hosted preview's containers
  at start and every 5 minutes. When all of them are stopped, it records the
  preview as stopped and tells the app, which shows the preview as stopped
  with a notice. The person, or an assistant, starts it again with one Start;
  the database, files and address are kept. Nothing is started or stopped on
  its own: a preview never comes back by itself after a reboot.
- When someone runs `docker start` on a stopped preview's containers outside
  the runner, the runner records the preview as running again, so the next
  stop from the app really stops it. The app is not told about this
  direction.
- New runner-to-app event `preview_hosted_run_state` (schema version 1). It
  says only that a hosted preview was found `stopped`, with the preview's ids
  and the time it was observed. It is written to the journal together with the
  run state and sent until the app acknowledges it, also after a runner
  restart.

#### Changed

- The check only reads container state (`docker inspect` of the preview's own
  containers by name, with the runner's and the preview's labels checked).
  Containers that are missing or belong to someone else leave the preview as
  it is. It never slows down an emergency stop, an expiry or a person's stop,
  start, extend or destroy.
- Parallel job admission with preview hosting on reserves only the memory
  limits of hosted previews that are deploying, running or starting. Before,
  it reserved the whole preview memory budget (half the host memory by
  default) even with no preview running, so most hosts offered one job slot.
- The packaged `meltora-runner.service` allows the `user`, `pid` and `net`
  namespaces (`RestrictNamespaces=user pid net`), which the assistant
  browser's Chromium sandbox needs; before, the daemon's browser probe failed
  at `version` while `doctor`, which runs as root outside the service, said
  OK. The browser runs with `--js-flags=--jitless`, so the service keeps
  `MemoryDenyWriteExecute=true`. `doctor` now fails the `assistant-browser`
  row when the installed service blocks those namespaces. Reinstall to update
  the unit.
- The daemon logs the supervisor it uses (`supervisor: herdr`, `tmux` or
  `direct`) for every `supervisor` setting, not only for `auto`.
- Repository configuration discovery no longer treats the env templates
  `.env.example`, `.env.sample`, `.env.template` and `.env.dist` as
  credential files. Before, any repository with one of them failed every job
  with "repository configuration requires an approved runtime snapshot". A
  template whose content looks like a secret is still rejected and still
  blocks jobs. `.env`, `.env.local` and every other `.env.*` file stay
  credentials.
- A job that fails while preparing its workspace now says why. The failure code
  stays `workspace_preparation_failed`, which every app version accepts, and
  the message starts with a cause code: `repository_config_rejected` (with the
  file path and the fixed reason, never the content),
  `repository_config_approval_missing`, `repository_checkout_failed` or
  `repository_head_mismatch`. Before, the message was always "workspace
  preparation failed" and the cause was only in the runner log. See
  docs/configuration.md.
- The runner is built with Go 1.26.12, which fixes the standard library
  `net/http` advisories GO-2026-7049, GO-2026-7051 and GO-2026-7052.

#### Fixed

- Jobs with an Agent Pack no longer fail before the provider starts with
  "Platform runtime could not be prepared" (`archive_invalid`). The systemd
  service runs with `UMask=0077`, so mounted pack files were created with mode
  0400, and the check before provider start, which requires 0444, refused its
  own view. Mounted pack files are now set to 0444 explicitly.
- Jobs started through the herdr service no longer exit at once with "can't cd
  to .../repositories/...". The job folder is handed to the container user
  and stays open to the `meltora-runner` group, but `meltora-runner-herdr`
  ran only with the `meltora-runner-viewers` group. The unit now adds
  `SupplementaryGroups=meltora-runner`. A host that already runs the herdr
  service gets the new unit with `sudo meltora-runner configure
  --remove-herdr`, then `sudo meltora-runner configure`.

#### Upgrade notes

- Install the app at or after commit a63496f43 before this runner. That app
  release understands the new event and `redeploy_required` (below).
- 0.5.6 itself adds no configuration key and no journal schema change; the
  report uses the existing journal outbox. Coming from v0.5.2 you also get the
  never released work listed below:
  - Journal: 0.5.3 moves the saved job leases from the `active_lease` table to
    a new `active_leases` table and drops the old one, and 0.5.5 adds the run
    state and restart plan columns to the hosted preview table. Both happen in
    place at the first start.
  - Configuration: 0.5.3 adds the optional keys `supervisor` (to
    `runner.local.yaml`), `max_jobs`, `job_memory_reservation_mb`,
    `job_cpu_reservation` and `host_memory_reserve_mb`, and 0.5.4 adds the
    `preview_blueprint_draft` and `assistant_browser` blocks, both off by
    default. None has to be set to upgrade.
- Previews deployed by v0.5.2 have no restart plan. Stop or start of such a
  preview is refused with `redeploy_required`, and the reboot check leaves it
  alone. Redeploy long-lived previews after the upgrade.
- Going back to v0.5.2 by hand: v0.5.2 does not start when
  `runner.local.yaml` or `/etc/meltora-runner/config.yaml` holds a key it does
  not know. Before going back, drain the recovered job leases (see the 0.5.3
  upgrade notes below and `docs/operations.md`). Then run
  `sudo meltora-runner configure --supervisor auto`, which saves `supervisor`
  empty, or remove that key from `runner.local.yaml` (v0.5.2 already knows
  it in `/etc/meltora-runner/config.yaml`).
  Remove `max_jobs`, `job_memory_reservation_mb`, `job_cpu_reservation`,
  `host_memory_reserve_mb` and the `preview_blueprint_draft` and
  `assistant_browser` blocks from whichever of the two files holds them.

#### Known limits

- A preview whose containers were removed outside the runner (for example by
  `docker container prune`) is left as it is by the reboot check. The next
  stop or start marks it uncertain, and the runner then removes what is left
  without telling the app.
- A stopped preview still counts toward `max_concurrent`, and the app
  container's `/tmp` is empty after a start.

### Included from 0.5.5 (never released; ships in v0.5.7)

#### Added

- Hosted preview stop and start. A runner with preview hosting on advertises
  `stop` and `start` in `preview_hosting.actions`, so the app can stop a
  hosted preview to free CPU and memory and start it again later. Stop runs
  `docker stop` on the app, the services and the gateway and keeps every
  container, network, volume, the workspace and the address; the edge answers
  a stopped preview as unavailable. Start runs `docker start` in deploy order,
  waits for each service's health command and reports every app health check
  as `passed` or `failed`, so the app shows "running" only when all of them
  passed. Neither action pulls, builds, creates containers or moves the
  expiry. Stop also runs while the runner is paused; start does not.
- The journal records each hosted preview's run state (`running` or
  `stopped`) and, at deploy, a restart plan with the service names, their
  health commands and the app health checks. The plan holds no env value or
  secret. The columns are added in place on an existing journal.

#### Changed

- `extend` now also works on a stopped preview; it checks that the preview's
  containers exist instead of that the app container is running.
- Expiry, emergency stop and destroy cancel a start that is still waiting for
  its checks and then remove the preview, stopped or not.

#### Upgrade notes

- Previews deployed by 0.5.4 or earlier have no restart plan. Stop or start of
  such a preview is refused with `redeploy_required` before any container is
  touched, and the app asks for a redeploy. A redeploy on 0.5.5 stores the
  plan.
- The app must already understand `redeploy_required` (app release with
  commit 53c4e6a79 or later) before this runner is installed.

### Included from 0.5.4 (never released; ships in v0.5.7)

#### Added

- Preview blueprint drafts. With `preview_blueprint_draft.enabled: true` in
  `runner.local.yaml` the runner advertises `preview_blueprint_draft_v1` and,
  on the app's request, reads a fixed list of setup files from a configured
  repository branch and returns a suggested preview blueprint with findings.
  Nothing from the repository runs, no working tree is written, env values are
  never copied (key names only), and a read stops at 200 files, 4 MiB or 30
  seconds. Off by default.
- The assistant browser. With `assistant_browser.enabled: true` and a
  `chromium_path` in `runner.local.yaml`, a Linux runner lets the app's
  assistant open a disposable, sandboxed Chromium on a preview and open paths,
  read snapshots, click, type, select, wait, take screenshots, read console
  and network errors, and sign in with a test account. Each session has its
  own profile, deleted at the end. Requests are limited to the preview and the
  hosts the app allows, through the browser and a loopback proxy that refuses
  non-public addresses. The access token and any sign-in credential are masked
  in everything the runner reports. `max_sessions` is 1 to 4 (default 1). Off
  by default.
- `chromium_path` must name an executable that the runner user neither owns
  nor can write, and every directory on the way to it, through any symbolic
  links, must also be neither owned nor writable by the runner user. A system
  package such as `/usr/bin/google-chrome` or `/usr/bin/chromium` qualifies; a
  binary or wrapper script in the runner's home or state directory does not.
- The runner offers the assistant browser only after a sandboxed probe launch
  succeeds at start and after each configuration reload. `doctor` has an
  `assistant-browser` check that runs the same probe and names the failing
  step.

#### Changed

- The preview gateway and the preview image registry check now also refuse
  IPv4-compatible and IPv4-translated addresses that embed a non-public IPv4
  address, site-local `fec0::/10` addresses and zoned IPv4-mapped addresses.
  NAT64 (`64:ff9b::/96`) and 6to4 (`2002::/16`) addresses stay refused.
  IPv4-compatible and IPv4-translated addresses that embed a public IPv4
  address, such as `::8.8.8.8`, are still accepted.

### Included from 0.5.3 (never released; ships in v0.5.7)

#### Added

- Claude signs in with a long-lived setup token. `configure` runs
  `claude setup-token` in the sign-in container and saves a login that lasts a
  year and never refreshes. The token never reaches the command line, the
  environment, the terminal or the logs. `doctor` and `status` show when the
  login ends and warn 30 days ahead with the command that renews it. Existing
  refreshing logins keep working, and `configure` offers to switch them.
- A runner can run several jobs at once. It decides how many from free memory,
  CPUs and an optional `max_jobs` in its local configuration. Each job reserves
  2 GiB and one CPU by default (`job_memory_reservation_mb`,
  `job_cpu_reservation`, `host_memory_reserve_mb`), and the first job is always
  admitted. A Claude long-lived login or an API key may run more than one job.
  Codex, OpenCode and refreshing Claude logins stay at one. The heartbeat
  reports the slots and the reason that limits them.
- A runner no longer refuses a job while it holds fewer jobs than the slots it
  last reported, even if free memory has dropped since then.
- `doctor` has a `host-memory` check, and `status` shows where the runner read
  its memory from.
- On a packaged install `configure` offers to run herdr as a service, so people
  in the `meltora-runner-viewers` group can watch jobs live with
  `HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock herdr`. A viewer can
  also type into a job's terminal. `--no-herdr` skips the question,
  `--remove-herdr` removes the service, and `--supervisor` picks `auto`,
  `herdr`, `tmux` or `direct`. `doctor` checks the herdr service, its sockets
  and the viewers group.
- `configure --no-doctor` saves the configuration without running the host
  checks, prints that the checks were skipped and which `doctor` command to
  run, and exits 0. Without the flag `configure` still runs `doctor` and
  fails when a check fails.

#### Fixed

- `meltora-runner start --config <file>` refused a file without `job_network`
  when it set `isolation: direct` or `provider: opencode`: it kept the
  `provider_proxy` default and then rejected it. A file without `job_network`
  now gets the same default as a dashboard configuration: `none` for direct
  isolation, otherwise `provider_proxy` for Claude and Codex and `none` for
  OpenCode. An explicit `job_network` is kept as written.
- `meltora-runner start` exited with status 1 and logged
  `error: context canceled` on a normal `systemctl stop`. A stop by SIGTERM or
  SIGINT now exits 0; any other error still exits non-zero.
- `install.sh` run from a source checkout, which has only
  `packaging/updater.yaml.tmpl`, replaced `/etc/meltora-runner/updater.yaml`
  with an empty file: the failed `sed` was hidden inside a pipeline. The
  installer now stops before changing the host when `packaging/updater.yaml`
  is missing or not rendered, says how to render it, and checks the rendered
  configuration before writing it. A host already hit needs the rendered file
  installed as `root:meltora-runner` 0640 and both services restarted.
- Re-running `configure` dropped `provider_api_keys` from
  `runner.local.yaml`, so a runner set up with an API key lost it. `configure`
  now keeps the saved API keys.
- The runner service hid `/proc/meminfo`, so the runner read 0 B of memory.
  The service no longer sets `ProcSubset=pid`, and when `/proc/meminfo` is
  hidden the runner reads memory through the `sysinfo` system call. Installed
  hosts get the new service file when `install.sh` is re-run. Until then they
  use the fallback, and `doctor` and `status` say so.
- The updater keeps `CAP_SETUID` and stages binaries as executable.
- Claude work intake could not sign in, because it ran with `--bare`, which
  ignores the login, and no API key reached it. With a long-lived login it now
  uses that login, copied into a throw-away home and never written back, and
  keeps hooks, plugins, skills, settings and CLAUDE.md off with `--safe-mode`,
  `--setting-sources ""` and `--disable-slash-commands`. `doctor` says which
  login work intake uses.

#### Upgrade notes

- Going back below v0.5.3 drops the job leases the runner saved. Drain the
  recovered leases before upgrading and before going back by hand; see
  `docs/operations.md`.
- A runner older than v0.5.3 does not start when `runner.local.yaml` holds a
  `supervisor:` key, because it does not know that key. Before going back by
  hand, run `sudo meltora-runner configure --supervisor auto`, which saves it
  empty, or remove the key.

## v0.5.2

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
