package daemon

import (
	"context"
	"path"
	"slices"
	"strings"
)

func (t *trustedResultRepository) keepHiddenPath(relativePath string) {
	clean := path.Clean(strings.ReplaceAll(relativePath, "\\", "/"))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !slices.Contains(t.hiddenPaths, clean) {
		t.hiddenPaths = append(t.hiddenPaths, clean)
	}
}

func (t *trustedResultRepository) restoreHiddenDeletions(ctx context.Context, cache *candidateCache, start string) error {
	if len(t.hiddenPaths) == 0 {
		return nil
	}
	args := []string{"diff-index", "--cached", "--name-only", "-z", "--no-renames", "--ignore-submodules=none", "--diff-filter=D", start, "--"}
	args = append(args, t.hiddenPaths...)
	listing, err := t.gitAt(ctx, t.indexedGit(cache, "GIT_LITERAL_PATHSPECS=1"), args...)
	if err != nil {
		return err
	}
	var deleted []string
	for _, entry := range strings.Split(string(listing), "\x00") {
		if entry != "" {
			deleted = append(deleted, entry)
		}
	}
	if len(deleted) == 0 {
		return nil
	}
	options := t.indexedGit(cache, "GIT_LITERAL_PATHSPECS=1")
	options.stdin = strings.NewReader(strings.Join(deleted, "\x00") + "\x00")
	_, err = t.gitAt(ctx, options, "reset", "-q", start, "--pathspec-from-file=-", "--pathspec-file-nul")
	return err
}
