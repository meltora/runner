#!/bin/sh
set -eu

DEFAULT_RELEASE_REPOSITORY=__MELTORA_RUNNER_RELEASE_REPOSITORY__
DEFAULT_RELEASE_TAG=__MELTORA_RUNNER_RELEASE_TAG__
FIRST_MELTORA_RELEASE=v0.5.0
ROOTLESS_OPT_OUT_RELEASE=v0.5.1
COSIGN_VERSION=v3.0.6
COSIGN_MAX_BYTES=268435456
COSIGN_OIDC_ISSUER=https://token.actions.githubusercontent.com

say() {
    printf '%s\n' "$*"
}

fail() {
    printf 'error: %s\n' "$*" >&2
    exit 1
}

need_command() {
    command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}

renamed_setting() {
    current_name="MELTORA_RUNNER_$1"
    legacy_name="OUR_RUNNER_$1"
    eval "current_value=\${$current_name:-}"
    eval "legacy_value=\${$legacy_name:-}"
    SETTING=
    if [ -n "$current_value" ] && [ -n "$legacy_value" ] && [ "$current_value" != "$legacy_value" ]; then
        fail "set only $current_name; $legacy_name is deprecated and differs"
    fi
    if [ -n "$current_value" ]; then
        SETTING=$current_value
    elif [ -n "$legacy_value" ]; then
        printf '%s is deprecated; use %s\n' "$legacy_name" "$current_name" >&2
        SETTING=$legacy_value
    fi
}

file_size() {
    wc -c < "$1" | tr -d '[:space:]'
}

sha256_file() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{print $1}'
    else
        fail "sha256sum or shasum is required"
    fi
}

download() {
    url=$1
    destination=$2
    max_bytes=$3
    curl --fail --silent --show-error --location \
        --proto '=https' --proto-redir '=https' --tlsv1.2 \
        --retry 3 --connect-timeout 15 --max-time 300 \
        --max-filesize "$max_bytes" --output "$destination" "$url"
    size=$(file_size "$destination")
    [ "$size" -gt 0 ] || fail "downloaded file is empty: $url"
    [ "$size" -le "$max_bytes" ] || fail "download exceeds size limit: $url"
}

validate_repository() {
    printf '%s\n' "$1" | grep -Eq '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$' || \
        fail "MELTORA_RUNNER_RELEASE_REPOSITORY must be in owner/repository form"
}

validate_tag() {
    printf '%s\n' "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$' || \
        fail "release version must be a v-prefixed semantic version"
}

release_core_at_least() {
    core=${1#v}
    major=${core%%.*}
    rest=${core#*.}
    minor=${rest%%.*}
    minimum=${2#v}
    minimum_major=${minimum%%.*}
    minimum_rest=${minimum#*.}
    minimum_minor=${minimum_rest%%.*}
    patch=${rest#*.}
    patch=${patch%%[!0-9]*}
    minimum_patch=${minimum_rest#*.}
    minimum_patch=${minimum_patch%%[!0-9]*}
    [ "$major" -gt "$minimum_major" ] && return 0
    [ "$major" -eq "$minimum_major" ] || return 1
    [ "$minor" -gt "$minimum_minor" ] && return 0
    [ "$minor" -eq "$minimum_minor" ] && [ "$patch" -ge "$minimum_patch" ]
}

require_meltora_release() {
    release_core_at_least "$1" "$FIRST_MELTORA_RELEASE" || \
        fail "meltora-runner releases start at $FIRST_MELTORA_RELEASE; for $1 use that release's own installer: https://github.com/$RELEASE_REPOSITORY/releases/download/$1/install.sh"
}

resolve_latest_tag() {
    latest_url="https://github.com/$1/releases/latest"
    effective_url=$(curl --fail --silent --show-error --location --head \
        --proto '=https' --proto-redir '=https' --tlsv1.2 \
        --retry 3 --connect-timeout 15 --max-time 60 \
        --output /dev/null --write-out '%{url_effective}' "$latest_url")
    prefix="https://github.com/$1/releases/tag/"
    case "$effective_url" in
        "$prefix"*) printf '%s\n' "${effective_url#"$prefix"}" ;;
        *) fail "latest release redirect left the expected GitHub repository" ;;
    esac
}

platform() {
    case "$(uname -s)" in
        Linux) OS=linux ;;
        Darwin) OS=darwin ;;
        *) fail "unsupported operating system: $(uname -s)" ;;
    esac
    case "$(uname -m)" in
        x86_64|amd64) ARCH=amd64 ;;
        arm64|aarch64) ARCH=arm64 ;;
        *) fail "unsupported architecture: $(uname -m)" ;;
    esac
}

cosign_digest() {
    case "$OS/$ARCH" in
        linux/amd64) printf '%s\n' c956e5dfcac53d52bcf058360d579472f0c1d2d9b69f55209e256fe7783f4c74 ;;
        linux/arm64) printf '%s\n' bedac92e8c3729864e13d4a17048007cfafa79d5deca993a43a90ffe018ef2b8 ;;
        darwin/amd64) printf '%s\n' 4c3e7af8372d3ca3296e62fa56f23fcbb5721cc6ac1827900d398f110d7cd280 ;;
        darwin/arm64) printf '%s\n' 5fadd012ae6381a6a29ff86a7d39aa873878852f1073fc90b15995961ecfb084 ;;
        *) fail "no pinned cosign binary for $OS/$ARCH" ;;
    esac
}

cosign_size() {
    case "$OS/$ARCH" in
        linux/amd64) printf '%s\n' 135178161 ;;
        linux/arm64) printf '%s\n' 127697847 ;;
        darwin/amd64) printf '%s\n' 142309248 ;;
        darwin/arm64) printf '%s\n' 134320242 ;;
        *) fail "no pinned cosign binary for $OS/$ARCH" ;;
    esac
}

prepare_cosign() {
    if command -v cosign >/dev/null 2>&1; then
        COSIGN=$(command -v cosign)
        return
    fi
    COSIGN="$TEMP_ROOT/cosign"
    cosign_asset="cosign-$OS-$ARCH"
    cosign_url="https://github.com/sigstore/cosign/releases/download/$COSIGN_VERSION/$cosign_asset"
    say "cosign not found; downloading pinned $COSIGN_VERSION verifier"
    download "$cosign_url" "$COSIGN" "$COSIGN_MAX_BYTES"
    [ "$(file_size "$COSIGN")" = "$(cosign_size)" ] || fail "downloaded cosign binary is not the pinned size"
    expected=$(cosign_digest)
    actual=$(sha256_file "$COSIGN")
    [ "$actual" = "$expected" ] || fail "downloaded cosign binary failed its pinned SHA-256 check"
    chmod 0700 "$COSIGN"
}

release_identity() {
    printf '%s\n' "https://github.com/$RELEASE_REPOSITORY/.github/workflows/release.yml@refs/tags/$TAG"
}

verify_release() {
    "$COSIGN" verify-blob "$CHECKSUMS" \
        --bundle "$CHECKSUM_BUNDLE" \
        --certificate-identity "$(release_identity)" \
        --certificate-oidc-issuer "$COSIGN_OIDC_ISSUER" >/dev/null

    expected=$(awk -v artifact="$ARTIFACT" '$2 == artifact { print $1 }' "$CHECKSUMS")
    case "$expected" in
        *[!0-9a-f]*|'') fail "signed checksum file does not contain a valid entry for $ARTIFACT" ;;
    esac
    [ "${#expected}" -eq 64 ] || fail "signed checksum entry has an invalid length"
    [ "$(awk -v artifact="$ARTIFACT" '$2 == artifact { count++ } END { print count + 0 }' "$CHECKSUMS")" -eq 1 ] || \
        fail "signed checksum file contains duplicate artifact entries"
    actual=$(sha256_file "$ARCHIVE")
    [ "$actual" = "$expected" ] || fail "release archive failed SHA-256 verification"
}

extract_release() {
    entries="$TEMP_ROOT/archive-entries"
    tar -tzf "$ARCHIVE" > "$entries"
    if grep -Eq '(^/|(^|/)\.\.(/|$))' "$entries"; then
        fail "release archive contains an unsafe path"
    fi
    mkdir -p "$EXTRACT_ROOT"
    tar -xzf "$ARCHIVE" -C "$EXTRACT_ROOT"
    [ -f "$EXTRACT_ROOT/meltora-runner" ] && [ ! -L "$EXTRACT_ROOT/meltora-runner" ] || \
        fail "release archive does not contain a regular meltora-runner binary"
    chmod 0755 "$EXTRACT_ROOT/meltora-runner"
    if [ "$OS" = linux ]; then
        [ -f "$EXTRACT_ROOT/meltora-runner-updater" ] && [ ! -L "$EXTRACT_ROOT/meltora-runner-updater" ] || \
            fail "Linux release does not contain a regular meltora-runner-updater binary"
        chmod 0755 "$EXTRACT_ROOT/meltora-runner-updater"
    fi
}

as_root() {
    if [ "$(id -u)" -eq 0 ]; then
        "$@"
    else
        need_command sudo
        sudo "$@"
    fi
}

install_linux() {
    installer="$EXTRACT_ROOT/packaging/install.sh"
    [ -f "$installer" ] && [ ! -L "$installer" ] || fail "Linux release is missing packaging/install.sh"
    set -- --version "$VERSION" "$EXTRACT_ROOT/meltora-runner" "$EXTRACT_ROOT/meltora-runner-updater"
    if [ -n "$JOB_IMAGE" ]; then
        set -- --job-image "$JOB_IMAGE" "$@"
    fi
    if [ "$AUTO_UPDATE" = off ]; then
        set -- --no-auto-update "$@"
    fi
    if [ "$SETUP_ROOTLESS_DOCKER" = 1 ]; then
        set -- --setup-rootless-docker "$@"
    elif release_core_at_least "$TAG" "$ROOTLESS_OPT_OUT_RELEASE"; then
        set -- --no-rootless-docker "$@"
    fi
    say "Installing meltora-runner $TAG in /opt/meltora-runner/versions/$VERSION"
    as_root sh "$installer" "$@"
}

darwin_legacy_job_hint() {
    for plist in "$DARWIN_ROOT/Library/LaunchDaemons/com.ourplatform.our-runner.plist" \
        "${HOME:-/nonexistent}/Library/LaunchAgents/com.ourplatform.our-runner.plist"; do
        [ -e "$plist" ] || continue
        say "A launchd job for the old name is installed: $plist"
        case "$plist" in
            "$DARWIN_ROOT/Library/LaunchDaemons/"*) say "Unload it with: sudo launchctl bootout system $plist" ;;
            *) say "Unload it with: launchctl bootout gui/$(id -u) $plist" ;;
        esac
        say "Then load packaging/launchd/dev.meltora.runner.plist from the release archive as the README describes."
    done
}

install_darwin() {
    bin_dir="$DARWIN_ROOT/usr/local/bin"
    destination="$bin_dir/meltora-runner"
    legacy="$bin_dir/our-runner"
    as_root mkdir -p "$bin_dir"
    as_root install -m 0755 "$EXTRACT_ROOT/meltora-runner" "$destination"
    if [ -f "$legacy" ] && [ ! -L "$legacy" ]; then
        as_root mv "$legacy" "$legacy.pre-meltora"
        as_root ln -s meltora-runner "$legacy"
        say "Moved the old binary to $legacy.pre-meltora; $legacy now points to meltora-runner."
    fi
    say "meltora-runner $TAG installed at $destination"
    say "macOS is supported for development only; production runners require Linux."
    darwin_legacy_job_hint
}

need_command curl
need_command tar
need_command awk
need_command grep
need_command wc
need_command tr
need_command mktemp

renamed_setting RELEASE_REPOSITORY
RELEASE_REPOSITORY=${SETTING:-$DEFAULT_RELEASE_REPOSITORY}
renamed_setting VERSION
REQUESTED_TAG=$SETTING
renamed_setting SETUP_ROOTLESS_DOCKER
SETUP_ROOTLESS_DOCKER=${SETTING:-1}
case "$SETUP_ROOTLESS_DOCKER" in
    1|0) ;;
    *) fail "MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER must be 1 or 0" ;;
esac
renamed_setting AUTO_UPDATE
AUTO_UPDATE=${SETTING:-on}
case "$AUTO_UPDATE" in
    on|off) ;;
    *) fail "MELTORA_RUNNER_AUTO_UPDATE must be on or off" ;;
esac
JOB_IMAGE=${MELTORA_RUNNER_JOB_IMAGE:-}
JOB_IMAGE_LINES=$(printf '%s\n' "$JOB_IMAGE" | wc -l)
if [ -n "$JOB_IMAGE" ] && { [ "$JOB_IMAGE_LINES" -ne 1 ] || ! printf '%s\n' "$JOB_IMAGE" | grep -Eqx '[^[:space:]@]+@sha256:[a-f0-9]{64}'; }; then
    fail "MELTORA_RUNNER_JOB_IMAGE must be pinned by @sha256:<digest>; the runner refuses a job_image without one under docker isolation"
fi

[ "$RELEASE_REPOSITORY" != "__MELTORA_RUNNER_RELEASE_""REPOSITORY__" ] || \
    fail "installer template has no release repository; set MELTORA_RUNNER_RELEASE_REPOSITORY"
validate_repository "$RELEASE_REPOSITORY"
TAG=${REQUESTED_TAG:-$DEFAULT_RELEASE_TAG}
[ "$TAG" != "__MELTORA_RUNNER_RELEASE_""TAG__" ] || \
    fail "installer template has no release tag; set MELTORA_RUNNER_VERSION"

platform
if [ "$TAG" = latest ]; then
    TAG=$(resolve_latest_tag "$RELEASE_REPOSITORY")
fi
validate_tag "$TAG"
require_meltora_release "$TAG"
VERSION=${TAG#v}
ARTIFACT="meltora-runner_${VERSION}_${OS}_${ARCH}.tar.gz"
RELEASE_URL="https://github.com/$RELEASE_REPOSITORY/releases/download/$TAG"
DARWIN_ROOT=${DESTDIR:-}
DARWIN_ROOT=${DARWIN_ROOT%/}

TEMP_PARENT=${TMPDIR:-/tmp}
case "$TEMP_PARENT" in
    /*) ;;
    *) fail "TMPDIR must be absolute" ;;
esac
TEMP_ROOT=$(mktemp -d "$TEMP_PARENT/meltora-runner-install.XXXXXX")
case "$TEMP_ROOT" in
    /*) ;;
    *) fail "mktemp did not return an absolute directory" ;;
esac
[ "$TEMP_ROOT" != / ] && [ "${#TEMP_ROOT}" -gt 8 ] && [ ! -L "$TEMP_ROOT" ] || \
    fail "mktemp returned an unsafe directory"
cleanup() {
    rm -rf "$TEMP_ROOT"
}
trap cleanup EXIT HUP INT TERM

ARCHIVE="$TEMP_ROOT/$ARTIFACT"
CHECKSUMS="$TEMP_ROOT/checksums.txt"
CHECKSUM_BUNDLE="$TEMP_ROOT/checksums.txt.sigstore.json"
EXTRACT_ROOT="$TEMP_ROOT/release"

say "Downloading meltora-runner $TAG for $OS/$ARCH"
download "$RELEASE_URL/$ARTIFACT" "$ARCHIVE" 536870912
download "$RELEASE_URL/checksums.txt" "$CHECKSUMS" 10485760
download "$RELEASE_URL/checksums.txt.sigstore.json" "$CHECKSUM_BUNDLE" 1048576
prepare_cosign
verify_release
say "Release signature and SHA-256 checksum verified"
extract_release

case "$OS" in
    linux) install_linux ;;
    darwin) install_darwin ;;
esac
