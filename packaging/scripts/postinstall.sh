#!/bin/sh
set -eu
umask 077

DESTDIR=${DESTDIR:-}
if [ -z "$DESTDIR" ]; then
    PATH=/usr/sbin:/usr/bin:/sbin:/bin
    export PATH
fi

fail() {
    printf 'error: %s\n' "$*" >&2
    exit 1
}

if [ -n "$DESTDIR" ]; then
    case "$DESTDIR" in
        /*) ;;
        *) fail "DESTDIR must be absolute" ;;
    esac
    [ "$DESTDIR" != / ] || fail "DESTDIR=/ is not supported; leave it empty for a package installation"
    [ -d "$DESTDIR" ] && [ ! -L "$DESTDIR" ] || fail "DESTDIR must be a real directory"
    DESTDIR=${DESTDIR%/}
fi
[ "$(id -u)" = 0 ] || fail "run as root"

RUNNER_USER=meltora-runner
RUNNER_HOME_PATH=/var/lib/meltora-runner
RUNNER_STATE_PATH=/var/lib/meltora-runner/state
RUNNER_HOME="$DESTDIR$RUNNER_HOME_PATH"
RUNNER_STATE="$DESTDIR$RUNNER_STATE_PATH"
LOG_DIR="$DESTDIR/var/log/meltora-runner"
CONFIG="$DESTDIR/etc/meltora-runner/config.yaml"
DROPIN_DIR="$DESTDIR/etc/systemd/system/meltora-runner.service.d"
DROPIN="$DROPIN_DIR/docker-host.conf"

as_runner() {
    if command -v runuser >/dev/null 2>&1; then
        runuser -u "$RUNNER_USER" -- "$@"
    elif command -v setpriv >/dev/null 2>&1; then
        as_uid=$(id -u "$RUNNER_USER") && as_gid=$(getent passwd "$RUNNER_USER" | cut -d: -f4) || return 1
        printf '%s\n' "$as_uid:$as_gid" | grep -Eqx '[0-9]+:[0-9]+' || return 1
        setpriv --reuid="$as_uid" --regid="$as_gid" --init-groups -- "$@"
    else
        printf 'error: neither runuser nor setpriv is available to act as %s\n' "$RUNNER_USER" >&2
        return 1
    fi
}

verify_owned() {
    actual=$(stat -c '%F %u %a' "$1" 2>/dev/null) || actual=missing
    [ "$actual" = "$2" ] || fail "${1#"$DESTDIR"} is '$actual', expected '$2'; refusing to continue"
}

fail_runner_state() {
    if [ -L "$RUNNER_STATE" ]; then
        fail "$RUNNER_STATE_PATH is a symbolic link; refusing to continue"
    fi
    if [ -e "$RUNNER_STATE" ]; then
        state_kind=$(stat -c '%F %u %a' "$RUNNER_STATE" 2>/dev/null) || state_kind=unreadable
        fail "$RUNNER_STATE_PATH exists as '$state_kind' and $RUNNER_USER cannot use it; refusing to continue"
    fi
    fail "$RUNNER_USER could not create $RUNNER_STATE_PATH"
}

real_directory() {
    if [ -L "$1" ]; then
        fail "${1#"$DESTDIR"} is a symbolic link; refusing to continue"
    fi
    if [ -e "$1" ]; then
        [ -d "$1" ] || fail "${1#"$DESTDIR"} is not a directory; refusing to continue"
    else
        install -d -m "$2" "$1"
    fi
    [ -d "$1" ] && [ ! -L "$1" ] || fail "${1#"$DESTDIR"} is not a real directory; refusing to continue"
}

if ! id -u "$RUNNER_USER" >/dev/null 2>&1; then
    useradd --system --home-dir "$RUNNER_HOME_PATH" --shell /usr/sbin/nologin "$RUNNER_USER"
fi
runner_uid=$(id -u "$RUNNER_USER")
printf '%s\n' "$runner_uid" | grep -Eqx '[0-9]+' || fail "cannot read the UID of $RUNNER_USER"

real_directory "$RUNNER_HOME" 0700
real_directory "$LOG_DIR" 0700
chown -h "$RUNNER_USER:$RUNNER_USER" "$RUNNER_HOME" "$LOG_DIR"
chmod 0700 "$RUNNER_HOME" "$LOG_DIR"
verify_owned "$RUNNER_HOME" "directory $runner_uid 700"
verify_owned "$LOG_DIR" "directory $runner_uid 700"

[ ! -L "$RUNNER_STATE" ] || fail_runner_state
as_runner install -d -m 0700 "$RUNNER_STATE" || fail_runner_state
[ ! -L "$RUNNER_STATE" ] || fail_runner_state
as_runner chmod 0700 "$RUNNER_STATE" || fail_runner_state
verify_owned "$RUNNER_STATE" "directory $runner_uid 700"

if [ -e "$CONFIG" ] || [ -L "$CONFIG" ]; then
    [ -f "$CONFIG" ] && [ ! -L "$CONFIG" ] || fail "/etc/meltora-runner/config.yaml is not a regular file; refusing to continue"
    chown -h "root:$RUNNER_USER" "$CONFIG"
    chmod 0640 "$CONFIG"
fi

real_directory "$DROPIN_DIR" 0755
if [ -e "$DROPIN" ] || [ -L "$DROPIN" ]; then
    [ -f "$DROPIN" ] && [ ! -L "$DROPIN" ] || fail "/etc/systemd/system/meltora-runner.service.d/docker-host.conf is not a regular file; refusing to continue"
fi
staged="$DROPIN.install.$$"
rm -f "$staged"
printf '%s\n' '[Unit]' "Wants=user@$runner_uid.service" "After=user@$runner_uid.service" '' '[Service]' \
    "Environment=XDG_RUNTIME_DIR=/run/user/$runner_uid" \
    "Environment=DOCKER_HOST=unix:///run/user/$runner_uid/docker.sock" \
    "BindPaths=-/run/user/$runner_uid" \
    'TimeoutStartSec=120' \
    "ExecStartPre=/usr/bin/timeout 90 /bin/sh -c 'until /usr/bin/timeout 10 docker --host unix:///run/user/$runner_uid/docker.sock version >/dev/null 2>&1; do sleep 2; done'" > "$staged"
chown root:root "$staged"
chmod 0644 "$staged"
mv -f "$staged" "$DROPIN"

if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload || true
    systemctl enable meltora-runner.service || true
fi

echo "meltora-runner installed. Enroll with:"
echo "  1. install and verify rootless Docker for the meltora-runner user"
echo "  2. write the one-time code as meltora-runner: sudo -u meltora-runner tee /var/lib/meltora-runner/state/enrollment-code > /dev/null"
echo "  3. sudo -u meltora-runner chmod 600 /var/lib/meltora-runner/state/enrollment-code"
echo "  4. sudo -u meltora-runner /usr/bin/meltora-runner enroll --state-dir /var/lib/meltora-runner/state --code-file /var/lib/meltora-runner/state/enrollment-code --url <https-url>"
echo "  5. sudo -u meltora-runner rm -f /var/lib/meltora-runner/state/enrollment-code"
echo "  6. check the host as meltora-runner: sudo runuser -u meltora-runner -- env XDG_RUNTIME_DIR=/run/user/$runner_uid DOCKER_HOST=unix:///run/user/$runner_uid/docker.sock meltora-runner doctor --config /etc/meltora-runner/config.yaml"
echo "  7. sudo systemctl start meltora-runner"
