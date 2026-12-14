package daemon

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/repo"
	"github.com/example/app-runner/internal/scanner"
)

const (
	workspaceFailureConfigRejected  = "repository_config_rejected"
	workspaceFailureApprovalMissing = "repository_config_approval_missing"
	workspaceFailureCheckout        = "repository_checkout_failed"
	workspaceFailureHeadMismatch    = "repository_head_mismatch"

	workspaceFailureMessageLimit = 512
	workspaceFailurePathLimit    = 200
)

type workspaceFailure struct {
	code   string
	detail string
	cause  error
}

func (e *workspaceFailure) Error() string { return e.cause.Error() }

func (e *workspaceFailure) Unwrap() error { return e.cause }

func (e *workspaceFailure) message() string {
	return boundWorkspaceFailureMessage(e.code + ": " + e.detail)
}

func repositoryConfigurationFailure(repositoryID string, inventory scanner.Inventory, cause error) error {
	var pending *v1.AgentConfigDiscoveryItem
	for i := range inventory.Items {
		item := &inventory.Items[i]
		if item.Decision == v1.AgentConfigDecisionRejected {
			return &workspaceFailure{
				code:   workspaceFailureConfigRejected,
				detail: "repository " + repositoryID + " file " + safeFailurePath(item.Path) + " was rejected: " + item.Reason,
				cause:  cause,
			}
		}
		if item.Decision != v1.AgentConfigDecisionNotRequired && pending == nil {
			pending = item
		}
	}
	if pending == nil {
		return cause
	}
	return &workspaceFailure{
		code:   workspaceFailureApprovalMissing,
		detail: "repository " + repositoryID + " file " + safeFailurePath(pending.Path) + " needs approval: " + pending.Reason,
		cause:  cause,
	}
}

func repositoryCheckoutFailure(repositoryID string, err error) error {
	var access *repositoryAccessError
	if errors.As(err, &access) {
		return err
	}
	if errors.Is(err, repo.ErrCommitMismatch) {
		return repositoryHeadMismatch(repositoryID, err)
	}
	return &workspaceFailure{
		code:   workspaceFailureCheckout,
		detail: "repository " + repositoryID + " could not be checked out",
		cause:  err,
	}
}

func repositoryHeadMismatch(repositoryID string, err error) error {
	return &workspaceFailure{
		code:   workspaceFailureHeadMismatch,
		detail: "repository " + repositoryID + " is not at the commit this job expects",
		cause:  err,
	}
}

func safeFailurePath(path string) string {
	var b strings.Builder
	for _, r := range path {
		if r == utf8.RuneError || unicode.IsControl(r) || !unicode.IsPrint(r) {
			b.WriteRune('?')
			continue
		}
		b.WriteRune(r)
	}
	return truncateUTF8Bytes(b.String(), workspaceFailurePathLimit)
}

func boundWorkspaceFailureMessage(message string) string {
	return truncateUTF8Bytes(strings.ReplaceAll(message, "\x00", ""), workspaceFailureMessageLimit)
}
