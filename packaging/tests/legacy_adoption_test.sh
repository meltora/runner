#!/bin/sh
set -eu
umask 022

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/../.." && pwd)
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT HUP INT TERM

. "$SCRIPT_DIR/install_fakes.sh"

PACKAGE="$TEST_ROOT/package"
fake_package "$PACKAGE" production true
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
    PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" \
    DESTDIR="$TARGET" \
    sh "$INSTALLER" --version 0.5.0 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater"
}

state_listing() {
    (cd "$1" && find . -type f -print | LC_ALL=C sort | while IFS= read -r file; do
        printf '%s %s\n' "$file" "$(cksum < "$file")"
    done)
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
    for expected in 'etc/meltora-runner 750 0:991' 'var/lib/meltora-runner 700 991:991' \
        'var/lib/meltora-runner-updater 700 0:0' 'var/log/meltora-runner 700 991:991'; do
        directory=${expected%% *}
        [ "$directory $(/usr/bin/stat -c %a "$TARGET/$directory") $(fake_owner_of "$TARGET/$directory")" = "$expected" ] || \
            fail "$context: $directory is not $expected"
    done
    [ "$(state_listing "$TARGET/var/lib/meltora-runner")" = "$LEGACY_STATE" ] || fail "$context: runner state is not byte-identical after the move"
    [ "$(cat "$TARGET/var/lib/meltora-runner-updater/state.json")" = transaction ] || fail "$context: updater state was not moved"
    [ "$(cat "$TARGET/var/log/meltora-runner/runner.log")" = log-line ] || fail "$context: logs were not moved"
    [ "$(cat "$TARGET/etc/meltora-runner/config.yaml")" = "$(printf '%s\n' \
        'control_plane_url: https://app.example.test' \
        'state_dir: /var/lib/meltora-runner' \
        'agent_pack_trust_file: /etc/meltora-runner/agent-pack-trust.json' \
        'workspace_root: /var/lib/meltora-runner/workspaces' \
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
LEGACY_STATE=$(state_listing "$TARGET/var/lib/our-runner")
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
if grep -Eq '^systemctl (start|restart) meltora|--now' "$FAKE_LOG"; then
    fail 'adoption started a service'
fi
if grep -q '^useradd' "$FAKE_LOG"; then
    fail 'adoption created a new user instead of renaming'
fi
for expected in \
    'moved /var/lib/our-runner to /var/lib/meltora-runner' \
    'moved /etc/our-runner to /etc/meltora-runner' \
    'renamed the user and group our-runner to meltora-runner (UID 991 and GID 991 unchanged)' \
    'sudo -u meltora-runner XDG_RUNTIME_DIR=/run/user/991 DOCKER_HOST=unix:///run/user/991/docker.sock meltora-runner doctor --config /etc/meltora-runner/config.yaml' \
    'sudo systemctl start meltora-runner' \
    'automatic updates: on (production). Turn off with: sudo meltora-runner auto-update off'; do
    printf '%s\n' "$OUTPUT" | grep -Fq "$expected" || fail "adoption output is missing: $expected
$OUTPUT"
done

legacy_host subids-renamed-by-usermod
LEGACY_STATE=$(state_listing "$TARGET/var/lib/our-runner")
LEGACY_OPT=$(fake_snapshot "$TARGET/opt/our-runner")
FAKE_USERMOD_RENAMES_SUBIDS=1 run_installer >/dev/null 2>&1 || fail 'adoption failed when usermod renamed the subordinate ids'
assert_adopted 'usermod-renamed subordinate ids'

PLAIN_HOST="$TEST_ROOT/plain"
fake_host_root "$PLAIN_HOST"
PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" DESTDIR="$PLAIN_HOST" \
    sh "$INSTALLER" --version 0.5.0 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater" >/dev/null
PLAIN_UPGRADE=$(PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" DESTDIR="$PLAIN_HOST" \
    sh "$INSTALLER" --version 0.5.0 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater" 2>&1)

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
LEGACY_STATE=$(state_listing "$TARGET/var/lib/our-runner")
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

for step in 1 2 3 4 5 6 7; do
    for point in recorded 'done'; do
        legacy_host "fail-$step-$point"
        LEGACY=$(fake_snapshot "$TARGET")
        if INSTALL_TEST_HOOK="step-$step-$point:fail" run_installer > "$TEST_ROOT/out" 2>&1; then
            fail "failure injected at step $step ($point) was ignored"
        fi
        grep -Fq 'rolled back' "$TEST_ROOT/out" || fail "failure at step $step ($point) did not report the rollback: $(cat "$TEST_ROOT/out")"
        [ "$(fake_snapshot "$TARGET")" = "$LEGACY" ] || {
            fake_snapshot "$TARGET" > "$TEST_ROOT/after"
            printf '%s\n' "$LEGACY" > "$TEST_ROOT/before"
            diff "$TEST_ROOT/before" "$TEST_ROOT/after" >&2 || true
            fail "failure at step $step ($point) did not restore the exact legacy host"
        }
        no_meltora_paths "failure at step $step ($point)"
    done
done

legacy_host fail-partial-move
LEGACY=$(fake_snapshot "$TARGET")
if INSTALL_TEST_HOOK='step-4-partial:fail' run_installer >/dev/null 2>&1; then
    fail 'failure during the directory moves was ignored'
fi
[ "$(fake_snapshot "$TARGET")" = "$LEGACY" ] || fail 'failure during the directory moves did not restore the legacy host'

legacy_host fail-regular-binary regular
LEGACY=$(fake_snapshot "$TARGET")
if FAKE_FAIL='systemctl+enable+meltora-runner.service' run_installer >/dev/null 2>&1; then
    fail 'install failure on a pre-A/B host was ignored'
fi
[ "$(fake_snapshot "$TARGET")" = "$LEGACY" ] || fail 'install failure did not restore the regular /usr/bin/our-runner host'
[ ! -L "$TARGET/usr/bin/our-runner" ] && [ "$(cat "$TARGET/usr/bin/our-runner")" = legacy-regular-binary ] || fail 'regular legacy binary was not restored'

legacy_host adopt-regular-binary regular
LEGACY_STATE=$(state_listing "$TARGET/var/lib/our-runner")
run_installer >/dev/null 2>&1 || fail 'adoption of a pre-A/B host failed'
[ "$(readlink "$TARGET/usr/bin/our-runner")" = /opt/meltora-runner/current/meltora-runner ] || fail 'pre-A/B binary was not replaced by the compatibility link'
[ "$(cat "$TARGET/opt/meltora-runner/migration/legacy/usr-bin-our-runner")" = legacy-regular-binary ] || fail 'pre-A/B binary was not backed up'
[ -e "$TARGET/etc/systemd/system/.enabled/meltora-runner.service" ] || fail 'runner unit was not enabled to mirror the legacy state'
[ ! -e "$TARGET/etc/systemd/system/.enabled/meltora-runner-updater.service" ] || fail 'updater unit was enabled although the legacy one was not'
[ ! -e "$TARGET/var/lib/systemd/linger/meltora-runner" ] || fail 'linger was enabled although it was off'

for point in 1-recorded 1-done 2-recorded 2-done 3-recorded 3-done 4-recorded 4-partial 4-done 5-recorded 5-done 6-recorded 6-done 7-recorded 7-done; do
    legacy_host "kill-$point"
    LEGACY=$(fake_snapshot "$TARGET")
    LEGACY_STATE=$(state_listing "$TARGET/var/lib/our-runner")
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
