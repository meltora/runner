# Development

This page is for people who change the runner's code. Releases are described
in [release.md](release.md), and the test setup in [TESTING.md](TESTING.md).

## Development and verification

`sh scripts/check.sh` is the gate that CI enforces. It runs `format` (gofmt),
`vet` (Linux and macOS), `test` (the race detector), `vuln` (govulncheck) and
`sec` (gosec with no exclusions), in that order. Each subcommand can also run
on its own, for example `sh scripts/check.sh format vet`. The tool versions are
pinned once in the script. [TESTING.md](TESTING.md) describes each subcommand.

```sh
sh scripts/check.sh
go test -coverpkg=./... -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
sh -n packaging/bootstrap.sh packaging/install.sh packaging/scripts/preinstall.sh packaging/scripts/postinstall.sh packaging/tests/bootstrap_test.sh packaging/tests/install_test.sh packaging/tests/systemd_test.sh packaging/tests/release_artifacts_test.sh packaging/scripts/prepare-release.sh packaging/tests/prepare_release_test.sh packaging/job-image/build.sh packaging/check-image-go/build.sh packaging/scripts/fresh-host-doctor.sh packaging/tests/fresh_host_doctor_test.sh packaging/scripts/refuse-published-tag.sh packaging/tests/published_tag_test.sh packaging/tests/check_image_go_build_test.sh
sh packaging/tests/bootstrap_test.sh
sh packaging/tests/install_test.sh
sh packaging/tests/systemd_test.sh
sh packaging/tests/prepare_release_test.sh
sh packaging/tests/published_tag_test.sh
sh packaging/tests/release_artifacts_fixture_test.sh
sh packaging/tests/fresh_host_doctor_test.sh
sh packaging/tests/check_image_go_build_test.sh
```

`doctor --config` validates the identity, Docker/rootless boundary, restricted
network labels when configured, and the exact immutable job image. Its sandbox
probe creates a synthetic provider credential and proves that a real nested
sandbox can use the workspace but cannot read that credential. CI also builds
the image from the committed lockfile and rejects fixed HIGH or CRITICAL image
vulnerabilities.

The mock control plane and development-only direct isolation are documented in
[TESTING.md](TESTING.md). A release is not production-approved until
tests, race detection, vet, dependency vulnerability scanning, static security
analysis, release signing, Linux rootless-Docker smoke tests, restricted-egress
tests, upgrade/rollback tests, and disaster-recovery exercises pass in CI.

## Package map

- `api/runner/v1`: versioned wire protocol and job/tool schemas
- `internal/identity`, `internal/enroll`, `internal/daemon/rotate.go`: identity lifecycle
- `internal/transport`, `journal`, `lease`: durable command/event channel and execution authority
- `internal/repo`, `isolation`, `supervisor`: repository and process boundary
- `internal/scanner`, `agentpack`, `provider`: customer agent configuration
- `internal/sourcepublication`: runner-local provider credentials and idempotent review-request publication
- `internal/mcpbridge`, `hookspool`: authoritative MCP and telemetry hooks
- `internal/collector`, `supportbundle`: bounded artifacts and diagnostics
- `internal/updatecatalog`, `internal/updater`, `internal/updateipc`: signed update policy, privileged A/B activation, and capability-poor daemon IPC
- `internal/daemon`: orchestration, reconciliation, fencing, and job lifecycle
