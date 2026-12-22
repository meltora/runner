# Release 0.6.2: no second preview for sandbox placeholder files

Patch release after v0.6.1 (`7f4007a`). It stops the agent sandbox's empty placeholder files from making the preview commit and the final commit of the same work differ, which forced a second preview at the end of a build.

Tickets and evidence:

| Origin | Ticket and contract | Earlier release record |
| --- | --- | --- |
| 0.6.2 | Preview self-replace on host `ubuntu-kranj`, run `wfr_b78f0a5c926f05d120982dfd6cce9f4d`, handed off by the master (Argon) on 22 December 2026 | [release-0.6.1.md](release-0.6.1.md) |

## Incident

On 22 December 2026, run `wfr_b78f0a5c926f05d120982dfd6cce9f4d` (attempt `8e2d9c4f-e890-46d4-b0ad-ade9b6d01c15`) on runner 0.6.1:

- The preview was deployed from commits `9c60afbf` (runner repository) and `60297c97` (app repository).
- The final commits were `7f4007ad` and `aad38d1d`. The final commit set differed, so the runner tried a final preview redeploy.
- The host's `memory_budget_mb` was 8192 and the blueprint needed 8192, so the live preview left no room. The runner logged `final preview evidence skipped: final commit set was not deployed ... code=capacity_exhausted`.

## Confirmed cause

The code changes in both commit sets were identical. The preview commits also contained only empty files that the agent never wrote: 13 in the runner repository and 18 in the app repository, such as `.mcp.json`, `.bashrc`, `.gitconfig`, `.vscode` and `.claude/commands`.

The Claude Code sandbox bind-mounts `/dev/null` over write-protected paths that do not exist yet, so each such path shows up in the checkout as an empty file while the agent session runs. The preview commit is taken during the session and captured those files. The final commit is taken after the session and did not. Both commits are built deterministically (fixed message, identity and date), so the same work would have produced the same SHA without those files.

## Fix

A path is left out of an agent result commit only when all three hold:

- it matches the fixed placeholder list below: a root-only name at the repository root, or a per-directory name in any directory of the checkout (`.mcp.json`, `sub/.mcp.json`, `sub/deep/.claude/hooks`, …);
- it is an empty regular file in the checkout;
- it is absent from the start commit.

A file with content, or one the start commit already tracks, is committed as before. Matching paths are noted while the checkout is copied and checked against the start commit with one `git cat-file --batch-check` call per snapshot, so a large repository pays one git call, not one per directory. The rule sits in the shared snapshot step, so the preview evidence, the final build result, the agent check and the pause checkpoint all apply it. No other code path builds a commit from the job's working tree.

The runner logs the left-out paths at info level (`agent sandbox placeholders left out of the result`, paths only). It logs a warning (`agent result commits empty untracked root files that are not known sandbox placeholders`) when a result commits an empty file at the repository root that is untracked and not on the list, so a new placeholder from a later Claude version is noticed.

### Placeholder list

- **Root only** (the sandbox runtime's dotfiles): `.bash_profile`, `.bashrc`, `.gitconfig`, `.gitmodules`, `.idea`, `.profile`, `.ripgreprc`, `.vscode`, `.zprofile`, `.zshrc`.
- **Any directory** (Claude Code's per-directory names): `.mcp.json`, `.claude/agents`, `.claude/commands`, `.claude/hooks`, `.claude/launch.json`, `.claude/loop.md`, `.claude/output-styles`, `.claude/routines`, `.claude/scheduled_tasks.json`, `.claude/settings.json`, `.claude/settings.local.json`, `.claude/skills`, `.claude/workflows`.

How it was obtained:

1. **Every runner commit on this host.** Every empty blob added by a `meltora-runner` commit in the three preview mirrors is one of these 23 root paths, and no nested path appears.
2. **The Claude CLI in the job image.** The current job image is `ghcr.io/meltora/runner-job@sha256:1006648a9cd601f6fa17cd973a32c9beba70e21a0a5cdb6ccc6ba2b21139f284`. It ships Claude Code 2.1.326 (`claude --version` in a throwaway `--network none` container; binary sha256 `b6b3647d981130dc44fc670846ae97b6cde531ffb667cf9c4d17cfcafb38cb37`), the same version `packaging/job-image/package.json` pins. Its bundled source builds the write denials from two lists:
   - the sandbox runtime's mandatory denials against the working directory: `.gitconfig .gitmodules .bashrc .bash_profile .zshrc .zprofile .profile .ripgreprc .mcp.json`, `.vscode .idea .claude/commands .claude/agents`, plus `.git/hooks` and `.git/config`, which never reach a commit because the copy skips `.git`;
   - Claude Code's own denials per project directory: `.mcp.json` and `.claude/{launch.json,workflows,routines,output-styles,scheduled_tasks.json,loop.md,skills,commands,agents,hooks,settings.json,settings.local.json}`.

   Together these are exactly the 23 names above.

   Which directory each list follows:
   - The sandbox runtime resolves its list against `process.cwd()` of the Claude process. A `cd` in the Bash tool only updates Claude's session directory (`setCwd`); it never calls `process.chdir`. The process directory changes only when Claude enters or leaves a git worktree, and then it moves to that worktree's root, which the runner treats as a candidate root of its own. So these dotfiles appear at a root only.
   - Claude Code applies its per-directory list to the session's current directory, which follows the agent's `cd`, and to every parent directory up to the filesystem root, plus the project root and the directories between it and the current directory. So `<subdirectory>/.mcp.json` and `<subdirectory>/.claude/*` can appear when the agent works from a subdirectory. A file is created only where its parent directory already exists.

   A longer list in the same binary (`.zshenv`, `.npmrc`, `.envrc`, `lefthook.yml`, and so on) is used only for permission checks on file edits, not as sandbox mounts.

## Compatibility

- **Minimum app: unchanged from v0.6.0, commit `19aad8255`.**
- **Control plane.** No protocol change. No new envelope, field, feature, failure code or destroy reason.
- **Configuration.** 0.6.2 adds no key.
- **State migration.** No journal schema change.
- **Job image.** Unchanged; Claude Code stays at 2.1.326.
- **Result commits.** A commit from 0.6.2 can differ from the one 0.6.1 would have made for the same work: it lacks the empty placeholder files. A placeholder file the agent filled with content is still committed.
- **Going back to v0.6.1.** Install v0.6.1 again; nothing to undo.
- **Platform.** As in v0.6.0.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.6.2`.

### 0.6.2 (`7f4007a..ac55654`)

- Sandbox placeholder files are left out of agent result commits, with info and warning logs (`6c1c12b`). One test fixture now writes a non-empty `.gitmodules`, because an empty untracked one is a placeholder.
- Claude Code's per-directory placeholders are left out in every directory of the checkout, checked against the start commit in one git call (`ac55654`).
- This record, the `## v0.6.2` CHANGELOG entry and version `0.6.2`.

## Vector pins

Every file in [release-0.6.0.md](release-0.6.0.md#vector-pins) keeps its hash; only files in `internal/daemon` changed between `7f4007a` and `ac55654`.

## Checks run

On 22 December 2026 on `chore/release-0.6.2`. By the master's instruction only build, vet, format and the repository's linters were run; no tests.

| Check | Result |
| --- | --- |
| `go build ./...` | pass |
| `sh scripts/check.sh format vet names` | pass |
| gosec v2.29.0 on `internal/daemon` (at `ac55654`) | no findings |
| Tests, GoReleaser | not run for this preparation; left to the master's release run |

### Equal commits, checked by hand

A throwaway program, built with `go build -overlay` so nothing was written to the repository and deleted afterwards, ran `resolveAgentResult` with use `preview evidence` on scratch repositories. Each start commit holds `app.txt` and `sub/deep/code.txt`, and the change is always `app.txt` one → two. "All placeholders" means the 23 names at the root plus the 13 per-directory names in `sub/` and in `sub/deep/`, all empty.

At `6c1c12b` (root only):

| Checkout | Commit | Tree |
| --- | --- | --- |
| change only | `302948fc` | `app.txt` |
| change and the 23 root placeholders | `302948fc` | `app.txt` |
| change, root placeholders and a non-empty `.mcp.json` | `2a2b4519` | `.mcp.json`, `app.txt` |
| change and an empty untracked `.newplaceholder` | `32a75e84` | `.newplaceholder`, `app.txt`; warning logged |

At `ac55654` (any directory):

| Checkout | Commit | Tree |
| --- | --- | --- |
| change only | `42fee55f` | `app.txt`, `sub/deep/code.txt` |
| change and all placeholders | `42fee55f` | the same; info log lists all 49 paths, including `sub/.mcp.json` |
| change, all placeholders, and `sub/.mcp.json` with content | `0edb60a6` | adds `sub/.mcp.json`; the info log omits it |
| start tracks an empty `sub/.mcp.json`, change only | `d1682a5a` | `app.txt`, `sub/.mcp.json`, `sub/deep/code.txt` |
| start tracks an empty `sub/.mcp.json`, change and all placeholders | `d1682a5a` | the same; `sub/.mcp.json` is kept and is not in the info log |
| change and an empty `sub/.bashrc` | `33904344` | adds `sub/.bashrc`; dotfiles are root only |
| change, an empty `.newplaceholder` and an empty `sub/.nestedempty` | `82c4e51a` | both committed; the warning names only `.newplaceholder` |

## Live results

Not yet run. After the upgrade, on a host with room for one preview:

1. `journalctl -u meltora-runner` shows the runner connected with version 0.6.2.
2. A build that deployed a preview and made no code change afterwards logs `agent sandbox placeholders left out of the result` and does not log `final preview evidence skipped: final commit set was not deployed`.

## Unverified

- Tests were not run, including the changed fixture. Reading the tests that touch the snapshot, the copy and these names found none that writes an empty file at a placeholder path and expects it committed, apart from the `.gitmodules` fixture already changed in `6c1c12b`.
- No live job has run on 0.6.2, and no runner commit on this host has shown a nested placeholder yet; the nested rule rests on the Claude Code 2.1.326 source and the scratch runs.
- That a placeholder appears only where its parent directory already exists is read from the minified source, not observed.
- An empty untracked file in a subdirectory that is not on the list is committed without a warning; the warning stays root only.
- A placeholder path containing a line break is never left out, because the one-call object check reads one path per line.

## Operator guidance

- Upgrade the runner from v0.6.1; no configuration change.

## Known issues and follow-ups

- Every open item of [release-0.6.1.md](release-0.6.1.md#known-issues-and-follow-ups) still applies.
- When a newer Claude Code version is pinned in the job image, check its sandbox denials against the list, and watch for the new warning.
- The case where the final preview still cannot replace a live preview for another reason, and what the app shows then, belongs to the app worker.
