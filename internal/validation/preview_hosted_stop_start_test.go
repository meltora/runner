package validation

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const hostedPreviewStopStartVectorsPath = "../../api/runner/v1/testdata/hosted_preview_stop_start_v1_vectors.json"

func readHostedStopStartVectors(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(hostedPreviewStopStartVectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]json.RawMessage
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	return file
}

func hostedStopStartVectorOperation(t *testing.T, name string) v1.PreviewLifecycleOperation {
	t.Helper()
	var vector struct {
		Input    v1.PreviewLifecycleOperation `json:"input"`
		Expected struct {
			CommitSetDigest       string `json:"commit_set_digest"`
			ResourceBindingDigest string `json:"resource_binding_digest"`
			OperationDigest       string `json:"operation_digest"`
			CommandDigest         string `json:"command_digest"`
		} `json:"expected"`
	}
	if err := json.Unmarshal(readHostedStopStartVectors(t)[name], &vector); err != nil {
		t.Fatal(err)
	}
	operation := vector.Input
	operation.CommitSetDigest = vector.Expected.CommitSetDigest
	operation.ResourceBindingDigest = vector.Expected.ResourceBindingDigest
	operation.OperationDigest = vector.Expected.OperationDigest
	operation.CommandDigest = vector.Expected.CommandDigest
	return operation
}

func hostedStopStartVectorEvent(t *testing.T, name string) v1.PreviewLifecycleResultEvent {
	t.Helper()
	var vector struct {
		Event v1.PreviewLifecycleResultEvent `json:"event"`
	}
	if err := json.Unmarshal(readHostedStopStartVectors(t)[name], &vector); err != nil {
		t.Fatal(err)
	}
	return vector.Event
}

func TestPreviewHostedLifecycleOperationAcceptsTheAppStopAndStartVectors(t *testing.T) {
	for _, name := range []string{"stop-request", "start-request"} {
		t.Run(name, func(t *testing.T) {
			operation := hostedStopStartVectorOperation(t, name)
			if err := PreviewHostedLifecycleOperation(operation); err != nil {
				t.Fatalf("app vector rejected: %v", err)
			}
		})
	}
}

func TestPreviewHostedLifecycleOperationRefusesMalformedStopAndStart(t *testing.T) {
	desired := time.Date(2030, 8, 15, 18, 0, 0, 0, time.UTC)
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
		t.Run(string(action), func(t *testing.T) {
			operation := validPreviewHostedLifecycleOperation(action)
			if err := PreviewHostedLifecycleOperation(operation); err != nil {
				t.Fatalf("sealed %s rejected: %v", action, err)
			}
			withDesired := operation
			withDesired.DesiredExpiresAt = &desired
			if PreviewHostedLifecycleOperation(sealPreviewHostedLifecycleOperation(withDesired)) == nil {
				t.Fatalf("%s with desired_expires_at accepted", action)
			}
		})
	}
	for _, action := range []v1.PreviewLifecycleAction{"restart", "pause", "", "STOP"} {
		operation := validPreviewHostedLifecycleOperation(v1.PreviewLifecycleStop)
		operation.Action = action
		if PreviewHostedLifecycleOperation(sealPreviewHostedLifecycleOperation(operation)) == nil {
			t.Fatalf("unknown action %q accepted", action)
		}
	}
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
		external := validPreviewLifecycleOperation(v1.PreviewLifecycleDestroy)
		external.Action = action
		external.OperationDigest = v1.PreviewLifecycleOperationDigest(external)
		external.CommandDigest = v1.PreviewLifecycleCommandDigest(external)
		err := PreviewLifecycleOperation(external)
		if err == nil || !strings.Contains(err.Error(), "action is invalid") {
			t.Fatalf("job preview lifecycle %s err = %v", action, err)
		}
	}
}

func TestPreviewHostedLifecycleResultEventAcceptsTheAppStopAndStartResults(t *testing.T) {
	for _, name := range []string{"stop-result-succeeded", "start-result-passed", "start-result-failed-check"} {
		t.Run(name, func(t *testing.T) {
			if err := PreviewHostedLifecycleResultEvent(hostedStopStartVectorEvent(t, name)); err != nil {
				t.Fatalf("app result rejected: %v", err)
			}
		})
	}
}

func stopStartResult(operation v1.PreviewLifecycleOperation, state v1.PreviewLifecycleResourceState) v1.PreviewLifecycleResultEvent {
	return v1.PreviewLifecycleResultEvent{
		Kind:                            v1.EventPreviewLifecycleResult,
		PreviewLifecycleResultAuthority: v1.PreviewLifecycleResultAuthorityFromOperation(operation),
		CommandMessageID:                "preview-lifecycle-command-" + strings.Repeat("f", 64),
		ObservedAt:                      operation.LeaseExpiresAt.Add(-time.Minute),
		Outcome: v1.PreviewLifecycleResultOutcome{
			Kind: v1.PreviewLifecycleSucceeded, ControllerReceiptDigest: strings.Repeat("9", 64),
			ResourceBindingDigest: operation.ResourceBindingDigest, ResourceState: &state,
		},
	}
}

func startChecks(observedAt time.Time, ids ...string) []v1.PreviewLifecycleStartCheck {
	checks := make([]v1.PreviewLifecycleStartCheck, len(ids))
	for index, id := range ids {
		checks[index] = v1.PreviewLifecycleStartCheck{CheckID: id, Status: v1.PreviewLifecycleStartCheckPassed, ObservedAt: observedAt}
	}
	return checks
}

func TestPreviewHostedLifecycleResultEventStopAndStartRules(t *testing.T) {
	stop := validPreviewHostedLifecycleOperation(v1.PreviewLifecycleStop)
	start := validPreviewHostedLifecycleOperation(v1.PreviewLifecycleStart)
	resultAt := start.LeaseExpiresAt.Add(-time.Minute)
	checkAt := resultAt.Add(-30 * time.Second)
	blueprint := start.Blueprint
	expires := start.CurrentEffectiveExpiresAt
	manyIDs := func(count int) []string {
		ids := make([]string, count)
		for index := range ids {
			ids[index] = "check-" + string(rune('a'+index/26)) + string(rune('a'+index%26))
		}
		return ids
	}
	started := func(change func(*v1.PreviewLifecycleResourceState)) v1.PreviewLifecycleResourceState {
		state := v1.PreviewLifecycleResourceState{Kind: v1.PreviewLifecycleResourceStarted, Checks: startChecks(checkAt, "home", "login")}
		change(&state)
		return state
	}
	stopped := func(change func(*v1.PreviewLifecycleResourceState)) v1.PreviewLifecycleResourceState {
		state := v1.PreviewLifecycleResourceState{Kind: v1.PreviewLifecycleResourceStopped}
		change(&state)
		return state
	}
	same := func(*v1.PreviewLifecycleResourceState) {}
	cases := map[string]struct {
		event    v1.PreviewLifecycleResultEvent
		accepted bool
	}{
		"stop stopped":  {stopStartResult(stop, stopped(same)), true},
		"start started": {stopStartResult(start, started(same)), true},
		"start 32 checks": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks = startChecks(checkAt, manyIDs(32)...)
		})), true},
		"start unsorted unique checks": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks = startChecks(checkAt, "login", "home")
		})), true},
		"start check observed at result time": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks = startChecks(resultAt, "home")
		})), true},
		"start one failed check": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks[1].Status = v1.PreviewLifecycleStartCheckFailed
		})), true},
		"stop with checks": {stopStartResult(stop, stopped(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks = startChecks(checkAt, "home")
		})), false},
		"stop with kind started": {stopStartResult(stop, started(same)), false},
		"stop with kind active":  {stopStartResult(stop, stopped(func(s *v1.PreviewLifecycleResourceState) { s.Kind = v1.PreviewLifecycleResourceActive })), false},
		"stop with expiry":       {stopStartResult(stop, stopped(func(s *v1.PreviewLifecycleResourceState) { s.ExpiresAt = &expires })), false},
		"stop with disposition": {stopStartResult(stop, stopped(func(s *v1.PreviewLifecycleResourceState) {
			s.Disposition = v1.PreviewLifecycleDestroyed
		})), false},
		"start with kind stopped": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) { s.Kind = v1.PreviewLifecycleResourceStopped })), false},
		"start with kind active":  {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) { s.Kind = v1.PreviewLifecycleResourceActive })), false},
		"start with no checks":    {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) { s.Checks = nil })), false},
		"start with empty checks": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks = []v1.PreviewLifecycleStartCheck{}
		})), false},
		"start with 33 checks": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks = startChecks(checkAt, manyIDs(33)...)
		})), false},
		"start duplicate check id": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks = startChecks(checkAt, "home", "home")
		})), false},
		"start uppercase check id": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks[0].CheckID = "Home"
		})), false},
		"start check id with digit first": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks[0].CheckID = "1home"
		})), false},
		"start check id too long": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks[0].CheckID = "a" + strings.Repeat("b", 64)
		})), false},
		"start empty check id": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks[0].CheckID = ""
		})), false},
		"start unknown check status": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks[0].Status = "missing"
		})), false},
		"start empty check status": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks[0].Status = ""
		})), false},
		"start check observed after result": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks[0].ObservedAt = resultAt.Add(time.Millisecond)
		})), false},
		"start check without observation": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Checks[0].ObservedAt = time.Time{}
		})), false},
		"start with blueprint": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) { s.Blueprint = &blueprint })), false},
		"start with commit set": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.CommitSet = start.CommitSet
		})), false},
		"start with expiry":      {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) { s.ExpiresAt = &expires })), false},
		"start with preview url": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) { s.PreviewURL = "https://p.example.test/" })), false},
		"start with disposition": {stopStartResult(start, started(func(s *v1.PreviewLifecycleResourceState) {
			s.Disposition = v1.PreviewLifecycleAlreadyAbsent
		})), false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := PreviewHostedLifecycleResultEvent(tc.event)
			if tc.accepted && err != nil {
				t.Fatalf("rejected: %v", err)
			}
			if !tc.accepted && err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestPreviewHostedLifecycleResultEventRefusesStopAndStartAfterTheLease(t *testing.T) {
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
		operation := validPreviewHostedLifecycleOperation(action)
		state := v1.PreviewLifecycleResourceState{Kind: v1.PreviewLifecycleResourceStopped}
		if action == v1.PreviewLifecycleStart {
			state = v1.PreviewLifecycleResourceState{
				Kind: v1.PreviewLifecycleResourceStarted, Checks: startChecks(operation.LeaseExpiresAt.Add(-time.Second), "home"),
			}
		}
		event := stopStartResult(operation, state)
		event.ObservedAt = operation.LeaseExpiresAt
		if err := PreviewHostedLifecycleResultEvent(event); err != nil {
			t.Fatalf("%s at the lease rejected: %v", action, err)
		}
		event.ObservedAt = operation.LeaseExpiresAt.Add(time.Millisecond)
		if PreviewHostedLifecycleResultEvent(event) == nil {
			t.Fatalf("%s observed after lease_expires_at accepted", action)
		}
	}
}

func TestPreviewHostedLifecycleResultEventRefusesChecksOnExtendAndDestroy(t *testing.T) {
	extend := validPreviewHostedLifecycleOperation(v1.PreviewLifecycleExtend)
	destroy := validPreviewHostedLifecycleOperation(v1.PreviewLifecycleDestroy)
	blueprint := extend.Blueprint
	checkAt := extend.LeaseExpiresAt.Add(-2 * time.Minute)
	active := v1.PreviewLifecycleResourceState{
		Kind: v1.PreviewLifecycleResourceActive, Blueprint: &blueprint, CommitSet: extend.CommitSet,
		ExpiresAt: extend.DesiredExpiresAt, Checks: startChecks(checkAt, "home"),
	}
	destroyed := v1.PreviewLifecycleResourceState{
		Kind: v1.PreviewLifecycleResourceDestroyed, Disposition: v1.PreviewLifecycleDestroyed, Checks: startChecks(checkAt, "home"),
	}
	if PreviewHostedLifecycleResultEvent(stopStartResult(extend, active)) == nil {
		t.Fatal("extend result with checks accepted")
	}
	if PreviewHostedLifecycleResultEvent(stopStartResult(destroy, destroyed)) == nil {
		t.Fatal("destroy result with checks accepted")
	}
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
		failed := stopStartResult(validPreviewHostedLifecycleOperation(action), v1.PreviewLifecycleResourceState{})
		failed.Outcome = v1.PreviewLifecycleResultOutcome{Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecyclePolicyDenied}
		if err := PreviewHostedLifecycleResultEvent(failed); err != nil {
			t.Fatalf("%s policy_denied rejected: %v", action, err)
		}
	}
}

func TestPreviewHostedLifecycleResultEventAcceptsTheAppRedeployRequiredResults(t *testing.T) {
	for _, name := range []string{"stop-result-redeploy-required", "start-result-redeploy-required"} {
		t.Run(name, func(t *testing.T) {
			if err := PreviewHostedLifecycleResultEvent(hostedStopStartVectorEvent(t, name)); err != nil {
				t.Fatalf("app result rejected: %v", err)
			}
		})
	}
}

func TestRedeployRequiredIsOnlyAPermanentHostedStopOrStartOutcome(t *testing.T) {
	redeploy := v1.PreviewLifecycleResultOutcome{Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleRedeployRequired}
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
		event := stopStartResult(validPreviewHostedLifecycleOperation(action), v1.PreviewLifecycleResourceState{})
		event.Outcome = redeploy
		if err := PreviewHostedLifecycleResultEvent(event); err != nil {
			t.Fatalf("%s redeploy_required rejected: %v", action, err)
		}
		for name, outcome := range map[string]v1.PreviewLifecycleResultOutcome{
			"retryable": {Kind: v1.PreviewLifecycleRetryable, Code: v1.PreviewLifecycleRedeployRequired},
			"uncertain": {Kind: v1.PreviewLifecycleUncertain, Code: v1.PreviewLifecycleRedeployRequired},
			"retry after": {
				Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleRedeployRequired, RetryAfterMS: new(uint64),
			},
			"with receipt": {
				Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecycleRedeployRequired,
				ControllerReceiptDigest: strings.Repeat("9", 64),
			},
		} {
			event.Outcome = outcome
			if PreviewHostedLifecycleResultEvent(event) == nil {
				t.Fatalf("%s redeploy_required %s accepted", action, name)
			}
		}
	}
	extend := validPreviewHostedLifecycleOperation(v1.PreviewLifecycleExtend)
	destroy := validPreviewHostedLifecycleOperation(v1.PreviewLifecycleDestroy)
	for _, operation := range []v1.PreviewLifecycleOperation{extend, destroy} {
		event := stopStartResult(operation, v1.PreviewLifecycleResourceState{})
		event.Outcome = redeploy
		if PreviewHostedLifecycleResultEvent(event) == nil {
			t.Fatalf("hosted %s redeploy_required accepted", operation.Action)
		}
	}
	for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleExtend, v1.PreviewLifecycleDestroy} {
		job := validPreviewLifecycleOperation(action)
		event := v1.PreviewLifecycleResultEvent{
			Kind:                            v1.EventPreviewLifecycleResult,
			PreviewLifecycleResultAuthority: v1.PreviewLifecycleResultAuthorityFromOperation(job),
			CommandMessageID:                "preview-lifecycle-command-" + strings.Repeat("f", 64),
			ObservedAt:                      job.LeaseExpiresAt.Add(-time.Minute),
			Outcome:                         v1.PreviewLifecycleResultOutcome{Kind: v1.PreviewLifecyclePermanent, Code: v1.PreviewLifecyclePolicyDenied},
		}
		if err := PreviewLifecycleResultEvent(event); err != nil {
			t.Fatalf("job %s policy_denied rejected: %v", action, err)
		}
		event.Outcome = redeploy
		if PreviewLifecycleResultEvent(event) == nil {
			t.Fatalf("job %s redeploy_required accepted", action)
		}
	}
}
