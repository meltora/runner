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
SHIPPED_UPDATER="$PACKAGE/packaging/updater.yaml"
ON_LINE='automatic updates: on (production). Turn off with: sudo meltora-runner auto-update off'
OFF_LINE='automatic updates: off (production). Turn on with: sudo meltora-runner auto-update on'

FAKE_BIN="$TEST_ROOT/bin"
PAYLOAD="$TEST_ROOT/payload"
FAKE_LOG="$TEST_ROOT/commands.log"
export FAKE_LOG
mkdir -p "$PAYLOAD"
fake_host_tools "$FAKE_BIN"

fail() {
    printf 'install test failed: %s\n' "$*" >&2
    exit 1
}

file_mode() {
    /usr/bin/stat -c '%a' "$1"
}

legacy_placeholder() {
    cat <<'EOF'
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
}

legacy_trust() {
    printf '%s\n' '{' '  "schema_version": 1,' '  "signature_threshold": 1,' '  "keys": []' '}'
}

shipped_rendering() {
    sed "s/^enabled: true\$/enabled: $1/" "$SHIPPED_UPDATER"
}

assert_config_file() {
    path="$TARGET/etc/meltora-runner/$1"
    [ "$(file_mode "$path") $(fake_owner_of "$path")" = '640 0:991' ] || \
        fail "$2: $1 is $(file_mode "$path") $(fake_owner_of "$path"), not 0640 root:meltora-runner"
}

assert_updater_config() {
    assert_config_file updater.yaml "$2"
    [ "$(cat "$TARGET/etc/meltora-runner/updater.yaml")" = "$1" ] || \
        fail "$2: updater.yaml is not the expected content: $(cat "$TARGET/etc/meltora-runner/updater.yaml")"
}

assert_output_line() {
    printf '%s\n' "$1" | grep -Fqx "$2" || fail "$3: output is missing '$2': $1"
}

write_host_file() {
    path="$TARGET/etc/meltora-runner/$1"
    cat > "$path"
    chmod "$2" "$path"
    fake_chown "$TARGET" root:root "$path"
}

cat > "$PAYLOAD/meltora-runner" <<'EOF'
#!/bin/sh
exit 0
EOF
cat > "$PAYLOAD/meltora-runner-updater" <<'EOF'
#!/bin/sh
exit 0
EOF
chmod 0755 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater"

new_host() {
    TARGET="$TEST_ROOT/$1"
    fake_host_root "$TARGET"
    : > "$FAKE_LOG"
}

run_installer() {
    PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" \
    DESTDIR="$TARGET" \
    sh "$INSTALLER" "$@" "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater"
}

new_host fresh
OUTPUT=$(run_installer --version 1.2.3)

SLOT="$TARGET/opt/meltora-runner/versions/1.2.3"
[ -f "$SLOT/meltora-runner" ] && [ ! -L "$SLOT/meltora-runner" ] || fail 'runner binary was not installed in the version slot'
[ -f "$SLOT/meltora-runner-updater" ] && [ ! -L "$SLOT/meltora-runner-updater" ] || fail 'updater binary was not installed in the version slot'
[ "$(readlink "$TARGET/opt/meltora-runner/current")" = /opt/meltora-runner/versions/1.2.3 ] || fail 'current slot is not an atomic absolute link'
[ "$(readlink "$TARGET/opt/meltora-runner/updater-current")" = /opt/meltora-runner/versions/1.2.3/meltora-runner-updater ] || fail 'recovery updater is not pinned to the initial slot'
[ "$(readlink "$TARGET/usr/bin/meltora-runner")" = /opt/meltora-runner/current/meltora-runner ] || fail '/usr/bin/meltora-runner link is incorrect'
[ "$(file_mode "$TARGET/etc/meltora-runner")" = 750 ] || fail 'configuration directory is not mode 0750'
[ "$(file_mode "$TARGET/var/lib/meltora-runner")" = 700 ] || fail 'runner home directory is not mode 0700'
[ "$(file_mode "$TARGET/var/lib/meltora-runner/state")" = 700 ] || fail 'runner state directory is not mode 0700'
[ "$(fake_owner_of "$TARGET/var/lib/meltora-runner/state")" = 991:991 ] || fail 'runner state directory is not owned by meltora-runner'
grep -Fqx 'state_dir: /var/lib/meltora-runner/state' "$TARGET/etc/meltora-runner/config.yaml" || fail 'the created config.yaml does not keep the state in a subdirectory of the runner home'
assert_dropin() {
    dropin="$TARGET/etc/systemd/system/meltora-runner.service.d/docker-host.conf"
    [ "$(file_mode "$dropin") $(fake_owner_of "$dropin")" = '644 0:0' ] || fail "$1: docker-host.conf is not 0644 root:root"
    [ "$(cat "$dropin")" = "$(printf '%s\n' '[Unit]' 'Wants=user@991.service' 'After=user@991.service' '' '[Service]' \
        'Environment=XDG_RUNTIME_DIR=/run/user/991' 'Environment=DOCKER_HOST=unix:///run/user/991/docker.sock' \
        'BindPaths=-/run/user/991' 'TimeoutStartSec=120' \
        "ExecStartPre=/usr/bin/timeout 90 /bin/sh -c 'until /usr/bin/timeout 10 docker --host unix:///run/user/991/docker.sock version >/dev/null 2>&1; do sleep 2; done'")" ] || \
        fail "$1: docker-host.conf does not name the runner UID or wait for a Docker API answer: $(cat "$dropin")"
}
assert_dropin 'fresh install'
[ "$(file_mode "$TARGET/var/lib/meltora-runner-updater")" = 700 ] || fail 'updater state directory is not mode 0700'
[ "$(file_mode "$TARGET/var/log/meltora-runner")" = 700 ] || fail 'log directory is not mode 0700'
[ "$(file_mode "$TARGET/opt/meltora-runner/migration")" = 700 ] || fail 'migration directory is not mode 0700'
[ "$(fake_owner_of "$TARGET/etc/meltora-runner")" = 0:991 ] || fail 'configuration directory is not owned by root:meltora-runner'
[ "$(fake_owner_of "$TARGET/var/lib/meltora-runner")" = 991:991 ] || fail 'runner state directory is not owned by meltora-runner'
[ "$(fake_owner_of "$TARGET/var/log/meltora-runner")" = 991:991 ] || fail 'log directory is not owned by meltora-runner'
[ "$(file_mode "$TARGET/etc/meltora-runner/config.yaml")" = 640 ] || fail 'runner configuration is not mode 0640'
cmp -s "$REPO_ROOT/config.example.yaml" "$TARGET/etc/meltora-runner/config.yaml" || fail 'runner configuration was not created from the example'
assert_updater_config "$(cat "$SHIPPED_UPDATER")" 'fresh production install'
grep -Fqx 'enabled: true' "$TARGET/etc/meltora-runner/updater.yaml" || fail 'automatic updates are not on by default for production'
assert_config_file update-trust.json 'fresh production install'
cmp -s "$REPO_ROOT/packaging/update-trust.json" "$TARGET/etc/meltora-runner/update-trust.json" || fail 'installer fabricated a release trust key'
assert_output_line "$OUTPUT" "$ON_LINE" 'fresh production install'
if printf '%s\n' "$OUTPUT" | grep -Fq 'fail-closed'; then
    fail "fresh install output still says updates are fail-closed: $OUTPUT"
fi
for unit in meltora-runner.service meltora-runner-updater.service meltora-runner-updater.socket; do
    cmp -s "$REPO_ROOT/packaging/systemd/$unit" "$TARGET/etc/systemd/system/$unit" || fail "$unit was not installed"
    [ -e "$TARGET/etc/systemd/system/.enabled/$unit" ] || fail "$unit was not enabled"
done
cmp -s "$REPO_ROOT/packaging/tmpfiles/meltora-runner-updater.conf" "$TARGET/etc/tmpfiles.d/meltora-runner-updater.conf" || fail 'tmpfiles entry was not installed'
[ "$(readlink "$TARGET/etc/systemd/system/our-runner.service")" = meltora-runner.service ] || fail 'enabling the runner did not create the our-runner.service alias'
grep -q '^meltora-runner:x:991:991::/var/lib/meltora-runner:/usr/sbin/nologin$' "$TARGET/etc/passwd" || fail 'system user meltora-runner was not created'
grep -Fqx 'useradd --system --home-dir /var/lib/meltora-runner --shell /usr/sbin/nologin meltora-runner' "$FAKE_LOG" || fail 'useradd was not called for meltora-runner'
grep -Fqx 'systemctl enable --now meltora-runner-updater.socket' "$FAKE_LOG" || fail 'updater socket was not started'
LEGACY_PATHS=$(cd "$TARGET" && find . -name '*our-runner*' ! -path './etc/systemd/system/our-runner.service')
[ -z "$LEGACY_PATHS" ] || fail "fresh install created legacy paths: $LEGACY_PATHS"
if grep -Eq '^(groupmod|usermod -l)' "$FAKE_LOG"; then
    fail 'fresh install renamed accounts'
fi
RUNUSER_PREFIX='runuser -u meltora-runner -- env HOME=/var/lib/meltora-runner XDG_RUNTIME_DIR=/run/user/991 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/991/bus PATH=/usr/sbin:/usr/bin:/sbin:/bin'
assert_rootless_ran() {
    grep -Fqx 'loginctl enable-linger meltora-runner' "$FAKE_LOG" || fail "$1: linger was not enabled for meltora-runner"
    grep -Fqx 'systemctl start user@991.service' "$FAKE_LOG" || fail "$1: the user manager of meltora-runner was not started"
    grep -Fqx "$RUNUSER_PREFIX $FAKE_BIN/dockerd-rootless-setuptool.sh install" "$FAKE_LOG" || fail "$1: the rootless setup tool did not run as meltora-runner: $(cat "$FAKE_LOG")"
    grep -Fqx "$RUNUSER_PREFIX env DOCKER_HOST=unix:///run/user/991/docker.sock docker info --format {{json .SecurityOptions}}" "$FAKE_LOG" || \
        fail "$1: rootless Docker was not verified as meltora-runner"
}
assert_rootless_ran 'fresh install without flags'
for file in subuid subgid; do
    [ "$(cat "$TARGET/etc/$file")" = 'meltora-runner:100000:65536' ] || fail "fresh install did not allocate /etc/$file: $(cat "$TARGET/etc/$file")"
done
assert_output_line "$OUTPUT" 'rootless Docker is running for meltora-runner at unix:///run/user/991/docker.sock' 'fresh install without flags'
if grep -q '^apt-get\|apt-get ' "$FAKE_LOG"; then
    fail 'fresh install ran apt-get although every rootless tool was present'
fi
[ ! -e "$TARGET/var/lib/meltora-runner-adoption.journal" ] || fail 'fresh install wrote an adoption journal'
printf '%s\n' "$OUTPUT" | grep -Fqx 'installed meltora-runner in /opt/meltora-runner/versions/1.2.3' || fail "install output is missing the installed line: $OUTPUT"
NEXT_STEPS=$(printf '%s\n' 'next steps:' \
    '  1. sudo meltora-runner enroll      (paste the one-time code from the dashboard)' \
    '  2. sudo meltora-runner configure' \
    '  3. sudo meltora-runner start' \
    'step-by-step guide: https://github.com/meltora/runner/blob/main/docs/setup.md')
[ "$(printf '%s\n' "$OUTPUT" | sed -n '/^next steps:$/,$p')" = "$NEXT_STEPS" ] || \
    fail "fresh install next steps are not enroll, configure and start: $OUTPUT"
if printf '%s\n' "$OUTPUT" | grep -Eq 'our-runner|runuser|XDG_RUNTIME_DIR|DOCKER_HOST=|edit /etc/meltora-runner/config.yaml|edit control_plane_url'; then
    fail "install output still names our-runner or gives a manual incantation: $OUTPUT"
fi

printf '%s\n' operator-updater-config > "$TARGET/etc/meltora-runner/updater.yaml"
BEFORE=$(fake_snapshot "$TARGET")
run_installer --version 1.2.3 >/dev/null
[ "$(cat "$TARGET/etc/meltora-runner/updater.yaml")" = operator-updater-config ] || fail 'updater configuration was overwritten'
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'reinstalling the same version changed the host'

printf '%s\n' changed >> "$PAYLOAD/meltora-runner"
if run_installer --version 1.2.3 >/dev/null 2>&1; then
    fail 'installer replaced an immutable version slot'
fi
sed -i.bak '$d' "$PAYLOAD/meltora-runner"
rm -f "$PAYLOAD/meltora-runner.bak"

if FAKE_FAIL='systemctl+daemon-reload' run_installer --version 2.0.0 >/dev/null 2>&1; then
    fail 'injected systemd failure was ignored'
fi
[ "$(readlink "$TARGET/opt/meltora-runner/current")" = /opt/meltora-runner/versions/1.2.3 ] || fail 'current link was not rolled back'
[ "$(readlink "$TARGET/opt/meltora-runner/updater-current")" = /opt/meltora-runner/versions/1.2.3/meltora-runner-updater ] || fail 'recovery updater link was not rolled back'
[ ! -e "$TARGET/opt/meltora-runner/versions/2.0.0" ] || fail 'failed version slot was not removed'
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'failed upgrade did not restore the prior host'

run_installer --version 2.0.0 >/dev/null
[ "$(readlink "$TARGET/opt/meltora-runner/current")" = /opt/meltora-runner/versions/2.0.0 ] || fail 'later runner slot was not installed'
[ "$(readlink "$TARGET/opt/meltora-runner/updater-current")" = /opt/meltora-runner/versions/1.2.3/meltora-runner-updater ] || fail 'installer promoted an unproven updater binary'

rm -f "$TARGET/opt/meltora-runner/updater-current"
ln -s '../../etc/passwd' "$TARGET/opt/meltora-runner/updater-current"
if run_installer --version 3.0.0 >/dev/null 2>&1; then
    fail 'unsafe updater-current target was accepted'
fi
rm -f "$TARGET/opt/meltora-runner/updater-current"
ln -s /opt/meltora-runner/versions/1.2.3/meltora-runner-updater "$TARGET/opt/meltora-runner/updater-current"

rm -f "$TARGET/usr/bin/meltora-runner"
ln -s /tmp/elsewhere "$TARGET/usr/bin/meltora-runner"
if run_installer --version 3.0.0 >/dev/null 2>&1; then
    fail 'unexpected /usr/bin/meltora-runner target was accepted'
fi
rm -f "$TARGET/usr/bin/meltora-runner"
ln -s /opt/meltora-runner/current/meltora-runner "$TARGET/usr/bin/meltora-runner"

if run_installer --version '../escape' >/dev/null 2>&1; then
    fail 'unsafe slot name was accepted'
fi

new_host first-install-failure
mkdir -p "$TARGET/etc/systemd/system" "$TARGET/etc/tmpfiles.d"
chmod 0700 "$TARGET/etc/tmpfiles.d"
chmod 0750 "$TARGET/usr/bin" "$TARGET/etc/systemd/system"
if FAKE_FAIL='systemctl+daemon-reload' run_installer --version 1.2.3 >/dev/null 2>&1; then
    fail 'injected first-install failure was ignored'
fi
for expected in 'etc/tmpfiles.d 700' 'usr/bin 750' 'etc/systemd/system 750'; do
    [ "${expected%% *} $(file_mode "$TARGET/${expected%% *}")" = "$expected" ] || \
        fail "failed first install did not restore the mode of ${expected%% *}: $(file_mode "$TARGET/${expected%% *}")"
done
for path in opt/meltora-runner/current opt/meltora-runner/updater-current opt/meltora-runner/versions/1.2.3 usr/bin/meltora-runner \
    etc/meltora-runner/config.yaml etc/meltora-runner/updater.yaml etc/meltora-runner/update-trust.json \
    etc/systemd/system/meltora-runner.service etc/systemd/system/meltora-runner-updater.service \
    etc/systemd/system/meltora-runner-updater.socket etc/tmpfiles.d/meltora-runner-updater.conf \
    etc/systemd/system/meltora-runner.service.d; do
    [ ! -e "$TARGET/$path" ] && [ ! -L "$TARGET/$path" ] || fail "failed first install left $path behind"
done
[ ! -e "$TARGET/etc/systemd/system/.enabled" ] || fail 'failed first install left units enabled'

new_host first-install-failure-owners
mkdir -p "$TARGET/etc/meltora-runner" "$TARGET/var/lib/meltora-runner" "$TARGET/var/log/meltora-runner"
chmod 0755 "$TARGET/etc/meltora-runner" "$TARGET/var/lib/meltora-runner" "$TARGET/var/log/meltora-runner"
fake_chown "$TARGET" 0:0 "$TARGET/etc/meltora-runner"
fake_chown "$TARGET" 1234:1234 "$TARGET/var/lib/meltora-runner"
fake_chown "$TARGET" 0:4321 "$TARGET/var/log/meltora-runner"
if FAKE_FAIL='systemctl+daemon-reload' run_installer --version 1.2.3 >/dev/null 2>&1; then
    fail 'injected first-install failure with existing directories was ignored'
fi
for expected in 'etc/meltora-runner 755 0:0' 'var/lib/meltora-runner 755 1234:1234' 'var/log/meltora-runner 755 0:4321'; do
    path=${expected%% *}
    [ "$path $(file_mode "$TARGET/$path") $(fake_owner_of "$TARGET/$path")" = "$expected" ] || \
        fail "failed first install did not restore the mode and owner of $path: $(file_mode "$TARGET/$path") $(fake_owner_of "$TARGET/$path")"
done

new_host ab-migration
mkdir -p "$TARGET/opt/meltora-runner/versions/1.0.0"
cp "$PAYLOAD/meltora-runner" "$TARGET/opt/meltora-runner/versions/1.0.0/meltora-runner"
cp "$PAYLOAD/meltora-runner-updater" "$TARGET/opt/meltora-runner/versions/1.0.0/meltora-runner-updater"
ln -s versions/1.0.0 "$TARGET/opt/meltora-runner/current"
run_installer --version 2.0.0 >/dev/null
[ "$(readlink "$TARGET/opt/meltora-runner/current")" = /opt/meltora-runner/versions/2.0.0 ] || fail 'A/B install did not install the candidate runner'
[ "$(readlink "$TARGET/opt/meltora-runner/updater-current")" = /opt/meltora-runner/versions/1.0.0/meltora-runner-updater ] || fail 'A/B install did not preserve the proven updater'

new_host relative-link
mkdir -p "$TARGET/opt/meltora-runner/versions/1.0.0"
cp "$PAYLOAD/meltora-runner" "$TARGET/opt/meltora-runner/versions/1.0.0/meltora-runner"
cp "$PAYLOAD/meltora-runner-updater" "$TARGET/opt/meltora-runner/versions/1.0.0/meltora-runner-updater"
ln -s versions/1.0.0 "$TARGET/opt/meltora-runner/current"
ln -s versions/1.0.0/meltora-runner-updater "$TARGET/opt/meltora-runner/updater-current"
run_installer --version 2.0.0 >/dev/null
[ "$(readlink "$TARGET/opt/meltora-runner/updater-current")" = /opt/meltora-runner/versions/1.0.0/meltora-runner-updater ] || fail 'relative updater link was not safely normalized'

assert_rootless_rolled_back() {
    [ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || {
        printf '%s\n' "$BEFORE" > "$TEST_ROOT/before"
        fake_snapshot "$TARGET" > "$TEST_ROOT/after"
        diff "$TEST_ROOT/before" "$TEST_ROOT/after" >&2 || true
        fail "$1 did not restore the host"
    }
    grep -Fqx 'systemctl stop user@991.service' "$FAKE_LOG" || fail "$1 did not stop the user manager it started"
}

new_host rootless
OUTPUT=$(run_installer --setup-rootless-docker --version 1.2.3)
assert_rootless_ran 'rootless setup without subordinate ids'
for file in subuid subgid; do
    [ "$(cat "$TARGET/etc/$file")" = 'meltora-runner:100000:65536' ] || fail "rootless setup did not allocate /etc/$file: $(cat "$TARGET/etc/$file")"
    [ "$(file_mode "$TARGET/etc/$file") $(fake_owner_of "$TARGET/etc/$file")" = '644 0:0' ] || fail "/etc/$file is not 0644 root:root"
done
grep -Fqx 'usermod --add-subuids 100000-165535 --add-subgids 100000-165535 meltora-runner' "$FAKE_LOG" || fail 'subordinate ids were not allocated with usermod'
assert_output_line "$OUTPUT" 'rootless Docker is running for meltora-runner at unix:///run/user/991/docker.sock' 'rootless setup'
assert_dropin 'rootless setup'

new_host rootless-busy-ranges
printf '%s\n' 'someone:100000:65536' 'other:231072:65536' > "$TARGET/etc/subuid"
printf '%s\n' 'someone:100000:65536' 'wide:500000:1000' > "$TARGET/etc/subgid"
chmod 0644 "$TARGET/etc/subuid" "$TARGET/etc/subgid"
run_installer --setup-rootless-docker --version 1.2.3 >/dev/null
grep -Fqx 'meltora-runner:501000:65536' "$TARGET/etc/subuid" || fail "subuid range overlaps another range: $(cat "$TARGET/etc/subuid")"
grep -Fqx 'meltora-runner:501000:65536' "$TARGET/etc/subgid" || fail "subgid range overlaps another range: $(cat "$TARGET/etc/subgid")"

new_host rootless-existing-ids
printf '%s\n' 'meltora-runner:300000:65536' > "$TARGET/etc/subuid"
printf '%s\n' 'meltora-runner:300000:65536' > "$TARGET/etc/subgid"
mkdir -p "$TARGET/var/lib/systemd/linger"
: > "$TARGET/var/lib/systemd/linger/meltora-runner"
run_installer --setup-rootless-docker --version 1.2.3 >/dev/null
if grep -q '^usermod' "$FAKE_LOG"; then fail 'rootless setup reallocated existing subordinate ids'; fi
if grep -q '^loginctl' "$FAKE_LOG"; then fail 'rootless setup re-enabled linger'; fi
[ "$(cat "$TARGET/etc/subuid")" = 'meltora-runner:300000:65536' ] || fail 'existing subuid entry changed'

new_host rootless-existing-ids-by-uid
printf '%s\n' '991:300000:65536' > "$TARGET/etc/subuid"
printf '%s\n' '991:300000:65536' > "$TARGET/etc/subgid"
chmod 0644 "$TARGET/etc/subuid" "$TARGET/etc/subgid"
run_installer --setup-rootless-docker --version 1.2.3 >/dev/null
if grep -q '^usermod' "$FAKE_LOG"; then fail 'rootless setup allocated ids although the runner UID already has entries'; fi
for file in subuid subgid; do
    [ "$(cat "$TARGET/etc/$file")" = '991:300000:65536' ] || fail "existing UID entry in /etc/$file changed: $(cat "$TARGET/etc/$file")"
done

new_host rootless-installed
mkdir -p "$TARGET/var/lib/meltora-runner/.config/systemd/user"
: > "$TARGET/var/lib/meltora-runner/.config/systemd/user/docker.service"
run_installer --setup-rootless-docker --version 1.2.3 >/dev/null
if grep -q 'dockerd-rootless-setuptool.sh install' "$FAKE_LOG"; then fail 'rootless setup reinstalled an existing rootless Docker'; fi
grep -Fq 'docker info' "$FAKE_LOG" || fail 'an existing rootless Docker was not verified'

new_host rootless-tool-fails
run_installer --no-rootless-docker --version 1.2.3 >/dev/null
BEFORE=$(fake_snapshot "$TARGET")
: > "$FAKE_LOG"
if FAKE_FAIL='runuser*dockerd-rootless-setuptool.sh+install' run_installer --setup-rootless-docker --version 2.0.0 > "$TEST_ROOT/out" 2>&1; then
    fail 'a failed rootless setup tool was ignored'
fi
grep -Fq 'dockerd-rootless-setuptool.sh install failed for meltora-runner' "$TEST_ROOT/out" || fail "a failed rootless setup is not reported: $(cat "$TEST_ROOT/out")"
assert_rootless_rolled_back 'a failed rootless setup tool'
grep -Fqx 'usermod --del-subuids 100000-165535 meltora-runner' "$FAKE_LOG" || fail 'the allocated subuid range was not released'

new_host rootless-not-rootless
run_installer --no-rootless-docker --version 1.2.3 >/dev/null
BEFORE=$(fake_snapshot "$TARGET")
: > "$FAKE_LOG"
if FAKE_DOCKER_ROOTLESS=0 run_installer --setup-rootless-docker --version 2.0.0 > "$TEST_ROOT/out" 2>&1; then
    fail 'a Docker daemon that is not rootless was accepted'
fi
grep -Fq 'Docker for meltora-runner is not running rootless' "$TEST_ROOT/out" || fail "a rootful Docker is not reported: $(cat "$TEST_ROOT/out")"
assert_rootless_rolled_back 'a Docker daemon that is not rootless'

for point in subids docker-host; do
    new_host "rootless-fail-$point"
    run_installer --no-rootless-docker --version 1.2.3 >/dev/null
    BEFORE=$(fake_snapshot "$TARGET")
    if INSTALL_TEST_HOOK="step-8-$point:fail" run_installer --setup-rootless-docker --version 2.0.0 >/dev/null 2>&1; then
        fail "failure injected at step-8-$point was ignored"
    fi
    [ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail "failure at step-8-$point did not restore the host"
done

new_host rootless-default-fails-after-start
run_installer --version 1.2.3 >/dev/null
BEFORE=$(fake_snapshot "$TARGET")
: > "$FAKE_LOG"
if FAKE_DOCKER_ROOTLESS=0 run_installer --version 2.0.0 > "$TEST_ROOT/out" 2>&1; then
    fail 'a default upgrade accepted a Docker daemon that is not rootless'
fi
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'a failed default upgrade did not restore the host'
if grep -Fqx 'systemctl stop user@991.service' "$FAKE_LOG"; then
    fail 'a failed upgrade stopped the user manager that was already running before it'
fi

new_host no-rootless
OUTPUT=$(run_installer --no-rootless-docker --version 1.2.3)
[ ! -e "$TARGET/etc/systemd/system/meltora-runner.service.d" ] || fail 'an opt-out install wrote a drop-in that waits for a Docker socket the installer did not create'
if grep -Eq '^(loginctl|usermod)|dockerd-rootless-setuptool|docker info|^systemctl start user@' "$FAKE_LOG"; then
    fail "an opt-out install set up rootless Docker: $(cat "$FAKE_LOG")"
fi
[ ! -e "$TARGET/etc/subuid" ] && [ ! -e "$TARGET/etc/subgid" ] || fail 'an opt-out install touched subordinate id files'
assert_output_line "$OUTPUT" 'skipped the rootless Docker setup (--no-rootless-docker); before starting, run a rootless Docker daemon for meltora-runner (UID 991) and point meltora-runner.service at it with a drop-in in /etc/systemd/system/meltora-runner.service.d/ that sets DOCKER_HOST and XDG_RUNTIME_DIR' 'opt-out install'
[ "$(printf '%s\n' "$OUTPUT" | sed -n '/^next steps:$/,$p')" = "$NEXT_STEPS" ] || fail "opt-out install next steps differ: $OUTPUT"

new_host no-rootless-keeps-dropin
run_installer --version 1.2.3 >/dev/null
OUTPUT=$(run_installer --no-rootless-docker --version 2.0.0)
assert_dropin 'opt-out upgrade'
assert_output_line "$OUTPUT" 'skipped the rootless Docker setup (--no-rootless-docker); kept /etc/systemd/system/meltora-runner.service.d/docker-host.conf' 'opt-out upgrade'

SYSTEM_PATH="$TEST_ROOT/system-path"
fake_system_path "$SYSTEM_PATH" dockerd-rootless-setuptool.sh newuidmap newgidmap docker runuser loginctl apt-get
LIMITED_BIN="$TEST_ROOT/limited-bin"
limited_host() {
    new_host "$1"
    shift
    rm -rf "$LIMITED_BIN"
    cp -R "$FAKE_BIN" "$LIMITED_BIN"
    for tool in "$@"; do rm -f "$LIMITED_BIN/$tool"; done
}
docker_repository() {
    mkdir -p "$TARGET/etc/apt/sources.list.d"
    printf '%s\n' "$2" > "$TARGET/etc/apt/sources.list.d/$1"
}
run_limited() {
    PATH="$LIMITED_BIN:$SYSTEM_PATH" FAKE_APT_BIN="$LIMITED_BIN" DESTDIR="$TARGET" \
        sh "$INSTALLER" "$@" "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater"
}
expect_prerequisite_refusal() {
    description=$1
    message=$2
    shift 2
    BEFORE=$(fake_snapshot "$TARGET")
    if run_limited "$@" --version 1.2.3 > "$TEST_ROOT/out" 2>&1; then
        fail "$description: the installer succeeded"
    fi
    grep -Fq -- "$message" "$TEST_ROOT/out" || fail "$description: missing '$message': $(cat "$TEST_ROOT/out")"
    grep -Fq 'nothing was changed' "$TEST_ROOT/out" || fail "$description: the refusal does not say nothing was changed: $(cat "$TEST_ROOT/out")"
    [ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail "$description: the refusal changed the host"
    if grep -q 'apt-get' "$FAKE_LOG"; then fail "$description: apt-get ran"; fi
}

limited_host apt-installs-rootless-extras dockerd-rootless-setuptool.sh newuidmap newgidmap
docker_repository docker.list 'deb [arch=amd64 signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu noble stable'
OUTPUT=$(run_limited --version 1.2.3) || fail "apt install of the rootless prerequisites failed: $OUTPUT"
grep -Fqx 'DEBIAN_FRONTEND=noninteractive apt-get install -y docker-ce-rootless-extras uidmap' "$FAKE_LOG" || \
    fail "apt-get did not install docker-ce-rootless-extras and uidmap non-interactively: $(cat "$FAKE_LOG")"
assert_output_line "$OUTPUT" 'installing docker-ce-rootless-extras uidmap with apt-get for rootless Docker (missing: dockerd-rootless-setuptool.sh newuidmap newgidmap)' 'apt install'
grep -Fqx "$RUNUSER_PREFIX $LIMITED_BIN/dockerd-rootless-setuptool.sh install" "$FAKE_LOG" || fail "the installed rootless setup tool did not run: $(cat "$FAKE_LOG")"
[ "$(sed -n '1p' "$FAKE_LOG")" = 'DEBIAN_FRONTEND=noninteractive apt-get install -y docker-ce-rootless-extras uidmap' ] || \
    fail "apt-get did not run before every other change: $(cat "$FAKE_LOG")"

limited_host apt-installs-uidmap-from-sources newuidmap newgidmap
docker_repository docker.sources "$(printf '%s\n' 'Types: deb' 'URIs: https://download.docker.com/linux/ubuntu' 'Suites: noble' 'Components: stable')"
run_limited --version 1.2.3 >/dev/null || fail 'apt install of uidmap failed'
grep -Fqx 'DEBIAN_FRONTEND=noninteractive apt-get install -y uidmap' "$FAKE_LOG" || fail "apt-get did not install only uidmap: $(cat "$FAKE_LOG")"

limited_host apt-install-fails dockerd-rootless-setuptool.sh
docker_repository docker.list 'deb https://download.docker.com/linux/ubuntu noble stable'
BEFORE=$(fake_snapshot "$TARGET")
if FAKE_FAIL='DEBIAN_FRONTEND=*apt-get*' run_limited --version 1.2.3 > "$TEST_ROOT/out" 2>&1; then
    fail 'a failed apt-get install was ignored'
fi
grep -Fq 'apt-get install -y docker-ce-rootless-extras failed' "$TEST_ROOT/out" || fail "a failed apt-get is not reported: $(cat "$TEST_ROOT/out")"
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'a failed apt-get install changed the host'

limited_host no-docker-repository dockerd-rootless-setuptool.sh
docker_repository ubuntu.list '# deb https://download.docker.com/linux/ubuntu noble stable'
expect_prerequisite_refusal 'no Docker apt repository' 'install Docker Engine from download.docker.com (https://docs.docker.com/engine/install/) and run: sudo apt-get install docker-ce-rootless-extras uidmap'

limited_host no-apt dockerd-rootless-setuptool.sh newuidmap newgidmap apt-get
expect_prerequisite_refusal 'a host without apt-get' 'this host has no apt-get'

limited_host no-docker docker dockerd-rootless-setuptool.sh
docker_repository docker.list 'deb https://download.docker.com/linux/ubuntu noble stable'
expect_prerequisite_refusal 'a host without the docker command' 'the docker command was not found'

limited_host no-loginctl loginctl
expect_prerequisite_refusal 'a host without loginctl' 'loginctl'

limited_host opt-out-without-tools dockerd-rootless-setuptool.sh newuidmap newgidmap docker loginctl apt-get
run_limited --no-rootless-docker --version 1.2.3 > "$TEST_ROOT/out" 2>&1 || fail "an opt-out install required the rootless tools: $(cat "$TEST_ROOT/out")"

new_host symlinked-root
mkdir -p "$TEST_ROOT/symlink-target"
ln -s "$TEST_ROOT/symlink-target" "$TARGET/opt/meltora-runner"
if run_installer --version 3.0.0 >/dev/null 2>&1; then
    fail 'symlinked installation root was accepted'
fi

new_host opt-out
OUTPUT=$(run_installer --no-auto-update --version 1.2.3)
assert_updater_config "$(shipped_rendering false)" 'fresh install with --no-auto-update'
assert_output_line "$OUTPUT" "$OFF_LINE" 'fresh install with --no-auto-update'
grep -Fqx 'systemctl enable --now meltora-runner-updater.socket' "$FAKE_LOG" || fail 'opt-out install did not start the updater socket for boot-time recovery'

STAGING_PACKAGE="$TEST_ROOT/staging-package"
fake_package "$STAGING_PACKAGE" staging false
new_host staging
OUTPUT=$(PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" DESTDIR="$TARGET" \
    sh "$STAGING_PACKAGE/packaging/install.sh" --version 1.2.3 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater")
assert_updater_config "$(cat "$STAGING_PACKAGE/packaging/updater.yaml")" 'fresh staging install'
grep -Fqx 'enabled: false' "$TARGET/etc/meltora-runner/updater.yaml" || fail 'a staging install turned automatic updates on'
assert_output_line "$OUTPUT" 'automatic updates: off (staging). Turn on with: sudo meltora-runner auto-update on' 'fresh staging install'

for upgrade in placeholder placeholder-opt-out; do
    new_host "upgrade-$upgrade"
    run_installer --version 1.2.3 >/dev/null
    legacy_placeholder | write_host_file updater.yaml 0600
    legacy_trust | write_host_file update-trust.json 0600
    if [ "$upgrade" = placeholder ]; then
        OUTPUT=$(run_installer --version 2.0.0)
        assert_updater_config "$(shipped_rendering true)" 'upgrade from the 0.4.x placeholder'
        assert_output_line "$OUTPUT" "$ON_LINE" 'upgrade from the 0.4.x placeholder'
    else
        OUTPUT=$(run_installer --no-auto-update --version 2.0.0)
        assert_updater_config "$(shipped_rendering false)" 'upgrade from the 0.4.x placeholder with --no-auto-update'
        assert_output_line "$OUTPUT" "$OFF_LINE" 'upgrade from the 0.4.x placeholder with --no-auto-update'
    fi
    assert_config_file update-trust.json "upgrade-$upgrade"
    cmp -s "$REPO_ROOT/packaging/update-trust.json" "$TARGET/etc/meltora-runner/update-trust.json" || fail "upgrade-$upgrade: the shipped 0.4.x trust file was not replaced"
    if printf '%s\n' "$OUTPUT" | grep -Fq 'kept'; then
        fail "upgrade-$upgrade reported a kept file: $OUTPUT"
    fi
    [ -z "$(cd "$TARGET/etc/meltora-runner" && find . -name '*.pre-install*')" ] || fail "upgrade-$upgrade left an install backup"
done

GUIDE_LINE='step-by-step guide: https://github.com/meltora/runner/blob/main/docs/setup.md'
new_host upgrade-enrolled
run_installer --version 1.2.3 >/dev/null
: > "$TARGET/var/lib/meltora-runner/state/identity.json"
OUTPUT=$(run_installer --version 2.0.0)
EXPECTED=$(printf '%s\n' 'next steps:' \
    '  1. sudo meltora-runner configure' \
    '  2. sudo meltora-runner start' \
    "$GUIDE_LINE")
[ "$(printf '%s\n' "$OUTPUT" | sed -n '/^next steps:$/,$p')" = "$EXPECTED" ] || \
    fail "an enrolled but unconfigured upgrade must not ask to enroll again: $OUTPUT"
: > "$TARGET/var/lib/meltora-runner/state/runner.local.yaml"
OUTPUT=$(run_installer --version 2.1.0)
EXPECTED=$(printf '%s\n' 'next steps:' \
    '  1. sudo systemctl restart meltora-runner   (loads the new version; this runner is already enrolled and configured)' \
    "$GUIDE_LINE")
[ "$(printf '%s\n' "$OUTPUT" | sed -n '/^next steps:$/,$p')" = "$EXPECTED" ] || \
    fail "an enrolled and configured upgrade must only ask for a restart: $OUTPUT"

new_host renamed-placeholder
run_installer --version 1.2.3 >/dev/null
legacy_placeholder | sed -e 's|/etc/our-runner/|/etc/meltora-runner/|' -e 's|^expected_runner_user: our-runner$|expected_runner_user: meltora-runner|' | \
    write_host_file updater.yaml 0600
run_installer --version 2.0.0 >/dev/null
assert_updater_config "$(shipped_rendering true)" 'upgrade from the adopted 0.4.x placeholder'

new_host operator-disabled
run_installer --version 1.2.3 >/dev/null
shipped_rendering false | write_host_file updater.yaml 0640
OUTPUT=$(run_installer --version 2.0.0)
assert_updater_config "$(shipped_rendering false)" 'upgrade with an operator-disabled 0.5.x file'
assert_output_line "$OUTPUT" "$OFF_LINE" 'upgrade with an operator-disabled 0.5.x file'

new_host shipped-renderings
run_installer --version 1.2.3 >/dev/null
for channel in production staging develop; do
    for enabled in true false; do
        sh "$REPO_ROOT/packaging/scripts/render-updater-config.sh" "$REPO_ROOT/packaging/updater.yaml.tmpl" \
            "$channel" "$enabled" https://updates.meltora.dev | write_host_file updater.yaml 0640
        OUTPUT=$(run_installer --version 1.2.3)
        assert_updater_config "$(shipped_rendering "$enabled")" "upgrade from the shipped $channel rendering with enabled: $enabled"
        if printf '%s\n' "$OUTPUT" | grep -Fq 'kept'; then
            fail "the shipped $channel rendering is missing from the installer's digest list: $OUTPUT"
        fi
    done
done

new_host customised
run_installer --version 1.2.3 >/dev/null
CUSTOM=$(sed 's/^retain_versions: 3$/retain_versions: 5/' "$SHIPPED_UPDATER")
printf '%s\n' "$CUSTOM" | write_host_file updater.yaml 0600
printf '%s\n' '{"schema_version":1,"signature_threshold":1,"keys":[]}' | write_host_file update-trust.json 0600
OUTPUT=$(run_installer --version 2.0.0 2>&1)
assert_updater_config "$CUSTOM" 'upgrade with a customised updater.yaml'
assert_config_file update-trust.json 'upgrade with a customised trust file'
[ "$(cat "$TARGET/etc/meltora-runner/update-trust.json")" = '{"schema_version":1,"signature_threshold":1,"keys":[]}' ] || fail 'a customised trust file was replaced'
assert_output_line "$OUTPUT" 'kept the customised /etc/meltora-runner/updater.yaml as it is' 'upgrade with a customised updater.yaml'
assert_output_line "$OUTPUT" "$ON_LINE" 'upgrade with a customised updater.yaml'
assert_output_line "$OUTPUT" 'warning: kept the customised /etc/meltora-runner/update-trust.json; it is not a trust file shipped by a meltora-runner release' 'upgrade with a customised trust file'
OUTPUT=$(run_installer --no-auto-update --version 2.0.0 2>&1)
assert_updater_config "$CUSTOM" 'opt-out upgrade with a customised updater.yaml'
assert_output_line "$OUTPUT" 'warning: --no-auto-update did not change the customised /etc/meltora-runner/updater.yaml; turn updates off with: sudo meltora-runner auto-update off' 'opt-out upgrade with a customised updater.yaml'

new_host failed-upgrade-restores-config
run_installer --version 1.2.3 >/dev/null
legacy_placeholder | write_host_file updater.yaml 0600
legacy_trust | write_host_file update-trust.json 0644
BEFORE=$(fake_snapshot "$TARGET")
if FAKE_FAIL='systemctl+daemon-reload' run_installer --version 2.0.0 >/dev/null 2>&1; then
    fail 'injected failure after the config replacement was ignored'
fi
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || {
    printf '%s\n' "$BEFORE" > "$TEST_ROOT/before"
    fake_snapshot "$TARGET" > "$TEST_ROOT/after"
    diff "$TEST_ROOT/before" "$TEST_ROOT/after" >&2 || true
    fail 'a failed upgrade did not restore updater.yaml and update-trust.json'
}

new_host failed-upgrade-restores-dropin
run_installer --version 1.2.3 >/dev/null
DROPIN_PATH="$TARGET/etc/systemd/system/meltora-runner.service.d/docker-host.conf"
chmod 0640 "$DROPIN_PATH"
fake_chown "$TARGET" root:meltora-runner "$DROPIN_PATH"
BEFORE=$(fake_snapshot "$TARGET")
if FAKE_FAIL='systemctl+daemon-reload' run_installer --version 2.0.0 >/dev/null 2>&1; then
    fail 'injected failure after the drop-in replacement was ignored'
fi
[ "$(file_mode "$DROPIN_PATH") $(fake_owner_of "$DROPIN_PATH")" = '640 0:991' ] || \
    fail "a failed upgrade restored the drop-in as $(file_mode "$DROPIN_PATH") $(fake_owner_of "$DROPIN_PATH"), not 0640 root:meltora-runner"
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'a failed upgrade did not restore the host with the saved drop-in'

new_host unknown-option
if run_installer --auto-update-off --version 1.2.3 >/dev/null 2>&1; then
    fail 'an unknown option was accepted'
fi

victim_host() {
    new_host "$1"
    run_installer --version 1.2.3 >/dev/null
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
        [ "$path $(file_mode "$TARGET/$path") $(fake_owner_of "$TARGET/$path")" = "$expected" ] || \
            fail "$1: root followed a runner-owned link and changed $path to $(file_mode "$TARGET/$path") $(fake_owner_of "$TARGET/$path")"
    done
    [ "$(cat "$TARGET/etc/victim-file")" = root-secret ] || fail "$1: the root-owned file was rewritten"
    if grep -rqs root-secret "$TARGET/var/lib/meltora-runner"; then
        fail "$1: root copied a root-owned file into the runner home"
    fi
}

for victim in victim-dir victim-file; do
    victim_host "planted-state-$victim"
    rm -rf "$TARGET/var/lib/meltora-runner/state"
    ln -s "$TARGET/etc/$victim" "$TARGET/var/lib/meltora-runner/state"
    if run_installer --version 1.2.3 > "$TEST_ROOT/out" 2>&1; then
        fail "a reinstall accepted a state directory that is a link to $victim"
    fi
    grep -Fq '/var/lib/meltora-runner/state is a symbolic link; refusing to continue' "$TEST_ROOT/out" || \
        fail "a planted state link to $victim was not reported as a link: $(cat "$TEST_ROOT/out")"
    if grep -Fq 'could not create' "$TEST_ROOT/out"; then
        fail "a planted state link to $victim was reported as a failed create: $(cat "$TEST_ROOT/out")"
    fi
    assert_victims_unchanged "planted state link to $victim"

    victim_host "swapped-state-$victim"
    if FAKE_SWAP="install*meltora-runner/state|$TARGET/var/lib/meltora-runner/state|$TARGET/etc/$victim" \
        run_installer --version 1.2.3 > "$TEST_ROOT/out" 2>&1; then
        fail "a reinstall continued after the state directory was swapped for a link to $victim"
    fi
    grep -Fq 'refusing to continue' "$TEST_ROOT/out" || fail "the swapped state directory was not reported: $(cat "$TEST_ROOT/out")"
    assert_victims_unchanged "state swapped for a link to $victim"

    victim_host "late-swapped-state-$victim"
    if FAKE_SWAP="chown*meltora-runner/state*|$TARGET/var/lib/meltora-runner/state|$TARGET/etc/$victim" \
        run_installer --version 1.2.3 > "$TEST_ROOT/out" 2>&1; then
        [ "$(file_mode "$TARGET/var/lib/meltora-runner/state") $(fake_owner_of "$TARGET/var/lib/meltora-runner/state")" = '700 991:991' ] || \
            fail "a reinstall succeeded without a real meltora-runner state directory"
    fi
    assert_victims_unchanged "state swapped for a link to $victim just before root changed its owner"
done

new_host herdr-kept
run_installer --version 1.2.3 >/dev/null
HERDR_UNIT="$TARGET/etc/systemd/system/meltora-runner-herdr.service"
HERDR_DROPIN="$TARGET/etc/systemd/system/meltora-runner.service.d/herdr.conf"
sed -e 's#{{HERDR_BINARY}}#/usr/local/bin/herdr#' -e 's#{{RUNNER_UID}}#991#g' \
    "$REPO_ROOT/packaging/systemd/meltora-runner-herdr.service" > "$HERDR_UNIT"
cp "$REPO_ROOT/packaging/systemd/meltora-runner.service.d/herdr.conf" "$HERDR_DROPIN"
HERDR_UNIT_BEFORE=$(cat "$HERDR_UNIT")
HERDR_DROPIN_BEFORE=$(cat "$HERDR_DROPIN")
BEFORE=$(fake_snapshot "$TARGET")
run_installer --version 1.2.3 >/dev/null
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'reinstalling changed a host that runs herdr'
if FAKE_FAIL='systemctl+daemon-reload' run_installer --version 2.0.0 >/dev/null 2>&1; then
    fail 'injected systemd failure was ignored on a host that runs herdr'
fi
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'a failed upgrade did not restore a host that runs herdr'
run_installer --version 2.0.0 >/dev/null
[ "$(cat "$HERDR_UNIT")" = "$HERDR_UNIT_BEFORE" ] || fail 'an upgrade changed meltora-runner-herdr.service'
[ "$(cat "$HERDR_DROPIN")" = "$HERDR_DROPIN_BEFORE" ] || fail 'an upgrade changed the herdr drop-in'
assert_dropin 'upgrade with herdr'
rm -f "$HERDR_UNIT" "$HERDR_DROPIN"
BEFORE=$(fake_snapshot "$TARGET")
run_installer --version 2.0.0 >/dev/null
[ ! -e "$HERDR_UNIT" ] && [ ! -e "$HERDR_DROPIN" ] || fail 'a reinstall brought back herdr files that were removed'
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'reinstalling after herdr was removed changed the host'

TEMPLATE_PACKAGE="$TEST_ROOT/template-package"
fake_package "$TEMPLATE_PACKAGE" production true
rm "$TEMPLATE_PACKAGE/packaging/updater.yaml"
cp "$REPO_ROOT/packaging/updater.yaml.tmpl" "$TEMPLATE_PACKAGE/packaging/updater.yaml.tmpl"
run_package_installer() {
    package=$1
    shift
    PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" \
    DESTDIR="$TARGET" \
    sh "$package/packaging/install.sh" "$@" "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater"
}
for host in fresh-no-updater upgrade-no-updater; do
    new_host "$host"
    if [ "$host" = upgrade-no-updater ]; then
        run_installer --version 1.2.3 >/dev/null
    fi
    BEFORE=$(fake_snapshot "$TARGET")
    if OUTPUT=$(run_package_installer "$TEMPLATE_PACKAGE" --no-auto-update --version 2.0.0 2>&1); then
        fail "$host: installer ran without a shipped updater.yaml"
    fi
    assert_output_line "$OUTPUT" "error: packaging/updater.yaml is missing next to install.sh, so the updater configuration cannot be installed; nothing was changed. A source checkout ships only packaging/updater.yaml.tmpl: render it first with sh packaging/scripts/render-updater-config.sh packaging/updater.yaml.tmpl production false https://updates.meltora.dev > packaging/updater.yaml" "$host"
    [ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail "$host: a missing updater.yaml changed the host"
done

BROKEN_PACKAGE="$TEST_ROOT/broken-package"
fake_package "$BROKEN_PACKAGE" production true
sed -i.bak 's/^enabled:.*$/enabled: __MELTORA_RUNNER_UPDATE_ENABLED__/' "$BROKEN_PACKAGE/packaging/updater.yaml"
rm -f "$BROKEN_PACKAGE/packaging/updater.yaml.bak"
new_host unrendered-updater
BEFORE=$(fake_snapshot "$TARGET")
if OUTPUT=$(run_package_installer "$BROKEN_PACKAGE" --version 2.0.0 2>&1); then
    fail 'installer ran with an unrendered updater.yaml'
fi
printf '%s\n' "$OUTPUT" | grep -Fq 'error: packaging/updater.yaml is not a rendered updater configuration' || fail "an unrendered updater.yaml gave no clear error: $OUTPUT"
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'an unrendered updater.yaml changed the host'

printf 'service installation tests passed\n'
