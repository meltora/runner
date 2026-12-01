package daemon_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/example/app-runner/internal/daemon"
	"github.com/example/app-runner/internal/mockcp"
)

func snapshotStateFiles(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path)
		files[relative] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestEnrollmentSurvivesRenamingTheStateDirectory(t *testing.T) {
	cp, err := mockcp.NewServer()
	if err != nil {
		t.Fatal(err)
	}
	if err := cp.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	base := t.TempDir()
	legacy := filepath.Join(base, "our-runner")
	if err := os.Mkdir(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	enrollRunner(t, cp, legacy)
	runnerID, err := daemon.ReadRunnerID(legacy)
	if err != nil {
		t.Fatal(err)
	}
	before := snapshotStateFiles(t, legacy)

	renamed := filepath.Join(base, "meltora-runner")
	if err := os.Rename(legacy, renamed); err != nil {
		t.Fatal(err)
	}
	after := snapshotStateFiles(t, renamed)
	if len(after) != len(before) || len(after) == 0 {
		t.Fatalf("state files before %d, after %d", len(before), len(after))
	}
	for name, raw := range before {
		if !bytes.Equal(after[name], raw) {
			t.Fatalf("state file %s changed across the rename", name)
		}
	}
	if moved, err := daemon.ReadRunnerID(renamed); err != nil || moved != runnerID {
		t.Fatalf("runner ID after rename = %q, %v; want %q", moved, err, runnerID)
	}

	d, err := daemon.New(directRunnerConfig(cp.WSURL(), renamed), nil)
	if err != nil {
		t.Fatalf("daemon.New with the renamed state dir: %v", err)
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
	waitFor(t, "hello from the renamed state dir", 10*time.Second, func() bool { return cp.HelloCount() >= 1 })
	if cp.CurrentFingerprint(runnerID) == "" {
		t.Fatalf("control plane has no current certificate for %s", runnerID)
	}
	if _, err := os.Stat(legacy); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the legacy state dir came back: %v", err)
	}
}
