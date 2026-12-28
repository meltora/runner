# Release 0.7.4: the credential mirror check no longer refuses the runner's own Git options

Patch release after v0.7.3 (`cbe2f39`). v0.7.3 could not do an authenticated fetch into an existing repository mirror and could not do an authenticated push. Both were refused before Git ran.

Previous record: [release-0.7.3.md](release-0.7.3.md). The ticket was handed off by the master (Argon) on 28 December 2026.

## What happened

On 28 December 2026, a v0.7.3 runner failed workspace preparation while registering a repository:

```
credential fetch refused: mirror Git config sets gc.auto
```

The mirror's config file did not set `gc.auto`. `git config --list --show-scope` on that mirror showed `gc.auto` and `maintenance.auto` with scope `command` and every other key with scope `local`.

Cause, read in the v0.7.3 code:

- `0e665eb` made `runGitProcess` (`internal/repo/repo.go`) put `-c gc.auto=0 -c maintenance.auto=false` in front of every git command.
- `checkCredentialMirrorConfig` lists the mirror's config with `git config -z --name-only --list` through that same function.
- `git config --list` includes values passed with `-c`. Neither key is in the credential config allowlist, so the check refused the runner's own options.
- Both callers use the check:
  - `remoteFetch` before a credentialed fetch into an existing mirror (`Register`, `fetchObservedCommit`).
  - `pushCommitWithCredential` before every credentialed push.
- Fetches and pushes without a credential, and the first clone of a mirror, did not run the check and were not affected.

## Why a patch release

One fix in `internal/repo/repo.go`. No protocol, configuration, journal schema or job image change.

## Compatibility

- **Minimum app:** unchanged from v0.6.0, commit `19aad8255`.
- **Job image:** no change to `packaging/job-image`.
- **Existing mirrors:** nothing to repair. The options were never written into a mirror's config file.
- **Going back to v0.7.3:** authenticated fetches into existing mirrors and authenticated pushes fail again.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.7.4`.

- `runGitProcess` now calls `runGitCommand`, which takes the leading Git options as a parameter. `runGitProcess` passes the no-auto-maintenance options exactly as before.
- `checkCredentialMirrorConfig` runs `git config -z --name-only --list` through `runGitCommand` with no options, so the listing holds only what the mirror's configuration sets. This is the command v0.7.2 ran.
- The allowlist is unchanged. `gc.auto` and `maintenance.auto` are not allowed, so a mirror whose config file sets them is still refused.
- No `--local` or scope filter was added. The listing still follows `include.path` and `includeIf`, and the `config.worktree` check before it is unchanged.
- Mirror gc under the lock and the single clone retry from v0.7.3 are unchanged. Every other runner git command, including the credentialed fetch and push themselves, still passes the no-auto-maintenance options.
- This record, the `## v0.7.4` CHANGELOG entry and version `0.7.4`.

### Other places checked

Every place that reads or lists Git config, or compares Git arguments or output, was checked for the same mistake:

| Place | Result |
| --- | --- |
| `internal/repo/preview_commit.go`: `config --get-all remote.origin.fetch` | reads one named key; command-line options for other keys are not in its output; not affected |
| `internal/repo/preview_commit.go`: `config --add remote.origin.fetch` | writes the mirror's config file; `-c` values are never written; not affected |
| `internal/repo/preview_commit.go`: `HasCommit` and `ImportPreviewCommit` compare `rev-parse` output with a SHA | output does not depend on the options; not affected |
| `internal/repo/scan_snapshot.go` | own `exec` with its own fixed options, without the no-auto-maintenance options; no config listing; not affected |
| `internal/repo/trusted_repository.go` | only the clone from the mirror; no config read; not affected |
| `internal/repo/credential_read.go`: credentialed fetch | the options are passed on purpose; no config listing; not affected |
| `internal/repo/repo.go`: `credentialPushCommand` | own `exec` without the options; not affected |
| `internal/repo/repo.go`: `Register` compares `remote get-url origin` with the URL | output does not depend on the options; not affected |
| `internal/daemon/trusted_result_repository.go` | own `exec`; config writes only; not affected |
| `internal/daemon/agent_result_submodule.go`: `config --blob ... --get-regexp` | own `git` runner without the options, and reads a blob, not the repository config; not affected |
| `internal/daemon/worktree_fingerprint.go`, `internal/daemon/job_control.go` | own `exec` without the options; not affected |
| `internal/daemon/job.go`, `internal/daemon/repository_rejected_items.go` via `Manager.Git` | `checkout`, `ls-files`; output does not depend on the options; not affected |

The credential config check was the only place broken.

## Checks run

On 28 December 2026 on `fix/credential-config-check`. By the master's instruction no test suite was run.

| Check | Result |
| --- | --- |
| `gofmt -l .` | empty |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `sh scripts/check.sh format vet names` | pass |
| `prepare-release.sh v0.7.4 false preflight` | pass |
| Throwaway Go program against the real `repo` package, see below | old code refuses, new code passes the check and still refuses tampered mirrors |
| Tests, GoReleaser, registry push | not run; left to the master's release run |

The throwaway Go program (not committed) ran with git 2.43.0. It built each mirror with `git clone --mirror` of a small public GitHub repository into a scratch runner root in `/tmp`, at the path the runner uses. It then called `RegisterWithCredential` (credentialed fetch into an existing mirror) or `ImportAndPushBundle` (bundle import and credentialed push) with a dummy username and token. The push target was the same public repository, so the dummy token was rejected by the server.

On v0.7.3:

```
[clean mirror: credentialed fetch into existing mirror] error: credential fetch refused: mirror Git config sets gc.auto
[clean mirror: credentialed push] error: credential push refused: mirror Git config sets gc.auto
[clean mirror, origin needs auth: credentialed fetch] error: credential fetch refused: mirror Git config sets gc.auto
```

On this release:

```
[clean mirror: credentialed fetch into existing mirror] OK: no error
[clean mirror: credentialed push] error: git push ...: exit status 128: remote: Invalid username or token. ... fatal: Authentication failed ...
[clean mirror, origin needs auth: credentialed fetch] error: repository access denied: git fetch: exit status 128: remote: Invalid username or token. ... fatal: Authentication failed ...
[config file sets gc.auto] error: credential fetch refused: mirror Git config sets gc.auto
[config file sets maintenance.auto] error: credential push refused: mirror Git config sets maintenance.auto
[config file sets credential.helper] error: credential fetch refused: mirror Git config sets credential.helper
[include.path pulls in core.sshCommand] error: credential fetch refused: mirror Git config sets include.path
[includeIf pulls in gc.auto] error: credential push refused: mirror Git config sets includeif.<subsection>.path
[config.worktree file present] error: credential fetch refused: mirror has a worktree Git config
```

- The public repository does not ask for credentials, so that fetch succeeds. The "origin needs auth" case points an existing mirror at a repository that does not exist, so the server asks for credentials, the askpass helper hands over the dummy token and the server rejects it. Both fetches and the push got past the config check.
- The tampered mirrors are refused by the same check as in v0.7.3.

## Live results

Not yet run. After the upgrade:

1. `journalctl -u meltora-runner` shows the runner connected with version 0.7.4.
2. A ticket on a repository with an access token passes workspace preparation and its push.

## Unverified

- No Go test suite was run on this branch.
- The program called the `repo` package directly; it did not run the runner binary or the daemon.
- No authenticated fetch or push succeeded with a working credential; success is shown only as getting past the check to the server's authentication.
- The `include.path` and `includeIf` cases are refused on the include key itself, so a key reached only through an include was not shown on its own.
