package previewhost

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
)

const runStateResultMargin = 2 * time.Second

type ownedContainer struct {
	name    string
	id      string
	running bool
}

func lifecycleOutcome(kind v1.PreviewLifecycleOutcomeKind, code v1.PreviewLifecycleErrorCode) *v1.PreviewLifecycleResultOutcome {
	return &v1.PreviewLifecycleResultOutcome{Kind: kind, Code: code}
}

func engineFailure(ctx context.Context) *v1.PreviewLifecycleResultOutcome {
	if ctx.Err() != nil {
		return lifecycleOutcome(v1.PreviewLifecycleUncertain, v1.PreviewLifecycleControllerTimeout)
	}
	return lifecycleOutcome(v1.PreviewLifecycleRetryable, v1.PreviewLifecycleControllerUnavailable)
}

func (d *Docker) ownedContainer(ctx context.Context, previewID, name string) (ownedContainer, *v1.PreviewLifecycleResultOutcome) {
	state, err := d.engine.InspectContainer(ctx, name)
	if errors.Is(err, ErrContainerMissing) {
		return ownedContainer{}, lifecycleOutcome(v1.PreviewLifecyclePermanent, v1.PreviewLifecycleResourceNotFound)
	}
	if err != nil {
		return ownedContainer{}, engineFailure(ctx)
	}
	if !d.ownsContainer(state, previewID) {
		return ownedContainer{}, lifecycleOutcome(v1.PreviewLifecyclePermanent, v1.PreviewLifecycleResourceNotFound)
	}
	return ownedContainer{name: name, id: state.ID, running: state.Running}, nil
}

func (d *Docker) ownsContainer(state ContainerState, previewID string) bool {
	return state.Labels[LabelPreviewHost] == d.cfg.RunnerID && state.Labels[LabelPreviewID] == previewID
}

func (d *Docker) restartContainerNames(previewID string, plan RestartPlan) []string {
	prefix := ResourcePrefix(d.cfg.RunnerID, previewID)
	names := make([]string, 0, len(plan.Services)+2)
	names = append(names, gatewayName(prefix))
	for _, service := range plan.Services {
		names = append(names, prefix+"-svc-"+service.Name)
	}
	return append(names, d.appName(previewID))
}

func (d *Docker) restartTargets(ctx context.Context, host journal.PreviewHost) (RestartPlan, []ownedContainer, *v1.PreviewLifecycleResultOutcome) {
	plan, err := ParseRestartPlan(host.RestartPlan)
	if err != nil {
		return RestartPlan{}, nil, lifecycleOutcome(v1.PreviewLifecyclePermanent, v1.PreviewLifecycleRedeployRequired)
	}
	names := d.restartContainerNames(host.PreviewID, plan)
	containers := make([]ownedContainer, 0, len(names))
	for _, name := range names {
		container, failure := d.ownedContainer(ctx, host.PreviewID, name)
		if failure != nil {
			return RestartPlan{}, nil, failure
		}
		containers = append(containers, container)
	}
	return plan, containers, nil
}

func (d *Docker) stopPreview(ctx context.Context, host journal.PreviewHost) LifecycleResult {
	stopCtx, cancel := context.WithTimeout(ctx, d.cfg.TeardownTimeout)
	defer cancel()
	_, containers, failure := d.restartTargets(stopCtx, host)
	if failure != nil {
		return LifecycleResult{Outcome: *failure}
	}
	for _, container := range slices.Backward(containers) {
		if !container.running {
			continue
		}
		if err := d.engine.StopContainer(stopCtx, container.id); err != nil {
			return LifecycleResult{Outcome: *engineFailure(ctx)}
		}
	}
	return LifecycleResult{
		Outcome: v1.PreviewLifecycleResultOutcome{
			Kind:          v1.PreviewLifecycleSucceeded,
			ResourceState: &v1.PreviewLifecycleResourceState{Kind: v1.PreviewLifecycleResourceStopped},
		},
		RunState: journal.PreviewHostStopped,
	}
}

func (d *Docker) startPreview(ctx context.Context, host journal.PreviewHost) LifecycleResult {
	plan, containers, failure := d.restartTargets(ctx, host)
	if failure != nil {
		return LifecycleResult{Outcome: *failure, NoStartIssued: true}
	}
	startFailed := func() LifecycleResult {
		return LifecycleResult{Outcome: *engineFailure(ctx), RunState: journal.PreviewHostRunning}
	}
	gateway, services, app := containers[0], containers[1:len(containers)-1], containers[len(containers)-1]
	if err := d.engine.StartContainer(ctx, gateway.id); err != nil {
		return startFailed()
	}
	servicesCtx, cancel := context.WithTimeout(ctx, d.cfg.PhaseTimeouts[v1.PreviewDeployPhaseServices])
	for index, service := range services {
		if err := d.engine.StartContainer(ctx, service.id); err != nil {
			cancel()
			return startFailed()
		}
		if health := plan.Services[index].Health; health != nil {
			_ = d.waitForService(servicesCtx, service.id, *health, &tailBuffer{limit: phaseLogLimit})
		}
	}
	cancel()
	if ctx.Err() != nil {
		return startFailed()
	}
	if err := d.engine.StartContainer(ctx, app.id); err != nil {
		return startFailed()
	}
	checks := d.startChecks(ctx, gateway.name, plan.HealthChecks)
	if ctx.Err() != nil {
		return LifecycleResult{Outcome: *engineFailure(ctx), RunState: journal.PreviewHostRunning}
	}
	return LifecycleResult{
		Outcome: v1.PreviewLifecycleResultOutcome{
			Kind:          v1.PreviewLifecycleSucceeded,
			ResourceState: &v1.PreviewLifecycleResourceState{Kind: v1.PreviewLifecycleResourceStarted, Checks: checks},
		},
		RunState: journal.PreviewHostRunning,
	}
}

func (d *Docker) healthWindow(ctx context.Context) (context.Context, context.CancelFunc) {
	healthCtx, cancel := context.WithTimeout(ctx, d.cfg.PhaseTimeouts[v1.PreviewDeployPhaseHealth])
	deadline, bounded := ctx.Deadline()
	if !bounded {
		return healthCtx, cancel
	}
	cappedCtx, capCancel := context.WithDeadline(healthCtx, deadline.Add(-runStateResultMargin))
	return cappedCtx, func() {
		capCancel()
		cancel()
	}
}

func (d *Docker) startChecks(ctx context.Context, gateway string, planned []v1.PreviewBlueprintHealthCheckV1) []v1.PreviewLifecycleStartCheck {
	checks := slices.Clone(planned)
	slices.SortFunc(checks, func(a, b v1.PreviewBlueprintHealthCheckV1) int { return strings.Compare(a.ID, b.ID) })
	healthCtx, cancel := d.healthWindow(ctx)
	defer cancel()
	results := make([]v1.PreviewLifecycleStartCheck, len(checks))
	remaining := len(checks)
	for remaining > 0 {
		if port, err := d.engine.HostPort(healthCtx, gateway, gatewayIngressPort); err == nil {
			for index, check := range checks {
				if results[index].Status == v1.PreviewLifecycleStartCheckPassed {
					continue
				}
				result, complete := d.probeCheck(healthCtx, port, check)
				if complete && result.Status == v1.PreviewObservationCheckPassed {
					results[index] = v1.PreviewLifecycleStartCheck{
						CheckID: check.ID, Status: v1.PreviewLifecycleStartCheckPassed, ObservedAt: observedNow(),
					}
					remaining--
				}
			}
		}
		if remaining == 0 {
			break
		}
		timer := time.NewTimer(d.cfg.HealthInterval)
		select {
		case <-healthCtx.Done():
			timer.Stop()
			remaining = 0
		case <-timer.C:
		}
	}
	gaveUp := observedNow()
	for index, check := range checks {
		if results[index].Status != v1.PreviewLifecycleStartCheckPassed {
			results[index] = v1.PreviewLifecycleStartCheck{CheckID: check.ID, Status: v1.PreviewLifecycleStartCheckFailed, ObservedAt: gaveUp}
		}
	}
	return results
}

func observedNow() time.Time {
	return time.Now().UTC().Truncate(time.Millisecond)
}
