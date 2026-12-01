#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
CHECK="$SCRIPT_DIR/check-legacy-names.sh"
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT HUP INT TERM
FIXTURE="$WORK/repo"
OUT="$WORK/out"

fail() {
    printf 'legacy name check test failed: %s\n' "$*" >&2
    exit 1
}

put() {
    mkdir -p "$FIXTURE/$(dirname "$1")"
    printf '%s\n' "$2" > "$FIXTURE/$1"
    git -C "$FIXTURE" add -- "$1"
}

reset_fixture() {
    rm -rf "$FIXTURE"
    mkdir -p "$FIXTURE"
    git -C "$FIXTURE" init -q
    put internal/daemon/job.go '			MCPBinary:       "/usr/local/bin/our-runner",'
    put packaging/systemd/meltora-runner.service 'Alias=our-runner.service'
    put cmd/meltora-runner/main.go 'fmt.Println("run meltora-runner enroll first")'
    put docs/development/history.md 'our-runner was the old name'
}

run_check() {
    LEGACY_NAMES_ROOT=$FIXTURE sh "$CHECK" > "$OUT" 2>&1
}

expect_pass() {
    run_check || fail "$1: expected pass, got: $(cat "$OUT")"
}

expect_fail() {
    if run_check; then
        fail "$1: expected the check to fail"
    fi
    grep -Fq "$2" "$OUT" || fail "$1: expected '$2' in: $(cat "$OUT")"
}

reset_fixture
expect_pass "allowlisted occurrences and out-of-scope history"

reset_fixture
put cmd/meltora-runner/hint.go 'return "run our-runner enroll first"'
expect_fail "a new operator-visible occurrence" 'cmd/meltora-runner/hint.go:1:return "run our-runner enroll first"'
grep -Fq 'scripts/check-legacy-names.sh' "$OUT" || fail "the failure does not say where the allowlist lives"

reset_fixture
put internal/daemon/job.go '			MCPBinary:       "/usr/local/bin/our-runner", Hint: "our-runner start",'
expect_fail "a second occurrence on an allowlisted line" 'internal/daemon/job.go:1:'

reset_fixture
put internal/daemon/other.go 'const binary = "/usr/local/bin/our-runner"'
expect_fail "an allowlisted pattern in another file" 'internal/daemon/other.go:1:'

reset_fixture
put README.md 'Install our-runner with the script.'
expect_fail "the README is in scope" 'README.md:1:'

reset_fixture
put .github/workflows/release.yml 'name: our-runner release'
expect_fail "workflows are in scope" '.github/workflows/release.yml:1:'

reset_fixture
put packaging/updater.yaml.tmpl 'manifest_url: https://updates.ourplatform.com/updates/stable/manifest.json'
expect_fail "the legacy update origin in shipped packaging" 'packaging/updater.yaml.tmpl:1:manifest_url: https://updates.ourplatform.com'
grep -Fq 'placeholder update origin' "$OUT" || fail "the update origin failure does not say what is wrong"

reset_fixture
put config.example.yaml '  - https://updates.ourplatform.com'
expect_fail "the legacy update origin in the example config" 'config.example.yaml:1:'

reset_fixture
put packaging/tests/prepare_release_test.sh 'refuse https://updates.ourplatform.com'
put internal/updaterconfig/config_test.go 'c.AllowedOrigins = []string{"https://updates.ourplatform.com"}'
expect_pass "tests may name the legacy update origin they refuse"

reset_fixture
printf '%s\n' 'our-runner' > "$FIXTURE/cmd/untracked.go"
expect_pass "untracked files are ignored"

LEGACY_NAMES_ROOT=$FIXTURE sh "$CHECK" --help > "$OUT" 2>&1 || fail "--help failed: $(cat "$OUT")"
grep -Fq 'internal/daemon/job.go:/usr/local/bin/our-runner' "$OUT" || fail "--help does not list the allowlist entries"
grep -Fq 'older pinned job images' "$OUT" || fail "--help does not give the reason for an entry"
grep -Fq 'packaging/systemd/meltora-runner.service:Alias=our-runner.service' "$OUT" || fail "--help does not list the unit alias entry"

if sh "$CHECK" --unknown > "$OUT" 2>&1; then
    fail "an unknown argument was accepted"
fi
grep -Fq 'usage:' "$OUT" || fail "an unknown argument did not print usage"

printf 'legacy name check tests passed\n'
