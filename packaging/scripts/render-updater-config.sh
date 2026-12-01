#!/bin/sh
set -eu

fail() {
    printf 'updater config rendering failed: %s\n' "$*" >&2
    exit 1
}

[ "$#" -eq 4 ] || fail "usage: render-updater-config.sh TEMPLATE CHANNEL true|false ORIGIN"
TEMPLATE=$1
CHANNEL=$2
ENABLED=$3
ORIGIN=$4

case "$CHANNEL" in
    production|staging|develop) ;;
    *) fail "channel must be production, staging or develop" ;;
esac
case "$ENABLED" in
    true|false) ;;
    *) fail "enabled must be true or false" ;;
esac
if [ "$(printf '%s' "$ORIGIN" | wc -l | tr -d '[:space:]')" -ne 0 ] || \
    ! printf '%s\n' "$ORIGIN" | grep -Eqx 'https://[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?'; then
    fail "the update origin must be an HTTPS origin without a path, user info, query or trailing slash"
fi
host=${ORIGIN#https://}
host=${host%%:*}
case "$host" in
    ourplatform.com|*.ourplatform.com|example.com|*.example.com)
        fail "the update origin $ORIGIN is a placeholder; use the real update origin" ;;
esac
[ -f "$TEMPLATE" ] && [ ! -L "$TEMPLATE" ] || fail "the updater config template $TEMPLATE is missing"

rendered=$(sed -e "s|__MELTORA_RUNNER_UPDATE_ENABLED__|$ENABLED|g" \
    -e "s|__MELTORA_RUNNER_UPDATE_ORIGIN__|$ORIGIN|g" \
    -e "s|__MELTORA_RUNNER_UPDATE_CHANNEL__|$CHANNEL|g" "$TEMPLATE")
if printf '%s\n' "$rendered" | grep -q '__MELTORA_RUNNER_UPDATE_'; then
    fail "an updater config placeholder was not replaced"
fi
printf '%s\n' "$rendered"
