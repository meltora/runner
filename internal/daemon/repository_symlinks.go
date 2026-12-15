package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/repo"
	"github.com/example/app-runner/internal/scanner"
)

func (jr *jobRunner) skipRepositorySymlinks(
	ctx context.Context,
	manager *repo.Manager,
	repository checkedOutRepository,
	inventory scanner.Inventory,
) (scanner.Inventory, error) {
	kept := make([]v1.AgentConfigDiscoveryItem, 0, len(inventory.Items))
	for _, item := range inventory.Items {
		if item.SourceType != v1.AgentConfigSymlink || item.Decision != v1.AgentConfigDecisionRejected {
			kept = append(kept, item)
			continue
		}
		if err := hideWorkspaceSymlink(ctx, manager, repository.WorkDir, item.Path); err != nil {
			return inventory, fmt.Errorf("skip repository symlink %s: %w", safeFailurePath(item.Path), err)
		}
		jr.logger.Warn("skipped repository symlink; it is not imported and the agent cannot follow it",
			"repository", repository.ID, "path", safeFailurePath(item.Path))
	}
	return scanner.Inventory{Items: kept, Contents: inventory.Contents}, nil
}

func hideWorkspaceSymlink(ctx context.Context, manager *repo.Manager, workDir, relativePath string) error {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	name := filepath.FromSlash(relativePath)
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("path is no longer a symlink")
	}
	if _, err := manager.Git(ctx, workDir, "update-index", "--skip-worktree", "--", filepath.ToSlash(relativePath)); err != nil {
		return err
	}
	return root.Remove(name)
}
