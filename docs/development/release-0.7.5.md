# Release 0.7.5: the assistant browser never sends a password as part of a page address

Patch release after v0.7.4 (`f875129`). In v0.7.4 the assistant browser could send a test account's email and password in a page address when a sign-in form had not been taken over by the page's scripts.

Previous record: [release-0.7.4.md](release-0.7.4.md).

## What happened

An assistant testing a preview used the sign-in step three times. Each time the browser sent the sign-in form as a plain HTML form with GET, so the email and password ended up in the page address, and no session was created.

Cause:

- The preview ran a development server whose page scripts had not finished loading, so the sign-in form had no script handling its submit. The form fell back to its HTML default, `method="get"`.
- The sign-in step (`internal/assistantbrowser/action_sign_in.go`) filled the fields and pressed Enter without checking how the form would be sent.
- The `type` action with `submit` and the `click` action had the same gap: Enter in a password field, or a click on the submit button of such a form, also sent the password with GET.

Why the page scripts did not load on that preview is fixed in the app, not in the runner. This release makes sure the runner never leaks the password, whatever the page does.

## Why a patch release

Changes only in `internal/assistantbrowser`. No protocol, configuration, journal schema or job image change. The runner reports the existing failure code `element_not_interactable`; no new code was added.

## Compatibility

- **Minimum app:** unchanged from v0.6.0, commit `19aad8255`.
- **Newer app:** apps that know this case show a sign-in specific reason for `element_not_interactable` after a sign-in step. Older apps show their general text for that code. Both work with this runner, and this runner works with both.
- **Job image:** no change to `packaging/job-image`.
- **Going back to v0.7.4:** a sign-in, typing or click step on a page whose scripts have not loaded can again send a password in the page address.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.7.5`.

- A submit guard (`action_submit_guard.go`). Before a step that can send a form, the runner adds a one-time `submit` listener to the page's window. When a form is about to be sent with GET, its submit was not already cancelled by the page's own scripts and it has a filled password field, the listener cancels it. After the step the runner reads the result, removes the listener and, if a send was cancelled, empties the password fields of that form. The method of a submit button's `formmethod` is honoured.
- The result is read on its own context of up to 2 seconds derived from the browser session, so the password fields are emptied even when the step has already run out of time.
- Sign-in (`action_sign_in.go`, `action_sign_in_guard.go`):
  - Waits up to 10 seconds for the document to finish loading before filling the fields. If it does not, the step fails with `element_not_interactable`.
  - Presses Enter behind the guard. When the guard cancels the send, the runner empties the fields at once, waits 0.75 seconds, fills them again and tries again, for up to 15 seconds in total.
  - When it still cannot send the form safely, or the step ends, it empties the fields, writes the reason to the runner log and fails with `element_not_interactable`.
  - Field cleanup runs on its own short context, so it also works after the step's deadline. A field that fails to fill is now emptied too.
- `type` with `submit` and `click` (`action_elements.go`) run behind the same guard without waiting or retrying. When the guard cancels the send, the password field is emptied and the step fails with `element_not_interactable`.
- There is no separate key-press action. Enter is pressed only by `type` with `submit` and by sign-in, so every way the assistant can send a form is covered.
- The runner log line `assistant browser sign-in not submitted` or `assistant browser submit cancelled` carries the browser session ID, the action ID and a fixed reason. It never contains the page address, the account name or the password.
- Forms without a filled password field, for example search forms, and forms sent with POST are not touched. Forms whose page scripts handle the submit themselves are not touched either.
- This record, the `## v0.7.5` CHANGELOG entry and version `0.7.5`.

## Checks run

On 31 December 2026 on `fix/preview-sign-in`. By the master's instruction no test suite was run.

| Check | Result |
| --- | --- |
| `gofmt -l .` | empty |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `sh scripts/check.sh format vet names` | pass |
| `prepare-release.sh v0.7.5 false preflight` (production channel, placeholder repository) | pass |
| Headless Chromium with the guard functions taken from the Go source, see below | as expected |
| Tests, GoReleaser, registry push | not run; left to the master's release run |

The headless check (not committed) served one local page with three forms: a GET form with an email and a password field, a GET search form, and a POST form with an email and a password field. For each case it installed the guard on the target element, triggered the send, read the result and recorded every request the server received.

| Case | Guard | Requests after the page load | Password fields after |
| --- | --- | --- | --- |
| Enter in the password field, GET password form | cancelled | none | emptied |
| Click on the submit button, GET password form | cancelled | none | emptied |
| Enter in the search field, GET search form | passed | `GET /search?q=...` | not touched |
| Click on the search button, GET search form | passed | `GET /search?q=...` | not touched |
| Enter in the password field, POST form | passed | `POST /post-login` | not touched |
| Click on the submit button, POST form | passed | `POST /post-login` | not touched |
| Click on the submit button, GET password form with an empty password | passed | `GET /login?...&password=` | not touched |

No request carried the password. An earlier check of the sign-in guard against a development server preview whose page scripts had not loaded also cancelled the send and kept the password out of the address; with the page scripts loaded, the sign-in went through and landed on the signed-in page.

## Live results

Not yet run. After the upgrade:

1. `journalctl -u meltora-runner` shows the runner connected with version 0.7.5.
2. An assistant sign-in on a preview whose pages load normally signs in.
3. On a page whose scripts do not load, the sign-in step fails with `element_not_interactable`, the runner log shows `assistant browser sign-in not submitted`, and no request carries the password.

## Unverified

- No Go test suite was run on this branch.
- The guard was checked in headless Chromium with its JavaScript taken from the Go source, not through the runner binary.
- The waiting, retry and cleanup paths after a step deadline were checked by reading the code, `go build` and `go vet`, not by running them.
- A page script that stops the submit event from reaching the window without cancelling it would bypass the guard; no such page was tried.
