#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/../.." && pwd)
BOOTSTRAP=${BOOTSTRAP_UNDER_TEST:-"$REPO_ROOT/packaging/bootstrap.sh"}
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT HUP INT TERM

FIXTURES="$TEST_ROOT/fixtures"
PAYLOAD="$TEST_ROOT/payload"
LEGACY_PAYLOAD="$TEST_ROOT/legacy-payload"
FAKE_BIN="$TEST_ROOT/bin"
TEST_HOME="$TEST_ROOT/home"
MARKER="$TEST_ROOT/installed"
COSIGN_LOG="$TEST_ROOT/cosign.log"
DOWNLOADS="$TEST_ROOT/downloads.log"
SUDO_LOG="$TEST_ROOT/sudo.log"
OUT="$TEST_ROOT/out"
mkdir -p "$FIXTURES" "$PAYLOAD/packaging" "$LEGACY_PAYLOAD/packaging" "$FAKE_BIN" "$TEST_HOME"

fail() {
    printf 'bootstrap test failed: %s\n' "$*" >&2
    if [ -f "$OUT" ]; then
        sed 's/^/  | /' "$OUT" >&2
    fi
    exit 1
}

write_executable() {
    printf '#!/bin/sh\nexit 0\n' > "$1"
    chmod 0755 "$1"
}

write_executable "$PAYLOAD/meltora-runner"
write_executable "$PAYLOAD/meltora-runner-updater"
write_executable "$LEGACY_PAYLOAD/our-runner"
write_executable "$LEGACY_PAYLOAD/our-runner-updater"
for payload in "$PAYLOAD" "$LEGACY_PAYLOAD"; do
    cat > "$payload/packaging/install.sh" <<'EOF'
#!/bin/sh
set -eu
printf '%s\n' "$*" > "$BOOTSTRAP_TEST_MARKER"
printf '%s\n' 'next steps:' '  3. sudo meltora-runner start'
EOF
    chmod 0755 "$payload/packaging/install.sh"
done

sha256_of() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    else
        shasum -a 256 "$1" | awk '{print $1}'
    fi
}

write_checksums() {
    directory=$1
    : > "$directory/checksums.txt"
    for archive in "$directory"/*.tar.gz; do
        printf '%s  %s\n' "$(sha256_of "$archive")" "${archive##*/}" >> "$directory/checksums.txt"
    done
    printf '%s\n' '{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json"}' > "$directory/checksums.txt.sigstore.json"
}

make_release() {
    tag=$1
    version=${tag#v}
    directory="$FIXTURES/$tag"
    mkdir -p "$directory"
    tar -C "$PAYLOAD" -czf "$directory/meltora-runner_${version}_linux_amd64.tar.gz" meltora-runner meltora-runner-updater packaging/install.sh
    tar -C "$PAYLOAD" -czf "$directory/meltora-runner_${version}_darwin_arm64.tar.gz" meltora-runner
    write_checksums "$directory"
}

for tag in v0.5.0 v0.5.0-develop.1 v1.0.0 v0.4.4 v0.4.4-staging.1; do
    make_release "$tag"
done
mkdir -p "$FIXTURES/v0.6.0"
tar -C "$LEGACY_PAYLOAD" -czf "$FIXTURES/v0.6.0/meltora-runner_0.6.0_linux_amd64.tar.gz" our-runner our-runner-updater packaging/install.sh
write_checksums "$FIXTURES/v0.6.0"

cat > "$FAKE_BIN/uname" <<'EOF'
#!/bin/sh
case "${1:-}" in
    -s) printf '%s\n' "${BOOTSTRAP_TEST_OS:-Linux}" ;;
    -m) printf '%s\n' "${BOOTSTRAP_TEST_ARCH:-x86_64}" ;;
    *) exit 2 ;;
esac
EOF

cat > "$FAKE_BIN/id" <<'EOF'
#!/bin/sh
test "${1:-}" = -u
printf '%s\n' 1000
EOF

cat > "$FAKE_BIN/sudo" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$BOOTSTRAP_TEST_SUDO_LOG"
exec "$@"
EOF

cat > "$FAKE_BIN/cosign" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" > "$BOOTSTRAP_TEST_COSIGN_LOG"
if [ "${BOOTSTRAP_TEST_COSIGN_FAIL:-0}" = 1 ]; then
    exit 1
fi
EOF

cat > "$FAKE_BIN/curl" <<'EOF'
#!/bin/sh
set -eu
OUTPUT=
URL=
HEAD=0
MAX_FILESIZE=
while [ "$#" -gt 0 ]; do
    case "$1" in
        --output|-o)
            shift
            OUTPUT=${1:-}
            ;;
        --max-filesize)
            shift
            MAX_FILESIZE=${1:-}
            ;;
        --connect-timeout|--max-time|--retry|--proto|--proto-redir|--write-out)
            shift
            ;;
        --head)
            HEAD=1
            ;;
        --fail|--silent|--show-error|--location|--tlsv1.2)
            ;;
        *)
            URL=$1
            ;;
    esac
    shift
done
test -n "$OUTPUT"
test -n "$URL"
if [ "$HEAD" -eq 1 ]; then
    printf '%s' "${BOOTSTRAP_TEST_LATEST_URL:-https://github.com/acme/runner/releases/tag/v0.5.0}"
    exit 0
fi
printf '%s\n' "$URL" >> "$BOOTSTRAP_TEST_DOWNLOADS"
case "$URL" in
    https://github.com/sigstore/cosign/releases/download/*)
        size=${BOOTSTRAP_TEST_COSIGN_SIZE:?}
        if [ -n "$MAX_FILESIZE" ] && [ "$size" -gt "$MAX_FILESIZE" ]; then
            echo 'curl: (63) Maximum file size exceeded' >&2
            exit 63
        fi
        cp "$BOOTSTRAP_TEST_COSIGN_PROGRAM" "$OUTPUT"
        truncate -s "$size" "$OUTPUT"
        exit 0
        ;;
esac
release=${URL%/*}
source="$BOOTSTRAP_TEST_FIXTURES/${release##*/}/${URL##*/}"
if [ -n "$MAX_FILESIZE" ] && [ "$(wc -c < "$source")" -gt "$MAX_FILESIZE" ]; then
    echo 'curl: (63) Maximum file size exceeded' >&2
    exit 63
fi
cp "$source" "$OUTPUT"
EOF
chmod 0755 "$FAKE_BIN"/*

reset_logs() {
    rm -f "$MARKER" "$COSIGN_LOG" "$DOWNLOADS" "$SUDO_LOG" "$OUT"
}

bootstrap() {
    script=$1
    shift
    env -u MELTORA_RUNNER_VERSION -u OUR_RUNNER_VERSION \
        -u MELTORA_RUNNER_RELEASE_REPOSITORY -u OUR_RUNNER_RELEASE_REPOSITORY \
        -u MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER -u OUR_RUNNER_SETUP_ROOTLESS_DOCKER -u DESTDIR \
        -u MELTORA_RUNNER_AUTO_UPDATE -u OUR_RUNNER_AUTO_UPDATE -u MELTORA_RUNNER_JOB_IMAGE \
        PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" \
        HOME="$TEST_HOME" \
        BOOTSTRAP_TEST_FIXTURES="$FIXTURES" \
        BOOTSTRAP_TEST_MARKER="$MARKER" \
        BOOTSTRAP_TEST_COSIGN_LOG="$COSIGN_LOG" \
        BOOTSTRAP_TEST_DOWNLOADS="$DOWNLOADS" \
        BOOTSTRAP_TEST_SUDO_LOG="$SUDO_LOG" \
        "$@" sh "$script" >"$OUT" 2>&1
}

run_installer() {
    bootstrap "$BOOTSTRAP" MELTORA_RUNNER_RELEASE_REPOSITORY=acme/runner "$@"
}

expect_success() {
    description=$1
    shift
    reset_logs
    run_installer "$@" || fail "$description: installer failed"
}

expect_refusal() {
    description=$1
    message=$2
    shift 2
    reset_logs
    if run_installer "$@"; then
        fail "$description: installer succeeded"
    fi
    grep -Fq -- "$message" "$OUT" || fail "$description: missing message: $message"
    [ ! -e "$MARKER" ] || fail "$description: installer ran the release installer"
}

expect_no_download() {
    [ ! -s "$DOWNLOADS" ] || fail "$1: downloaded $(cat "$DOWNLOADS")"
}

expect_no_warning() {
    if grep -q 'deprecated' "$OUT"; then
        fail "$1: printed a deprecation warning"
    fi
}

expect_success "Linux install" MELTORA_RUNNER_VERSION=v0.5.0
grep -q -- '--version 0.5.0 ' "$MARKER" || fail "Linux install: release installer did not get the version"
grep -q -- '/meltora-runner ' "$MARKER" || fail "Linux install: release installer did not get meltora-runner"
grep -q -- '/meltora-runner-updater$' "$MARKER" || fail "Linux install: release installer did not get meltora-runner-updater"
grep -q -- '^--setup-rootless-docker --version 0.5.0 ' "$MARKER" || fail "Linux install: rootless Docker setup not requested by default: $(cat "$MARKER")"
grep -q '^sh .*/packaging/install.sh --setup-rootless-docker --version 0.5.0' "$SUDO_LOG" || fail "Linux install: release installer did not run through sudo"
[ "$(head -n 1 "$DOWNLOADS")" = https://github.com/acme/runner/releases/download/v0.5.0/meltora-runner_0.5.0_linux_amd64.tar.gz ] || \
    fail "Linux install: downloaded $(head -n 1 "$DOWNLOADS")"
grep -q -- '--bundle' "$COSIGN_LOG" || fail "Linux install: cosign did not verify a bundle"
grep -q -- '--certificate-identity https://github.com/acme/runner/.github/workflows/release.yml@refs/tags/v0.5.0 ' "$COSIGN_LOG" || \
    fail "Linux install: wrong signing identity: $(cat "$COSIGN_LOG")"
grep -q -- '--certificate-oidc-issuer https://token.actions.githubusercontent.com' "$COSIGN_LOG" || fail "Linux install: wrong issuer"
grep -Fq 'Installing meltora-runner v0.5.0 in /opt/meltora-runner/versions/0.5.0' "$OUT" || fail "Linux install: missing installing line"
[ "$(tail -n 1 "$OUT")" = '  3. sudo meltora-runner start' ] || fail "Linux install: output after the release installer's next steps: $(tail -n 3 "$OUT")"
if grep -Eq 'Next:|meltora-runner doctor' "$OUT"; then
    fail "Linux install: bootstrap printed its own next steps besides the release installer's"
fi
if grep -q 'our-runner' "$OUT"; then
    fail "Linux install: output names our-runner"
fi
expect_no_warning "Linux install"
if grep -q -- '--no-auto-update' "$MARKER"; then
    fail "Linux install: automatic updates turned off by default"
fi
if grep -q -- '--job-image' "$MARKER"; then
    fail "Linux install: --job-image was passed without MELTORA_RUNNER_JOB_IMAGE"
fi

CHOSEN_JOB_IMAGE=registry.mirror.test/team/runner-job@sha256:fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210
expect_success "chosen job image" MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_JOB_IMAGE="$CHOSEN_JOB_IMAGE"
grep -Fq -- "--job-image $CHOSEN_JOB_IMAGE --version 0.5.0 " "$MARKER" || fail "chosen job image: --job-image not passed: $(cat "$MARKER")"
expect_success "chosen job image with automatic updates off" MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_AUTO_UPDATE=off \
    MELTORA_RUNNER_JOB_IMAGE="$CHOSEN_JOB_IMAGE"
grep -Fq -- "--no-auto-update --job-image $CHOSEN_JOB_IMAGE --version 0.5.0 " "$MARKER" || \
    fail "chosen job image with automatic updates off: flags not passed: $(cat "$MARKER")"
for tagged in registry.mirror.test/team/runner-job:v1 registry.mirror.test/team/runner-job \
    'registry.mirror.test/team/runner-job@sha256:abc'; do
    expect_refusal "tag-only job image $tagged" 'MELTORA_RUNNER_JOB_IMAGE must be pinned by @sha256:<digest>' \
        MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_JOB_IMAGE="$tagged"
    expect_no_download "tag-only job image $tagged"
done
PINNED_LINE=registry.mirror.test/team/runner-job@sha256:fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210
for multiline in "registry.mirror.test/team/runner-job:v1
$PINNED_LINE" "$PINNED_LINE
registry.mirror.test/team/runner-job:v1"; do
    expect_refusal "multi-line job image" 'MELTORA_RUNNER_JOB_IMAGE must be pinned by @sha256:<digest>' \
        MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_JOB_IMAGE="$multiline"
    expect_no_download "multi-line job image"
done

expect_success "automatic updates on" MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_AUTO_UPDATE=on
if grep -q -- '--no-auto-update' "$MARKER"; then
    fail "automatic updates on: --no-auto-update was passed"
fi
expect_success "automatic updates off" MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_AUTO_UPDATE=off
grep -q -- ' --no-auto-update --version 0.5.0 ' "$MARKER" || fail "automatic updates off: --no-auto-update not passed: $(cat "$MARKER")"
expect_no_warning "automatic updates off"
expect_success "automatic updates off with rootless Docker" MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_AUTO_UPDATE=off MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=1
if ! grep -q -- '--setup-rootless-docker' "$MARKER" || ! grep -q -- '--no-auto-update' "$MARKER"; then
    fail "automatic updates off with rootless Docker: flags not passed: $(cat "$MARKER")"
fi
for value in maybe OFF 0 false ''; do
    [ -n "$value" ] || continue
    expect_refusal "automatic updates $value" 'MELTORA_RUNNER_AUTO_UPDATE must be on or off' \
        MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_AUTO_UPDATE="$value"
    expect_no_download "automatic updates $value"
done

expect_success "legacy version name alone" OUR_RUNNER_VERSION=v0.5.0
grep -Fq 'OUR_RUNNER_VERSION is deprecated; use MELTORA_RUNNER_VERSION' "$OUT" || fail "legacy version name alone: no deprecation warning"
[ "$(grep -c 'deprecated' "$OUT")" -eq 1 ] || fail "legacy version name alone: warned more than once"
grep -q -- '--version 0.5.0 ' "$MARKER" || fail "legacy version name alone: version not used"

expect_success "both version names equal" MELTORA_RUNNER_VERSION=v0.5.0 OUR_RUNNER_VERSION=v0.5.0
expect_no_warning "both version names equal"

expect_refusal "both version names differ" \
    'set only MELTORA_RUNNER_VERSION; OUR_RUNNER_VERSION is deprecated and differs' \
    MELTORA_RUNNER_VERSION=v0.5.0 OUR_RUNNER_VERSION=v1.0.0
expect_no_download "both version names differ"

expect_success "legacy repository name alone" MELTORA_RUNNER_VERSION=v0.5.0 OUR_RUNNER_RELEASE_REPOSITORY=acme/runner
expect_refusal "both repository names differ" \
    'set only MELTORA_RUNNER_RELEASE_REPOSITORY; OUR_RUNNER_RELEASE_REPOSITORY is deprecated and differs' \
    MELTORA_RUNNER_VERSION=v0.5.0 OUR_RUNNER_RELEASE_REPOSITORY=other/runner
expect_no_download "both repository names differ"

expect_success "rootless Docker with the new name" MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=1
grep -q -- '^--setup-rootless-docker --version 0.5.0' "$MARKER" || fail "rootless Docker with the new name: flag not passed"
expect_no_warning "rootless Docker with the new name"
expect_success "rootless Docker with the legacy name" MELTORA_RUNNER_VERSION=v0.5.0 OUR_RUNNER_SETUP_ROOTLESS_DOCKER=1
grep -q -- '^--setup-rootless-docker' "$MARKER" || fail "rootless Docker with the legacy name: flag not passed"
grep -Fq 'OUR_RUNNER_SETUP_ROOTLESS_DOCKER is deprecated; use MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER' "$OUT" || \
    fail "rootless Docker with the legacy name: no deprecation warning"
expect_refusal "rootless Docker names differ" \
    'set only MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER; OUR_RUNNER_SETUP_ROOTLESS_DOCKER is deprecated and differs' \
    MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=1 OUR_RUNNER_SETUP_ROOTLESS_DOCKER=0
expect_success "rootless Docker opt-out" MELTORA_RUNNER_VERSION=v1.0.0 MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=0
grep -q -- '^--no-rootless-docker --version 1.0.0 ' "$MARKER" || fail "rootless Docker opt-out: --no-rootless-docker not passed: $(cat "$MARKER")"
expect_success "rootless Docker opt-out on a release without the flag" MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=0
if grep -q -- 'rootless-docker' "$MARKER"; then
    fail "rootless Docker opt-out on v0.5.0: passed a rootless flag its installer does not need or know: $(cat "$MARKER")"
fi
for value in yes true 2; do
    expect_refusal "rootless Docker $value" 'MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER must be 1 or 0' \
        MELTORA_RUNNER_VERSION=v0.5.0 MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER="$value"
    expect_no_download "rootless Docker $value"
done

for tag in v0.5.0-develop.1 v1.0.0; do
    expect_success "release $tag" MELTORA_RUNNER_VERSION=$tag
    grep -q -- "--version ${tag#v} " "$MARKER" || fail "release $tag: version not passed"
done

for tag in v0.4.4 v0.4.4-staging.1; do
    expect_refusal "pre-rename release $tag" \
        "meltora-runner releases start at v0.5.0; for $tag use that release's own installer: https://github.com/acme/runner/releases/download/$tag/install.sh" \
        MELTORA_RUNNER_VERSION=$tag
    expect_no_download "pre-rename release $tag"
done

expect_success "latest release" MELTORA_RUNNER_VERSION=latest
grep -q -- '--version 0.5.0 ' "$MARKER" || fail "latest release: resolved tag not used"
expect_refusal "latest release before the rename" "meltora-runner releases start at v0.5.0" \
    MELTORA_RUNNER_VERSION=latest BOOTSTRAP_TEST_LATEST_URL=https://github.com/acme/runner/releases/tag/v0.4.4
expect_no_download "latest release before the rename"

expect_refusal "archive with the old binary names" "release archive does not contain a regular meltora-runner binary" \
    MELTORA_RUNNER_VERSION=v0.6.0

ARTIFACT="$FIXTURES/v0.5.0/meltora-runner_0.5.0_linux_amd64.tar.gz"
cp "$ARTIFACT" "$ARTIFACT.valid"
cp "$FIXTURES/v0.5.0/checksums.txt" "$FIXTURES/v0.5.0/checksums.txt.valid"
tar -C "$PAYLOAD" -czf "$ARTIFACT" meltora-runner packaging/install.sh
write_checksums "$FIXTURES/v0.5.0"
expect_refusal "Linux archive without the updater" "Linux release does not contain a regular meltora-runner-updater binary" \
    MELTORA_RUNNER_VERSION=v0.5.0
mv "$ARTIFACT.valid" "$ARTIFACT"
mv "$FIXTURES/v0.5.0/checksums.txt.valid" "$FIXTURES/v0.5.0/checksums.txt"

cp "$ARTIFACT" "$ARTIFACT.valid"
printf '%s\n' tampered >> "$ARTIFACT"
expect_refusal "tampered archive" "release archive failed SHA-256 verification" MELTORA_RUNNER_VERSION=v0.5.0
mv "$ARTIFACT.valid" "$ARTIFACT"

reset_logs
if run_installer MELTORA_RUNNER_VERSION=v0.5.0 BOOTSTRAP_TEST_COSIGN_FAIL=1; then
    fail "invalid signature was accepted"
fi
[ ! -e "$MARKER" ] || fail "invalid signature: release installer ran"

DARWIN_ROOT="$TEST_ROOT/darwin-fresh"
mkdir -p "$DARWIN_ROOT"
expect_success "macOS fresh install" MELTORA_RUNNER_VERSION=v0.5.0 BOOTSTRAP_TEST_OS=Darwin BOOTSTRAP_TEST_ARCH=arm64 DESTDIR="$DARWIN_ROOT"
[ -f "$DARWIN_ROOT/usr/local/bin/meltora-runner" ] && [ -x "$DARWIN_ROOT/usr/local/bin/meltora-runner" ] || \
    fail "macOS fresh install: meltora-runner was not installed"
[ ! -e "$DARWIN_ROOT/usr/local/bin/our-runner" ] && [ ! -L "$DARWIN_ROOT/usr/local/bin/our-runner" ] || \
    fail "macOS fresh install: created an our-runner path"
grep -q 'install -m 0755 .*/meltora-runner '"$DARWIN_ROOT"'/usr/local/bin/meltora-runner$' "$SUDO_LOG" || \
    fail "macOS fresh install: binary not installed through sudo"
[ "$(head -n 1 "$DOWNLOADS")" = https://github.com/acme/runner/releases/download/v0.5.0/meltora-runner_0.5.0_darwin_arm64.tar.gz ] || \
    fail "macOS fresh install: downloaded $(head -n 1 "$DOWNLOADS")"
grep -Fq 'macOS is supported for development only' "$OUT" || fail "macOS fresh install: no development-only note"
if grep -q 'launchd job for the old name' "$OUT"; then
    fail "macOS fresh install: printed a legacy launchd hint"
fi

DARWIN_ROOT="$TEST_ROOT/darwin-legacy"
mkdir -p "$DARWIN_ROOT/usr/local/bin" "$DARWIN_ROOT/Library/LaunchDaemons"
printf 'old binary\n' > "$DARWIN_ROOT/usr/local/bin/our-runner"
printf '<plist/>\n' > "$DARWIN_ROOT/Library/LaunchDaemons/com.ourplatform.our-runner.plist"
expect_success "macOS over a legacy install" MELTORA_RUNNER_VERSION=v0.5.0 BOOTSTRAP_TEST_OS=Darwin BOOTSTRAP_TEST_ARCH=arm64 DESTDIR="$DARWIN_ROOT"
[ -L "$DARWIN_ROOT/usr/local/bin/our-runner" ] && [ "$(readlink "$DARWIN_ROOT/usr/local/bin/our-runner")" = meltora-runner ] || \
    fail "macOS over a legacy install: our-runner is not a link to meltora-runner"
[ "$(cat "$DARWIN_ROOT/usr/local/bin/our-runner.pre-meltora")" = 'old binary' ] || \
    fail "macOS over a legacy install: old binary was not kept"
grep -Fq "sudo launchctl bootout system $DARWIN_ROOT/Library/LaunchDaemons/com.ourplatform.our-runner.plist" "$OUT" || \
    fail "macOS over a legacy install: no unload hint for the system job"
grep -Fq 'dev.meltora.runner.plist' "$OUT" || fail "macOS over a legacy install: no hint to load the new job"

expect_success "macOS rerun over the compatibility link" MELTORA_RUNNER_VERSION=v0.5.0 BOOTSTRAP_TEST_OS=Darwin BOOTSTRAP_TEST_ARCH=arm64 DESTDIR="$DARWIN_ROOT"
[ "$(readlink "$DARWIN_ROOT/usr/local/bin/our-runner")" = meltora-runner ] || fail "macOS rerun: link changed"
[ "$(cat "$DARWIN_ROOT/usr/local/bin/our-runner.pre-meltora")" = 'old binary' ] || fail "macOS rerun: backup changed"

DARWIN_ROOT="$TEST_ROOT/darwin-user-agent"
mkdir -p "$DARWIN_ROOT" "$TEST_HOME/Library/LaunchAgents"
printf '<plist/>\n' > "$TEST_HOME/Library/LaunchAgents/com.ourplatform.our-runner.plist"
expect_success "macOS with a legacy user agent" MELTORA_RUNNER_VERSION=v0.5.0 BOOTSTRAP_TEST_OS=Darwin BOOTSTRAP_TEST_ARCH=arm64 DESTDIR="$DARWIN_ROOT"
grep -Fq "launchctl bootout gui/1000 $TEST_HOME/Library/LaunchAgents/com.ourplatform.our-runner.plist" "$OUT" || \
    fail "macOS with a legacy user agent: no unload hint"
rm -rf "$TEST_HOME/Library"

expect_refusal "unsupported operating system" "unsupported operating system: FreeBSD" MELTORA_RUNNER_VERSION=v0.5.0 BOOTSTRAP_TEST_OS=FreeBSD
expect_no_download "unsupported operating system"
expect_refusal "unsupported architecture" "unsupported architecture: i686" MELTORA_RUNNER_VERSION=v0.5.0 BOOTSTRAP_TEST_ARCH=i686
expect_no_download "unsupported architecture"

reset_logs
if bootstrap "$BOOTSTRAP" MELTORA_RUNNER_VERSION=v0.5.0; then
    fail "raw template ran without a release repository"
fi
grep -Fq 'installer template has no release repository; set MELTORA_RUNNER_RELEASE_REPOSITORY' "$OUT" || \
    fail "raw template without a repository: wrong message"
expect_no_download "raw template without a repository"

reset_logs
if bootstrap "$BOOTSTRAP" MELTORA_RUNNER_RELEASE_REPOSITORY=acme/runner; then
    fail "raw template ran without a release tag"
fi
grep -Fq 'installer template has no release tag; set MELTORA_RUNNER_VERSION' "$OUT" || \
    fail "raw template without a tag: wrong message"
expect_no_download "raw template without a tag"

RELEASE_WORK="$TEST_ROOT/release-work"
mkdir -p "$RELEASE_WORK/packaging"
cp "$BOOTSTRAP" "$RELEASE_WORK/packaging/bootstrap.sh"
cp "$REPO_ROOT/packaging/updater.yaml.tmpl" "$RELEASE_WORK/packaging/updater.yaml.tmpl"
(
    cd "$RELEASE_WORK"
    env -u OUR_RUNNER_RELEASE_REPOSITORY -u OUR_RUNNER_CHANNEL -u OUR_RUNNER_CONTROL_PLANE_URL \
        MELTORA_RUNNER_RELEASE_REPOSITORY=acme/runner \
        MELTORA_RUNNER_CHANNEL=develop \
        MELTORA_RUNNER_CONTROL_PLANE_URL= \
        sh "$REPO_ROOT/packaging/scripts/prepare-release.sh" v0.5.0 true
) >/dev/null
GENERATED="$RELEASE_WORK/.release/install.sh"
[ -x "$GENERATED" ] || fail "prepare-release did not write an executable installer"

reset_logs
bootstrap "$GENERATED" || fail "generated installer failed without any setting"
grep -q -- '--version 0.5.0 ' "$MARKER" || fail "generated installer did not install its stamped tag"
grep -q -- 'https://github.com/acme/runner/.github/workflows/release.yml@refs/tags/v0.5.0 ' "$COSIGN_LOG" || \
    fail "generated installer used the wrong signing identity"

reset_logs
bootstrap "$GENERATED" MELTORA_RUNNER_VERSION=v1.0.0 || fail "generated installer refused a requested version"
grep -q -- '--version 1.0.0 ' "$MARKER" || fail "generated installer ignored MELTORA_RUNNER_VERSION"

cosign_limit=$(sed -n 's/^COSIGN_MAX_BYTES=\([0-9][0-9]*\)$/\1/p' "$BOOTSTRAP")
[ -n "$cosign_limit" ] || fail "bootstrap.sh does not set COSIGN_MAX_BYTES"
grep -Fq 'download "$cosign_url" "$COSIGN" "$COSIGN_MAX_BYTES"' "$BOOTSTRAP" || \
    fail "bootstrap.sh does not download cosign with COSIGN_MAX_BYTES"
pinned_sizes=$(sed -n '/^cosign_size() {/,/^}/s/.*printf .%s\\n. \([0-9][0-9]*\) ;;$/\1/p' "$BOOTSTRAP")
[ "$(printf '%s\n' "$pinned_sizes" | grep -c .)" -eq 4 ] || fail "bootstrap.sh does not pin four cosign sizes: $pinned_sizes"
for pinned_size in $pinned_sizes; do
    [ "$pinned_size" -lt "$cosign_limit" ] || \
        fail "cosign download limit $cosign_limit is not above the pinned cosign size $pinned_size"
done

NO_COSIGN_BIN="$TEST_ROOT/no-cosign-bin"
mkdir -p "$NO_COSIGN_BIN"
for tool in "$FAKE_BIN"/*; do
    [ "${tool##*/}" = cosign ] || cp "$tool" "$NO_COSIGN_BIN/"
done
COSIGN_PROGRAM="$TEST_ROOT/cosign-program"
cp "$FAKE_BIN/cosign" "$COSIGN_PROGRAM"
cat > "$NO_COSIGN_BIN/sha256sum" <<'EOF'
#!/bin/sh
case "$1" in
    */cosign) printf '%s  %s\n' "$BOOTSTRAP_TEST_COSIGN_DIGEST" "$1" ;;
    *) exec /usr/bin/sha256sum "$@" ;;
esac
EOF
chmod 0755 "$NO_COSIGN_BIN/sha256sum"
NO_COSIGN_PATH="$NO_COSIGN_BIN:/usr/bin:/bin:/usr/sbin:/sbin"
if PATH="$NO_COSIGN_PATH" command -v cosign >/dev/null 2>&1; then
    fail "the no-cosign installer test needs a PATH without cosign; found $(PATH="$NO_COSIGN_PATH" command -v cosign)"
fi

run_without_cosign() {
    run_installer PATH="$NO_COSIGN_PATH" BOOTSTRAP_TEST_COSIGN_PROGRAM="$COSIGN_PROGRAM" \
        BOOTSTRAP_TEST_COSIGN_DIGEST=c956e5dfcac53d52bcf058360d579472f0c1d2d9b69f55209e256fe7783f4c74 \
        MELTORA_RUNNER_VERSION=v0.5.0 "$@"
}

reset_logs
run_without_cosign BOOTSTRAP_TEST_COSIGN_SIZE=135178161 || fail "install without cosign: installer failed"
grep -Fxq https://github.com/sigstore/cosign/releases/download/v3.0.6/cosign-linux-amd64 "$DOWNLOADS" || \
    fail "install without cosign: pinned cosign was not downloaded"
grep -q -- '--bundle' "$COSIGN_LOG" || fail "install without cosign: downloaded cosign did not verify the bundle"
grep -q -- '--version 0.5.0 ' "$MARKER" || fail "install without cosign: release installer did not run"
if grep -q 'Maximum file size exceeded' "$OUT"; then
    fail "install without cosign: cosign download hit the size limit"
fi

reset_logs
if run_without_cosign BOOTSTRAP_TEST_COSIGN_SIZE=135178160; then
    fail "install without cosign: accepted a cosign binary of the wrong size"
fi
grep -Fq 'downloaded cosign binary is not the pinned size' "$OUT" || fail "install without cosign: wrong-size refusal missing"
[ ! -e "$MARKER" ] || fail "install without cosign: wrong-size cosign ran the release installer"

reset_logs
if run_without_cosign BOOTSTRAP_TEST_COSIGN_SIZE=$((cosign_limit + 1)); then
    fail "install without cosign: accepted a cosign download over the limit"
fi
grep -Fq 'Maximum file size exceeded' "$OUT" || fail "install without cosign: over-limit download was not refused by curl"
[ ! -e "$MARKER" ] || fail "install without cosign: over-limit cosign ran the release installer"

echo "bootstrap installer tests passed"
