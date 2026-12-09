package v1

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

const (
	hostedPreviewStopStartVectorsPath    = "testdata/hosted_preview_stop_start_v1_vectors.json"
	hostedPreviewStopStartVectorsSHA256  = "ee8eebf8297b0419812f8fcf866be2c8fb4367a8e06c1c314747e35cf6a8dc08"
	hostedPreviewStoppedReceiptPin       = "19ecd3b8bbc93459471eae8b561f2d975791d14337920e2314d0b467ad7f2021"
	hostedPreviewStartedPassedReceiptPin = "b1ecec23b557731de79559c88816af9c13942f05b78908745a4926a0576274f2"
	hostedPreviewStartedFailedReceiptPin = "7350b4870224148f749661df0b39dbe4c752fbb58fd9614f9dcdd851bb342c3e"
)

type hostedPreviewStopStartRequestVector struct {
	Input    json.RawMessage `json:"input"`
	Expected struct {
		CommitSetDigest       string `json:"commit_set_digest"`
		ResourceBindingDigest string `json:"resource_binding_digest"`
		OperationDigest       string `json:"operation_digest"`
		CommandDigest         string `json:"command_digest"`
	} `json:"expected"`
}

type hostedPreviewStopStartResultVector struct {
	Event json.RawMessage `json:"event"`
}

type hostedPreviewStopStartVectorFile struct {
	StopRequest            hostedPreviewStopStartRequestVector `json:"stop-request"`
	StopResultSucceeded    hostedPreviewStopStartResultVector  `json:"stop-result-succeeded"`
	StartRequest           hostedPreviewStopStartRequestVector `json:"start-request"`
	StartResultPassed      hostedPreviewStopStartResultVector  `json:"start-result-passed"`
	StartResultFailedCheck hostedPreviewStopStartResultVector  `json:"start-result-failed-check"`
	StopRedeployRequired   hostedPreviewStopStartResultVector  `json:"stop-result-redeploy-required"`
	StartRedeployRequired  hostedPreviewStopStartResultVector  `json:"start-result-redeploy-required"`
}

func readHostedPreviewStopStartVectors(t *testing.T) (hostedPreviewStopStartVectorFile, []byte) {
	t.Helper()
	raw, err := os.ReadFile(hostedPreviewStopStartVectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var file hostedPreviewStopStartVectorFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	return file, raw
}

func sealedStopStartVectorOperation(t *testing.T, vector hostedPreviewStopStartRequestVector) PreviewLifecycleOperation {
	t.Helper()
	var operation PreviewLifecycleOperation
	if err := json.Unmarshal(vector.Input, &operation); err != nil {
		t.Fatal(err)
	}
	operation.CommitSetDigest = PreviewLifecycleCommitSetDigest(operation.CommitSet)
	operation.ResourceBindingDigest = PreviewHostedLifecycleResourceBindingDigest(operation)
	operation.OperationDigest = PreviewHostedLifecycleOperationDigest(operation)
	operation.CommandDigest = PreviewLifecycleCommandDigest(operation)
	return operation
}

func TestHostedPreviewStopStartVectorsArePinnedByteForByte(t *testing.T) {
	_, raw := readHostedPreviewStopStartVectors(t)
	digest := sha256.Sum256(raw)
	if got := hex.EncodeToString(digest[:]); got != hostedPreviewStopStartVectorsSHA256 {
		t.Fatalf("vectors sha256 = %s, want %s; ask the app owner, never edit the copy", got, hostedPreviewStopStartVectorsSHA256)
	}
}

func TestHostedPreviewStopStartRequestDigestsMatchTheApp(t *testing.T) {
	file, _ := readHostedPreviewStopStartVectors(t)
	cases := map[string]struct {
		vector hostedPreviewStopStartRequestVector
		action PreviewLifecycleAction
	}{
		"stop-request":  {file.StopRequest, PreviewLifecycleStop},
		"start-request": {file.StartRequest, PreviewLifecycleStart},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			operation := sealedStopStartVectorOperation(t, tc.vector)
			if operation.Action != tc.action || !operation.Hosted() || operation.DesiredExpiresAt != nil {
				t.Fatalf("operation action=%q hosted=%v desired=%v", operation.Action, operation.Hosted(), operation.DesiredExpiresAt)
			}
			want := tc.vector.Expected
			if operation.CommitSetDigest != want.CommitSetDigest {
				t.Fatalf("commit_set_digest = %s, want %s", operation.CommitSetDigest, want.CommitSetDigest)
			}
			if operation.ResourceBindingDigest != want.ResourceBindingDigest {
				t.Fatalf("resource_binding_digest = %s, want %s", operation.ResourceBindingDigest, want.ResourceBindingDigest)
			}
			if operation.OperationDigest != want.OperationDigest {
				t.Fatalf("operation_digest = %s, want %s", operation.OperationDigest, want.OperationDigest)
			}
			if operation.CommandDigest != want.CommandDigest {
				t.Fatalf("command_digest = %s, want %s", operation.CommandDigest, want.CommandDigest)
			}
		})
	}
}

func TestHostedPreviewStopStartResultVectorsDecodeIntoTheWireShape(t *testing.T) {
	file, _ := readHostedPreviewStopStartVectors(t)
	cases := map[string]struct {
		raw    json.RawMessage
		kind   PreviewLifecycleResourceKind
		checks []PreviewLifecycleStartCheck
	}{
		"stop-result-succeeded": {file.StopResultSucceeded.Event, PreviewLifecycleResourceStopped, nil},
		"start-result-passed": {file.StartResultPassed.Event, PreviewLifecycleResourceStarted, []PreviewLifecycleStartCheck{{
			CheckID: "home", Status: PreviewLifecycleStartCheckPassed, ObservedAt: time.Date(2030, 8, 14, 12, 31, 30, 0, time.UTC),
		}}},
		"start-result-failed-check": {file.StartResultFailedCheck.Event, PreviewLifecycleResourceStarted, []PreviewLifecycleStartCheck{{
			CheckID: "home", Status: PreviewLifecycleStartCheckFailed, ObservedAt: time.Date(2030, 8, 14, 12, 31, 30, 0, time.UTC),
		}}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var event PreviewLifecycleResultEvent
			if err := json.Unmarshal(tc.raw, &event); err != nil {
				t.Fatal(err)
			}
			state := event.Outcome.ResourceState
			if event.Outcome.Kind != PreviewLifecycleSucceeded || state == nil || state.Kind != tc.kind {
				t.Fatalf("outcome = %+v", event.Outcome)
			}
			if !slices.EqualFunc(state.Checks, tc.checks, func(a, b PreviewLifecycleStartCheck) bool {
				return a.CheckID == b.CheckID && a.Status == b.Status && a.ObservedAt.Equal(b.ObservedAt)
			}) {
				t.Fatalf("checks = %+v, want %+v", state.Checks, tc.checks)
			}
			reencoded, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := jsonObjectShape(t, reencoded), jsonObjectShape(t, tc.raw); !bytes.Equal(got, want) {
				t.Fatalf("re-encoded shape %s, want %s", got, want)
			}
		})
	}
}

func jsonObjectShape(t *testing.T, raw []byte) []byte {
	t.Helper()
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	shape, err := json.Marshal(shapeOf(value))
	if err != nil {
		t.Fatal(err)
	}
	return shape
}

func shapeOf(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[key] = shapeOf(item)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for index, item := range typed {
			out[index] = shapeOf(item)
		}
		return out
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "bool"
	}
	return nil
}

func canonicalSHA256(text string) string {
	digest := sha256.Sum256([]byte(text))
	return hex.EncodeToString(digest[:])
}

func TestHostedPreviewStoppedReceiptDigestFollowsTheExistingFormula(t *testing.T) {
	file, _ := readHostedPreviewStopStartVectors(t)
	operation := sealedStopStartVectorOperation(t, file.StopRequest)
	got := PreviewHostedLifecycleReceiptDigest(operation, PreviewLifecycleResourceState{Kind: PreviewLifecycleResourceStopped})
	want := canonicalSHA256(`{"disposition":"","operation_digest":"` + operation.OperationDigest +
		`","resource_binding_digest":"` + operation.ResourceBindingDigest + `","resource_kind":"stopped"}`)
	if got != want {
		t.Fatalf("stopped receipt = %s, want %s", got, want)
	}
}

func TestHostedPreviewStartedReceiptDigestBindsTheReportedChecks(t *testing.T) {
	file, _ := readHostedPreviewStopStartVectors(t)
	operation := sealedStopStartVectorOperation(t, file.StartRequest)
	observed := time.Date(2030, 8, 14, 12, 31, 30, 0, time.UTC)
	started := func(statuses ...PreviewLifecycleStartCheckStatus) PreviewLifecycleResourceState {
		state := PreviewLifecycleResourceState{Kind: PreviewLifecycleResourceStarted}
		ids := []string{"home", "login"}
		for index, status := range statuses {
			state.Checks = append(state.Checks, PreviewLifecycleStartCheck{CheckID: ids[index], Status: status, ObservedAt: observed})
		}
		return state
	}
	passed := PreviewHostedLifecycleReceiptDigest(operation, started(PreviewLifecycleStartCheckPassed))
	want := canonicalSHA256(`{"checks":[{"check_id":"home","observed_at":"2030-08-14T12:31:30.000Z","status":"passed"}],` +
		`"disposition":"","operation_digest":"` + operation.OperationDigest +
		`","resource_binding_digest":"` + operation.ResourceBindingDigest + `","resource_kind":"started"}`)
	if passed != want {
		t.Fatalf("started receipt = %s, want %s", passed, want)
	}
	failed := PreviewHostedLifecycleReceiptDigest(operation, started(PreviewLifecycleStartCheckFailed))
	if failed == passed {
		t.Fatal("a failed check produced the same receipt as a passed check")
	}
	two := PreviewHostedLifecycleReceiptDigest(operation, started(PreviewLifecycleStartCheckPassed, PreviewLifecycleStartCheckPassed))
	if two == passed || two == failed {
		t.Fatal("an extra check did not change the receipt")
	}
	later := started(PreviewLifecycleStartCheckPassed)
	later.Checks[0].ObservedAt = observed.Add(time.Millisecond)
	if PreviewHostedLifecycleReceiptDigest(operation, later) == passed {
		t.Fatal("a different check observation time did not change the receipt")
	}
	stopped := PreviewHostedLifecycleReceiptDigest(operation, PreviewLifecycleResourceState{Kind: PreviewLifecycleResourceStopped})
	if stopped == passed {
		t.Fatal("stopped and started receipts collide")
	}
}

func TestHostedPreviewReceiptDigestPinsForTheVectorOperations(t *testing.T) {
	file, _ := readHostedPreviewStopStartVectors(t)
	stop := sealedStopStartVectorOperation(t, file.StopRequest)
	start := sealedStopStartVectorOperation(t, file.StartRequest)
	var passedEvent, failedEvent PreviewLifecycleResultEvent
	if err := json.Unmarshal(file.StartResultPassed.Event, &passedEvent); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(file.StartResultFailedCheck.Event, &failedEvent); err != nil {
		t.Fatal(err)
	}
	pins := map[string]struct {
		got, want string
	}{
		"stopped": {
			PreviewHostedLifecycleReceiptDigest(stop, PreviewLifecycleResourceState{Kind: PreviewLifecycleResourceStopped}),
			hostedPreviewStoppedReceiptPin,
		},
		"started passed": {
			PreviewHostedLifecycleReceiptDigest(start, *passedEvent.Outcome.ResourceState),
			hostedPreviewStartedPassedReceiptPin,
		},
		"started failed check": {
			PreviewHostedLifecycleReceiptDigest(start, *failedEvent.Outcome.ResourceState),
			hostedPreviewStartedFailedReceiptPin,
		},
	}
	for name, pin := range pins {
		if pin.got != pin.want {
			t.Fatalf("%s receipt = %s, pinned %s", name, pin.got, pin.want)
		}
	}
}

func TestHostedPreviewRedeployRequiredVectorsDecodeAsPermanentOutcomes(t *testing.T) {
	file, _ := readHostedPreviewStopStartVectors(t)
	cases := map[string]struct {
		raw    json.RawMessage
		action PreviewLifecycleAction
	}{
		"stop-result-redeploy-required":  {file.StopRedeployRequired.Event, PreviewLifecycleStop},
		"start-result-redeploy-required": {file.StartRedeployRequired.Event, PreviewLifecycleStart},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if len(tc.raw) == 0 {
				t.Fatal("vector is missing")
			}
			var event PreviewLifecycleResultEvent
			if err := json.Unmarshal(tc.raw, &event); err != nil {
				t.Fatal(err)
			}
			if event.Action != tc.action || event.Outcome.Kind != PreviewLifecyclePermanent ||
				event.Outcome.Code != PreviewLifecycleRedeployRequired || event.Outcome.ResourceState != nil {
				t.Fatalf("event action=%q outcome=%+v", event.Action, event.Outcome)
			}
			reencoded, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := jsonObjectShape(t, reencoded), jsonObjectShape(t, tc.raw); !bytes.Equal(got, want) {
				t.Fatalf("re-encoded shape %s, want %s", got, want)
			}
		})
	}
}
