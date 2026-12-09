package daemon

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewhost"
)

const (
	previewHostRunStateInterval       = 5 * time.Minute
	previewHostRunStateObserveTimeout = 30 * time.Second
)

type previewHostRunStateObserver interface {
	ObserveRunState(ctx context.Context, host journal.PreviewHost) previewhost.RunStateObservation
}

type previewHostRunStateCandidate struct {
	host                journal.PreviewHost
	generation          uint64
	emergencyGeneration uint64
}

type previewHostRunStateProposal struct {
	candidate      previewHostRunStateCandidate
	to             journal.PreviewHostRunState
	classification string
	observedAt     time.Time
}

type previewHostRunStateTransition struct {
	PreviewID      string
	IdempotencyKey string
	From           journal.PreviewHostRunState
	To             journal.PreviewHostRunState
	Classification string
}

func (d *Daemon) reconcilePreviewHostRunStates(ctx context.Context) error {
	observer, ok := d.previewHostController.(previewHostRunStateObserver)
	if !ok {
		return nil
	}
	d.previewHostRunStateMu.Lock()
	defer d.previewHostRunStateMu.Unlock()
	passCtx, abort := context.WithCancel(ctx)
	defer abort()
	candidates, err := d.previewHostRunStateCandidates(ctx, abort)
	defer d.clearPreviewHostRunStateAbort()
	if err != nil {
		return err
	}
	var proposals []previewHostRunStateProposal
	unobservable := 0
	for _, candidate := range candidates {
		observeCtx, cancel := context.WithTimeout(passCtx, previewHostRunStateObserveTimeout)
		observed := observer.ObserveRunState(observeCtx, candidate.host)
		observedAt := d.previewHostNow()
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if passCtx.Err() != nil {
			return nil
		}
		if observed.Unobservable() {
			unobservable++
		}
		d.warnIncompletePreviewHost(candidate.host, observed)
		if to := observed.Reconciled(candidate.host.RunState); to != candidate.host.RunState {
			proposals = append(proposals, previewHostRunStateProposal{
				candidate: candidate, to: to, classification: observed.Classification(), observedAt: observedAt,
			})
		}
	}
	if unobservable > 0 {
		d.logger.Warn("hosted preview run state unobservable", "previews", unobservable)
	}
	transitions, err := d.commitPreviewHostRunStates(ctx, proposals)
	for _, transition := range transitions {
		d.logger.Info("hosted preview run state reconciled", "preview_id", transition.PreviewID,
			"from", string(transition.From), "to", string(transition.To), "classification", transition.Classification)
	}
	return errors.Join(err, d.deliverPreviewHostRunStateReports(ctx))
}

func (d *Daemon) clearPreviewHostRunStateAbort() {
	d.previewHostMu.Lock()
	d.previewHostRunStateAbort = nil
	d.previewHostMu.Unlock()
}

func (d *Daemon) previewHostRunStateCandidates(
	ctx context.Context,
	abort context.CancelFunc,
) ([]previewHostRunStateCandidate, error) {
	d.previewHostMu.Lock()
	defer d.previewHostMu.Unlock()
	d.previewHostRunStateAbort = abort
	hosts, err := d.journal.PreviewHostsInStates(ctx, journal.PreviewHostDeployed)
	if err != nil {
		return nil, err
	}
	now := d.previewHostNow()
	deployed := make(map[string]struct{}, len(hosts))
	var candidates []previewHostRunStateCandidate
	for _, host := range hosts {
		deployed[host.IdempotencyKey] = struct{}{}
		if previewHostExpired(host, now) || d.previewHostInFlightLocked(host.IdempotencyKey) {
			continue
		}
		if _, err := previewhost.ParseRestartPlan(host.RestartPlan); err != nil {
			continue
		}
		candidates = append(candidates, previewHostRunStateCandidate{
			host:                host,
			generation:          d.previewHostLifecycleGenerationLocked(host.IdempotencyKey),
			emergencyGeneration: d.previewHostEmergencyGeneration,
		})
	}
	for key := range d.previewHostLifecycleGenerations {
		if _, live := deployed[key]; !live {
			delete(d.previewHostLifecycleGenerations, key)
		}
	}
	for key := range d.previewHostRunStateWarned {
		if _, live := deployed[key]; !live {
			delete(d.previewHostRunStateWarned, key)
		}
	}
	return candidates, nil
}

func (d *Daemon) warnIncompletePreviewHost(host journal.PreviewHost, observed previewhost.RunStateObservation) {
	roles := observed.IncompleteRoles()
	if len(roles) == 0 {
		delete(d.previewHostRunStateWarned, host.IdempotencyKey)
		return
	}
	if _, warned := d.previewHostRunStateWarned[host.IdempotencyKey]; warned {
		return
	}
	if d.previewHostRunStateWarned == nil {
		d.previewHostRunStateWarned = make(map[string]struct{})
	}
	d.previewHostRunStateWarned[host.IdempotencyKey] = struct{}{}
	names := make([]string, len(roles))
	for index, role := range roles {
		names[index] = string(role)
	}
	d.logger.Warn("hosted preview containers missing or foreign", "preview_id", host.PreviewID, "roles", strings.Join(names, ","))
}

func (d *Daemon) commitPreviewHostRunStates(
	ctx context.Context,
	proposals []previewHostRunStateProposal,
) ([]previewHostRunStateTransition, error) {
	if len(proposals) == 0 {
		return nil, nil
	}
	d.previewHostMu.Lock()
	defer d.previewHostMu.Unlock()
	var transitions []previewHostRunStateTransition
	var errs []error
	for _, proposal := range proposals {
		snapshot := proposal.candidate.host
		current, found, err := d.journal.PreviewHostByIdempotencyKey(ctx, snapshot.IdempotencyKey)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !found || !d.previewHostRunStateCommittableLocked(proposal.candidate, current) {
			continue
		}
		if err := d.commitPreviewHostRunState(ctx, current, proposal); err != nil {
			errs = append(errs, err)
			continue
		}
		if proposal.to == journal.PreviewHostStopped {
			d.resetPreviewTunnel(current.PreviewID)
		}
		transitions = append(transitions, previewHostRunStateTransition{
			PreviewID: current.PreviewID, IdempotencyKey: current.IdempotencyKey,
			From: current.RunState, To: proposal.to, Classification: proposal.classification,
		})
	}
	return transitions, errors.Join(errs...)
}

func (d *Daemon) commitPreviewHostRunState(
	ctx context.Context,
	current journal.PreviewHost,
	proposal previewHostRunStateProposal,
) error {
	if current.RunState == journal.PreviewHostRunning && proposal.to == journal.PreviewHostStopped {
		return d.commitPreviewHostStoppedWithReport(ctx, current, proposal.observedAt)
	}
	return d.journal.UpdatePreviewHost(ctx, journal.PreviewHostUpdate{
		IdempotencyKey: current.IdempotencyKey, State: journal.PreviewHostDeployed, RunState: proposal.to,
	})
}

func (d *Daemon) previewHostRunStateCommittableLocked(
	candidate previewHostRunStateCandidate,
	current journal.PreviewHost,
) bool {
	return current.State == journal.PreviewHostDeployed &&
		!previewHostExpired(current, d.previewHostNow()) &&
		current.RunState == candidate.host.RunState &&
		!d.previewHostInFlightLocked(current.IdempotencyKey) &&
		d.previewHostLifecycleGenerationLocked(current.IdempotencyKey) == candidate.generation &&
		d.previewHostEmergencyGeneration == candidate.emergencyGeneration
}
