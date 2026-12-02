//go:build !windows

package repo

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func bareOriginWithExistingBranch(t *testing.T) string {
	t.Helper()
	source := seedOrigin(t)
	git(t, source, "branch", "existing")
	bare := filepath.Join(t.TempDir(), "origin.git")
	git(t, "", "clone", "--quiet", "--bare", source, bare)
	return bare
}

func jobBundle(t *testing.T, m *Manager, origin, branch, base string) (string, string) {
	t.Helper()
	workspace := filepath.Join(t.TempDir(), "trusted")
	git(t, "", "clone", "--quiet", m.mirrorDir(origin), workspace)
	git(t, workspace, "config", "user.email", "t@t")
	git(t, workspace, "config", "user.name", "t")
	git(t, workspace, "checkout", "--quiet", "-B", branch, base)
	if err := os.WriteFile(filepath.Join(workspace, "job.txt"), []byte(branch), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, workspace, "add", ".")
	git(t, workspace, "commit", "--quiet", "-m", "job")
	sha := gitOutputForTest(t, workspace, "rev-parse", "HEAD")
	bundle := filepath.Join(t.TempDir(), "job.bundle")
	git(t, workspace, "bundle", "create", "--quiet", bundle, "refs/heads/"+branch)
	return bundle, sha
}

var mirrorPushCases = []struct {
	name, branch, base string
}{
	{"new branch", "job/build-1/attempt-a", "origin/main"},
	{"existing branch", "existing", "origin/existing"},
}

func TestConcurrentRegisterCannotUndoAnImportedBranchBeforeItsPush(t *testing.T) {
	for _, test := range mirrorPushCases {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			origin := bareOriginWithExistingBranch(t)
			m := NewManager(filepath.Join(t.TempDir(), "repos"))
			m.AllowLocal = true
			if _, err := m.Register(ctx, origin); err != nil {
				t.Fatal(err)
			}
			bundle, sha := jobBundle(t, m, origin, test.branch, test.base)
			registered := make(chan error, 1)
			finishedBeforePush := false
			err := m.ImportAndPushBundle(ctx, origin, bundle, test.branch, sha, func() (*PushCredential, error) {
				go func() {
					_, err := m.Register(ctx, origin)
					registered <- err
				}()
				select {
				case err := <-registered:
					finishedBeforePush = true
					registered <- err
				case <-time.After(time.Second):
				}
				return nil, nil
			})
			if registerErr := <-registered; registerErr != nil {
				t.Fatalf("concurrent Register: %v", registerErr)
			}
			if err != nil {
				t.Fatalf("import and push: %v", err)
			}
			if finishedBeforePush {
				t.Fatal("another job's fetch --prune ran between the import and the push")
			}
			if got := gitOutputForTest(t, origin, "rev-parse", "refs/heads/"+test.branch); got != sha {
				t.Fatalf("origin %s = %s, want the imported %s", test.branch, got, sha)
			}
		})
	}
}

func TestPushSendsTheImportedCommitEvenWhenTheMirrorRefMoved(t *testing.T) {
	for _, test := range mirrorPushCases {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			origin := bareOriginWithExistingBranch(t)
			m := NewManager(filepath.Join(t.TempDir(), "repos"))
			m.AllowLocal = true
			if _, err := m.Register(ctx, origin); err != nil {
				t.Fatal(err)
			}
			bundle, sha := jobBundle(t, m, origin, test.branch, test.base)
			mirror := m.mirrorDir(origin)
			err := m.ImportAndPushBundle(ctx, origin, bundle, test.branch, sha, func() (*PushCredential, error) {
				git(t, mirror, "update-ref", "refs/heads/"+test.branch, gitOutputForTest(t, origin, "rev-parse", "refs/heads/main"))
				return nil, nil
			})
			if err != nil {
				t.Fatalf("import and push: %v", err)
			}
			if got := gitOutputForTest(t, origin, "rev-parse", "refs/heads/"+test.branch); got != sha {
				t.Fatalf("origin %s = %s, want the imported %s", test.branch, got, sha)
			}
		})
	}
}

func TestImportAndPushBundleStopsWhenThePushIsRefusedBeforeItStarts(t *testing.T) {
	ctx := context.Background()
	origin := bareOriginWithExistingBranch(t)
	m := NewManager(filepath.Join(t.TempDir(), "repos"))
	m.AllowLocal = true
	if _, err := m.Register(ctx, origin); err != nil {
		t.Fatal(err)
	}
	bundle, sha := jobBundle(t, m, origin, "job/build-1/attempt-b", "origin/main")
	refused := os.ErrPermission
	err := m.ImportAndPushBundle(ctx, origin, bundle, "job/build-1/attempt-b", sha, func() (*PushCredential, error) {
		return nil, refused
	})
	if !errors.Is(err, refused) {
		t.Fatalf("err = %v, want the refusal from before the push", err)
	}
	if out, err := exec.Command("git", "-C", origin, "rev-parse", "--verify", "--quiet", "refs/heads/job/build-1/attempt-b").CombinedOutput(); err == nil {
		t.Fatalf("refused push still reached origin: %s", out)
	}
}
