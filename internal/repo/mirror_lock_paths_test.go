//go:build !windows

package repo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func holdMirrorLock(t *testing.T, m *Manager, origin string) func() {
	t.Helper()
	holder, err := os.OpenFile(m.mirrorDir(origin)+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(holder.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		_ = syscall.Flock(int(holder.Fd()), syscall.LOCK_UN)
		_ = holder.Close()
	}
	t.Cleanup(release)
	return release
}

func registeredMirror(t *testing.T) (*Manager, string, string) {
	t.Helper()
	origin := seedOrigin(t)
	m := NewManager(filepath.Join(t.TempDir(), "repos"))
	m.AllowLocal = true
	if _, err := m.Register(context.Background(), origin); err != nil {
		t.Fatal(err)
	}
	return m, origin, gitOutputForTest(t, origin, "rev-parse", "HEAD")
}

func shortContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	t.Cleanup(cancel)
	return ctx
}

func expectMirrorLockWait(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "repository mirror lock") {
		t.Fatalf("operation ran while another job held the mirror lock: %v", err)
	}
}

func TestCachedPinnedWorkspaceWaitsForTheMirrorLock(t *testing.T) {
	m, origin, sha := registeredMirror(t)
	dest := filepath.Join(t.TempDir(), "pinned")
	release := holdMirrorLock(t, m, origin)
	expectMirrorLockWait(t, m.CreatePinnedWorkspace(shortContext(t), origin, sha, dest, nil))
	assertPathAbsent(t, dest)
	release()
	if err := m.CreatePinnedWorkspace(context.Background(), origin, sha, dest, nil); err != nil {
		t.Fatalf("pinned workspace after release: %v", err)
	}
	if got := gitOutputForTest(t, dest, "rev-parse", "HEAD"); got != sha {
		t.Fatalf("pinned HEAD = %s want %s", got, sha)
	}
}

func TestTrustedRepositoryCloneWaitsForTheMirrorLock(t *testing.T) {
	m, origin, sha := registeredMirror(t)
	dest := filepath.Join(t.TempDir(), "trusted.git")
	release := holdMirrorLock(t, m, origin)
	expectMirrorLockWait(t, m.CloneTrustedRepository(shortContext(t), origin, sha, dest))
	assertPathAbsent(t, dest)
	release()
	if err := m.CloneTrustedRepository(context.Background(), origin, sha, dest); err != nil {
		t.Fatalf("trusted clone after release: %v", err)
	}
}

func TestPreviewCommitImportWaitsForTheMirrorLock(t *testing.T) {
	m, origin, _ := registeredMirror(t)
	sha, bundle := unpushedPreviewCommit(t, origin)
	mirror := m.mirrorDir(origin)
	release := holdMirrorLock(t, m, origin)
	expectMirrorLockWait(t, m.ImportPreviewCommit(shortContext(t), origin, bundle, sha))
	if out, err := exec.Command("git", "-C", mirror, "config", "--get-all", "remote.origin.fetch").Output(); err != nil || strings.Contains(string(out), previewMirrorNegativeRefspec) {
		t.Fatalf("mirror config changed without the lock: %q err=%v", out, err)
	}
	if m.HasCommit(context.Background(), origin, sha) {
		t.Fatal("preview commit imported without the lock")
	}
	release()
	if err := m.ImportPreviewCommit(context.Background(), origin, bundle, sha); err != nil {
		t.Fatalf("preview import after release: %v", err)
	}
}

func assertPathAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s was created without the mirror lock: %v", path, err)
	}
}
