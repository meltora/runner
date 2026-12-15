#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
PACKAGING_DIR="$SCRIPT_DIR/.."
SYSTEMD_DIR="$PACKAGING_DIR/systemd"
RUNNER="$SYSTEMD_DIR/meltora-runner.service"
UPDATER="$SYSTEMD_DIR/meltora-runner-updater.service"
SOCKET="$SYSTEMD_DIR/meltora-runner-updater.socket"
TMPFILES="$PACKAGING_DIR/tmpfiles/meltora-runner-updater.conf"
LAUNCHD="$PACKAGING_DIR/launchd/dev.meltora.runner.plist"
UPDATER_CONFIG="$PACKAGING_DIR/updater.yaml.tmpl"
HERDR="$SYSTEMD_DIR/meltora-runner-herdr.service"
HERDR_DROPIN="$SYSTEMD_DIR/meltora-runner.service.d/herdr.conf"

fail() {
    printf 'systemd boundary test failed: %s\n' "$*" >&2
    exit 1
}

expect_line() {
    [ -f "$1" ] || fail "$(basename "$1") does not exist"
    grep -Fqx "$2" "$1" || fail "$(basename "$1") is missing: $2"
}

expect_only() {
    [ -f "$1" ] || fail "$(basename "$1") does not exist"
    actual=$(grep -E "^$2=" "$1" || true)
    [ "$actual" = "$2=$3" ] || fail "$(basename "$1") must have exactly $2=$3, found: $actual"
}

for legacy in our-runner.service our-runner-updater.service our-runner-updater.socket; do
    [ ! -e "$SYSTEMD_DIR/$legacy" ] || fail "legacy unit $legacy is still shipped"
done
[ ! -e "$PACKAGING_DIR/tmpfiles/our-runner-updater.conf" ] || fail 'legacy tmpfiles entry is still shipped'
[ ! -e "$PACKAGING_DIR/launchd/com.ourplatform.our-runner.plist" ] || fail 'legacy launchd property list is still shipped'

expect_only "$RUNNER" User meltora-runner
expect_only "$RUNNER" Group meltora-runner
expect_only "$RUNNER" ExecStart "/bin/sh -c 'if [ -f /var/lib/meltora-runner/state/runner.local.yaml ]; then exec /opt/meltora-runner/current/meltora-runner start --state-dir /var/lib/meltora-runner/state; fi; exec /opt/meltora-runner/current/meltora-runner start --config /etc/meltora-runner/config.yaml'"
EXEC_START=$(sed -n "s/^ExecStart=\/bin\/sh -c '\(.*\)'\$/\1/p" "$RUNNER")
EXEC_ROOT=$(mktemp -d)
trap 'rm -rf "$EXEC_ROOT"' EXIT HUP INT TERM
mkdir -p "$EXEC_ROOT/state"
printf '#!/bin/sh\nprintf "%%s\\n" "$*"\n' > "$EXEC_ROOT/meltora-runner"
chmod 0755 "$EXEC_ROOT/meltora-runner"
exec_start() {
    sh -c "$(printf '%s\n' "$EXEC_START" | sed -e "s#/var/lib/meltora-runner/state#$EXEC_ROOT/state#g" -e "s#/opt/meltora-runner/current#$EXEC_ROOT#g")"
}
[ "$(exec_start)" = "start --config /etc/meltora-runner/config.yaml" ] || fail "ExecStart without runner.local.yaml ran: $(exec_start)"
: > "$EXEC_ROOT/state/runner.local.yaml"
[ "$(exec_start)" = "start --state-dir $EXEC_ROOT/state" ] || fail "ExecStart with runner.local.yaml ran: $(exec_start)"
if command -v systemd-analyze >/dev/null 2>&1; then
    systemd-analyze verify --man=no "$RUNNER" > "$EXEC_ROOT/verify" 2>&1 || true
    if grep -F 'meltora-runner.service' "$EXEC_ROOT/verify" | grep -q .; then
        fail "systemd-analyze reports a problem in meltora-runner.service: $(cat "$EXEC_ROOT/verify")"
    fi
fi
expect_only "$RUNNER" StateDirectory meltora-runner
expect_only "$RUNNER" ReadWritePaths /var/lib/meltora-runner
expect_only "$RUNNER" ReadOnlyPaths '/opt/meltora-runner /etc/meltora-runner'
expect_line "$RUNNER" 'Wants=network-online.target meltora-runner-updater.socket'
expect_line "$RUNNER" 'ProtectSystem=strict'
expect_only "$RUNNER" ProtectHome tmpfs
expect_only "$RUNNER" ProtectProc invisible
expect_only "$RUNNER" RestrictNamespaces 'user pid net'
expect_only "$RUNNER" MemoryDenyWriteExecute true
if grep -Eq '^ProcSubset=' "$RUNNER"; then
    fail 'the runner unit sets ProcSubset=, which hides /proc/meminfo; live job admission then cannot read free memory'
fi
for file in "$RUNNER" "$UPDATER" "$SOCKET"; do
    if grep -q '%U' "$file"; then
        fail "$(basename "$file") uses %U, which is the UID of the system manager (0) in a system unit"
    fi
done
if grep -Eq '^Environment=.*(DOCKER_HOST|XDG_RUNTIME_DIR)' "$RUNNER"; then
    fail 'the runner unit sets DOCKER_HOST or XDG_RUNTIME_DIR itself; the installer writes them with the runner UID in meltora-runner.service.d/docker-host.conf'
fi
[ "$(sed -n '/^\[Install\]$/,$p' "$RUNNER" | grep -c '^Alias=our-runner.service$')" = 1 ] || \
    fail 'meltora-runner.service must declare Alias=our-runner.service under [Install]'
if grep -Eq '^ConfigurationDirectory=' "$RUNNER"; then
    fail 'systemd must not transfer ownership of the root-controlled configuration directory to the runner'
fi
if grep -Eq '^ReadWritePaths=.*(/opt/meltora-runner|/etc/meltora-runner|/usr/bin)' "$RUNNER"; then
    fail 'unprivileged runner can write an installation or configuration boundary'
fi

expect_only "$HERDR" User meltora-runner
expect_only "$HERDR" Group meltora-runner-viewers
expect_only "$HERDR" SupplementaryGroups meltora-runner
expect_only "$HERDR" ExecStart '{{HERDR_BINARY}} server'
expect_only "$HERDR" UMask 0007
expect_only "$HERDR" RuntimeDirectory meltora-runner-herdr
expect_only "$HERDR" RuntimeDirectoryMode 0770
expect_only "$HERDR" BindPaths '-/run/user/{{RUNNER_UID}}'
expect_line "$HERDR" 'Environment=HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock'
expect_line "$HERDR" 'Environment=HERDR_CONFIG_PATH=/etc/meltora-runner-herdr.toml'
expect_line "$HERDR" 'Environment=SHELL=/bin/sh'
expect_only "$HERDR" ExecStartPost "/bin/sh -c 'i=0; until [ -S /run/meltora-runner-herdr/herdr.sock ] && [ -S /run/meltora-runner-herdr/herdr-client.sock ] && [ \"\$\$(stat -c %%a /run/meltora-runner-herdr/herdr.sock)\" = 600 ] && [ \"\$\$(stat -c %%a /run/meltora-runner-herdr/herdr-client.sock)\" = 600 ]; do kill -0 \"\$\$MAINPID\" 2>/dev/null || exit 1; i=\$\$((i + 1)); [ \"\$\$i\" -le 100 ] || exit 1; sleep 0.1; done; chmod 0660 /run/meltora-runner-herdr/herdr.sock /run/meltora-runner-herdr/herdr-client.sock'"
expect_only "$HERDR" TimeoutStartSec 30
expect_only "$HERDR" Type simple
if grep -q 'HERDR_CLIENT_SOCKET_PATH' "$HERDR"; then
    fail 'herdr ignores HERDR_CLIENT_SOCKET_PATH and names the client socket after HERDR_SOCKET_PATH'
fi
expect_line "$HERDR" 'Wants=user@{{RUNNER_UID}}.service'
for key in NoNewPrivileges ProtectSystem ProtectHome PrivateTmp PrivateDevices ProtectHostname ProtectProc \
    MemoryDenyWriteExecute ReadWritePaths ReadOnlyPaths LockPersonality CapabilityBoundingSet AmbientCapabilities \
    ProtectKernelTunables ProtectKernelModules ProtectKernelLogs ProtectControlGroups RestrictRealtime \
    RestrictSUIDSGID SystemCallArchitectures RestrictAddressFamilies; do
    runner_line=$(grep -E "^$key=" "$RUNNER" || true)
    [ -n "$runner_line" ] || fail "the runner unit no longer sets $key; update the herdr hardening check"
    expect_line "$HERDR" "$runner_line"
done
expect_only "$HERDR" RestrictNamespaces true
if grep -Eq '^(StateDirectory|StateDirectoryMode|ConfigurationDirectory|ProcSubset)=' "$HERDR"; then
    fail 'the herdr unit must not set StateDirectory= (it would hand the runner home to the viewers group) or ProcSubset='
fi
if grep -Eq '^Environment=.*(DOCKER_HOST|XDG_RUNTIME_DIR)' "$HERDR"; then
    fail 'the herdr unit sets DOCKER_HOST or XDG_RUNTIME_DIR; job panes take them from the runner launch script'
fi
expect_line "$HERDR_DROPIN" '[Unit]'
expect_line "$HERDR_DROPIN" 'After=meltora-runner-herdr.service'
expect_line "$HERDR_DROPIN" '[Service]'
expect_only "$HERDR_DROPIN" Environment 'HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock'
[ "$(grep -cv '^$' "$HERDR_DROPIN")" = 4 ] || fail 'the herdr drop-in sets more than the socket path and the order'
for file in "$HERDR" "$HERDR_DROPIN"; do
    if grep -q '/home' "$file"; then
        fail "$(basename "$file") names a path under /home"
    fi
done
if command -v systemd-analyze >/dev/null 2>&1; then
    mkdir -p "$EXEC_ROOT/units/meltora-runner.service.d"
    sed -e 's#{{HERDR_BINARY}}#/bin/true#' -e 's#{{RUNNER_UID}}#991#g' "$HERDR" > "$EXEC_ROOT/units/meltora-runner-herdr.service"
    cp "$RUNNER" "$EXEC_ROOT/units/meltora-runner.service"
    cp "$HERDR_DROPIN" "$EXEC_ROOT/units/meltora-runner.service.d/herdr.conf"
    systemd-analyze verify --man=no "$EXEC_ROOT/units/meltora-runner-herdr.service" "$EXEC_ROOT/units/meltora-runner.service" > "$EXEC_ROOT/verify-herdr" 2>&1 || true
    if grep -E 'meltora-runner-herdr\.service|meltora-runner\.service|herdr\.conf' "$EXEC_ROOT/verify-herdr" | grep -q .; then
        fail "systemd-analyze reports a problem in the herdr unit or drop-in: $(cat "$EXEC_ROOT/verify-herdr")"
    fi
fi

expect_only "$SOCKET" ListenStream /run/meltora-runner-updater/control.sock
expect_line "$SOCKET" 'SocketUser=root'
expect_line "$SOCKET" 'SocketGroup=meltora-runner'
expect_line "$SOCKET" 'SocketMode=0660'
expect_line "$SOCKET" 'FileDescriptorName=control'

if grep -Eq '^(User|Group)=' "$UPDATER"; then
    fail 'updater must not set User= or Group=: systemd then drops CAP_SETUID and preflight cannot switch to the runner user'
fi
expect_only "$UPDATER" ExecStart '/opt/meltora-runner/updater-current serve --config /etc/meltora-runner/updater.yaml'
expect_only "$UPDATER" StateDirectory meltora-runner-updater
expect_only "$UPDATER" ReadWritePaths '/opt/meltora-runner /var/lib/meltora-runner-updater'
expect_line "$UPDATER" 'Requires=meltora-runner-updater.socket'
expect_line "$UPDATER" 'After=network-online.target meltora-runner-updater.socket'
if grep -Fq '/current/meltora-runner-updater' "$UPDATER"; then
    fail 'recovery service executes the updater from the unproven runner slot'
fi
expect_line "$UPDATER" 'Sockets=meltora-runner-updater.socket'
expect_line "$UPDATER" 'ProtectSystem=strict'
expect_line "$UPDATER" 'NoNewPrivileges=true'
expect_line "$UPDATER" 'CapabilityBoundingSet=CAP_SETUID CAP_SETGID CAP_KILL'
expect_line "$UPDATER" 'AmbientCapabilities=CAP_SETUID CAP_SETGID CAP_KILL'
if grep -Eq '^CapabilityBoundingSet=.*CAP_SYS_PTRACE' "$UPDATER"; then
    fail 'updater must not receive process-inspection capability'
fi
expect_line "$UPDATER" 'RestrictNamespaces=true'
expect_line "$UPDATER" 'MemoryMax=768M'
expect_line "$UPDATER" 'TasksMax=64'
expect_line "$UPDATER" 'LimitNOFILE=1024'
if grep -Eq '^RuntimeMaxSec=' "$UPDATER"; then
    fail 'updater runtime is capped before health and recovery deadlines can complete'
fi
if grep -Eq '^ReadWritePaths=.*(/etc/meltora-runner|/var/lib/meltora-runner([[:space:]]|$)|/usr/bin)' "$UPDATER"; then
    fail 'updater can write runner identity/configuration or the compatibility link'
fi

expect_line "$TMPFILES" 'd /run/meltora-runner-updater 0750 root meltora-runner -'

expect_line "$UPDATER_CONFIG" 'trust_file: /etc/meltora-runner/update-trust.json'
expect_line "$UPDATER_CONFIG" 'expected_runner_user: meltora-runner'

expect_line "$LAUNCHD" '    <string>dev.meltora.runner</string>'
expect_line "$LAUNCHD" '        <string>/usr/local/bin/meltora-runner</string>'
expect_line "$LAUNCHD" '        <string>/etc/meltora-runner/config.yaml</string>'
expect_line "$LAUNCHD" '    <string>/var/lib/meltora-runner</string>'
expect_line "$LAUNCHD" '    <string>/var/log/meltora-runner/stdout.log</string>'
expect_line "$LAUNCHD" '    <string>/var/log/meltora-runner/stderr.log</string>'

for file in "$RUNNER" "$UPDATER" "$SOCKET" "$TMPFILES" "$LAUNCHD" "$UPDATER_CONFIG"; do
    if grep -v '^Alias=our-runner.service$' "$file" | grep -q 'our-runner'; then
        fail "$(basename "$file") still references a legacy our-runner name"
    fi
done

printf 'systemd boundary tests passed\n'
