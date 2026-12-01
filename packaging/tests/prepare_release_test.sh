#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/../.." && pwd)
PREPARE="$REPO_ROOT/packaging/scripts/prepare-release.sh"
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT HUP INT TERM

fail() {
    printf 'prepare release test failed: %s\n' "$*" >&2
    exit 1
}

command -v openssl >/dev/null 2>&1 || fail "openssl is required to generate the throwaway trust key"
openssl ecparam -name prime256v1 -genkey -noout -out "$TEST_ROOT/throwaway-key.pem" 2>/dev/null
THROWAWAY_PUBLIC_KEY=$(openssl ec -in "$TEST_ROOT/throwaway-key.pem" -pubout -outform DER 2>/dev/null | base64 | tr -d '\n')
[ -n "$THROWAWAY_PUBLIC_KEY" ] || fail "could not derive the throwaway public key"
PROVISIONED_TRUST="{\"schema_version\":1,\"signature_threshold\":1,\"keys\":[{\"key_id\":\"release-test\",\"public_key_b64\":\"$THROWAWAY_PUBLIC_KEY\",\"not_before\":\"2020-01-01T00:00:00Z\",\"not_after\":\"2099-01-01T00:00:00Z\"}]}"
EMPTY_TRUST='{"schema_version":1,"signature_threshold":1,"keys":[]}'

new_workspace() {
    rm -rf "$TEST_ROOT/work"
    mkdir -p "$TEST_ROOT/work/packaging"
    cp "$REPO_ROOT/packaging/bootstrap.sh" "$TEST_ROOT/work/packaging/bootstrap.sh"
    cp "$REPO_ROOT/packaging/updater.yaml.tmpl" "$TEST_ROOT/work/packaging/updater.yaml.tmpl"
    if [ "${TEST_RELEASE_VERSION-1.2.3}" != absent ]; then
        printf '%s\n' "${TEST_RELEASE_VERSION-1.2.3}" > "$TEST_ROOT/work/packaging/release-version"
    fi
    printf '%s\n' "${TEST_TRUST-$PROVISIONED_TRUST}" > "$TEST_ROOT/work/packaging/update-trust.json"
    chmod 0644 "$TEST_ROOT/work/packaging/update-trust.json"
    if [ "${TEST_JOB_IMAGE-ghcr.io/acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef}" != absent ]; then
        mkdir -p "$TEST_ROOT/work/.release"
        printf '%s\n' "${TEST_JOB_IMAGE-ghcr.io/acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef}" > "$TEST_ROOT/work/.release/job-image.txt"
    fi
}

prepare() {
    (
        cd "$TEST_ROOT/work"
        if [ "${TEST_UPDATE_ORIGIN-unset}" = unset ]; then
            unset MELTORA_RUNNER_UPDATE_ORIGIN
        else
            MELTORA_RUNNER_UPDATE_ORIGIN=$TEST_UPDATE_ORIGIN
            export MELTORA_RUNNER_UPDATE_ORIGIN
        fi
        env -u OUR_RUNNER_RELEASE_REPOSITORY -u OUR_RUNNER_CHANNEL -u OUR_RUNNER_CONTROL_PLANE_URL \
            MELTORA_RUNNER_RELEASE_REPOSITORY=${TEST_REPOSITORY-acme/runner} \
            MELTORA_RUNNER_CHANNEL=${TEST_CHANNEL-production} \
            MELTORA_RUNNER_CONTROL_PLANE_URL=${TEST_URL-} \
            sh "$PREPARE" "$@"
    )
}

STUB_BIN="$TEST_ROOT/stub-bin"
STUB_DOWNLOADS="$TEST_ROOT/stub-downloads.log"
STUB_COSIGN="$TEST_ROOT/stub-cosign.log"
mkdir -p "$STUB_BIN"
cat > "$STUB_BIN/uname" <<'EOF'
#!/bin/sh
case "${1:-}" in
    -s) printf '%s\n' Linux ;;
    -m) printf '%s\n' x86_64 ;;
    *) exit 2 ;;
esac
EOF
cat > "$STUB_BIN/curl" <<EOF
#!/bin/sh
output=
url=
while [ "\$#" -gt 0 ]; do
    case "\$1" in
        --output) shift; output=\$1 ;;
        --connect-timeout|--max-time|--max-filesize|--retry|--proto|--proto-redir|--write-out) shift ;;
        -*) ;;
        *) url=\$1 ;;
    esac
    shift
done
printf '%s\n' "\$url" >> "$STUB_DOWNLOADS"
printf 'stub\n' > "\$output"
EOF
cat > "$STUB_BIN/cosign" <<EOF
#!/bin/sh
printf '%s\n' "\$@" > "$STUB_COSIGN"
exit 1
EOF
chmod 0755 "$STUB_BIN"/*

run_generated_without_environment() {
    rm -f "$STUB_DOWNLOADS" "$STUB_COSIGN"
    env -i PATH="$STUB_BIN:/usr/bin:/bin" sh "$TEST_ROOT/work/.release/install.sh" >"$TEST_ROOT/generated.out" 2>&1 || true
    if grep -q 'installer template has no' "$TEST_ROOT/generated.out"; then
        fail "the generated installer stopped at a template guard: $(cat "$TEST_ROOT/generated.out")"
    fi
}

expect_refused() {
    description=$1
    shift
    new_workspace
    if prepare "$@" >"$TEST_ROOT/out" 2>&1; then
        fail "$description was accepted"
    fi
    [ ! -e "$TEST_ROOT/work/.release/install.sh" ] || fail "$description still wrote .release/install.sh"
    [ ! -e "$TEST_ROOT/work/.release/updater.yaml" ] || fail "$description still wrote .release/updater.yaml"
}

expect_updater_config() {
    context=$1
    channel=$2
    enabled=$3
    origin=$4
    rendered="$TEST_ROOT/work/.release/updater.yaml"
    [ -f "$rendered" ] && [ ! -L "$rendered" ] || fail "$context: .release/updater.yaml was not written"
    grep -Fqx "enabled: $enabled" "$rendered" || fail "$context: updater config is not enabled: $enabled"
    grep -Fqx "manifest_url: $origin/updates/$channel/manifest.json" "$rendered" || fail "$context: wrong manifest_url"
    grep -Fqx "channel: $channel" "$rendered" || fail "$context: wrong channel"
    grep -Fqx "  - $origin" "$rendered" || fail "$context: origin is not the allowed origin"
    [ "$(grep -c '^  - ' "$rendered")" -eq 1 ] || fail "$context: more than one allowed origin"
    grep -Fqx 'trust_file: /etc/meltora-runner/update-trust.json' "$rendered" || fail "$context: wrong trust_file"
    grep -Fqx 'expected_runner_user: meltora-runner' "$rendered" || fail "$context: wrong expected_runner_user"
    if grep -Eq '__MELTORA_RUNNER_UPDATE_|ourplatform|stable' "$rendered"; then
        fail "$context: updater config keeps a placeholder: $(cat "$rendered")"
    fi
}

expect_update_origin_refused() {
    description=$1
    origin=$2
    TEST_UPDATE_ORIGIN=$origin expect_refused "$description" v1.2.3 false
    grep -Fq 'update origin' "$TEST_ROOT/out" || fail "$description gave: $(cat "$TEST_ROOT/out")"
}

new_workspace
prepare v1.2.3 false >/dev/null
expect_updater_config "production release" production true https://updates.meltora.dev
new_workspace
TEST_CHANNEL=staging prepare v1.2.3-staging.4 false >/dev/null
expect_updater_config "staging release" staging false https://updates.meltora.dev
new_workspace
TEST_CHANNEL=develop prepare v1.2.3-develop.1 false >/dev/null
expect_updater_config "develop release" develop false https://updates.meltora.dev
new_workspace
TEST_CHANNEL=production prepare v0.0.0 true >/dev/null
expect_updater_config "production snapshot" production false https://updates.meltora.dev
new_workspace
TEST_UPDATE_ORIGIN=https://updates.mirror.test:8443 prepare v1.2.3 false >/dev/null
expect_updater_config "production release with another origin" production true https://updates.mirror.test:8443
new_workspace
mkdir -p "$TEST_ROOT/work/.release"
printf 'stale\n' > "$TEST_ROOT/work/.release/updater.yaml"
TEST_CHANNEL=nightly prepare v1.2.3 false >/dev/null 2>&1 && fail "refused input was accepted over a stale updater config"
[ ! -e "$TEST_ROOT/work/.release/updater.yaml" ] || fail "a stale updater config survived a refused preparation"
expect_update_origin_refused "an http update origin" http://updates.meltora.dev
expect_update_origin_refused "an update origin with a path" https://updates.meltora.dev/updates
expect_update_origin_refused "an update origin with a trailing slash" https://updates.meltora.dev/
expect_update_origin_refused "an update origin with a query" 'https://updates.meltora.dev?x=1'
expect_update_origin_refused "an update origin with user info" https://user@updates.meltora.dev
expect_update_origin_refused "the legacy placeholder origin" https://updates.ourplatform.com
expect_update_origin_refused "an example origin" https://updates.example.com
expect_update_origin_refused "an empty update origin" ''
expect_update_origin_refused "a two-line update origin" 'https://updates.meltora.dev
https://other.meltora.dev'
TEST_JOB_IMAGE=absent new_workspace
TEST_UPDATE_ORIGIN=http://updates.meltora.dev prepare v1.2.3 false preflight >"$TEST_ROOT/out" 2>&1 && \
    fail "preflight accepted an http update origin"
grep -Fq 'update origin' "$TEST_ROOT/out" || fail "preflight with an http update origin gave: $(cat "$TEST_ROOT/out")"
new_workspace
rm "$TEST_ROOT/work/packaging/updater.yaml.tmpl"
prepare v1.2.3 false >"$TEST_ROOT/out" 2>&1 && fail "a release without the updater config template was accepted"
[ ! -e "$TEST_ROOT/work/.release/updater.yaml" ] || fail "a release without the template wrote .release/updater.yaml"
[ ! -e "$TEST_ROOT/work/.release/install.sh" ] || fail "a release without the template wrote .release/install.sh"

RENDER="$REPO_ROOT/packaging/scripts/render-updater-config.sh"
sh "$RENDER" "$REPO_ROOT/packaging/updater.yaml.tmpl" production maybe https://updates.meltora.dev >/dev/null 2>&1 && \
    fail "the renderer accepted enabled: maybe"
sh "$RENDER" "$REPO_ROOT/packaging/updater.yaml.tmpl" stable true https://updates.meltora.dev >/dev/null 2>&1 && \
    fail "the renderer accepted the stable channel"
sh "$RENDER" "$REPO_ROOT/packaging/updater.yaml.tmpl" production true >/dev/null 2>&1 && \
    fail "the renderer accepted a missing origin"

new_workspace
prepare v1.2.3 false >/dev/null
installer="$TEST_ROOT/work/.release/install.sh"
[ -f "$installer" ] || fail "installer was not written"
grep -q '__MELTORA_RUNNER_RELEASE_REPOSITORY__' "$installer" && fail "repository placeholder was not replaced"
grep -q '__MELTORA_RUNNER_RELEASE_TAG__' "$installer" && fail "tag placeholder was not replaced"
grep -Fqx 'DEFAULT_RELEASE_REPOSITORY=acme/runner' "$installer" || fail "repository was not stamped"
grep -Fqx 'DEFAULT_RELEASE_TAG=v1.2.3' "$installer" || fail "tag was not stamped"
grep -Fq '"__MELTORA_RUNNER_RELEASE_""REPOSITORY__"' "$installer" || fail "the repository guard was erased by the substitution"
grep -Fq '"__MELTORA_RUNNER_RELEASE_""TAG__"' "$installer" || fail "the tag guard was erased by the substitution"
sh -n "$installer" || fail "installer has a syntax error"
[ -x "$installer" ] || fail "installer is not executable"

run_generated_without_environment
[ "$(head -n 1 "$STUB_DOWNLOADS")" = https://github.com/acme/runner/releases/download/v1.2.3/meltora-runner_1.2.3_linux_amd64.tar.gz ] || \
    fail "the generated installer without settings downloaded: $(cat "$STUB_DOWNLOADS" 2>/dev/null)"

TEST_REPOSITORY=meltora/runner TEST_RELEASE_VERSION=0.5.0 new_workspace
TEST_REPOSITORY=meltora/runner prepare v0.5.0 false >/dev/null || fail "the v0.5.0 release of meltora/runner was refused"
run_generated_without_environment
identity=$(awk 'previous == "--certificate-identity" { print } { previous = $0 }' "$STUB_COSIGN")
[ "$identity" = https://github.com/meltora/runner/.github/workflows/release.yml@refs/tags/v0.5.0 ] || \
    fail "the generated installer verifies the identity $identity"
issuer=$(awk 'previous == "--certificate-oidc-issuer" { print } { previous = $0 }' "$STUB_COSIGN")
[ "$issuer" = https://token.actions.githubusercontent.com ] || fail "the generated installer verifies the issuer $issuer"

rm -f "$STUB_DOWNLOADS"
if env -i PATH="$STUB_BIN:/usr/bin:/bin" sh "$REPO_ROOT/packaging/bootstrap.sh" >"$TEST_ROOT/template.out" 2>&1; then
    fail "the unstamped template ran without settings"
fi
grep -Fq 'installer template has no release repository' "$TEST_ROOT/template.out" || fail "the unstamped template passed the repository guard"
if env -i PATH="$STUB_BIN:/usr/bin:/bin" MELTORA_RUNNER_RELEASE_REPOSITORY=acme/runner sh "$REPO_ROOT/packaging/bootstrap.sh" >"$TEST_ROOT/template.out" 2>&1; then
    fail "the unstamped template ran without a tag"
fi
grep -Fq 'installer template has no release tag; set MELTORA_RUNNER_VERSION' "$TEST_ROOT/template.out" || fail "the unstamped template passed the tag guard"
[ ! -e "$STUB_DOWNLOADS" ] || fail "the unstamped template downloaded something"

new_workspace
(
    cd "$TEST_ROOT/work"
    env -u MELTORA_RUNNER_RELEASE_REPOSITORY -u MELTORA_RUNNER_CHANNEL -u MELTORA_RUNNER_CONTROL_PLANE_URL \
        OUR_RUNNER_RELEASE_REPOSITORY=acme/runner OUR_RUNNER_CHANNEL=production \
        sh "$PREPARE" v1.2.3 false
) >"$TEST_ROOT/out" 2>&1 && fail "release preparation accepted only the legacy variable names"
grep -Fq 'MELTORA_RUNNER_RELEASE_REPOSITORY must be in owner/repository form' "$TEST_ROOT/out" || \
    fail "release preparation with legacy names gave: $(cat "$TEST_ROOT/out")"

new_workspace
TEST_CHANNEL=staging TEST_URL=https://staging.example.test prepare v1.2.3-staging.4 false >/dev/null || fail "staging tag refused"
new_workspace
TEST_CHANNEL=develop TEST_URL=https://develop.example.test:8443/ prepare v1.2.3-develop.1 false >/dev/null || fail "develop tag refused"
new_workspace
TEST_CHANNEL=develop prepare v0.0.0 true >/dev/null || fail "snapshot with any tag refused"

TEST_REPOSITORY= expect_refused "a missing repository" v1.2.3 false
TEST_REPOSITORY='acme/runner|x' expect_refused "a repository with a separator" v1.2.3 false
TEST_REPOSITORY='acme' expect_refused "a repository without an owner" v1.2.3 false
TEST_CHANNEL= expect_refused "a missing channel" v1.2.3 false
grep -Fq 'MELTORA_RUNNER_CHANNEL must be develop, staging or production' "$TEST_ROOT/out" || \
    fail "a missing channel gave: $(cat "$TEST_ROOT/out")"
TEST_CHANNEL=develop expect_refused "a snapshot tag with a sed separator" 'v1.2.3|x' true
TEST_CHANNEL=develop expect_refused "a snapshot tag that is not a version" 'main' true
TEST_CHANNEL=nightly expect_refused "an unknown channel" v1.2.3 false
TEST_CHANNEL=develop expect_refused "a production tag on the develop channel" v1.2.3 false
TEST_CHANNEL=production expect_refused "a staging tag on the production channel" v1.2.3-staging.1 false
TEST_CHANNEL=staging expect_refused "a develop tag on the staging channel" v1.2.3-develop.1 false
TEST_CHANNEL=production expect_refused "an unrecognized prerelease tag" v1.2.3-rc.1 false
TEST_URL=http://control.example.test expect_refused "an http control plane" v1.2.3 false
TEST_URL=https://control.example.test/app expect_refused "a control plane with a path" v1.2.3 false
TEST_URL='https://control.example.test/?x=1' expect_refused "a control plane with a query" v1.2.3 false
TEST_URL='https://user@control.example.test' expect_refused "a control plane with credentials" v1.2.3 false
TEST_URL='https://control.example.test
https://other.example.test' expect_refused "a control plane with two lines" v1.2.3 false
TEST_REPOSITORY='acme/runner
evil/runner' expect_refused "a repository with two lines" v1.2.3 false
TEST_URL=' https://control.example.test' expect_refused "a control plane with whitespace" v1.2.3 false

TEST_RELEASE_VERSION=1.2.4 expect_refused "a production tag that differs from the declared release version" v1.2.3 false
TEST_CHANNEL=staging TEST_RELEASE_VERSION=1.2.4 expect_refused "a staging tag whose core differs from the declared release version" v1.2.3-staging.1 false
TEST_RELEASE_VERSION=absent expect_refused "a missing release-version file" v1.2.3 false
TEST_RELEASE_VERSION=v1.2.3 expect_refused "a v-prefixed release-version file" v1.2.3 false
TEST_RELEASE_VERSION='1.2' expect_refused "a malformed release-version file" v1.2.3 false
TEST_TRUST=$EMPTY_TRUST expect_refused "a production release with an empty update trust" v1.2.3 false
TEST_TRUST='{"schema_version":1,"signature_threshold":1,"keys":[],"extra":1}' TEST_CHANNEL=staging expect_refused "a staging release with a malformed update trust" v1.2.3-staging.1 false
TEST_TRUST='{"schema_version":1,"signature_threshold":1,"keys":[{"key_id":"broken","public_key_b64":"bm90LWRlcg==","not_before":"2020-01-01T00:00:00Z","not_after":"2099-01-01T00:00:00Z"}]}' expect_refused "a production release with an invalid trust key" v1.2.3 false
TEST_TRUST="{\"schema_version\":1,\"signature_threshold\":1,\"keys\":[{\"key_id\":\"expired\",\"public_key_b64\":\"$THROWAWAY_PUBLIC_KEY\",\"not_before\":\"2020-01-01T00:00:00Z\",\"not_after\":\"2021-01-01T00:00:00Z\"}]}" expect_refused "a production release whose only trust key expired" v1.2.3 false

TEST_TRUST=$EMPTY_TRUST new_workspace
TEST_CHANNEL=staging prepare v1.2.3-staging.2 false >/dev/null || fail "a staging release with an empty update trust was refused"
TEST_TRUST=$EMPTY_TRUST new_workspace
TEST_CHANNEL=develop prepare v1.2.3-develop.3 false >/dev/null || fail "a develop release with an empty update trust was refused"
TEST_TRUST=$EMPTY_TRUST TEST_RELEASE_VERSION=9.9.9 new_workspace
TEST_CHANNEL=production prepare v0.0.0 true >/dev/null || fail "a snapshot was held to the release gates"
new_workspace
prepare v1.2.3 false >/dev/null || fail "a production release with a provisioned trust was refused"

TEST_JOB_IMAGE=absent expect_refused "a release without a published job image" v1.2.3 false
TEST_JOB_IMAGE=ghcr.io/acme/runner-job:v1.2.3 expect_refused "a release whose job image is pinned only by tag" v1.2.3 false
TEST_JOB_IMAGE=unpublished-snapshot expect_refused "a release carrying the snapshot placeholder" v1.2.3 false
TEST_JOB_IMAGE=ghcr.io/acme/runner-job@sha256:0123456789abcdef expect_refused "a release whose job image digest is short" v1.2.3 false
TEST_JOB_IMAGE=docker.io/acme/runner-job@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef expect_refused "a release whose job image is outside GHCR" v1.2.3 false
TEST_JOB_IMAGE=absent new_workspace
TEST_CHANNEL=develop prepare v0.0.0 true >/dev/null || fail "a snapshot without a published job image was refused"
[ "$(cat "$TEST_ROOT/work/.release/job-image.txt")" = unpublished-snapshot ] || fail "a snapshot did not write the job image placeholder"

expect_preflight_refused() {
    description=$1
    expected=$2
    shift 2
    new_workspace
    if prepare "$@" preflight >"$TEST_ROOT/out" 2>&1; then
        fail "preflight: $description was accepted"
    fi
    grep -Fq "$expected" "$TEST_ROOT/out" || fail "preflight: $description gave: $(cat "$TEST_ROOT/out")"
    [ ! -e "$TEST_ROOT/work/.release/install.sh" ] || fail "preflight: $description wrote .release/install.sh"
}

expect_preflight_passes() {
    description=$1
    shift
    new_workspace
    prepare "$@" preflight >"$TEST_ROOT/out" 2>&1 || fail "preflight: $description was refused: $(cat "$TEST_ROOT/out")"
    [ ! -e "$TEST_ROOT/work/.release/install.sh" ] || fail "preflight: $description wrote .release/install.sh"
    [ ! -e "$TEST_ROOT/work/.release/job-image.txt" ] || fail "preflight: $description wrote .release/job-image.txt"
}

TEST_JOB_IMAGE=absent TEST_TRUST=$EMPTY_TRUST expect_preflight_refused "a production tag with an empty update trust" \
    "a production release requires a provisioned packaging/update-trust.json" v1.2.3 false
TEST_JOB_IMAGE=absent TEST_RELEASE_VERSION=1.2.4 expect_preflight_refused "a tag that differs from the declared release version" \
    "does not match the declared release version 1.2.4" v1.2.3 false
TEST_JOB_IMAGE=absent TEST_CHANNEL=develop expect_preflight_refused "a production tag on the develop channel" \
    "belongs to the production channel, not develop" v1.2.3 false
TEST_JOB_IMAGE=absent TEST_CHANNEL=production expect_preflight_refused "a snapshot" \
    "preflight applies only to a release tag" v1.2.3 true
TEST_JOB_IMAGE=absent expect_preflight_refused "an unknown phase" "unknown preparation phase" v1.2.3 false publish
TEST_JOB_IMAGE=absent TEST_TRUST=$EMPTY_TRUST TEST_CHANNEL=staging expect_preflight_passes \
    "a staging tag with an empty update trust and no job image yet" v1.2.3-staging.1 false
TEST_JOB_IMAGE=absent expect_preflight_passes "a production tag with a provisioned trust and no job image yet" v1.2.3 false

new_workspace
mkdir -p "$TEST_ROOT/work/.release"
printf 'stale\n' > "$TEST_ROOT/work/.release/install.sh"
TEST_CHANNEL=nightly prepare v1.2.3 false >/dev/null 2>&1 && fail "refused input was accepted over a stale installer"
[ ! -e "$TEST_ROOT/work/.release/install.sh" ] || fail "a stale installer survived a refused preparation"

WORKFLOW="$REPO_ROOT/.github/workflows/release.yml"
preflight_line=$(grep -n 'prepare-release.sh "$TAG" false preflight' "$WORKFLOW" | head -n 1 | cut -d: -f1)
push_line=$(grep -n 'packaging/job-image/build.sh .*--push' "$WORKFLOW" | head -n 1 | cut -d: -f1)
[ -n "$preflight_line" ] || fail "release.yml does not run the release preflight"
[ -n "$push_line" ] || fail "release.yml does not push the job image"
[ "$preflight_line" -lt "$push_line" ] || fail "release.yml pushes the job image before the release preflight"
preflight_step=$(awk '
    /^      - name:/ { if (found) exit; block = "" }
    { block = block $0 "\n" }
    index($0, "prepare-release.sh \"$TAG\" false preflight") { found = 1 }
    END { if (found) printf "%s", block }
' "$WORKFLOW")
[ -n "$preflight_step" ] || fail "release.yml has no preflight step"
if printf '%s\n' "$preflight_step" | grep -Eq '^        (if|continue-on-error):'; then
    fail "the release.yml preflight step can be skipped or ignored"
fi

for channel in DEVELOP STAGING PRODUCTION; do
    grep -Fq "\${{ vars.MELTORA_RUNNER_CONTROL_PLANE_URL_$channel || vars.OUR_RUNNER_CONTROL_PLANE_URL_$channel }}" "$WORKFLOW" || \
        fail "release.yml does not fall back to the legacy $channel control plane variable"
done
if grep -Eq '^ +OUR_RUNNER_(RELEASE_REPOSITORY|CHANNEL|CONTROL_PLANE_URL)[:=]|"OUR_RUNNER_(CHANNEL|CONTROL_PLANE_URL)=' "$WORKFLOW"; then
    fail "release.yml still passes a legacy build variable to the release"
fi
grep -q 'MELTORA_RUNNER_RELEASE_REPOSITORY: \${{ github.repository }}' "$WORKFLOW" || \
    fail "release.yml does not pass the repository as MELTORA_RUNNER_RELEASE_REPOSITORY"
goreleaser_step=$(awk '
    /^      - name:/ { if (found) exit; block = "" }
    { block = block $0 "\n" }
    index($0, "goreleaser/goreleaser-action@") { found = 1 }
    END { if (found) printf "%s", block }
' "$WORKFLOW")
[ -n "$goreleaser_step" ] || fail "release.yml has no goreleaser step"
update_origin_env="MELTORA_RUNNER_UPDATE_ORIGIN: \${{ vars.MELTORA_RUNNER_UPDATE_ORIGIN || 'https://updates.meltora.dev' }}"
printf '%s\n' "$preflight_step" | grep -Fq "$update_origin_env" || \
    fail "the release.yml preflight does not pass MELTORA_RUNNER_UPDATE_ORIGIN"
printf '%s\n' "$goreleaser_step" | grep -Fq "$update_origin_env" || \
    fail "the release.yml goreleaser step does not pass MELTORA_RUNNER_UPDATE_ORIGIN"

printf 'prepare release tests passed\n'
