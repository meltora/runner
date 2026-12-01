#!/bin/sh
set -eu

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
CHECK="$ROOT/packaging/tests/release_artifacts_test.sh"
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT INT TERM

fail() {
    printf 'release artifact fixture test failed: %s\n' "$*" >&2
    exit 1
}

make_archive() {
    archive=$1
    shift
    stage="$WORK/stage"
    rm -rf "$stage"
    mkdir -p "$stage"
    for entry in "$@"; do
        mkdir -p "$stage/$(dirname "$entry")"
        case "$entry" in
            packaging/job-image.txt) cp "${ARCHIVED_JOB_IMAGE:-$fixture/.release/job-image.txt}" "$stage/$entry" ;;
            *) printf '%s\n' "$entry" > "$stage/$entry" ;;
        esac
    done
    (cd "$stage" && tar -czf "$archive" "$@")
}

linux_archive_without() {
    target=$1
    left_out=$2
    shift 2
    for linux_entry in meltora-runner meltora-runner-updater packaging/install.sh packaging/systemd/meltora-runner.service \
        packaging/systemd/meltora-runner-updater.service packaging/systemd/meltora-runner-updater.socket \
        packaging/tmpfiles/meltora-runner-updater.conf packaging/updater.yaml packaging/update-trust.json packaging/job-image.txt \
        config.example.yaml README.md; do
        [ "$linux_entry" = "$left_out" ] || set -- "$@" "$linux_entry"
    done
    make_archive "$target" "$@"
}

linux_archive() {
    linux_target=$1
    shift
    linux_archive_without "$linux_target" '' "$@"
}

sha() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    else
        shasum -a 256 "$1" | awk '{print $1}'
    fi
}

build_fixture() {
    fixture=$1
    dist="$fixture/dist"
    rm -rf "$fixture"
    mkdir -p "$dist" "$fixture/.release"
    printf '#!/bin/sh\n' > "$fixture/.release/install.sh"
    printf '%s\n' packaging/updater.yaml > "$fixture/.release/updater.yaml"
    printf '%s\n' "${FIXTURE_JOB_IMAGE-ghcr.io/acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef}" > "$fixture/.release/job-image.txt"
    for arch in amd64 arm64; do
        linux_archive "$dist/meltora-runner_1.2.3_linux_$arch.tar.gz"
        make_archive "$dist/meltora-runner_1.2.3_darwin_$arch.tar.gz" meltora-runner packaging/launchd/dev.meltora.runner.plist README.md
        make_archive "$dist/meltora-runner-update_1.2.3_linux_$arch.tar.gz" meltora-runner meltora-runner-updater
    done
    for target in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
        make_archive "$dist/agentpack_1.2.3_$target.tar.gz" agentpack
    done
    : > "$dist/checksums.txt"
    for archive in "$dist"/*.tar.gz; do
        printf '%s  %s\n' "$(sha "$archive")" "$(basename "$archive")" >> "$dist/checksums.txt"
    done
    printf '%s  install.sh\n' "$(sha "$fixture/.release/install.sh")" >> "$dist/checksums.txt"
    printf '%s  job-image.txt\n' "$(sha "$fixture/.release/job-image.txt")" >> "$dist/checksums.txt"
}

run_check() {
    (cd "$1" && sh "$CHECK" dist) > "$WORK/out.log" 2>&1
}

expect_pass() {
    run_check "$1" || fail "$2: expected pass, got: $(cat "$WORK/out.log")"
}

expect_fail() {
    if run_check "$1"; then
        fail "$2: expected the artifact check to fail"
    fi
    grep -Fq "$3" "$WORK/out.log" || fail "$2: expected message '$3', got: $(cat "$WORK/out.log")"
}

fixture="$WORK/fixture"

build_fixture "$fixture"
expect_pass "$fixture" "complete release"

for platform in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
    build_fixture "$fixture"
    rm "$fixture/dist/agentpack_1.2.3_$platform.tar.gz"
    expect_fail "$fixture" "missing agentpack $platform" "no archive matched agentpack_*_$platform.tar.gz"
done

build_fixture "$fixture"
make_archive "$fixture/dist/agentpack_1.2.3_linux_arm64.tar.gz" agentpack README.md
expect_fail "$fixture" "extra file in agentpack archive" "agentpack archive must contain exactly agentpack"

build_fixture "$fixture"
grep -v 'agentpack_1.2.3_darwin_arm64.tar.gz' "$fixture/dist/checksums.txt" > "$WORK/checksums.txt"
cp "$WORK/checksums.txt" "$fixture/dist/checksums.txt"
expect_fail "$fixture" "agentpack archive outside checksums" "checksums.txt does not list agentpack_1.2.3_darwin_arm64.tar.gz"

build_fixture "$fixture"
linux_archive "$fixture/dist/meltora-runner_1.2.3_linux_amd64.tar.gz" agentpack
expect_fail "$fixture" "agentpack inside the runner install archive" "Linux archive unexpectedly contains agentpack"

build_fixture "$fixture"
printf '%s\n' 'enabled: false' > "$fixture/.release/updater.yaml"
expect_fail "$fixture" "archived updater config differs from the rendered one" \
    "packaging/updater.yaml in meltora-runner_1.2.3_linux_amd64.tar.gz is not the rendered .release/updater.yaml"

build_fixture "$fixture"
rm "$fixture/.release/updater.yaml"
expect_fail "$fixture" "missing rendered updater config" ".release/updater.yaml was not produced"

build_fixture "$fixture"
rm "$fixture/.release/job-image.txt"
expect_fail "$fixture" "missing job image reference" "job-image.txt was not produced"

for unpinned in 'ghcr.io/acme/runner-job:v1.2.3' 'ghcr.io/acme/runner-job@sha256:abc' 'unpublished-snapshot' 'docker.io/acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'; do
    FIXTURE_JOB_IMAGE=$unpinned build_fixture "$fixture"
    expect_fail "$fixture" "unpinned job image $unpinned" "job-image.txt must hold one ghcr.io reference pinned by sha256 digest"
done

FIXTURE_JOB_IMAGE=unpublished-snapshot build_fixture "$fixture"
(cd "$fixture" && sh "$CHECK" dist snapshot) > "$WORK/out.log" 2>&1 || \
    fail "a snapshot with the job image placeholder failed: $(cat "$WORK/out.log")"
FIXTURE_JOB_IMAGE=ghcr.io/acme/runner-job:v1.2.3 build_fixture "$fixture"
if (cd "$fixture" && sh "$CHECK" dist snapshot) > "$WORK/out.log" 2>&1; then
    fail "a snapshot with a tag-only job image passed"
fi

build_fixture "$fixture"
grep -v ' job-image.txt$' "$fixture/dist/checksums.txt" > "$WORK/checksums.txt"
cp "$WORK/checksums.txt" "$fixture/dist/checksums.txt"
expect_fail "$fixture" "job image outside checksums" "checksums.txt must contain exactly one job-image.txt entry"

build_fixture "$fixture"
printf '%s\n' 'ghcr.io/acme/runner-job@sha256:fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210' > "$fixture/.release/job-image.txt"
expect_fail "$fixture" "job image changed after checksumming" "job-image.txt checksum does not match the signed manifest input"

for install_arch in amd64 arm64; do
    install_archive="meltora-runner_1.2.3_linux_$install_arch.tar.gz"
    build_fixture "$fixture"
    linux_archive_without "$fixture/dist/$install_archive" packaging/job-image.txt
    expect_fail "$fixture" "linux $install_arch archive without the job image default" \
        "packaging/job-image.txt is missing from $install_archive"

    printf '%s\n' 'ghcr.io/acme/runner-job@sha256:fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210' > "$WORK/other-job-image.txt"
    build_fixture "$fixture"
    ARCHIVED_JOB_IMAGE="$WORK/other-job-image.txt" linux_archive "$fixture/dist/$install_archive"
    expect_fail "$fixture" "linux $install_arch archive with a different job image default" \
        "packaging/job-image.txt in $install_archive is not the released .release/job-image.txt"

    printf '%s\n' 'ghcr.io/acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef' '' > "$WORK/padded-job-image.txt"
    build_fixture "$fixture"
    ARCHIVED_JOB_IMAGE="$WORK/padded-job-image.txt" linux_archive "$fixture/dist/$install_archive"
    expect_fail "$fixture" "linux $install_arch archive with a padded job image default" \
        "packaging/job-image.txt in $install_archive is not the released .release/job-image.txt"
done

build_fixture "$fixture"
make_archive "$fixture/dist/meltora-runner_1.2.3_darwin_amd64.tar.gz" meltora-runner packaging/launchd/dev.meltora.runner.plist README.md \
    packaging/job-image.txt
expect_fail "$fixture" "job image default in the darwin archive" "Darwin archive unexpectedly contains packaging/job-image.txt"

GORELEASER="$ROOT/.goreleaser.yml"
grep -qx 'project_name: meltora-runner' "$GORELEASER" || fail "goreleaser project_name is not meltora-runner"
for main in ./cmd/meltora-runner ./cmd/meltora-runner-updater; do
    grep -qx "    main: $main" "$GORELEASER" || fail "goreleaser does not build $main"
    [ -d "$ROOT/${main#./}" ] || fail "goreleaser main $main does not exist"
done
grep -Fq '.Env.MELTORA_RUNNER_CHANNEL' "$GORELEASER" || fail "goreleaser does not read MELTORA_RUNNER_CHANNEL"
grep -Fq '"MELTORA_RUNNER_CONTROL_PLANE_URL"' "$GORELEASER" || fail "goreleaser does not read MELTORA_RUNNER_CONTROL_PLANE_URL"
if grep -n 'our-runner\|OUR_RUNNER' "$GORELEASER"; then
    fail "goreleaser still names the legacy runner"
fi
sed -n 's/^      - \(packaging\/[^ ]*\)$/\1/p' "$GORELEASER" > "$WORK/goreleaser-files"
[ -s "$WORK/goreleaser-files" ] || fail "goreleaser archive file list is empty"
while IFS= read -r listed; do
    [ -f "$ROOT/$listed" ] || fail "goreleaser archives a missing file: $listed"
done < "$WORK/goreleaser-files"
grep -qx 'packaging/launchd/dev.meltora.runner.plist' "$WORK/goreleaser-files" || fail "goreleaser does not ship the launchd plist"
if grep -qx 'packaging/updater.yaml' "$WORK/goreleaser-files"; then
    fail "goreleaser archives an unrendered packaging/updater.yaml"
fi
updater_entry=$(awk '
    $0 == "      - src: .release/updater.yaml" { found = 1; print; next }
    found && /^        / { print; next }
    { found = 0 }
' "$GORELEASER")
[ "$updater_entry" = "$(printf '%s\n' '      - src: .release/updater.yaml' '        dst: packaging' '        strip_parent: true')" ] || \
    fail "goreleaser does not archive the rendered .release/updater.yaml as packaging/updater.yaml: $updater_entry"
[ "$(grep -c 'src: .release/updater.yaml' "$GORELEASER")" -eq 1 ] || fail "goreleaser archives the rendered updater config more than once"
job_image_entry=$(awk '
    $0 == "      - src: .release/job-image.txt" { found = 1; print; next }
    found && /^        / { print; next }
    { found = 0 }
' "$GORELEASER")
[ "$job_image_entry" = "$(printf '%s\n' '      - src: .release/job-image.txt' '        dst: packaging' '        strip_parent: true')" ] || \
    fail "goreleaser does not archive the released .release/job-image.txt as packaging/job-image.txt: $job_image_entry"
[ "$(grep -c 'src: .release/job-image.txt' "$GORELEASER")" -eq 1 ] || fail "goreleaser archives the job image reference more than once"
linux_archive_block=$(awk '
    $0 == "  - id: linux" { found = 1; next }
    found && /^  - id: / { found = 0 }
    found { print }
' "$GORELEASER")
printf '%s\n' "$linux_archive_block" | grep -Fqx '      - src: .release/job-image.txt' || \
    fail "the job image reference is not in the linux install archive"
if grep -n 'updates\.ourplatform\.com' "$ROOT/packaging/updater.yaml.tmpl" "$GORELEASER"; then
    fail "the shipped updater config names the legacy placeholder origin"
fi

JOB_BUILD="$ROOT/packaging/job-image/build.sh"
JOB_DOCKERFILE="$ROOT/packaging/job-image/Dockerfile"
grep -Fq "go build -trimpath -o \"\$CONTEXT/bin/meltora-runner-linux\" ./cmd/meltora-runner" "$JOB_BUILD" || \
    fail "the job image build does not compile ./cmd/meltora-runner into bin/meltora-runner-linux"
grep -qx 'COPY --chown=root:root --chmod=0755 bin/meltora-runner-linux /usr/local/bin/our-runner' "$JOB_DOCKERFILE" || \
    fail "the job image must copy bin/meltora-runner-linux to the unchanged in-image path /usr/local/bin/our-runner"

printf 'release artifact fixture tests passed\n'
