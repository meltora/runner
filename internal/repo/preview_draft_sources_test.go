package repo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/example/app-runner/internal/previewdraft"
)

func writePreviewDraftFixture(t *testing.T, dir, path, content string) {
	t.Helper()
	full := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func linkPreviewDraftFixture(t *testing.T, dir, path, target string) {
	t.Helper()
	full := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, full); err != nil {
		t.Fatal(err)
	}
}

func newHostilePreviewDraftOrigin(t *testing.T, markers string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	scanFixtureGit(t, dir, "init", "-b", "main")
	marker := func(name string) string { return "#!/bin/sh\ntouch '" + filepath.Join(markers, name) + "'\n" }
	for _, hook := range []string{"post-checkout", "post-merge", "pre-commit", "reference-transaction"} {
		if err := os.WriteFile(filepath.Join(dir, ".git", "hooks", hook), []byte(marker(hook)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(markers, "fsmonitor.sh"), []byte(marker("fsmonitor")), 0o700); err != nil {
		t.Fatal(err)
	}
	config := "[filter \"canary\"]\n smudge = touch " + filepath.Join(markers, "filter") + "\n clean = cat\n required = true\n[core]\n fsmonitor = " + filepath.Join(markers, "fsmonitor.sh") + "\n hooksPath = " + filepath.Join(dir, ".git", "hooks") + "\n"
	writePreviewDraftFixture(t, dir, ".git/config.hostile", config)
	scanFixtureGit(t, dir, "config", "--add", "include.path", "config.hostile")
	writePreviewDraftFixture(t, dir, ".gitattributes", "*.json filter=canary\n* filter=lfs diff=lfs merge=lfs\n")
	writePreviewDraftFixture(t, dir, ".gitmodules", "[submodule \"libs/sub\"]\n path = libs/sub\n url = ./sub\n")
	writePreviewDraftFixture(t, dir, "package.json", `{"name":"fixture","scripts":{"build":"touch `+filepath.Join(markers, "script")+`"}}`)
	writePreviewDraftFixture(t, dir, "pnpm-lock.yaml", "lockfileVersion: '9.0'\n")
	writePreviewDraftFixture(t, dir, "Dockerfile", "version https://git-lfs.github.com/spec/v1\noid sha256:"+strings.Repeat("a", 64)+"\nsize 12\n")
	writePreviewDraftFixture(t, dir, "big/package.json", strings.Repeat("x", 262145))
	writePreviewDraftFixture(t, dir, "a/b/c/d/package.json", "{}")
	writePreviewDraftFixture(t, dir, "bun.lockb", "binary")
	linkPreviewDraftFixture(t, dir, "apps/web/package.json", "/etc/passwd")
	linkPreviewDraftFixture(t, dir, "apps/parent", "..")
	linkPreviewDraftFixture(t, dir, "loop/a", "b")
	linkPreviewDraftFixture(t, dir, "loop/b", "a")
	scanFixtureGit(t, dir, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "filter.canary.clean=cat", "add", ".")
	scanFixtureGit(t, dir, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "commit", "-m", "hostile")
	head := scanFixtureGit(t, dir, "rev-parse", "HEAD")
	scanFixtureGit(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+head+",libs/sub")
	scanFixtureGit(t, dir, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "commit", "-m", "gitlink")
	for _, name := range []string{"post-checkout", "post-merge", "pre-commit", "reference-transaction", "fsmonitor", "filter", "submodule", "script"} {
		_ = os.Remove(filepath.Join(markers, name))
	}
	return dir, scanFixtureGit(t, dir, "rev-parse", "HEAD")
}

func assertNoPreviewDraftMarkers(t *testing.T, markers string) {
	t.Helper()
	entries, err := os.ReadDir(markers)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "fsmonitor.sh" {
			t.Fatalf("repository code ran: marker %s exists", entry.Name())
		}
	}
}

func assertPreviewDraftTempGone(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "preview-blueprint-drafts"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temporary directories retained: %v", entries)
	}
}

func TestReadPreviewDraftSourcesRunsNothingFromAHostileOrigin(t *testing.T) {
	markers := t.TempDir()
	dir, sha := newHostilePreviewDraftOrigin(t, markers)
	root := t.TempDir()
	m := NewManager(root)
	m.AllowLocal = true
	var commands [][]string
	m.testGitObserver = func(args, _ []string) { commands = append(commands, args) }
	sources, err := m.ReadPreviewDraftSources(context.Background(), dir, "refs/heads/main", nil, PreviewDraftReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if sources.CommitSHA != sha {
		t.Fatalf("commit = %s want %s", sources.CommitSHA, sha)
	}
	var paths []string
	for _, file := range sources.Files {
		paths = append(paths, file.Path)
	}
	slices.Sort(paths)
	if got := strings.Join(paths, ","); got != "Dockerfile,package.json,pnpm-lock.yaml" {
		t.Fatalf("read = %s", got)
	}
	for _, file := range sources.Files {
		if file.Path == "Dockerfile" && !strings.HasPrefix(string(file.Content), "version https://git-lfs") {
			t.Fatal("LFS pointer was smudged")
		}
		if file.Path == "package.json" && !strings.Contains(string(file.Content), `"build"`) {
			t.Fatal("raw package.json changed")
		}
	}
	if strings.Join(sources.Present, ",") != "bun.lockb" {
		t.Fatalf("present = %v", sources.Present)
	}
	if sources.SymlinksSkipped != 4 || sources.FilesSkipped != 2 {
		t.Fatalf("symlinks %d files %d", sources.SymlinksSkipped, sources.FilesSkipped)
	}
	assertNoPreviewDraftMarkers(t, markers)
	assertPreviewDraftTempGone(t, root)
	for _, args := range commands {
		if slices.Contains(args, "checkout") || slices.Contains(args, "submodule") || slices.Contains(args, "lfs") {
			t.Fatalf("unexpected Git command %v", args)
		}
		if !slices.Contains(args, "core.hooksPath=/dev/null") || !slices.Contains(args, "core.fsmonitor=false") {
			t.Fatalf("Git ran without the fixed options: %v", args)
		}
	}
}

func TestReadPreviewDraftSourcesIgnoresGlobalTemplateAndFilters(t *testing.T) {
	markers := t.TempDir()
	dir, _ := newHostilePreviewDraftOrigin(t, markers)
	home := t.TempDir()
	template := filepath.Join(home, "templates", "hooks")
	if err := os.MkdirAll(template, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"post-checkout", "reference-transaction"} {
		if err := os.WriteFile(filepath.Join(template, hook), []byte("#!/bin/sh\ntouch '"+filepath.Join(markers, "template")+"'\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	config := "[init]\n templateDir = " + filepath.Dir(template) + "\n[filter \"canary\"]\n smudge = touch " + filepath.Join(markers, "global") + "\n required = true\n"
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.hooksPath")
	t.Setenv("GIT_CONFIG_VALUE_0", template)
	root := t.TempDir()
	m := NewManager(root)
	m.AllowLocal = true
	if _, err := m.ReadPreviewDraftSources(context.Background(), dir, "refs/heads/main", nil, PreviewDraftReadOptions{}); err != nil {
		t.Fatal(err)
	}
	assertNoPreviewDraftMarkers(t, markers)
	assertPreviewDraftTempGone(t, root)
}

func TestReadPreviewDraftSourcesReadDeadlineExpiresMidRead(t *testing.T) {
	markers := t.TempDir()
	dir, _ := newHostilePreviewDraftOrigin(t, markers)
	root := t.TempDir()
	m := NewManager(root)
	m.AllowLocal = true
	var reads atomic.Int32
	m.testGitObserver = func(args, _ []string) {
		if slices.Contains(args, "cat-file") && reads.Add(1) == 2 {
			time.Sleep(300 * time.Millisecond)
		}
	}
	sources, err := m.ReadPreviewDraftSources(context.Background(), dir, "refs/heads/main", nil, PreviewDraftReadOptions{ReadDeadline: 150 * time.Millisecond})
	if !errors.Is(err, ErrPreviewDraftReadDeadline) || sources.CommitSHA != "" || len(sources.Files) != 0 {
		t.Fatalf("partial result after the read deadline: %#v %v", sources, err)
	}
	if reads.Load() != 2 {
		t.Fatalf("reads = %d", reads.Load())
	}
	assertNoPreviewDraftMarkers(t, markers)
	assertPreviewDraftTempGone(t, root)
}

func TestReadPreviewDraftSourcesFailuresLeaveNothing(t *testing.T) {
	markers := t.TempDir()
	dir, _ := newHostilePreviewDraftOrigin(t, markers)
	root := t.TempDir()
	m := NewManager(root)
	m.AllowLocal = true
	if _, err := m.ReadPreviewDraftSources(context.Background(), dir, "refs/heads/missing", nil, PreviewDraftReadOptions{}); !errors.Is(err, ErrScanUnavailable) {
		t.Fatalf("missing branch: %v", err)
	}
	if _, err := m.ReadPreviewDraftSources(context.Background(), dir, "main", nil, PreviewDraftReadOptions{}); !errors.Is(err, ErrScanInvalidInput) {
		t.Fatalf("invalid branch: %v", err)
	}
	if _, err := NewManager(root).ReadPreviewDraftSources(context.Background(), dir, "refs/heads/main", nil, PreviewDraftReadOptions{}); !errors.Is(err, ErrScanInvalidInput) {
		t.Fatalf("local origin without AllowLocal: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.ReadPreviewDraftSources(ctx, dir, "refs/heads/main", nil, PreviewDraftReadOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
	assertPreviewDraftTempGone(t, root)
}

func TestReadPreviewDraftSourcesRefusesTooManyFiles(t *testing.T) {
	dir := t.TempDir()
	scanFixtureGit(t, dir, "init", "-b", "main")
	for index := range 201 {
		writePreviewDraftFixture(t, dir, filepath.Join("p", strings.Repeat("d", 1+index/50), string(rune('a'+index%26))+string(rune('a'+index/26)), "package.json"), "{}")
	}
	scanFixtureGit(t, dir, "add", ".")
	scanFixtureGit(t, dir, "commit", "-m", "many")
	root := t.TempDir()
	m := NewManager(root)
	m.AllowLocal = true
	sources, err := m.ReadPreviewDraftSources(context.Background(), dir, "refs/heads/main", nil, PreviewDraftReadOptions{})
	if !errors.Is(err, previewdraft.ErrLimit) || len(sources.Files) != 0 {
		t.Fatalf("201 files: %d %v", len(sources.Files), err)
	}
	assertPreviewDraftTempGone(t, root)
}

func TestReadPreviewDraftSourcesSupportsSHA256Origin(t *testing.T) {
	dir := t.TempDir()
	scanFixtureGit(t, dir, "init", "--object-format=sha256", "-b", "main")
	writePreviewDraftFixture(t, dir, "package.json", "{}")
	scanFixtureGit(t, dir, "add", ".")
	scanFixtureGit(t, dir, "commit", "-m", "sha256")
	m := NewManager(t.TempDir())
	m.AllowLocal = true
	sources, err := m.ReadPreviewDraftSources(context.Background(), dir, "refs/heads/main", nil, PreviewDraftReadOptions{})
	if err != nil || len(sources.CommitSHA) != 64 || len(sources.Files) != 1 {
		t.Fatalf("got %#v %v", sources, err)
	}
}
