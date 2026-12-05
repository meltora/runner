#!/bin/sh
set -eu

ROOT=${LEGACY_NAMES_ROOT:-$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)}
LEGACY=our-runner
SCOPE='cmd internal packaging README.md docs/TESTING.md config.example.yaml .goreleaser.yml .github'

reasons() {
    cat <<'EOF'
in-image in-image path that older pinned job images provide; renamed later with dual-read (REQ-08)
container container name prefix or in-container identifier that running jobs and egress rules match (REQ-08)
egress default egress policy verifier socket shared with the host lease agent (REQ-08)
protocol signed or hashed protocol domain or schema that older runners, manifests and the app verify (REQ-08)
package internal npm package name of the job image tools, never shown to operators (REQ-08)
compat-command legacy command name accepted with a deprecation warning until 0.6.0 (REQ-05)
compat-state legacy state directory fallback until 0.6.0 (REQ-06)
compat-unit systemd alias that keeps our-runner.service working until 0.6.0 (REQ-05)
compat-install installer code that detects, adopts or rolls back a legacy our-runner host (REQ-12 to REQ-17)
compat-test test that builds a legacy fixture or asserts that the legacy name is handled or absent
compat-docs operator upgrade path from a legacy our-runner host, which the installer error messages point to (REQ-19)
fixture test fixture value (an operator-chosen image, network or path, or rejected input), not a runner name an operator sees
EOF
}

allowlist() {
    cat <<'EOF'
in-image internal/daemon/job.go:/usr/local/bin/our-runner
in-image internal/isolation/isolation.go:/usr/local/lib/our-runner/unprivileged-bwrap
in-image internal/isolation/login_exchange.go:/opt/our-runner-helper/our-runner
in-image internal/isolation/runner_helper_test.go:/opt/our-runner-helper/our-runner
in-image packaging/job-image/Dockerfile:/usr/local/lib/our-runner/unprivileged-bwrap
in-image packaging/job-image/Dockerfile:/usr/local/bin/our-runner
in-image internal/provider/cli_options_test.go:/usr/local/bin/our-runner
in-image internal/provider/hooks_test.go:/usr/local/bin/our-runner
in-image internal/provider/plan_permissions_test.go:/usr/local/bin/our-runner
in-image internal/provider/provider_test.go:/usr/local/bin/our-runner
in-image internal/provider/testdata/baseline-claude-build.golden.json:/usr/local/bin/our-runner
in-image internal/provider/testdata/baseline-claude-build-hardened.golden.json:/usr/local/bin/our-runner
in-image internal/provider/testdata/baseline-codex-build.golden.json:/usr/local/bin/our-runner
in-image internal/provider/testdata/baseline-codex-build-hardened.golden.json:/usr/local/bin/our-runner
in-image internal/provider/testdata/baseline-codex-plan.golden.json:/usr/local/bin/our-runner
in-image internal/provider/testdata/baseline-codex-plan-hardened.golden.json:/usr/local/bin/our-runner
in-image internal/provider/testdata/baseline-opencode-build.golden.json:/usr/local/bin/our-runner
in-image internal/provider/testdata/baseline-opencode-build-hardened.golden.json:/usr/local/bin/our-runner
in-image internal/provider/testdata/baseline-opencode-plan.golden.json:/usr/local/bin/our-runner
in-image internal/provider/testdata/baseline-opencode-plan-hardened.golden.json:/usr/local/bin/our-runner
in-image internal/isolation/claude_weaker_sandbox_integration_test.go:/usr/local/bin/our-runner
in-image internal/isolation/opencode_stdin_prompt_integration_test.go:/usr/local/bin/our-runner
in-image internal/previewhost/docker_real_claude_reach_test.go:/usr/local/bin/our-runner
in-image internal/repo/credential_read_test.go:/usr/local/bin/our-runner
in-image internal/daemon/claude_sandbox_mode_test.go:/usr/local/lib/our-runner/unprivileged-bwrap
in-image internal/isolation/unprivileged_bubblewrap_test.go:/usr/local/lib/our-runner/unprivileged-bwrap
in-image internal/isolation/login_exchange_test.go:/opt/our-runner-helper/our-runner
in-image internal/isolation/login_refresh_test.go:/opt/our-runner-helper/our-runner
container internal/isolation/container.go:our-runner-
container internal/isolation/container_test.go:our-runner-
container internal/isolation/isolation_test.go:--name our-runner-
container internal/egresspolicy/job_rules.go:our-runner-
container internal/egresspolicy/job_rules_test.go:our-runner-
container internal/isolation/ownership.go:our-runner-ownership
container internal/isolation/ownership_test.go:our-runner-ownership
egress internal/egresspolicy/client.go:/run/our-runner-egress/policy.sock
egress internal/config/config.go:/run/our-runner-egress/policy.sock
egress internal/doctor/doctor_test.go:/run/our-runner-egress/policy.sock
egress config.example.yaml:/run/our-runner-egress/policy.sock
protocol internal/daemon/check_install_provenance.go:our-runner.check-install.v2
protocol internal/daemon/check_install_provenance_test.go:our-runner.check-install.v2
protocol internal/daemon/update.go:our-runner-update-event-v1
protocol internal/daemon/update.go:our-runner-update-ipc-v1
protocol internal/updatecatalog/types.go:our-runner-update-manifest/v2
protocol internal/updatecatalog/types.go:our-runner:update-manifest:v2
package packaging/job-image/package.json:our-runner-agent-tools
package packaging/job-image/package-lock.json:our-runner-agent-tools
compat-command cmd/meltora-runner/legacy_command_name.go:"our-runner"
compat-command cmd/meltora-runner-updater/main.go:"our-runner-updater"
compat-state internal/config/legacy_state_dir.go:"our-runner"
compat-unit packaging/systemd/meltora-runner.service:Alias=our-runner.service
compat-install packaging/install.sh:our-runner
compat-install packaging/bootstrap.sh:com.ourplatform.our-runner.plist
compat-install packaging/bootstrap.sh:$bin_dir/our-runner
compat-test packaging/tests/legacy_adoption_test.sh:our-runner
compat-test packaging/tests/bootstrap_test.sh:our-runner
compat-test packaging/tests/install_test.sh:our-runner
compat-test packaging/tests/systemd_test.sh:our-runner
compat-test packaging/tests/release_artifacts_fixture_test.sh:our-runner
compat-test cmd/meltora-runner/legacy_command_name_test.go:our-runner
compat-test cmd/meltora-runner/state_dir_legacy_test.go:"our-runner"
compat-test cmd/meltora-runner-updater/main_test.go:our-runner
compat-test internal/updaterconfig/config_test.go:our-runner
compat-test internal/daemon/state_dir_rename_integration_test.go:"our-runner"
compat-test internal/doctor/state_dir_check_test.go:"our-runner"
compat-test internal/updater/coordinator_test.go:our-runner
compat-test internal/updater/refusal_regression_test.go:our-runner
compat-test internal/remoteconfig/command_hints_test.go:our-runner
compat-docs README.md:Upgrade from our-runner
compat-docs README.md:#upgrade-from-our-runner
compat-docs README.md:called `our-runner`
compat-docs README.md:sudo systemctl stop our-runner our-runner-updater our-runner-updater.socket
compat-docs README.md:`our-runner.service is active`
fixture internal/doctor/doctor_test.go:our-runner-jobs-dev
fixture internal/isolation/isolation_test.go:our-runner-jobs-dev
fixture internal/isolation/isolation_test.go:/var/lib/our-runner
fixture internal/doctor/claude_login_check_test.go:our-runner-jobs
fixture internal/doctor/setup_test.go:/srv/our-runner
fixture internal/doctor/runner_helper_check_test.go:"our-runner"
fixture internal/doctor/check_image_check_test.go:our-runner-check-go
fixture internal/doctor/check_image_check_test.go:our-runner-check-node
fixture internal/isolation/image_inspect_test.go:our-runner-check-go
fixture internal/daemon/update_test.go:/usr/bin/our-runner
EOF
}

usage() {
    printf 'usage: %s [--help]\n' "$0"
    printf '\nFails when a tracked file in %s names %s outside the allowlist.\n' "$SCOPE" "$LEGACY"
    printf 'Each allowlist entry is an exact path:pattern; the pattern is removed from matching lines of that file only.\n'
    printf '\nAllowlist:\n'
    allowlist | while IFS=' ' read -r key entry; do
        reason=$(reasons | awk -v key="$key" '$1 == key { sub(/^[^ ]+ /, ""); print; exit }')
        printf '  %s\n      %s\n' "$entry" "$reason"
    done
}

case "${1:-}" in
    '') ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; exit 2 ;;
esac
[ "$#" -le 1 ] || { usage >&2; exit 2; }

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT HUP INT TERM
allowlist > "$WORK/allowlist"

set -- cmd internal packaging README.md docs/TESTING.md config.example.yaml .goreleaser.yml .github
status=0
git -C "$ROOT" grep -n -I -F "$LEGACY" -- "$@" > "$WORK/hits" || status=$?
[ "$status" -le 1 ] || { printf 'legacy name check failed: git grep exited %s\n' "$status" >&2; exit 1; }

awk -v legacy="$LEGACY" '
function strip(text, pattern,   out, at) {
    out = ""
    while ((at = index(text, pattern)) > 0) {
        out = out substr(text, 1, at - 1) " "
        text = substr(text, at + length(pattern))
    }
    return out text
}
NR == FNR {
    space = index($0, " ")
    entry = substr($0, space + 1)
    colon = index(entry, ":")
    count++
    allowed_path[count] = substr(entry, 1, colon - 1)
    allowed_pattern[count] = substr(entry, colon + 1)
    next
}
{
    first = index($0, ":")
    path = substr($0, 1, first - 1)
    rest = substr($0, first + 1)
    text = substr(rest, index(rest, ":") + 1)
    for (i = 1; i <= count; i++) {
        if (allowed_path[i] == path) {
            text = strip(text, allowed_pattern[i])
        }
    }
    if (index(text, legacy) > 0) {
        print
    }
}
' "$WORK/allowlist" "$WORK/hits" > "$WORK/violations"

status=0
git -C "$ROOT" grep -n -I -F updates.ourplatform.com -- "$@" ':!*_test.go' ':!packaging/tests' > "$WORK/origin-violations" || status=$?
[ "$status" -le 1 ] || { printf 'legacy name check failed: git grep exited %s\n' "$status" >&2; exit 1; }
if [ -s "$WORK/origin-violations" ]; then
    printf 'legacy name check failed: these lines name the placeholder update origin updates.ourplatform.com:\n' >&2
    cat "$WORK/origin-violations" >&2
    printf 'Use the real update origin https://updates.meltora.dev.\n' >&2
fi

if [ -s "$WORK/violations" ]; then
    printf 'legacy name check failed: these lines name %s outside the allowlist:\n' "$LEGACY" >&2
    cat "$WORK/violations" >&2
    printf 'Rename them to meltora-runner, or add an exact path:pattern entry with a reason to scripts/check-legacy-names.sh.\n' >&2
fi
if [ -s "$WORK/origin-violations" ] || [ -s "$WORK/violations" ]; then
    exit 1
fi
printf 'legacy name check passed\n'
