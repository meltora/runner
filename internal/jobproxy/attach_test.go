package jobproxy

import (
	"context"
	"strings"
	"testing"
)

func TestAttachFindsTheRunningProxyWithoutStartingOne(t *testing.T) {
	engine := newFakeEngine()
	if _, err := testManager(engine).Attach(context.Background()); err == nil || !strings.Contains(err.Error(), "network") {
		t.Fatalf("attach without networks err = %v", err)
	}
	started, err := testManager(engine).Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	observer := testManager(engine)
	endpoint, err := observer.Attach(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if endpoint != started || len(engine.started) != 1 {
		t.Fatalf("endpoint = %+v started = %d", endpoint, len(engine.started))
	}
	if err := observer.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
	if engine.probes[0].Image != "our-preview-gateway:0123456789abcdef" {
		t.Fatalf("probe image = %q", engine.probes[0].Image)
	}
	engine.stop(NamesFor(testRunnerID).Container)
	if _, err := testManager(engine).Attach(context.Background()); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("attach to a stopped proxy err = %v", err)
	}
}

func TestAttachRefusesAJobNetworkThatIsNotInternal(t *testing.T) {
	engine := newFakeEngine()
	if _, err := testManager(engine).Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	names := NamesFor(testRunnerID)
	network := engine.networks[names.Internal]
	network.spec.Internal = false
	engine.networks[names.Internal] = network
	if _, err := testManager(engine).Attach(context.Background()); err == nil || !strings.Contains(err.Error(), "internal") {
		t.Fatalf("err = %v", err)
	}
}
