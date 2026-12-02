#!/bin/sh
set -eu
umask 022

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/../.." && pwd)
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT HUP INT TERM

. "$SCRIPT_DIR/install_fakes.sh"

POSTINSTALL="$REPO_ROOT/packaging/scripts/postinstall.sh"
FAKE_BIN="$TEST_ROOT/bin"
FAKE_LOG="$TEST_ROOT/commands.log"
export FAKE_LOG
fake_host_tools "$FAKE_BIN"

fail() {
    printf 'postinstall test failed: %s\n' "$*" >&2
    exit 1
}

attributes() {
    printf '%s %s\n' "$(/usr/bin/stat -c %a "$1")" "$(fake_owner_of "$1")"
}

new_host() {
    TARGET="$TEST_ROOT/host-$1"
    rm -rf "$TARGET"
    fake_host_root "$TARGET"
    mkdir -p "$TARGET/etc/systemd/system"
    : > "$FAKE_LOG"
    rm -f "$TEST_ROOT"/.fake-swap-done.*
}

run_postinstall() {
    PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" DESTDIR="$TARGET" sh "$POSTINSTALL"
}

expected_dropin() {
    printf '%s\n' '[Unit]' 'Wants=user@991.service' 'After=user@991.service' '' '[Service]' \
        'Environment=XDG_RUNTIME_DIR=/run/user/991' \
        'Environment=DOCKER_HOST=unix:///run/user/991/docker.sock' \
        'BindPaths=-/run/user/991' 'TimeoutStartSec=120' \
        "ExecStartPre=/usr/bin/timeout 90 /bin/sh -c 'until /usr/bin/timeout 10 docker --host unix:///run/user/991/docker.sock version >/dev/null 2>&1; do sleep 2; done'"
}

new_host fresh
mkdir -p "$TARGET/etc/meltora-runner" "$TARGET/var/log/meltora-runner"
printf '%s\n' 'state_dir: /var/lib/meltora-runner/state' > "$TARGET/etc/meltora-runner/config.yaml"
printf '%s\n' old > "$TARGET/var/log/meltora-runner/root-owned.log"
chmod 0600 "$TARGET/var/log/meltora-runner/root-owned.log"
run_postinstall > "$TEST_ROOT/out" 2>&1 || { cat "$TEST_ROOT/out" >&2; fail "postinstall failed on a fresh host"; }
grep -q '^meltora-runner:x:991:' "$TARGET/etc/passwd" || fail "the runner user was not created"
[ "$(attributes "$TARGET/var/lib/meltora-runner")" = '700 991:991' ] || fail "home is $(attributes "$TARGET/var/lib/meltora-runner")"
[ "$(attributes "$TARGET/var/lib/meltora-runner/state")" = '700 991:991' ] || fail "state is $(attributes "$TARGET/var/lib/meltora-runner/state")"
[ "$(attributes "$TARGET/var/log/meltora-runner")" = '700 991:991' ] || fail "log directory is $(attributes "$TARGET/var/log/meltora-runner")"
[ "$(attributes "$TARGET/var/log/meltora-runner/root-owned.log")" = '600 0:0' ] || fail "postinstall changed files inside the log directory recursively"
[ "$(attributes "$TARGET/etc/meltora-runner/config.yaml")" = '640 0:991' ] || fail "config is $(attributes "$TARGET/etc/meltora-runner/config.yaml")"
grep -Fqx "runuser -u meltora-runner -- install -d -m 0700 $TARGET/var/lib/meltora-runner/state" "$FAKE_LOG" || \
    fail "the state directory was not created as meltora-runner"
DROPIN="$TARGET/etc/systemd/system/meltora-runner.service.d/docker-host.conf"
[ -f "$DROPIN" ] || fail "the docker-host drop-in was not written"
[ "$(attributes "$DROPIN")" = '644 0:0' ] || fail "drop-in is $(attributes "$DROPIN")"
[ "$(cat "$DROPIN")" = "$(expected_dropin)" ] || fail "drop-in content differs: $(cat "$DROPIN")"
grep -Fqx 'systemctl daemon-reload' "$FAKE_LOG" || fail "systemd was not reloaded"
grep -Fqx 'systemctl enable meltora-runner.service' "$FAKE_LOG" || fail "the runner service was not enabled"
EXPECTED=$(printf '%s\n' 'meltora-runner installed.' \
    'before you start: run rootless Docker for the meltora-runner user (UID 991); see the step-by-step guide' \
    'next steps:' \
    '  1. sudo meltora-runner enroll      (paste the one-time code from the dashboard)' \
    '  2. sudo meltora-runner configure' \
    '  3. sudo meltora-runner start' \
    'step-by-step guide: https://github.com/meltora/runner/blob/main/docs/setup.md')
[ "$(sed -n '/^meltora-runner installed\.$/,$p' "$TEST_ROOT/out")" = "$EXPECTED" ] || \
    fail "the package next steps are not the sudo enroll, configure and start steps: $(cat "$TEST_ROOT/out")"
if grep -Eq 'runuser|enrollment-code|XDG_RUNTIME_DIR=' "$TEST_ROOT/out"; then
    fail "the package next steps still give a manual incantation"
fi
first=$(fake_snapshot "$TARGET")
: > "$FAKE_LOG"
run_postinstall > "$TEST_ROOT/out" 2>&1 || { cat "$TEST_ROOT/out" >&2; fail "postinstall failed on a second run"; }
[ "$(fake_snapshot "$TARGET")" = "$first" ] || fail "a second postinstall run changed the host"

for planted in home state log; do
    new_host "planted-$planted"
    printf '%s\n' 'meltora-runner:x:991:991::/var/lib/meltora-runner:/usr/sbin/nologin' >> "$TARGET/etc/passwd"
    printf '%s\n' 'meltora-runner:x:991:' >> "$TARGET/etc/group"
    mkdir -p "$TARGET/etc/victim"
    chmod 0755 "$TARGET/etc/victim"
    case "$planted" in
        home) ln -s "$TARGET/etc/victim" "$TARGET/var/lib/meltora-runner" ;;
        state)
            mkdir -p "$TARGET/var/lib/meltora-runner"
            fake_chown "$TARGET" meltora-runner:meltora-runner "$TARGET/var/lib/meltora-runner"
            ln -s "$TARGET/etc/victim" "$TARGET/var/lib/meltora-runner/state"
            ;;
        log) ln -s "$TARGET/etc/victim" "$TARGET/var/log/meltora-runner" ;;
    esac
    if run_postinstall > "$TEST_ROOT/out" 2>&1; then
        fail "postinstall accepted a planted $planted link"
    fi
    grep -q 'refusing' "$TEST_ROOT/out" || fail "the planted $planted link was not refused clearly: $(cat "$TEST_ROOT/out")"
    [ "$(attributes "$TARGET/etc/victim")" = '755 0:0' ] || fail "a planted $planted link let postinstall change $(attributes "$TARGET/etc/victim")"
done

new_host swap
mkdir -p "$TARGET/etc/victim"
chmod 0755 "$TARGET/etc/victim"
if FAKE_SWAP="install*meltora-runner/state|$TARGET/var/lib/meltora-runner/state|$TARGET/etc/victim" \
    run_postinstall > "$TEST_ROOT/out" 2>&1; then
    fail "postinstall accepted a state directory swapped for a link"
fi
grep -q 'refusing' "$TEST_ROOT/out" || fail "the swapped state directory was not refused clearly: $(cat "$TEST_ROOT/out")"
[ "$(attributes "$TARGET/etc/victim")" = '755 0:0' ] || fail "the state swap let postinstall change $(attributes "$TARGET/etc/victim")"
[ ! -e "$TARGET/etc/systemd/system/meltora-runner.service.d/docker-host.conf" ] || fail "postinstall continued after the state swap"

echo "postinstall tests passed"
