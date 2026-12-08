package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"regexp"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/previewdraft"
	"github.com/example/app-runner/internal/repo"
	"github.com/example/app-runner/internal/validation"
)

var previewBlueprintDraftCommitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

type previewBlueprintDraftReadFunc func(context.Context, string, string, *repo.GitHTTPSCredential, repo.PreviewDraftReadOptions) (repo.PreviewDraftSources, error)

type previewBlueprintDraftState struct {
	previewBlueprintDraftReader previewBlueprintDraftReadFunc
}

func validatePreviewBlueprintDraftCommandBoundary(command v1.CommandPayload) error {
	if command.Command != v1.CmdPreviewBlueprintDraft {
		if command.PreviewBlueprintDraft != nil {
			return rejectCommand(v1.CommandAckReasonInvalidCommand, nil)
		}
		return nil
	}
	if command.PreviewBlueprintDraft == nil {
		return rejectCommand(v1.CommandAckReasonInvalidCommand, nil)
	}
	fields := reflect.ValueOf(command)
	schema := fields.Type()
	for i := 0; i < fields.NumField(); i++ {
		name := schema.Field(i).Name
		if name != "Command" && name != "PreviewBlueprintDraft" && !fields.Field(i).IsZero() {
			return rejectCommand(v1.CommandAckReasonInvalidCommand, nil)
		}
	}
	if err := validation.PreviewBlueprintDraftAuthority(*command.PreviewBlueprintDraft); err != nil {
		return rejectCommand(v1.CommandAckReasonInvalidCommand, err)
	}
	return nil
}

func validatePreviewBlueprintDraftWireFields(raw []byte) error {
	var head struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(raw, &head) != nil || head.Command != v1.CmdPreviewBlueprintDraft {
		return nil
	}
	if _, err := validation.PreviewBlueprintDraftCommandPayload(raw); err != nil {
		return rejectCommand(v1.CommandAckReasonInvalidCommand, err)
	}
	return nil
}

func (d *Daemon) beginPreviewBlueprintDraft(ctx context.Context, a v1.PreviewBlueprintDraftAuthority) (context.Context, func(), error) {
	return d.beginAgentConfigScanSlot(ctx, a.LeaseExpiresAt)
}

func (d *Daemon) finalizePreviewBlueprintDraft(ctx context.Context, outcome v1.PreviewBlueprintDraftOutcome) v1.PreviewBlueprintDraftOutcome {
	if code := d.endAgentConfigScanSlot(ctx); code != "" {
		return previewBlueprintDraftFailure(code)
	}
	return outcome
}

func previewBlueprintDraftFailure(code string) v1.PreviewBlueprintDraftOutcome {
	return v1.PreviewBlueprintDraftOutcome{Kind: v1.PreviewBlueprintDraftOutcomeFailed, Code: code}
}

func (d *Daemon) previewBlueprintDraftRead() previewBlueprintDraftReadFunc {
	if d.previewBlueprintDraftReader != nil {
		return d.previewBlueprintDraftReader
	}
	return repo.NewManager(filepath.Join(d.cfg.StateDir, "repos")).ReadPreviewDraftSources
}

func (d *Daemon) draftPreviewBlueprint(ctx context.Context, a v1.PreviewBlueprintDraftAuthority, providerCredential *v1.ProviderCredential) v1.PreviewBlueprintDraftOutcome {
	configuration := d.hotConfiguration()
	repository, ok := configuration.repositories[a.RepositoryID]
	if !ok {
		return previewBlueprintDraftFailure(v1.PreviewBlueprintDraftFailedRepositoryUnavailable)
	}
	credential, gitHubOrigin, err := repositoryCredential(providerCredential, repository.URL, configuration.sourcePublicationInstallations, time.Now())
	if err != nil {
		return previewBlueprintDraftFailure(v1.PreviewBlueprintDraftFailedRepositoryCredentialUnavailable)
	}
	options := repo.PreviewDraftReadOptions{ReadDeadline: time.Duration(a.Limits.MaxReadSeconds) * time.Second}
	sources, err := d.previewBlueprintDraftRead()(ctx, repository.URL, a.BranchRef, credential, options)
	if code := previewBlueprintDraftReadFailure(ctx, err, gitHubOrigin); code != "" {
		return previewBlueprintDraftFailure(code)
	}
	if !previewBlueprintDraftCommitPattern.MatchString(sources.CommitSHA) {
		return previewBlueprintDraftFailure(v1.PreviewBlueprintDraftFailedCheckoutFailed)
	}
	draft, findings, err := previewdraft.Draft(sources.Files, sources.Present)
	switch {
	case errors.Is(err, previewdraft.ErrNothingDetected):
		return previewBlueprintDraftFailure(v1.PreviewBlueprintDraftFailedNothingDetected)
	case err != nil:
		return previewBlueprintDraftFailure(v1.PreviewBlueprintDraftFailedLimitExceeded)
	}
	stats := v1.PreviewBlueprintDraftReadStats{FilesRead: len(sources.Files), SymlinksSkipped: sources.SymlinksSkipped, FilesSkipped: sources.FilesSkipped}
	for _, file := range sources.Files {
		stats.BytesRead += len(file.Content)
	}
	return v1.PreviewBlueprintDraftOutcome{Kind: v1.PreviewBlueprintDraftOutcomeDrafted, CommitSHA: sources.CommitSHA, Draft: &draft, Findings: findings, ReadStats: &stats}
}

func previewBlueprintDraftReadFailure(ctx context.Context, err error, gitHubOrigin bool) string {
	switch {
	case errors.Is(context.Cause(ctx), errAgentConfigScanStopped):
		return v1.PreviewBlueprintDraftFailedStopped
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, repo.ErrPreviewDraftReadDeadline):
		return v1.PreviewBlueprintDraftFailedDeadlineExceeded
	case ctx.Err() != nil:
		return v1.PreviewBlueprintDraftFailedInterrupted
	case errors.Is(err, previewdraft.ErrLimit), errors.Is(err, repo.ErrScanLimit):
		return v1.PreviewBlueprintDraftFailedLimitExceeded
	case errors.Is(err, repo.ErrScanInvalidInput):
		return v1.PreviewBlueprintDraftFailedRepositoryUnavailable
	case gitHubOrigin && errors.Is(err, repo.ErrRepositoryCredentialUnavailable):
		return v1.PreviewBlueprintDraftFailedRepositoryCredentialUnavailable
	case gitHubOrigin && errors.Is(err, repo.ErrRepositoryAccessDenied):
		return v1.PreviewBlueprintDraftFailedRepositoryAccessDenied
	case err != nil:
		return v1.PreviewBlueprintDraftFailedCheckoutFailed
	}
	return ""
}

func previewBlueprintDraftResultEvent(a v1.PreviewBlueprintDraftAuthority, id string, outcome v1.PreviewBlueprintDraftOutcome) v1.PreviewBlueprintDraftResultEvent {
	observed := time.Now().UTC().Truncate(time.Second)
	deadline, _ := validation.AgentConfigScanTimestamp(a.LeaseExpiresAt)
	if observed.After(deadline) {
		observed = deadline.UTC()
		outcome = previewBlueprintDraftFailure(v1.PreviewBlueprintDraftFailedDeadlineExceeded)
	}
	event := v1.PreviewBlueprintDraftResultEvent{Kind: v1.EventPreviewBlueprintDraftResult, PreviewBlueprintDraftAuthority: a, CommandMessageID: id, ObservedAt: observed.Format(time.RFC3339), Outcome: outcome}
	if outcome.Kind == v1.PreviewBlueprintDraftOutcomeDrafted && validation.PreviewBlueprintDraftResultEvent(event) != nil {
		event.Outcome = previewBlueprintDraftFailure(v1.PreviewBlueprintDraftFailedLimitExceeded)
	}
	return event
}
