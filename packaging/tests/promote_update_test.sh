#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
REPO_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/../.." && pwd)
PROMOTE="$REPO_ROOT/packaging/scripts/promote-update.sh"
TEST_ROOT=$(mktemp -d)
trap 'rm -rf "$TEST_ROOT"' EXIT HUP INT TERM

. "$SCRIPT_DIR/promote_update_fakes.sh"

fail() {
    printf 'promote update test failed: %s\n' "$*" >&2
    if [ -f "$TEST_ROOT/out.log" ]; then
        sed 's/^/  | /' "$TEST_ROOT/out.log" >&2
    fi
    exit 1
}

for tool in bash jq openssl go md5sum sha256sum; do
    command -v "$tool" >/dev/null 2>&1 || fail "$tool is required"
done

DELETE_PATTERN='delete-objects?|rm[[:space:]]+s3://|s3[[:space:]]+rm|DELETE'

issues_delete() {
    grep -Eqi "$DELETE_PATTERN" "$1"
}

printf '%s\n' 'aws s3api delete-object --bucket b --key k' > "$TEST_ROOT/delete-probe"
issues_delete "$TEST_ROOT/delete-probe" || fail "the delete check does not detect delete-object"
printf '%s\n' 'curl -X DELETE https://example.invalid/k' > "$TEST_ROOT/delete-probe"
issues_delete "$TEST_ROOT/delete-probe" || fail "the delete check does not detect a DELETE method"
printf '%s\n' 'aws s3 rm s3://b/k' > "$TEST_ROOT/delete-probe"
issues_delete "$TEST_ROOT/delete-probe" || fail "the delete check does not detect s3 rm"
for source in "$PROMOTE" "$REPO_ROOT/.github/workflows/promote-update.yml"; do
    if issues_delete "$source"; then
        fail "$(basename "$source") issues a delete; the R2 token can delete, so promotion and refresh must never do it"
    fi
done

REPOSITORY=meltora/runner
FAKE_BIN="$TEST_ROOT/bin"
FAKE_STATE="$TEST_ROOT/state"
MANIFEST_TOOL="$TEST_ROOT/tools/update-manifest"
write_promote_fakes "$FAKE_BIN"
(cd "$REPO_ROOT" && go build -o "$MANIFEST_TOOL" ./cmd/update-manifest) || fail "could not build update-manifest"

R2_ACCESS_KEY_ID=fake-r2-access-key-id
R2_SECRET=fake-r2-secret-access-key-value
ROLE_ACCESS_KEY_ID=fake-role-access-key-id
ROLE_SESSION=fake-role-session-token-value
S3_ENDPOINT=https://0123456789abcdef0123456789abcdef.r2.cloudflarestorage.com
BUCKET=meltora-runner-updates
KMS_ALIAS=alias/meltora-runner-update-2026
STRANGER_ALIAS=alias/stranger
BASE_EPOCH=$(date -u -d '2026-12-01T10:00:00Z' +%s)

key_file() {
    printf '%s/kms/%s.pem\n' "$FAKE_STATE" "$(printf '%s' "$1" | tr '/:' '__')"
}

trust_for() {
    public=$(openssl pkey -in "$(key_file "$1")" -pubout -outform DER 2>/dev/null | base64 | tr -d '\n')
    printf '{"schema_version":1,"signature_threshold":1,"keys":[{"key_id":"meltora-update-2026","public_key_b64":"%s","not_before":"2026-11-01T00:00:00Z","not_after":"2028-11-01T00:00:00Z"}]}\n' "$public" > "$TEST_ROOT/update-trust.json"
}

reset_state() {
    rm -rf "$FAKE_STATE" "$TEST_ROOT/work"
    mkdir -p "$FAKE_STATE/s3" "$FAKE_STATE/kms" "$FAKE_STATE/releases" "$TEST_ROOT/work"
    : > "$FAKE_STATE/puts.log"
    for alias in "$KMS_ALIAS" "$STRANGER_ALIAS"; do
        openssl ecparam -name prime256v1 -genkey -noout -out "$(key_file "$alias")" 2>/dev/null
    done
    trust_for "$KMS_ALIAS"
}

publish_release() {
    tag=$1
    draft=${2:-false}
    version=${tag#v}
    assets="$FAKE_STATE/releases/$tag/assets"
    mkdir -p "$assets"
    : > "$assets/checksums.txt"
    for arch in amd64 arm64; do
        archive="meltora-runner-update_${version}_linux_${arch}.tar.gz"
        printf 'release archive %s %s\n' "$version" "$arch" > "$assets/$archive"
        printf '%s  %s\n' "$(sha256sum "$assets/$archive" | cut -d' ' -f1)" "$archive" >> "$assets/checksums.txt"
    done
    printf '%s %s' "$(sha256sum "$assets/checksums.txt" | cut -d' ' -f1)" \
        "https://github.com/$REPOSITORY/.github/workflows/release.yml@refs/tags/$tag" > "$assets/checksums.txt.sigstore.json"
    jq -n --arg tag "$tag" --argjson draft "$draft" '{isDraft: $draft, tagName: $tag}' > "$FAKE_STATE/releases/$tag/release.json"
}

run_script() {
    mode=$1
    epoch=$2
    shift 2
    : > "$FAKE_STATE/puts.log"
    set +e
    (
        cd "$TEST_ROOT/work"
        env -i PATH="$FAKE_BIN:/usr/local/bin:/usr/bin:/bin" HOME="$TEST_ROOT" \
            FAKE_STATE="$FAKE_STATE" FAKE_R2_ACCESS_KEY_ID="$R2_ACCESS_KEY_ID" FAKE_R2_SECRET="$R2_SECRET" \
            FAKE_KMS_ACCESS_KEY_ID="$ROLE_ACCESS_KEY_ID" FAKE_KMS_SESSION_TOKEN="$ROLE_SESSION" \
            FAKE_S3_ENDPOINT="$S3_ENDPOINT" FAKE_BUCKET="$BUCKET" FAKE_REPOSITORY="$REPOSITORY" \
            AWS_ACCESS_KEY_ID="$ROLE_ACCESS_KEY_ID" AWS_SECRET_ACCESS_KEY=fake-role-secret AWS_SESSION_TOKEN="$ROLE_SESSION" \
            GITHUB_REPOSITORY="$REPOSITORY" GH_TOKEN=fake-gh-token \
            UPDATE_BUCKET="$BUCKET" UPDATE_PUBLIC_BASE_URL=https://updates.meltora.dev UPDATE_S3_ENDPOINT="$S3_ENDPOINT" \
            UPDATE_S3_ACCESS_KEY_ID="$R2_ACCESS_KEY_ID" UPDATE_S3_SECRET_ACCESS_KEY="$R2_SECRET" \
            UPDATE_KMS_KEY_ID_PRIMARY="${TEST_KMS_KEY:-$KMS_ALIAS}" UPDATE_SIGNING_KEY_ID_PRIMARY=meltora-update-2026 \
            UPDATE_TRUST_FILE="$TEST_ROOT/update-trust.json" UPDATE_MANIFEST_BIN="$MANIFEST_TOOL" \
            PROMOTION_DIR="$TEST_ROOT/work/.promotion" UPDATE_PROMOTION_NOW="$epoch" \
            MIN_RUNNER=0.5.0 MIN_UPDATER=0.5.0 \
            "$@" bash "$PROMOTE" "$mode"
    ) > "$TEST_ROOT/out.log" 2>&1
    status=$?
    set -e
    for secret in "$R2_SECRET" "$ROLE_SESSION" fake-role-secret fake-gh-token; do
        if grep -Fq "$secret" "$TEST_ROOT/out.log"; then fail "$mode printed a secret"; fi
    done
    if [ -f "$FAKE_STATE/aws.log" ] && issues_delete "$FAKE_STATE/aws.log"; then
        fail "$mode sent a delete to the bucket: $(grep -Ei "$DELETE_PATTERN" "$FAKE_STATE/aws.log" | tr '\n' ' ')"
    fi
    return "$status"
}

promote() {
    tag=$1
    epoch=$2
    shift 2
    channel=${TEST_CHANNEL:-production}
    run_script promote "$epoch" RELEASE_TAG="$tag" UPDATE_CHANNEL="$channel" HALT="${TEST_HALT:-false}" "$@"
}

refresh() {
    run_script refresh "$1" UPDATE_CHANNEL="${TEST_CHANNEL:-production}"
}

expect_output() {
    grep -Fq "$1" "$TEST_ROOT/out.log" || fail "expected output: $1"
}

object() {
    printf '%s/s3/%s\n' "$FAKE_STATE" "$1"
}

pointer_field() {
    jq -r .payload "$(object updates/production/manifest.json)" | base64 -d | jq -r "$1"
}

pointer_digest() {
    sha256sum "$(object updates/production/manifest.json)" | cut -d' ' -f1
}

cache_control() {
    jq -r .cache_control "$(object "$1").meta"
}

expect_no_puts() {
    [ ! -s "$FAKE_STATE/puts.log" ] || fail "$1 uploaded $(tr '\n' ' ' < "$FAKE_STATE/puts.log")"
}

verify_pointer() {
    "$MANIFEST_TOOL" verify --trust "$TEST_ROOT/update-trust.json" --channel production \
        --manifest "$(object updates/production/manifest.json)" --now "$1" > "$TEST_ROOT/verify.log" 2>&1 || {
        cat "$TEST_ROOT/verify.log" >&2
        fail "the published pointer does not verify"
    }
}

reset_state
publish_release v0.5.1
FIRST=$((BASE_EPOCH))
promote v0.5.1 "$FIRST" || fail "first publish failed"
for arch in amd64 arm64; do
    key="updates/artifacts/v0.5.1/meltora-runner-update_0.5.1_linux_${arch}.tar.gz"
    [ -f "$(object "$key")" ] || fail "artifact $arch was not uploaded"
    cmp -s "$(object "$key")" "$FAKE_STATE/releases/v0.5.1/assets/meltora-runner-update_0.5.1_linux_${arch}.tar.gz" || fail "artifact $arch differs"
    [ "$(cache_control "$key")" = "public, max-age=31536000, immutable" ] || fail "artifact cache-control is $(cache_control "$key")"
done
[ -f "$(object "updates/production/$FIRST.json")" ] || fail "numbered manifest missing"
[ "$(cache_control "updates/production/$FIRST.json")" = "public, max-age=31536000, immutable" ] || fail "numbered manifest is not immutable"
[ "$(cache_control updates/production/manifest.json)" = "no-store" ] || fail "pointer cache-control is $(cache_control updates/production/manifest.json)"
cmp -s "$(object "updates/production/$FIRST.json")" "$(object updates/production/manifest.json)" || fail "pointer differs from the numbered manifest"
[ "$(pointer_field .sequence)" = "$FIRST" ] || fail "sequence is not the epoch second"
[ "$(pointer_field .version)" = 0.5.1 ] || fail "pointer version"
[ "$(pointer_field .issued_at)" = 2026-12-01T10:00:00Z ] || fail "issued_at $(pointer_field .issued_at)"
[ "$(pointer_field .expires_at)" = 2026-12-03T08:00:00Z ] || fail "expires_at is not issued_at + 46 h"
[ "$(pointer_field .min_runner)" = 0.5.0 ] && [ "$(pointer_field .min_updater)" = 0.5.0 ] || fail "minimum versions"
[ "$(pointer_field '.artifacts[0].url')" = "https://updates.meltora.dev/updates/artifacts/v0.5.1/meltora-runner-update_0.5.1_linux_amd64.tar.gz" ] || fail "artifact URL"
verify_pointer 2026-12-01T10:30:00Z
expect_output "manifest: https://updates.meltora.dev/updates/production/manifest.json"
expect_output "version: 0.5.1"
expect_output "sequence: $FIRST"
expect_output "expires_at: 2026-12-03T08:00:00Z"
grep -q 'verify-blob' "$FAKE_STATE/cosign.log" || fail "cosign was not called"
grep -Fq -- "--certificate-identity https://github.com/$REPOSITORY/.github/workflows/release.yml@refs/tags/v0.5.1" "$FAKE_STATE/cosign.log" || fail "cosign identity"

SECOND=$((BASE_EPOCH + 600))
promote v0.5.1 "$SECOND" || fail "identical retry failed"
if grep -q artifacts "$FAKE_STATE/puts.log"; then fail "identical retry rewrote an immutable artifact"; fi
[ "$(pointer_field .sequence)" = "$SECOND" ] || fail "identical retry did not advance the pointer"
expect_output "already published with identical content"

BEFORE=$(pointer_digest)
promote v0.5.1 "$SECOND" && fail "a sequence equal to the pointer was accepted"
expect_output "does not advance"
expect_no_puts "a non-advancing sequence"
promote v0.5.1 "$((SECOND - 60))" && fail "a sequence below the pointer was accepted"
expect_no_puts "a lower sequence"
[ "$(pointer_digest)" = "$BEFORE" ] || fail "a refused sequence changed the pointer"

publish_release v0.5.2
mkdir -p "$(dirname "$(object updates/artifacts/v0.5.2/meltora-runner-update_0.5.2_linux_amd64.tar.gz)")"
printf 'someone else\n' > "$(object updates/artifacts/v0.5.2/meltora-runner-update_0.5.2_linux_amd64.tar.gz)"
printf '%s\n' '{"cache_control":"x","content_type":"x","metadata":{"sha256":"0000000000000000000000000000000000000000000000000000000000000000"}}' \
    > "$(object updates/artifacts/v0.5.2/meltora-runner-update_0.5.2_linux_amd64.tar.gz).meta"
promote v0.5.2 "$((SECOND + 600))" && fail "a conflicting immutable artifact was overwritten"
expect_output "already contains different content"
[ "$(pointer_digest)" = "$BEFORE" ] || fail "a conflicting retry changed the pointer"

TEST_KMS_KEY=$STRANGER_ALIAS promote v0.5.1 "$((SECOND + 1200))" && fail "an untrusted signature was published"
expect_output "the trust file does not accept"
expect_no_puts "an untrusted signature"
[ "$(pointer_digest)" = "$BEFORE" ] || fail "an untrusted signature changed the pointer"

publish_release v0.5.0
promote v0.5.0 "$((SECOND + 1800))" && fail "a downgrade was accepted without halt"
expect_output "lower than the current version 0.5.1"
expect_no_puts "a downgrade without halt"
TEST_HALT=true promote v0.5.0 "$((SECOND + 1800))" || fail "a halt marker was refused"
[ "$(pointer_field .version)" = 0.5.0 ] || fail "halt did not publish the older version"
expect_output "halt marker"

reset_state
publish_release v0.5.1
promote v0.5.1 "$FIRST" || fail "setup publish failed"
ORIGINAL_ARTIFACTS=$(pointer_field '.artifacts | tojson')
REFRESH=$((FIRST + 12 * 3600))
refresh "$REFRESH" || fail "refresh failed"
[ "$(pointer_field .sequence)" = "$REFRESH" ] || fail "refresh did not advance the sequence"
[ "$(pointer_field .version)" = 0.5.1 ] || fail "refresh changed the version"
[ -n "$ORIGINAL_ARTIFACTS" ] && [ "$(pointer_field '.artifacts | tojson')" = "$ORIGINAL_ARTIFACTS" ] || fail "refresh changed the artifacts"
[ "$(pointer_field .expires_at)" = 2026-12-03T20:00:00Z ] || fail "refresh expiry $(pointer_field .expires_at)"
[ -f "$(object "updates/production/$REFRESH.json")" ] || fail "refresh did not publish a numbered manifest"
if grep -q artifacts "$FAKE_STATE/puts.log"; then fail "refresh uploaded artifacts"; fi
verify_pointer 2026-12-01T22:30:00Z

TEST_CHANNEL=staging refresh "$((REFRESH + 60))" || fail "refresh of a channel with no pointer failed"
expect_output "no staging pointer"
expect_no_puts "a refresh without a pointer"

BEFORE=$(pointer_digest)
cp "$TEST_ROOT/update-trust.json" "$TEST_ROOT/trusted.json"
trust_for "$STRANGER_ALIAS"
refresh "$((REFRESH + 600))" && fail "an untrusted pointer was refreshed"
expect_output "does not verify"
expect_no_puts "an untrusted pointer refresh"
[ "$(pointer_digest)" = "$BEFORE" ] || fail "an untrusted refresh changed the pointer"
cp "$TEST_ROOT/trusted.json" "$TEST_ROOT/update-trust.json"

printf 'tampered\n' > "$(object updates/artifacts/v0.5.1/meltora-runner-update_0.5.1_linux_arm64.tar.gz)"
refresh "$((REFRESH + 1200))" && fail "a changed archive was refreshed"
expect_output "changed"
expect_no_puts "a changed archive refresh"
[ "$(pointer_digest)" = "$BEFORE" ] || fail "a changed archive refresh changed the pointer"

reset_state
publish_release v0.5.1 true
promote v0.5.1 "$FIRST" && fail "a draft release was promoted"
expect_output "must be published"
expect_no_puts "a draft release"

reset_state
publish_release v0.4.4
promote v0.4.4 "$FIRST" && fail "a release below v0.5.0 was promoted"
expect_output "below v0.5.0"

reset_state
publish_release v0.5.1
TEST_CHANNEL=staging promote v0.5.1 "$FIRST" && fail "a production tag was promoted to staging"
expect_output "belongs to the production channel"

reset_state
publish_release v0.5.1
printf 'forged' > "$FAKE_STATE/releases/v0.5.1/assets/checksums.txt.sigstore.json"
promote v0.5.1 "$FIRST" && fail "an unsigned checksum file was accepted"
expect_output "not signed by the release workflow"
expect_no_puts "a cosign failure"

reset_state
publish_release v0.5.1
printf 'swapped\n' > "$FAKE_STATE/releases/v0.5.1/assets/meltora-runner-update_0.5.1_linux_amd64.tar.gz"
promote v0.5.1 "$FIRST" && fail "an archive that does not match the signed checksums was accepted"
expect_output "checksum mismatch"
expect_no_puts "a checksum mismatch"

reset_state
publish_release v0.5.1
promote v0.5.1 "$FIRST" UPDATE_PUBLIC_BASE_URL=https://updates.meltora.dev/path && fail "a base URL with a path was accepted"
expect_output "UPDATE_PUBLIC_BASE_URL"
promote v0.5.1 "$FIRST" UPDATE_S3_ENDPOINT=http://insecure.example && fail "an HTTP S3 endpoint was accepted"
expect_output "UPDATE_S3_ENDPOINT"
promote v0.5.1 "$FIRST" MIN_RUNNER=latest && fail "an invalid min_runner was accepted"
expect_output "min_runner must be a semantic version"
run_script bogus "$FIRST" && fail "an unknown mode was accepted"
expect_output "usage: promote-update.sh promote|refresh"

echo "promote update tests passed"
