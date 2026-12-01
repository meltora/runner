#!/bin/sh
set -eu
umask 022

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/../.." && pwd)
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT HUP INT TERM

. "$SCRIPT_DIR/install_fakes.sh"

PACKAGE="$TEST_ROOT/package"
fake_package "$PACKAGE" production false
INSTALLER="$PACKAGE/packaging/install.sh"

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
[ "$(file_mode "$TARGET/var/lib/meltora-runner")" = 700 ] || fail 'runner state directory is not mode 0700'
[ "$(file_mode "$TARGET/var/lib/meltora-runner-updater")" = 700 ] || fail 'updater state directory is not mode 0700'
[ "$(file_mode "$TARGET/var/log/meltora-runner")" = 700 ] || fail 'log directory is not mode 0700'
[ "$(file_mode "$TARGET/opt/meltora-runner/migration")" = 700 ] || fail 'migration directory is not mode 0700'
[ "$(fake_owner_of "$TARGET/etc/meltora-runner")" = 0:991 ] || fail 'configuration directory is not owned by root:meltora-runner'
[ "$(fake_owner_of "$TARGET/var/lib/meltora-runner")" = 991:991 ] || fail 'runner state directory is not owned by meltora-runner'
[ "$(fake_owner_of "$TARGET/var/log/meltora-runner")" = 991:991 ] || fail 'log directory is not owned by meltora-runner'
[ "$(file_mode "$TARGET/etc/meltora-runner/config.yaml")" = 640 ] || fail 'runner configuration is not mode 0640'
cmp -s "$REPO_ROOT/config.example.yaml" "$TARGET/etc/meltora-runner/config.yaml" || fail 'runner configuration was not created from the example'
[ "$(file_mode "$TARGET/etc/meltora-runner/updater.yaml")" = 600 ] || fail 'updater configuration is not mode 0600'
[ "$(file_mode "$TARGET/etc/meltora-runner/update-trust.json")" = 600 ] || fail 'update trust store is not mode 0600'
grep -Fqx 'enabled: false' "$TARGET/etc/meltora-runner/updater.yaml" || fail 'automatic updates are not disabled by default'
cmp -s "$REPO_ROOT/packaging/update-trust.json" "$TARGET/etc/meltora-runner/update-trust.json" || fail 'installer fabricated a release trust key'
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
if grep -Eq '^(usermod|groupmod|loginctl|machinectl)' "$FAKE_LOG"; then
    fail 'fresh install touched account renames or linger'
fi
[ ! -e "$TARGET/etc/subuid" ] && [ ! -e "$TARGET/etc/subgid" ] || fail 'fresh install touched subordinate id files'
[ ! -e "$TARGET/var/lib/meltora-runner-adoption.journal" ] || fail 'fresh install wrote an adoption journal'
printf '%s\n' "$OUTPUT" | grep -Fqx 'installed meltora-runner in /opt/meltora-runner/versions/1.2.3' || fail "install output is missing the installed line: $OUTPUT"
if printf '%s\n' "$OUTPUT" | grep -q 'our-runner'; then
    fail "install output still names our-runner: $OUTPUT"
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
if FAKE_FAIL='systemctl+daemon-reload' run_installer --version 1.2.3 >/dev/null 2>&1; then
    fail 'injected first-install failure was ignored'
fi
for path in opt/meltora-runner/current opt/meltora-runner/updater-current opt/meltora-runner/versions/1.2.3 usr/bin/meltora-runner \
    etc/meltora-runner/config.yaml etc/meltora-runner/updater.yaml etc/meltora-runner/update-trust.json \
    etc/systemd/system/meltora-runner.service etc/systemd/system/meltora-runner-updater.service \
    etc/systemd/system/meltora-runner-updater.socket etc/tmpfiles.d/meltora-runner-updater.conf; do
    [ ! -e "$TARGET/$path" ] && [ ! -L "$TARGET/$path" ] || fail "failed first install left $path behind"
done
[ ! -e "$TARGET/etc/systemd/system/.enabled" ] || fail 'failed first install left units enabled'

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

new_host rootless
run_installer --setup-rootless-docker --version 1.2.3 >/dev/null
grep -Fqx 'loginctl enable-linger meltora-runner' "$FAKE_LOG" || fail 'rootless setup did not enable linger for meltora-runner'
grep -Fqx 'machinectl shell meltora-runner@ /usr/bin/dockerd-rootless-setuptool.sh install' "$FAKE_LOG" || fail 'rootless setup did not run as meltora-runner'

new_host symlinked-root
mkdir -p "$TEST_ROOT/symlink-target"
ln -s "$TEST_ROOT/symlink-target" "$TARGET/opt/meltora-runner"
if run_installer --version 3.0.0 >/dev/null 2>&1; then
    fail 'symlinked installation root was accepted'
fi

printf 'service installation tests passed\n'
