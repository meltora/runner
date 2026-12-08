package assistantbrowser

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/browsermask"
)

const (
	failureNavigationBlocked      = "navigation_blocked"
	failureElementNotFound        = "element_not_found"
	failureElementNotInteractable = "element_not_interactable"
	failureActionTimeout          = "action_timeout"
	defaultActionTimeout          = 30 * time.Second
	actionPollInterval            = 20 * time.Millisecond
	navigationStartWindow         = 500 * time.Millisecond
	mainContextWait               = 2 * time.Second
	pageReportTimeout             = 2 * time.Second
)

var errNoMainContext = errors.New("assistant browser: no main execution context")

type actionOutput struct {
	failure    string
	status     int
	snapshot   *capturedText
	screenshot *v1.AssistantBrowserScreenshot
	console    *consoleCapture
	network    *networkCapture
}

type actionRun struct {
	ctx     context.Context
	cancel  context.CancelFunc
	expired atomic.Bool
	s       *session
	op      v1.AssistantBrowserActionOperation
}

func ExecuteAction(ctx context.Context, page *Page, op v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent {
	started := time.Now()
	run := startActionRun(ctx, page.s, op)
	defer run.cancel()
	_, blocked := page.s.page.navigationCounters()
	output := run.execute()
	if run.expired.Load() && output.failure != "" {
		output.failure = failureActionTimeout
	}
	if _, blockedAfter := page.s.page.navigationCounters(); blockedAfter > blocked && output.failure == "" {
		output.failure = failureNavigationBlocked
	}
	event := run.report(output)
	event.DurationMS = durationMS(time.Since(started))
	return event
}

func startActionRun(parent context.Context, s *session, op v1.AssistantBrowserActionOperation) *actionRun {
	ctx, cancel := context.WithCancel(parent)
	run := &actionRun{ctx: ctx, cancel: cancel, s: s, op: op}
	clock := s.manager.cfg.Clock
	limit := defaultActionTimeout
	if deadline, err := time.Parse(protocolTimestampLayout, op.DeadlineAt); err == nil {
		limit = deadline.Sub(clock.Now())
	}
	timer := clock.NewTimer(limit)
	go func() {
		defer timer.Stop()
		select {
		case <-timer.C():
			run.expired.Store(true)
			cancel()
		case <-ctx.Done():
		}
	}()
	return run
}

func (r *actionRun) execute() actionOutput {
	switch r.op.Action.Kind {
	case "open":
		return r.open()
	case "snapshot":
		return r.snapshot()
	case "click":
		return actionOutput{failure: r.click()}
	case "type":
		return actionOutput{failure: r.typeText()}
	case "select":
		return actionOutput{failure: r.selectValues()}
	case signInActionKind:
		return actionOutput{failure: r.signIn()}
	case "wait_for":
		return actionOutput{failure: r.waitFor()}
	case "screenshot":
		return r.screenshot()
	case "console":
		entries, dropped := r.s.observations.takeConsole()
		return actionOutput{console: &consoleCapture{entries: entries, dropped: dropped}}
	case "network_errors":
		entries, dropped := r.s.observations.takeNetworkErrors()
		return actionOutput{network: &networkCapture{entries: entries, dropped: dropped}}
	}
	return actionOutput{failure: failureNavigationFailed}
}

func (r *actionRun) call(method string, params, result any) error {
	return (&Page{s: r.s}).Call(r.ctx, method, params, result)
}

type remoteResult struct {
	Result struct {
		Value json.RawMessage `json:"value"`
	} `json:"result"`
	ExceptionDetails json.RawMessage `json:"exceptionDetails"`
}

func callArguments(args []any) []map[string]any {
	arguments := make([]map[string]any, 0, len(args))
	for _, arg := range args {
		arguments = append(arguments, map[string]any{"value": arg})
	}
	return arguments
}

func decodeRemote(remote remoteResult, out any) error {
	if len(remote.ExceptionDetails) > 0 {
		return errors.New("assistant browser: runner function threw")
	}
	if out == nil || len(remote.Result.Value) == 0 {
		return nil
	}
	return json.Unmarshal(remote.Result.Value, out)
}

func (r *actionRun) callOn(objectID, function string, out any, args ...any) error {
	var remote remoteResult
	params := map[string]any{"functionDeclaration": function, "objectId": objectID, "arguments": callArguments(args), "returnByValue": true}
	if err := r.call("Runtime.callFunctionOn", params, &remote); err != nil {
		return err
	}
	return decodeRemote(remote, out)
}

func (s *session) evaluate(ctx context.Context, function string, out any, args ...any) error {
	contextID, ok := s.page.mainContext()
	if !ok {
		var err error
		if contextID, err = s.awaitMainContext(ctx); err != nil {
			return err
		}
	}
	var remote remoteResult
	params := map[string]any{"functionDeclaration": function, "executionContextId": contextID, "arguments": callArguments(args), "returnByValue": true}
	if err := (&Page{s: s}).Call(ctx, "Runtime.callFunctionOn", params, &remote); err != nil {
		return err
	}
	return decodeRemote(remote, out)
}

func (s *session) awaitMainContext(ctx context.Context) (int, error) {
	ticker := time.NewTicker(actionPollInterval)
	defer ticker.Stop()
	limit := time.NewTimer(mainContextWait)
	defer limit.Stop()
	for {
		if id, ok := s.page.mainContext(); ok {
			return id, nil
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-limit.C:
			return 0, errNoMainContext
		case <-ticker.C:
		}
	}
}

func (r *actionRun) waitUntil(timeout time.Duration, condition func() bool) bool {
	timer := r.s.manager.cfg.Clock.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(actionPollInterval)
	defer ticker.Stop()
	for {
		if condition() {
			return true
		}
		select {
		case <-timer.C():
			return false
		case <-r.ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}

func (r *actionRun) settle(before navigationMark) string {
	started := func() bool {
		documents, _ := r.s.page.navigationCounters()
		return documents > before.documents
	}
	if !r.waitUntil(navigationStartWindow, started) {
		if r.ctx.Err() != nil {
			return failureActionTimeout
		}
		return ""
	}
	if !r.waitUntil(defaultActionTimeout, func() bool { return r.s.page.navigationSettled(before) }) {
		return failureActionTimeout
	}
	return ""
}

func (r *actionRun) report(output actionOutput) v1.AssistantBrowserActionResultEvent {
	mask := r.s.currentMasker().Result()
	event := v1.AssistantBrowserActionResultEvent{Outcome: v1.AssistantBrowserActionCompleted}
	if output.failure != "" {
		event.Outcome = v1.AssistantBrowserActionFailed
		event.FailureCode = output.failure
	}
	event.Page = r.s.reportPage(mask, output.status)
	if output.snapshot != nil {
		text, truncated, _ := output.snapshot.report(mask, r.s.limits.maxSnapshotBytes)
		event.Snapshot = &v1.AssistantBrowserSnapshot{Text: text, Truncated: truncated}
	}
	if output.failure == "" {
		event.Screenshot = output.screenshot
	}
	if output.console != nil {
		event.Console = output.console.report(mask, r.s.limits.maxLogBytes)
	}
	if output.network != nil {
		event.NetworkErrors = output.network.report(mask, r.s.limits.maxLogBytes)
	}
	return event
}

func (s *session) currentMasker() *browsermask.Masker {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.masker
}

func (s *session) reportPage(mask *browsermask.Result, status int) *v1.AssistantBrowserPage {
	s.mu.Lock()
	current := s.currentURL
	s.mu.Unlock()
	if !s.policy.DocumentAllowed(current) {
		return nil
	}
	path := reportPath(mask, captureText(s.reportedPath(current), v1.AssistantBrowserMaxPathBytes))
	ctx, cancel := context.WithTimeout(s.ctx, pageReportTimeout)
	defer cancel()
	var title string
	if s.evaluate(ctx, titleFunction, &title) != nil {
		title = ""
	}
	reported, _, _ := captureText(cleanText(title), v1.AssistantBrowserMaxTitleBytes).report(mask, v1.AssistantBrowserMaxTitleBytes)
	page := &v1.AssistantBrowserPage{Origin: s.origin, Path: path, Title: reported}
	if status >= 100 && status <= 599 {
		page.StatusCode = status
	}
	return page
}

func durationMS(elapsed time.Duration) int {
	return int(min(max(elapsed.Milliseconds(), 0), v1.AssistantBrowserMaxActionDurationMS))
}
