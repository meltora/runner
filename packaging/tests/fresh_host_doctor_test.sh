#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/../.." && pwd)
CHECK="$REPO_ROOT/packaging/scripts/fresh-host-doctor.sh"
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT HUP INT TERM

FAKE_BIN="$TEST_ROOT/bin"
SYS_BIN="$TEST_ROOT/sysbin"
LOG="$TEST_ROOT/calls.log"
mkdir -p "$FAKE_BIN" "$SYS_BIN"

fail() {
    printf 'fresh host doctor test failed: %s\n' "$*" >&2
    exit 1
}

for tool in sh cat grep sed awk mktemp rm tr wc head chmod mkdir env dirname cut sha256sum basename; do
    real=$(command -v "$tool") || fail "test host lacks $tool"
    ln -s "$real" "$SYS_BIN/$tool"
done

stub() {
    printf '#!/bin/sh\n%s\n' "$2" > "$FAKE_BIN/$1"
    chmod 0755 "$FAKE_BIN/$1"
}

stub id 'case "$*" in "-u") printf "%s\n" "${FRESH_TEST_EUID:-0}" ;; "-u meltora-runner") printf "%s\n" 991 ;; *) exit 1 ;; esac'
stub install 'printf "install %s\n" "$*" >> "$FRESH_TEST_LOG"'
stub rm 'printf "root-rm %s\n" "$*" >> "$FRESH_TEST_LOG"; exec /bin/rm "$@"'
stub stat 'printf "root-stat %s\n" "$*" >> "$FRESH_TEST_LOG"; printf "%s\n" "${FRESH_TEST_CODE_STAT:-regular file 991 600}"'
stub systemctl 'case "$*" in "is-enabled meltora-runner.service") printf "%s\n" "${FRESH_TEST_SERVICE_STATE:-enabled}" ;; "is-active meltora-runner-updater.socket") printf "%s\n" "${FRESH_TEST_SOCKET_STATE:-active}" ;; *) exit 1 ;; esac'
for tool in curl tar loginctl dockerd-rootless-setuptool.sh newuidmap newgidmap docker; do
    stub "$tool" 'exit 0'
done
cat > "$FAKE_BIN/runuser" <<'EOF'
#!/bin/sh
printf 'runuser %s\n' "$*" >> "$FRESH_TEST_LOG"
[ "$1" = -u ] && [ "$2" = meltora-runner ] && [ "$3" = -- ] || exit 97
case "$*" in
    *" version") printf 'meltora-runner %s\nchannel: %s\n' "${FRESH_TEST_INSTALLED_VERSION:-1.2.3}" "${FRESH_TEST_CHANNEL:-production}" ;;
    *" enroll "*) if [ "${FRESH_TEST_INTERRUPT_ENROLL:-0}" = 1 ]; then kill -TERM "$PPID"; fi; exit 0 ;;
    *" doctor "*) cat "$FRESH_TEST_DOCTOR_OUTPUT"; exit "${FRESH_TEST_DOCTOR_STATUS:-0}" ;;
    "-u meltora-runner -- tee "*) cat > "$FRESH_TEST_CODE_COPY"; exit 0 ;;
    "-u meltora-runner -- rm "*) [ "${FRESH_TEST_RUNNER_RM_FAILS:-0}" = 0 ] || exit 1; exit 0 ;;
    *) exit 0 ;;
esac
EOF
chmod 0755 "$FAKE_BIN/runuser"

INSTALLER="$TEST_ROOT/install.sh"
cat > "$INSTALLER" <<'EOF'
#!/bin/sh
printf 'installer version=%s rootless=%s\n' "$MELTORA_RUNNER_VERSION" "$MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER" >> "$FRESH_TEST_LOG"
printf 'installer path=%s\n' "$0" >> "$FRESH_TEST_LOG"
EOF
INSTALLER_SHA=$(sha256sum "$INSTALLER" | awk '{print $1}')
CODE="$TEST_ROOT/enrollment-code"
printf '%s\n' 'one-time-code' > "$CODE"
OS_RELEASE="$TEST_ROOT/os-release"
DOCTOR_OUTPUT="$TEST_ROOT/doctor.out"
CODE_COPY="$TEST_ROOT/runner-code-copy"
TARGET_PATH=/var/lib/meltora-runner/state/enrollment-code

green_doctor() {
    cat > "$DOCTOR_OUTPUT" <<'EOF'
[OK  ] control-plane-dns: control.example.test resolves
[OK  ] control-plane-tcp: reachable
[OK  ] certificate: runner certificate valid
[OK  ] git: /usr/bin/git
[OK  ] docker: /usr/bin/docker
[OK  ] docker-mode: rootless docker 28.0.1
[WARN] restricted-egress: labels are not proof that egress is enforced on this host
[OK  ] disk: /var/lib/meltora-runner writable
[OK  ] auto-update: on (production, https://updates.meltora.dev)
[OK  ] update-manifest: v1.2.3 current, signed by meltora-update-2026, valid until 2026-12-03T09:00:00Z
[OK  ] updater: idle, v1.2.3 installed
EOF
}

run_check() {
    : > "$LOG"
    env -i PATH="$FAKE_BIN:$SYS_BIN" FRESH_TEST_LOG="$LOG" FRESH_TEST_DOCTOR_OUTPUT="$DOCTOR_OUTPUT" \
        FRESH_TEST_DOCTOR_STATUS="${DOCTOR_STATUS:-0}" FRESH_TEST_EUID="${EUID_OVERRIDE:-0}" \
        FRESH_TEST_INSTALLED_VERSION="${INSTALLED_VERSION:-1.2.3}" FRESH_TEST_CHANNEL="${INSTALLED_CHANNEL:-production}" \
        FRESH_TEST_SERVICE_STATE="${SERVICE_STATE:-enabled}" FRESH_TEST_SOCKET_STATE="${SOCKET_STATE:-active}" \
        FRESH_TEST_INTERRUPT_ENROLL="${INTERRUPT_ENROLL:-0}" FRESH_TEST_CODE_COPY="$CODE_COPY" \
        FRESH_TEST_CODE_STAT="${CODE_STAT:-regular file 991 600}" FRESH_TEST_RUNNER_RM_FAILS="${RUNNER_RM_FAILS:-0}" \
        FRESH_HOST_OS_RELEASE="$OS_RELEASE" \
        sh "$CHECK" --version "${VERSION_ARG:-v1.2.3}" --installer "$INSTALLER" \
        --installer-sha256 "${SHA_ARG:-$INSTALLER_SHA}" --url "${URL_ARG:-https://control.example.test}" \
        --enrollment-code-file "$CODE" "$@" > "$TEST_ROOT/out" 2>&1
}

expect_refused() {
    description=$1
    message=$2
    shift 2
    if run_check "$@"; then
        fail "$description was accepted: $(cat "$TEST_ROOT/out")"
    fi
    grep -Fq -- "$message" "$TEST_ROOT/out" || fail "$description: expected '$message', got: $(cat "$TEST_ROOT/out")"
}

reset() {
    printf 'ID=ubuntu\nVERSION_ID="24.04"\n' > "$OS_RELEASE"
    green_doctor
    for tool in newuidmap newgidmap; do
        stub "$tool" 'exit 0'
    done
}

reset
run_check || fail "green host refused: $(cat "$TEST_ROOT/out")"
grep -Fq 'fresh-host doctor: green for meltora-runner 1.2.3' "$TEST_ROOT/out" || fail "green verdict missing: $(cat "$TEST_ROOT/out")"
grep -Fq 'restricted-egress' "$TEST_ROOT/out" || fail "warnings are not reported"
grep -Fqx 'installer version=v1.2.3 rootless=1' "$LOG" || fail "installer did not run pinned with rootless Docker setup: $(cat "$LOG")"
grep -Fq 'enroll --state-dir /var/lib/meltora-runner/state --code-file /var/lib/meltora-runner/state/enrollment-code --url https://control.example.test' "$LOG" || \
    fail "enrollment did not run as meltora-runner with the code file in the state directory: $(cat "$LOG")"
grep -Fq 'XDG_RUNTIME_DIR=/run/user/991 DOCKER_HOST=unix:///run/user/991/docker.sock /opt/meltora-runner/current/meltora-runner doctor --state-dir /var/lib/meltora-runner/state' "$LOG" || \
    fail "doctor did not use the runner user's rootless Docker socket and state directory: $(cat "$LOG")"
grep -Fq 'rm -f /var/lib/meltora-runner/state/enrollment-code' "$LOG" || fail "the enrollment code was not removed"
installer_line=$(grep -n '^installer version=' "$LOG" | cut -d: -f1)
doctor_line=$(grep -n ' doctor ' "$LOG" | cut -d: -f1)
[ "$installer_line" -lt "$doctor_line" ] || fail "doctor ran before the installer"
executed=$(sed -n 's/^installer path=//p' "$LOG")
[ -n "$executed" ] && [ "$executed" != "$INSTALLER" ] || fail "the installer ran from the operator path, not a private copy: $executed"
[ ! -e "$executed" ] || fail "the private installer copy was left behind: $executed"
assert_root_kept_out() {
    if grep -q '^install ' "$LOG"; then
        fail "$1: root wrote into the runner-owned state directory: $(grep '^install ' "$LOG")"
    fi
    if grep '^root-rm ' "$LOG" | grep -Fq "$TARGET_PATH"; then
        fail "$1: root removed a path in the runner-owned state directory: $(grep '^root-rm ' "$LOG")"
    fi
}
assert_root_kept_out 'green host'
grep -Fqx "runuser -u meltora-runner -- tee $TARGET_PATH" "$LOG" || fail "the enrollment code was not written as meltora-runner: $(cat "$LOG")"
cmp -s "$CODE" "$CODE_COPY" || fail 'the runner did not receive the enrollment code on standard input'
grep -Fqx "runuser -u meltora-runner -- chmod 0600 $TARGET_PATH" "$LOG" || fail "the enrollment code copy was not made 0600 as meltora-runner"
grep -Fqx "root-stat -c %F %u %a $TARGET_PATH" "$LOG" || fail "the enrollment code copy was not checked with stat: $(cat "$LOG")"
tee_line=$(grep -n -- '-- tee ' "$LOG" | cut -d: -f1)
stat_line=$(grep -n '^root-stat ' "$LOG" | cut -d: -f1)
enroll_line=$(grep -n ' enroll ' "$LOG" | cut -d: -f1)
[ "$tee_line" -lt "$stat_line" ] && [ "$stat_line" -lt "$enroll_line" ] || fail 'the code copy was not written and checked before enrollment'

for swapped in 'symbolic link 991 777' 'regular file 0 600' 'regular file 991 644' 'directory 991 700'; do
    reset
    CODE_STAT=$swapped expect_refused "an enrollment code copy that is '$swapped'" 'refusing to enroll'
    grep -q ' enroll ' "$LOG" && fail "enrollment ran with a code copy that is '$swapped'"
    grep -Fqx "runuser -u meltora-runner -- rm -f $TARGET_PATH" "$LOG" || fail "the '$swapped' code path was not removed as meltora-runner"
    assert_root_kept_out "a code copy that is '$swapped'"
done

reset
RUNNER_RM_FAILS=1 expect_refused 'a code copy that meltora-runner cannot remove' "could not remove $TARGET_PATH"
assert_root_kept_out 'a code copy that meltora-runner cannot remove'
grep -Fq "sudo -u meltora-runner rm -f $TARGET_PATH" "$TEST_ROOT/out" || fail "the manual removal command is missing: $(cat "$TEST_ROOT/out")"

reset
SERVICE_STATE=disabled expect_refused "a service that the installer did not enable" "meltora-runner.service is not enabled"
grep -q ' enroll ' "$LOG" && fail "enrollment ran although the service is not enabled"

reset
SOCKET_STATE=inactive expect_refused "an updater socket that is not active" "meltora-runner-updater.socket is not active"
grep -q ' enroll ' "$LOG" && fail "enrollment ran although the updater socket is not active"

reset
if INTERRUPT_ENROLL=1 run_check; then
    fail "an interrupted enrollment was reported green"
fi
grep -Fq 'rm -f /var/lib/meltora-runner/state/enrollment-code' "$LOG" || fail "an interrupted run left the enrollment code copy: $(cat "$LOG")"
grep -q ' doctor ' "$LOG" && fail "doctor ran after an interrupted enrollment"
interrupted=$(sed -n 's/^installer path=//p' "$LOG")
[ ! -e "$interrupted" ] || fail "an interrupted run left the private installer copy: $interrupted"

reset
run_check --config /etc/meltora-runner/config.yaml || fail "--config run refused: $(cat "$TEST_ROOT/out")"
grep -Fq 'meltora-runner doctor --config /etc/meltora-runner/config.yaml' "$LOG" || fail "--config was not passed to doctor"

reset
cat >> "$DOCTOR_OUTPUT" <<'EOF'
[FAIL] provider-cli: claude is not authenticated
EOF
DOCTOR_STATUS=1 expect_refused "a doctor failure" "doctor reported a failed check"

reset
cat >> "$DOCTOR_OUTPUT" <<'EOF'
[FAIL] provider-cli: claude is not authenticated
EOF
expect_refused "a FAIL line with a zero doctor exit" "doctor reported a failed check"

reset
sed 's/^\[OK  \] docker-mode: rootless docker 28.0.1$/[WARN] docker-mode: Docker Desktop VM 28.0.1 is supported for development, not the Linux production gate/' "$DOCTOR_OUTPUT" > "$TEST_ROOT/doctor.tmp"
cat "$TEST_ROOT/doctor.tmp" > "$DOCTOR_OUTPUT"
expect_refused "a host without rootless Docker" "doctor did not confirm rootless Docker"

reset
sed 's/^\[OK  \] auto-update: .*$/[WARN] auto-update: off on this host; turn on with: sudo meltora-runner auto-update on/' "$DOCTOR_OUTPUT" > "$TEST_ROOT/doctor.tmp"
cat "$TEST_ROOT/doctor.tmp" > "$DOCTOR_OUTPUT"
expect_refused "a production host with automatic updates off" "doctor did not confirm automatic updates are on"

reset
grep -v '^\[OK  \] auto-update: ' "$DOCTOR_OUTPUT" > "$TEST_ROOT/doctor.tmp"
cat "$TEST_ROOT/doctor.tmp" > "$DOCTOR_OUTPUT"
expect_refused "a production doctor without an auto-update row" "doctor did not confirm automatic updates are on"

reset
sed 's/^\[OK  \] auto-update: .*$/[WARN] auto-update: off on this host; turn on with: sudo meltora-runner auto-update on/' "$DOCTOR_OUTPUT" > "$TEST_ROOT/doctor.tmp"
cat "$TEST_ROOT/doctor.tmp" > "$DOCTOR_OUTPUT"
INSTALLED_CHANNEL=staging INSTALLED_VERSION=1.2.3-staging.1 VERSION_ARG=v1.2.3-staging.1 run_check || fail "a staging host with automatic updates off was refused: $(cat "$TEST_ROOT/out")"

reset
SHA_ARG=0000000000000000000000000000000000000000000000000000000000000000 expect_refused "a modified installer" "installer SHA-256 does not match"
grep -q '^installer ' "$LOG" && fail "the installer ran despite a checksum mismatch"

reset
printf 'ID=debian\n' > "$OS_RELEASE"
expect_refused "a non-Ubuntu host" "Ubuntu"

reset
rm "$FAKE_BIN/newuidmap" "$FAKE_BIN/newgidmap"
expect_refused "a host without rootless prerequisites" "missing commands: newuidmap newgidmap"
grep -q '^installer ' "$LOG" && fail "the installer ran without rootless prerequisites"

reset
INSTALLED_VERSION=1.2.2 expect_refused "an installed version that differs" "installed meltora-runner reports 1.2.2, expected 1.2.3"

reset
INSTALLED_CHANNEL=source expect_refused "a source build" "installed meltora-runner is not a release build"

reset
EUID_OVERRIDE=1000 expect_refused "a non-root run" "run as root"

reset
URL_ARG=http://control.example.test expect_refused "an http control plane" "--url must be an HTTPS origin"

reset
VERSION_ARG=latest expect_refused "an unpinned version" "--version must be vX.Y.Z"

printf 'fresh host doctor tests passed\n'
