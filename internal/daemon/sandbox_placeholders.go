package daemon

import (
	"context"
	"io/fs"
	"slices"
	"strings"
)

const emptyBlobSHA = "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391"

var sandboxPlaceholders = []string{
	".bash_profile", ".bashrc", ".gitconfig", ".gitmodules", ".idea", ".mcp.json", ".profile",
	".ripgreprc", ".vscode", ".zprofile", ".zshrc",
	".claude/agents", ".claude/commands", ".claude/hooks", ".claude/launch.json", ".claude/loop.md",
	".claude/output-styles", ".claude/routines", ".claude/scheduled_tasks.json", ".claude/settings.json",
	".claude/settings.local.json", ".claude/skills", ".claude/workflows",
}

func (t *trustedResultRepository) untrackedPlaceholders(ctx context.Context, start string) (map[string]bool, error) {
	tracked, err := t.trackedAt(ctx, start, sandboxPlaceholders)
	if err != nil {
		return nil, err
	}
	untracked := map[string]bool{}
	for _, rel := range sandboxPlaceholders {
		if !tracked[rel] {
			untracked[rel] = true
		}
	}
	return untracked, nil
}

func (t *trustedResultRepository) trackedAt(ctx context.Context, start string, paths []string) (map[string]bool, error) {
	tracked := map[string]bool{}
	if len(paths) == 0 {
		return tracked, nil
	}
	listed, err := t.git(ctx, append([]string{"ls-tree", "-z", "--name-only", start, "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	for name := range strings.SplitSeq(string(listed), "\x00") {
		if name != "" {
			tracked[name] = true
		}
	}
	return tracked, nil
}

func isSandboxPlaceholder(placeholders map[string]bool, child string, info fs.FileInfo) bool {
	return placeholders[child] && info.Mode().IsRegular() && info.Size() == 0
}

func (t *trustedResultRepository) unlistedRootEmptyFiles(ctx context.Context, start string, changes map[string]string) ([]string, error) {
	var added []string
	for rel, change := range changes {
		mode, sha, _ := strings.Cut(change, " ")
		if strings.Contains(rel, "/") || sha != emptyBlobSHA || !strings.HasPrefix(mode, "100") {
			continue
		}
		if !slices.Contains(sandboxPlaceholders, rel) {
			added = append(added, rel)
		}
	}
	tracked, err := t.trackedAt(ctx, start, added)
	if err != nil {
		return nil, err
	}
	added = slices.DeleteFunc(added, func(rel string) bool { return tracked[rel] })
	slices.Sort(added)
	return added, nil
}
