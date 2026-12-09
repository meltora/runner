package daemon

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/journal"
	"github.com/example/app-runner/internal/previewhost"
)

var testRestartPlan = []byte(`{"schema_version":1,"services":[{"name":"db","health":{"command":["pg_isready"],"interval_seconds":1}}],"health_checks":[{"id":"root","path":"/","expected_status":200}]}`)

type runStateController struct {
	*fakePreviewHostController
	runMu         sync.Mutex
	results       map[v1.PreviewLifecycleAction]previewhost.LifecycleResult
	log           []string
	blockStart    bool
	startEntered  chan struct{}
	releaseStart  chan struct{}
	holdCancelled chan struct{}
	applyDelay    time.Duration
}

func newRunStateController() *runStateController {
	return &runStateController{
		fakePreviewHostController: &fakePreviewHostController{},
		results:                   map[v1.PreviewLifecycleAction]previewhost.LifecycleResult{},
		startEntered:              make(chan struct{}, 4),
		releaseStart:              make(chan struct{}),
	}
}

func (c *runStateController) record(entry string) {
	c.runMu.Lock()
	c.log = append(c.log, entry)
	c.runMu.Unlock()
}

func (c *runStateController) entries() []string {
	c.runMu.Lock()
	defer c.runMu.Unlock()
	return slices.Clone(c.log)
}

func (c *runStateController) applied() int {
	count := 0
	for _, entry := range c.entries() {
		if strings.HasPrefix(entry, "apply ") {
			count++
		}
	}
	return count
}

func (c *runStateController) setResult(action v1.PreviewLifecycleAction, result previewhost.LifecycleResult) {
	c.runMu.Lock()
	c.results[action] = result
	c.runMu.Unlock()
}

func startedRunStateResult() previewhost.LifecycleResult {
	return previewhost.LifecycleResult{
		Outcome: v1.PreviewLifecycleResultOutcome{
			Kind: v1.PreviewLifecycleSucceeded,
			ResourceState: &v1.PreviewLifecycleResourceState{
				Kind: v1.PreviewLifecycleResourceStarted,
				Checks: []v1.PreviewLifecycleStartCheck{{
					CheckID: "root", Status: v1.PreviewLifecycleStartCheckPassed,
					ObservedAt: time.Now().UTC().Truncate(time.Millisecond),
				}},
			},
		},
		RunState: journal.PreviewHostRunning,
	}
}

func (c *runStateController) ApplyLifecycle(ctx context.Context, request previewhost.LifecycleRequest) previewhost.LifecycleResult {
	action := request.Operation.Action
	c.record("apply " + string(action) + " " + request.Host.PreviewID)
	c.runMu.Lock()
	block := c.blockStart && action == v1.PreviewLifecycleStart
	result, set := c.results[action]
	delay := c.applyDelay
	c.runMu.Unlock()
	if block {
		c.startEntered <- struct{}{}
		select {
		case <-c.releaseStart:
			return startedRunStateResult()
		case <-ctx.Done():
		}
		c.runMu.Lock()
		hold := c.holdCancelled
		c.runMu.Unlock()
		c.record("start cancelled " + request.Host.PreviewID)
		if hold != nil {
			<-hold
		}
		return previewhost.LifecycleResult{
			Outcome:  v1.PreviewLifecycleResultOutcome{Kind: v1.PreviewLifecycleUncertain, Code: v1.PreviewLifecycleControllerTimeout},
			RunState: journal.PreviewHostRunning,
		}
	}
	if delay > 0 {
		time.Sleep(delay)
	}
	if set {
		return result
	}
	switch action {
	case v1.PreviewLifecycleStart:
		return startedRunStateResult()
	case v1.PreviewLifecycleStop:
		return previewhost.LifecycleResult{
			Outcome: v1.PreviewLifecycleResultOutcome{
				Kind: v1.PreviewLifecycleSucceeded, ResourceState: &v1.PreviewLifecycleResourceState{Kind: v1.PreviewLifecycleResourceStopped},
			},
			RunState: journal.PreviewHostStopped,
		}
	case v1.PreviewLifecycleExtend:
		return previewhost.LifecycleResult{Outcome: hostedExtendSucceeded(request.Operation)}
	}
	return previewhost.LifecycleResult{Outcome: v1.PreviewLifecycleResultOutcome{
		Kind: v1.PreviewLifecycleSucceeded,
		ResourceState: &v1.PreviewLifecycleResourceState{
			Kind: v1.PreviewLifecycleResourceDestroyed, Disposition: v1.PreviewLifecycleDestroyed,
		},
	}}
}

func (c *runStateController) Recover(_ context.Context, host journal.PreviewHost) error {
	c.record("recover " + host.PreviewID)
	return nil
}

type runStateFixture struct {
	d          *Daemon
	controller *runStateController
	deploy     v1.PreviewDeployOperation
	events     *previewHostingEvents
	tunnel     *fakePreviewTunnel
}

func newRunStateFixture(t *testing.T, mutate func(*journal.PreviewHost)) runStateFixture {
	t.Helper()
	jr, _ := testJobRunner(t)
	controller := newRunStateController()
	jr.d.previewHostController = controller
	tunnel := newFakePreviewTunnel()
	jr.d.previewTunnel = tunnel
	deploy := *validPreviewDeployCommand().PreviewDeploy
	if mutate != nil {
		insertHostedPreviewHost(t, jr.d, deploy, func(host *journal.PreviewHost) {
			host.RestartPlan = testRestartPlan
			mutate(host)
		})
	}
	return runStateFixture{
		d: jr.d, controller: controller, deploy: deploy, events: capturePreviewHostingEvents(jr.d), tunnel: tunnel,
	}
}

func keepHost(*journal.PreviewHost) {}

func hostedRunStateCommand(action v1.PreviewLifecycleAction, deploy v1.PreviewDeployOperation, keySuffix string) v1.CommandPayload {
	command := validHostedPreviewLifecycleCommand(action, deploy)
	command.PreviewLifecycle.IdempotencyKey = "preview-lifecycle-" + strings.Repeat(keySuffix, 64)
	command.PreviewLifecycle.PreviewLifecycleOperationID = "preview-lifecycle-operation-" + strings.Repeat(keySuffix, 64)
	sealHostedPreviewLifecycle(command.PreviewLifecycle)
	return command
}

func (f runStateFixture) run(t *testing.T, command v1.CommandPayload, idSuffix string) error {
	t.Helper()
	return f.d.executeCommand(context.Background(), v1.Envelope{ID: hostedLifecycleCommandID(idSuffix)}, command)
}

func (f runStateFixture) runInBackground(command v1.CommandPayload, idSuffix string) <-chan error {
	done := make(chan error, 1)
	go func() {
		done <- f.d.executeCommand(context.Background(), v1.Envelope{ID: hostedLifecycleCommandID(idSuffix)}, command)
	}()
	return done
}

func (f runStateFixture) awaitStartEntered(t *testing.T) {
	t.Helper()
	select {
	case <-f.controller.startEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("start did not reach the controller")
	}
}

func awaitCommandResult(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("command did not finish")
	}
	return nil
}

func (f runStateFixture) lifecycleEvents() []v1.PreviewLifecycleResultEvent {
	_, _, lifecycles := f.events.snapshot()
	return lifecycles
}

func (f runStateFixture) lastOutcome(t *testing.T) v1.PreviewLifecycleResultOutcome {
	t.Helper()
	lifecycles := f.lifecycleEvents()
	if len(lifecycles) == 0 {
		t.Fatal("no lifecycle result was published")
	}
	return lifecycles[len(lifecycles)-1].Outcome
}

func (f runStateFixture) host(t *testing.T) journal.PreviewHost {
	t.Helper()
	return previewHostState(t, f.d, f.deploy.IdempotencyKey)
}
