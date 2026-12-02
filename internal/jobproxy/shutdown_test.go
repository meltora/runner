package jobproxy

import (
	"context"
	"slices"
	"testing"
)

func TestShutdownRemovesTheProxyItsProbeAndBothNetworks(t *testing.T) {
	engine := newFakeEngine()
	manager := testManager(engine)
	if _, err := manager.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	engine.removed = nil
	if err := manager.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	names := NamesFor(testRunnerID)
	if len(engine.removed) != 1 || !slices.Equal(engine.removed[0].Containers, []string{names.Container, names.Probe}) {
		t.Fatalf("removed = %+v", engine.removed)
	}
	if !slices.Equal(engine.removedNets, []string{names.Internal, names.Edge}) {
		t.Fatalf("removed networks = %v", engine.removedNets)
	}
	if len(engine.networks) != 0 || engine.running[names.Container] {
		t.Fatalf("left behind networks=%v running=%v", engine.networks, engine.running)
	}
	if err := manager.Healthy(context.Background()); err == nil {
		t.Fatal("a shut down proxy reported healthy")
	}
}

func TestShutdownWithoutARunnerIDDoesNothing(t *testing.T) {
	engine := newFakeEngine()
	manager := testManager(engine)
	manager.RunnerID = ""
	if err := manager.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(engine.removed) != 0 || len(engine.removedNets) != 0 {
		t.Fatalf("removed = %+v networks = %v", engine.removed, engine.removedNets)
	}
}
