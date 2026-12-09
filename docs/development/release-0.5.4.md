# Release 0.5.4: preview blueprint drafts and the assistant browser

> **Superseded by [release-0.5.6.md](release-0.5.6.md). Never tagged or released.** By master decision D-01a (9 December 2026) 0.5.4 was not tagged; its work ships in v0.5.6. This record is kept as the evidence of the 0.5.4 work. For compatibility, install order and known issues, read the 0.5.6 record.

Minor release after v0.5.3. Ticket: RUNNER-16R. Contract and evidence: [runner-16r.md](runner-16r.md). App side: `docs/development/preview-blueprint-draft.md` and `docs/development/org-assistants-runner-browser.md` in the app repository.

## Compatibility

- **Control plane:** both features are new protocol additions that the app already understands (`preview_blueprint_draft_v1`, and the `assistant_browser_*` manifest fields, commands and events of runner protocol v1). A runner that does not advertise them is never sent the new commands. No existing command or event changes.
- **Configuration:** two new blocks in `runner.local.yaml`, both off by default: `preview_blueprint_draft: { enabled }` and `assistant_browser: { enabled, chromium_path, max_sessions }`. A runner older than 0.5.4 refuses a `runner.local.yaml` that contains either block as an unknown key, so remove the blocks before a downgrade.
- **No state migration.** With the assistant browser on, the runner creates `<state-dir>/assistant-browser/` (mode `0700`) for per-session profiles and removes leftovers at start.
- **Platform:** the assistant browser runs on Linux only and needs a Chromium or Google Chrome binary installed by the operator. The binary must be neither owned nor writable by the runner user, and no directory on the way to it (through any symbolic links) may be owned or writable by the runner user; a system package qualifies. Preview blueprint drafts run wherever the agent configuration scan runs.

## Release notes

### Preview blueprint drafts

- On the app's request the runner reads a fixed list of setup files (`package.json`, lockfiles, Dockerfile, compose files, `.env.example` and similar) from a configured repository branch and returns a suggested preview blueprint with findings.
- Only `git` runs: a bare, depth-1 clone with fixed options, then `ls-tree` and `cat-file`. Hooks, filters, submodules and LFS never run, and no working tree is written.
- A read is bounded to 200 files, 4 MiB and 30 seconds and returns no partial draft. Env values are never copied; only key names are kept.

### The assistant browser

- The app's assistant can open a disposable Chromium on a preview, then open paths, read accessibility snapshots, click, type, select, wait for text, an element or a load state, take screenshots, read console output and network errors, and sign in with a test account.
- Each session runs one sandboxed Chromium process with its own fresh profile, deleted when the session ends. Downloads, permissions, dialogs and popups are refused or dismissed.
- Requests are checked in the browser (preview origin and allowed subresource hosts only) and pass through a loopback proxy that accepts only allowed hosts on port 443 and refuses any host that resolves to a non-public address.
- `sign_in` fills only a checked password input (and an optional username input) on the preview origin. The access token and the credential are masked in every text the runner reports, and the credential is never logged or stored.
- The runner offers the browser only after a sandboxed probe launch succeeds at start and after each configuration reload. `doctor` runs the same probe as the `assistant-browser` check.

### Preview address policy

- The preview gateway and the preview image registry check now also refuse IPv4-compatible and IPv4-translated addresses that embed a non-public IPv4 address, site-local `fec0::/10` addresses and zoned IPv4-mapped addresses. NAT64 (`64:ff9b::/96`) and 6to4 (`2002::/16`) addresses stay refused. IPv4-compatible and IPv4-translated addresses that embed a public IPv4 address, such as `::8.8.8.8`, are still accepted.
- An address is allowed only if both the previous preview policy and the assistant browser proxy policy accept it (`netclass.PublicForPreview`). The assistant browser proxy keeps its own policy.

### Tests

- A real-Chromium suite (`MELTORA_RUNNER_REAL_CHROMIUM=<binary>`) runs against local `httptest` TLS servers only: isolation and network policy, every action kind, and a sign-in on a local login page that reflects the credential into the title, URL path and query, console output, a failing fetch and an input value. No event or debug log line carries the credential in any encoding. Run on Google Chrome 153.0.8010.36.
- Sentinel tests check the journal database and its write-ahead log, debug logs and a support bundle for the token and credential, and a forced panic in an action for its panic value. The real-Chromium daemon sentinel also needs `-tags meltora_realchromium`, which compiles a test-only network and certificate-pin seam; see [TESTING.md](../TESTING.md#gated-real-chromium-tests). Release builds never carry that tag, and a test fails if a release or packaging path passes it.

## Operator guidance

- Leave both blocks off unless you use the features. To try the assistant browser, follow [operations.md](../operations.md#assistant-browser): install Chromium from a system package, add the block, run `doctor`, restart.
- The assistant browser cannot open a preview whose host resolves to a loopback or private address. A local development edge (for example one that resolves to `127.0.0.1` or a LAN address) is refused; use a preview edge with a public address.
- Keep `max_sessions` at 1 on small hosts. Each session is a full Chromium process.

## Known issues

- Requests that only the loopback proxy refuses are logged by session id but are not reported to the app as network errors.
- On a hung page, an action's `action_timeout` result arrives about 2 seconds after the deadline.
- After a click or submit the runner waits 500 ms for a navigation; a navigation that starts later is not awaited.
- Element refs wrap to `e1` after `e999999`.
- Screenshots are images and are not masked: a page that prints a credential as visible text shows it in a screenshot.
- Go may keep copies of the decoded credential made by `encoding/json` until garbage collection.
- The assistant browser is Linux only.
