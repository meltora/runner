package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/lease"
	"github.com/example/app-runner/internal/safeio"
)

func recoverDurableLeases(ctx context.Context, j *journal.Journal, leases *lease.Manager, now time.Time) ([]string, error) {
	persisted, err := j.LoadLeases(ctx)
	if err != nil {
		return nil, fmt.Errorf("load durable leases: %w", err)
	}
	var recovered []string
	for _, l := range persisted {
		if !l.ExpiresAt.After(now) {
			if err := j.ClearLease(ctx, l.AttemptID); err != nil {
				return nil, fmt.Errorf("clear expired durable lease: %w", err)
			}
			continue
		}
		if err := leases.Acquire(l); err != nil {
			return nil, fmt.Errorf("restore durable lease: %w", err)
		}
		recovered = append(recovered, l.AttemptID)
	}
	return recovered, nil
}

func recoverStartupJobState(stateDir string, cleanupJobs bool, reclaim func(context.Context, []string) error) error {
	var remove func(string) bool
	if cleanupJobs {
		remove = func(string) bool { return true }
	}
	return recoverStartupJobStateKeeping(stateDir, remove, reclaim)
}

func startupJobStateRemoval(ctx context.Context, j *journal.Journal, stateDir string, recovered []string) (func(string) bool, error) {
	if len(recovered) == 0 {
		return func(string) bool { return true }, nil
	}
	recorded, err := j.LeaseDirectories(ctx)
	if err != nil {
		return nil, fmt.Errorf("read recovered job directories: %w", err)
	}
	remove, ok := keepRecordedJobPaths(stateDir, recorded, recovered)
	if !ok {
		return nil, nil
	}
	return remove, nil
}

func recoverStartupJobStateKeeping(stateDir string, remove func(string) bool, reclaim func(context.Context, []string) error) error {
	reclaimErr := reclaimStaleWorkIntakeProposalExecutions(stateDir, reclaim)
	if err := cleanupStaleWorkIntakeProposalExecutions(stateDir, nil); err != nil {
		return errors.Join(fmt.Errorf("cleanup stale work intake proposal executions: %w", err), reclaimErr)
	}
	if err := sweepAgentPromptFiles(stateDir); err != nil {
		return fmt.Errorf("remove leftover agent prompt files: %w", err)
	}
	if remove == nil {
		return nil
	}
	if err := cleanupJobState(context.Background(), stateDir, remove, reclaim); err != nil {
		return fmt.Errorf("cleanup orphaned job state: %w", err)
	}
	return nil
}

func reclaimStaleWorkIntakeProposalExecutions(stateDir string, reclaim func(context.Context, []string) error) error {
	if reclaim == nil {
		return nil
	}
	parent := filepath.Join(stateDir, workIntakeProposalExecutionRootName)
	entries, err := os.ReadDir(parent)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var roots []string
	for _, entry := range entries {
		if entry.IsDir() && workIntakeProposalExecutionNamePattern.MatchString(entry.Name()) {
			roots = append(roots, filepath.Join(parent, entry.Name()))
		}
	}
	if len(roots) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), ownershipOperationTimeout)
	defer cancel()
	if err := reclaim(ctx, roots); err != nil {
		return fmt.Errorf("re-own stale work intake proposal executions: %w", err)
	}
	var errs []error
	for _, root := range roots {
		errs = append(errs, safeio.MakeTreeRemovable(root))
	}
	return errors.Join(errs...)
}
