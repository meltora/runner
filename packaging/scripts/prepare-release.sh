#!/bin/sh
set -eu

TAG=${1:-}
SNAPSHOT=${2:-false}
PHASE=${3:-release}
OUTPUT=.release/install.sh
UPDATER_OUTPUT=.release/updater.yaml
RENDER_UPDATER_CONFIG="$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)/render-updater-config.sh"

fail() {
    printf 'release preparation failed: %s\n' "$*" >&2
    exit 1
}

case "$PHASE" in
    release) ;;
    preflight) [ "$SNAPSHOT" != true ] || fail "preflight applies only to a release tag, not a snapshot" ;;
    *) fail "unknown preparation phase $PHASE; use release or preflight" ;;
esac

channel_for_tag() {
    if printf '%s\n' "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
        printf '%s\n' production
    elif printf '%s\n' "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+-staging\.[0-9]+$'; then
        printf '%s\n' staging
    elif printf '%s\n' "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+-develop\.[0-9]+$'; then
        printf '%s\n' develop
    else
        printf '%s\n' unknown
    fi
}

single_line() {
    [ "$(printf '%s' "$1" | wc -l | tr -d '[:space:]')" -eq 0 ] || fail "$2 must be a single line"
}

rm -f "$OUTPUT" "$OUTPUT.tmp" "$UPDATER_OUTPUT" "$UPDATER_OUTPUT.tmp"

REPOSITORY=${MELTORA_RUNNER_RELEASE_REPOSITORY:-}
CHANNEL=${MELTORA_RUNNER_CHANNEL:-}
CONTROL_PLANE_URL=${MELTORA_RUNNER_CONTROL_PLANE_URL:-}
single_line "$TAG" "the release tag"
single_line "$REPOSITORY" MELTORA_RUNNER_RELEASE_REPOSITORY
single_line "$CHANNEL" MELTORA_RUNNER_CHANNEL
single_line "$CONTROL_PLANE_URL" MELTORA_RUNNER_CONTROL_PLANE_URL

printf '%s\n' "$TAG" | grep -Eqx 'v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?' || \
    fail "release tag $TAG must be a v-prefixed semantic version"
printf '%s\n' "$REPOSITORY" | grep -Eqx '[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+' || \
    fail "MELTORA_RUNNER_RELEASE_REPOSITORY must be in owner/repository form"
case "$CHANNEL" in
    develop|staging|production) ;;
    *) fail "MELTORA_RUNNER_CHANNEL must be develop, staging or production" ;;
esac
if [ -n "$CONTROL_PLANE_URL" ]; then
    printf '%s\n' "$CONTROL_PLANE_URL" | grep -Eqx 'https://[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]{1,5})?/?' || \
        fail "MELTORA_RUNNER_CONTROL_PLANE_URL must be empty or an HTTPS origin"
fi
UPDATE_ENABLED=false
if [ "$CHANNEL" = production ] && [ "$SNAPSHOT" != true ]; then
    UPDATE_ENABLED=true
fi
UPDATER_CONFIG=$(sh "$RENDER_UPDATER_CONFIG" packaging/updater.yaml.tmpl "$CHANNEL" "$UPDATE_ENABLED" \
    "${MELTORA_RUNNER_UPDATE_ORIGIN-https://updates.meltora.dev}") || \
    fail "MELTORA_RUNNER_UPDATE_ORIGIN or packaging/updater.yaml.tmpl is invalid"
if [ "$SNAPSHOT" != true ]; then
    expected=$(channel_for_tag "$TAG")
    [ "$expected" != unknown ] || \
        fail "release tag $TAG must be vX.Y.Z, vX.Y.Z-staging.N or vX.Y.Z-develop.N"
    [ "$expected" = "$CHANNEL" ] || \
        fail "release tag $TAG belongs to the $expected channel, not $CHANNEL"
    [ -f packaging/release-version ] && [ ! -L packaging/release-version ] || \
        fail "packaging/release-version is missing"
    declared=$(cat packaging/release-version)
    printf '%s\n' "$declared" | grep -Eqx '(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)' && \
        [ "$(wc -l < packaging/release-version | tr -d '[:space:]')" -eq 1 ] || \
        fail "packaging/release-version must hold one X.Y.Z line"
    core=${TAG#v}
    core=${core%%-*}
    [ "$core" = "$declared" ] || \
        fail "release tag $TAG does not match the declared release version $declared"
    SCRIPT_ROOT=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
    command -v go >/dev/null 2>&1 || fail "go is required to check the update trust"
    if [ "$CHANNEL" = production ]; then
        go -C "$SCRIPT_ROOT" run ./cmd/update-manifest check-trust "$PWD/packaging/update-trust.json" || \
            fail "a production release requires a provisioned packaging/update-trust.json"
    else
        go -C "$SCRIPT_ROOT" run ./cmd/update-manifest check-trust --allow-empty "$PWD/packaging/update-trust.json" || \
            fail "packaging/update-trust.json is invalid"
    fi
    if [ "$PHASE" = preflight ]; then
        printf 'release preflight passed for %s on the %s channel\n' "$TAG" "$CHANNEL"
        exit 0
    fi
    [ -f .release/job-image.txt ] && [ ! -L .release/job-image.txt ] || \
        fail "the job image must be published before the release; .release/job-image.txt is missing"
    if [ "$(wc -l < .release/job-image.txt | tr -d '[:space:]')" -ne 1 ] || \
        ! grep -Eqx 'ghcr\.io/[a-z0-9]([a-z0-9._-]*[a-z0-9])?(/[a-z0-9]([a-z0-9._-]*[a-z0-9])?)+@sha256:[a-f0-9]{64}' .release/job-image.txt; then
        fail ".release/job-image.txt must hold one ghcr.io reference pinned by sha256 digest"
    fi
elif [ ! -e .release/job-image.txt ]; then
    mkdir -p .release
    printf '%s\n' unpublished-snapshot > .release/job-image.txt
fi

mkdir -p .release
sed -e "s|__MELTORA_RUNNER_RELEASE_REPOSITORY__|$REPOSITORY|g" \
    -e "s|__MELTORA_RUNNER_RELEASE_TAG__|$TAG|g" packaging/bootstrap.sh > "$OUTPUT.tmp"
if grep -Eq '__MELTORA_RUNNER_RELEASE_(REPOSITORY|TAG)__' "$OUTPUT.tmp"; then
    rm -f "$OUTPUT.tmp"
    fail "an installer placeholder was not replaced"
fi
if ! grep -Fqx "DEFAULT_RELEASE_REPOSITORY=$REPOSITORY" "$OUTPUT.tmp" || ! grep -Fqx "DEFAULT_RELEASE_TAG=$TAG" "$OUTPUT.tmp"; then
    rm -f "$OUTPUT.tmp"
    fail "the installer template does not declare the release repository and tag placeholders"
fi
sh -n "$OUTPUT.tmp"
chmod 0755 "$OUTPUT.tmp"
printf '%s\n' "$UPDATER_CONFIG" > "$UPDATER_OUTPUT.tmp"
chmod 0644 "$UPDATER_OUTPUT.tmp"
mv "$UPDATER_OUTPUT.tmp" "$UPDATER_OUTPUT"
mv "$OUTPUT.tmp" "$OUTPUT"
