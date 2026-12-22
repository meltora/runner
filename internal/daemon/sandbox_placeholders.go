package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

const emptyBlobSHA = "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391"

var sandboxRootPlaceholders = []string{
	".bash_profile", ".bashrc", ".gitconfig", ".gitmodules", ".idea", ".profile", ".ripgreprc",
	".vscode", ".zprofile", ".zshrc",
}

var sandboxDirectoryPlaceholders = []string{
	".mcp.json",
	".claude/agents", ".claude/commands", ".claude/hooks", ".claude/launch.json", ".claude/loop.md",
	".claude/output-styles", ".claude/routines", ".claude/scheduled_tasks.json", ".claude/settings.json",
	".claude/settings.local.json", ".claude/skills", ".claude/workflows",
}

func sandboxPlaceholderPath(rel string) bool {
	if slices.Contains(sandboxRootPlaceholders, rel) {
		return true
	}
	for _, name := range sandboxDirectoryPlaceholders {
		if rel == name || strings.HasSuffix(rel, "/"+name) {
			return true
		}
	}
	return false
}

func (c *candidateCopy) notePlaceholder(child string, info fs.FileInfo) {
	if info.Size() == 0 && !strings.ContainsAny(child, "\n\r") && sandboxPlaceholderPath(child) {
		c.placeholders = append(c.placeholders, child)
	}
}

func (t *trustedResultRepository) dropPlaceholders(ctx context.Context, start string, copied *candidateCopy) ([]string, error) {
	if len(copied.placeholders) == 0 {
		return nil, nil
	}
	tracked, err := t.trackedPaths(ctx, start, copied.placeholders)
	if err != nil {
		return nil, err
	}
	var dropped []string
	for _, rel := range copied.placeholders {
		if tracked[rel] {
			continue
		}
		info, err := copied.target.Lstat(rel)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() != 0 {
			continue
		}
		if err := copied.target.Remove(rel); err != nil {
			return nil, err
		}
		delete(copied.out().next, rel)
		dropped = append(dropped, rel)
	}
	return dropped, nil
}

func (t *trustedResultRepository) trackedPaths(ctx context.Context, start string, paths []string) (map[string]bool, error) {
	var input strings.Builder
	for _, rel := range paths {
		input.WriteString(start + ":" + rel + "\n")
	}
	options := trustedGitOptions{gitDir: t.gitDir, stdin: strings.NewReader(input.String())}
	output, err := t.gitAt(ctx, options, "cat-file", "--batch-check")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	if len(lines) != len(paths) {
		return nil, fmt.Errorf("unexpected trusted object check output")
	}
	tracked := map[string]bool{}
	for index, rel := range paths {
		if !strings.HasSuffix(lines[index], " missing") {
			tracked[rel] = true
		}
	}
	return tracked, nil
}

func (t *trustedResultRepository) unlistedRootEmptyFiles(ctx context.Context, start string, changes map[string]string) ([]string, error) {
	var added []string
	for rel, change := range changes {
		mode, sha, _ := strings.Cut(change, " ")
		if strings.Contains(rel, "/") || sha != emptyBlobSHA || !strings.HasPrefix(mode, "100") {
			continue
		}
		if !sandboxPlaceholderPath(rel) && !strings.ContainsAny(rel, "\n\r") {
			added = append(added, rel)
		}
	}
	if len(added) == 0 {
		return nil, nil
	}
	tracked, err := t.trackedPaths(ctx, start, added)
	if err != nil {
		return nil, err
	}
	added = slices.DeleteFunc(added, func(rel string) bool { return tracked[rel] })
	slices.Sort(added)
	return added, nil
}
