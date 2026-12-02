//go:build !windows

package repo

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestConcurrentWorkspacesOnOneRepositorySerialiseMirrorWrites(t *testing.T) {
	ctx := context.Background()
	origin := seedOrigin(t)
	m := NewManager(filepath.Join(t.TempDir(), "repos"))
	m.AllowLocal = true
	var inFlight, peak atomic.Int32
	base := m.Git
	m.Git = func(ctx context.Context, dir string, args ...string) (string, error) {
		mutating := len(args) > 0 && (args[0] == "clone" || args[0] == "fetch" || args[0] == "worktree")
		if mutating {
			now := inFlight.Add(1)
			for {
				old := peak.Load()
				if now <= old || peak.CompareAndSwap(old, now) {
					break
				}
			}
			time.Sleep(50 * time.Millisecond)
			defer inFlight.Add(-1)
		}
		return base(ctx, dir, args...)
	}
	workspaces := t.TempDir()
	const jobs = 4
	errs := make([]error, jobs)
	var wg sync.WaitGroup
	for i := range jobs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := m.Register(ctx, origin); err != nil {
				errs[i] = err
				return
			}
			dest := filepath.Join(workspaces, "job-"+string(rune('a'+i)))
			errs[i] = m.CreateWorkspace(ctx, origin, "job/"+string(rune('a'+i)), "main", dest)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("job %d: %v", i, err)
		}
		readme := filepath.Join(workspaces, "job-"+string(rune('a'+i)), "README.md")
		if _, err := os.Stat(readme); err != nil {
			t.Fatalf("job %d workspace incomplete: %v", i, err)
		}
	}
	if got := peak.Load(); got != 1 {
		t.Fatalf("mirror writes overlapped: peak %d", got)
	}
	if _, err := os.Stat(m.mirrorDir(origin) + ".lock"); err != nil {
		t.Fatalf("mirror lock file missing: %v", err)
	}
}

func TestLeftoverMirrorLockFileDoesNotBlock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	origin := seedOrigin(t)
	m := NewManager(filepath.Join(t.TempDir(), "repos"))
	m.AllowLocal = true
	lockPath := m.mirrorDir(origin) + ".lock"
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Register(ctx, origin); err != nil {
		t.Fatalf("Register with leftover lock file: %v", err)
	}
}

func TestMirrorLockHeldElsewhereHonoursCancellation(t *testing.T) {
	origin := seedOrigin(t)
	m := NewManager(filepath.Join(t.TempDir(), "repos"))
	m.AllowLocal = true
	lockPath := m.mirrorDir(origin) + ".lock"
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		t.Fatal(err)
	}
	holder, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	if err := syscall.Flock(int(holder.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := m.Register(ctx, origin); err == nil {
		t.Fatal("Register succeeded while another process held the mirror lock")
	}
	if _, err := os.Stat(m.mirrorDir(origin)); !os.IsNotExist(err) {
		t.Fatalf("mirror created without the lock: %v", err)
	}
	if err := syscall.Flock(int(holder.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Register(context.Background(), origin); err != nil {
		t.Fatalf("Register after release: %v", err)
	}
}
