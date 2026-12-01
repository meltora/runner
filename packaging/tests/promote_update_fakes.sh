#!/bin/sh
set -eu

write_promote_fakes() {
    fake_bin=$1
    mkdir -p "$fake_bin"

    cat > "$fake_bin/aws" <<'FAKE_AWS'
#!/bin/sh
set -eu
printf '%s\n' "$*" >> "$FAKE_STATE/aws.log"
service=$1
operation=$2
shift 2
bucket= key= body= outfile= if_none_match= if_match= cache_control= content_type= metadata= endpoint=
key_id= message= signature= message_type= algorithm= query= output=
while [ "$#" -gt 0 ]; do
    case "$1" in
        --bucket) bucket=$2; shift 2 ;;
        --key) key=$2; shift 2 ;;
        --body) body=$2; shift 2 ;;
        --if-none-match) if_none_match=$2; shift 2 ;;
        --if-match) if_match=$2; shift 2 ;;
        --cache-control) cache_control=$2; shift 2 ;;
        --content-type) content_type=$2; shift 2 ;;
        --metadata) metadata=$2; shift 2 ;;
        --endpoint-url) endpoint=$2; shift 2 ;;
        --key-id) key_id=$2; shift 2 ;;
        --message) message=${2#fileb://}; shift 2 ;;
        --signature) signature=${2#fileb://}; shift 2 ;;
        --message-type) message_type=$2; shift 2 ;;
        --signing-algorithm) algorithm=$2; shift 2 ;;
        --query) query=$2; shift 2 ;;
        --output) output=$2; shift 2 ;;
        --*) echo "fake aws: unsupported option $1" >&2; exit 252 ;;
        *) outfile=$1; shift ;;
    esac
done

case "$service" in
    s3api)
        [ "${AWS_ACCESS_KEY_ID:-}" = "$FAKE_R2_ACCESS_KEY_ID" ] || { echo "fake aws: s3api called without the R2 access key" >&2; exit 253; }
        [ "${AWS_SECRET_ACCESS_KEY:-}" = "$FAKE_R2_SECRET" ] || { echo "fake aws: s3api called without the R2 secret" >&2; exit 253; }
        [ -z "${AWS_SESSION_TOKEN:-}" ] || { echo "fake aws: s3api called with the KMS session token" >&2; exit 253; }
        [ "$endpoint" = "$FAKE_S3_ENDPOINT" ] || { echo "fake aws: s3api called without the R2 endpoint" >&2; exit 253; }
        [ "$bucket" = "$FAKE_BUCKET" ] || { echo "fake aws: unexpected bucket $bucket" >&2; exit 253; }
        store="$FAKE_STATE/s3/$key"
        describe() {
            etag=$(md5sum < "$store" | cut -c1-32)
            size=$(wc -c < "$store" | tr -d ' ')
            jq -n --arg etag "\"$etag\"" --argjson size "$size" --slurpfile meta "$store.meta" \
                '{ETag: $etag, ContentLength: $size, CacheControl: $meta[0].cache_control, ContentType: $meta[0].content_type, Metadata: $meta[0].metadata}'
        }
        case "$operation" in
            head-object)
                [ -f "$store" ] || { echo "An error occurred (404) when calling the HeadObject operation: Not Found" >&2; exit 254; }
                describe
                ;;
            get-object)
                [ -f "$store" ] || { echo "An error occurred (NoSuchKey) when calling the GetObject operation: The specified key does not exist." >&2; exit 254; }
                cp "$store" "$outfile"
                describe
                ;;
            put-object)
                if [ -n "$if_none_match" ] && [ -f "$store" ]; then
                    echo "An error occurred (PreconditionFailed) when calling the PutObject operation: At least one of the pre-conditions you specified did not hold" >&2
                    exit 254
                fi
                if [ -n "$if_match" ]; then
                    current=
                    [ ! -f "$store" ] || current="\"$(md5sum < "$store" | cut -c1-32)\""
                    [ "$current" = "$if_match" ] || {
                        echo "An error occurred (PreconditionFailed) when calling the PutObject operation: At least one of the pre-conditions you specified did not hold" >&2
                        exit 254
                    }
                fi
                mkdir -p "$(dirname "$store")"
                cp "$body" "$store"
                meta_json='{}'
                if [ -n "$metadata" ]; then
                    meta_json=$(jq -n --arg v "${metadata#sha256=}" '{sha256: $v}')
                fi
                jq -n --arg cc "$cache_control" --arg ct "$content_type" --argjson m "$meta_json" \
                    '{cache_control: $cc, content_type: $ct, metadata: $m}' > "$store.meta"
                printf 'put %s\n' "$key" >> "$FAKE_STATE/puts.log"
                jq -n --arg etag "\"$(md5sum < "$store" | cut -c1-32)\"" '{ETag: $etag}'
                ;;
            delete-object)
                printf 'delete %s\n' "$key" >> "$FAKE_STATE/deletes.log"
                rm -f "$store" "$store.meta"
                ;;
            *) echo "fake aws: unsupported s3api operation $operation" >&2; exit 252 ;;
        esac
        ;;
    kms)
        [ "${AWS_ACCESS_KEY_ID:-}" = "$FAKE_KMS_ACCESS_KEY_ID" ] || { echo "fake aws: kms called without the role credentials" >&2; exit 253; }
        [ "${AWS_SESSION_TOKEN:-}" = "$FAKE_KMS_SESSION_TOKEN" ] || { echo "fake aws: kms called without the role session" >&2; exit 253; }
        [ "$message_type" = DIGEST ] && [ "$algorithm" = ECDSA_SHA_256 ] || { echo "fake aws: kms requires DIGEST and ECDSA_SHA_256" >&2; exit 253; }
        [ "$(wc -c < "$message" | tr -d ' ')" -eq 32 ] || { echo "fake aws: kms digest must be 32 bytes" >&2; exit 253; }
        pem="$FAKE_STATE/kms/$(printf '%s' "$key_id" | tr '/:' '__').pem"
        [ -f "$pem" ] || { echo "An error occurred (NotFoundException) when calling the $operation operation: key $key_id" >&2; exit 254; }
        case "$operation" in
            sign)
                [ "$output" = json ] || { echo "fake aws: kms sign requires --output json" >&2; exit 252; }
                sig=$(openssl pkeyutl -sign -inkey "$pem" -in "$message" | base64 | tr -d '\n')
                jq -n --arg s "$sig" --arg k "$key_id" '{KeyId: $k, Signature: $s, SigningAlgorithm: "ECDSA_SHA_256"}'
                ;;
            verify)
                [ "$query" = SignatureValid ] && [ "$output" = text ] || { echo "fake aws: kms verify needs --query SignatureValid --output text" >&2; exit 252; }
                if openssl pkeyutl -verify -inkey "$pem" -in "$message" -sigfile "$signature" >/dev/null 2>&1; then
                    echo True
                else
                    echo "An error occurred (KMSInvalidSignatureException) when calling the Verify operation" >&2
                    exit 254
                fi
                ;;
            *) echo "fake aws: unsupported kms operation $operation" >&2; exit 252 ;;
        esac
        ;;
    *) echo "fake aws: unsupported service $service" >&2; exit 252 ;;
esac
FAKE_AWS

    cat > "$fake_bin/gh" <<'FAKE_GH'
#!/bin/sh
set -eu
printf '%s\n' "$*" >> "$FAKE_STATE/gh.log"
[ "$1 $2" = "release view" ] || [ "$1 $2" = "release download" ] || { echo "fake gh: unsupported $*" >&2; exit 2; }
operation=$2
tag=$3
shift 3
dir= pattern= repo=
while [ "$#" -gt 0 ]; do
    case "$1" in
        --repo) repo=$2; shift 2 ;;
        --dir) dir=$2; shift 2 ;;
        --pattern) pattern=$2; shift 2 ;;
        --json) shift 2 ;;
        *) echo "fake gh: unsupported option $1" >&2; exit 2 ;;
    esac
done
[ "$repo" = "$FAKE_REPOSITORY" ] || { echo "fake gh: unexpected repository $repo" >&2; exit 2; }
release="$FAKE_STATE/releases/$tag"
[ -f "$release/release.json" ] || { echo "release not found" >&2; exit 1; }
case "$operation" in
    view) cat "$release/release.json" ;;
    download)
        [ -f "$release/assets/$pattern" ] || { echo "no assets match the file pattern" >&2; exit 1; }
        mkdir -p "$dir"
        cp "$release/assets/$pattern" "$dir/$pattern"
        ;;
esac
FAKE_GH

    cat > "$fake_bin/cosign" <<'FAKE_COSIGN'
#!/bin/sh
set -eu
printf '%s\n' "$*" >> "$FAKE_STATE/cosign.log"
[ "$1" = verify-blob ] || { echo "fake cosign: unsupported $1" >&2; exit 2; }
shift
bundle= identity= issuer= blob=
while [ "$#" -gt 0 ]; do
    case "$1" in
        --bundle) bundle=$2; shift 2 ;;
        --certificate-identity) identity=$2; shift 2 ;;
        --certificate-oidc-issuer) issuer=$2; shift 2 ;;
        --*) echo "fake cosign: unsupported option $1" >&2; exit 2 ;;
        *) blob=$1; shift ;;
    esac
done
[ "$issuer" = https://token.actions.githubusercontent.com ] || { echo "fake cosign: wrong issuer" >&2; exit 1; }
expected=$(printf '%s %s' "$(sha256sum "$blob" | cut -d' ' -f1)" "$identity")
[ "$(cat "$bundle")" = "$expected" ] || { echo "Error: none of the expected identities matched what was in the certificate" >&2; exit 1; }
echo "Verified OK" >&2
FAKE_COSIGN

    chmod 0755 "$fake_bin/aws" "$fake_bin/gh" "$fake_bin/cosign"
}
