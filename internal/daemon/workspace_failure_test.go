package daemon

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/repo"
	"github.com/example/app-runner/internal/scanner"
	"github.com/example/app-runner/internal/validation"
)

const workspaceFailureSecretValue = "Zq8vN3xLw0pR5tYb2mKc7HdJ4sAe9FgU1iOoPlXy"

func snapshotRequired() error {
	return errors.New("repository configuration requires an approved runtime snapshot")
}

func workspaceFailureInventory(items ...v1.AgentConfigDiscoveryItem) scanner.Inventory {
	return scanner.Inventory{Items: items}
}

func discoveryWrapped(err error) error {
	return fmt.Errorf("repository repo-1 discovery: %w", err)
}

func assertWorkspaceFailure(t *testing.T, err error, message string) {
	t.Helper()
	outcome := classifyWorkspacePreparationFailure(err)
	if outcome.State != v1.JobFinishedFailed || outcome.FailureCode != v1.JobFailureWorkspacePreparation ||
		outcome.FailureMessage != message || outcome.FailureCategory != "" || outcome.Retryable != nil {
		t.Fatalf("outcome = %#v, want message %q", outcome, message)
	}
	event := v1.JobFinishedEvent{
		Kind: "job_finished", ManifestKind: v1.JobKindBuild, LeaseID: "lease-1", JobID: "job-1",
		AttemptID: "attempt-1", ManifestID: "manifest-1", ManifestDigest: strings.Repeat("a", 64),
		FencingToken: 1, ObservedAt: time.Now().UTC(), State: outcome.State,
		FailureCode: outcome.FailureCode, FailureMessage: outcome.FailureMessage,
	}
	if err := validation.JobFinishedEvent(event); err != nil {
		t.Fatalf("job_finished event with %q is invalid: %v", outcome.FailureMessage, err)
	}
}

func TestWorkspaceFailureNamesRejectedSecretTemplateWithoutItsValue(t *testing.T) {
	inventory := workspaceFailureInventory(
		v1.AgentConfigDiscoveryItem{Path: "AGENTS.md", Decision: v1.AgentConfigDecisionNotRequired},
		v1.AgentConfigDiscoveryItem{
			Path: ".env.example", SourceType: v1.AgentConfigCredential,
			Decision: v1.AgentConfigDecisionRejected, Reason: "secret-like content is never imported",
		},
	)
	err := discoveryWrapped(repositoryConfigurationFailure("repo-1", inventory, snapshotRequired()))
	assertWorkspaceFailure(t, err,
		"repository_config_rejected: repository repo-1 file .env.example was rejected: secret-like content is never imported")
	if strings.Contains(classifyWorkspacePreparationFailure(err).FailureMessage, workspaceFailureSecretValue) {
		t.Fatal("failure message carries a secret value")
	}
	if !strings.Contains(err.Error(), "requires an approved runtime snapshot") {
		t.Fatalf("log error lost its cause: %v", err)
	}
}

func TestWorkspaceFailurePrefersRejectionOverPendingApproval(t *testing.T) {
	inventory := workspaceFailureInventory(
		v1.AgentConfigDiscoveryItem{Path: ".mcp.json", Decision: v1.AgentConfigDecisionPending, Reason: "MCP declaration requires review"},
		v1.AgentConfigDiscoveryItem{Path: ".env", Decision: v1.AgentConfigDecisionRejected, Reason: "unsafe repository content is never imported"},
	)
	assertWorkspaceFailure(t, repositoryConfigurationFailure("repo-1", inventory, snapshotRequired()),
		"repository_config_rejected: repository repo-1 file .env was rejected: unsafe repository content is never imported")
}

func TestWorkspaceFailureNamesTheFirstFileThatNeedsApproval(t *testing.T) {
	inventory := workspaceFailureInventory(
		v1.AgentConfigDiscoveryItem{Path: "CLAUDE.md", Decision: v1.AgentConfigDecisionNotRequired},
		v1.AgentConfigDiscoveryItem{Path: ".claude/hooks/check.sh", Decision: v1.AgentConfigDecisionPending, Reason: "hook execution requires review"},
		v1.AgentConfigDiscoveryItem{Path: ".mcp.json", Decision: v1.AgentConfigDecisionPending, Reason: "MCP declaration requires review"},
	)
	assertWorkspaceFailure(t, discoveryWrapped(repositoryConfigurationFailure("repo-1", inventory, snapshotRequired())),
		"repository_config_approval_missing: repository repo-1 file .claude/hooks/check.sh needs approval: hook execution requires review")
}

func TestWorkspaceFailureKeepsCauseWhenNothingNeedsApproval(t *testing.T) {
	cause := snapshotRequired()
	inventory := workspaceFailureInventory(v1.AgentConfigDiscoveryItem{Path: "AGENTS.md", Decision: v1.AgentConfigDecisionNotRequired})
	if got := repositoryConfigurationFailure("repo-1", inventory, cause); got != cause {
		t.Fatalf("got %v, want the cause unchanged", got)
	}
	assertWorkspaceFailure(t, cause, "workspace preparation failed")
}

func TestWorkspaceFailureClassifiesCheckoutAndHeadMismatch(t *testing.T) {
	checkout := repositoryCheckoutFailure("repo-1", errors.New("workspace repo-1: git clone: exit status 128: fatal: early EOF"))
	assertWorkspaceFailure(t, checkout, "repository_checkout_failed: repository repo-1 could not be checked out")

	mismatch := repositoryCheckoutFailure("repo-1", fmt.Errorf("workspace repo-1: detached planning checkout mismatch: %w", repo.ErrCommitMismatch))
	assertWorkspaceFailure(t, mismatch, "repository_head_mismatch: repository repo-1 is not at the commit this job expects")

	moved := repositoryHeadMismatch("repo-1", errors.New("repository commit changed during configuration discovery"))
	assertWorkspaceFailure(t, discoveryWrapped(moved), "repository_head_mismatch: repository repo-1 is not at the commit this job expects")
}

func TestWorkspaceFailureKeepsRepositoryAccessMessages(t *testing.T) {
	access := repositoryAccessFailure(fmt.Errorf("register repository repo-1: %w", repo.ErrRepositoryAccessDenied), true)
	err := repositoryCheckoutFailure("repo-1", access)
	if err != access {
		t.Fatalf("access failure was rewrapped: %v", err)
	}
	assertWorkspaceFailure(t, err, "repository access denied")
}

func TestWorkspaceFailureBoundsUnsafePaths(t *testing.T) {
	path := "dir\x1b[31m/" + strings.Repeat("ž", 400) + "/.env"
	inventory := workspaceFailureInventory(v1.AgentConfigDiscoveryItem{
		Path: path, Decision: v1.AgentConfigDecisionRejected, Reason: "unsafe repository content is never imported",
	})
	message := classifyWorkspacePreparationFailure(repositoryConfigurationFailure("repo-1", inventory, snapshotRequired())).FailureMessage
	if !strings.HasPrefix(message, "repository_config_rejected: repository repo-1 file dir?[31m/ž") {
		t.Fatalf("message = %q", message)
	}
	if len(message) > workspaceFailureMessageLimit || !utf8.ValidString(message) || strings.ContainsRune(message, '\x1b') {
		t.Fatalf("message is not bounded and printable: %d bytes %q", len(message), message)
	}
	if !strings.HasSuffix(message, "was rejected: unsafe repository content is never imported") {
		t.Fatalf("message lost its reason: %q", message)
	}
}
