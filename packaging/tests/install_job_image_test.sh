#!/bin/sh
set -eu
umask 022

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/../.." && pwd)
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT HUP INT TERM

. "$SCRIPT_DIR/install_fakes.sh"

RELEASED=ghcr.io/acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
CHOSEN=registry.mirror.test:5000/team/runner-job@sha256:fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210
OPERATOR=registry.operator.test/jobs/runner@sha256:1111111111111111111111111111111111111111111111111111111111111111
PLACEHOLDER=$(sed -n 's/^job_image: //p' "$REPO_ROOT/config.example.yaml")

PACKAGE="$TEST_ROOT/package"
BARE_PACKAGE="$TEST_ROOT/bare-package"
fake_package "$PACKAGE" production true "$RELEASED"
fake_package "$BARE_PACKAGE" production true

FAKE_BIN="$TEST_ROOT/bin"
PAYLOAD="$TEST_ROOT/payload"
FAKE_LOG="$TEST_ROOT/commands.log"
OUT="$TEST_ROOT/out"
export FAKE_LOG
mkdir -p "$PAYLOAD"
fake_host_tools "$FAKE_BIN"
printf '%s\n' '#!/bin/sh' 'exit 0' > "$PAYLOAD/meltora-runner"
printf '%s\n' '#!/bin/sh' 'exit 0' > "$PAYLOAD/meltora-runner-updater"
chmod 0755 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater"

fail() {
    printf 'install job image test failed: %s\n' "$*" >&2
    exit 1
}

HOST_COUNT=0

new_host() {
    HOST_COUNT=$((HOST_COUNT + 1))
    TARGET="$TEST_ROOT/hosts/$HOST_COUNT-$1"
    fake_host_root "$TARGET"
    : > "$FAKE_LOG"
}

install_from() {
    package=$1
    shift
    PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" DESTDIR="$TARGET" \
        sh "$package/packaging/install.sh" "$@" --version 1.2.3 "$PAYLOAD/meltora-runner" "$PAYLOAD/meltora-runner-updater" > "$OUT" 2>&1
}

config() {
    printf '%s\n' "$TARGET/etc/meltora-runner/config.yaml"
}

example_with() {
    sed "s|^job_image: .*\$|job_image: $1|" "$REPO_ROOT/config.example.yaml"
}

assert_job_image() {
    [ "$(grep -c '^job_image:' "$(config)")" -eq 1 ] || fail "$2: config.yaml does not hold exactly one job_image line: $(cat "$(config)")"
    grep -Fqx "job_image: $1" "$(config)" || fail "$2: job_image is not $1: $(grep '^job_image' "$(config)")"
    [ "$(/usr/bin/stat -c %a "$(config)") $(fake_owner_of "$(config)")" = '640 0:991' ] || \
        fail "$2: config.yaml is not 0640 root:meltora-runner"
}

assert_output() {
    grep -Fq -- "$1" "$OUT" || fail "$2: output is missing '$1': $(cat "$OUT")"
}

assert_no_output() {
    if grep -Fq -- "$1" "$OUT"; then
        fail "$2: output unexpectedly contains '$1': $(cat "$OUT")"
    fi
}

write_config() {
    mkdir -p "$TARGET/etc/meltora-runner"
    cat > "$(config)"
    chmod 0640 "$(config)"
    fake_chown "$TARGET" root:991 "$(config)"
}

existing_config() {
    printf '%s\n' 'control_plane_url: wss://app.operator.test/v1/runners/stream' 'state_dir: /var/lib/meltora-runner/state' \
        'isolation: docker' "job_image: $1" 'job_cpus: 4'
}

without_final_newline() {
    printf '%s' "$(cat)"
}

expect_config() {
    cat > "$TEST_ROOT/expected-config"
    cmp -s "$TEST_ROOT/expected-config" "$(config)" || fail "$1: config.yaml is not byte for byte as expected: $(od -c "$(config)" | tail -n 3)"
}

new_host fresh
install_from "$PACKAGE" || fail "fresh install failed: $(cat "$OUT")"
assert_job_image "$RELEASED" 'fresh install'
example_with "$RELEASED" | expect_config 'fresh install changed more than the job_image line'
assert_output "set job_image in /etc/meltora-runner/config.yaml to $RELEASED" 'fresh install'
assert_no_output 'warning' 'fresh install'
[ ! -e "$(config).pre-install" ] || fail 'fresh install left a config backup'

new_host fresh-chosen
install_from "$PACKAGE" --job-image "$CHOSEN" || fail "fresh install with --job-image failed: $(cat "$OUT")"
assert_job_image "$CHOSEN" 'fresh install with --job-image'
assert_no_output 'warning' 'fresh install with --job-image'

new_host fresh-without-default
install_from "$BARE_PACKAGE" || fail "fresh install without a packaged job image failed: $(cat "$OUT")"
assert_job_image "$PLACEHOLDER" 'fresh install without a packaged job image'
assert_output "warning: /etc/meltora-runner/config.yaml still holds the placeholder job_image $PLACEHOLDER" 'fresh install without a packaged job image'
assert_output 'rerun this installer with --job-image <ref>' 'fresh install without a packaged job image'

new_host fresh-snapshot
fake_package "$TEST_ROOT/snapshot-package" production true unpublished-snapshot
install_from "$TEST_ROOT/snapshot-package" || fail "fresh install from a snapshot package failed: $(cat "$OUT")"
assert_job_image "$PLACEHOLDER" 'snapshot package'
assert_output 'still holds the placeholder job_image' 'snapshot package'

new_host placeholder
existing_config "$PLACEHOLDER" | write_config
install_from "$PACKAGE" || fail "install over a placeholder config failed: $(cat "$OUT")"
assert_job_image "$RELEASED" 'placeholder config'
existing_config "$RELEASED" | expect_config 'placeholder config: other lines changed'
assert_output "replaced the placeholder job_image in /etc/meltora-runner/config.yaml with $RELEASED" 'placeholder config'
[ ! -e "$(config).pre-install" ] || fail 'placeholder config: the backup was left behind'

new_host quoted-placeholder
printf '%s\n' 'isolation: docker' 'job_image: "registry.example.com/runner/job@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" # example' | write_config
install_from "$PACKAGE" --job-image "$CHOSEN" || fail "install over a quoted placeholder failed: $(cat "$OUT")"
printf '%s\n' 'isolation: docker' "job_image: $CHOSEN" | expect_config 'quoted placeholder was not replaced'

for ending in newline none; do
    new_host "placeholder-rollback-$ending"
    if [ "$ending" = newline ]; then
        existing_config "$PLACEHOLDER" | write_config
    else
        existing_config "$PLACEHOLDER" | without_final_newline | write_config
    fi
    cp "$(config)" "$TEST_ROOT/rollback-before"
    if FAKE_FAIL='systemctl+daemon-reload' install_from "$PACKAGE"; then
        fail "placeholder rollback ($ending): the injected failure was ignored"
    fi
    expect_config "placeholder rollback ($ending): config.yaml was not restored" < "$TEST_ROOT/rollback-before"
    [ ! -e "$(config).pre-install" ] || fail "placeholder rollback ($ending): the backup was left behind"
done

new_host reinstall
install_from "$PACKAGE" || fail "first install failed: $(cat "$OUT")"
existing_config "$OPERATOR" | write_config
BEFORE=$(fake_snapshot "$TARGET")
install_from "$PACKAGE" || fail "reinstall failed: $(cat "$OUT")"
existing_config "$OPERATOR" | expect_config "reinstall changed the operator's job_image"
[ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail 'reinstall changed the host'
assert_output "kept job_image $OPERATOR in /etc/meltora-runner/config.yaml; this release ships $RELEASED" 'reinstall'
assert_no_output 'warning' 'reinstall'
install_from "$PACKAGE" --job-image "$CHOSEN" || fail "reinstall with --job-image failed: $(cat "$OUT")"
existing_config "$OPERATOR" | expect_config "reinstall with --job-image changed the operator's job_image"
assert_output 'warning: --job-image was not applied: /etc/meltora-runner/config.yaml does not hold the registry.example.com placeholder' 'reinstall with --job-image'
assert_no_output 'kept job_image' 'reinstall with --job-image'

new_host reinstall-released
existing_config "$RELEASED" | write_config
install_from "$PACKAGE" || fail "reinstall with the released job_image failed: $(cat "$OUT")"
existing_config "$RELEASED" | expect_config 'reinstall changed the released job_image'
assert_output "kept job_image $RELEASED in /etc/meltora-runner/config.yaml" 'reinstall with the released job_image'
assert_no_output 'this release ships' 'reinstall with the released job_image'

new_host reinstall-without-final-newline
install_from "$PACKAGE" || fail "first install failed: $(cat "$OUT")"
existing_config "$OPERATOR" | without_final_newline | write_config
install_from "$PACKAGE" --job-image "$CHOSEN" || fail "reinstall over a config without a final newline failed: $(cat "$OUT")"
existing_config "$OPERATOR" | without_final_newline | expect_config 'reinstall over a config without a final newline'

new_host no-job-image-key
printf '%s\n' 'isolation: direct' 'allow_unsafe_direct: true' | write_config
install_from "$PACKAGE" || fail "install over a config without job_image failed: $(cat "$OUT")"
printf '%s\n' 'isolation: direct' 'allow_unsafe_direct: true' | expect_config 'a config without job_image was changed'
assert_no_output 'kept job_image' 'a config without job_image'

for valid in \
    "$RELEASED" \
    "$CHOSEN" \
    localhost:5000/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef \
    ghcr.io/acme/runner-job:v0.5.0@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef \
    docker.io/library/runner_job.v2@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef \
    Registry.Mirror.TEST:5000/team/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef; do
    new_host valid
    install_from "$BARE_PACKAGE" --job-image "$valid" || fail "valid reference $valid was refused: $(cat "$OUT")"
    assert_job_image "$valid" "valid reference $valid"
    assert_no_output 'warning' "valid reference $valid"
done

for tagged in ghcr.io/acme/runner-job:v0.5.0 ghcr.io/acme/runner-job registry.mirror.test:5000/team/runner-job:latest; do
    for existing in fresh placeholder; do
        new_host "tagged-$existing"
        [ "$existing" = fresh ] || existing_config "$PLACEHOLDER" | write_config
        BEFORE=$(fake_snapshot "$TARGET")
        if install_from "$PACKAGE" --job-image "$tagged"; then
            fail "tag-only reference $tagged was accepted on a $existing host: $(cat "$(config)")"
        fi
        assert_output 'error: --job-image must be pinned by @sha256:<digest>' "tag-only reference $tagged on a $existing host"
        [ "$(fake_snapshot "$TARGET")" = "$BEFORE" ] || fail "tag-only reference $tagged changed a $existing host"
    done
done

LONG_NAME=$(printf '%0500d' 0 | tr 0 a)
NEWLINE='
'
for invalid in \
    '' \
    "ghcr.io/acme/runner-job@sha256:$NEWLINE""isolation: direct" \
    "ghcr.io/acme/runner-job${NEWLINE}allow_unsafe_direct: true" \
    'ghcr.io/acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef # comment' \
    'ghcr.io/acme/runner-job", "isolation": "direct' \
    "ghcr.io/acme/runner-job'" \
    'ghcr.io/acme/runner-job;id' \
    "ghcr.io/acme/runner-job\$(id)" \
    "ghcr.io/acme/runner-job\`id\`" \
    'ghcr.io/acme/runner-job|id' \
    'ghcr.io/acme/runner-job&id' \
    'ghcr.io/acme/runner-job\x' \
    'ghcr.io/acme/runner job' \
    "ghcr.io/acme/runner-job	tab" \
    'ghcr.io/acme/runner-job@sha256:abc' \
    'ghcr.io/acme/runner-job@sha256:0123456789ABCDEF0123456789abcdef0123456789abcdef0123456789abcdef' \
    'ghcr.io/Acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' \
    'ghcr.io//runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' \
    '/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' \
    '@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' \
    'Acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' \
    'ghcr.io_/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' \
    '-x' \
    "ghcr.io/acme/$LONG_NAME@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"; do
    new_host invalid
    if install_from "$PACKAGE" --job-image "$invalid"; then
        fail "invalid reference '$invalid' was accepted: $(cat "$(config)")"
    fi
    assert_output 'error: --job-image must be an OCI image reference' "invalid reference '$invalid'"
    [ ! -e "$TARGET/etc/meltora-runner" ] && [ ! -e "$TARGET/opt/meltora-runner" ] || fail "invalid reference '$invalid' changed the host"
done

new_host missing-value
if PATH="$FAKE_BIN:/usr/bin:/bin:/usr/sbin:/sbin" DESTDIR="$TARGET" sh "$PACKAGE/packaging/install.sh" --job-image > "$OUT" 2>&1; then
    fail '--job-image without a value was accepted'
fi

for packaged in "ghcr.io/acme/runner-job${NEWLINE}isolation: direct" ghcr.io/acme/runner-job:v0.5.0 'not a reference'; do
    new_host bad-packaged
    fake_package "$TEST_ROOT/bad-package" production true "$packaged"
    if install_from "$TEST_ROOT/bad-package"; then
        fail "packaged job image '$packaged' was accepted"
    fi
    assert_output 'error: packaging/job-image.txt must hold one image reference pinned by a sha256 digest' "packaged job image '$packaged'"
    [ ! -e "$TARGET/etc/meltora-runner" ] || fail "packaged job image '$packaged' changed the host"
done

printf 'install job image tests passed\n'
