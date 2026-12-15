package daemon

import (
	"context"

	v1 "github.com/example/app-runner/api/runner/v1"
)

func (jr *jobRunner) recordPreparedWorkspace(ctx context.Context, index int, kind v1.JobKind) error {
	repository := jr.repositories[index]
	fingerprint, err := worktreeFingerprint(ctx, repository.WorkDir)
	if err != nil {
		return err
	}
	repository.Fingerprint = fingerprint
	if kind == v1.JobKindPlan {
		digests, err := planCheckoutBaseline(repository.WorkDir)
		if err != nil {
			return err
		}
		repository.PlanBaseline = newPlanCheckoutEvidence(digests)
	}
	repositories := append([]checkedOutRepository(nil), jr.repositories...)
	repositories[index] = repository
	jr.repositories = repositories
	return nil
}

func (jr *jobRunner) refreshWorkspaceFingerprint(ctx context.Context, dir string) error {
	for index, repository := range jr.repositories {
		if repository.WorkDir != dir || repository.Fingerprint == "" {
			continue
		}
		fingerprint, err := worktreeFingerprint(ctx, dir)
		if err != nil {
			return err
		}
		repositories := append([]checkedOutRepository(nil), jr.repositories...)
		repositories[index].Fingerprint = fingerprint
		jr.repositories = repositories
	}
	return nil
}
