package daemon_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/example/app-runner/internal/daemon"
	"github.com/example/app-runner/internal/hostcapacity"
	"github.com/example/app-runner/internal/mockcp"
)

func TestDaemonRunRecordsTheHostMemorySourceWithoutReachingTheControlPlane(t *testing.T) {
	cp, err := mockcp.NewServer()
	if err != nil {
		t.Fatal(err)
	}
	if err := cp.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	enrollRunner(t, cp, stateDir)
	wsURL := cp.WSURL()
	cp.Close()

	d, err := daemon.New(directRunnerConfig(wsURL, stateDir), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("daemon shutdown: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("daemon did not stop")
		}
	}()

	waitFor(t, "host memory source recorded", 10*time.Second, func() bool {
		_, err := hostcapacity.ReadRecordedMemorySource(stateDir)
		return err == nil
	})
	if cp.HelloCount() != 0 {
		t.Fatalf("hello count = %d; the record must not wait for the control plane", cp.HelloCount())
	}
}
