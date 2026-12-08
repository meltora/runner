package v1

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	PreviewBlueprintDraftProtocolFeature  = "preview_blueprint_draft_v1"
	PreviewBlueprintDraftAuthorityVersion = "preview-blueprint-draft-v1"
	CmdPreviewBlueprintDraft              = "preview_blueprint_draft"
	EventPreviewBlueprintDraftResult      = "preview_blueprint_draft_result"
	PreviewBlueprintDraftOutcomeDrafted   = "drafted"
	PreviewBlueprintDraftOutcomeFailed    = "failed"
	PreviewBlueprintDraftMaxDraftBytes    = 32768
	PreviewBlueprintDraftMaxFindings      = 64

	previewBlueprintDraftCommandPrefix = "preview-blueprint-draft-command-"
	previewBlueprintDraftResultPrefix  = "preview-blueprint-draft-result-"
)

const (
	PreviewBlueprintDraftFailedRepositoryUnavailable           = "repository_unavailable"
	PreviewBlueprintDraftFailedCheckoutFailed                  = "checkout_failed"
	PreviewBlueprintDraftFailedRepositoryCredentialUnavailable = "repository_credential_unavailable"
	PreviewBlueprintDraftFailedRepositoryAccessDenied          = "repository_access_denied"
	PreviewBlueprintDraftFailedDeadlineExceeded                = "deadline_exceeded"
	PreviewBlueprintDraftFailedLimitExceeded                   = "limit_exceeded"
	PreviewBlueprintDraftFailedNothingDetected                 = "nothing_detected"
	PreviewBlueprintDraftFailedInterrupted                     = "interrupted"
	PreviewBlueprintDraftFailedStopped                         = "stopped"
)

type PreviewBlueprintDraftLimits struct {
	MaxFiles       int `json:"max_files"`
	MaxFileBytes   int `json:"max_file_bytes"`
	MaxTotalBytes  int `json:"max_total_bytes"`
	MaxReadSeconds int `json:"max_read_seconds"`
}

func PreviewBlueprintDraftLimitsV1() PreviewBlueprintDraftLimits {
	return PreviewBlueprintDraftLimits{MaxFiles: 200, MaxFileBytes: 262144, MaxTotalBytes: 4194304, MaxReadSeconds: 30}
}

type PreviewBlueprintDraftAuthority struct {
	AuthorityVersion string                      `json:"authority_version"`
	RequestID        string                      `json:"request_id"`
	AttemptID        string                      `json:"attempt_id"`
	ProjectID        string                      `json:"project_id"`
	RepositoryID     string                      `json:"repository_id"`
	BranchRef        string                      `json:"branch_ref"`
	LeaseID          string                      `json:"lease_id"`
	FencingToken     uint64                      `json:"fencing_token"`
	LeaseExpiresAt   string                      `json:"lease_expires_at"`
	Limits           PreviewBlueprintDraftLimits `json:"limits"`
	CommandDigest    string                      `json:"command_digest"`
}

type PreviewBlueprintDraftEnvValue struct {
	Kind      string `json:"kind"`
	Generator string `json:"generator,omitempty"`
}

type PreviewBlueprintDraftService struct {
	Name  string                                   `json:"name"`
	Role  string                                   `json:"role"`
	Image string                                   `json:"image,omitempty"`
	Env   map[string]PreviewBlueprintDraftEnvValue `json:"env,omitempty"`
}

type PreviewBlueprintDraftApp struct {
	Image            string                                   `json:"image,omitempty"`
	WorkingDirectory string                                   `json:"working_directory,omitempty"`
	Install          []string                                 `json:"install,omitempty"`
	Build            []string                                 `json:"build,omitempty"`
	Migrate          []string                                 `json:"migrate,omitempty"`
	Seed             []string                                 `json:"seed,omitempty"`
	Start            string                                   `json:"start,omitempty"`
	Port             int                                      `json:"port,omitempty"`
	HealthChecks     []PreviewBlueprintHealthCheckV1          `json:"health_checks,omitempty"`
	Env              map[string]PreviewBlueprintDraftEnvValue `json:"env,omitempty"`
}

type PreviewBlueprintDraftV1 struct {
	SchemaVersion int                            `json:"schema_version"`
	Services      []PreviewBlueprintDraftService `json:"services,omitempty"`
	App           *PreviewBlueprintDraftApp      `json:"app,omitempty"`
}

type PreviewBlueprintDraftFinding struct {
	Field      string `json:"field"`
	Kind       string `json:"kind"`
	SourcePath string `json:"source_path,omitempty"`
	Reference  string `json:"reference,omitempty"`
	Generator  string `json:"generator,omitempty"`
}

type PreviewBlueprintDraftReadStats struct {
	FilesRead       int `json:"files_read"`
	BytesRead       int `json:"bytes_read"`
	SymlinksSkipped int `json:"symlinks_skipped"`
	FilesSkipped    int `json:"files_skipped"`
}

type PreviewBlueprintDraftOutcome struct {
	Kind      string
	CommitSHA string
	Draft     *PreviewBlueprintDraftV1
	Findings  []PreviewBlueprintDraftFinding
	ReadStats *PreviewBlueprintDraftReadStats
	Code      string
}

type previewBlueprintDraftedWire struct {
	Kind      string                          `json:"kind"`
	CommitSHA string                          `json:"commit_sha"`
	Draft     *PreviewBlueprintDraftV1        `json:"draft"`
	Findings  []PreviewBlueprintDraftFinding  `json:"findings"`
	ReadStats *PreviewBlueprintDraftReadStats `json:"read_stats"`
}

type previewBlueprintFailedWire struct {
	Kind string `json:"kind"`
	Code string `json:"code"`
}

func (outcome PreviewBlueprintDraftOutcome) MarshalJSON() ([]byte, error) {
	switch outcome.Kind {
	case PreviewBlueprintDraftOutcomeDrafted:
		if outcome.Draft == nil || outcome.ReadStats == nil {
			return nil, errors.New("drafted outcome requires draft and read stats")
		}
		findings := outcome.Findings
		if findings == nil {
			findings = []PreviewBlueprintDraftFinding{}
		}
		return marshalPreviewBlueprintDraftJSON(previewBlueprintDraftedWire{Kind: outcome.Kind, CommitSHA: outcome.CommitSHA, Draft: outcome.Draft, Findings: findings, ReadStats: outcome.ReadStats})
	case PreviewBlueprintDraftOutcomeFailed:
		return marshalPreviewBlueprintDraftJSON(previewBlueprintFailedWire{Kind: outcome.Kind, Code: outcome.Code})
	}
	return nil, fmt.Errorf("unsupported preview blueprint draft outcome %q", outcome.Kind)
}

type PreviewBlueprintDraftResultEvent struct {
	Kind string `json:"kind"`
	PreviewBlueprintDraftAuthority
	CommandMessageID string                       `json:"command_message_id"`
	ObservedAt       string                       `json:"observed_at"`
	Outcome          PreviewBlueprintDraftOutcome `json:"outcome"`
}

func PreviewBlueprintDraftCommandDigestTuple(a PreviewBlueprintDraftAuthority) []byte {
	limits := []int{a.Limits.MaxFiles, a.Limits.MaxFileBytes, a.Limits.MaxTotalBytes, a.Limits.MaxReadSeconds}
	raw, _ := marshalPreviewBlueprintDraftJSON([]any{a.AuthorityVersion, a.RequestID, a.AttemptID, a.ProjectID, a.RepositoryID, a.BranchRef, a.LeaseID, a.FencingToken, a.LeaseExpiresAt, limits})
	return raw
}

func PreviewBlueprintDraftCommandDigest(a PreviewBlueprintDraftAuthority) string {
	sum := sha256.Sum256(PreviewBlueprintDraftCommandDigestTuple(a))
	return hex.EncodeToString(sum[:])
}

func PreviewBlueprintDraftCommandMessageID(requestID string) string {
	return previewBlueprintDraftCommandPrefix + requestID
}

func PreviewBlueprintDraftResultEventID(requestID string) string {
	return previewBlueprintDraftResultPrefix + requestID
}

func DecodePreviewBlueprintDraftJSON(raw []byte) (any, error) {
	return decodePreviewBlueprintJSON(raw)
}

func PreviewBlueprintDraftJSONByteLength(value any) (int, error) {
	var out bytes.Buffer
	if err := writePreviewBlueprintCanonicalJSON(&out, value); err != nil {
		return 0, err
	}
	return out.Len(), nil
}

func marshalPreviewBlueprintDraftJSON(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}
