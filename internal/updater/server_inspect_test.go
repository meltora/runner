package updater

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/updateipc"
)

func TestRunnerAuthorizerAllowsReadOnlyInspectFromRootOrRunnerUser(t *testing.T) {
	t.Parallel()
	mainPIDCalls := 0
	a := &RunnerAuthorizer{ExpectedUID: 123, MainPID: func(context.Context) (int, error) { mainPIDCalls++; return 456, nil }}
	for _, peer := range []Peer{{UID: 0, PID: 9}, {UID: 123, PID: 9}} {
		if err := a.Authorize(context.Background(), peer, updateipc.ActionInspect); err != nil {
			t.Fatalf("inspect denied for %+v: %v", peer, err)
		}
	}
	if mainPIDCalls != 0 {
		t.Fatalf("inspect consulted MainPID %d times", mainPIDCalls)
	}
	if err := a.Authorize(context.Background(), Peer{UID: 1000, PID: 456}, updateipc.ActionInspect); err == nil {
		t.Fatal("inspect authorized for an unrelated uid")
	}
	for _, action := range []updateipc.Action{updateipc.ActionPrepare, updateipc.ActionActivate, updateipc.ActionHealth, updateipc.ActionStatus} {
		if err := a.Authorize(context.Background(), Peer{UID: 0, PID: 9}, action); err == nil {
			t.Fatalf("root peer authorized for %s without being the runner MainPID", action)
		}
	}
}

func TestInspectResponseCarriesTheLastFailedRelease(t *testing.T) {
	t.Parallel()
	failedAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	response := inspectResponse(Status{Phase: PhaseIdle, Version: "0.5.0", ReleaseID: "rel-0", Sequence: 3, FailedReleaseID: "rel-1", FailedVersion: "0.5.1", FailedAt: failedAt, FailedReason: "health deadline expired\nwith detail"})
	if err := response.Validate(); err != nil {
		t.Fatalf("inspect response invalid: %v", err)
	}
	if response.ReleaseID != "rel-0" || response.Sequence != 3 {
		t.Fatalf("installed release not reported: %+v", response)
	}
	if !response.OK || response.Phase != "idle" || response.Version != "0.5.0" || response.FailedReleaseID != "rel-1" || response.FailedVersion != "0.5.1" || response.FailedAt != "2026-12-01T10:00:00Z" || response.FailedReason != "health deadline expired with detail" {
		t.Fatalf("response=%+v", response)
	}
	long := inspectResponse(Status{Phase: PhaseIdle, FailedReason: strings.Repeat("x", 2*updateipc.MaxFailedReasonBytes)})
	if err := long.Validate(); err != nil || len(long.FailedReason) > updateipc.MaxFailedReasonBytes {
		t.Fatalf("long reason not bounded: len=%d err=%v", len(long.FailedReason), err)
	}
	invalid := inspectResponse(Status{Phase: PhaseIdle, Version: "not a version", FailedVersion: "../x"})
	if err := invalid.Validate(); err != nil || invalid.Version != "" || invalid.FailedVersion != "" {
		t.Fatalf("unsafe identifiers were not dropped: %+v err=%v", invalid, err)
	}
}

func TestServerAnswersInspectWithoutChangingState(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "updater-inspect-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
	rel := releaseFor(archive, 1, "1.0.0")
	svc := &fakeService{}
	c := newTestCoordinator(t, dir, fakeCatalog{release: rel}, fakeArtifacts{body: archive}, svc, &fakeClock{now: time.Now()})
	socket := filepath.Join(dir, "control.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	authorizer := &allowPeer{}
	server := &Server{Coordinator: c, Peers: fixedPeer{peer: Peer{UID: 0, PID: 7}}, Authorizer: authorizer, IOTimeout: time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, ln) }()
	before, err := c.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	response, err := updateipc.NewClient(socket).Inspect(ctx, "request-1")
	if err != nil {
		t.Fatal(err)
	}
	if !response.OK || response.Phase != string(PhaseIdle) || response.UpdateID != "" {
		t.Fatalf("inspect=%+v", response)
	}
	after, err := c.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if before.Phase != after.Phase || before.ReleaseID != after.ReleaseID || len(svc.Calls()) != 0 {
		t.Fatalf("inspect changed state: before=%+v after=%+v calls=%v", before, after, svc.Calls())
	}
	if len(authorizer.seen) != 1 || authorizer.seen[0] != updateipc.ActionInspect {
		t.Fatalf("authorizer saw %v", authorizer.seen)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("server did not stop")
	}
}
