#!/usr/bin/env bash
set -euo pipefail
shopt -s inherit_errexit
umask 077

readonly IMMUTABLE_CACHE='public, max-age=31536000, immutable'
readonly POINTER_CACHE='no-store'
readonly LIFETIME_SECONDS=$((46 * 3600))
readonly SEMVER='^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'
readonly COSIGN_ISSUER='https://token.actions.githubusercontent.com'

die() {
    printf 'promote-update: %s\n' "$*" >&2
    exit 1
}

require() {
    local name
    for name in "$@"; do
        [[ -n "${!name:-}" ]] || die "$name is required"
    done
}

iso() {
    date -u -d "@$1" +%Y-%m-%dT%H:%M:%SZ
}

version_lt() {
    [[ "$1" != "$2" && "$(printf '%s\n%s\n' "$1" "$2" | sort -V | head -n 1)" == "$1" ]]
}

tag_channel() {
    if [[ "$1" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        echo production
    elif [[ "$1" =~ ^v[0-9]+\.[0-9]+\.[0-9]+-staging\.[0-9]+$ ]]; then
        echo staging
    elif [[ "$1" =~ ^v[0-9]+\.[0-9]+\.[0-9]+-develop\.[0-9]+$ ]]; then
        echo develop
    else
        return 1
    fi
}

archive_name() {
    printf 'meltora-runner-update_%s_linux_%s.tar.gz\n' "$1" "$2"
}

s3() {
    env -u AWS_SESSION_TOKEN -u AWS_PROFILE \
        AWS_ACCESS_KEY_ID="$UPDATE_S3_ACCESS_KEY_ID" \
        AWS_SECRET_ACCESS_KEY="$UPDATE_S3_SECRET_ACCESS_KEY" \
        AWS_REGION=auto AWS_DEFAULT_REGION=auto \
        AWS_REQUEST_CHECKSUM_CALCULATION=when_required \
        AWS_RESPONSE_CHECKSUM_VALIDATION=when_required \
        aws s3api "$@" --bucket "$UPDATE_BUCKET" --endpoint-url "$UPDATE_S3_ENDPOINT"
}

fetch_object() {
    local key=$1 out=$2 meta=$3 err="$WORK/fetch.err"
    if s3 get-object --key "$key" "$out" > "$meta" 2> "$err"; then
        return 0
    fi
    if grep -Eq 'NoSuchKey|Not Found|404' "$err"; then
        return 1
    fi
    cat "$err" >&2
    die "could not read $key"
}

validate_common() {
    require UPDATE_CHANNEL UPDATE_BUCKET UPDATE_PUBLIC_BASE_URL UPDATE_S3_ENDPOINT \
        UPDATE_S3_ACCESS_KEY_ID UPDATE_S3_SECRET_ACCESS_KEY \
        UPDATE_KMS_KEY_ID_PRIMARY UPDATE_SIGNING_KEY_ID_PRIMARY
    case "$UPDATE_CHANNEL" in
        production | staging | develop) ;;
        *) die "channel must be production, staging or develop" ;;
    esac
    [[ "$UPDATE_PUBLIC_BASE_URL" =~ ^https://[A-Za-z0-9.-]+(:[0-9]+)?/?$ ]] ||
        die "UPDATE_PUBLIC_BASE_URL must be a credential-free HTTPS origin without a path"
    [[ "$UPDATE_S3_ENDPOINT" =~ ^https://[A-Za-z0-9.-]+(:[0-9]+)?/?$ ]] ||
        die "UPDATE_S3_ENDPOINT must be an HTTPS origin without a path"
    [[ "$UPDATE_BUCKET" =~ ^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$ ]] || die "UPDATE_BUCKET is not a valid bucket name"
    if [[ -n "${UPDATE_KMS_KEY_ID_SECONDARY:-}" || -n "${UPDATE_SIGNING_KEY_ID_SECONDARY:-}" ]]; then
        [[ -n "${UPDATE_KMS_KEY_ID_SECONDARY:-}" && -n "${UPDATE_SIGNING_KEY_ID_SECONDARY:-}" ]] ||
            die "the secondary KMS key and signing key id must be configured together"
    fi
    BASE_URL=${UPDATE_PUBLIC_BASE_URL%/}
    TRUST_FILE=${UPDATE_TRUST_FILE:-packaging/update-trust.json}
    MANIFEST_BIN=${UPDATE_MANIFEST_BIN:-update-manifest}
    [[ -f "$TRUST_FILE" ]] || die "trust file $TRUST_FILE is missing"
    NOW=${UPDATE_PROMOTION_NOW:-$(date -u +%s)}
    [[ "$NOW" =~ ^[1-9][0-9]{0,14}$ ]] || die "UPDATE_PROMOTION_NOW must be an epoch second"
    POINTER_KEY="updates/$UPDATE_CHANNEL/manifest.json"
    WORK=${PROMOTION_DIR:-.promotion}
    [[ -n "$WORK" && "$WORK" != / ]] || die "PROMOTION_DIR is invalid"
    rm -rf "$WORK"
    mkdir -p "$WORK/release"
    WORK=$(cd "$WORK" && pwd)
}

read_pointer() {
    POINTER_ETAG=
    POINTER_SEQUENCE=0
    POINTER_VERSION=
    if ! fetch_object "$POINTER_KEY" "$WORK/current.json" "$WORK/current.meta"; then
        return 1
    fi
    POINTER_ETAG=$(jq -er .ETag "$WORK/current.meta") || die "the current pointer has no ETag"
    jq -er .payload "$WORK/current.json" | base64 -d > "$WORK/current-payload.json" 2>/dev/null ||
        die "the current $UPDATE_CHANNEL pointer cannot be decoded"
    POINTER_SEQUENCE=$(jq -er .sequence "$WORK/current-payload.json") || die "the current pointer has no sequence"
    POINTER_VERSION=$(jq -er .version "$WORK/current-payload.json") || die "the current pointer has no version"
    [[ "$POINTER_SEQUENCE" =~ ^[1-9][0-9]*$ ]] || die "the current pointer sequence is invalid"
    return 0
}

require_advancing_sequence() {
    ((NOW > POINTER_SEQUENCE)) ||
        die "sequence $NOW does not advance the current $UPDATE_CHANNEL sequence $POINTER_SEQUENCE"
}

write_artifacts_json() {
    local version=$1 root=$2 arch name digest
    for arch in amd64 arm64; do
        name=$(archive_name "$version" "$arch")
        digest=$(sha256sum "$root/$name" | cut -d' ' -f1)
        jq -n --arg name "$name" --arg path "$root/$name" --arg arch "$arch" --arg checksum "sha256:$digest" \
            '{name: $name, path: $path, type: "Archive", goos: "linux", goarch: $arch,
              extra: {Format: "tar.gz", ID: "linux-update", Checksum: $checksum}}'
    done | jq -s . > "$WORK/artifacts.json"
}

generate_payload() {
    local tag=$1 version=$2 root=$3 runner_floor=$4 updater_floor=$5
    write_artifacts_json "$version" "$root"
    ISSUED_AT=$(iso "$NOW")
    EXPIRES_AT=$(iso "$((NOW + LIFETIME_SECONDS))")
    "$MANIFEST_BIN" generate \
        --artifacts "$WORK/artifacts.json" \
        --dist "$root" \
        --base-url "$BASE_URL/updates/artifacts/$tag" \
        --channel "$UPDATE_CHANNEL" \
        --sequence "$NOW" \
        --release-id "$tag-$UPDATE_CHANNEL-$NOW" \
        --version "$version" \
        --issued-at "$ISSUED_AT" \
        --expires-at "$EXPIRES_AT" \
        --min-runner "$runner_floor" \
        --min-updater "$updater_floor" \
        --payload-out "$WORK/payload.json" \
        --digest-out "$WORK/digest.bin" > /dev/null
}

kms_sign() {
    local key=$1 prefix=$2
    aws kms sign --key-id "$key" --message "fileb://$WORK/digest.bin" \
        --message-type DIGEST --signing-algorithm ECDSA_SHA_256 --output json > "$WORK/$prefix.json" ||
        die "KMS could not sign with the $prefix key"
    jq -er .Signature "$WORK/$prefix.json" > "$WORK/$prefix.b64" || die "KMS returned no $prefix signature"
    base64 -d "$WORK/$prefix.b64" > "$WORK/$prefix.der"
    [[ "$(aws kms verify --key-id "$key" --message "fileb://$WORK/digest.bin" \
        --message-type DIGEST --signing-algorithm ECDSA_SHA_256 \
        --signature "fileb://$WORK/$prefix.der" --query SignatureValid --output text)" == True ]] ||
        die "KMS did not confirm the $prefix signature"
}

sign_and_verify() {
    local args=(--payload "$WORK/payload.json" --output "$WORK/manifest.json")
    kms_sign "$UPDATE_KMS_KEY_ID_PRIMARY" primary
    args+=(--signature "$UPDATE_SIGNING_KEY_ID_PRIMARY=$WORK/primary.b64")
    if [[ -n "${UPDATE_KMS_KEY_ID_SECONDARY:-}" ]]; then
        kms_sign "$UPDATE_KMS_KEY_ID_SECONDARY" secondary
        args+=(--signature "$UPDATE_SIGNING_KEY_ID_SECONDARY=$WORK/secondary.b64")
    fi
    "$MANIFEST_BIN" assemble "${args[@]}" > /dev/null
    if ! "$MANIFEST_BIN" verify --trust "$TRUST_FILE" --channel "$UPDATE_CHANNEL" \
        --manifest "$WORK/manifest.json" --now "$(iso "$NOW")" > "$WORK/verify.out" 2> "$WORK/verify.err"; then
        cat "$WORK/verify.err" >&2
        die "the trust file does not accept the signed manifest; nothing was uploaded"
    fi
}

immutable_state() {
    local key=$1 file=$2
    IMMUTABLE_STATE=absent
    if fetch_object "$key" "$WORK/existing" "$WORK/existing.meta"; then
        IMMUTABLE_STATE=conflict
        if cmp -s "$WORK/existing" "$file"; then
            IMMUTABLE_STATE=identical
        fi
    fi
}

put_immutable() {
    local key=$1 file=$2 content_type=$3 digest
    digest=$(sha256sum "$file" | cut -d' ' -f1)
    if s3 put-object --key "$key" --body "$file" --content-type "$content_type" \
        --cache-control "$IMMUTABLE_CACHE" --metadata "sha256=$digest" --if-none-match '*' > /dev/null 2> "$WORK/put.err"; then
        return 0
    fi
    immutable_state "$key" "$file"
    [[ "$IMMUTABLE_STATE" == identical ]] || {
        cat "$WORK/put.err" >&2
        die "$key already contains different content"
    }
}

publish_manifest() {
    local numbered="updates/$UPDATE_CHANNEL/$NOW.json" args
    immutable_state "$numbered" "$WORK/manifest.json"
    case "$IMMUTABLE_STATE" in
        conflict) die "$numbered already contains different content" ;;
        absent) put_immutable "$numbered" "$WORK/manifest.json" application/json ;;
        identical) ;;
    esac
    args=(--key "$POINTER_KEY" --body "$WORK/manifest.json" --content-type application/json --cache-control "$POINTER_CACHE")
    if [[ -n "$POINTER_ETAG" ]]; then
        args+=(--if-match "$POINTER_ETAG")
    else
        args+=(--if-none-match '*')
    fi
    s3 put-object "${args[@]}" > /dev/null ||
        die "the $UPDATE_CHANNEL pointer changed during publication; nothing was advanced"
}

print_summary() {
    printf 'manifest: %s/%s\n' "$BASE_URL" "$POINTER_KEY"
    printf 'numbered_manifest: %s/updates/%s/%s.json\n' "$BASE_URL" "$UPDATE_CHANNEL" "$NOW"
    printf 'version: %s\nsequence: %s\nissued_at: %s\nexpires_at: %s\n' "$1" "$NOW" "$ISSUED_AT" "$EXPIRES_AT"
}

download_release() {
    local tag=$1 version=$2 release_json asset arch name expected actual
    require GITHUB_REPOSITORY
    release_json=$(gh release view "$tag" --repo "$GITHUB_REPOSITORY" --json isDraft,tagName) ||
        die "release $tag was not found"
    [[ "$(jq -r .tagName <<< "$release_json")" == "$tag" ]] || die "release $tag reports a different tag"
    [[ "$(jq -r .isDraft <<< "$release_json")" == false ]] || die "release $tag must be published before promotion"
    for asset in checksums.txt checksums.txt.sigstore.json "$(archive_name "$version" amd64)" "$(archive_name "$version" arm64)"; do
        gh release download "$tag" --repo "$GITHUB_REPOSITORY" --dir "$WORK/release" --pattern "$asset" ||
            die "release $tag has no asset $asset"
    done
    cosign verify-blob \
        --bundle "$WORK/release/checksums.txt.sigstore.json" \
        --certificate-identity "https://github.com/$GITHUB_REPOSITORY/.github/workflows/release.yml@refs/tags/$tag" \
        --certificate-oidc-issuer "$COSIGN_ISSUER" \
        "$WORK/release/checksums.txt" || die "checksums.txt is not signed by the release workflow for $tag"
    for arch in amd64 arm64; do
        name=$(archive_name "$version" "$arch")
        expected=$(awk -v file="$name" '$2 == file || $2 == "*" file {print $1}' "$WORK/release/checksums.txt")
        [[ "$expected" =~ ^[0-9a-f]{64}$ ]] || die "signed checksums contain no unique SHA-256 for $name"
        actual=$(sha256sum "$WORK/release/$name" | cut -d' ' -f1)
        [[ "$actual" == "$expected" ]] || die "release checksum mismatch for $name"
    done
}

promote() {
    require RELEASE_TAG MIN_RUNNER MIN_UPDATER
    local tag=$RELEASE_TAG halt=${HALT:-false} version core channel arch name key states=()
    [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ && ${#tag} -le 64 ]] ||
        die "release_tag must be a v-prefixed semantic version"
    channel=$(tag_channel "$tag") || die "release_tag $tag is not vX.Y.Z, vX.Y.Z-staging.N or vX.Y.Z-develop.N"
    [[ "$channel" == "$UPDATE_CHANNEL" ]] || die "release_tag $tag belongs to the $channel channel, not $UPDATE_CHANNEL"
    version=${tag#v}
    core=${version%%-*}
    version_lt "$core" 0.5.0 && die "release_tag $tag is below v0.5.0"
    [[ "$MIN_RUNNER" =~ $SEMVER && ${#MIN_RUNNER} -le 64 ]] || die "min_runner must be a semantic version"
    [[ "$MIN_UPDATER" =~ $SEMVER && ${#MIN_UPDATER} -le 64 ]] || die "min_updater must be a semantic version"
    [[ "$halt" == true || "$halt" == false ]] || die "halt must be true or false"

    download_release "$tag" "$version"

    if read_pointer; then
        require_advancing_sequence
        if version_lt "$version" "$POINTER_VERSION"; then
            [[ "$halt" == true ]] ||
                die "version $version is lower than the current version $POINTER_VERSION; set halt to publish a halt marker"
            echo "publishing halt marker: $UPDATE_CHANNEL goes back from $POINTER_VERSION to $version"
        fi
    fi

    generate_payload "$tag" "$version" "$WORK/release" "$MIN_RUNNER" "$MIN_UPDATER"
    sign_and_verify

    for arch in amd64 arm64; do
        name=$(archive_name "$version" "$arch")
        key="updates/artifacts/$tag/$name"
        immutable_state "$key" "$WORK/release/$name"
        states+=("$IMMUTABLE_STATE")
        [[ "$IMMUTABLE_STATE" != conflict ]] || die "$key already contains different content; nothing was uploaded"
    done
    for arch in amd64 arm64; do
        name=$(archive_name "$version" "$arch")
        key="updates/artifacts/$tag/$name"
        if [[ "${states[0]}" == identical ]]; then
            echo "$key is already published with identical content"
        else
            put_immutable "$key" "$WORK/release/$name" application/gzip
        fi
        states=("${states[@]:1}")
    done
    publish_manifest
    print_summary "$version"
}

refresh() {
    local version tag runner_floor updater_floor arch name key url size digest
    if ! read_pointer; then
        echo "no $UPDATE_CHANNEL pointer to refresh"
        return 0
    fi
    if ! "$MANIFEST_BIN" verify --trust "$TRUST_FILE" --channel "$UPDATE_CHANNEL" \
        --manifest "$WORK/current.json" --now "$(iso "$NOW")" > /dev/null 2> "$WORK/verify.err"; then
        cat "$WORK/verify.err" >&2
        die "the current $UPDATE_CHANNEL pointer does not verify against the trust file; it was left unchanged"
    fi
    require_advancing_sequence
    version=$POINTER_VERSION
    tag="v$version"
    runner_floor=$(jq -er .min_runner "$WORK/current-payload.json")
    updater_floor=$(jq -er .min_updater "$WORK/current-payload.json")
    [[ "$(jq -r '.artifacts | length' "$WORK/current-payload.json")" == 2 ]] ||
        die "the current pointer must list exactly two artifacts"
    for arch in amd64 arm64; do
        name=$(archive_name "$version" "$arch")
        key="updates/artifacts/$tag/$name"
        url=$(jq -er --arg arch "$arch" '.artifacts[] | select(.os == "linux" and .arch == $arch) | .url' "$WORK/current-payload.json") ||
            die "the current pointer has no linux/$arch artifact"
        [[ "$url" == "$BASE_URL/$key" ]] || die "linux/$arch artifact URL $url is not under $BASE_URL/updates/artifacts/$tag"
        digest=$(jq -er --arg arch "$arch" '.artifacts[] | select(.arch == $arch) | .sha256' "$WORK/current-payload.json")
        size=$(jq -er --arg arch "$arch" '.artifacts[] | select(.arch == $arch) | .size' "$WORK/current-payload.json")
        fetch_object "$key" "$WORK/release/$name" "$WORK/artifact.meta" || die "$key is missing from the bucket"
        [[ "$(sha256sum "$WORK/release/$name" | cut -d' ' -f1)" == "$digest" && "$(stat -c %s "$WORK/release/$name")" == "$size" ]] ||
            die "$key changed since it was published; the pointer was left unchanged"
    done

    generate_payload "$tag" "$version" "$WORK/release" "$runner_floor" "$updater_floor"
    sign_and_verify
    [[ "$(jq -cS '[.version, .artifacts]' "$WORK/payload.json")" == "$(jq -cS '[.version, .artifacts]' "$WORK/current-payload.json")" ]] ||
        die "the refreshed manifest would change the version or artifacts"
    publish_manifest
    echo "refreshed $UPDATE_CHANNEL"
    print_summary "$version"
}

main() {
    [[ $# -eq 1 ]] || die "usage: promote-update.sh promote|refresh"
    case "$1" in
        promote | refresh) ;;
        *) die "usage: promote-update.sh promote|refresh" ;;
    esac
    validate_common
    "$1"
}

main "$@"
