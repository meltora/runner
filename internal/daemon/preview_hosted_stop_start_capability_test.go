package daemon

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
)

func manifestPreviewHostingActions(t *testing.T, manifest v1.CapabilityManifest) ([]string, bool) {
	t.Helper()
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		PreviewHosting *struct {
			Actions []string `json:"actions"`
		} `json:"preview_hosting"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.PreviewHosting == nil {
		return nil, false
	}
	return decoded.PreviewHosting.Actions, true
}

func TestSignedManifestAdvertisesStopAndStartFromTheDockerController(t *testing.T) {
	controller, err := previewHostingWiringDaemon(t).newPreviewHostController()
	if err != nil {
		t.Fatal(err)
	}
	capability := controller.Capability()
	manifest := publishPreviewHostingManifest(t, &fakePreviewHostController{capability: &capability})
	actions, advertised := manifestPreviewHostingActions(t, manifest)
	if !advertised {
		t.Fatal("manifest has no preview hosting capability")
	}
	want := []string{"deploy", "extend", "destroy", "observe", "stop", "start"}
	if strings.Join(actions, ",") != strings.Join(want, ",") {
		t.Fatalf("advertised actions = %v, want %v", actions, want)
	}
}

func TestSignedManifestWithoutPreviewHostingAdvertisesNoLifecycleAction(t *testing.T) {
	actions, advertised := manifestPreviewHostingActions(t, publishPreviewHostingManifest(t, nil))
	if advertised || len(actions) != 0 {
		t.Fatalf("advertised = %v actions = %v", advertised, actions)
	}
}

func capabilityWithoutStopAndStart() *v1.PreviewHostingCapability {
	maxExtension := uint64(7 * 24 * 60 * 60 * 1000)
	return &v1.PreviewHostingCapability{
		ProtocolVersion: v1.PreviewHostingProtocolVersion,
		MaxConcurrent:   3,
		Actions:         []v1.PreviewLifecycleAction{"deploy", v1.PreviewLifecycleExtend, v1.PreviewLifecycleDestroy, "observe"},
		MaxExtensionMS:  &maxExtension,
	}
}

func TestUnadvertisedStopAndStartArePolicyDeniedBeforeThePrecheck(t *testing.T) {
	inState := func(state journal.PreviewHostState) func(*journal.PreviewHost) {
		return func(host *journal.PreviewHost) { host.State = state }
	}
	cases := map[string]func(*journal.PreviewHost){
		"running":          keepHost,
		"stopped":          func(host *journal.PreviewHost) { host.RunState = journal.PreviewHostStopped },
		"absent":           nil,
		"destroyed":        inState(journal.PreviewHostDestroyed),
		"failed":           inState(journal.PreviewHostFailed),
		"uncertain":        inState(journal.PreviewHostUncertain),
		"destroying":       inState(journal.PreviewHostDestroying),
		"deploying":        inState(journal.PreviewHostDeploying),
		"expired":          func(host *journal.PreviewHost) { host.ExpiresAt = time.Now().Add(-time.Second) },
		"binding mismatch": func(host *journal.PreviewHost) { host.CommitSetDigest = strings.Repeat("e", 64) },
		"no restart plan":  func(host *journal.PreviewHost) { host.RestartPlan = nil },
	}
	for name, mutate := range cases {
		for _, action := range []v1.PreviewLifecycleAction{v1.PreviewLifecycleStop, v1.PreviewLifecycleStart} {
			t.Run(string(action)+" "+name, func(t *testing.T) {
				f := newRunStateFixture(t, mutate)
				f.controller.capability = capabilityWithoutStopAndStart()
				var before journal.PreviewHost
				if mutate != nil {
					before = f.host(t)
				}
				command := hostedRunStateCommand(action, f.deploy, "1")
				for attempt := range 2 {
					if err := f.run(t, command, "1"); err != nil {
						t.Fatalf("attempt %d: %v", attempt, err)
					}
					outcome := f.lastOutcome(t)
					if outcome.Kind != v1.PreviewLifecyclePermanent || outcome.Code != v1.PreviewLifecyclePolicyDenied {
						t.Fatalf("attempt %d outcome = %+v", attempt, outcome)
					}
				}
				if f.controller.applied() != 0 {
					t.Fatalf("unadvertised action reached the controller: %v", f.controller.entries())
				}
				if mutate != nil {
					after := f.host(t)
					if after.State != before.State || after.RunState != before.RunState {
						t.Fatalf("refusal changed the host: before %+v after %+v", before, after)
					}
				}
				if ids := f.tunnel.resetIDs(); len(ids) != 0 {
					t.Fatalf("refusal reset the tunnel for %v", ids)
				}
				_, found, err := f.d.journal.PreviewHostedLifecycleResultByKey(context.Background(), command.PreviewLifecycle.IdempotencyKey)
				if err != nil || !found {
					t.Fatalf("policy_denied result journalled = %v err = %v", found, err)
				}
			})
		}
	}
}

func TestAdvertisedStopAndStartStillReachTheController(t *testing.T) {
	f := newRunStateFixture(t, keepHost)
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStop, f.deploy, "1"), "1"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleStart, f.deploy, "2"), "2"); err != nil {
		t.Fatal(err)
	}
	if f.controller.applied() != 2 || f.lastOutcome(t).Kind != v1.PreviewLifecycleSucceeded {
		t.Fatalf("log = %v outcome = %+v", f.controller.entries(), f.lastOutcome(t))
	}
}

func TestUnadvertisedStopDoesNotBlockExtendOrDestroy(t *testing.T) {
	f := newRunStateFixture(t, keepHost)
	f.controller.capability = capabilityWithoutStopAndStart()
	if err := f.run(t, hostedRunStateCommand(v1.PreviewLifecycleDestroy, f.deploy, "1"), "1"); err != nil {
		t.Fatal(err)
	}
	if outcome := f.lastOutcome(t); outcome.Kind != v1.PreviewLifecycleSucceeded || f.controller.applied() != 1 {
		t.Fatalf("destroy outcome = %+v log = %v", outcome, f.controller.entries())
	}
}
