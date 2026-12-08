package validation

import (
	"errors"
	"fmt"
	"regexp"
	"slices"

	v1 "github.com/example/app-runner/api/runner/v1"
)

var (
	previewBlueprintDraftAuthorityKeys = []string{"authority_version", "request_id", "attempt_id", "project_id", "repository_id", "branch_ref", "lease_id", "fencing_token", "lease_expires_at", "limits", "command_digest"}
	previewBlueprintDraftLimitKeys     = []string{"max_files", "max_file_bytes", "max_total_bytes", "max_read_seconds"}
	previewBlueprintDraftCommitSHA     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	previewBlueprintDraftFailureCodes  = []string{
		v1.PreviewBlueprintDraftFailedRepositoryUnavailable,
		v1.PreviewBlueprintDraftFailedCheckoutFailed,
		v1.PreviewBlueprintDraftFailedRepositoryCredentialUnavailable,
		v1.PreviewBlueprintDraftFailedRepositoryAccessDenied,
		v1.PreviewBlueprintDraftFailedDeadlineExceeded,
		v1.PreviewBlueprintDraftFailedLimitExceeded,
		v1.PreviewBlueprintDraftFailedNothingDetected,
		v1.PreviewBlueprintDraftFailedInterrupted,
		v1.PreviewBlueprintDraftFailedStopped,
	}
)

func PreviewBlueprintDraftCommandPayload(raw []byte) (v1.PreviewBlueprintDraftAuthority, error) {
	value, err := v1.DecodePreviewBlueprintDraftJSON(raw)
	if err != nil {
		return v1.PreviewBlueprintDraftAuthority{}, err
	}
	payload, err := previewBlueprintDraftObject(value, "command", []string{"command", "preview_blueprint_draft"})
	if err != nil {
		return v1.PreviewBlueprintDraftAuthority{}, err
	}
	if payload["command"] != v1.CmdPreviewBlueprintDraft {
		return v1.PreviewBlueprintDraftAuthority{}, errors.New("command is not a preview blueprint draft")
	}
	object, err := previewBlueprintDraftObject(payload["preview_blueprint_draft"], "preview_blueprint_draft", previewBlueprintDraftAuthorityKeys)
	if err != nil {
		return v1.PreviewBlueprintDraftAuthority{}, err
	}
	return previewBlueprintDraftAuthorityFields(object)
}

func previewBlueprintDraftAuthorityFields(object map[string]any) (v1.PreviewBlueprintDraftAuthority, error) {
	var authority v1.PreviewBlueprintDraftAuthority
	texts := map[string]*string{
		"authority_version": &authority.AuthorityVersion,
		"request_id":        &authority.RequestID,
		"attempt_id":        &authority.AttemptID,
		"project_id":        &authority.ProjectID,
		"repository_id":     &authority.RepositoryID,
		"branch_ref":        &authority.BranchRef,
		"lease_id":          &authority.LeaseID,
		"lease_expires_at":  &authority.LeaseExpiresAt,
		"command_digest":    &authority.CommandDigest,
	}
	for field, target := range texts {
		text, err := previewBlueprintDraftString(object[field], field)
		if err != nil {
			return v1.PreviewBlueprintDraftAuthority{}, err
		}
		*target = text
	}
	fencingToken, err := previewBlueprintDraftInteger(object["fencing_token"], "fencing_token", 1, int64(maxJSONSafeInteger))
	if err != nil {
		return v1.PreviewBlueprintDraftAuthority{}, err
	}
	authority.FencingToken = uint64(fencingToken) // #nosec G115 -- fencingToken is a checked safe integer of at least 1
	limits, err := previewBlueprintDraftObject(object["limits"], "limits", previewBlueprintDraftLimitKeys)
	if err != nil {
		return v1.PreviewBlueprintDraftAuthority{}, err
	}
	targets := []*int{&authority.Limits.MaxFiles, &authority.Limits.MaxFileBytes, &authority.Limits.MaxTotalBytes, &authority.Limits.MaxReadSeconds}
	for index, field := range previewBlueprintDraftLimitKeys {
		limit, err := previewBlueprintDraftInteger(limits[field], field, 0, int64(maxJSONSafeInteger))
		if err != nil {
			return v1.PreviewBlueprintDraftAuthority{}, err
		}
		*targets[index] = int(limit)
	}
	if err := PreviewBlueprintDraftAuthority(authority); err != nil {
		return v1.PreviewBlueprintDraftAuthority{}, err
	}
	return authority, nil
}

func PreviewBlueprintDraftAuthority(a v1.PreviewBlueprintDraftAuthority) error {
	if a.AuthorityVersion != v1.PreviewBlueprintDraftAuthorityVersion || !scanRequestIDPattern.MatchString(a.RequestID) {
		return errors.New("preview blueprint draft authority version or request ID is invalid")
	}
	for _, field := range []struct{ name, value string }{{"attempt_id", a.AttemptID}, {"project_id", a.ProjectID}, {"repository_id", a.RepositoryID}, {"lease_id", a.LeaseID}} {
		if err := ID(field.name, field.value); err != nil {
			return err
		}
	}
	if err := AgentConfigScanBranch(a.BranchRef); err != nil {
		return err
	}
	if a.FencingToken == 0 || a.FencingToken > maxJSONSafeInteger {
		return errors.New("preview blueprint draft fencing token is invalid")
	}
	if _, err := AgentConfigScanTimestamp(a.LeaseExpiresAt); err != nil {
		return err
	}
	if a.Limits != v1.PreviewBlueprintDraftLimitsV1() {
		return errors.New("preview blueprint draft limits differ from version 1")
	}
	if err := SHA256Digest("command_digest", a.CommandDigest); err != nil {
		return err
	}
	if a.CommandDigest != v1.PreviewBlueprintDraftCommandDigest(a) {
		return errors.New("preview blueprint draft command digest does not match authority")
	}
	return nil
}

func ParsePreviewBlueprintDraftResultEvent(raw []byte) (v1.PreviewBlueprintDraftResultEvent, error) {
	value, err := v1.DecodePreviewBlueprintDraftJSON(raw)
	if err != nil {
		return v1.PreviewBlueprintDraftResultEvent{}, err
	}
	return previewBlueprintDraftResultTree(value)
}

func PreviewBlueprintDraftResultEvent(event v1.PreviewBlueprintDraftResultEvent) error {
	value, err := previewBlueprintDraftReencode(event)
	if err != nil {
		return err
	}
	_, err = previewBlueprintDraftResultTree(value)
	return err
}

func previewBlueprintDraftResultTree(value any) (v1.PreviewBlueprintDraftResultEvent, error) {
	keys := append([]string{"kind", "command_message_id", "observed_at", "outcome"}, previewBlueprintDraftAuthorityKeys...)
	object, err := previewBlueprintDraftObject(value, "result", keys)
	if err != nil {
		return v1.PreviewBlueprintDraftResultEvent{}, err
	}
	if object["kind"] != v1.EventPreviewBlueprintDraftResult {
		return v1.PreviewBlueprintDraftResultEvent{}, errors.New("result kind is not a preview blueprint draft result")
	}
	authority, err := previewBlueprintDraftAuthorityFields(object)
	if err != nil {
		return v1.PreviewBlueprintDraftResultEvent{}, err
	}
	event := v1.PreviewBlueprintDraftResultEvent{Kind: v1.EventPreviewBlueprintDraftResult, PreviewBlueprintDraftAuthority: authority}
	if event.CommandMessageID, err = previewBlueprintDraftString(object["command_message_id"], "command_message_id"); err != nil {
		return v1.PreviewBlueprintDraftResultEvent{}, err
	}
	if err := ID("command_message_id", event.CommandMessageID); err != nil {
		return v1.PreviewBlueprintDraftResultEvent{}, err
	}
	if event.CommandMessageID != v1.PreviewBlueprintDraftCommandMessageID(authority.RequestID) {
		return v1.PreviewBlueprintDraftResultEvent{}, errors.New("preview blueprint draft command identity differs")
	}
	if event.ObservedAt, err = previewBlueprintDraftString(object["observed_at"], "observed_at"); err != nil {
		return v1.PreviewBlueprintDraftResultEvent{}, err
	}
	observed, err := AgentConfigScanTimestamp(event.ObservedAt)
	if err != nil {
		return v1.PreviewBlueprintDraftResultEvent{}, err
	}
	deadline, _ := AgentConfigScanTimestamp(authority.LeaseExpiresAt)
	if observed.After(deadline) {
		return v1.PreviewBlueprintDraftResultEvent{}, errors.New("preview blueprint draft observation is after the deadline")
	}
	if event.Outcome, err = previewBlueprintDraftOutcomeTree(object["outcome"]); err != nil {
		return v1.PreviewBlueprintDraftResultEvent{}, err
	}
	return event, nil
}

func previewBlueprintDraftOutcomeTree(value any) (v1.PreviewBlueprintDraftOutcome, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return v1.PreviewBlueprintDraftOutcome{}, errors.New("outcome must be an object")
	}
	switch object["kind"] {
	case v1.PreviewBlueprintDraftOutcomeFailed:
		if _, err := previewBlueprintDraftObject(value, "outcome", []string{"kind", "code"}); err != nil {
			return v1.PreviewBlueprintDraftOutcome{}, err
		}
		code, err := previewBlueprintDraftString(object["code"], "code")
		if err != nil {
			return v1.PreviewBlueprintDraftOutcome{}, err
		}
		if !slices.Contains(previewBlueprintDraftFailureCodes, code) {
			return v1.PreviewBlueprintDraftOutcome{}, fmt.Errorf("unsupported preview blueprint draft failure code")
		}
		return v1.PreviewBlueprintDraftOutcome{Kind: v1.PreviewBlueprintDraftOutcomeFailed, Code: code}, nil
	case v1.PreviewBlueprintDraftOutcomeDrafted:
		return previewBlueprintDraftedOutcomeTree(value)
	}
	return v1.PreviewBlueprintDraftOutcome{}, errors.New("unsupported preview blueprint draft outcome")
}

func previewBlueprintDraftedOutcomeTree(value any) (v1.PreviewBlueprintDraftOutcome, error) {
	object, err := previewBlueprintDraftObject(value, "outcome", []string{"kind", "commit_sha", "draft", "findings", "read_stats"})
	if err != nil {
		return v1.PreviewBlueprintDraftOutcome{}, err
	}
	sha, err := previewBlueprintDraftString(object["commit_sha"], "commit_sha")
	if err != nil {
		return v1.PreviewBlueprintDraftOutcome{}, err
	}
	if !previewBlueprintDraftCommitSHA.MatchString(sha) {
		return v1.PreviewBlueprintDraftOutcome{}, errors.New("commit_sha must be 40 lowercase hexadecimal characters")
	}
	draft, err := previewBlueprintDraftTree(object["draft"])
	if err != nil {
		return v1.PreviewBlueprintDraftOutcome{}, err
	}
	findings, err := previewBlueprintDraftFindingsTree(object["findings"])
	if err != nil {
		return v1.PreviewBlueprintDraftOutcome{}, err
	}
	stats, err := previewBlueprintDraftReadStatsTree(object["read_stats"])
	if err != nil {
		return v1.PreviewBlueprintDraftOutcome{}, err
	}
	return v1.PreviewBlueprintDraftOutcome{Kind: v1.PreviewBlueprintDraftOutcomeDrafted, CommitSHA: sha, Draft: &draft, Findings: findings, ReadStats: &stats}, nil
}

func previewBlueprintDraftReadStatsTree(value any) (v1.PreviewBlueprintDraftReadStats, error) {
	object, err := previewBlueprintDraftObject(value, "read_stats", []string{"files_read", "bytes_read", "symlinks_skipped", "files_skipped"})
	if err != nil {
		return v1.PreviewBlueprintDraftReadStats{}, err
	}
	limits := v1.PreviewBlueprintDraftLimitsV1()
	var stats v1.PreviewBlueprintDraftReadStats
	for _, field := range []struct {
		name    string
		maximum int64
		target  *int
	}{
		{"files_read", int64(limits.MaxFiles), &stats.FilesRead},
		{"bytes_read", int64(limits.MaxTotalBytes), &stats.BytesRead},
		{"symlinks_skipped", int64(maxJSONSafeInteger), &stats.SymlinksSkipped},
		{"files_skipped", int64(maxJSONSafeInteger), &stats.FilesSkipped},
	} {
		count, err := previewBlueprintDraftInteger(object[field.name], field.name, 0, field.maximum)
		if err != nil {
			return v1.PreviewBlueprintDraftReadStats{}, err
		}
		*field.target = int(count)
	}
	return stats, nil
}
