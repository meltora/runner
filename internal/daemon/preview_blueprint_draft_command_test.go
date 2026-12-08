package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/config"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewdraft"
	"github.com/example/app-runner/internal/repo"
	"github.com/example/app-runner/internal/validation"
)

const (
	draftSentinelLive  = "sk_live_DRAFTSENTINEL0123456789"
	draftSentinelPlain = "plain-draft-sentinel-7c2e"
)

func validDraftCommand() v1.CommandPayload {
	a := v1.PreviewBlueprintDraftAuthority{
		AuthorityVersion: v1.PreviewBlueprintDraftAuthorityVersion,
		RequestID:        "12345678-1234-4234-8234-123456789abd",
		AttemptID:        "attempt-draft-1",
		ProjectID:        "project-1",
		RepositoryID:     "repository-1",
		BranchRef:        "refs/heads/main",
		LeaseID:          "lease-draft-1",
		FencingToken:     3,
		LeaseExpiresAt:   time.Now().UTC().Add(2 * time.Minute).Truncate(time.Second).Format(time.RFC3339),
		Limits:           v1.PreviewBlueprintDraftLimitsV1(),
	}
	a.CommandDigest = v1.PreviewBlueprintDraftCommandDigest(a)
	return v1.CommandPayload{Command: v1.CmdPreviewBlueprintDraft, PreviewBlueprintDraft: &a}
}

func redigest(command v1.CommandPayload) v1.CommandPayload {
	a := *command.PreviewBlueprintDraft
	a.CommandDigest = v1.PreviewBlueprintDraftCommandDigest(a)
	command.PreviewBlueprintDraft = &a
	return command
}

func draftEnvelope(command v1.CommandPayload) v1.Envelope {
	return commandEnvelope(v1.PreviewBlueprintDraftCommandMessageID(command.PreviewBlueprintDraft.RequestID), command)
}

func draftDaemon(t *testing.T) (*Daemon, *capturedEvents) {
	t.Helper()
	jr, events := testJobRunner(t)
	d := jr.d
	d.runnerID = "runner-1"
	d.leases.Release("a1")
	d.setSoleActiveJob(nil)
	d.cfg.Repositories = map[string]config.RepositoryConfig{"repository-1": {URL: "https://example.invalid/repository.git"}}
	d.cfg.PreviewBlueprintDraft.Enabled = true
	return d, events
}

func draftSources() repo.PreviewDraftSources {
	return repo.PreviewDraftSources{
		CommitSHA: strings.Repeat("b", 40),
		Files: []previewdraft.SourceFile{
			{Path: "package.json", Content: []byte(`{"scripts":{"build":"next build","start":"next start"}}`)},
			{Path: "pnpm-lock.yaml", Content: []byte("lockfileVersion: '9.0'\n")},
			{Path: "Dockerfile", Content: []byte("FROM node:20\nEXPOSE 3000\n")},
			{Path: ".env.example", Content: []byte("DATABASE_URL=postgres://u:" + draftSentinelLive + "@db/x\nJWT_SECRET=" + draftSentinelPlain + "\n")},
			{Path: "compose.yaml", Content: []byte("services:\n  db:\n    image: postgres:16\n    environment:\n      POSTGRES_PASSWORD: " + draftSentinelPlain + "\n")},
		},
		Present:         []string{},
		SymlinksSkipped: 2,
		FilesSkipped:    1,
	}
}

type recordedDraftRead struct {
	mu         sync.Mutex
	calls      int
	options    repo.PreviewDraftReadOptions
	credential *repo.GitHTTPSCredential
}

func (r *recordedDraftRead) reader(sources repo.PreviewDraftSources, result error) previewBlueprintDraftReadFunc {
	return func(_ context.Context, _, _ string, credential *repo.GitHTTPSCredential, options repo.PreviewDraftReadOptions) (repo.PreviewDraftSources, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.calls++
		r.options = options
		if credential != nil {
			copied := *credential
			r.credential = &copied
		}
		return sources, result
	}
}

func (r *recordedDraftRead) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func runDraft(t *testing.T, d *Daemon, env v1.Envelope) {
	t.Helper()
	if err := d.OnCommand(context.Background(), env); err != nil {
		t.Fatal(err)
	}
	d.agentConfigScanCommands.Wait()
}

func storedDraftResult(t *testing.T, d *Daemon, commandID string) (v1.PreviewBlueprintDraftResultEvent, []byte) {
	t.Helper()
	requestID := strings.TrimPrefix(commandID, "preview-blueprint-draft-command-")
	record, ok, err := d.journal.LoadRecord(context.Background(), v1.PreviewBlueprintDraftResultEventID(requestID))
	if err != nil || !ok {
		t.Fatalf("missing durable draft result: %v", err)
	}
	var env struct {
		ID      string          `json:"id"`
		Type    v1.MessageType  `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(record.Payload, &env); err != nil {
		t.Fatal(err)
	}
	if env.ID != v1.PreviewBlueprintDraftResultEventID(requestID) || env.Type != v1.TypeEvent {
		t.Fatalf("envelope id=%s type=%s", env.ID, env.Type)
	}
	event, err := validation.ParsePreviewBlueprintDraftResultEvent(env.Payload)
	if err != nil {
		t.Fatalf("stored draft result fails the Go validator: %v\n%s", err, env.Payload)
	}
	return event, record.Payload
}

func hasStoredDraftResult(t *testing.T, d *Daemon, requestID string) bool {
	t.Helper()
	_, ok, err := d.journal.LoadRecord(context.Background(), v1.PreviewBlueprintDraftResultEventID(requestID))
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func draftReceipt(t *testing.T, d *Daemon, env v1.Envelope) journal.CommandReceipt {
	t.Helper()
	raw, _ := json.Marshal(env)
	digest, err := commandContentDigest(env.Payload)
	if err != nil {
		t.Fatal(err)
	}
	receipt, _, err := d.journal.ReceiveCommand(context.Background(), journal.Record{ID: env.ID, Kind: journal.KindCommand, Payload: raw, CreatedAt: time.Now()}, digest)
	if err != nil {
		t.Fatal(err)
	}
	return receipt
}

func TestPreviewBlueprintDraftBoundaryRejectsSmuggledAuthority(t *testing.T) {
	c := validDraftCommand()
	if err := validatePreviewBlueprintDraftCommandBoundary(c); err != nil {
		t.Fatal(err)
	}
	c.JobID = "job-1"
	if validatePreviewBlueprintDraftCommandBoundary(c) == nil {
		t.Fatal("job authority accepted")
	}
	c = validDraftCommand()
	c.PreviewBlueprintDraft = nil
	if validatePreviewBlueprintDraftCommandBoundary(c) == nil {
		t.Fatal("missing authority accepted")
	}
	c = validDraftCommand()
	c.Command = v1.CmdResumeRunner
	if validatePreviewBlueprintDraftCommandBoundary(c) == nil {
		t.Fatal("cross-command authority accepted")
	}
	raw, _ := json.Marshal(v1.CommandPayload{Command: v1.CmdResumeRunner, PreviewBlueprintDraft: validDraftCommand().PreviewBlueprintDraft})
	var smuggled map[string]any
	_ = json.Unmarshal(raw, &smuggled)
	if _, err := decodeCommandPayload(smuggled); err == nil {
		t.Fatal("draft authority accepted on another command")
	}
	scan := validScanCommand()
	scan.PreviewBlueprintDraft = validDraftCommand().PreviewBlueprintDraft
	if validateAgentConfigScanCommandBoundary(scan) == nil {
		t.Fatal("draft authority accepted on a scan")
	}
}

func TestPreviewBlueprintDraftRefusedCommandIsInvalidWithoutAnEvent(t *testing.T) {
	mutate := func(change func(map[string]any, map[string]any)) any {
		raw, _ := json.Marshal(validDraftCommand())
		var payload map[string]any
		_ = json.Unmarshal(raw, &payload)
		change(payload, payload["preview_blueprint_draft"].(map[string]any))
		return payload
	}
	cases := map[string]func() v1.Envelope{
		"digest mismatch": func() v1.Envelope {
			c := validDraftCommand()
			c.PreviewBlueprintDraft.ProjectID = "project-2"
			return draftEnvelope(c)
		},
		"limits differ": func() v1.Envelope {
			c := validDraftCommand()
			c.PreviewBlueprintDraft.Limits.MaxFiles = 201
			return draftEnvelope(redigest(c))
		},
		"unknown authority field": func() v1.Envelope {
			return commandEnvelope(v1.PreviewBlueprintDraftCommandMessageID(validDraftCommand().PreviewBlueprintDraft.RequestID), mutate(func(_ map[string]any, a map[string]any) { a["extra"] = "x" }))
		},
		"unknown limits field": func() v1.Envelope {
			return commandEnvelope(v1.PreviewBlueprintDraftCommandMessageID(validDraftCommand().PreviewBlueprintDraft.RequestID), mutate(func(_ map[string]any, a map[string]any) { a["limits"].(map[string]any)["max_depth"] = float64(3) }))
		},
		"unknown payload field": func() v1.Envelope {
			return commandEnvelope(v1.PreviewBlueprintDraftCommandMessageID(validDraftCommand().PreviewBlueprintDraft.RequestID), mutate(func(p map[string]any, _ map[string]any) { p["reason"] = "" }))
		},
		"uppercase request id": func() v1.Envelope {
			c := validDraftCommand()
			c.PreviewBlueprintDraft.RequestID = strings.ToUpper(c.PreviewBlueprintDraft.RequestID)
			return draftEnvelope(redigest(c))
		},
		"wrong envelope id": func() v1.Envelope {
			env := draftEnvelope(validDraftCommand())
			env.ID = "preview-blueprint-draft-command-other"
			return env
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			d, events := draftDaemon(t)
			recorded := &recordedDraftRead{}
			d.previewBlueprintDraftReader = recorded.reader(draftSources(), nil)
			env := build()
			runDraft(t, d, env)
			receipt := draftReceipt(t, d, env)
			if receipt.AckStatus != "rejected" || receipt.AckReasonCode != v1.CommandAckReasonInvalidCommand {
				t.Fatalf("receipt=%+v", receipt)
			}
			if recorded.count() != 0 || len(events.byKind(v1.EventPreviewBlueprintDraftResult)) != 0 || hasStoredDraftResult(t, d, validDraftCommand().PreviewBlueprintDraft.RequestID) {
				t.Fatal("refused command was read or produced an event")
			}
		})
	}
}

func TestPreviewBlueprintDraftOptionOffIsUnsupported(t *testing.T) {
	d, events := draftDaemon(t)
	d.cfg.PreviewBlueprintDraft.Enabled = false
	recorded := &recordedDraftRead{}
	d.previewBlueprintDraftReader = recorded.reader(draftSources(), nil)
	env := draftEnvelope(validDraftCommand())
	runDraft(t, d, env)
	receipt := draftReceipt(t, d, env)
	if receipt.AckReasonCode != v1.CommandAckReasonUnsupportedCommand || recorded.count() != 0 || len(events.byKind(v1.EventPreviewBlueprintDraftResult)) != 0 {
		t.Fatalf("option off executed: %+v", receipt)
	}
}

func TestPreviewBlueprintDraftUnsupportedPlatformIsUnsupported(t *testing.T) {
	d, _ := draftDaemon(t)
	d.agentConfigScanPlatform = "windows"
	recorded := &recordedDraftRead{}
	d.previewBlueprintDraftReader = recorded.reader(draftSources(), nil)
	env := draftEnvelope(validDraftCommand())
	runDraft(t, d, env)
	if receipt := draftReceipt(t, d, env); receipt.AckReasonCode != v1.CommandAckReasonUnsupportedCommand || recorded.count() != 0 {
		t.Fatalf("unsupported platform executed: %+v", receipt)
	}
}

func TestPreviewBlueprintDraftAdmissionSharesTheScanSlot(t *testing.T) {
	cases := map[string]struct {
		change func(*testing.T, *Daemon, *v1.PreviewBlueprintDraftAuthority)
		reason v1.CommandAckReasonCode
	}{
		"paused":   {func(_ *testing.T, d *Daemon, _ *v1.PreviewBlueprintDraftAuthority) { d.paused.Store(true) }, v1.CommandAckReasonRunnerPaused},
		"draining": {func(_ *testing.T, d *Daemon, _ *v1.PreviewBlueprintDraftAuthority) { d.updateDrain = &pendingUpdate{} }, v1.CommandAckReasonRunnerDraining},
		"job": {func(_ *testing.T, d *Daemon, _ *v1.PreviewBlueprintDraftAuthority) {
			d.setSoleActiveJob(&jobRunner{job: v1.JobSpec{AttemptID: "attempt-busy"}})
		}, v1.CommandAckReasonRunnerBusy},
		"proposal": {func(_ *testing.T, d *Daemon, _ *v1.PreviewBlueprintDraftAuthority) { d.workIntakeProposalActive = true }, v1.CommandAckReasonRunnerBusy},
		"scan running": {func(t *testing.T, d *Daemon, _ *v1.PreviewBlueprintDraftAuthority) {
			_, finish, err := d.beginAgentConfigScan(context.Background(), *validScanCommand().AgentConfigScan)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(finish)
		}, v1.CommandAckReasonRunnerBusy},
		"expired": {func(_ *testing.T, _ *Daemon, a *v1.PreviewBlueprintDraftAuthority) {
			a.LeaseExpiresAt = time.Now().Add(-time.Second).UTC().Format(time.RFC3339)
		}, v1.CommandAckReasonLeaseRejected},
		"unbounded": {func(_ *testing.T, _ *Daemon, a *v1.PreviewBlueprintDraftAuthority) {
			a.LeaseExpiresAt = time.Now().Add(11 * time.Minute).UTC().Format(time.RFC3339)
		}, v1.CommandAckReasonLeaseRejected},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d, events := draftDaemon(t)
			recorded := &recordedDraftRead{}
			d.previewBlueprintDraftReader = recorded.reader(draftSources(), nil)
			c := validDraftCommand()
			tc.change(t, d, c.PreviewBlueprintDraft)
			env := draftEnvelope(redigest(c))
			runDraft(t, d, env)
			receipt := draftReceipt(t, d, env)
			if receipt.AckStatus != "rejected" || receipt.AckReasonCode != tc.reason || recorded.count() != 0 || len(events.byKind(v1.EventPreviewBlueprintDraftResult)) != 0 {
				t.Fatalf("receipt=%+v reads=%d", receipt, recorded.count())
			}
		})
	}
	d, _ := draftDaemon(t)
	ctx, finish, err := d.beginPreviewBlueprintDraft(context.Background(), *validDraftCommand().PreviewBlueprintDraft)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.beginAgentConfigScan(context.Background(), *validScanCommand().AgentConfigScan); err == nil {
		t.Fatal("scan admitted while a draft holds the slot")
	}
	d.stopAgentConfigScan(errAgentConfigScanStopped)
	if !errors.Is(context.Cause(ctx), errAgentConfigScanStopped) {
		t.Fatal("stop did not cancel the draft")
	}
	finish()
	if _, finish, err = d.beginAgentConfigScan(context.Background(), *validScanCommand().AgentConfigScan); err != nil {
		t.Fatal("draft did not release the slot")
	}
	finish()
}

func TestPreviewBlueprintDraftSendsOneValidatedResultAndReplayIsANoOp(t *testing.T) {
	d, events := draftDaemon(t)
	recorded := &recordedDraftRead{}
	d.previewBlueprintDraftReader = recorded.reader(draftSources(), nil)
	c := validDraftCommand()
	env := draftEnvelope(c)
	runDraft(t, d, env)
	if receipt := draftReceipt(t, d, env); receipt.AckStatus != "accepted" || receipt.ID != env.ID {
		t.Fatalf("receipt=%+v", receipt)
	}
	event, _ := storedDraftResult(t, d, env.ID)
	if event.Kind != v1.EventPreviewBlueprintDraftResult || event.PreviewBlueprintDraftAuthority != *c.PreviewBlueprintDraft || event.CommandMessageID != env.ID {
		t.Fatalf("event=%+v", event)
	}
	outcome := event.Outcome
	if outcome.Kind != v1.PreviewBlueprintDraftOutcomeDrafted || outcome.CommitSHA != strings.Repeat("b", 40) || outcome.Draft == nil || outcome.Draft.App == nil || outcome.Draft.App.Port != 3000 {
		t.Fatalf("outcome=%+v", outcome)
	}
	wantStats := v1.PreviewBlueprintDraftReadStats{FilesRead: 5, SymlinksSkipped: 2, FilesSkipped: 1}
	for _, file := range draftSources().Files {
		wantStats.BytesRead += len(file.Content)
	}
	if *outcome.ReadStats != wantStats {
		t.Fatalf("read stats=%+v want %+v", *outcome.ReadStats, wantStats)
	}
	if recorded.options.ReadDeadline != 30*time.Second {
		t.Fatalf("read deadline=%s", recorded.options.ReadDeadline)
	}
	observed, _ := validation.AgentConfigScanTimestamp(event.ObservedAt)
	lease, _ := validation.AgentConfigScanTimestamp(event.LeaseExpiresAt)
	if observed.After(lease) {
		t.Fatal("observed_at after the lease")
	}
	runDraft(t, d, env)
	if recorded.count() != 1 || len(events.byKind(v1.EventPreviewBlueprintDraftResult)) != 1 {
		t.Fatalf("replay read=%d events=%d", recorded.count(), len(events.byKind(v1.EventPreviewBlueprintDraftResult)))
	}
	changed := c
	authority := *c.PreviewBlueprintDraft
	authority.BranchRef = "refs/heads/other"
	changed.PreviewBlueprintDraft = &authority
	conflict := env
	conflict.Payload = redigest(changed)
	runDraft(t, d, conflict)
	if recorded.count() != 1 || len(events.byKind(v1.EventPreviewBlueprintDraftResult)) != 1 {
		t.Fatal("changed content was read again")
	}
	digest, _ := commandContentDigest(conflict.Payload)
	raw, _ := json.Marshal(conflict)
	if _, _, err := d.journal.ReceiveCommand(context.Background(), journal.Record{ID: env.ID, Kind: journal.KindCommand, Payload: raw, CreatedAt: time.Now()}, digest); !errors.Is(err, journal.ErrCommandContentConflict) {
		t.Fatalf("same id with different content is not a conflict: %v", err)
	}
}

func TestPreviewBlueprintDraftRestartAfterTheResultSendsNoSecondEvent(t *testing.T) {
	d, events := draftDaemon(t)
	recorded := &recordedDraftRead{}
	d.previewBlueprintDraftReader = recorded.reader(draftSources(), nil)
	c := validDraftCommand()
	env := draftEnvelope(c)
	a := *c.PreviewBlueprintDraft
	event := previewBlueprintDraftResultEvent(a, env.ID, previewBlueprintDraftFailure(v1.PreviewBlueprintDraftFailedNothingDetected))
	if _, err := d.sendEventWithStableID(context.Background(), v1.PreviewBlueprintDraftResultEventID(a.RequestID), event); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(env)
	digest, _ := commandContentDigest(c)
	if _, _, err := d.journal.ReceiveCommand(context.Background(), journal.Record{ID: env.ID, Kind: journal.KindCommand, Payload: raw, CreatedAt: time.Now()}, digest); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.journal.ClaimCommand(context.Background(), env.ID, "previous-owner"); err != nil {
		t.Fatal(err)
	}
	before := len(events.byKind(v1.EventPreviewBlueprintDraftResult))
	runDraft(t, d, env)
	if recorded.count() != 0 || len(events.byKind(v1.EventPreviewBlueprintDraftResult)) != before {
		t.Fatal("replay after restart read or sent a second event")
	}
	if receipt := draftReceipt(t, d, env); receipt.AckStatus != "accepted" {
		t.Fatalf("receipt=%+v", receipt)
	}
	stored, _ := storedDraftResult(t, d, env.ID)
	if stored.Outcome.Code != v1.PreviewBlueprintDraftFailedNothingDetected {
		t.Fatalf("stored result changed: %+v", stored.Outcome)
	}
}

func TestPreviewBlueprintDraftUncertainRecoveryDoesNotRepeatGit(t *testing.T) {
	d, _ := draftDaemon(t)
	recorded := &recordedDraftRead{}
	d.previewBlueprintDraftReader = recorded.reader(draftSources(), nil)
	c := validDraftCommand()
	env := draftEnvelope(c)
	raw, _ := json.Marshal(env)
	digest, _ := commandContentDigest(c)
	if _, _, err := d.journal.ReceiveCommand(context.Background(), journal.Record{ID: env.ID, Kind: journal.KindCommand, Payload: raw, CreatedAt: time.Now()}, digest); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.journal.ClaimCommand(context.Background(), env.ID, "previous-owner"); err != nil {
		t.Fatal(err)
	}
	runDraft(t, d, env)
	stored, _ := storedDraftResult(t, d, env.ID)
	if recorded.count() != 0 || stored.Outcome.Code != v1.PreviewBlueprintDraftFailedInterrupted {
		t.Fatalf("reads=%d outcome=%+v", recorded.count(), stored.Outcome)
	}
}

func TestPreviewBlueprintDraftFailureCodes(t *testing.T) {
	sha256Commit := draftSources()
	sha256Commit.CommitSHA = strings.Repeat("c", 64)
	cases := []struct {
		name    string
		url     string
		cred    *v1.ProviderCredential
		sources repo.PreviewDraftSources
		err     error
		code    string
		reads   int
	}{
		{"invalid input", "", nil, repo.PreviewDraftSources{}, repo.ErrScanInvalidInput, v1.PreviewBlueprintDraftFailedRepositoryUnavailable, 1},
		{"git failure", "", nil, repo.PreviewDraftSources{}, errors.New("private transport diagnostic"), v1.PreviewBlueprintDraftFailedCheckoutFailed, 1},
		{"limit", "", nil, repo.PreviewDraftSources{}, previewdraft.ErrLimit, v1.PreviewBlueprintDraftFailedLimitExceeded, 1},
		{"read deadline", "", nil, repo.PreviewDraftSources{}, repo.ErrPreviewDraftReadDeadline, v1.PreviewBlueprintDraftFailedDeadlineExceeded, 1},
		{"nothing detected", "", nil, repo.PreviewDraftSources{CommitSHA: strings.Repeat("d", 40)}, nil, v1.PreviewBlueprintDraftFailedNothingDetected, 1},
		{"sha-256 commit", "", nil, sha256Commit, nil, v1.PreviewBlueprintDraftFailedCheckoutFailed, 1},
		{"detector limit", "", nil, repo.PreviewDraftSources{CommitSHA: strings.Repeat("d", 40), Files: []previewdraft.SourceFile{{Path: "package.json", Content: []byte(strings.Repeat("[", 40))}, {Path: "compose.yaml", Content: []byte("services:\n  a: !custom x\n")}}}, nil, v1.PreviewBlueprintDraftFailedLimitExceeded, 1},
		{"expiring credential", "https://github.com/acme/api.git", repositoryReadCredential(time.Now().Add(30 * time.Second)), draftSources(), nil, v1.PreviewBlueprintDraftFailedRepositoryCredentialUnavailable, 0},
		{"remote asks without credential", "https://github.com/acme/api.git", nil, repo.PreviewDraftSources{}, errors.Join(repo.ErrScanUnavailable, repo.ErrRepositoryCredentialUnavailable), v1.PreviewBlueprintDraftFailedRepositoryCredentialUnavailable, 1},
		{"credential rejected", "https://github.com/acme/api.git", repositoryReadCredential(time.Now().Add(time.Hour)), repo.PreviewDraftSources{}, errors.Join(repo.ErrScanUnavailable, repo.ErrRepositoryAccessDenied), v1.PreviewBlueprintDraftFailedRepositoryAccessDenied, 1},
		{"non-github auth failure", "", nil, repo.PreviewDraftSources{}, errors.Join(repo.ErrScanUnavailable, repo.ErrRepositoryAccessDenied), v1.PreviewBlueprintDraftFailedCheckoutFailed, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, events := draftDaemon(t)
			if tc.url != "" {
				d.cfg.Repositories = map[string]config.RepositoryConfig{"repository-1": {URL: tc.url}}
				d.cfg.SourcePublicationInstallations = map[string]config.SourcePublicationInstallationConfig{"installation-1": {Provider: "github"}}
			}
			recorded := &recordedDraftRead{}
			d.previewBlueprintDraftReader = recorded.reader(tc.sources, tc.err)
			env := draftEnvelope(validDraftCommand())
			env.ProviderCredential = tc.cred
			runDraft(t, d, env)
			event, raw := storedDraftResult(t, d, env.ID)
			if event.Outcome.Kind != v1.PreviewBlueprintDraftOutcomeFailed || event.Outcome.Code != tc.code || event.Outcome.Draft != nil || recorded.count() != tc.reads {
				t.Fatalf("outcome=%+v reads=%d", event.Outcome, recorded.count())
			}
			if len(events.byKind(v1.EventPreviewBlueprintDraftResult)) != 1 {
				t.Fatal("expected exactly one result event")
			}
			if strings.Contains(string(raw), "private transport diagnostic") || strings.Contains(string(raw), repositoryReadToken) {
				t.Fatal("result carries detail")
			}
		})
	}
	t.Run("repository not configured", func(t *testing.T) {
		d, _ := draftDaemon(t)
		d.cfg.Repositories = nil
		recorded := &recordedDraftRead{}
		d.previewBlueprintDraftReader = recorded.reader(draftSources(), nil)
		env := draftEnvelope(validDraftCommand())
		runDraft(t, d, env)
		event, _ := storedDraftResult(t, d, env.ID)
		if event.Outcome.Code != v1.PreviewBlueprintDraftFailedRepositoryUnavailable || recorded.count() != 0 {
			t.Fatalf("outcome=%+v", event.Outcome)
		}
	})
}

func TestPreviewBlueprintDraftStopPauseCancelAndDeadline(t *testing.T) {
	blocking := func(started chan<- struct{}) previewBlueprintDraftReadFunc {
		return func(ctx context.Context, _, _ string, _ *repo.GitHTTPSCredential, _ repo.PreviewDraftReadOptions) (repo.PreviewDraftSources, error) {
			close(started)
			<-ctx.Done()
			return draftSources(), nil
		}
	}
	for _, tc := range []struct {
		name string
		act  func(*testing.T, *Daemon)
		code string
	}{
		{"emergency stop", func(t *testing.T, d *Daemon) {
			if err := d.OnCommand(context.Background(), commandEnvelope("stop-1", v1.CommandPayload{Command: v1.CmdEmergencyStop})); err != nil {
				t.Fatal(err)
			}
		}, v1.PreviewBlueprintDraftFailedStopped},
		{"pause", func(t *testing.T, d *Daemon) {
			if err := os.Chmod(d.cfg.StateDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := d.Pause(); err != nil {
				t.Fatal(err)
			}
		}, v1.PreviewBlueprintDraftFailedStopped},
		{"shutdown", func(_ *testing.T, d *Daemon) { d.stopAgentConfigScan(context.Canceled) }, v1.PreviewBlueprintDraftFailedInterrupted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, events := draftDaemon(t)
			started := make(chan struct{})
			d.previewBlueprintDraftReader = blocking(started)
			env := draftEnvelope(validDraftCommand())
			if err := d.OnCommand(context.Background(), env); err != nil {
				t.Fatal(err)
			}
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("draft never started")
			}
			tc.act(t, d)
			d.agentConfigScanCommands.Wait()
			event, _ := storedDraftResult(t, d, env.ID)
			if event.Outcome.Code != tc.code || len(events.byKind(v1.EventPreviewBlueprintDraftResult)) != 1 {
				t.Fatalf("outcome=%+v", event.Outcome)
			}
		})
	}
	t.Run("lease deadline", func(t *testing.T) {
		d, events := draftDaemon(t)
		started := make(chan struct{})
		d.previewBlueprintDraftReader = blocking(started)
		c := validDraftCommand()
		c.PreviewBlueprintDraft.LeaseExpiresAt = time.Now().UTC().Add(2 * time.Second).Truncate(time.Second).Format(time.RFC3339)
		env := draftEnvelope(redigest(c))
		runDraft(t, d, env)
		event, _ := storedDraftResult(t, d, env.ID)
		if event.Outcome.Code != v1.PreviewBlueprintDraftFailedDeadlineExceeded || event.ObservedAt > event.LeaseExpiresAt || len(events.byKind(v1.EventPreviewBlueprintDraftResult)) != 1 {
			t.Fatalf("event=%+v", event)
		}
	})
	t.Run("late success is clamped", func(t *testing.T) {
		a := *validDraftCommand().PreviewBlueprintDraft
		a.LeaseExpiresAt = time.Now().Add(-time.Second).UTC().Truncate(time.Second).Format(time.RFC3339)
		sources := draftSources()
		draft, findings, err := previewdraft.Draft(sources.Files, sources.Present)
		if err != nil {
			t.Fatal(err)
		}
		event := previewBlueprintDraftResultEvent(a, v1.PreviewBlueprintDraftCommandMessageID(a.RequestID), v1.PreviewBlueprintDraftOutcome{Kind: v1.PreviewBlueprintDraftOutcomeDrafted, CommitSHA: strings.Repeat("a", 40), Draft: &draft, Findings: findings, ReadStats: &v1.PreviewBlueprintDraftReadStats{}})
		if event.Outcome.Code != v1.PreviewBlueprintDraftFailedDeadlineExceeded || event.Outcome.Draft != nil || event.ObservedAt != a.LeaseExpiresAt {
			t.Fatalf("late result escaped the lease: %+v", event)
		}
	})
	t.Run("stop before finalization discards success", func(t *testing.T) {
		d, _ := draftDaemon(t)
		ctx, finish, err := d.beginPreviewBlueprintDraft(context.Background(), *validDraftCommand().PreviewBlueprintDraft)
		if err != nil {
			t.Fatal(err)
		}
		d.stopAgentConfigScan(errAgentConfigScanStopped)
		outcome := d.finalizePreviewBlueprintDraft(ctx, v1.PreviewBlueprintDraftOutcome{Kind: v1.PreviewBlueprintDraftOutcomeDrafted})
		finish()
		if outcome.Code != v1.PreviewBlueprintDraftFailedStopped {
			t.Fatalf("outcome=%+v", outcome)
		}
	})
}

func TestPreviewBlueprintDraftLeavesNoSecretInEventsJournalOrLogs(t *testing.T) {
	d, events := draftDaemon(t)
	logs := &bytes.Buffer{}
	d.logger = slog.New(slog.NewTextHandler(&lockedWriter{buffer: logs}, &slog.HandlerOptions{Level: slog.LevelDebug}))
	d.cfg.Repositories = map[string]config.RepositoryConfig{"repository-1": {URL: "https://github.com/acme/api.git"}}
	d.cfg.SourcePublicationInstallations = map[string]config.SourcePublicationInstallationConfig{"installation-1": {Provider: "github"}}
	recorded := &recordedDraftRead{}
	d.previewBlueprintDraftReader = recorded.reader(draftSources(), nil)
	env := draftEnvelope(validDraftCommand())
	env.ProviderCredential = repositoryReadCredential(time.Now().Add(time.Hour))
	runDraft(t, d, env)
	event, raw := storedDraftResult(t, d, env.ID)
	if event.Outcome.Kind != v1.PreviewBlueprintDraftOutcomeDrafted || recorded.credential == nil || recorded.credential.Password != repositoryReadToken {
		t.Fatalf("outcome=%+v credential=%v", event.Outcome, recorded.credential != nil)
	}
	if !slices.ContainsFunc(event.Outcome.Findings, func(f v1.PreviewBlueprintDraftFinding) bool {
		return f.Kind == "secret_value_not_copied"
	}) {
		t.Fatal("secret values were not reported as not copied")
	}
	sent, err := json.Marshal(events.byKind(v1.EventPreviewBlueprintDraftResult))
	if err != nil {
		t.Fatal(err)
	}
	command, found, err := d.journal.LoadRecord(context.Background(), env.ID)
	if err != nil || !found {
		t.Fatalf("command record missing: %v", err)
	}
	if strings.Contains(string(command.Payload), "provider_credential") {
		t.Fatal("journal command record carries the provider credential")
	}
	if err := d.journal.Close(); err != nil {
		t.Fatal(err)
	}
	var stateBytes bytes.Buffer
	_ = filepath.WalkDir(d.cfg.StateDir, func(path string, entry os.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			content, readErr := os.ReadFile(path)
			if readErr == nil {
				stateBytes.Write(content)
			}
		}
		return nil
	})
	for _, sentinel := range []string{draftSentinelLive, draftSentinelPlain, repositoryReadToken} {
		for name, haystack := range map[string]string{"event": string(sent), "stored event": string(raw), "state": stateBytes.String(), "logs": logs.String()} {
			if strings.Contains(haystack, sentinel) {
				t.Fatalf("%s carries a sentinel", name)
			}
		}
	}
}

func TestPreviewBlueprintDraftCapabilityIsPublishedOnlyWhenEnabled(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		d, events, _ := reloadTestDaemon(t)
		d.cfg.Repositories = map[string]config.RepositoryConfig{"repo-1": {URL: "https://github.com/acme/api.git"}}
		d.cfg.PreviewBlueprintDraft.Enabled = enabled
		if err := d.publishCapability(context.Background()); err != nil {
			t.Fatal(err)
		}
		manifests := publishedManifests(t, events)
		if len(manifests) != 1 {
			t.Fatalf("manifests=%d", len(manifests))
		}
		advertised := slices.Contains(manifests[0].ProtocolFeatures, v1.PreviewBlueprintDraftProtocolFeature)
		if manifests[0].AgentConfigScanTransportVersion == "" {
			t.Skip("git is not available on this host")
		}
		if advertised != enabled {
			t.Fatalf("enabled=%v advertised=%v", enabled, advertised)
		}
	}
}
