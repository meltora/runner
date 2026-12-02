#!/bin/sh
set -eu
umask 022

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/../.." && pwd)
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT HUP INT TERM

. "$SCRIPT_DIR/install_fakes.sh"

PACKAGE="$TEST_ROOT/package"
RELEASED_JOB_IMAGE=ghcr.io/acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
fake_package "$PACKAGE" production true "$RELEASED_JOB_IMAGE"
INSTALLER="$PACKAGE/packaging/install.sh"

FAKE_BIN="$TEST_ROOT/bin"
PAYLOAD="$TEST_ROOT/payload"
FAKE_LOG="$TEST_ROOT/commands.log"
export FAKE_LOG
mkdir -p "$PAYLOAD"
fake_host_tools "$FAKE_BIN"

JOURNAL=var/lib/meltora-runner-adoption.journal

fail() {
    printf 'legacy adoption test failed: %s\n' "$*" >&2
    exit 1
}

printf '%s\n' '#!/bin/sh' 'exit 0' > "$PAYLOAD/meltora-runner"
printf '%s\n' '#!/bin/sh' 'exit 0' > "$PAYLOAD/meltora-runner-updater"
chmod 0755 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater"

legacy_unit() {
    printf '%s\n' '[Unit]' "Description=legacy $1" '[Install]' 'WantedBy=multi-user.target' > "$TARGET/etc/systemd/system/$1"
    chmod 0644 "$TARGET/etc/systemd/system/$1"
    mkdir -p "$TARGET/etc/systemd/system/.enabled"
    : > "$TARGET/etc/systemd/system/.enabled/$1"
}

legacy_host() {
    TARGET="$TEST_ROOT/$1"
    layout=${2:-ab}
    fake_host_root "$TARGET"
    : > "$FAKE_LOG"
    printf '%s\n' 'our-runner:x:991:991::/var/lib/our-runner:/usr/sbin/nologin' >> "$TARGET/etc/passwd"
    printf '%s\n' 'our-runner:x:991:' >> "$TARGET/etc/group"
    printf '%s\n' 'someone:100000:65536' 'our-runner:165536:65536' > "$TARGET/etc/subuid"
    printf '%s\n' 'someone:100000:65536' 'our-runner:165536:65536' > "$TARGET/etc/subgid"
    chmod 0644 "$TARGET/etc/subuid" "$TARGET/etc/subgid"

    mkdir -p "$TARGET/etc/our-runner" "$TARGET/var/lib/our-runner/.local/share/docker/volumes" \
        "$TARGET/var/lib/our-runner-updater" "$TARGET/var/log/our-runner" "$TARGET/etc/systemd/system" "$TARGET/etc/tmpfiles.d"
    chmod 0755 "$TARGET/etc/our-runner"
    chmod 0700 "$TARGET/var/lib/our-runner"
    chmod 0750 "$TARGET/var/lib/our-runner-updater" "$TARGET/var/log/our-runner"
    fake_chown "$TARGET" our-runner:our-runner "$TARGET/var/lib/our-runner"
    fake_chown "$TARGET" root:root "$TARGET/etc/our-runner"
    fake_chown "$TARGET" root:our-runner "$TARGET/var/lib/our-runner-updater"
    fake_chown "$TARGET" root:our-runner "$TARGET/var/log/our-runner"
    cat > "$TARGET/etc/our-runner/config.yaml" <<'EOF'
control_plane_url: https://app.example.test
state_dir: /var/lib/our-runner
agent_pack_trust_file: /etc/our-runner/agent-pack-trust.json
workspace_root: /var/lib/our-runner/workspaces
display_name: our-runner on host
EOF
    chmod 0640 "$TARGET/etc/our-runner/config.yaml"
    cat > "$TARGET/etc/our-runner/updater.yaml" <<'EOF'
enabled: false
manifest_url: https://updates.ourplatform.com/updates/stable/manifest.json
channel: stable
trust_file: /etc/our-runner/update-trust.json
allowed_origins:
  - https://updates.ourplatform.com
expected_runner_user: our-runner
prepare_timeout: 2m
preflight_timeout: 1m
health_timeout: 2m
service_timeout: 1m
max_archive_bytes: 536870912
max_file_bytes: 268435456
retain_versions: 3
EOF
    chmod 0600 "$TARGET/etc/our-runner/updater.yaml"
    printf '%s\n' '{' '  "schema_version": 1,' '  "signature_threshold": 1,' '  "keys": []' '}' > "$TARGET/etc/our-runner/update-trust.json"
    chmod 0644 "$TARGET/etc/our-runner/update-trust.json"
    fake_chown "$TARGET" our-runner:our-runner "$TARGET/etc/our-runner/config.yaml"
    printf '%s\n' private-key > "$TARGET/var/lib/our-runner/runner.key"
    printf '%s\n' certificate > "$TARGET/var/lib/our-runner/runner.crt"
    printf '%s\n' runner-123 > "$TARGET/var/lib/our-runner/runner-id"
    printf '%s\n' saved-configuration > "$TARGET/var/lib/our-runner/remote-config.json"
    printf '%s\n' docker-volume > "$TARGET/var/lib/our-runner/.local/share/docker/volumes/data"
    chmod 0600 "$TARGET/var/lib/our-runner/runner.key"
    cat > "$TARGET/var/lib/our-runner/runner.local.yaml" <<'EOF'
control_plane_url: wss://app.example.test/v1/runners/stream
state_dir: /var/lib/our-runner
provider_binaries:
    claude: /var/lib/our-runner/.local/bin/claude
EOF
    chmod 0600 "$TARGET/var/lib/our-runner/runner.local.yaml"
    fake_chown "$TARGET" our-runner:our-runner "$TARGET/var/lib/our-runner/runner.local.yaml"
    printf '%s\n' transaction > "$TARGET/var/lib/our-runner-updater/state.json"
    printf '%s\n' log-line > "$TARGET/var/log/our-runner/runner.log"
    printf '%s\n' 'd /run/our-runner-updater 0750 root our-runner -' > "$TARGET/etc/tmpfiles.d/our-runner-updater.conf"
    chmod 0644 "$TARGET/etc/tmpfiles.d/our-runner-updater.conf"

    case "$layout" in
        ab)
            mkdir -p "$TARGET/opt/our-runner/versions/0.4.4" "$TARGET/opt/our-runner/migration"
            printf '%s\n' legacy-runner > "$TARGET/opt/our-runner/versions/0.4.4/our-runner"
            printf '%s\n' legacy-updater > "$TARGET/opt/our-runner/versions/0.4.4/our-runner-updater"
            chmod 0755 "$TARGET/opt/our-runner/versions/0.4.4/our-runner" "$TARGET/opt/our-runner/versions/0.4.4/our-runner-updater"
            ln -s /opt/our-runner/versions/0.4.4 "$TARGET/opt/our-runner/current"
            ln -s /opt/our-runner/versions/0.4.4/our-runner-updater "$TARGET/opt/our-runner/updater-current"
            ln -s /opt/our-runner/current/our-runner "$TARGET/usr/bin/our-runner"
            legacy_unit our-runner.service
            legacy_unit our-runner-updater.service
            legacy_unit our-runner-updater.socket
            mkdir -p "$TARGET/var/lib/systemd/linger"
            : > "$TARGET/var/lib/systemd/linger/our-runner"
            ;;
        regular)
            printf '%s\n' legacy-regular-binary > "$TARGET/usr/bin/our-runner"
            chmod 0755 "$TARGET/usr/bin/our-runner"
            legacy_unit our-runner.service
            ;;
    esac
}

run_installer() {
    set -- --version 0.5.0 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater"
    [ -z "${INSTALL_JOB_IMAGE:-}" ] || set -- --job-image "$INSTALL_JOB_IMAGE" "$@"
    [ -z "${INSTALL_FLAGS:-}" ] || set -- "$INSTALL_FLAGS" "$@"
    PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" \
    DESTDIR="$TARGET" \
    sh "$INSTALLER" "$@"
}

state_listing() {
    (cd "$1" && find . -type f -print | LC_ALL=C sort | while IFS= read -r file; do
        printf '%s %s\n' "$file" "$(cksum < "$file")"
    done)
}

legacy_layout() {
    state_listing "$1" | grep -v '^\./runner\.local\.yaml ' | sed -E 's#^\./([^.])#./state/\1#' | LC_ALL=C sort
}

adopted_layout() {
    state_listing "$1" | grep -v '^\./state/runner\.local\.yaml' | LC_ALL=C sort
}

assert_dropin() {
    dropin="$TARGET/etc/systemd/system/meltora-runner.service.d/docker-host.conf"
    [ "$(cat "$dropin")" = "$(printf '%s\n' '[Unit]' 'Wants=user@991.service' 'After=user@991.service' '' '[Service]' \
        'Environment=XDG_RUNTIME_DIR=/run/user/991' 'Environment=DOCKER_HOST=unix:///run/user/991/docker.sock' \
        'BindPaths=-/run/user/991' 'TimeoutStartSec=120' \
        "ExecStartPre=/usr/bin/timeout 90 /bin/sh -c 'until /usr/bin/timeout 10 docker --host unix:///run/user/991/docker.sock version >/dev/null 2>&1; do sleep 2; done'")" ] || \
        fail "$1: docker-host.conf does not name the runner UID 991 or wait for a Docker API answer: $(cat "$dropin")"
}

no_meltora_paths() {
    found=$(cd "$TARGET" && find . -name '*meltora*' ! -path './opt/our-runner/*')
    [ -z "$found" ] || fail "$1 left meltora paths: $found"
    if grep -q meltora "$TARGET/etc/passwd" "$TARGET/etc/group" "$TARGET/etc/subuid" "$TARGET/etc/subgid"; then
        fail "$1 left meltora account entries"
    fi
}

assert_adopted() {
    context=$1
    grep -Fqx 'meltora-runner:x:991:991::/var/lib/meltora-runner:/usr/sbin/nologin' "$TARGET/etc/passwd" || fail "$context: user was not renamed with its UID and home"
    grep -Fqx 'meltora-runner:x:991:' "$TARGET/etc/group" || fail "$context: group was not renamed with its GID"
    if grep -q '^our-runner:' "$TARGET/etc/passwd" "$TARGET/etc/group"; then
        fail "$context: legacy account entries remain"
    fi
    for file in subuid subgid; do
        [ "$(cat "$TARGET/etc/$file")" = "$(printf '%s\n' 'someone:100000:65536' 'meltora-runner:165536:65536')" ] || \
            fail "$context: /etc/$file was not renamed exactly: $(cat "$TARGET/etc/$file")"
        [ "$(/usr/bin/stat -c %a "$TARGET/etc/$file")" = 644 ] || fail "$context: /etc/$file mode changed"
    done
    for directory in etc/our-runner var/lib/our-runner var/lib/our-runner-updater var/log/our-runner; do
        [ ! -e "$TARGET/$directory" ] || fail "$context: $directory was not moved"
    done
    for expected in 'etc/meltora-runner 750 0:991' 'var/lib/meltora-runner 700 991:991' 'var/lib/meltora-runner/state 700 991:991' \
        'var/lib/meltora-runner-updater 700 0:0' 'var/log/meltora-runner 700 991:991'; do
        directory=${expected%% *}
        [ "$directory $(/usr/bin/stat -c %a "$TARGET/$directory") $(fake_owner_of "$TARGET/$directory")" = "$expected" ] || \
            fail "$context: $directory is not $expected"
    done
    [ "$(adopted_layout "$TARGET/var/lib/meltora-runner")" = "$LEGACY_STATE" ] || {
        printf '%s\n' "$LEGACY_STATE" > "$TEST_ROOT/before"
        adopted_layout "$TARGET/var/lib/meltora-runner" > "$TEST_ROOT/after"
        diff "$TEST_ROOT/before" "$TEST_ROOT/after" >&2 || true
        fail "$context: the runner files did not move byte-identical into /var/lib/meltora-runner/state with the dot directories left in the home"
    }
    local_file="$TARGET/var/lib/meltora-runner/state/runner.local.yaml"
    [ "$(cat "$local_file")" = "$(printf '%s\n' \
        'control_plane_url: wss://app.example.test/v1/runners/stream' \
        'state_dir: /var/lib/meltora-runner/state' \
        'provider_binaries:' \
        '    claude: /var/lib/meltora-runner/.local/bin/claude')" ] || fail "$context: runner.local.yaml paths were not rewritten exactly: $(cat "$local_file")"
    grep -Fqx 'state_dir: /var/lib/our-runner' "$local_file.pre-meltora" || fail "$context: runner.local.yaml backup is missing"
    for file in "$local_file" "$local_file.pre-meltora"; do
        [ "$(/usr/bin/stat -c %a "$file") $(fake_owner_of "$file")" = '600 991:991' ] || fail "$context: $file is not 0600 meltora-runner"
    done
    assert_dropin "$context"
    [ "$(cat "$TARGET/var/lib/meltora-runner-updater/state.json")" = transaction ] || fail "$context: updater state was not moved"
    [ "$(cat "$TARGET/var/log/meltora-runner/runner.log")" = log-line ] || fail "$context: logs were not moved"
    [ "$(cat "$TARGET/etc/meltora-runner/config.yaml")" = "$(printf '%s\n' \
        'control_plane_url: https://app.example.test' \
        'state_dir: /var/lib/meltora-runner/state' \
        'agent_pack_trust_file: /etc/meltora-runner/agent-pack-trust.json' \
        'workspace_root: /var/lib/meltora-runner/state/workspaces' \
        'display_name: our-runner on host')" ] || fail "$context: config.yaml paths were not rewritten exactly: $(cat "$TARGET/etc/meltora-runner/config.yaml")"
    grep -Fqx 'state_dir: /var/lib/our-runner' "$TARGET/etc/meltora-runner/config.yaml.pre-meltora" || fail "$context: config.yaml backup is missing"
    if [ "${EXPECT_KEPT_UPDATE_FILES:-0}" = 1 ]; then
        grep -Fqx 'trust_file: /etc/meltora-runner/update-trust.json' "$TARGET/etc/meltora-runner/updater.yaml" || fail "$context: updater trust_file was not updated"
        grep -Fqx 'expected_runner_user: meltora-runner' "$TARGET/etc/meltora-runner/updater.yaml" || fail "$context: updater expected_runner_user was not updated"
        grep -Fqx 'retain_versions: 5' "$TARGET/etc/meltora-runner/updater.yaml" || fail "$context: customised updater settings were not kept"
        [ "$(cat "$TARGET/etc/meltora-runner/update-trust.json")" = '{"keys":[]}' ] || fail "$context: the operator trust store was replaced"
    else
        cmp -s "$PACKAGE/packaging/updater.yaml" "$TARGET/etc/meltora-runner/updater.yaml" || \
            fail "$context: the 0.4.x placeholder updater.yaml was not replaced by the shipped rendering: $(cat "$TARGET/etc/meltora-runner/updater.yaml")"
        cmp -s "$PACKAGE/packaging/update-trust.json" "$TARGET/etc/meltora-runner/update-trust.json" || \
            fail "$context: the 0.4.x trust file was not replaced by the shipped one"
    fi
    for file in updater.yaml update-trust.json; do
        [ "$(/usr/bin/stat -c %a "$TARGET/etc/meltora-runner/$file") $(fake_owner_of "$TARGET/etc/meltora-runner/$file")" = '640 0:991' ] || \
            fail "$context: $file is not 0640 root:meltora-runner"
        [ ! -e "$TARGET/etc/meltora-runner/$file.pre-install" ] || fail "$context: $file install backup remains"
    done
    [ "$(readlink "$TARGET/usr/bin/meltora-runner")" = /opt/meltora-runner/current/meltora-runner ] || fail "$context: /usr/bin/meltora-runner is wrong"
    [ "$(readlink "$TARGET/usr/bin/our-runner")" = /opt/meltora-runner/current/meltora-runner ] || fail "$context: /usr/bin/our-runner is not the compatibility link"
    [ "$(readlink "$TARGET/opt/meltora-runner/current")" = /opt/meltora-runner/versions/0.5.0 ] || fail "$context: new slot is not current"
    [ ! -f "$TARGET/etc/tmpfiles.d/our-runner-updater.conf" ] || fail "$context: legacy tmpfiles entry remains"
    [ -f "$TARGET/etc/tmpfiles.d/meltora-runner-updater.conf" ] || fail "$context: tmpfiles entry was not installed"
    [ -f "$TARGET/opt/meltora-runner/migration/legacy/our-runner.service" ] || fail "$context: legacy runner unit was not backed up"
    [ "$(cat "$TARGET/opt/meltora-runner/migration/legacy/our-runner-updater.conf")" = 'd /run/our-runner-updater 0750 root our-runner -' ] || fail "$context: legacy tmpfiles entry was not backed up"
    grep -Fqx committed "$TARGET/$JOURNAL" || fail "$context: journal was not committed"
    [ "$(/usr/bin/stat -c %a "$TARGET/$JOURNAL")" = 600 ] || fail "$context: journal is not mode 0600"
    [ "$(fake_snapshot "$TARGET/opt/our-runner")" = "$LEGACY_OPT" ] || fail "$context: /opt/our-runner was changed"
}

legacy_host adopt
LEGACY_STATE=$(legacy_layout "$TARGET/var/lib/our-runner")
LEGACY_OPT=$(fake_snapshot "$TARGET/opt/our-runner")
if FAKE_ACTIVE_UNITS=our-runner.service run_installer > "$TEST_ROOT/out" 2>&1; then
    fail 'adoption ran while the legacy runner was active'
fi
grep -Fq 'drain the runner in the dashboard' "$TEST_ROOT/out" || fail "active-runner refusal does not explain draining: $(cat "$TEST_ROOT/out")"
grep -Fq 'sudo systemctl stop our-runner our-runner-updater our-runner-updater.socket' "$TEST_ROOT/out" || fail 'active-runner refusal does not give the stop command'
no_meltora_paths 'active-runner refusal'

: > "$FAKE_LOG"
OUTPUT=$(run_installer 2>&1) || fail "adoption failed: $OUTPUT"
assert_adopted adoption
[ "$(readlink "$TARGET/etc/systemd/system/our-runner.service")" = meltora-runner.service ] || fail 'our-runner.service is not the alias of meltora-runner.service'
for unit in meltora-runner.service meltora-runner-updater.service meltora-runner-updater.socket; do
    [ -e "$TARGET/etc/systemd/system/.enabled/$unit" ] || fail "$unit was not enabled to mirror the legacy unit"
done
for unit in our-runner-updater.service our-runner-updater.socket; do
    [ ! -e "$TARGET/etc/systemd/system/$unit" ] || fail "legacy $unit was not removed"
done
[ -e "$TARGET/var/lib/systemd/linger/meltora-runner" ] || fail 'linger was not re-enabled for meltora-runner'
[ ! -e "$TARGET/var/lib/systemd/linger/our-runner" ] || fail 'legacy linger remains'
grep -Fqx 'systemctl stop user@991.service' "$FAKE_LOG" || fail 'the legacy user manager was not stopped'
grep -Fqx 'usermod -l meltora-runner -d /var/lib/meltora-runner our-runner' "$FAKE_LOG" || fail 'usermod was not called as specified'
grep -Fqx 'groupmod -n meltora-runner our-runner' "$FAKE_LOG" || fail 'groupmod was not called as specified'
grep -Fqx "runuser -u meltora-runner -- sync -f $TARGET/var/lib/meltora-runner/state" "$FAKE_LOG" || fail 'the state directory was not synced as meltora-runner'
[ "$(grep -Fxc "sync -f $TARGET/var/lib/meltora-runner/state" "$FAKE_LOG")" = 1 ] || fail 'root synced a path inside the runner-owned home'
if grep -Eq '^systemctl (start|restart) meltora' "$FAKE_LOG" || \
    grep -F -- '--now' "$FAKE_LOG" | grep -Fvqx 'systemctl enable --now meltora-runner-updater.socket'; then
    fail 'adoption started a service'
fi
grep -Fqx 'systemctl enable --now meltora-runner-updater.socket' "$FAKE_LOG" || \
    fail 'adoption enabled the updater socket without starting it, so the printed doctor step reports the updater as not answering'
grep -Fqx 'systemctl enable meltora-runner.service' "$FAKE_LOG" || fail 'adoption did not enable the runner service without starting it'
grep -Fqx 'systemctl enable meltora-runner-updater.service' "$FAKE_LOG" || fail 'adoption did not enable the updater service without starting it'
if grep -q '^useradd' "$FAKE_LOG"; then
    fail 'adoption created a new user instead of renaming'
fi
for expected in \
    'moved /var/lib/our-runner to /var/lib/meltora-runner' \
    'moved /etc/our-runner to /etc/meltora-runner' \
    'renamed the user and group our-runner to meltora-runner (UID 991 and GID 991 unchanged)' \
    'rootless Docker is running for meltora-runner at unix:///run/user/991/docker.sock' \
    'automatic updates: on (production). Turn off with: sudo meltora-runner auto-update off'; do
    printf '%s\n' "$OUTPUT" | grep -Fq "$expected" || fail "adoption output is missing: $expected
$OUTPUT"
done
[ "$(printf '%s\n' "$OUTPUT" | sed -n '/^next steps:$/,$p')" = "$(printf '%s\n' 'next steps:' \
    '  1. sudo meltora-runner doctor' \
    '  2. sudo meltora-runner start' \
    'step-by-step guide: https://github.com/meltora/runner/blob/main/docs/setup.md')" ] || fail "adoption next steps are not doctor and start: $OUTPUT"
if printf '%s\n' "$OUTPUT" | grep -Eq 'runuser|XDG_RUNTIME_DIR=|DOCKER_HOST=|enroll'; then
    fail "adoption output gives a manual incantation or asks to enroll again: $OUTPUT"
fi
assert_dropin 'default adoption'

legacy_host subids-renamed-by-usermod
LEGACY_STATE=$(legacy_layout "$TARGET/var/lib/our-runner")
LEGACY_OPT=$(fake_snapshot "$TARGET/opt/our-runner")
FAKE_USERMOD_RENAMES_SUBIDS=1 run_installer >/dev/null 2>&1 || fail 'adoption failed when usermod renamed the subordinate ids'
assert_adopted 'usermod-renamed subordinate ids'

PLAIN_HOST="$TEST_ROOT/plain"
fake_host_root "$PLAIN_HOST"
PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" DESTDIR="$PLAIN_HOST" \
    sh "$INSTALLER" --version 0.5.0 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater" >/dev/null
PLAIN_UPGRADE=$(PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" DESTDIR="$PLAIN_HOST" \
    sh "$INSTALLER" --version 0.5.0 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater" 2>&1)
PLAIN_KEPT="kept job_image $(sed -n 's/^job_image: //p' "$PLAIN_HOST/etc/meltora-runner/config.yaml") in /etc/meltora-runner/config.yaml"
printf '%s\n' "$PLAIN_UPGRADE" | grep -Fqx "$PLAIN_KEPT" || fail "a plain upgrade did not name the job_image it kept: $PLAIN_UPGRADE"
PLAIN_UPGRADE=$(printf '%s\n' "$PLAIN_UPGRADE" | grep -Fvx "$PLAIN_KEPT")

TARGET="$TEST_ROOT/adopt"
BEFORE=$(fake_snapshot "$TARGET")
: > "$FAKE_LOG"
RERUN=$(run_installer 2>&1) || fail "rerun after a committed adoption failed: $RERUN"
[ "$RERUN" = "$PLAIN_UPGRADE" ] || fail "rerun output differs from a plain upgrade:
$RERUN
---
$PLAIN_UPGRADE"
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'rerun after a committed adoption changed the host'
if grep -Eq '^(usermod|groupmod|loginctl)' "$FAKE_LOG"; then
    fail 'rerun after a committed adoption renamed accounts or changed linger'
fi

mkdir -p "$TARGET/etc/our-runner"
BEFORE=$(fake_snapshot "$TARGET")
if run_installer > "$TEST_ROOT/out" 2>&1; then
    fail 'committed journal with fresh legacy paths was accepted'
fi
grep -Fq 'an older our-runner installer recreated' "$TEST_ROOT/out" || fail "fresh legacy refusal is not explained: $(cat "$TEST_ROOT/out")"
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'fresh legacy refusal changed the host'
rmdir "$TARGET/etc/our-runner"

refuses_unchanged() {
    name=$1
    message=$2
    BEFORE=$(fake_snapshot "$TARGET")
    if run_installer > "$TEST_ROOT/out" 2>&1; then
        fail "$name was accepted"
    fi
    grep -Fq "$message" "$TEST_ROOT/out" || fail "$name refusal is missing '$message': $(cat "$TEST_ROOT/out")"
    [ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail "$name refusal changed the host"
    [ ! -e "$TARGET/$JOURNAL" ] || fail "$name refusal wrote a journal"
}

legacy_host both-state-directories
mkdir -p "$TARGET/var/lib/meltora-runner"
refuses_unchanged 'a host with both state directories and no journal' 'manual recovery'

legacy_host meltora-user-exists
printf '%s\n' 'meltora-runner:x:992:992::/home/x:/bin/sh' >> "$TARGET/etc/passwd"
refuses_unchanged 'an existing meltora-runner user' 'meltora-runner already exists'

legacy_host symlinked-legacy-directory
mv "$TARGET/var/log/our-runner" "$TEST_ROOT/elsewhere-log"
ln -s "$TEST_ROOT/elsewhere-log" "$TARGET/var/log/our-runner"
refuses_unchanged 'a symlinked legacy directory' '/var/log/our-runner is a symlink'

legacy_host other-filesystem
FAKE_OTHER_DEVICE="$TARGET/var/lib/our-runner"
export FAKE_OTHER_DEVICE
refuses_unchanged 'a legacy directory on another filesystem' '/var/lib/our-runner is not on the same filesystem as /var/lib'
unset FAKE_OTHER_DEVICE

legacy_host custom-updater-trust
printf '%s\n' 'enabled: false' 'trust_file: /srv/trust.json' 'expected_runner_user: our-runner' > "$TARGET/etc/our-runner/updater.yaml"
refuses_unchanged 'a custom updater trust_file' 'trust_file is /srv/trust.json'

legacy_host no-legacy-user
grep -v '^our-runner:' "$TARGET/etc/passwd" > "$TEST_ROOT/passwd" && cat "$TEST_ROOT/passwd" > "$TARGET/etc/passwd"
refuses_unchanged 'legacy paths without the our-runner user' 'manual recovery'

legacy_host customised-update-files
LEGACY_STATE=$(legacy_layout "$TARGET/var/lib/our-runner")
LEGACY_OPT=$(fake_snapshot "$TARGET/opt/our-runner")
sed -i 's/^retain_versions: 3$/retain_versions: 5/' "$TARGET/etc/our-runner/updater.yaml"
printf '%s\n' '{"keys":[]}' > "$TARGET/etc/our-runner/update-trust.json"
OUTPUT=$(run_installer 2>&1) || fail "adoption with customised update files failed: $OUTPUT"
EXPECT_KEPT_UPDATE_FILES=1
assert_adopted 'customised update files'
EXPECT_KEPT_UPDATE_FILES=0
for expected in 'kept the customised /etc/meltora-runner/updater.yaml as it is' \
    'automatic updates: off (stable). Turn on with: sudo meltora-runner auto-update on' \
    'warning: kept the customised /etc/meltora-runner/update-trust.json; it is not a trust file shipped by a meltora-runner release'; do
    printf '%s\n' "$OUTPUT" | grep -Fqx "$expected" || fail "adoption with customised update files is missing: $expected
$OUTPUT"
done

legacy_host custom-state-dir
printf '%s\n' 'control_plane_url: https://app.example.test' 'state_dir: /srv/runner-state' > "$TARGET/etc/our-runner/config.yaml"
OUTPUT=$(run_installer 2>&1) || fail "adoption with a custom state_dir failed: $OUTPUT"
grep -Fqx 'state_dir: /srv/runner-state' "$TARGET/etc/meltora-runner/config.yaml" || fail 'custom state_dir was not kept as-is'
printf '%s\n' "$OUTPUT" | grep -Fq 'state_dir is /srv/runner-state' || fail "custom state_dir was not reported: $OUTPUT"

fails_restored() {
    hook=$1
    legacy_host "fail-$hook${3:+-preset-modes}" "${2:-ab}"
    if [ -n "${3:-}" ]; then
        eval "$3"
    fi
    LEGACY=$(fake_snapshot "$TARGET")
    if INSTALL_TEST_HOOK="$hook:fail" run_installer > "$TEST_ROOT/out" 2>&1; then
        fail "failure injected at $hook was ignored"
    fi
    grep -Fq 'rolled back' "$TEST_ROOT/out" || fail "failure at $hook did not report the rollback: $(cat "$TEST_ROOT/out")"
    [ "$(fake_snapshot "$TARGET")" = "$LEGACY" ] || {
        fake_snapshot "$TARGET" > "$TEST_ROOT/after"
        printf '%s\n' "$LEGACY" > "$TEST_ROOT/before"
        diff "$TEST_ROOT/before" "$TEST_ROOT/after" >&2 || true
        fail "failure at $hook did not restore the exact legacy host"
    }
    no_meltora_paths "failure at $hook"
}

for step in 1 2 3 4 5 6 7 8; do
    for point in recorded 'done'; do
        fails_restored "step-$step-$point"
        [ "$step-$point" = 8-done ] || continue
        started_line=$(grep -Fnx 'systemctl enable --now meltora-runner-updater.socket' "$FAKE_LOG" | cut -d: -f1 | head -n 1)
        stopped_line=$(grep -Fnx 'systemctl stop meltora-runner-updater.socket' "$FAKE_LOG" | cut -d: -f1 | tail -n 1)
        [ -n "$started_line" ] && [ -n "$stopped_line" ] && [ "$stopped_line" -gt "$started_line" ] || \
            fail 'a rollback after adoption started the updater socket did not stop it'
    done
done
for hook in step-4-partial step-5-partial step-8-docker-host; do
    fails_restored "$hook"
done

fails_restored step-8-docker-host ab "chmod 0750 \"\$TARGET/etc/tmpfiles.d\" \"\$TARGET/etc/systemd/system\""

legacy_host custom-state-dir-failure
printf '%s\n' 'control_plane_url: https://app.example.test' 'state_dir: /srv/runner-state' > "$TARGET/etc/our-runner/config.yaml"
LEGACY=$(fake_snapshot "$TARGET")
if INSTALL_TEST_HOOK='step-8-docker-host:fail' run_installer >/dev/null 2>&1; then
    fail 'failure after a custom state_dir adoption was ignored'
fi
[ "$(fake_snapshot "$TARGET")" = "$LEGACY" ] || fail 'failure with a custom state_dir did not restore the legacy host'

legacy_host legacy-state-subdirectory
mkdir -p "$TARGET/var/lib/our-runner/state"
refuses_unchanged 'a legacy home that already has a state directory' '/var/lib/our-runner/state already exists'

legacy_host existing-dropin-directory
mkdir -p "$TARGET/etc/systemd/system/meltora-runner.service.d"
refuses_unchanged 'an existing meltora-runner.service.d' 'meltora-runner.service.d'

legacy_host existing-local-backup
printf '%s\n' stale > "$TARGET/var/lib/our-runner/runner.local.yaml.pre-meltora"
refuses_unchanged 'an existing runner.local.yaml.pre-meltora' 'runner.local.yaml.pre-meltora'

plant_victims() {
    mkdir -p "$TARGET/etc/victim-dir"
    chmod 0755 "$TARGET/etc/victim-dir"
    printf '%s\n' root-secret > "$TARGET/etc/victim-file"
    chmod 0600 "$TARGET/etc/victim-file"
    fake_chown "$TARGET" root:root "$TARGET/etc/victim-dir"
    fake_chown "$TARGET" root:root "$TARGET/etc/victim-file"
}

assert_victims_unchanged() {
    for expected in 'etc/victim-dir 755 0:0' 'etc/victim-file 600 0:0'; do
        path=${expected%% *}
        [ "$path $(/usr/bin/stat -c %a "$TARGET/$path") $(fake_owner_of "$TARGET/$path")" = "$expected" ] || \
            fail "$1: root followed a runner-owned link and changed $path"
    done
    [ "$(cat "$TARGET/etc/victim-file")" = root-secret ] || fail "$1: the root-owned file was rewritten"
    if grep -rqs root-secret "$TARGET/var/lib/meltora-runner" "$TARGET/var/lib/our-runner"; then
        fail "$1: root copied a root-owned file into the runner home"
    fi
}

for case in 'mkdir*meltora-runner/state|state|victim-dir' 'mkdir*meltora-runner/state|state|victim-file' \
    'cp*runner.local.yaml.pre-meltora*|state/runner.local.yaml|victim-file'; do
    when=${case%%|*}
    rest=${case#*|}
    child=${rest%%|*}
    victim=${rest#*|}
    legacy_host "swap-$(printf '%s' "$child-$victim" | tr '/' '-')"
    plant_victims
    if FAKE_SWAP="$when|$TARGET/var/lib/meltora-runner/$child|$TARGET/etc/$victim" run_installer > "$TEST_ROOT/out" 2>&1; then
        fail "adoption continued after $child was swapped for a link to $victim"
    fi
    grep -Fq 'rolled back' "$TEST_ROOT/out" || fail "the swap of $child did not roll back: $(cat "$TEST_ROOT/out")"
    assert_victims_unchanged "adoption with $child swapped for a link to $victim"
done

legacy_host planted-local-link
plant_victims
rm -f "$TARGET/var/lib/our-runner/runner.local.yaml"
ln -s "$TARGET/etc/victim-file" "$TARGET/var/lib/our-runner/runner.local.yaml"
refuses_unchanged 'a runner.local.yaml that is a link' 'runner.local.yaml is not a regular file'
assert_victims_unchanged 'a planted runner.local.yaml link'

legacy_host root-owned-local
fake_chown "$TARGET" root:root "$TARGET/var/lib/our-runner/runner.local.yaml"
refuses_unchanged 'a root-owned runner.local.yaml' 'runner.local.yaml is not owned by our-runner'

legacy_host rootless-adoption regular
printf '%s\n' 'someone:100000:65536' > "$TARGET/etc/subuid"
printf '%s\n' 'someone:100000:65536' > "$TARGET/etc/subgid"
: > "$FAKE_LOG"
INSTALL_FLAGS=--setup-rootless-docker run_installer > "$TEST_ROOT/out" 2>&1 || fail "rootless adoption failed: $(cat "$TEST_ROOT/out")"
for file in subuid subgid; do
    [ "$(cat "$TARGET/etc/$file")" = "$(printf '%s\n' 'someone:100000:65536' 'meltora-runner:165536:65536')" ] || \
        fail "rootless adoption did not allocate the next free range in /etc/$file: $(cat "$TARGET/etc/$file")"
done
grep -Fqx 'usermod --add-subuids 165536-231071 --add-subgids 165536-231071 meltora-runner' "$FAKE_LOG" || fail 'rootless adoption did not allocate 165536-231071'
grep -Fq 'dockerd-rootless-setuptool.sh install' "$FAKE_LOG" || fail 'rootless adoption did not run the rootless setup tool'
assert_dropin 'rootless adoption'

legacy_host no-rootless-adoption regular
: > "$FAKE_LOG"
INSTALL_FLAGS=--no-rootless-docker run_installer > "$TEST_ROOT/out" 2>&1 || fail "opt-out adoption failed: $(cat "$TEST_ROOT/out")"
[ ! -e "$TARGET/etc/systemd/system/meltora-runner.service.d" ] || fail 'opt-out adoption wrote a drop-in that waits for a Docker socket the installer did not create'
if grep -Eq 'dockerd-rootless-setuptool|docker info|^systemctl start user@' "$FAKE_LOG"; then
    fail "opt-out adoption set up rootless Docker: $(cat "$FAKE_LOG")"
fi
grep -Fq 'skipped the rootless Docker setup (--no-rootless-docker)' "$TEST_ROOT/out" || fail "opt-out adoption does not say what the operator must provide: $(cat "$TEST_ROOT/out")"

for hook in step-8-subids 'runuser*dockerd-rootless-setuptool.sh+install'; do
    legacy_host rootless-failure regular
    printf '%s\n' 'someone:100000:65536' > "$TARGET/etc/subuid"
    printf '%s\n' 'someone:100000:65536' > "$TARGET/etc/subgid"
    LEGACY=$(fake_snapshot "$TARGET")
    case "$hook" in
        step-*) INSTALL_FLAGS=--setup-rootless-docker INSTALL_TEST_HOOK="$hook:fail" run_installer > "$TEST_ROOT/out" 2>&1 && fail "rootless failure at $hook was ignored" ;;
        *) INSTALL_FLAGS=--setup-rootless-docker FAKE_FAIL="$hook" run_installer > "$TEST_ROOT/out" 2>&1 && fail "rootless failure at $hook was ignored" ;;
    esac
    grep -Fq 'rolled back' "$TEST_ROOT/out" || fail "rootless failure at $hook did not report the rollback: $(cat "$TEST_ROOT/out")"
    [ "$(fake_snapshot "$TARGET")" = "$LEGACY" ] || {
        fake_snapshot "$TARGET" > "$TEST_ROOT/after"
        printf '%s\n' "$LEGACY" > "$TEST_ROOT/before"
        diff "$TEST_ROOT/before" "$TEST_ROOT/after" >&2 || true
        fail "rootless failure at $hook did not restore the exact legacy host"
    }
    no_meltora_paths "rootless failure at $hook"
done

legacy_host rootless-kill regular
printf '%s\n' 'someone:100000:65536' > "$TARGET/etc/subuid"
printf '%s\n' 'someone:100000:65536' > "$TARGET/etc/subgid"
LEGACY=$(fake_snapshot "$TARGET")
if INSTALL_FLAGS=--setup-rootless-docker INSTALL_TEST_HOOK='step-8-subids:kill' run_installer >/dev/null 2>&1; then
    fail 'killed rootless run reported success'
fi
grep -Fq 'subuids=165536-231071' "$TARGET/$JOURNAL" || fail "the subordinate id allocation was not journaled before the kill: $(cat "$TARGET/$JOURNAL")"
if FAKE_ACTIVE_UNITS=our-runner.service run_installer > "$TEST_ROOT/out" 2>&1; then
    fail 'rerun after the rootless kill ignored the active runner'
fi
[ "$(fake_snapshot "$TARGET")" = "$LEGACY" ] || {
    fake_snapshot "$TARGET" > "$TEST_ROOT/after"
    printf '%s\n' "$LEGACY" > "$TEST_ROOT/before"
    diff "$TEST_ROOT/before" "$TEST_ROOT/after" >&2 || true
    fail 'rerun after the rootless kill did not release the subordinate ids and restore the legacy host'
}

for old_version in missing 1; do
    legacy_host "unfinished-journal-version-$old_version"
    if INSTALL_TEST_HOOK='step-5-done:kill' run_installer >/dev/null 2>&1; then
        fail "killed run for the version $old_version journal reported success"
    fi
    grep -v '^version=' "$TARGET/$JOURNAL" > "$TEST_ROOT/journal"
    if [ "$old_version" = missing ]; then
        cat "$TEST_ROOT/journal" > "$TARGET/$JOURNAL"
    else
        { printf '%s\n' "version=$old_version"; cat "$TEST_ROOT/journal"; } > "$TARGET/$JOURNAL"
    fi
    BEFORE=$(fake_snapshot "$TARGET")
    if run_installer > "$TEST_ROOT/out" 2>&1; then
        fail "an unfinished journal with version $old_version was accepted"
    fi
    grep -Fq 'written by an older installer' "$TEST_ROOT/out" || fail "the version $old_version journal refusal is not explained: $(cat "$TEST_ROOT/out")"
    grep -Fq 'manual recovery' "$TEST_ROOT/out" || fail "the version $old_version journal refusal gives no manual recovery: $(cat "$TEST_ROOT/out")"
    [ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail "the version $old_version journal refusal changed the host"
done

legacy_host empty-unfinished-journal
(umask 077 && : > "$TARGET/$JOURNAL")
OUTPUT=$(run_installer 2>&1) || fail "an empty journal left by a kill before its version was written was refused: $OUTPUT"
printf '%s\n' "$OUTPUT" | grep -Fq 'removed an empty adoption journal' || fail "the empty journal was not reported: $OUTPUT"
assert_adopted 'adoption after an empty unfinished journal'

for point in staged created; do
    legacy_host "journal-$point-kill"
    if INSTALL_TEST_HOOK="journal-$point:kill" run_installer >/dev/null 2>&1; then
        fail "killed run at journal-$point reported success"
    fi
    if [ "$point" = staged ]; then
        [ ! -e "$TARGET/$JOURNAL" ] || fail "a kill before the journal was moved into place left a journal: $(cat "$TARGET/$JOURNAL")"
    else
        [ "$(head -n 1 "$TARGET/$JOURNAL")" = version=2 ] || fail "the journal was in place without version=2: $(cat "$TARGET/$JOURNAL")"
        [ "$(/usr/bin/stat -c %a "$TARGET/$JOURNAL")" = 600 ] || fail 'the journal was in place without mode 0600'
    fi
    OUTPUT=$(run_installer 2>&1) || fail "rerun after the kill at journal-$point did not complete the adoption: $OUTPUT"
    assert_adopted "rerun after the kill at journal-$point"
    [ ! -e "$TARGET/$JOURNAL.new" ] || fail "rerun after the kill at journal-$point left the staged journal"
done

legacy_host fail-regular-binary regular
LEGACY=$(fake_snapshot "$TARGET")
if FAKE_FAIL='systemctl+enable+meltora-runner.service' run_installer >/dev/null 2>&1; then
    fail 'install failure on a pre-A/B host was ignored'
fi
[ "$(fake_snapshot "$TARGET")" = "$LEGACY" ] || fail 'install failure did not restore the regular /usr/bin/our-runner host'
[ ! -L "$TARGET/usr/bin/our-runner" ] && [ "$(cat "$TARGET/usr/bin/our-runner")" = legacy-regular-binary ] || fail 'regular legacy binary was not restored'

legacy_host adopt-regular-binary regular
LEGACY_STATE=$(legacy_layout "$TARGET/var/lib/our-runner")
INSTALL_FLAGS=--no-rootless-docker run_installer >/dev/null 2>&1 || fail 'adoption of a pre-A/B host failed'
[ "$(readlink "$TARGET/usr/bin/our-runner")" = /opt/meltora-runner/current/meltora-runner ] || fail 'pre-A/B binary was not replaced by the compatibility link'
[ "$(cat "$TARGET/opt/meltora-runner/migration/legacy/usr-bin-our-runner")" = legacy-regular-binary ] || fail 'pre-A/B binary was not backed up'
[ -e "$TARGET/etc/systemd/system/.enabled/meltora-runner.service" ] || fail 'runner unit was not enabled to mirror the legacy state'
[ ! -e "$TARGET/etc/systemd/system/.enabled/meltora-runner-updater.service" ] || fail 'updater unit was enabled although the legacy one was not'
[ ! -e "$TARGET/var/lib/systemd/linger/meltora-runner" ] || fail 'linger was enabled although it was off'
if grep -F -- '--now' "$FAKE_LOG" | grep -q .; then
    fail 'adoption started the updater socket although the legacy socket was not enabled'
fi

LEGACY_PLACEHOLDER='job_image: registry.example.com/our-runner/job@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
OPERATOR_JOB_IMAGE='job_image: registry.operator.test/jobs/runner@sha256:1111111111111111111111111111111111111111111111111111111111111111'
CHOSEN_JOB_IMAGE=registry.mirror.test/team/runner-job@sha256:fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210

legacy_job_image() {
    printf '%s\n' 'isolation: docker' "$1" 'job_cpus: 4' >> "$TARGET/etc/our-runner/config.yaml"
}

adopted_job_image_lines() {
    grep -E '^(isolation|job_image|job_cpus):' "$TARGET/etc/meltora-runner/config.yaml"
}

legacy_host adopt-operator-job-image
legacy_job_image "$OPERATOR_JOB_IMAGE"
OUTPUT=$(run_installer 2>&1) || fail "adoption with an operator job_image failed: $OUTPUT"
[ "$(adopted_job_image_lines)" = "$(printf '%s\n' 'isolation: docker' "$OPERATOR_JOB_IMAGE" 'job_cpus: 4')" ] || \
    fail "adoption changed the operator's job_image: $(cat "$TARGET/etc/meltora-runner/config.yaml")"
if printf '%s\n' "$OUTPUT" | grep -Eq 'replaced the placeholder job_image|set job_image|warning'; then
    fail "adoption with an operator job_image reported a job_image change: $OUTPUT"
fi
printf '%s\n' "$OUTPUT" | grep -Fqx "kept job_image ${OPERATOR_JOB_IMAGE#job_image: } in /etc/meltora-runner/config.yaml; this release ships $RELEASED_JOB_IMAGE" || \
    fail "adoption kept the operator's job_image silently: $OUTPUT"

legacy_host adopt-operator-job-image-flag
legacy_job_image "$OPERATOR_JOB_IMAGE"
OUTPUT=$(INSTALL_JOB_IMAGE="$CHOSEN_JOB_IMAGE" run_installer 2>&1) || fail "adoption with --job-image failed: $OUTPUT"
[ "$(adopted_job_image_lines)" = "$(printf '%s\n' 'isolation: docker' "$OPERATOR_JOB_IMAGE" 'job_cpus: 4')" ] || \
    fail "adoption with --job-image changed the operator's job_image: $(cat "$TARGET/etc/meltora-runner/config.yaml")"
printf '%s\n' "$OUTPUT" | grep -Fq 'warning: --job-image was not applied' || fail "adoption with --job-image did not warn: $OUTPUT"

legacy_host adopt-placeholder-job-image
legacy_job_image "$LEGACY_PLACEHOLDER"
OUTPUT=$(run_installer 2>&1) || fail "adoption with the placeholder job_image failed: $OUTPUT"
[ "$(adopted_job_image_lines)" = "$(printf '%s\n' 'isolation: docker' "job_image: $RELEASED_JOB_IMAGE" 'job_cpus: 4')" ] || \
    fail "adoption did not replace the placeholder job_image: $(cat "$TARGET/etc/meltora-runner/config.yaml")"
grep -Fqx 'state_dir: /var/lib/meltora-runner/state' "$TARGET/etc/meltora-runner/config.yaml" || fail 'adoption lost the rewritten state_dir'
grep -Fqx "$LEGACY_PLACEHOLDER" "$TARGET/etc/meltora-runner/config.yaml.pre-meltora" || fail 'the adoption backup does not hold the legacy job_image'
[ ! -e "$TARGET/etc/meltora-runner/config.yaml.pre-install" ] || fail 'adoption left the config.yaml install backup'
printf '%s\n' "$OUTPUT" | grep -Fq "replaced the placeholder job_image in /etc/meltora-runner/config.yaml with $RELEASED_JOB_IMAGE" || \
    fail "adoption did not report the replaced job_image: $OUTPUT"

legacy_host fail-placeholder-job-image
legacy_job_image "$LEGACY_PLACEHOLDER"
LEGACY=$(fake_snapshot "$TARGET")
if FAKE_FAIL='systemctl+daemon-reload' run_installer >/dev/null 2>&1; then
    fail 'adoption failure after the job_image replacement was ignored'
fi
[ "$(fake_snapshot "$TARGET")" = "$LEGACY" ] || fail 'a failed adoption did not restore the legacy config.yaml with its placeholder job_image'

for point in 1-recorded 1-done 2-recorded 2-done 3-recorded 3-done 4-recorded 4-partial 4-done 5-recorded 5-partial 5-done 6-recorded 6-done 7-recorded 7-done \
    8-recorded 8-docker-host 8-done; do
    legacy_host "kill-$point"
    LEGACY=$(fake_snapshot "$TARGET")
    LEGACY_STATE=$(legacy_layout "$TARGET/var/lib/our-runner")
    LEGACY_OPT=$(fake_snapshot "$TARGET/opt/our-runner")
    if INSTALL_TEST_HOOK="step-$point:kill" run_installer >/dev/null 2>&1; then
        fail "killed run at $point reported success"
    fi
    [ -f "$TARGET/$JOURNAL" ] || fail "killed run at $point left no journal"
    if grep -Fqx committed "$TARGET/$JOURNAL"; then
        fail "killed run at $point committed the journal"
    fi
    if FAKE_ACTIVE_UNITS=our-runner.service run_installer > "$TEST_ROOT/out" 2>&1; then
        fail "rerun after the kill at $point ignored the active runner"
    fi
    grep -Fq 'rolled back' "$TEST_ROOT/out" || fail "rerun after the kill at $point did not roll back first: $(cat "$TEST_ROOT/out")"
    [ "$(fake_snapshot "$TARGET")" = "$LEGACY" ] || {
        fake_snapshot "$TARGET" > "$TEST_ROOT/after"
        printf '%s\n' "$LEGACY" > "$TEST_ROOT/before"
        diff "$TEST_ROOT/before" "$TEST_ROOT/after" >&2 || true
        fail "rerun after the kill at $point did not restore the legacy host"
    }
    INSTALL_TEST_HOOK="step-$point:kill" run_installer >/dev/null 2>&1 || true
    OUTPUT=$(run_installer 2>&1) || fail "rerun after the kill at $point did not complete the adoption: $OUTPUT"
    assert_adopted "rerun after the kill at $point"
done

printf 'legacy adoption tests passed\n'
