package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/repo"
	"github.com/example/app-runner/internal/scanner"
)

func (jr *jobRunner) skipRejectedRepositoryItems(
	ctx context.Context,
	manager *repo.Manager,
	repository checkedOutRepository,
	inventory scanner.Inventory,
) (scanner.Inventory, error) {
	kept := make([]v1.AgentConfigDiscoveryItem, 0, len(inventory.Items))
	for _, item := range inventory.Items {
		if item.Decision != v1.AgentConfigDecisionRejected {
			kept = append(kept, item)
			continue
		}
		if err := hideWorkspaceItem(ctx, manager, repository.WorkDir, item.Path); err != nil {
			return inventory, fmt.Errorf("skip rejected repository file %s: %w", safeFailurePath(item.Path), err)
		}
		if repository.Trusted != nil {
			repository.Trusted.keepHiddenPath(item.Path)
		}
		jr.logger.Warn("skipped rejected repository file; it is kept out of the workspace and never reaches the agent",
			"repository", repository.ID, "path", safeFailurePath(item.Path), "reason", item.Reason)
	}
	return scanner.Inventory{Items: kept, Contents: inventory.Contents}, nil
}

func hideWorkspaceItem(ctx context.Context, manager *repo.Manager, workDir, relativePath string) error {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	name := filepath.FromSlash(relativePath)
	if _, err := root.Lstat(name); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	gitPath := filepath.ToSlash(relativePath)
	tracked, err := manager.Git(ctx, workDir, "ls-files", "-z", "--", ":(literal)"+gitPath)
	if err != nil {
		return err
	}
	paths := []string{"update-index", "--skip-worktree", "--"}
	for _, entry := range strings.Split(tracked, "\x00") {
		if entry = strings.TrimSpace(entry); entry != "" {
			paths = append(paths, entry)
		}
	}
	if len(paths) > 3 {
		if _, err := manager.Git(ctx, workDir, paths...); err != nil {
			return err
		}
	}
	if err := root.RemoveAll(name); err != nil {
		return err
	}
	if _, err := root.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("rejected file is still in the workspace")
	}
	return nil
}
