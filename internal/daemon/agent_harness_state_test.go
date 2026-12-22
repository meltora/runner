package daemon

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func assertNoHarnessEntry(t *testing.T, paths []string) {
	t.Helper()
	for _, path := range paths {
		if strings.Contains(path, ".cc-writes") {
			t.Fatalf("harness state reached the result: %q in %v", path, paths)
		}
	}
}

func plantStagingDirectory(t *testing.T, root string, mode os.FileMode) {
	t.Helper()
	plantStagingDirectoryAt(t, root, "", mode)
}

func plantStagingDirectoryAt(t *testing.T, root, dir string, mode os.FileMode) {
	t.Helper()
	writeAgentFile(t, root, filepath.ToSlash(filepath.Join(dir, ".claude/.cc-writes/settings.json.tmp")), "{\"staged\":true}\n")
	staging := filepath.Join(root, dir, ".claude", ".cc-writes")
	if err := os.Chmod(staging, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(staging, 0o700) })
}

const nestedStagingParent = "src/i18n/locales"

func TestAgentHarnessStatePathMatchesTheStagingDirectoryAtAnyDepth(t *testing.T) {
	for rel, want := range map[string]bool{
		".claude/.cc-writes":                  true,
		"src/i18n/locales/.claude/.cc-writes": true,
		"a/.claude/.cc-writes":                true,
		".claude/.cc-writes/x":                false,
		".claude":                             false,
		"src/.cc-writes":                      false,
		"x.claude/.cc-writes":                 false,
		".claude/.cc-writes-other":            false,
		".Claude/.cc-writes":                  false,
		"a\n/.claude/.cc-writes":              false,
	} {
		if got := agentHarnessStatePath(rel); got != want {
			t.Fatalf("agentHarnessStatePath(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestPublishLeavesOutANestedUntrackedHarnessDirectoryTheRunnerCannotRead(t *testing.T) {
	requireNonRootPermissions(t)
	f := newAgentResultTest(t)
	writeAgentFile(t, f.checkout, "feature.txt", "real\n")
	plantStagingDirectoryAt(t, f.checkout, nestedStagingParent, 0o000)

	sha := f.publish(t)

	paths := f.trustedPaths(t, sha)
	assertNoHarnessEntry(t, paths)
	if !slices.Contains(paths, "feature.txt") {
		t.Fatalf("published paths = %v", paths)
	}
}

func TestIterativeCheckSnapshotSkipsANestedUnreadableHarnessDirectory(t *testing.T) {
	requireNonRootPermissions(t)
	f := newAgentResultTest(t)
	writeAgentFile(t, f.checkout, "feature.txt", "real\n")
	plantStagingDirectoryAt(t, f.checkout, nestedStagingParent, 0o000)

	for _, use := range []string{"agent check go-test", "preview evidence"} {
		result, err := f.jr.resolveAgentResult(context.Background(), f.repository(), use)
		if err != nil {
			t.Fatalf("the %s snapshot was refused: %v", use, err)
		}
		assertNoHarnessEntry(t, f.trustedPaths(t, result.commit))
		assertNoHarnessEntry(t, slices.Collect(maps.Keys(result.candidate.changes)))
	}
}

func TestPublishLeavesTheResultUnchangedWhenOnlyNestedHarnessStateWasWritten(t *testing.T) {
	f := newAgentResultTest(t)
	plantStagingDirectoryAt(t, f.checkout, nestedStagingParent, 0o700)

	sha := f.publish(t)

	if sha != f.base {
		t.Fatalf("nested harness state alone produced a result commit %s over %s", sha, f.base)
	}
	for _, path := range f.trustedPaths(t, sha) {
		if strings.Contains(path, ".claude") {
			t.Fatalf("an empty .claude entry reached the result: %q", path)
		}
	}
}

func TestPublishComparesANestedHarnessPathTrackedAtTheStartCommit(t *testing.T) {
	tracked := nestedStagingParent + "/.claude/.cc-writes/tracked.txt"
	f := newAgentResultTestWith(t, func(origin string) {
		writeAgentFile(t, origin, tracked, "base\n")
	})
	writeAgentFile(t, f.checkout, tracked, "changed by the agent\n")

	sha := f.publish(t)

	_, object := treeEntry(t, f, sha, tracked)
	if content := f.trustedGit(t, "cat-file", "blob", object); content != "changed by the agent" {
		t.Fatalf("tracked nested harness path content = %q", content)
	}
}

func TestPublishRefusesANestedTrackedHarnessPathTheRunnerCannotRead(t *testing.T) {
	requireNonRootPermissions(t)
	f := newAgentResultTestWith(t, func(origin string) {
		writeAgentFile(t, origin, nestedStagingParent+"/.claude/.cc-writes/tracked.txt", "base\n")
	})
	writeAgentFile(t, f.checkout, "feature.txt", "real\n")
	staging := filepath.Join(f.checkout, filepath.FromSlash(nestedStagingParent), ".claude", ".cc-writes")
	if err := os.Chmod(staging, 0o000); err != nil {
		t.Fatal(err)
	}
	restoreMode(t, staging, 0o700)

	assertRefused(t, f, unreadableEntryRefusal+nestedStagingParent+"/.claude/.cc-writes")
}

func TestPublishSkipsANestedUntrackedHarnessSymlinkWithoutFollowingIt(t *testing.T) {
	f := newAgentResultTest(t)
	outside := t.TempDir()
	writeAgentFile(t, outside, "secret.txt", "HOST-SECRET\n")
	writeAgentFile(t, f.checkout, "feature.txt", "real\n")
	claudeDir := filepath.Join(f.checkout, filepath.FromSlash(nestedStagingParent), ".claude")
	if err := os.MkdirAll(claudeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(claudeDir, ".cc-writes")); err != nil {
		t.Fatal(err)
	}

	sha := f.publish(t)

	assertNoHarnessEntry(t, f.trustedPaths(t, sha))
	if _, err := trustedGitTry(f.repository().Trusted.gitDir, "grep", "-q", "HOST-SECRET", sha); err == nil {
		t.Fatal("the symlink target was published")
	}
}

func TestPublishStillRefusesAnUnreadableEntryBesideANestedHarnessDirectory(t *testing.T) {
	requireNonRootPermissions(t)
	f := newAgentResultTest(t)
	plantStagingDirectoryAt(t, f.checkout, nestedStagingParent, 0o000)
	writeAgentFile(t, f.checkout, nestedStagingParent+"/other/file.txt", "hidden\n")
	other := filepath.Join(f.checkout, filepath.FromSlash(nestedStagingParent), "other")
	if err := os.Chmod(other, 0o000); err != nil {
		t.Fatal(err)
	}
	restoreMode(t, other, 0o700)

	assertRefused(t, f, unreadableEntryRefusal+nestedStagingParent+"/other")
}

func TestPublishLeavesOutAnUntrackedHarnessStagingDirectory(t *testing.T) {
	f := newAgentResultTest(t)
	writeAgentFile(t, f.checkout, "feature.txt", "real\n")
	plantStagingDirectory(t, f.checkout, 0o700)

	sha := f.publish(t)

	paths := f.trustedPaths(t, sha)
	assertNoHarnessEntry(t, paths)
	if !slices.Contains(paths, "feature.txt") {
		t.Fatalf("published paths = %v", paths)
	}
}

func TestPushedBuildBranchLeavesOutTheHarnessStagingDirectory(t *testing.T) {
	f := newAgentResultTest(t)
	writeAgentFile(t, f.checkout, "feature.txt", "real\n")
	plantStagingDirectory(t, f.checkout, 0o700)

	if err := f.finalizeWithPush(t); err != nil {
		t.Fatal(err)
	}

	paths := f.originPaths(t)
	assertNoHarnessEntry(t, paths)
	if !slices.Contains(paths, "feature.txt") {
		t.Fatalf("pushed paths = %v", paths)
	}
}

func TestPublishSkipsAnUntrackedHarnessDirectoryTheRunnerCannotRead(t *testing.T) {
	requireNonRootPermissions(t)
	f := newAgentResultTest(t)
	writeAgentFile(t, f.checkout, "feature.txt", "real\n")
	plantStagingDirectory(t, f.checkout, 0o000)

	sha := f.publish(t)

	paths := f.trustedPaths(t, sha)
	assertNoHarnessEntry(t, paths)
	if !slices.Contains(paths, "feature.txt") {
		t.Fatalf("published paths = %v", paths)
	}
}

func TestIterativeCheckSnapshotSkipsAnUnreadableHarnessDirectory(t *testing.T) {
	requireNonRootPermissions(t)
	f := newAgentResultTest(t)
	writeAgentFile(t, f.checkout, "feature.txt", "real\n")
	plantStagingDirectory(t, f.checkout, 0o000)

	result, err := f.jr.resolveAgentResult(context.Background(), f.repository(), "agent check go-test")
	if err != nil {
		t.Fatalf("the iterative snapshot was refused: %v", err)
	}

	paths := f.trustedPaths(t, result.commit)
	assertNoHarnessEntry(t, paths)
	if !slices.Contains(paths, "feature.txt") {
		t.Fatalf("snapshot paths = %v", paths)
	}
	if _, ok := result.candidate.changes[".claude/.cc-writes/settings.json.tmp"]; ok {
		t.Fatalf("change set = %v", result.candidate.changes)
	}
}

func TestPublishLeavesTheResultUnchangedWhenOnlyHarnessStateWasWritten(t *testing.T) {
	f := newAgentResultTest(t)
	plantStagingDirectory(t, f.checkout, 0o700)

	sha := f.publish(t)

	if sha != f.base {
		t.Fatalf("harness state alone produced a result commit %s over %s", sha, f.base)
	}
}

func TestPublishComparesAHarnessPathTrackedAtTheStartCommit(t *testing.T) {
	f := newAgentResultTestWith(t, func(origin string) {
		writeAgentFile(t, origin, ".claude/.cc-writes/tracked.txt", "base\n")
	})
	writeAgentFile(t, f.checkout, ".claude/.cc-writes/tracked.txt", "changed by the agent\n")

	sha := f.publish(t)

	_, object := treeEntry(t, f, sha, ".claude/.cc-writes/tracked.txt")
	if content := f.trustedGit(t, "cat-file", "blob", object); content != "changed by the agent" {
		t.Fatalf("tracked harness path content = %q", content)
	}
}

func TestPublishRefusesATrackedHarnessPathTheRunnerCannotRead(t *testing.T) {
	requireNonRootPermissions(t)
	f := newAgentResultTestWith(t, func(origin string) {
		writeAgentFile(t, origin, ".claude/.cc-writes/tracked.txt", "base\n")
	})
	writeAgentFile(t, f.checkout, "feature.txt", "real\n")
	staging := filepath.Join(f.checkout, ".claude", ".cc-writes")
	if err := os.Chmod(staging, 0o000); err != nil {
		t.Fatal(err)
	}
	restoreMode(t, staging, 0o700)

	assertRefused(t, f, unreadableEntryRefusal+".claude/.cc-writes")
}

func TestPublishSkipsAnUntrackedHarnessSymlinkWithoutFollowingIt(t *testing.T) {
	f := newAgentResultTest(t)
	outside := t.TempDir()
	writeAgentFile(t, outside, "secret.txt", "HOST-SECRET\n")
	writeAgentFile(t, f.checkout, "feature.txt", "real\n")
	if err := os.MkdirAll(filepath.Join(f.checkout, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(f.checkout, ".claude", ".cc-writes")); err != nil {
		t.Fatal(err)
	}

	sha := f.publish(t)

	paths := f.trustedPaths(t, sha)
	assertNoHarnessEntry(t, paths)
	if _, err := trustedGitTry(f.repository().Trusted.gitDir, "grep", "-q", "HOST-SECRET", sha); err == nil {
		t.Fatal("the symlink target was published")
	}
}

func TestPublishKeepsPathsOutsideTheHarnessList(t *testing.T) {
	f := newAgentResultTest(t)
	writeAgentFile(t, f.checkout, ".claude/settings.local.json", "{}\n")
	writeAgentFile(t, f.checkout, "src/.cc-writes/kept.txt", "kept\n")
	writeAgentFile(t, f.checkout, ".claude/.cc-writes-other/kept.txt", "kept\n")
	plantStagingDirectory(t, f.checkout, 0o700)

	sha := f.publish(t)

	paths := f.trustedPaths(t, sha)
	for _, want := range []string{".claude/settings.local.json", "src/.cc-writes/kept.txt", ".claude/.cc-writes-other/kept.txt"} {
		if !slices.Contains(paths, want) {
			t.Fatalf("%s was skipped: %v", want, paths)
		}
	}
	if slices.Contains(paths, ".claude/.cc-writes/settings.json.tmp") {
		t.Fatalf("listed path was published: %v", paths)
	}
}

func TestPublishLeavesHarnessStateOutOfEveryCandidateRoot(t *testing.T) {
	f := newAgentResultTest(t)
	wt := f.addWorktree(t, ".claude/worktrees/x", "agent-x")
	plantStagingDirectory(t, f.checkout, 0o700)
	plantStagingDirectory(t, wt, 0o700)
	writeAgentFile(t, wt, "feature.txt", "worktree work\n")

	sha := f.publish(t)

	paths := f.trustedPaths(t, sha)
	assertNoHarnessEntry(t, paths)
	if !slices.Contains(paths, "feature.txt") {
		t.Fatalf("published paths = %v", paths)
	}
}

func TestPublishLeavesNestedHarnessStateOutOfEveryCandidateRoot(t *testing.T) {
	f := newAgentResultTest(t)
	wt := f.addWorktree(t, ".claude/worktrees/x", "agent-x")
	plantStagingDirectoryAt(t, f.checkout, nestedStagingParent, 0o700)
	plantStagingDirectoryAt(t, wt, nestedStagingParent, 0o700)
	writeAgentFile(t, wt, "feature.txt", "worktree work\n")

	sha := f.publish(t)

	paths := f.trustedPaths(t, sha)
	assertNoHarnessEntry(t, paths)
	if !slices.Contains(paths, "feature.txt") {
		t.Fatalf("published paths = %v", paths)
	}
}

func TestNestedCandidatesSkipOnlyCandidateRootsBelowTheParent(t *testing.T) {
	for _, tc := range []struct {
		name       string
		candidates []agentCandidate
		want       []string
	}{
		{"no candidate roots", nil, nil},
		{"one candidate root", []agentCandidate{{relPath: "repo"}}, nil},
		{"two candidate roots", []agentCandidate{{relPath: "repo"}, {relPath: "repo/.claude/worktrees/x"}}, []string{".claude/worktrees/x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keys := slices.Sorted(maps.Keys(nestedCandidates(tc.candidates, "repo")))
			if !slices.Equal(keys, tc.want) {
				t.Fatalf("skips = %v, want %v", keys, tc.want)
			}
		})
	}
}
