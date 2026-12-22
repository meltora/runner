# Release 0.6.1: detect a dead control connection within a minute

Patch release after v0.6.0 (`890acc0`). It fixes the control connection staying open for about 16 minutes after it died silently on prod on 21 December 2026.

Tickets and evidence:

| Origin | Ticket and contract | Earlier release record |
| --- | --- | --- |
| 0.6.1 | Prod incident of 21 December 2026 (late publish, pull request opened 20 minutes late), handed off by the master (Argon) on 22 December 2026 | [release-0.6.0.md](release-0.6.0.md) |

## Incident

On 21 December 2026 (UTC), from the runner journal and the gateway log:

- 23:31:01 the runner received its last command.
- 23:32:22 the gateway logged "preview tunnel closed ... control session ended"; 23:32:41 the runner's configuration refresh timed out.
- 23:35:49 the configuration refresh recovered, so the network was back.
- 23:34:58 to 23:48:32 the gateway refused the preview tunnel about once a minute with `no_control_session`.
- 23:48:47 the runner logged "disconnected ... read: connection timed out", reconnected at 23:48:48 and replayed 6 events.
- A publish requested at 23:31:01 reached the runner at 23:51:01, so its pull request opened 20 minutes late.

## Confirmed cause

The control client in `internal/transport/client.go` sent an application heartbeat every 30 seconds but never checked that anything came back: it ignored `heartbeat_ack`, sent no WebSocket ping and set no read deadline. On a silently dead path those heartbeat and event writes still land in the kernel send buffer, so they do not fail. TCP keepalive (30 seconds on the dialer) only probes an idle socket and never fires while unacknowledged data is in flight. The blocked read therefore only failed when the kernel gave up retransmitting, after `tcp_retries2=15`, about 15.5 minutes: the observed 23:32 to 23:48:47 and the `read: connection timed out` error. The preview tunnel already pinged its WebSocket, which is why it noticed the loss and the gateway reported `no_control_session` while the runner still believed it was connected.

## Fix

The control client now pings the gateway over the WebSocket, the same approach as the preview tunnel:

- A ping every **15 seconds**.
- If no pong arrives within **45 seconds**, the client closes the socket at once and the connection attempt ends with `control connection ping: ... failed to wait for pong`.
- Worst-case detection is therefore about 60 seconds (one interval plus the timeout). A slow but live connection with a round trip under 45 seconds is kept.
- Reconnection goes through the unchanged path (`OnDisconnected`, backoff, hello, `ReplayUnacked`), so a running job keeps running and unacknowledged events are replayed as before.

The gateway answers pings: it uses `ws` 8.21 with the default `autoPong` on and does not override it. It already pings the runner every 15 seconds and answers each heartbeat with `heartbeat_ack`, so the app needs no change.

## Compatibility

- **Minimum app: unchanged from v0.6.0, commit `19aad8255`.**
- **Control plane.** No protocol change: WebSocket ping and pong are control frames that every gateway version already answers. No new envelope, field, feature or failure code.
- **Configuration.** 0.6.1 adds no key; the ping values are fixed.
- **State migration.** No journal schema change.
- **Job image.** Unchanged.
- **Going back to v0.6.0.** Install v0.6.0 again; nothing to undo.
- **Platform.** As in v0.6.0.

## Changes

The user-facing text is in `CHANGELOG.md` under `## v0.6.1`.

### 0.6.1 (`890acc0..15008c0`)

- The control client pings the gateway every 15 seconds and drops the connection after 45 seconds without a pong (`15008c0`).
- This record, the `## v0.6.1` CHANGELOG entry and version `0.6.1`.

## Vector pins

Every file in [release-0.6.0.md](release-0.6.0.md#vector-pins) keeps its hash; only `internal/transport/client.go` changed between `890acc0` and `15008c0`.

## Checks run

On 22 December 2026 on `fix/ws-heartbeat`. By the master's instruction only build, vet and format were run; no tests.

| Check | Result |
| --- | --- |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `gofmt -l api internal cmd` | no files |
| Tests, `scripts/check.sh`, GoReleaser | not run for this preparation; left to the master's release run |

### Detection time, measured locally

A throwaway program, built with `go build -overlay` so nothing was written to the repository and deleted afterwards, ran the real `transport.Client` against a local `coder/websocket` server through a TCP proxy, sending one event per second to mimic a running job:

| Scenario | 0.6.1 | 0.6.0 |
| --- | --- | --- |
| Proxy turns the connection into a black hole at 20 s (sockets stay open, nothing forwarded) | ping timeout at 75 s, so **detected after 55 s**; reconnected at 75.9 s | not detected before the run ended at 110 s |
| 20 s delay each way (40 s round trip) | kept for the whole 150 s run, 109 event acks | not run |
| 30 s delay each way (60 s round trip) | dropped at 60 s and reconnected, as designed | not run |

## Live results

Not yet run. After the upgrade, on prod:

1. `journalctl -u meltora-runner` shows the runner connected with version 0.6.1.
2. If a network loss happens, the runner logs `disconnected` with `control connection ping` within about a minute instead of `read: connection timed out` after about 16 minutes, and the gateway's `no_control_session` refusals stop within the same minute.

## Unverified

- No real network loss against the prod gateway. The local proxy acknowledges TCP itself, so 0.6.0 never failed in the test rather than failing after about 16 minutes as on prod; the 16-minute figure rests on the prod logs and `tcp_retries2=15`.
- Tests were not run and no new test was added.
- Pongs are only read while the read loop runs. A command that `OnCommand` handles synchronously and that blocks the read loop for more than 45 seconds would now also drop the connection. The gateway already terminates a runner after about 30 seconds without a pong, so this is not a new exposure.

## Operator guidance

- Upgrade the runner from v0.6.0; no configuration change.

## Known issues and follow-ups

- Every open item of [release-0.6.0.md](release-0.6.0.md#known-issues-and-follow-ups) still applies.
