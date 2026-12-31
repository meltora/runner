#!/bin/sh
set -eu
umask 077

DESTDIR=${DESTDIR:-}
if [ -z "$DESTDIR" ]; then
    PATH=/usr/sbin:/usr/bin:/sbin:/bin
    export PATH
fi

SETUP_GUIDE_URL=https://github.com/meltora/runner/blob/main/docs/setup.md
SETUP_ROOTLESS=1
AUTO_UPDATE=1
SLOT=initial
RUNNER_SRC=
UPDATER_SRC=
JOB_IMAGE_FLAG=
JOB_IMAGE_FLAG_SET=0
NEWLINE='
'
IMAGE_COMPONENT='[a-z0-9]+(([._]|__|-+)[a-z0-9]+)*'
IMAGE_LABEL='[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?'
IMAGE_DOMAIN="($IMAGE_LABEL(\\.$IMAGE_LABEL)+(:[0-9]{1,5})?|$IMAGE_LABEL:[0-9]{1,5}|localhost)"
IMAGE_NAME="($IMAGE_DOMAIN/)?$IMAGE_COMPONENT(/$IMAGE_COMPONENT)*"
IMAGE_TAG='[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}'
IMAGE_DIGEST='sha256:[a-f0-9]{64}'
PLACEHOLDER_JOB_IMAGE_REGISTRY=registry.example.com/

usage() {
    echo "usage: $0 [--no-rootless-docker] [--no-auto-update] [--job-image REF] [--version VERSION] <meltora-runner> <meltora-runner-updater>" >&2
}

fail() {
    printf 'error: %s\n' "$*" >&2
    exit 1
}

image_reference_form() {
    [ -n "$1" ] && [ "${#1}" -le 512 ] || return 1
    case "$1" in
        *"$NEWLINE"*) return 1 ;;
    esac
    if printf '%s\n' "$1" | grep -Eqx "$IMAGE_NAME(:$IMAGE_TAG)?@$IMAGE_DIGEST"; then
        echo digest
    elif printf '%s\n' "$1" | grep -Eqx "$IMAGE_NAME(:$IMAGE_TAG)?"; then
        echo tag
    else
        return 1
    fi
}

while [ "$#" -gt 0 ]; do
    case "$1" in
        --setup-rootless-docker)
            SETUP_ROOTLESS=1
            ;;
        --no-rootless-docker)
            SETUP_ROOTLESS=0
            ;;
        --no-auto-update)
            AUTO_UPDATE=0
            ;;
        --version)
            shift
            [ "$#" -gt 0 ] || { usage; exit 2; }
            SLOT=$1
            ;;
        --job-image)
            shift
            [ "$#" -gt 0 ] || { usage; exit 2; }
            JOB_IMAGE_FLAG=$1
            JOB_IMAGE_FLAG_SET=1
            ;;
        --*)
            fail "unknown option: $1"
            ;;
        *)
            if [ -z "$RUNNER_SRC" ]; then
                RUNNER_SRC=$1
            elif [ -z "$UPDATER_SRC" ]; then
                UPDATER_SRC=$1
            else
                usage
                exit 2
            fi
            ;;
    esac
    shift
done

case "$SLOT" in
    initial|[0-9]*.[0-9]*.[0-9]*) ;;
    *) fail "version must be 'initial' or a numeric semantic version" ;;
esac
if [ "$JOB_IMAGE_FLAG_SET" -eq 1 ]; then
    JOB_IMAGE_FORM=$(image_reference_form "$JOB_IMAGE_FLAG") || \
        fail "--job-image must be an OCI image reference such as ghcr.io/owner/image@sha256:<64 lowercase hex digits>: lowercase repository path, optional registry host and tag, at most 512 characters, no whitespace, quotes or shell metacharacters"
    [ "$JOB_IMAGE_FORM" = digest ] || \
        fail "--job-image must be pinned by @sha256:<digest>: $JOB_IMAGE_FLAG names no digest, and the runner refuses a job_image without one under docker isolation, the only mode that uses job_image; nothing was changed"
fi
printf '%s\n' "$SLOT" | grep -Eq '^(initial|[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?)$' || \
    fail "version contains unsafe characters"

if [ "$(id -u)" != 0 ]; then
    fail "run as root (sudo $0 [--version VERSION] <meltora-runner> <meltora-runner-updater>)"
fi

case "$(uname -s)" in
    Linux) ;;
    Darwin) fail "production service installation currently supports Linux only; use the macOS binary for development" ;;
    *) fail "unsupported operating system" ;;
esac

for source_file in "$RUNNER_SRC" "$UPDATER_SRC"; do
    [ -n "$source_file" ] || { usage; exit 2; }
    [ -f "$source_file" ] && [ ! -L "$source_file" ] || fail "binary source must be a regular, non-symlink file: $source_file"
done

if [ -n "$DESTDIR" ]; then
    case "$DESTDIR" in
        /*) ;;
        *) fail "DESTDIR must be absolute" ;;
    esac
    [ "$DESTDIR" != / ] || fail "DESTDIR=/ is not supported; leave it empty for a production installation"
    [ -d "$DESTDIR" ] && [ ! -L "$DESTDIR" ] || fail "DESTDIR must be a real directory"
    DESTDIR=${DESTDIR%/}
fi

root_path() {
    printf '%s%s\n' "$DESTDIR" "$1"
}

RUNNER_USER=meltora-runner
LEGACY_USER=our-runner
INSTALL_ROOT=$(root_path /opt/meltora-runner)
VERSIONS_DIR="$INSTALL_ROOT/versions"
CURRENT_LINK="$INSTALL_ROOT/current"
UPDATER_LINK="$INSTALL_ROOT/updater-current"
MIGRATION_DIR="$INSTALL_ROOT/migration"
LEGACY_BACKUP_DIR="$MIGRATION_DIR/legacy"
BIN_LINK=$(root_path /usr/bin/meltora-runner)
BIN_TARGET=/opt/meltora-runner/current/meltora-runner
COMPAT_LINK=$(root_path /usr/bin/our-runner)
LEGACY_COMPAT_TARGET=/opt/our-runner/current/our-runner
CONFIG_DIR=$(root_path /etc/meltora-runner)
RUNNER_HOME_PATH=/var/lib/meltora-runner
RUNNER_STATE_PATH=/var/lib/meltora-runner/state
LEGACY_HOME_PATH=/var/lib/our-runner
RUNNER_HOME=$(root_path "$RUNNER_HOME_PATH")
RUNNER_STATE=$(root_path "$RUNNER_STATE_PATH")
SUBID_COUNT=65536
SUBID_FLOOR=100000
SUBID_CEILING=4294967294
UPDATER_STATE=$(root_path /var/lib/meltora-runner-updater)
LOG_DIR=$(root_path /var/log/meltora-runner)
SYSTEMD_DIR=$(root_path /etc/systemd/system)
DROPIN_DIR="$SYSTEMD_DIR/meltora-runner.service.d"
DROPIN="$DROPIN_DIR/docker-host.conf"
ROOTLESS_TOOLS="dockerd-rootless-setuptool.sh newuidmap newgidmap docker runuser loginctl"
ROOTLESS_INSTALL_HINT="install Docker Engine from download.docker.com (https://docs.docker.com/engine/install/) and run: sudo apt-get install docker-ce-rootless-extras uidmap"
ROOTLESS_OPT_OUT_HINT="or rerun it with --no-rootless-docker if you provide rootless Docker for $RUNNER_USER yourself"
TMPFILES_DIR=$(root_path /etc/tmpfiles.d)
TMPFILES_NAME=meltora-runner-updater.conf
LEGACY_TMPFILES_NAME=our-runner-updater.conf
UNITS="meltora-runner.service meltora-runner-updater.service meltora-runner-updater.socket"
LEGACY_UNITS="our-runner.service our-runner-updater.service our-runner-updater.socket"
LEGACY_DIRECTORIES="etc:/etc/our-runner:/etc/meltora-runner state:/var/lib/our-runner:/var/lib/meltora-runner updater_state:/var/lib/our-runner-updater:/var/lib/meltora-runner-updater log:/var/log/our-runner:/var/log/meltora-runner"
CONFIG_FILES="config:config.yaml updater_config:updater.yaml trust:update-trust.json"
UPDATE_CONFIG_FILES="config.yaml updater.yaml update-trust.json"
LEGACY_UPDATER_DIGESTS="12838870f9e67352f0b16ec554836eb9f6fd1714538efff679015a3e4d967502 3697d5da79d7fde62487f0f0d5c5e3f49af202c500437ea4636efafc2d146db0"
SHIPPED_UPDATER_DIGESTS="05b425082106756b4f159120dae64f0ccf4340cf1860e881cee501a7348ab9bf e5b386730d0cd266cb7f42c69088fad2232ca575841fc6123853cadeb72ec34e fba9e13fb08bf2fa1f051f87aa376ddac503373564f04956e60f775a2726987e"
SHIPPED_TRUST_DIGESTS="e1b670f50218745d545de608969913a01af62f760739fcbe67ca5cbf78e2c420 be352744ca8d41a6fef19c0e8edeaef3d96a8395c18422e7b01d49a588cb3210"
UPDATER_CONFIG_KEPT=0
TRUST_KEPT=0
JOURNAL=$(root_path /var/lib/meltora-runner-adoption.journal)
LINGER_DIR=$(root_path /var/lib/systemd/linger)
SUBID_FILES="$(root_path /etc/subuid) $(root_path /etc/subgid)"
TARGET_SLOT="$VERSIONS_DIR/$SLOT"
SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
PACKAGED_JOB_IMAGE="$SCRIPT_DIR/job-image.txt"
PACKAGED_JOB_IMAGE_ERROR="packaging/job-image.txt must hold one image reference pinned by a sha256 digest; download the release archive again"
JOB_IMAGE=
if [ -e "$PACKAGED_JOB_IMAGE" ] || [ -L "$PACKAGED_JOB_IMAGE" ]; then
    [ -f "$PACKAGED_JOB_IMAGE" ] && [ ! -L "$PACKAGED_JOB_IMAGE" ] && [ "$(wc -c < "$PACKAGED_JOB_IMAGE")" -le 600 ] || \
        fail "$PACKAGED_JOB_IMAGE_ERROR"
    packaged_job_image=$(cat "$PACKAGED_JOB_IMAGE")
    if [ "$packaged_job_image" != unpublished-snapshot ]; then
        [ "$(image_reference_form "$packaged_job_image" || true)" = digest ] || fail "$PACKAGED_JOB_IMAGE_ERROR"
        JOB_IMAGE=$packaged_job_image
    fi
fi
[ "$JOB_IMAGE_FLAG_SET" -eq 0 ] || JOB_IMAGE=$JOB_IMAGE_FLAG

ADOPTING=0
INSTALL_STARTED=0
COMMITTED=0
ROLLBACK_DIR=
STATE_DIR_NOTE=
ROOTLESS_NOTE=
LEGACY_STATE_DIR=
INSTALL_RECORD=

install_record() {
    if [ "$ADOPTING" -eq 1 ]; then
        journal_record "$1"
    else
        INSTALL_RECORD="$INSTALL_RECORD
$1"
    fi
}

record_lines() {
    if [ "$1" = journal ]; then
        sed -n "s/^$2=//p" "$JOURNAL"
    else
        printf '%s\n' "$INSTALL_RECORD" | sed -n "s/^$2=//p"
    fi
}

record_value() {
    record_lines "$1" "$2" | tail -n 1
}

record_directory_attributes() {
    directory=$1
    [ -d "$directory" ] || return 0
    current=$(stat -c '%a:%u:%g' "$directory")
    printf '%s\n' "$current" | grep -Eqx '[0-7]{3,4}:[0-9]+:[0-9]+' || fail "cannot read the mode and owner of $directory"
    source=memory
    [ "$ADOPTING" -eq 0 ] || source=journal
    if record_lines "$source" dir_attributes | sed 's/^[0-7]*:[0-9]*:[0-9]*://' | grep -Fqx "$directory"; then
        return 0
    fi
    install_record "dir_attributes=$current:$directory"
}

restore_directory_attributes() {
    record_lines "$1" dir_attributes | sed '1!G;h;$!d' | {
        restored=0
        while IFS= read -r entry; do
            [ -n "$entry" ] || continue
            mode=${entry%%:*}
            rest=${entry#*:}
            owner=${rest%%:*}
            rest=${rest#*:}
            group=${rest%%:*}
            path=${rest#*:}
            [ -d "$path" ] && [ ! -L "$path" ] || continue
            restore_attributes "$path" "$mode $owner $group" || restored=1
        done
        return "$restored"
    }
}

ensure_real_directory() {
    directory=$1
    mode=$2
    if [ -L "$directory" ]; then
        fail "refusing symlinked directory: $directory"
    fi
    record_directory_attributes "$directory"
    install -d -m "$mode" "$directory"
    [ -d "$directory" ] && [ ! -L "$directory" ] || fail "unsafe directory boundary: $directory"
}

atomic_replace() {
    source_path=$1
    destination_path=$2
    # GNU mv uses -T to avoid following a destination symlink to a directory;
    # BSD mv provides the equivalent behavior with -h.
    if mv -Tf "$source_path" "$destination_path" 2>/dev/null; then
        return
    fi
    if mv -hf "$source_path" "$destination_path" 2>/dev/null; then
        return
    fi
    return 1
}

copy_atomic() {
    cp -p "$1" "$2.copy.$$" && mv -f "$2.copy.$$" "$2"
}

sync_path() {
    sync -f "$1" >/dev/null 2>&1 || sync
}

exists_path() {
    [ -e "$1" ] || [ -L "$1" ]
}

user_exists() {
    id -u "$1" >/dev/null 2>&1
}

group_exists() {
    getent group "$1" >/dev/null 2>&1
}

device_of() {
    stat -c %d "$1" 2>/dev/null || stat -f %d "$1"
}

test_hook() {
    [ -n "$DESTDIR" ] || return 0
    case "${INSTALL_TEST_HOOK:-}" in
        "$1:fail") fail "injected failure at $1" ;;
        "$1:kill") kill -9 "$$" ;;
    esac
}

unit_key() {
    case "$1" in
        *-updater.service) printf '%s\n' updater ;;
        *-updater.socket) printf '%s\n' socket ;;
        *) printf '%s\n' runner ;;
    esac
}

journal_record() {
    printf '%s\n' "$1" >> "$JOURNAL"
    sync_path "$JOURNAL"
}

journal_value() {
    sed -n "s/^$1=//p" "$JOURNAL" | tail -n 1
}

rename_subids() {
    from=$1
    to=$2
    for subid_file in $SUBID_FILES; do
        [ -f "$subid_file" ] && [ ! -L "$subid_file" ] || continue
        grep -q "^$from:" "$subid_file" || continue
        cp -p "$subid_file" "$subid_file.meltora.$$"
        sed "s/^$from:/$to:/" "$subid_file" > "$subid_file.meltora.$$"
        mv -f "$subid_file.meltora.$$" "$subid_file"
        sync_path "$subid_file"
    done
}

legacy_rewrite() {
    if [ "$1" = 1 ]; then
        sed -E -e 's#/var/lib/our-runner-updater#/var/lib/meltora-runner-updater#g' \
            -e 's#/var/lib/our-runner/\.#/var/lib/meltora-runner/.#g' \
            -e 's#/var/lib/our-runner([^-A-Za-z0-9_.]|$)#/var/lib/meltora-runner/state\1#g' \
            -e 's#/etc/our-runner/#/etc/meltora-runner/#g'
    else
        sed -e 's|/var/lib/our-runner|/var/lib/meltora-runner|g' -e 's|/etc/our-runner/|/etc/meltora-runner/|g'
    fi
}

is_legacy_default_state() {
    [ "$1" = "$LEGACY_HOME_PATH" ] || [ "$1" = "$LEGACY_HOME_PATH/" ]
}

subid_entry_present() {
    [ -f "$1" ] && awk -F: -v name="$RUNNER_USER" -v uid="$runner_uid" \
        '$1 == name || $1 == uid { found = 1 } END { exit !found }' "$1"
}

next_subid_start() {
    start=$SUBID_FLOOR
    for subid_file in $SUBID_FILES; do
        [ -f "$subid_file" ] || continue
        end=$(awk -F: '$2 ~ /^[0-9]+$/ && $3 ~ /^[0-9]+$/ { e = $2 + $3; if (e > m) m = e } END { printf "%.0f\n", m + 0 }' "$subid_file")
        printf '%s\n' "$end" | grep -Eqx '[0-9]+' || fail "cannot read the ranges in $subid_file"
        [ "$end" -le "$start" ] || start=$end
    done
    printf '%s\n' "$start"
}

allocate_subids() {
    for subid_file in $SUBID_FILES; do
        if exists_path "$subid_file"; then
            [ -f "$subid_file" ] && [ ! -L "$subid_file" ] || fail "$subid_file must be a regular file"
        fi
    done
    if subid_entry_present "$(root_path /etc/subuid)" && subid_entry_present "$(root_path /etc/subgid)"; then
        return 0
    fi
    start=$(next_subid_start)
    last=$((start + SUBID_COUNT - 1))
    [ "$last" -le "$SUBID_CEILING" ] || fail "no free range of $SUBID_COUNT subordinate ids is left above $start in /etc/subuid and /etc/subgid"
    set --
    for kind in uid gid; do
        subid_file=$(root_path "/etc/sub$kind")
        if subid_entry_present "$subid_file"; then continue; fi
        if ! exists_path "$subid_file"; then
            install_record "created_sub$kind=1"
            (umask 022 && : > "$subid_file")
            chown root:root "$subid_file"
            chmod 0644 "$subid_file"
        fi
        install_record "sub${kind}s=$start-$last"
        set -- "$@" "--add-sub${kind}s" "$start-$last"
    done
    usermod "$@" "$RUNNER_USER"
    echo "allocated subordinate ids $start-$last to $RUNNER_USER"
    test_hook step-8-subids
}

run_as_runner() {
    runuser -u "$RUNNER_USER" -- env HOME="$RUNNER_HOME_PATH" XDG_RUNTIME_DIR="/run/user/$runner_uid" \
        DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$runner_uid/bus" PATH=/usr/sbin:/usr/bin:/sbin:/bin "$@"
}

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

verify_runner_owned() {
    path=$1
    kind=$2
    mode=${3:-}
    if [ -n "$mode" ]; then
        expected="$kind $(id -u "$RUNNER_USER") $mode"
        actual=$(stat -c '%F %u %a' "$path" 2>/dev/null) || actual=missing
    else
        expected="$kind $(id -u "$RUNNER_USER")"
        actual=$(stat -c '%F %u' "$path" 2>/dev/null) || actual=missing
    fi
    [ "$actual" = "$expected" ] || fail "${path#"$DESTDIR"} is '$actual', expected '$expected'; refusing to continue"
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

dropin_lines() {
    printf '%s\n' '[Unit]' "Wants=user@$1.service" "After=user@$1.service" '' '[Service]' \
        "Environment=XDG_RUNTIME_DIR=/run/user/$1" \
        "Environment=DOCKER_HOST=unix:///run/user/$1/docker.sock" \
        "BindPaths=-/run/user/$1" \
        'TimeoutStartSec=120' \
        "ExecStartPre=/usr/bin/timeout 90 /bin/sh -c 'until /usr/bin/timeout 10 docker --host unix:///run/user/$1/docker.sock version >/dev/null 2>&1; do sleep 2; done'"
}

runner_uid_value() {
    runner_uid=$(id -u "$RUNNER_USER")
    printf '%s\n' "$runner_uid" | grep -Eqx '[0-9]+' || fail "cannot read the UID of $RUNNER_USER"
}

missing_rootless_tools() {
    missing=
    for tool in $ROOTLESS_TOOLS; do
        command -v "$tool" >/dev/null 2>&1 || missing="$missing $tool"
    done
    printf '%s\n' "${missing# }"
}

rootless_packages() {
    packages=
    case " $1 " in
        *" dockerd-rootless-setuptool.sh "*) packages=docker-ce-rootless-extras ;;
    esac
    case " $1 " in
        *" newuidmap "*|*" newgidmap "*) packages="${packages:+$packages }uidmap" ;;
    esac
    printf '%s\n' "$packages"
}

docker_apt_repository() {
    for apt_source in "$(root_path /etc/apt/sources.list)" "$(root_path /etc/apt/sources.list.d)"/*.list \
        "$(root_path /etc/apt/sources.list.d)"/*.sources; do
        [ -f "$apt_source" ] || continue
        grep -Eq '^[^#]*https?://download\.docker\.com/' "$apt_source" && return 0
    done
    return 1
}

check_rootless_prerequisites() {
    [ "$SETUP_ROOTLESS" -eq 1 ] || return 0
    missing=$(missing_rootless_tools)
    [ -n "$missing" ] || return 0
    case " $missing " in
        *" runuser "*|*" loginctl "*)
            fail "rootless Docker setup needs runuser and loginctl from util-linux and systemd (missing: $missing); install them, then rerun this installer, $ROOTLESS_OPT_OUT_HINT; nothing was changed"
            ;;
        *" docker "*)
            fail "rootless Docker needs Docker Engine, and the docker command was not found (missing: $missing); $ROOTLESS_INSTALL_HINT, then rerun this installer, $ROOTLESS_OPT_OUT_HINT; nothing was changed"
            ;;
    esac
    packages=$(rootless_packages "$missing")
    command -v apt-get >/dev/null 2>&1 || \
        fail "rootless Docker needs $packages (missing: $missing), and this host has no apt-get; install Docker Engine with its rootless extras and the newuidmap and newgidmap tools for your distribution (https://docs.docker.com/engine/install/), then rerun this installer, $ROOTLESS_OPT_OUT_HINT; nothing was changed"
    case " $packages " in
        *" docker-ce-rootless-extras "*)
            docker_apt_repository || \
                fail "rootless Docker needs $packages (missing: $missing), and the Docker apt repository is not configured; $ROOTLESS_INSTALL_HINT, then rerun this installer, $ROOTLESS_OPT_OUT_HINT; nothing was changed"
            ;;
    esac
    echo "installing $packages with apt-get for rootless Docker (missing: $missing)"
    DEBIAN_FRONTEND=noninteractive apt-get install -y $packages || \
        fail "apt-get install -y $packages failed; read its output above, fix the cause and rerun this installer"
    missing=$(missing_rootless_tools)
    [ -z "$missing" ] || fail "rootless Docker still misses $missing after apt-get install -y $packages; $ROOTLESS_INSTALL_HINT, then rerun this installer"
}

setup_rootless_docker() {
    for tool in dockerd-rootless-setuptool.sh newuidmap newgidmap docker runuser loginctl; do
        command -v "$tool" >/dev/null 2>&1 || fail "rootless Docker setup needs $tool; install Docker Engine with docker-ce-rootless-extras and the uidmap package, then rerun"
    done
    setuptool=$(command -v dockerd-rootless-setuptool.sh)
    runner_uid_value
    allocate_subids
    if [ ! -e "$LINGER_DIR/$RUNNER_USER" ]; then
        install_record rootless_linger=1
        loginctl enable-linger "$RUNNER_USER"
    fi
    if ! systemctl is-active "user@$runner_uid.service" >/dev/null 2>&1; then
        install_record rootless_started=1
    fi
    systemctl start "user@$runner_uid.service"
    [ -d "$(root_path "/run/user/$runner_uid")" ] || fail "the user manager of $RUNNER_USER did not create /run/user/$runner_uid"
    if ! as_runner test -f "$RUNNER_HOME/.config/systemd/user/docker.service"; then
        install_record rootless_installed=1
        run_as_runner "$setuptool" install || \
            fail "dockerd-rootless-setuptool.sh install failed for $RUNNER_USER; read its output above, fix the cause (on Ubuntu 24.04 rootlesskit may need an AppArmor profile) and rerun"
    fi
    security=$(run_as_runner env "DOCKER_HOST=unix:///run/user/$runner_uid/docker.sock" docker info --format '{{json .SecurityOptions}}') || \
        fail "docker info failed for $RUNNER_USER after the rootless Docker setup"
    case "$security" in
        *name=rootless*) ;;
        *) fail "Docker for $RUNNER_USER is not running rootless; docker info reports $security" ;;
    esac
    echo "rootless Docker is running for $RUNNER_USER at unix:///run/user/$runner_uid/docker.sock"
}

undo_rootless() {
    source=$1
    user_exists "$RUNNER_USER" || return 0
    runner_uid=$(id -u "$RUNNER_USER")
    if [ "$(record_value "$source" rootless_installed)" = 1 ] && command -v dockerd-rootless-setuptool.sh >/dev/null 2>&1 && \
        [ -d "$(root_path "/run/user/$runner_uid")" ]; then
        run_as_runner "$(command -v dockerd-rootless-setuptool.sh)" uninstall >/dev/null 2>&1 || true
    fi
    if [ "$(record_value "$source" rootless_started)" = 1 ]; then
        systemctl stop "user@$runner_uid.service" >/dev/null 2>&1 || true
    fi
    if [ "$(record_value "$source" rootless_linger)" = 1 ] && [ -e "$LINGER_DIR/$RUNNER_USER" ]; then
        undo loginctl disable-linger "$RUNNER_USER"
    fi
    for kind in uid gid; do
        subid_file=$(root_path "/etc/sub$kind")
        range=$(record_value "$source" "sub${kind}s")
        if [ -n "$range" ] && [ -f "$subid_file" ] && \
            grep -Fqx "$RUNNER_USER:${range%-*}:$SUBID_COUNT" "$subid_file"; then
            undo usermod "--del-sub${kind}s" "$range" "$RUNNER_USER"
        fi
        if [ "$(record_value "$source" "created_sub$kind")" = 1 ] && [ -f "$subid_file" ] && [ ! -s "$subid_file" ]; then
            undo rm -f "$subid_file"
        fi
    done
}

write_docker_host_dropin() {
    runner_uid_value
    if exists_path "$DROPIN_DIR"; then
        [ -d "$DROPIN_DIR" ] && [ ! -L "$DROPIN_DIR" ] || fail "/etc/systemd/system/meltora-runner.service.d is not a real directory"
    else
        install_record dropin_dir_created=1
    fi
    ensure_real_directory "$DROPIN_DIR" 0755
    if exists_path "$DROPIN"; then
        [ -f "$DROPIN" ] && [ ! -L "$DROPIN" ] || fail "/etc/systemd/system/meltora-runner.service.d/docker-host.conf is not a regular file"
        if [ "$ADOPTING" -eq 0 ]; then
            dropin_attributes=$(stat -c '%a %u %g' "$DROPIN")
            printf '%s\n' "$dropin_attributes" | grep -Eqx '[0-7]{3,4} [0-9]+ [0-9]+' || fail "cannot read the mode and owner of the drop-in"
            install -m 0600 "$DROPIN" "$ROLLBACK_DIR/docker-host.conf"
            install_record "dropin_attributes=$dropin_attributes"
        fi
    fi
    DROPIN_CHANGED=1
    staged="$DROPIN.install.$$"
    rm -f "$staged"
    dropin_lines "$runner_uid" > "$staged"
    chown root:root "$staged"
    chmod 0644 "$staged"
    mv -f "$staged" "$DROPIN"
    sync_path "$DROPIN_DIR"
    test_hook step-8-docker-host
}

is_alias_link() {
    [ -L "$1" ] || return 1
    case "$(readlink "$1")" in
        meltora-runner.service|*/meltora-runner.service) return 0 ;;
    esac
    return 1
}

legacy_paths_present() {
    include_opt=$1
    found=
    for path in /etc/our-runner /var/lib/our-runner /var/lib/our-runner-updater /var/log/our-runner; do
        if exists_path "$(root_path "$path")"; then found="$found $path"; fi
    done
    if [ "$include_opt" -eq 1 ] && exists_path "$(root_path /opt/our-runner)"; then
        found="$found /opt/our-runner"
    fi
    for unit in $LEGACY_UNITS; do
        unit_path="$SYSTEMD_DIR/$unit"
        if exists_path "$unit_path" && ! is_alias_link "$unit_path"; then
            found="$found /etc/systemd/system/$unit"
        fi
    done
    if exists_path "$TMPFILES_DIR/$LEGACY_TMPFILES_NAME"; then
        found="$found /etc/tmpfiles.d/$LEGACY_TMPFILES_NAME"
    fi
    if user_exists "$LEGACY_USER"; then found="$found user:$LEGACY_USER"; fi
    printf '%s\n' "${found# }"
}

fail_unexplained() {
    fail "cannot adopt the legacy our-runner install: $1, and no adoption journal explains it; manual recovery: move every meltora-runner path, user and unit aside (or restore the host from backup) so that only the legacy our-runner install remains, then rerun this installer"
}

yaml_value() {
    sed -n "s/^$1:[[:space:]]*//p" "$2" | tail -n 1 | sed -e 's/[[:space:]]*#.*$//' -e 's/^"\(.*\)"$/\1/' -e "s/^'\\(.*\\)'\$/\\1/"
}

with_enabled() {
    sed -E "s/^enabled:[[:space:]]*(true|false)[[:space:]]*\$/enabled: $2/" "$1"
}

normalized_digest() {
    with_enabled "$1" false | sha256sum | cut -c1-64
}

file_digest() {
    sha256sum < "$1" | cut -c1-64
}

listed() {
    for listed_digest in $2; do
        [ "$listed_digest" != "$1" ] || return 0
    done
    return 1
}

back_up_update_file() {
    path="$CONFIG_DIR/$1"
    [ -f "$path" ] && [ ! -L "$path" ] || fail "$2 must be a regular file"
    copy_atomic "$path" "$path.pre-install"
}

replace_update_file() {
    staged="$CONFIG_DIR/$1.install.$$"
    rm -f "$staged"
    cat > "$staged"
    chown "root:$RUNNER_USER" "$staged"
    chmod 0640 "$staged"
    mv -f "$staged" "$CONFIG_DIR/$1"
}

install_updater_config() {
    path="$CONFIG_DIR/updater.yaml"
    shipped="$SCRIPT_DIR/updater.yaml"
    enabled=$(yaml_value enabled "$shipped")
    if ! exists_path "$path"; then
        CREATED_UPDATER_CONFIG=1
    else
        back_up_update_file updater.yaml "updater configuration"
        digest=$(normalized_digest "$path")
        if listed "$digest" "$SHIPPED_UPDATER_DIGESTS"; then
            enabled=$(yaml_value enabled "$path")
        elif ! listed "$digest" "$LEGACY_UPDATER_DIGESTS"; then
            UPDATER_CONFIG_KEPT=1
        fi
    fi
    if [ "$UPDATER_CONFIG_KEPT" -eq 0 ]; then
        [ "$AUTO_UPDATE" -eq 1 ] || enabled=false
        case "$enabled" in
            true|false) ;;
            *) fail "the shipped updater.yaml has no valid enabled value" ;;
        esac
        rendered=$(with_enabled "$shipped" "$enabled") || fail "could not render the updater configuration from $shipped"
        [ -n "$rendered" ] || fail "the rendered updater configuration from $shipped is empty"
        printf '%s\n' "$rendered" | replace_update_file updater.yaml
    fi
    chown "root:$RUNNER_USER" "$path"
    chmod 0640 "$path"
}

install_trust_file() {
    path="$CONFIG_DIR/update-trust.json"
    shipped="$SCRIPT_DIR/update-trust.json"
    if ! exists_path "$path"; then
        CREATED_TRUST=1
        replace_update_file update-trust.json < "$shipped"
    else
        back_up_update_file update-trust.json "update trust store"
        if listed "$(file_digest "$path")" "$SHIPPED_TRUST_DIGESTS"; then
            replace_update_file update-trust.json < "$shipped"
        elif ! cmp -s "$path" "$shipped"; then
            TRUST_KEPT=1
        fi
    fi
    chown "root:$RUNNER_USER" "$path"
    chmod 0640 "$path"
}

placeholder_job_image() {
    case "$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')" in
        "$PLACEHOLDER_JOB_IMAGE_REGISTRY"*) return 0 ;;
    esac
    return 1
}

apply_job_image() {
    path="$CONFIG_DIR/config.yaml"
    current=$(yaml_value job_image "$path")
    if ! placeholder_job_image "$current"; then
        if [ "$JOB_IMAGE_FLAG_SET" -eq 1 ] && [ "$current" != "$JOB_IMAGE_FLAG" ]; then
            echo "warning: --job-image was not applied: /etc/meltora-runner/config.yaml does not hold the registry.example.com placeholder, and the installer never changes a job_image an operator set; edit job_image there to change it" >&2
        elif [ -n "$current" ]; then
            if [ -n "$JOB_IMAGE" ] && [ "$current" != "$JOB_IMAGE" ]; then
                echo "kept job_image $current in /etc/meltora-runner/config.yaml; this release ships $JOB_IMAGE"
            else
                echo "kept job_image $current in /etc/meltora-runner/config.yaml"
            fi
        fi
        return 0
    fi
    if [ -z "$JOB_IMAGE" ]; then
        echo "warning: /etc/meltora-runner/config.yaml still holds the placeholder job_image $current, so the runner cannot start jobs; rerun this installer with --job-image <ref>, or set job_image to the reference in the job-image.txt asset of this release" >&2
        return 0
    fi
    if [ "$(grep -c '^job_image:' "$path")" -ne 1 ]; then
        echo "warning: /etc/meltora-runner/config.yaml holds the placeholder job_image on more than one line, so it was not changed; set job_image to $JOB_IMAGE by hand" >&2
        return 0
    fi
    [ "$CREATED_CONFIG" -eq 1 ] || back_up_update_file config.yaml "runner configuration"
    sed "s|^job_image:.*\$|job_image: $JOB_IMAGE|" "$path" | replace_update_file config.yaml
    if [ "$CREATED_CONFIG" -eq 1 ]; then
        echo "set job_image in /etc/meltora-runner/config.yaml to $JOB_IMAGE"
    else
        echo "replaced the placeholder job_image in /etc/meltora-runner/config.yaml with $JOB_IMAGE"
    fi
}

restore_update_files() {
    restored=0
    for name in $UPDATE_CONFIG_FILES; do
        rm -f "$CONFIG_DIR/$name".install.* "$CONFIG_DIR/$name".pre-install.copy.* 2>/dev/null || true
        if [ -f "$CONFIG_DIR/$name.pre-install" ]; then
            mv -f "$CONFIG_DIR/$name.pre-install" "$CONFIG_DIR/$name" || restored=1
        fi
    done
    return "$restored"
}

discard_update_backups() {
    for name in $UPDATE_CONFIG_FILES; do
        rm -f "$CONFIG_DIR/$name.pre-install" "$CONFIG_DIR/$name".pre-install.copy.* "$CONFIG_DIR/$name".install.*
    done
}

report_auto_update() {
    config="$CONFIG_DIR/updater.yaml"
    channel=$(yaml_value channel "$config")
    label=${channel:+ ($channel)}
    if [ "$UPDATER_CONFIG_KEPT" -eq 1 ]; then
        echo "kept the customised /etc/meltora-runner/updater.yaml as it is"
    fi
    if [ "$(yaml_value enabled "$config")" = true ]; then
        echo "automatic updates: on$label. Turn off with: sudo meltora-runner auto-update off"
        if [ "$UPDATER_CONFIG_KEPT" -eq 1 ] && [ "$AUTO_UPDATE" -eq 0 ]; then
            echo "warning: --no-auto-update did not change the customised /etc/meltora-runner/updater.yaml; turn updates off with: sudo meltora-runner auto-update off" >&2
        fi
    else
        echo "automatic updates: off$label. Turn on with: sudo meltora-runner auto-update on"
    fi
    if [ "$TRUST_KEPT" -eq 1 ]; then
        echo "warning: kept the customised /etc/meltora-runner/update-trust.json; it is not a trust file shipped by a meltora-runner release" >&2
    fi
}

adoption_preconditions() {
    for unit in $LEGACY_UNITS; do
        if systemctl is-active "$unit" >/dev/null 2>&1; then
            fail "$unit is active. To move this host to meltora-runner, drain the runner in the dashboard, then run: sudo systemctl stop our-runner our-runner-updater our-runner-updater.socket, then rerun this installer"
        fi
    done
    if ! user_exists "$LEGACY_USER" || ! group_exists "$LEGACY_USER"; then
        fail_unexplained "legacy our-runner paths exist but the user or group our-runner is missing"
    fi
    for path in /etc/meltora-runner /var/lib/meltora-runner /var/lib/meltora-runner-updater /var/log/meltora-runner \
        /opt/meltora-runner /usr/bin/meltora-runner "/etc/tmpfiles.d/$TMPFILES_NAME" \
        /etc/systemd/system/meltora-runner.service /etc/systemd/system/meltora-runner-updater.service \
        /etc/systemd/system/meltora-runner-updater.socket /etc/systemd/system/meltora-runner.service.d; do
        if exists_path "$(root_path "$path")"; then
            fail_unexplained "$path already exists while legacy our-runner paths remain"
        fi
    done
    if user_exists "$RUNNER_USER"; then fail_unexplained "the user $RUNNER_USER already exists"; fi
    if group_exists "$RUNNER_USER"; then fail_unexplained "the group $RUNNER_USER already exists"; fi
    for subid_file in $SUBID_FILES; do
        if [ -f "$subid_file" ] && grep -q "^$RUNNER_USER:" "$subid_file"; then
            fail_unexplained "$(basename "$subid_file") already has a $RUNNER_USER entry"
        fi
    done
    for entry in $LEGACY_DIRECTORIES; do
        rest=${entry#*:}
        old=${rest%%:*}
        new=${rest#*:}
        source_path=$(root_path "$old")
        exists_path "$source_path" || continue
        [ ! -L "$source_path" ] || fail "cannot adopt the legacy install: $old is a symlink; replace it with the real directory and rerun"
        [ -d "$source_path" ] || fail "cannot adopt the legacy install: $old is not a directory"
        parent=$(dirname "$new")
        [ "$(device_of "$source_path")" = "$(device_of "$(root_path "$parent")")" ] || \
            fail "cannot adopt the legacy install: $old is not on the same filesystem as $parent, so it cannot be renamed atomically; move it to $new by hand only after reading the README upgrade section"
    done
    for unit in $LEGACY_UNITS; do
        unit_path="$SYSTEMD_DIR/$unit"
        if exists_path "$unit_path"; then
            [ -f "$unit_path" ] && [ ! -L "$unit_path" ] || fail "cannot adopt the legacy install: /etc/systemd/system/$unit is not a regular file"
        fi
    done
    legacy_tmpfiles="$TMPFILES_DIR/$LEGACY_TMPFILES_NAME"
    if exists_path "$legacy_tmpfiles"; then
        [ -f "$legacy_tmpfiles" ] && [ ! -L "$legacy_tmpfiles" ] || fail "cannot adopt the legacy install: /etc/tmpfiles.d/$LEGACY_TMPFILES_NAME is not a regular file"
    fi
    if [ -L "$COMPAT_LINK" ]; then
        [ "$(readlink "$COMPAT_LINK")" = "$LEGACY_COMPAT_TARGET" ] || fail "cannot adopt the legacy install: /usr/bin/our-runner links somewhere unexpected"
    elif [ -e "$COMPAT_LINK" ]; then
        [ -f "$COMPAT_LINK" ] || fail "cannot adopt the legacy install: /usr/bin/our-runner is not a regular file"
    fi
    legacy_config=$(root_path /etc/our-runner)
    for name in config.yaml updater.yaml update-trust.json; do
        if exists_path "$legacy_config/$name"; then
            [ -f "$legacy_config/$name" ] && [ ! -L "$legacy_config/$name" ] || fail "cannot adopt the legacy install: /etc/our-runner/$name is not a regular file"
        fi
        if exists_path "$legacy_config/$name.pre-meltora"; then
            fail_unexplained "/etc/our-runner/$name.pre-meltora already exists"
        fi
    done
    if [ -f "$legacy_config/config.yaml" ]; then
        LEGACY_STATE_DIR=$(yaml_value state_dir "$legacy_config/config.yaml")
        if [ -n "$LEGACY_STATE_DIR" ] && ! is_legacy_default_state "$LEGACY_STATE_DIR"; then
            STATE_DIR_NOTE="state_dir is $LEGACY_STATE_DIR, not /var/lib/our-runner; it was kept as-is, so check that the $RUNNER_USER user can still use it"
        fi
    fi
    if [ -n "$LEGACY_STATE_DIR" ]; then
        printf '%s\n' "$LEGACY_STATE_DIR" | grep -Eqx '/[A-Za-z0-9._/-]*' || \
            fail "cannot adopt the legacy install: config.yaml state_dir $LEGACY_STATE_DIR is not a plain absolute path"
        if is_legacy_default_state "$LEGACY_STATE_DIR" && exists_path "$(root_path "$LEGACY_HOME_PATH/state")"; then
            fail "cannot adopt the legacy install: $LEGACY_HOME_PATH/state already exists, but meltora-runner keeps its state in $RUNNER_STATE_PATH and moves the runner files there; rename $LEGACY_HOME_PATH/state and rerun"
        fi
        legacy_local=$(root_path "${LEGACY_STATE_DIR%/}/runner.local.yaml")
        if exists_path "$legacy_local"; then
            [ -f "$legacy_local" ] && [ ! -L "$legacy_local" ] || fail "cannot adopt the legacy install: ${LEGACY_STATE_DIR%/}/runner.local.yaml is not a regular file"
            [ "$(stat -c %u "$legacy_local")" = "$(id -u "$LEGACY_USER")" ] || \
                fail "cannot adopt the legacy install: ${LEGACY_STATE_DIR%/}/runner.local.yaml is not owned by $LEGACY_USER; chown it to $LEGACY_USER and rerun"
        fi
        if exists_path "$legacy_local.pre-meltora"; then
            fail_unexplained "${LEGACY_STATE_DIR%/}/runner.local.yaml.pre-meltora already exists"
        fi
    fi
    if [ -f "$legacy_config/updater.yaml" ]; then
        trust_file=$(yaml_value trust_file "$legacy_config/updater.yaml")
        if [ -n "$trust_file" ] && [ "$trust_file" != /etc/our-runner/update-trust.json ]; then
            fail "cannot adopt the legacy install: updater.yaml trust_file is $trust_file, not the legacy default /etc/our-runner/update-trust.json; set it to /etc/meltora-runner/update-trust.json after the move by hand, or reset it, then rerun"
        fi
        runner_user=$(yaml_value expected_runner_user "$legacy_config/updater.yaml")
        if [ -n "$runner_user" ] && [ "$runner_user" != "$LEGACY_USER" ]; then
            fail "cannot adopt the legacy install: updater.yaml expected_runner_user is $runner_user, not the legacy default $LEGACY_USER; reset it, then rerun"
        fi
    fi
}

adoption_begin() {
    legacy_uid=$(id -u "$LEGACY_USER")
    legacy_gid=$(getent group "$LEGACY_USER" | cut -d: -f3)
    legacy_home=$(getent passwd "$LEGACY_USER" | cut -d: -f6)
    printf '%s\n' "$legacy_uid" | grep -Eq '^[0-9]+$' || fail "cannot read the UID of $LEGACY_USER"
    printf '%s\n' "$legacy_gid" | grep -Eq '^[0-9]+$' || fail "cannot read the GID of $LEGACY_USER"
    printf '%s\n' "$legacy_home" | grep -Eq '^/[A-Za-z0-9._/-]*$' || fail "the home directory of $LEGACY_USER is unsafe"
    rm -f "$JOURNAL.new"
    (umask 077 && printf '%s\n' "version=2" > "$JOURNAL.new")
    chown root:root "$JOURNAL.new"
    chmod 0600 "$JOURNAL.new"
    sync_path "$JOURNAL.new"
    test_hook journal-staged
    mv -f "$JOURNAL.new" "$JOURNAL"
    sync_path "$JOURNAL"
    test_hook journal-created
    journal_record "uid=$legacy_uid"
    journal_record "gid=$legacy_gid"
    journal_record "home=$legacy_home"
    for unit in $LEGACY_UNITS; do
        state=0
        if systemctl is-enabled "$unit" >/dev/null 2>&1; then state=1; fi
        journal_record "enabled_$(unit_key "$unit")=$state"
    done
    linger=0
    if [ -e "$LINGER_DIR/$LEGACY_USER" ]; then linger=1; fi
    journal_record "linger=$linger"
    for entry in $LEGACY_DIRECTORIES; do
        key=${entry%%:*}
        rest=${entry#*:}
        had=0
        if [ -d "$(root_path "${rest%%:*}")" ]; then had=1; fi
        journal_record "had_$key=$had"
    done
    for entry in $CONFIG_FILES; do
        had=0
        if [ -f "$(root_path /etc/our-runner)/${entry#*:}" ]; then had=1; fi
        journal_record "had_${entry%%:*}=$had"
    done
    split=0
    if [ -n "$LEGACY_STATE_DIR" ] && is_legacy_default_state "$LEGACY_STATE_DIR"; then split=1; fi
    journal_record "split_state=$split"
    had_state_subdir=0
    if [ -d "$(root_path "$LEGACY_HOME_PATH/state")" ]; then had_state_subdir=1; fi
    journal_record "had_state_subdir=$had_state_subdir"
    local_path=
    if [ -n "$LEGACY_STATE_DIR" ] && [ -f "$(root_path "${LEGACY_STATE_DIR%/}/runner.local.yaml")" ]; then
        adopted_state=$(printf '%s\n' "${LEGACY_STATE_DIR%/}" | legacy_rewrite "$split")
        if [ "$adopted_state" != "${LEGACY_STATE_DIR%/}" ]; then local_path="$adopted_state/runner.local.yaml"; fi
    fi
    journal_record "local=$local_path"
    compat=absent
    if [ -L "$COMPAT_LINK" ]; then
        compat=symlink
    elif [ -f "$COMPAT_LINK" ]; then
        compat=regular
    fi
    journal_record "compat=$compat"
}

adoption_step_1() {
    journal_record step=1
    test_hook step-1-recorded
    ensure_real_directory "$INSTALL_ROOT" 0755
    ensure_real_directory "$MIGRATION_DIR" 0700
    ensure_real_directory "$LEGACY_BACKUP_DIR" 0700
    for unit in $LEGACY_UNITS; do
        if [ -f "$SYSTEMD_DIR/$unit" ]; then copy_atomic "$SYSTEMD_DIR/$unit" "$LEGACY_BACKUP_DIR/$unit"; fi
    done
    if [ -f "$TMPFILES_DIR/$LEGACY_TMPFILES_NAME" ]; then
        copy_atomic "$TMPFILES_DIR/$LEGACY_TMPFILES_NAME" "$LEGACY_BACKUP_DIR/$LEGACY_TMPFILES_NAME"
    fi
    if [ "$(journal_value compat)" = regular ]; then
        copy_atomic "$COMPAT_LINK" "$LEGACY_BACKUP_DIR/usr-bin-our-runner"
    fi
    sync_path "$LEGACY_BACKUP_DIR"
    for unit in $LEGACY_UNITS; do
        if [ "$(journal_value "enabled_$(unit_key "$unit")")" = 1 ]; then systemctl disable "$unit"; fi
    done
    for unit in $LEGACY_UNITS; do
        rm -f "$SYSTEMD_DIR/$unit"
    done
    rm -f "$TMPFILES_DIR/$LEGACY_TMPFILES_NAME"
    systemctl daemon-reload
    test_hook step-1-done
}

adoption_step_2() {
    journal_record step=2
    test_hook step-2-recorded
    if [ "$(journal_value linger)" = 1 ]; then loginctl disable-linger "$LEGACY_USER"; fi
    systemctl stop "user@$(journal_value uid).service"
    test_hook step-2-done
}

adoption_step_3() {
    journal_record step=3
    test_hook step-3-recorded
    usermod -l "$RUNNER_USER" -d /var/lib/meltora-runner "$LEGACY_USER"
    groupmod -n "$RUNNER_USER" "$LEGACY_USER"
    rename_subids "$LEGACY_USER" "$RUNNER_USER"
    test_hook step-3-done
}

adoption_step_4() {
    journal_record step=4
    test_hook step-4-recorded
    moved=0
    for entry in $LEGACY_DIRECTORIES; do
        key=${entry%%:*}
        rest=${entry#*:}
        [ "$(journal_value "had_$key")" = 1 ] || continue
        old=$(root_path "${rest%%:*}")
        new=$(root_path "${rest#*:}")
        ! exists_path "$new" || fail "$new appeared during the adoption"
        mv "$old" "$new"
        sync_path "$(dirname "$new")"
        moved=$((moved + 1))
        [ "$moved" -ne 1 ] || test_hook step-4-partial
    done
    test_hook step-4-done
}

splitting_state() {
    [ "$(journal_value split_state)" = 1 ] && [ "$(journal_value had_state)" = 1 ]
}

adoption_step_5() {
    journal_record step=5
    test_hook step-5-recorded
    if splitting_state; then
        [ -d "$RUNNER_HOME" ] && [ ! -L "$RUNNER_HOME" ] || fail "$RUNNER_HOME_PATH disappeared during the adoption"
        ! exists_path "$RUNNER_STATE" || fail "$RUNNER_STATE_PATH appeared during the adoption"
        verify_runner_owned "$RUNNER_HOME" directory 700
        as_runner mkdir -m 0700 "$RUNNER_STATE" || fail_runner_state
        verify_runner_owned "$RUNNER_STATE" directory 700
        moved=0
        for entry in "$RUNNER_HOME"/*; do
            exists_path "$entry" || continue
            [ "$entry" != "$RUNNER_STATE" ] || continue
            as_runner mv -T "$entry" "$RUNNER_STATE/${entry##*/}" || fail "$RUNNER_USER could not move ${entry#"$DESTDIR"} into $RUNNER_STATE_PATH"
            moved=$((moved + 1))
            [ "$moved" -ne 1 ] || test_hook step-5-partial
        done
        as_runner sync -f "$RUNNER_STATE" >/dev/null 2>&1 || sync
        sync_path "$RUNNER_HOME"
    fi
    test_hook step-5-done
}

rewrite_legacy_paths() {
    path=$1
    copy_atomic "$path" "$path.pre-meltora"
    cp -p "$path" "$path.meltora.$$"
    legacy_rewrite "$(journal_value split_state)" < "$path" > "$path.meltora.$$"
    mv -f "$path.meltora.$$" "$path"
}

rewrite_runner_file() {
    path=$1
    shown=$2
    verify_runner_owned "$path" 'regular file'
    as_runner cp -p "$path" "$path.pre-meltora" || fail "$RUNNER_USER could not back up $shown"
    as_runner cp -p "$path" "$path.meltora.$$" || fail "$RUNNER_USER could not copy $shown"
    content=$(as_runner cat "$path.pre-meltora") || fail "$RUNNER_USER could not read $shown"
    printf '%s\n' "$content" | legacy_rewrite "$(journal_value split_state)" | \
        as_runner tee "$path.meltora.$$" > /dev/null || fail "$RUNNER_USER could not rewrite $shown"
    as_runner mv -fT "$path.meltora.$$" "$path" || fail "$RUNNER_USER could not replace $shown"
    verify_runner_owned "$path" 'regular file'
    verify_runner_owned "$path.pre-meltora" 'regular file'
    as_runner sync "$path" >/dev/null 2>&1 || sync
}

adoption_step_6() {
    journal_record step=6
    test_hook step-6-recorded
    if [ -f "$CONFIG_DIR/config.yaml" ]; then
        rewrite_legacy_paths "$CONFIG_DIR/config.yaml"
    fi
    local_path=$(journal_value local)
    if [ -n "$local_path" ]; then
        local_file=$(root_path "$local_path")
        rewrite_runner_file "$local_file" "$local_path"
    fi
    if [ -f "$CONFIG_DIR/updater.yaml" ]; then
        copy_atomic "$CONFIG_DIR/updater.yaml" "$CONFIG_DIR/updater.yaml.pre-meltora"
        cp -p "$CONFIG_DIR/updater.yaml" "$CONFIG_DIR/updater.yaml.meltora.$$"
        sed -e 's|^trust_file:[[:space:]]*/etc/our-runner/update-trust.json[[:space:]]*$|trust_file: /etc/meltora-runner/update-trust.json|' \
            -e 's|^expected_runner_user:[[:space:]]*our-runner[[:space:]]*$|expected_runner_user: meltora-runner|' \
            "$CONFIG_DIR/updater.yaml" > "$CONFIG_DIR/updater.yaml.meltora.$$"
        mv -f "$CONFIG_DIR/updater.yaml.meltora.$$" "$CONFIG_DIR/updater.yaml"
    fi
    sync_path "$CONFIG_DIR"
    test_hook step-6-done
}

adoption_step_7() {
    journal_record step=7
    test_hook step-7-recorded
    if [ "$(journal_value linger)" = 1 ]; then loginctl enable-linger "$RUNNER_USER"; fi
    test_hook step-7-done
}

adopted_path() {
    rest=${1#*:}
    case "$rest" in
        *:*) root_path "${rest#*:}" ;;
        *) printf '%s\n' "$CONFIG_DIR/$rest" ;;
    esac
}

adoption_record_attributes() {
    for entry in $LEGACY_DIRECTORIES $CONFIG_FILES; do
        key=${entry%%:*}
        path=$(adopted_path "$entry")
        [ "$(journal_value "had_$key")" = 1 ] || continue
        [ -e "$path" ] && [ ! -L "$path" ] || fail "$path disappeared during the adoption"
        attributes=$(stat -c '%a %u %g' "$path")
        printf '%s\n' "$attributes" | grep -Eqx '[0-7]{3,4} [0-9]+ [0-9]+' || fail "cannot read the mode and owner of $path"
        journal_record "attributes_$key=$attributes"
    done
}

restore_attributes() {
    path=$1
    attributes=$2
    printf '%s\n' "$attributes" | grep -Eqx '[0-7]{3,4} [0-9]+ [0-9]+' || return 1
    [ -e "$path" ] && [ ! -L "$path" ] || return 1
    mode=${attributes%% *}
    owner=${attributes#* }
    chown -h "${owner% *}:${owner#* }" "$path" && chmod "$mode" "$path"
}

undo() {
    "$@" || ROLLBACK_FAILED=1
}

undo_step_8() {
    undo restore_directory_attributes journal
    undo_rootless journal
    rm -f "$DROPIN".install.* 2>/dev/null || true
    undo rm -f "$DROPIN"
    if exists_path "$DROPIN_DIR"; then undo rmdir "$DROPIN_DIR"; fi
    if [ "$(journal_value had_state)" = 1 ] && ! splitting_state && [ "$(journal_value had_state_subdir)" != 1 ] && \
        [ -d "$RUNNER_STATE" ] && [ ! -L "$RUNNER_STATE" ]; then
        undo as_runner rmdir "$RUNNER_STATE"
    fi
    if [ "$ADOPTING" -eq 1 ]; then
        systemctl stop meltora-runner-updater.socket >/dev/null 2>&1 || true
    fi
    for unit in $UNITS; do
        systemctl disable "$unit" >/dev/null 2>&1 || true
        undo rm -f "$SYSTEMD_DIR/$unit"
    done
    if is_alias_link "$SYSTEMD_DIR/our-runner.service"; then undo rm -f "$SYSTEMD_DIR/our-runner.service"; fi
    undo rm -f "$TMPFILES_DIR/$TMPFILES_NAME"
    systemctl daemon-reload >/dev/null 2>&1 || true
    undo rm -f "$BIN_LINK"
    rm -f "$BIN_LINK".install.* "$COMPAT_LINK".install.* "$COMPAT_LINK".rollback.* 2>/dev/null || true
    case "$(journal_value compat)" in
        regular)
            undo copy_atomic "$LEGACY_BACKUP_DIR/usr-bin-our-runner" "$COMPAT_LINK.rollback.$$"
            undo atomic_replace "$COMPAT_LINK.rollback.$$" "$COMPAT_LINK"
            ;;
        symlink)
            rm -f "$COMPAT_LINK.rollback.$$"
            undo ln -s "$LEGACY_COMPAT_TARGET" "$COMPAT_LINK.rollback.$$"
            undo atomic_replace "$COMPAT_LINK.rollback.$$" "$COMPAT_LINK"
            ;;
        *)
            undo rm -f "$COMPAT_LINK"
            ;;
    esac
    undo restore_update_files
    for entry in $CONFIG_FILES; do
        if [ "$(journal_value "had_${entry%%:*}")" != 1 ]; then undo rm -f "$CONFIG_DIR/${entry#*:}"; fi
    done
    for entry in $LEGACY_DIRECTORIES; do
        key=${entry%%:*}
        rest=${entry#*:}
        if [ "$(journal_value "had_$key")" != 1 ]; then undo rm -rf "$(root_path "${rest#*:}")"; fi
    done
    for entry in $CONFIG_FILES $LEGACY_DIRECTORIES; do
        key=${entry%%:*}
        [ "$(journal_value "had_$key")" = 1 ] || continue
        undo restore_attributes "$(adopted_path "$entry")" "$(journal_value "attributes_$key")"
    done
}

undo_step_7() {
    if [ "$(journal_value linger)" = 1 ] && [ -e "$LINGER_DIR/$RUNNER_USER" ]; then
        undo loginctl disable-linger "$RUNNER_USER"
    fi
}

restore_pre_meltora() {
    rm -f "$1".meltora.* "$1".pre-meltora.copy.* 2>/dev/null || true
    if [ -f "$1.pre-meltora" ]; then
        undo mv -f "$1.pre-meltora" "$1"
    fi
}

undo_step_6() {
    for name in config.yaml updater.yaml; do
        restore_pre_meltora "$CONFIG_DIR/$name"
    done
    local_path=$(journal_value local)
    if [ -n "$local_path" ]; then restore_runner_file "$(root_path "$local_path")"; fi
}

restore_runner_file() {
    as_runner rm -f "$1.meltora.$$" || true
    for leftover in "$1".meltora.*; do
        [ "$leftover" != "$1.meltora.*" ] || break
        as_runner rm -f "$leftover" || true
    done
    if as_runner test -f "$1.pre-meltora"; then
        undo as_runner mv -fT "$1.pre-meltora" "$1"
    fi
}

undo_step_5() {
    splitting_state || return 0
    [ -d "$RUNNER_STATE" ] && [ ! -L "$RUNNER_STATE" ] || return 0
    for entry in "$RUNNER_STATE"/*; do
        exists_path "$entry" || continue
        name=${entry##*/}
        if exists_path "$RUNNER_HOME/$name"; then
            ROLLBACK_FAILED=1
            continue
        fi
        undo as_runner mv -T "$entry" "$RUNNER_HOME/$name"
    done
    undo as_runner rmdir "$RUNNER_STATE"
    sync_path "$RUNNER_HOME"
}

undo_step_4() {
    for entry in $LEGACY_DIRECTORIES; do
        key=${entry%%:*}
        rest=${entry#*:}
        [ "$(journal_value "had_$key")" = 1 ] || continue
        old=$(root_path "${rest%%:*}")
        new=$(root_path "${rest#*:}")
        if exists_path "$new" && ! exists_path "$old"; then
            undo mv "$new" "$old"
        fi
    done
}

undo_step_3() {
    if user_exists "$RUNNER_USER" && ! user_exists "$LEGACY_USER"; then
        undo usermod -l "$LEGACY_USER" -d "$(journal_value home)" "$RUNNER_USER"
    fi
    if group_exists "$RUNNER_USER" && ! group_exists "$LEGACY_USER"; then
        undo groupmod -n "$LEGACY_USER" "$RUNNER_USER"
    fi
    for subid_file in $SUBID_FILES; do
        rm -f "$subid_file".meltora.* 2>/dev/null || true
    done
    undo rename_subids "$RUNNER_USER" "$LEGACY_USER"
}

undo_step_2() {
    if [ "$(journal_value linger)" = 1 ] && [ ! -e "$LINGER_DIR/$LEGACY_USER" ]; then
        undo loginctl enable-linger "$LEGACY_USER"
    fi
}

undo_step_1() {
    for unit in $LEGACY_UNITS; do
        if is_alias_link "$SYSTEMD_DIR/$unit"; then undo rm -f "$SYSTEMD_DIR/$unit"; fi
        if ! exists_path "$SYSTEMD_DIR/$unit" && [ -f "$LEGACY_BACKUP_DIR/$unit" ]; then
            undo copy_atomic "$LEGACY_BACKUP_DIR/$unit" "$SYSTEMD_DIR/$unit"
        fi
    done
    if ! exists_path "$TMPFILES_DIR/$LEGACY_TMPFILES_NAME" && [ -f "$LEGACY_BACKUP_DIR/$LEGACY_TMPFILES_NAME" ]; then
        undo copy_atomic "$LEGACY_BACKUP_DIR/$LEGACY_TMPFILES_NAME" "$TMPFILES_DIR/$LEGACY_TMPFILES_NAME"
    fi
    systemctl daemon-reload >/dev/null 2>&1 || true
    for unit in $LEGACY_UNITS; do
        if [ "$(journal_value "enabled_$(unit_key "$unit")")" = 1 ]; then undo systemctl enable "$unit"; fi
    done
}

adoption_rollback() {
    set +e
    ROLLBACK_FAILED=0
    last=$(sed -n 's/^step=//p' "$JOURNAL" | tail -n 1)
    case "$last" in
        [1-8]) ;;
        "") last=0 ;;
        *) set -e; return 1 ;;
    esac
    step=8
    while [ "$step" -ge 1 ]; do
        if [ "$last" -ge "$step" ]; then "undo_step_$step"; fi
        step=$((step - 1))
    done
    if [ "$ROLLBACK_FAILED" -eq 0 ]; then
        rm -rf "$INSTALL_ROOT" || ROLLBACK_FAILED=1
    fi
    if [ "$ROLLBACK_FAILED" -eq 0 ]; then
        rm -f "$JOURNAL"
        sync
        set -e
        return 0
    fi
    set -e
    return 1
}

restore_link() {
    path=$1
    state=$2
    target=$3
    temporary="$path.rollback.$$"
    rm -f "$temporary"
    case "$state" in
        symlink)
            ln -s "$target" "$temporary"
            atomic_replace "$temporary" "$path" || return 1
            ;;
        absent)
            rm -f "$path"
            ;;
    esac
}

install_rollback() {
    restore_link "$CURRENT_LINK" "$PREVIOUS_CURRENT_STATE" "$PREVIOUS_CURRENT_TARGET" || true
    restore_link "$UPDATER_LINK" "$PREVIOUS_UPDATER_STATE" "$PREVIOUS_UPDATER_TARGET" || true
    restore_link "$BIN_LINK" "$PREVIOUS_BIN_STATE" "$BIN_TARGET" || true
    undo_rootless memory
    if [ "$DROPIN_CHANGED" -eq 1 ]; then
        rm -f "$DROPIN".install.* 2>/dev/null || true
        if [ -f "$ROLLBACK_DIR/docker-host.conf" ]; then
            { install -m 0600 "$ROLLBACK_DIR/docker-host.conf" "$DROPIN" && \
                restore_attributes "$DROPIN" "$(record_value memory dropin_attributes)"; } || true
        else
            rm -f "$DROPIN" || true
        fi
    fi
    if [ "$(record_value memory dropin_dir_created)" = 1 ]; then rmdir "$DROPIN_DIR" 2>/dev/null || true; fi
    if [ "$UNITS_CHANGED" -eq 1 ]; then
        for unit in $UNITS; do
            if [ -f "$ROLLBACK_DIR/$unit" ]; then
                install -m 0644 "$ROLLBACK_DIR/$unit" "$SYSTEMD_DIR/$unit" || true
            else
                rm -f "$SYSTEMD_DIR/$unit" || true
            fi
        done
        systemctl daemon-reload >/dev/null 2>&1 || true
        if [ "$SOCKET_WAS_ACTIVE" -eq 0 ]; then systemctl stop meltora-runner-updater.socket >/dev/null 2>&1 || true; fi
        if [ "$SOCKET_WAS_ENABLED" -eq 0 ]; then systemctl disable meltora-runner-updater.socket >/dev/null 2>&1 || true; fi
        if [ "$UPDATER_WAS_ENABLED" -eq 0 ]; then systemctl disable meltora-runner-updater.service >/dev/null 2>&1 || true; fi
        if [ "$RUNNER_WAS_ENABLED" -eq 0 ]; then systemctl disable meltora-runner.service >/dev/null 2>&1 || true; fi
    fi
    if [ "$TMPFILES_CHANGED" -eq 1 ]; then
        if [ -f "$ROLLBACK_DIR/$TMPFILES_NAME" ]; then
            install -m 0644 "$ROLLBACK_DIR/$TMPFILES_NAME" "$TMPFILES_DIR/$TMPFILES_NAME" || true
        else
            rm -f "$TMPFILES_DIR/$TMPFILES_NAME" || true
        fi
    fi
    [ "$NEW_SLOT" -eq 0 ] || rm -rf "$TARGET_SLOT"
    restore_update_files || true
    [ "$CREATED_CONFIG" -eq 0 ] || rm -f "$CONFIG_DIR/config.yaml"
    [ "$CREATED_UPDATER_CONFIG" -eq 0 ] || rm -f "$CONFIG_DIR/updater.yaml"
    [ "$CREATED_TRUST" -eq 0 ] || rm -f "$CONFIG_DIR/update-trust.json"
    restore_directory_attributes memory || true
    sync -f "$INSTALL_ROOT" >/dev/null 2>&1 || true
    sync -f "$(dirname "$BIN_LINK")" >/dev/null 2>&1 || true
}

on_exit() {
    status=$?
    trap - EXIT HUP INT TERM
    set +e
    if [ "$COMMITTED" -ne 1 ]; then
        [ "$status" -ne 0 ] || status=1
        if [ "$ADOPTING" -eq 1 ]; then
            if adoption_rollback; then
                printf 'rolled back the adoption; the legacy our-runner install is unchanged\n' >&2
            else
                printf 'error: the adoption could not be rolled back completely; %s is kept, rerun this installer to retry the rollback\n' "/var/lib/meltora-runner-adoption.journal" >&2
            fi
        elif [ "$INSTALL_STARTED" -eq 1 ]; then
            install_rollback
        else
            restore_directory_attributes memory
        fi
    fi
    [ -z "$ROLLBACK_DIR" ] || rm -rf "$ROLLBACK_DIR"
    exit "$status"
}

existing_slot_name_is_safe() {
    slot=$1
    case "$slot" in
        ''|*[!0-9A-Za-z.-]*|00000000000000000000-*) return 1 ;;
    esac
    [ "${#slot}" -le 128 ] || return 1
    printf '%s\n' "$slot" | grep -Eqx 'initial|[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?|[0-9]{20}-(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?'
}

install_runner() {
    ensure_real_directory "$INSTALL_ROOT" 0755
    ensure_real_directory "$VERSIONS_DIR" 0755
    ensure_real_directory "$MIGRATION_DIR" 0700
    ensure_real_directory "$(dirname "$BIN_LINK")" 0755
    ensure_real_directory "$CONFIG_DIR" 0750
    ensure_real_directory "$RUNNER_HOME" 0700
    ensure_real_directory "$UPDATER_STATE" 0700
    ensure_real_directory "$LOG_DIR" 0700
    ensure_real_directory "$SYSTEMD_DIR" 0755
    ensure_real_directory "$TMPFILES_DIR" 0755

    if ! user_exists "$RUNNER_USER"; then
        useradd --system --home-dir "$RUNNER_HOME_PATH" --shell /usr/sbin/nologin "$RUNNER_USER"
    fi
    chown -h "$RUNNER_USER:$RUNNER_USER" "$RUNNER_HOME" "$LOG_DIR"
    chown -h "root:$RUNNER_USER" "$CONFIG_DIR"
    chown -h root:root "$INSTALL_ROOT" "$VERSIONS_DIR" "$MIGRATION_DIR" "$UPDATER_STATE"
    chmod 0755 "$INSTALL_ROOT" "$VERSIONS_DIR"
    chmod 0700 "$MIGRATION_DIR" "$UPDATER_STATE" "$RUNNER_HOME" "$LOG_DIR"
    chmod 0750 "$CONFIG_DIR"
    verify_runner_owned "$RUNNER_HOME" directory 700
    as_runner install -d -m 0700 "$RUNNER_STATE" || fail_runner_state
    verify_runner_owned "$RUNNER_STATE" directory 700

    DROPIN_CHANGED=0
    CREATED_CONFIG=0
    CREATED_UPDATER_CONFIG=0
    CREATED_TRUST=0
    ROLLBACK_DIR="$INSTALL_ROOT/.install-rollback.$$"
    ensure_real_directory "$ROLLBACK_DIR" 0700
    NEW_SLOT=0
    PREVIOUS_CURRENT_STATE=absent
    PREVIOUS_CURRENT_TARGET=
    PREVIOUS_CURRENT_SLOT=
    PREVIOUS_UPDATER_STATE=absent
    PREVIOUS_UPDATER_TARGET=
    PREVIOUS_UPDATER_SLOT=
    NORMALIZE_UPDATER_LINK=0
    PREVIOUS_BIN_STATE=absent
    UNITS_CHANGED=0
    TMPFILES_CHANGED=0
    RUNNER_WAS_ENABLED=0
    UPDATER_WAS_ENABLED=0
    SOCKET_WAS_ENABLED=0
    SOCKET_WAS_ACTIVE=0
    if systemctl is-enabled meltora-runner.service >/dev/null 2>&1; then RUNNER_WAS_ENABLED=1; fi
    if systemctl is-enabled meltora-runner-updater.service >/dev/null 2>&1; then UPDATER_WAS_ENABLED=1; fi
    if systemctl is-enabled meltora-runner-updater.socket >/dev/null 2>&1; then SOCKET_WAS_ENABLED=1; fi
    if systemctl is-active meltora-runner-updater.socket >/dev/null 2>&1; then SOCKET_WAS_ACTIVE=1; fi

    if [ -L "$CURRENT_LINK" ]; then
        PREVIOUS_CURRENT_STATE=symlink
        PREVIOUS_CURRENT_TARGET=$(readlink "$CURRENT_LINK")
        case "$PREVIOUS_CURRENT_TARGET" in
            versions/*)
                previous_slot=${PREVIOUS_CURRENT_TARGET#versions/}
                ;;
            /opt/meltora-runner/versions/*)
                previous_slot=${PREVIOUS_CURRENT_TARGET#/opt/meltora-runner/versions/}
                ;;
            *) fail "existing current link must target a version slot" ;;
        esac
        existing_slot_name_is_safe "$previous_slot" || \
            fail "existing current link has an unsafe version target"
        PREVIOUS_CURRENT_SLOT=$previous_slot
    elif [ -e "$CURRENT_LINK" ]; then
        fail "current must be a symlink"
    fi

    if [ -L "$UPDATER_LINK" ]; then
        PREVIOUS_UPDATER_STATE=symlink
        PREVIOUS_UPDATER_TARGET=$(readlink "$UPDATER_LINK")
        case "$PREVIOUS_UPDATER_TARGET" in
            versions/*/meltora-runner-updater)
                previous_updater_slot=${PREVIOUS_UPDATER_TARGET#versions/}
                previous_updater_slot=${previous_updater_slot%/meltora-runner-updater}
                NORMALIZE_UPDATER_LINK=1
                ;;
            /opt/meltora-runner/versions/*/meltora-runner-updater)
                previous_updater_slot=${PREVIOUS_UPDATER_TARGET#/opt/meltora-runner/versions/}
                previous_updater_slot=${previous_updater_slot%/meltora-runner-updater}
                ;;
            *) fail "existing updater-current link must target a versioned updater binary" ;;
        esac
        existing_slot_name_is_safe "$previous_updater_slot" || \
            fail "existing updater-current link has an unsafe version target"
        [ -f "$VERSIONS_DIR/$previous_updater_slot/meltora-runner-updater" ] && \
            [ ! -L "$VERSIONS_DIR/$previous_updater_slot/meltora-runner-updater" ] || \
            fail "existing updater-current link does not resolve to a regular updater binary"
        PREVIOUS_UPDATER_SLOT=$previous_updater_slot
    elif [ -e "$UPDATER_LINK" ]; then
        fail "updater-current must be a symlink"
    fi

    if [ -L "$BIN_LINK" ]; then
        PREVIOUS_BIN_STATE=symlink
        [ "$(readlink "$BIN_LINK")" = "$BIN_TARGET" ] || \
            fail "existing /usr/bin/meltora-runner symlink has an unexpected target"
    elif [ -e "$BIN_LINK" ]; then
        fail "/usr/bin/meltora-runner exists and is not the installer's symlink"
    fi

    discard_update_backups
    INSTALL_STARTED=1

    if [ ! -e "$CONFIG_DIR/config.yaml" ]; then
        install -m 0640 "$SCRIPT_DIR/../config.example.yaml" "$CONFIG_DIR/config.yaml"
        CREATED_CONFIG=1
        echo "created /etc/meltora-runner/config.yaml; the runner uses it only until it is configured from the dashboard"
    elif [ -L "$CONFIG_DIR/config.yaml" ] || [ ! -f "$CONFIG_DIR/config.yaml" ]; then
        fail "runner configuration must be a regular file"
    fi
    chown "root:$RUNNER_USER" "$CONFIG_DIR/config.yaml"
    chmod 0640 "$CONFIG_DIR/config.yaml"
    apply_job_image

    install_updater_config
    install_trust_file

    if [ -e "$TARGET_SLOT" ]; then
        [ -d "$TARGET_SLOT" ] && [ ! -L "$TARGET_SLOT" ] || fail "version slot is not a real directory"
        for binary in meltora-runner meltora-runner-updater; do
            [ -f "$TARGET_SLOT/$binary" ] && [ ! -L "$TARGET_SLOT/$binary" ] || fail "version slot is incomplete"
        done
        cmp -s "$RUNNER_SRC" "$TARGET_SLOT/meltora-runner" || fail "version slot already exists with a different runner binary"
        cmp -s "$UPDATER_SRC" "$TARGET_SLOT/meltora-runner-updater" || fail "version slot already exists with a different updater binary"
    else
        STAGED_SLOT="$VERSIONS_DIR/.install-$SLOT.$$"
        ensure_real_directory "$STAGED_SLOT" 0755
        install -m 0755 "$RUNNER_SRC" "$STAGED_SLOT/meltora-runner"
        install -m 0755 "$UPDATER_SRC" "$STAGED_SLOT/meltora-runner-updater"
        chown root:root "$STAGED_SLOT/meltora-runner" "$STAGED_SLOT/meltora-runner-updater"
        mv "$STAGED_SLOT" "$TARGET_SLOT"
        NEW_SLOT=1
    fi
    sync -f "$VERSIONS_DIR"

    CURRENT_TMP="$INSTALL_ROOT/.current.$$"
    rm -f "$CURRENT_TMP"
    ln -s "/opt/meltora-runner/versions/$SLOT" "$CURRENT_TMP"
    atomic_replace "$CURRENT_TMP" "$CURRENT_LINK" || fail "platform mv cannot atomically replace current"
    sync -f "$INSTALL_ROOT"

    if [ "$PREVIOUS_UPDATER_STATE" = absent ] || [ "$NORMALIZE_UPDATER_LINK" -eq 1 ]; then
        INITIAL_UPDATER_SLOT=$SLOT
        if [ "$PREVIOUS_CURRENT_STATE" = symlink ] && \
            [ -f "$VERSIONS_DIR/$PREVIOUS_CURRENT_SLOT/meltora-runner-updater" ] && \
            [ ! -L "$VERSIONS_DIR/$PREVIOUS_CURRENT_SLOT/meltora-runner-updater" ]; then
            INITIAL_UPDATER_SLOT=$PREVIOUS_CURRENT_SLOT
        fi
        if [ "$PREVIOUS_UPDATER_STATE" = symlink ]; then
            INITIAL_UPDATER_SLOT=$PREVIOUS_UPDATER_SLOT
        fi
        INITIAL_UPDATER_TARGET="/opt/meltora-runner/versions/$INITIAL_UPDATER_SLOT/meltora-runner-updater"
        UPDATER_TMP="$INSTALL_ROOT/.updater-current.$$"
        rm -f "$UPDATER_TMP"
        ln -s "$INITIAL_UPDATER_TARGET" "$UPDATER_TMP"
        atomic_replace "$UPDATER_TMP" "$UPDATER_LINK" || fail "platform mv cannot atomically replace updater-current"
        sync -f "$INSTALL_ROOT"
    fi

    BIN_TMP="$BIN_LINK.install.$$"
    rm -f "$BIN_TMP"
    ln -s "$BIN_TARGET" "$BIN_TMP"
    atomic_replace "$BIN_TMP" "$BIN_LINK" || fail "platform mv cannot atomically replace /usr/bin/meltora-runner"
    if [ "$ADOPTING" -eq 1 ] && [ "$(journal_value compat)" != absent ]; then
        COMPAT_TMP="$COMPAT_LINK.install.$$"
        rm -f "$COMPAT_TMP"
        ln -s "$BIN_TARGET" "$COMPAT_TMP"
        atomic_replace "$COMPAT_TMP" "$COMPAT_LINK" || fail "platform mv cannot atomically replace /usr/bin/our-runner"
    fi
    sync -f "$(dirname "$BIN_LINK")"

    for unit in $UNITS; do
        if [ -f "$SYSTEMD_DIR/$unit" ] && [ ! -L "$SYSTEMD_DIR/$unit" ]; then
            install -m 0600 "$SYSTEMD_DIR/$unit" "$ROLLBACK_DIR/$unit"
        elif [ -e "$SYSTEMD_DIR/$unit" ] || [ -L "$SYSTEMD_DIR/$unit" ]; then
            fail "systemd unit path is not a regular file: $unit"
        fi
        install -m 0644 "$SCRIPT_DIR/systemd/$unit" "$SYSTEMD_DIR/$unit"
        chown root:root "$SYSTEMD_DIR/$unit"
    done
    UNITS_CHANGED=1

    if [ -f "$TMPFILES_DIR/$TMPFILES_NAME" ] && [ ! -L "$TMPFILES_DIR/$TMPFILES_NAME" ]; then
        install -m 0600 "$TMPFILES_DIR/$TMPFILES_NAME" "$ROLLBACK_DIR/$TMPFILES_NAME"
    elif [ -e "$TMPFILES_DIR/$TMPFILES_NAME" ] || [ -L "$TMPFILES_DIR/$TMPFILES_NAME" ]; then
        fail "tmpfiles configuration path is not a regular file"
    fi
    install -m 0644 "$SCRIPT_DIR/tmpfiles/$TMPFILES_NAME" "$TMPFILES_DIR/$TMPFILES_NAME"
    chown root:root "$TMPFILES_DIR/$TMPFILES_NAME"
    TMPFILES_CHANGED=1
    if [ "$SETUP_ROOTLESS" -eq 1 ]; then
        write_docker_host_dropin
    elif exists_path "$DROPIN"; then
        ROOTLESS_NOTE="skipped the rootless Docker setup (--no-rootless-docker); kept /etc/systemd/system/meltora-runner.service.d/docker-host.conf"
    else
        runner_uid_value
        ROOTLESS_NOTE="skipped the rootless Docker setup (--no-rootless-docker); before starting, run a rootless Docker daemon for $RUNNER_USER (UID $runner_uid) and point meltora-runner.service at it with a drop-in in /etc/systemd/system/meltora-runner.service.d/ that sets DOCKER_HOST and XDG_RUNTIME_DIR"
    fi
    sync -f "$CONFIG_DIR"
    sync -f "$SYSTEMD_DIR"
    sync -f "$TMPFILES_DIR"

    if [ "$SETUP_ROOTLESS" -eq 1 ]; then
        setup_rootless_docker
    fi

    systemctl daemon-reload
    if [ -z "$DESTDIR" ]; then
        systemd-tmpfiles --create "$TMPFILES_NAME"
    fi
    if [ "$ADOPTING" -eq 1 ]; then
        for unit in $UNITS; do
            [ "$(journal_value "enabled_$(unit_key "$unit")")" = 1 ] || continue
            case "$unit" in
                *.socket) systemctl enable --now "$unit" ;;
                *) systemctl enable "$unit" ;;
            esac
        done
    else
        systemctl enable meltora-runner.service
        systemctl enable meltora-runner-updater.service
        systemctl enable --now meltora-runner-updater.socket
    fi
}

check_shipped_updater_config() {
    shipped="$SCRIPT_DIR/updater.yaml"
    if [ ! -f "$shipped" ] || [ -L "$shipped" ]; then
        fail "packaging/updater.yaml is missing next to install.sh, so the updater configuration cannot be installed; nothing was changed. A source checkout ships only packaging/updater.yaml.tmpl: render it first with sh packaging/scripts/render-updater-config.sh packaging/updater.yaml.tmpl production false https://updates.meltora.dev > packaging/updater.yaml"
    fi
    if grep -q '__MELTORA_RUNNER_UPDATE_' "$shipped" || [ -z "$(yaml_value channel "$shipped")" ]; then
        fail "packaging/updater.yaml is not a rendered updater configuration; nothing was changed. Render it with sh packaging/scripts/render-updater-config.sh"
    fi
    case "$(yaml_value enabled "$shipped")" in
        true|false) ;;
        *) fail "packaging/updater.yaml is not a rendered updater configuration (enabled must be true or false); nothing was changed. Render it with sh packaging/scripts/render-updater-config.sh" ;;
    esac
}

check_shipped_updater_config
check_rootless_prerequisites

trap on_exit EXIT HUP INT TERM

if exists_path "$JOURNAL"; then
    [ -f "$JOURNAL" ] && [ ! -L "$JOURNAL" ] || fail "/var/lib/meltora-runner-adoption.journal is not a regular file"
    if ! grep -Eq '^[a-z0-9_]+=|^committed$' "$JOURNAL"; then
        rm -f "$JOURNAL"
        sync
        echo "removed an empty adoption journal left by an interrupted run; no adoption step had started"
    elif ! grep -Fqx committed "$JOURNAL"; then
        journal_version=$(journal_value version)
        [ "$journal_version" = 2 ] || fail "found an unfinished adoption in /var/lib/meltora-runner-adoption.journal written by an older installer (journal version ${journal_version:-missing}; this installer reads version 2), so it was not rolled back and nothing was changed; manual recovery: roll it back with the meltora-runner installer release that wrote it, or restore the host from backup so that only the legacy our-runner install remains; then move the journal aside and rerun this installer"
        echo "found an unfinished adoption of the legacy our-runner install; rolling it back first"
        adoption_rollback || fail "the unfinished adoption could not be rolled back completely; /var/lib/meltora-runner-adoption.journal is kept, fix the reported problem and rerun this installer"
        echo "rolled back the unfinished adoption; the legacy our-runner install is restored"
    fi
fi

if [ -f "$JOURNAL" ]; then
    recreated=$(legacy_paths_present 0)
    if [ -n "$recreated" ]; then
        fail "this host was adopted as meltora-runner, but an older our-runner installer recreated legacy paths ($recreated). The 0.4.x installer is not supported after the adoption. Remove the recreated our-runner paths (the adopted install lives in /etc/meltora-runner, /var/lib/meltora-runner and /opt/meltora-runner), then rerun this installer"
    fi
elif [ -n "$(legacy_paths_present 1)" ]; then
    adoption_preconditions
    adoption_begin
    ADOPTING=1
    adoption_step_1
    adoption_step_2
    adoption_step_3
    adoption_step_4
    adoption_step_5
    adoption_step_6
    adoption_step_7
    adoption_record_attributes
    journal_record step=8
    test_hook step-8-recorded
fi

install_runner

if [ "$ADOPTING" -eq 1 ]; then
    test_hook step-8-done
    journal_record committed
fi
COMMITTED=1
[ -z "$ROLLBACK_DIR" ] || rm -rf "$ROLLBACK_DIR"
trap - EXIT HUP INT TERM
discard_update_backups

echo "installed meltora-runner in /opt/meltora-runner/versions/$SLOT"
report_auto_update
if [ "$ADOPTING" -eq 1 ]; then
    uid=$(journal_value uid)
    echo "adopted the legacy our-runner install:"
    echo "  renamed the user and group $LEGACY_USER to $RUNNER_USER (UID $uid and GID $(journal_value gid) unchanged)"
    for entry in $LEGACY_DIRECTORIES; do
        key=${entry%%:*}
        rest=${entry#*:}
        if [ "$(journal_value "had_$key")" = 1 ]; then echo "  moved ${rest%%:*} to ${rest#*:}"; fi
    done
    if splitting_state; then
        echo "  moved the runner state into $RUNNER_STATE_PATH; $RUNNER_HOME_PATH stays the home of $RUNNER_USER (rootless Docker data and dot directories are unchanged)"
    fi
    if [ -n "$(journal_value local)" ]; then
        echo "  rewrote the paths in $(journal_value local); the original is kept as runner.local.yaml.pre-meltora"
    fi
    echo "  replaced the legacy units with $UNITS; our-runner.service stays an alias until the next minor release"
    echo "  /usr/bin/our-runner now runs meltora-runner; /opt/our-runner is kept unchanged as the rollback source"
    if [ -n "$STATE_DIR_NOTE" ]; then echo "  $STATE_DIR_NOTE"; fi
    if [ -n "$ROOTLESS_NOTE" ]; then echo "$ROOTLESS_NOTE"; fi
    echo "next steps:"
    echo "  1. sudo meltora-runner doctor"
    echo "  2. sudo meltora-runner start"
    echo "step-by-step guide: $SETUP_GUIDE_URL"
    exit 0
fi
if [ -n "$ROOTLESS_NOTE" ]; then echo "$ROOTLESS_NOTE"; fi
echo "next steps:"
if [ ! -f "$RUNNER_STATE/identity.json" ] && [ ! -f "$RUNNER_STATE/runner-cert.pem" ]; then
    echo "  1. sudo meltora-runner enroll      (paste the one-time code from the dashboard)"
    echo "  2. sudo meltora-runner configure"
    echo "  3. sudo meltora-runner start"
elif [ ! -f "$RUNNER_STATE/runner.local.yaml" ]; then
    echo "  1. sudo meltora-runner configure"
    echo "  2. sudo meltora-runner start"
else
    echo "  1. sudo systemctl restart meltora-runner   (loads the new version; this runner is already enrolled and configured)"
fi
echo "step-by-step guide: $SETUP_GUIDE_URL"
