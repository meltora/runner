# Configuration reference

This page covers how the runner is configured in detail: repositories, checks,
provider credentials, source publication, preview observation and lifecycle,
provider environment variables, and the configuration the dashboard delivers.
For a short overview, see the [README](../README.md#configuration). For
installation and day-to-day operation, see [operations.md](operations.md).

The packaged Linux install keeps its configuration in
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

### Doctor and the job image

`meltora-runner doctor --config /etc/meltora-runner/config.yaml` reports a
`job-image` row that fails while `isolation` is `docker` and `job_image` is a
`registry.example.com` placeholder; other isolation modes get no row. Its
detail names the configuration file and the fix: set
`job_image` to the release's `job-image.txt` reference, or rerun the installer
with `--job-image <ref>`, then restart the service.

### Node.js in the job image

The packaged job image carries Node.js 22, 24 and 26 under
`/opt/node/<major>/bin`. Node.js 24 is the default and is also
`/usr/local/bin/node`. Each extra version is downloaded from nodejs.org at
image build time and checked against its pinned SHA-256 checksum. The image
states what it carries in two labels, which the build checks against the real
binaries:

| Label | Value in the packaged image |
| --- | --- |
| `com.ourplatform.node-versions` | `22.24.0 24.24.0 26.15.1` |
| `com.ourplatform.package-managers` | `npm@12.0.2 pnpm@10.29.3` |

The runner reads these labels from the configured `job_image` with
`docker image inspect`, once per image reference. Under Docker isolation it
then reads the version the project asks for from the checked-out repository,
in this order: `.nvmrc`, `.node-version`, `devEngines.runtime` in
`package.json`, `volta.node`, then `engines.node`. It puts the matching
`/opt/node/<major>/bin` first on the job's `PATH`, choosing only among the
versions the label lists:

- An exact version or a major uses that major.
- A range uses 24 when 24 is listed and satisfies it, otherwise the highest
  listed major that does. `>=18` uses 24.
- Aliases: `node`, `latest`, `current` and `stable` use the highest listed
  major; `lts/*` and LTS code names use their major.
- A version that is not listed does not stop the job. The runner uses the
  closest listed major: the next higher one, otherwise the highest.
- No version, or a file the runner cannot read, uses 24 (or the highest listed
  major when 24 is not listed).

The choice is written to the job log, added to the agent's prompt and sent as a
runner status line, naming the version the project asks for and the one used.
When `packageManager` in `package.json` names a manager or major that the
package manager label does not list, the same three places get a warning; the
job still runs.

An image without the labels, or whose labels cannot be read, keeps its own
Node.js: the runner does not change `PATH` for Node.js and claims no version.
When the project names a version, the job log, prompt and status line say only
that the job image does not say which Node.js versions it has, so its own
Node.js is used, and that a newer job image is needed to choose. A runner
update does not replace a `job_image` pinned in the runner profile; set the
new release's `job-image.txt` reference there to get the labels.

### When a job reaches a limit

`job_memory_mb`, `job_cpus` and `job_pids` set the Docker limits of each job
container. When the agent stops after its container hit one of them, the job
failure message names the limit and its value, and a runner status line says
where to change it:

| Limit | Failure message | Where to change it |
| --- | --- | --- |
| Memory (Docker `oom` event or the cgroup `oom_kill` counter) | `job_memory_limit_reached: <MB> MB` | Memory for each job, on the runner's page (`job_memory_mb`) |
| Processes (the cgroup `pids.events` `max` counter) | `job_process_limit_reached: <count>` | Processes for each job, on the runner's page (`job_pids`) |
| Agent time | `agent_wall_clock_limit_reached: <minutes> minutes` | Wall-clock minutes on the workflow step |

The failure codes are unchanged: `agent_exit_failed` for memory and processes,
`agent_wall_clock_limit_reached` for time. The process counter is sampled every
ten seconds, so a job that hits the process limit and exits within that window
keeps the generic message. When the provider CLI rejected an option, that
message is kept ahead of the process limit, because it names the direct cause.

## Multiple repositories

A project or job may use multiple repositories. An administrator registers each
URL under an opaque local ID in the runner configuration. A job references only
those IDs and selects exactly one primary repository. Branches, checks, commits,
and output commit SHAs are tracked per repository. Jobs cannot introduce an
arbitrary repository URL.

```yaml
repositories:
  web-app:
    url: ssh://git@example.com/company/web-app.git
  shared-api:
    url: https://example.com/company/shared-api.git

checks:
  web-unit:
    command: npm
    args: [test, --, --runInBand]
    timeout_seconds: 900
    repository_id: web-app
    install:
      ecosystem: npm
      directories: [.]
      timeout_seconds: 600
```

Checks never run in the agent's directory. Before every check, on demand or
terminal, the runner rebuilds a check workspace under
`job-results/<job>.checks` from the published commit of every job repository,
so files ignored by Git, the agent's `.git` metadata, anything a previous check
wrote, and every directory the agent installed or built (`node_modules`,
`vendor`, `.venv`, `target`, ...) are absent. Nothing is carried over from the
agent's directory. A check therefore cannot change the agent's files, a planted
dependency cannot decide its result, and its result names the commit it
actually tested.

The published commit is read from the agent's checkout by the runner. Provider
harness state is not work product and is left out of every iterative and
terminal snapshot (`platform_run_check`, `platform_deploy_preview`, pause
checkpoints and the build result) when it is untracked at the base commit:
today only a `.cc-writes` entry directly inside a `.claude` directory, at any
depth (`.claude/.cc-writes`, `src/i18n/locales/.claude/.cc-writes`). It is the
private settings staging directory that Claude Code creates (mode 0700, owned
by the job user) next to a settings file and keeps for the whole run. Such an
entry is dropped, never copied and never followed when it is a symbolic link;
it does not appear in a published change set, a patch artifact or the check
workspace, and a `.claude` directory that held only it adds nothing to the
result. The same path that the base commit tracks is read and published like
any other file. Any other entry the
runner cannot read refuses the snapshot with "has an entry the runner cannot
read at <path>", and a file that changes during the read still refuses with
"changed while it was read".

`dependency_directories` is no longer supported; a configuration that sets it
to a non-empty list is refused (`[]` is accepted and means nothing). A check
that needs npm dependencies sets `install`. Before the check command, the
runner then runs, in each listed directory in order (default `[.]`, at most
16 clean repository-relative paths), `npm --version` and
`npm ci --ignore-scripts --no-audit --no-fund --no-update-notifier` against the
**published** `package-lock.json` or `npm-shrinkwrap.json` (lockfile version 2
or 3; every package that is not a `file:` or `link` entry must carry an
`integrity` that includes a `sha512-` hash, except an `inBundle` package
shipped inside a non-root package's tarball; git dependencies are refused; no
`inBundle` exemption applies anywhere when the root bundles (the published
`package.json` or the lockfile root declares `bundleDependencies` or
`bundledDependencies`, or a top-level entry is `inBundle`); the published `package.json`
must be a JSON object with unique keys, and a `packageManager` in it must name
npm; a published `node_modules` is refused).
A published `.npmrc` in the install directory or any of its ancestors up to
the repository root is refused before npm runs: npm reads project
configuration from there, so the registry, scoped registries and other npm
settings come only from the operator's user or global npm configuration or
environment. A published `package.json` in any ancestor of the install
directory up to the repository root is refused too, because npm would treat
the directory as part of that ancestor's project (for example an npm
workspace) and install from the ancestor's lockfile; configure the workspace
root as the install directory instead. npm 10.9.4 or later is required in
both direct and Docker mode (tested on npm 10.9.4 and 12); `npm --version`
runs in each install directory, and an older, unparseable or differing
version stops the install before `npm ci`. Each `npm ci` is limited to
`install.timeout_seconds` (default 600, at most 1800). The installed
`node_modules`, and the `node_modules` of the workspace and nested folders
the lockfile names, are scanned without following links: at most 1,000,000
entries, 4 GiB and 256 levels, no special files, and no symbolic link that
leaves the check workspace. The runner also compares the check workspace
before and after each `npm ci` and refuses the install if npm created,
changed or removed anything outside those `node_modules` directories. A
refused, failed or timed-out install reports the check as `error` without
running it.

The npm cache is per job, at `job-results/<job>.npm-cache` (mode 0700), outside
the job workspace. Only the install container mounts it; agent and check
containers never do. It is wiped when it exceeds 4 GiB and removed with the
job's results. In Docker the install runs in its own container with the same
limits as checks. With `job_network: none` or `provider_proxy` it runs with
`--offline`, so only dependencies already in the published tree (for example
`file:` tarballs) or in the cache install; a registry dependency needs
`job_network: restricted` with an egress policy that reaches the registry.
During the pilot, Node checks on a runner with `job_network: none` or
`provider_proxy` that depend on registry packages fail.
Direct mode runs the same commands unisolated, with the host `HOME` (D52).

For every terminal required check that reached its check workspace, the runner
publishes `runner-check-install-<check id>.json` (schema
`our-runner.check-install.v2`) before the check's `test_results` event. It
records the job, attempt, repository, commit, isolation, `hermetic`,
`check_image` (under Docker the `sha256:<64 lowercase hex>` digest of the image the check
ran in, the check image or else the job image, and never a registry, name or
tag; `null` under direct isolation), `carried_directories: []`, the install report (tool version, argv, lockfile blob IDs, result and tree
digest per directory) and the check result, without host paths, environment
values or output. Artifact names starting with `runner-` (any ASCII case) are
reserved for the runner; the agent's `platform_publish_artifact` refuses them.
The schema name keeps its old `our-runner` prefix on purpose: it is a protocol
contract, not the command name.

For GitHub repositories, configure an HTTPS URL on the runner's GitHub Git host
(for example `https://github.com/company/web-app.git`) and let the platform's
GitHub App provide access; no runner-side GitHub token, personal SSH key or
deploy key is needed. Other origins keep using the `meltora-runner` user's SSH agent
or Git credential helper. Passwords, tokens, queries, and fragments in repository
URLs are rejected.

### Repository reads through the platform GitHub App

The control plane attaches a short-lived GitHub App installation token
(`provider_credential`, `contents: read` and `metadata: read` for the command's
repositories) to every Agent Setup repository scan (`agent_config_scan`) and to
every non-pushing job command; pushing build commands keep the `publication`
token described below. When the repository URL is HTTPS on the runner's single
GitHub Git host, the runner uses that token for exactly the network steps: the
scan's bare `clone` and pinned `fetch`, the mirror `clone --mirror` and
`fetch --prune origin`, and the fetch of an observed commit missing from the
mirror. These steps use the same askpass invocation as the credential push
(`-c credential.helper=`, the runner binary as `core.askPass`,
`http.followRedirects=false`, hooks disabled, `GIT_ALLOW_PROTOCOL=https`, and
`LC_ALL=C` so failures can be classified). Local steps (`remote get-url`,
`worktree prune`, workspace clones from the mirror, `checkout`, `rev-parse`,
`ls-tree`, `cat-file`) never receive it. Before a credentialed fetch into an
existing mirror, the runner applies the same mirror config allow-list and
`config.worktree` refusal as the push, without any network call on violation.
The token is never written to the mirror, workspaces, the scan snapshot, the
journal, logs, events or errors.

Without a usable token, a GitHub HTTPS origin runs Git exactly as before, so a
public repository still works. Failures are reported without Git output: a scan
ends `repository_credential_unavailable` when no usable token was available and
GitHub asked for credentials, and `repository_access_denied` when GitHub
rejected the token or hid the repository (grant the repository to the App
installation on GitHub, then scan again). A job ends
`workspace_preparation_failed` with the message `repository credential
unavailable` or `repository access denied` in the same cases. SSH origins,
other HTTPS hosts and local paths ignore the token and behave as before. The
`register-repository` CLI never has a command credential, so it cannot clone a
private GitHub HTTPS repository; skip it for such a repository and let the first
job create the mirror.

Other workspace preparation failures also end `workspace_preparation_failed`,
with a message that starts with a stable cause code, a colon and a short safe
detail. The control plane maps a known code to plain text and shows the message
as it is otherwise:

| Code | When | Detail |
| --- | --- | --- |
| `repository_config_rejected` | A repository configuration file is rejected (credential file, secret-like content, symlink, binary or other unsafe content) | Repository id, file path and the fixed rejection reason; never the file content |
| `repository_config_approval_missing` | A configuration file needs an approved runtime snapshot (hook, MCP declaration, command, provider settings and similar) | Repository id, the first such file path and the fixed review reason |
| `repository_checkout_failed` | The repository could not be fetched or checked out for another reason | Repository id |
| `repository_head_mismatch` | The checkout is not at the commit the job names, the commit cannot be resolved, or the branch moved during configuration discovery | Repository id |

For example: `repository_config_rejected: repository repo-1 file .env.example
was rejected: secret-like content is never imported`. A path with control or
unprintable characters is shown with `?` in their place, a path is cut at 200
bytes and the whole message at 512 bytes.

Deploy the control plane and its migration before this runner version: a new
runner reports the two scan failure codes, which an older control plane rejects.
An older runner accepts the new credential on scan and non-pushing job commands
and ignores it.

When a build command with `push_branch` carries a control-plane GitHub
installation credential and the repository URL is HTTPS on the runner's single
GitHub Git host, the runner pushes over HTTPS with that credential. The host is
`github.com` unless the GitHub installations set `git_host` (a bare hostname,
for GitHub Enterprise Server). Jobs do not name their installation, so a runner
with mixed github.com and GitHub Enterprise Server installations falls back to
the existing push, with no credential, for every repository. The token reaches only the `git push` process
environment. Git's askpass program is the runner binary itself in a hidden mode,
so nothing is written to disk and a `noexec` state volume is fine; it answers
only the exact username and password prompts for the expected host and stays
silent for any other host. The push resets host credential helpers
(`-c credential.helper=`), pins `core.askPass`, sets
`http.followRedirects=false`, disables terminal prompts, and never puts the
token in argv, the remote URL, `.git/config` or any file. Before pushing, the
runner lists the mirror's effective Git config (local, worktree and included
files, with system and global config disabled exactly as for the push) and
checks every key against an allow-list of the keys `git clone --mirror` writes:
`core.repositoryformatversion`, `core.filemode`, `core.bare`,
`core.logallrefupdates`, `core.ignorecase`, `core.precomposeunicode`,
`core.symlinks`, `remote.origin.url`, `remote.origin.fetch`,
`remote.origin.mirror`, `remote.origin.tagopt`, `extensions.objectformat`,
`extensions.refstorage`, `branch.*.remote` and `branch.*.merge`. Any other key,
such as `url.*.insteadOf`, `http.*`, `include.*`, `includeIf.*`,
`extensions.worktreeConfig` or a `remote.*.proxy`, and any `config.worktree`
file in the mirror, fails the push closed as a build finalization failure that
names the key but not its value.
Trust for a private CA must therefore come from the environment
(`SSL_CERT_FILE`/`SSL_CERT_DIR`, where the host Git build honors them) or the
system trust store, not from mirror config. Git
output is scrubbed before it is surfaced. SSH origins keep the SSH push; the
runner does not rewrite remotes, so HTTPS push requires an HTTPS repository
URL. A push that needs the credential while it has less than one minute left
finishes as a `build_finalization_failed` job failure whose message says the
provider credential was unavailable. The agent process never receives the token.

Known limitations: in direct (unsafe) isolation mode the token is present in the
`git push` process environment, so other processes running as the same user can
read it for the duration of the push. The credential is issued with the
`start_job` command and lives about an hour, so a build whose agent runs past
roughly 55 minutes reaches the push with an unusable credential and finishes
with `build_finalization_failed`; re-issuing the credential at push time is
planned.

## Runner-local source publication

Post-build pull-request publication is a separate fenced runner operation; it
does not run inside the coding agent. For GitHub, the preferred credential is the
ephemeral installation token the control plane attaches to the command
(`provider_credential`): it is held in memory for that command only, is never
written to the journal, logs or events, and must have at least one minute left
when the runner starts the GitHub API calls. The runner checks the numeric repository
id GitHub returns for the repository the command names against the
credential's `repository_ids`; a mismatch is `permission_denied` and a missing
id is `invalid_provider_response`, both before any other call. A GitHub installation may
therefore omit `token_file`; such an entry needs a command credential, and a
command without a usable one reports the retryable `provider_unavailable`
outcome, which the control plane retries under a new command id. A new command whose attached
credential is invalid or expired on arrival is durably rejected
(`invalid_command`); redelivering the same command id replays that rejection,
so it can only be retried under a new command id with a fresh credential. `token_file` remains supported for
GitLab, Bitbucket and as a GitHub operator override (used when no command
credential is present). Bind the control plane's exact installation ID to its
provider API and, where needed, a private credential file on the runner:

```yaml
source_publication_installations:
  installation-1:
    provider: github
    api_base_url: https://api.github.com
  installation-4:
    provider: github
    api_base_url: https://api.github.com
    token_file: /run/secrets/meltora-runner/github-installation-4
  # GitHub Enterprise Server: set git_host to the Git host for HTTPS pushes.
  # installation-5:
  #   provider: github
  #   api_base_url: https://ghe.example.com/api/v3
  #   git_host: ghe.example.com
  installation-2:
    provider: gitlab
    api_base_url: https://gitlab.com/api/v4
    token_file: /run/secrets/meltora-runner/gitlab-installation-2
  installation-3:
    provider: bitbucket
    api_base_url: https://api.bitbucket.org/2.0
    token_file: /run/secrets/meltora-runner/bitbucket-installation-3
```

`api_base_url` defaults to `https://api.github.com` for GitHub and
`https://gitlab.com/api/v4` for GitLab, and may point to the provider's canonical
HTTPS self-managed API base. Bitbucket means Bitbucket Cloud in this transport
version and always uses `https://api.bitbucket.org/2.0`; Bitbucket Data Center
is not treated as API-compatible. The token file must be an absolute, regular,
non-symlink file with no group or world permissions; a typical mode is `0600`.
Use a GitLab personal, project, or group access token with the minimum API and
repository permissions required by the installation. For Bitbucket Cloud, use
a repository, project, or workspace access token with `repository`,
`pullrequest`, and `pullrequest:write` scopes; it is sent only as a Bearer token.
Bitbucket repository identity uses the canonical provider UUID together with a
separate lowercase `workspace/repo_slug` locator.
The daemon fails startup for an explicitly configured unsafe credential and
rechecks credential readiness before each capability refresh and provider
operation.

The runner advertises source-publication transport v1 and each ready provider
only while a matching local installation is usable. Before creating or reusing
a pull or merge request, it verifies that the configured repository exists and
that the remote head branch still resolves to the exact full commit SHA
authorized by the control plane. Requests use bounded responses and timeouts,
refuse redirects, and normalize provider failures before emitting a durable
result event. A crash after the provider accepts a request is recovered through
create-or-find idempotency; duplicate command delivery cannot create a second
logical result.

The same authenticated installation boundary powers verified reviewer identity
checks and provider reviewer-assignment delivery. Assignment commands carry
stable provider repository and account IDs, immutable identity revisions and
digests, an exact head SHA, and a short fenced lease. Immediately before a
mutation, the runner re-reads the open pull or merge request, head, every stable
account, and effective repository membership. GitLab and Bitbucket replacement
calls union the live reviewer set so unrelated reviewers are preserved; GitHub
uses its additive review-request endpoint. Every attempted mutation is followed
by a live reconciliation read. Response loss, partial application, reviewer
loss, or post-mutation head drift produces terminal `delivery_uncertain`
evidence and is never blindly retried. For GitHub, reviewer identity
verification, reviewer assignment and its reconciliation, review observation and
review feedback content use the command's `provider_credential` exactly as source
publication does, so `token_file` is optional for GitHub for all of these
operations when the control plane supplies credentials, and a GitHub
installation without one advertises them. The credential must have at least one
minute left before every GitHub request; otherwise the operation reports its
retryable `provider_unavailable` outcome without a network call, as does a
token-less GitHub installation whose command carries no credential. Every
provider repository id the command names must be in the credential's
`repository_ids`, or the operation reports `installation_permission_denied`
before any call; the runner then fetches that repository by id, checks the id
GitHub returns, and confines later calls to that repository. `token_file` is
still used for GitLab and Bitbucket, and for GitHub when no credential is
attached. A credential-only GitHub installation therefore reports the retryable
`provider_unavailable` outcome for every review operation until the control
plane's GitHub App is configured and attaches credentials.

## Runner-local preview observation

Preview health is observed by the runner daemon after the exact build completes;
it is not accepted from the coding agent or fetched by the cloud control plane.
Each locally configured profile binds one environment-blueprint ID, version,
and digest to a complete health-check inventory and to customer-owned network
policy:

```yaml
preview_observation_profiles:
  node-web-preview:
    blueprint_id: node-web-app
    version: "2026.08.20"
    digest: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
    allowed_hostname_suffixes: [preview.example.com]
    allowed_private_cidrs: [10.40.0.0/16]
    trusted_ca_file: /etc/meltora-runner/preview-root-ca.pem
    authorization_file: /run/secrets/meltora-runner/preview-authorization
    max_response_bytes: 65536
    health_checks:
      http-smoke:
        path: /healthz
        expected_status: [200]
        timeout_seconds: 10
```

The authorization file contains the complete fixed `Authorization` header value
and must be a regular, non-symlink file with no group or world permissions. A
custom CA bundle may be group-readable but cannot be group- or world-writable.
Neither value, allowed network ranges, host rules, nor check paths are advertised
to the control plane.

The observer accepts only canonical HTTPS hostnames under an allowed suffix. It
rejects credentials, queries, fragments, explicit ports, IP literals, localhost,
unqualified names, redirects, and suffix-boundary confusion. DNS is resolved
once for the operation; every answer must be allowed, the selected address is
pinned for dialing, and the original hostname remains the HTTP authority and TLS
server name. RFC1918 or ULA targets require an exact configured CIDR, while
loopback and link-local addresses remain prohibited. Connections, TLS, headers,
bodies, and total check time are bounded, and bodies and headers are never
stored.

Only a fully usable profile is advertised as preview-observation transport v1.
The command carries the exact profile identity, reviewer URL, commit set, and
sorted check IDs but no method, path, header, credential, DNS result, or script.
The result is durably journaled before command acknowledgement and contains only
normalized status, HTTP status, and duration measurements or a controlled error
code. An observed failed check is evidence of unhealthy reality; it never
satisfies readiness. Preview observation cannot approve, merge, transition QA,
or mark Done.

## Runner-local preview lifecycle controller

Preview extension and destruction use a separate mutation capability backed by
a customer-operated HTTPS controller. A runner administrator binds each local
controller to one exact environment-blueprint ID, version, and digest:

```yaml
preview_lifecycle_controllers:
  node-web-preview:
    blueprint_id: node-web-app
    version: "2026.08.20"
    digest: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
    controller_url: https://preview-controller.example.com/v1/preview-lifecycle
    trusted_ca_file: /etc/meltora-runner/preview-controller-root-ca.pem
    authorization_file: /run/secrets/meltora-runner/preview-controller-authorization
    actions: [destroy, extend]
    max_extension_ms: 2592000000
    timeout_seconds: 20
    max_response_bytes: 65536
```

The controller URL, CA root, complete Authorization value, actions, timeout,
and response bound stay local. A control-plane command contains no endpoint,
method, header, credential, or script. Only profiles with currently readable,
permission-safe credential and CA files are advertised. `max_extension_ms` is
mandatory whenever `extend` is advertised, forbidden for destroy-only
profiles, and bounded to 30 days.

The runner sends one bounded `POST` with controller protocol v1, the exact
validated operation, its stable idempotency key, and lifecycle fence. Redirects,
environment proxies, compression, and connection reuse are disabled. TLS,
headers, response bodies, and total time are bounded. The controller must apply
an absolute desired expiry for `extend`, or desired absence for `destroy`, and
return an exact normalized resource state with binding and receipt digests.
Destroying an already absent resource returns successful `already_absent`; it
must not return a generic 404 after mutation.

The controller contract reserves 401/403/404/409/429 for definite pre-mutation
rejections. Every ambiguous post-send condition—including connection loss,
timeout, 5xx, malformed or truncated success, mismatched returned state, and a
crossed operation lease—is recorded as `uncertain`, never as success and never
blindly retried under a new identity. Crash redelivery repeats the same absolute
desired state under the same idempotency identity and fence. The durable result
event is journaled before command acknowledgement. A paused or emergency-stopped
runner rejects both lifecycle actions.

## Configuration file

Start from [`config.example.yaml`](../config.example.yaml). Configuration parsing
rejects unknown fields, insecure service URLs, mutable image tags, invalid
resource limits, unregistered checks/repositories, and unsafe file permissions.
Production configuration must include every Agent Pack signing key that the
control plane may select for this runner. A missing key intentionally prevents
the job from starting. Agent Pack trust settings are described in
[security.md](security.md#signed-agent-packs).

Signed runtime capabilities probe `provider_binaries` overrides using the same
executable selection as job execution. An empty override uses the adapter name
on `PATH`; a missing explicit executable reports unavailable without falling back.
Authentication readiness is checked separately. Overrides are local configuration
and are not included in the manifest; version output containing the configured or
resolved executable path is omitted. These host checks do not prove executable or
credential availability inside a production job image. Capability detection
still reports the host CLI version, not the one inside the job image; the job
image's Claude Code release is verified separately by the start gate described
in [security.md](security.md#job-image-and-nested-sandbox).

The Claude probe is advertised as both `claude` and the signed Pack/runtime name
`claude-code`, with identical availability, authentication and hook facts; these
compatibility aliases represent one adapter, not additional runner capacity.

### Job network

`job_network` decides what a Docker job container can reach. Git always runs on
the runner host, so a job only needs its coding agent's service.

| Value | What a job can reach |
| --- | --- |
| `provider_proxy` | Only its coding agent's HTTPS hosts, through a proxy the runner manages. The default for Claude Code and Codex. |
| `none` | Nothing. The default for OpenCode, which `provider_proxy` does not support. |
| `restricted` | What the host administrator's pre-created, egress-enforced Docker network allows. Needs `job_network_name` and `egress_policy_id`. |

With `provider_proxy`, the runner creates a private internal Docker network
with no route to the internet, a second network with internet access, and a
small proxy container attached to both. The job joins only the internal
network and gets `HTTPS_PROXY` pointing at the proxy on port 3128. The proxy
allows `CONNECT` to port 443 of these hosts and refuses everything else:

| Provider | Allowed hosts |
| --- | --- |
| `claude` | `api.anthropic.com`, `platform.claude.com`, `console.anthropic.com`, `claude.ai` |
| `codex` | `api.openai.com`, `chatgpt.com`, `ab.chatgpt.com`, `auth.openai.com` |

Package registries, `github.com` and telemetry hosts are blocked, so the
dependency install runs `--offline` as with `none`. The job network has no
internet DNS, so a tool that ignores `HTTPS_PROXY` fails. The runner creates
the proxy at start and checks it; `meltora-runner doctor --config` reports the
result as `job-network-proxy`. When the check passes, the runner tells the
control plane that its job network is verified. When the runner stops, it
removes the proxy container, its probe and both networks. If the proxy is not
healthy when a job starts, the job fails with "the runner's provider proxy is
not running, so the agent cannot reach its provider; restart the runner with:
sudo systemctl restart meltora-runner".

Prompt-only work-intake consultation still requires `restricted`; see
`work_intake_proposal`.

Claude work intake signs in with the runner's long-lived Claude login, the one
`configure --sign-in` saves. With that login, the runner copies only the
`claudeAiOauth` login into a new job home for each run. Nothing else from the
Claude config directory is copied: no `.claude.json`, settings, CLAUDE.md,
plugins, skills or memory. Every intake job home, with or without that login,
is mounted at `/home/runner` and removed when the run ends; nothing in it is
written back to the host, and no login sync runs for it. Work intake
does not use a refreshing Claude login or an API key, even when one is
configured; on such a runner Claude work intake cannot sign in (see
`provider_environment` below), and `doctor` reports the `claude-work-intake`
row as Warn with the sign-in command.
The restricted egress policy must allow `api.anthropic.com` for the call to
reach Claude.

### Provider environment

`provider_environment` sets extra environment variables for the agent process of
one provider, for example to run Claude Code under a specific account:

```yaml
provider: claude
provider_environment:
  claude:
    CLAUDE_CONFIG_DIR: ~/.claude-xogito
```

Keys are `codex`, `claude` or `opencode`. Variable names must match
`^[A-Z][A-Z0-9_]{0,63}$`. The runner rejects `PATH`, `HOME`, `USER`, `LOGNAME`,
`SHELL`, `TMPDIR`, any `GIT_*`, `SSH_*` or `PLATFORM_*` name, the source-host
tokens `GH_TOKEN`, `GITHUB_TOKEN`, `GITLAB_TOKEN` and `BITBUCKET_TOKEN`, and the
variables it sets itself (`CLAUDE_CODE_SUBPROCESS_ENV_SCRUB`,
`OPENCODE_CONFIG_CONTENT`, `OPENCODE_CONFIG_DIR`, `OPENCODE_DISABLE_*`). Values
must be non-empty and must not contain NUL or line breaks. A leading `~/` is
expanded to the runner user's home directory when the configuration is loaded.
Values are visible to the agent and every tool it runs, so do not put secrets
in `provider_environment`.

The variables are applied only to agent sessions (planning, build and review
continuation) started with `isolation: direct`, under the direct, herdr or tmux
supervisor. They are never applied to Git, required checks, preview observation,
source publication or other runner processes. They are not passed into
`isolation: docker` containers or to prompt-only work-intake consultation,
which always runs in Docker. Under Docker the job home receives copies of the
provider credentials instead. For Claude Code, a configured `CLAUDE_CONFIG_DIR`
selects the copy source: `<CLAUDE_CONFIG_DIR>/.credentials.json` and
`<CLAUDE_CONFIG_DIR>/.claude.json` are copied to the job home's
`.claude/.credentials.json` and `.claude.json`, so provider jobs run as the
same account that capability detection reports as signed in. Claude work
intake uses the copied login only when it is a long-lived login that has not
ended and carries `user:inference`; its job home then receives only
`.claude/.credentials.json`, without `.claude.json` (see `job_network` above).
For any other login (a refreshing login, an ended or scope-less long-lived
login, or a macOS Keychain login), intake prepares the same job home as a
provider job, with the copied login and `.claude.json` when present, but runs
Claude with `--bare`, which never reads the copied login, so intake cannot sign
in. When that preparation fails, as it would for a provider job, intake fails
before it starts. The container still uses `HOME=/home/runner` and does not receive
`CLAUDE_CONFIG_DIR`. When `CLAUDE_CONFIG_DIR` is set but its `.credentials.json`
is missing, not a private regular file, or a symlink, the job fails before the
agent starts with an error naming the directory; the runner never falls back to
`~/.claude` or the macOS Keychain. Without `CLAUDE_CONFIG_DIR`, Claude jobs copy
`~/.claude/.credentials.json` and `~/.claude.json` (Keychain fallback on macOS).
From every source, the job's `.credentials.json` holds only the
`claudeAiOauth` login. Other tokens in the host file, such as the `mcpOAuth`
logins of MCP servers and plugins, are never copied into a job. A
`.credentials.json` without `claudeAiOauth` counts as missing.
Under Docker isolation with `job_network: provider_proxy` or `restricted`, a Claude file login stays
fresh across jobs: when a Claude job is running or about to start and the host
access token expires within 15 minutes, the runner refreshes the host login once with
`claude auth login` in a short container from the job image, writes it under
Claude Code's own lock, and hands it on to running jobs within seconds. A job's
own copy is never written back to the host. If Claude Code in a job refreshes
first, the runner logs `event=job_login_rotated`, and the host may need a new
sign-in. `meltora-runner doctor --config` reports this as the `claude-login-sync`
check. The macOS Keychain login and direct isolation are not synced.
Codex and OpenCode always copy their default `auth.json`; `CODEX_HOME` and other
variables are not applied under Docker, and `meltora-runner doctor --config` warns
with their names. The tmux supervisor passes them on its command line and the herdr
supervisor writes them to its private launch script, as it already does for the
runner's own session variables.

When `CLAUDE_CONFIG_DIR` is set, the Claude session settings also deny the agent
read and edit access to that directory, as they do for `~/.claude`. Capability
detection runs the provider `--version` probe with the configured variables, and
checks sign-in in `CLAUDE_CONFIG_DIR` (Claude) or `CODEX_HOME` (Codex) when set.
Variable names and values are not included in the capability manifest, and
version output containing a configured value that is path-like or at least 8
characters long is omitted. `meltora-runner doctor
--config` lists the configured names for each provider and never shows values.

### Supervisor

The supervisor decides where the agent's terminal lives, so a person can watch
a job live. It does not change isolation: under `isolation: docker` the job
still runs in its container, and the terminal only runs the Docker client.

```yaml
supervisor: auto
```

- `auto` (the default) uses herdr when its socket exists, then tmux when `tmux`
  is on `PATH`, then `direct`.
- `herdr` runs each job in a herdr pane. If the herdr socket is missing, the
  runner does not start: `herdr supervisor configured but its Unix socket is
  unavailable`.
- `tmux` runs each job in a tmux session. If `tmux` is not on `PATH`, the
  runner does not start: `tmux supervisor configured but tmux is unavailable`.
- `direct` runs the agent as a child process of the runner, with no terminal
  to watch.

The runner finds the herdr socket through `HERDR_SOCKET_PATH`. Without it, the
socket is `~/.config/herdr/herdr.sock` in the runner user's home. The runner
chooses the supervisor when it starts, so a change needs a restart.

herdr and tmux are refused in API-key mode: a configuration with
`provider_api_keys` and `supervisor: herdr` or `tmux` does not load, and under
`auto` a job that needs the API key fails when herdr or tmux was chosen. The key
must never appear in a command line or a script.

With `isolation: direct` under herdr, the agent runs inside the herdr server's
process tree, not inside the runner's own process. On a packaged install that
is `meltora-runner-herdr.service`, not `meltora-runner.service`.

**Warning:** whoever can open the herdr socket can type into a job's terminal,
not only watch it. That is the same as running commands as the runner user,
which can start Docker containers.

#### Watching jobs on a packaged install

`sudo meltora-runner configure` asks `Watch jobs live with herdr? [y/N]` on a
terminal. The default is no. `--non-interactive`, `--no-herdr` and
`--supervisor` skip the question. On yes it:

1. finds `herdr` on the `PATH` that sudo uses (it never downloads herdr) and
   refuses a binary, or a folder above it, that root does not own or that a
   group or everyone can write. It also refuses a binary under `/home`,
   `/root` or `/run/user`, because the service cannot see those folders;
2. creates the `meltora-runner-viewers` group if it is missing;
3. writes `/etc/systemd/system/meltora-runner-herdr.service`, which runs
   `herdr server` as `meltora-runner` with the group `meltora-runner-viewers`
   and the supplementary group `meltora-runner` (so a job's terminal can
   enter the job folder after it is handed to the container user),
   the drop-in `/etc/systemd/system/meltora-runner.service.d/herdr.conf`,
   which points the runner at the socket, and the herdr settings file
   `/etc/meltora-runner-herdr.toml`;
4. runs `systemctl daemon-reload` and `systemctl enable --now
   meltora-runner-herdr.service`;
5. saves `supervisor: herdr` in `runner.local.yaml`.

If a file cannot be written or the service does not start, configure disables
the service, removes the three files and stops. The supervisor is not saved.
The group stays.

herdr makes two sockets: `/run/meltora-runner-herdr/herdr.sock` and
`herdr-client.sock` beside it. herdr names the second after the first and
ignores `HERDR_CLIENT_SOCKET_PATH`. It creates both with mode 0600, whatever
the umask. The service counts as started only once both sockets exist and
herdr has set them to 0600; it then sets them to 0660. If herdr exits first, or the sockets do not appear within
about 10 seconds, the start fails. So the sockets belong to `meltora-runner`
and the group `meltora-runner-viewers`, with mode 0660, in a folder with mode
0770. Restart the runner afterwards with
`sudo systemctl restart meltora-runner.service`.

At boot the runner starts after the herdr service has started, so its sockets
already exist when the runner chooses a supervisor. If the herdr service fails
to start, the runner still starts: under `auto` it then uses tmux or `direct`
until its next restart, and under `herdr` it stops with the error above.

The settings file turns off herdr's update check and its agent-manifest
download, so the service makes no network requests of its own. Without it,
herdr checks herdr.dev for a newer version and fetches agent detection
manifests when it starts. It never installs an update by itself.

Let a person watch jobs, then have them sign in again:

```sh
sudo usermod -aG meltora-runner-viewers <user>
```

They attach with the classic herdr client:

```sh
HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock herdr
```

herdr-app is not supported: it shows herdr-core terminals and has no option to
attach to another herdr socket.

Once herdr is set up, `configure` does not ask again. `sudo meltora-runner
configure --remove-herdr` stops and disables the service, removes the unit,
the drop-in and the settings file, and sets the supervisor back to `auto`. It
keeps the `meltora-runner-viewers` group, because the group may still hold
people; remove it with `sudo groupdel meltora-runner-viewers` when nobody needs
it. `--remove-herdr` cannot be combined with a `--state-dir` other than the
packaged one; it then stops and changes nothing.

`meltora-runner doctor` reports `herdr-service`, `herdr-socket` and
`herdr-viewers-group` when the service is installed or the supervisor is
`herdr`, and `herdr-client-socket` when the service is installed. A socket row
fails when that socket is not open to the `meltora-runner-viewers` group for
reading and writing, or belongs to another group, because viewers then cannot
attach. A `herdr-api-key` warning appears
when the runner uses a provider API key while its supervisor resolves to herdr.

### Configuration from the Project runner setup guide

The app's Project runner setup guide can prepare a local `runner-config.json`;
the same strict loader accepts JSON as well as YAML. Supply the enrolled identity's
existing state directory, an approved digest-pinned image and each exact repository
clone URL. Before the first Project configuration, the guide supports repository
discovery without adding Pack trust. Once configured, it binds the recorded runtime
and asks you to acknowledge the exact current signed Pack key.

Save the file with owner-only permissions (`chmod 600 ./runner-config.json`) and
run the displayed diagnostics under the runner service account. The starter keeps
job networking disabled. Live provider execution needs separately provisioned,
operator-approved restricted egress and local credentials. Review and merge these
settings into an existing production configuration; the starter is not a complete
replacement for configured checks, publication credentials or preview controllers.

Full configuration diagnostics fail when the enrolled identity or selected runtime
executable is missing. They report repository registrations and trusted Pack-key
counts without running the provider or inspecting its credentials. These counts
do not prove repository access, provider sign-in, Pack execution, current app
authorization or runtime availability inside the job image. Zero registrations
or trust keys produce warnings, allowing initial discovery setup to be diagnosed.

## Configuration fetched from the dashboard

Instead of writing `config.yaml` by hand, an enrolled runner can fetch its
configuration from the control plane over its mTLS identity:

```sh
meltora-runner enroll --url https://control-plane.example.com
meltora-runner configure
meltora-runner start
```

After a successful exchange, `enroll` asks the control plane for its gateway
address (`GET <url>/v1/runners/discovery`, public and secret-free, with the same
HTTPS, no-redirect and size rules as the exchange) and saves it in
`<state-dir>/gateway-url` (mode 0600). `configure` uses that address unless
`--gateway URL` is given; the flag wins and is not written back. If the control
plane does not offer discovery (an older app, or an invalid answer), enrollment
still succeeds and prints "The gateway address was not provided; pass --gateway
URL to meltora-runner configure." A state directory without `gateway-url` (enrolled
before discovery, or completed by enrollment recovery, which never contacts the
server) needs `configure --gateway URL`. Relative `--state-dir` values are
resolved to absolute paths by every command.

Without `--code-file`, `enroll` asks for the enrollment code on the terminal:
paste or type it and press Enter. The terminal is switched to raw mode while
you type, each accepted character shows as `•`, Backspace removes the last
one, and non-ASCII input and escape sequences such as arrow keys are ignored.
After Enter the runner prints `Enrollment code received: ••••…` followed by the
last 4 characters so you can check it is the right code; those 4 characters
stay in the terminal scrollback, but the code never appears on the command
line, in shell history or in the process list. The runner checks that the input
looks like an enrollment code (it starts with `ren1.`) before sending it and
allows 3 attempts. Ctrl-C cancels (exit status 130), and an empty entry or
Ctrl-D on an empty line stops with "No enrollment code was entered."; the
terminal is restored on every exit and nothing is written to the state
directory until a code has been accepted. Without a terminal, pass
`--code-file FILE` or `--code-file -` (stdin), which read the code exactly as
before and apply no format check.

The dashboard owns only `isolation`, `allow_unsafe_direct`, `provider`,
`job_image`, `job_network`, `job_network_name`, `egress_policy_id`,
`job_memory_mb`, `job_cpus`, `job_pids`, `labels`, `repositories` and
`source_publication_installations` (GitHub entries without `token_file`). The
dashboard delivers `job_network_name` and `egress_policy_id` only together with
`job_network: restricted` and Docker isolation; each is 1 to 128 letters,
digits, `.`, `_` or `-` starting with a letter or digit, and the network name
may not be `host`, `bridge`, `none` or `default`. The dashboard can only name a
network: at start the runner still checks that the host administrator created
it with the eligible topology and the labels for the same policy ID, and refuses
to start otherwise. All three network keys need a restart to change. A runner
build older than this support rejects a document carrying either key ("config
contains key ..., which the control plane does not own") and keeps its running
configuration. `egress_policy_verifier_socket` and `work_intake_proposal` stay
host-owned. A delivered `agent_pack_public_keys` map and envelope
`pack_key_fingerprints` map are still accepted for compatibility and ignored;
Agent Pack trust comes only from the platform trusted key set. A delivered
document with any other key is rejected as a whole. The host keeps
`control_plane_url` (the gateway address), `state_dir`, `provider_environment`,
`provider_api_keys`, `provider_binaries`, the direct-isolation acknowledgement, `checks`,
`preview_hosting` and `supervisor` in `<state-dir>/runner.local.yaml`. `configure
--supervisor auto|herdr|tmux|direct` sets the supervisor; without the flag,
`configure` keeps the saved one, and a missing key means `auto` (see
[Supervisor](#supervisor)). The last valid delivered document is cached in
`<state-dir>/runner.remote.json`. Both files are written with mode 0600 only after
the merged configuration passes the same validation as `config.yaml`.

`configure` shows the runner ID, isolation, provider, job image, the job network
(`none`, `provider_proxy` with the hosts a job can reach, or the restricted Docker network and egress policy ID that `start`
checks against the network labels), repository counts, then asks only for local values: the provider environment variable for
the selected provider (`CLAUDE_CONFIG_DIR` for Claude Code, `CODEX_HOME` for
Codex), an optional provider binary path, and, when the dashboard selected direct
isolation, a typed `direct` confirmation. Without a terminal, pass
`--non-interactive` with `--provider-env NAME=VALUE`, `--provider-binary PATH`
and `--acknowledge-direct` as needed. If the dashboard has
not saved the runner's configuration yet, `configure` waits up to two minutes.
The direct-isolation acknowledgement is stored only while the dashboard delivers
direct isolation: as soon as `configure`, `start` or `doctor` receives a Docker
document it is withdrawn, so a later switch back to direct needs a new
confirmation.

When a value was saved earlier, Enter keeps it and a single `-` clears it: a
cleared binary path means the provider is found on `PATH`, and a cleared
environment entry is removed. Any other answer replaces the value. The binary
prompt shows the saved path and says when it is not an executable file; the
environment prompt only says whether a value is set and never prints it.
`--provider-binary` and `--provider-env` still override without a prompt.

Preview hosting is a host decision, so the dashboard cannot turn it on.
`configure --preview-hosting on` sets `preview_hosting.enabled: true` in
`runner.local.yaml` and keeps any limits already saved there
(`max_concurrent`, `memory_budget_mb`, `lease_max_seconds`,
`phase_timeout_seconds`, `max_extension_seconds`, `teardown_timeout_seconds`,
with the same meaning and bounds as in `config.yaml`); `--preview-hosting off`
removes the block. Without the flag, `configure` keeps the saved setting. A
missing block means preview hosting is off. Invalid limits, an unknown key, or
preview hosting together with direct isolation make `configure` save nothing
and make `start` and `doctor` refuse the configuration. `configure` prints
`Preview hosting: on` or `off`, `meltora-runner status` shows the setting and why it
is off, and `doctor` reports it as the `preview-hosting` check. Changing it needs
a restart. With preview hosting on, the runner also lets the app stop and start
a hosted preview; there is no separate key for it (see
[operations.md](operations.md#hosted-preview-stop-and-start)). The run state
check after a host reboot or a Docker restart also comes with preview hosting.
It runs at start and every 5 minutes, a fixed interval, and 0.5.6 adds no
configuration key for it (see
[operations.md](operations.md#after-a-reboot-or-a-docker-restart)).

Preview blueprint drafts are also a host decision. Add

```yaml
preview_blueprint_draft:
  enabled: true
```

to `runner.local.yaml` (or to `config.yaml` for a runner configured without the
dashboard) to let the runner read a fixed list of setup files (`package.json`,
lockfiles, Dockerfile, compose files, `.env.example` and similar) from a
configured repository branch and return a draft blueprint. Nothing from the
repository is run, no working tree is written, and env values are never copied:
only key names are returned. A missing block means off. `configure` keeps the
saved block; there is no flag for it yet. The runner advertises
`preview_blueprint_draft_v1` only when the option is on and the agent
configuration scan is available (Git present, a supported OS and at least one
repository). Changing it needs a restart.

### Assistant browser

The assistant browser lets the app's assistant open a disposable Chromium on
this runner, look at a preview and act on it (open a path, read the page, click,
type, select, wait, take a screenshot, read console and network errors, and
sign in with a test account). It is a host decision and off by default. Add

```yaml
assistant_browser:
  enabled: true
  chromium_path: /usr/bin/chromium
  max_sessions: 1
```

to `runner.local.yaml` (or to `config.yaml` for a runner configured without the
dashboard). `configure` keeps the saved block; there is no flag for it.

- `chromium_path` is required when the browser is enabled. It must be a clean
  absolute path to a regular, executable Chromium or Google Chrome binary that
  the runner user neither owns nor can write. Every directory on the way to the
  binary, including the directories that symbolic links on the path pass
  through and the directory of the final target, must also be neither owned
  nor writable by the runner user, so the runner cannot swap the file. A
  binary from a system package qualifies; a binary or wrapper script in the
  runner's home, state or temporary directory does not.
- `max_sessions` is how many browser sessions may run at once, 1 to 4. It
  defaults to 1.
- The browser runs on Linux only.

The runner offers the browser to the app (the `assistant_browser_*` fields of
the capability manifest) only after a probe succeeds: it launches Chromium with
the sandbox on, reads its version and closes it. The probe runs when the daemon
starts and again after every configuration reload. If it fails, the runner logs
the step that failed, does not offer the browser, and refuses an open with
`unsupported_command`. `doctor` runs the same probe as the `assistant-browser`
check. Changing the block itself needs a restart.

The browser reaches only public addresses. A preview whose host resolves to a
loopback, private, link-local, shared, multicast or other non-public address is
refused, and there is no option to allow one. A local development edge that
resolves to `127.0.0.1` or a LAN address therefore cannot be opened. See
[security.md](security.md#assistant-browser) for the isolation and secret
handling.

### Local checks

Check commands stay on the host. The dashboard cannot define, replace or remove
them: a delivered document with a `checks` key is rejected as a whole. With a
dashboard configuration, define checks in `<state-dir>/runner.local.yaml` with
the same keys as in `config.yaml` (`command`, `args`, `timeout_seconds`,
`repository_id`, `install`, `image`). A `config.yaml` in the state directory is not read
in this mode: `start` and `doctor --state-dir` warn that it is ignored, also when
the configuration then fails to load, and name its checks when
`runner.local.yaml` defines none. For example, append:

```yaml
checks:
  go-test:
    command: go
    args: [test, ./...]
    timeout_seconds: 600
```

Keep the file private (mode 0600). The runner validates these checks exactly as
`config.yaml` does, and an invalid check stops `start`. A check whose
`repository_id` is not in the delivered document (the dashboard dropped or
omitted that repository) is not registered: `start` prints a warning naming the
check and a hot reload logs one, while the rest of the document, including
revoked Agent Packs, trusted keys, labels and repositories, still applies. A
build that requires such a check fails it as "required check is not registered
on this runner". When a later document delivers the repository again, the check
is registered again. `configure` keeps the saved checks. The runner reads
`checks` once at start: after editing them, restart `meltora-runner`; a hot reload
only registers or withholds the checks read at start. A running job keeps the
checks it started with. Checks are named only by ID outside this file: as
`runnable_checks` in a build job's context and as the `check_id` of check
results and install provenance. Commands and arguments are not part of the
capability manifest, the job context, check results or install provenance. Local
checks use the same published check workspace and `install` rules as any other
check. With `isolation: direct` a check runs on the host with the runner's
`PATH`, without the Docker sandbox. With `isolation: docker` it runs inside the
job image, so its command must exist in that image (the default job image has
no Go toolchain), unless the check sets `image`.

### Check images

`checks.<id>.image` names a toolchain image for that check only, pinned by
digest (`name@sha256:<64 lowercase hex>`, a tag before the digest is allowed); a
tag-only, otherwise unpinned or uppercase-hex value stops `start` with "check
<id>: image must be pinned by digest (name@sha256:<64 lowercase hex>)". The
runner never rewrites the value; Docker itself refuses uppercase hex. It is a host decision: the dashboard
document cannot set it (a delivered check, `check_image` or `check_images` key
is rejected), `platform_run_check` refuses an `image` field, and a hot reload
keeps the image read at start. Under Docker both the check's `install` step and
its command run in that image, for iterative `platform_run_check` runs and the
terminal required run alike, with every other container restriction unchanged
(user, read-only root, noexec `/tmp`, home bind, dropped capabilities,
`no-new-privileges`, network, CPU, memory, PID limits and labels). The agent's
provider container and every other runner container keep the job image. A check
without `image` keeps the job image exactly as before.

```yaml
checks:
  go-test:
    command: go
    args: [test, ./...]
    timeout_seconds: 600
    image: <pinned reference printed by build.sh>
```

The runner never pulls a check image: `start` and `doctor` only inspect, and
every container for a check with an image runs with `docker run --pull=never`,
so an image removed after start fails that check instead of being pulled.
Containers for checks without an image, providers and every other runner
container keep their existing argv. Under Docker, `start` inspects every
distinct configured check image on the configured Docker host before it
connects and stops with "check <id>: image <ref> is not present on the runner's
Docker host; pull or build it before starting" when one is missing. When the
reference does not resolve but a local image has that digest as its ID (a
locally built image on the classic image store, or a wrong image name), it
stops with "check <id>: image <ref> does not resolve on the runner's Docker
host, but a local image has that digest as its ID; on the classic image store
use the repository digest printed by build.sh --push, or correct the image
name". The runner never runs a check by the bare image ID. `doctor` reports a
`check-images` row: OK with each check ID and short (lowercase) digest, FAIL
for each missing image and for each image that "does not resolve by digest; a
local image has that digest as its ID", SKIP under direct isolation or when no
check declares an image. Under `isolation: direct` the image is unused and `start` logs a warning
naming only the check ID; the check runs on the host.

`packaging/check-image-go` is the reference Go check image (`golang:1.27.3-bookworm`
pinned by digest, user `runner` uid and gid 10001, no setuid or setgid files,
`GOTOOLCHAIN=local`, `GOPATH=/home/runner/go`, `GOTMPDIR=/home/runner` because
`/tmp` is noexec, `GOFLAGS=-modcacherw`). Build it on the runner's Docker host
and copy the printed pinned reference into `runner.local.yaml`:

```sh
DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock sh packaging/check-image-go/build.sh meltora-runner-check-go:v1
```

`build.sh IMAGE_TAG [--push]` prints a `pinned reference` line only after
`docker image inspect` proves that the reference resolves to the image it just
built on that Docker host. How a locally built image can be named by digest
depends on the host's image store:

- Containerd image store (the rootless Docker default, `docker info` shows
  `driver-type io.containerd.snapshotter.v1`): the image ID is the manifest
  digest, so `IMAGE_TAG@<image ID>` resolves and is printed.
- Classic image store (`overlay2` graph driver): the image ID is the config
  digest, and a locally built image has no repository digest, so
  `IMAGE_TAG@<image ID>` does not resolve. Without `--push` the script keeps the
  built, tagged image, prints its `local image ID`, prints no pinned reference
  and exits 1 with "this Docker host's image store does not resolve a locally
  built image by digest (classic image store); rerun with --push ...".

With `--push` the script pushes `IMAGE_TAG` to its registry, takes the first
`RepoDigests` entry for that repository, requires lowercase hex and requires it
to resolve to the built image ID, and prints it as the pinned reference. It
works the same on both stores. The script never pulls, and pushes only with
`--push`; registry credentials are the operator's existing `docker login`.

Module dependencies are not downloaded at check time (the network stays as
configured, `none` by default), so a Go check passes only for modules whose
dependencies are vendored or that need none.

### Fetching and caching

`start` and `doctor --state-dir DIR` fetch the latest document every time. Only
after a network failure or a 5xx answer does `start` fall back to the cached
document, with a warning; an authentication, revocation, not-ready or conflict
answer always stops it. A runner certificate that has expired or is not yet
valid also stops it before any request, because the gateway closes such a
connection without saying why. `start --config FILE` keeps working unchanged and
cannot be combined with `--state-dir`.
