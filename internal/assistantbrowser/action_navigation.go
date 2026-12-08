package assistantbrowser

import "time"

const (
	defaultWaitTimeout = 5 * time.Second
	signInActionKind   = "sign_in"
)

func (r *actionRun) open() actionOutput {
	var navigation struct {
		LoaderID  string `json:"loaderId"`
		ErrorText string `json:"errorText"`
	}
	previous := r.s.page.currentLoader()
	_, blocked := r.s.page.navigationCounters()
	if err := r.call("Page.navigate", map[string]any{"url": r.s.origin + r.op.Action.Path}, &navigation); err != nil {
		return actionOutput{failure: failureNavigationFailed}
	}
	switch {
	case navigation.ErrorText == blockedByClientError:
		return actionOutput{failure: failureNavigationBlocked}
	case navigation.ErrorText != "":
		return actionOutput{failure: navigationErrorCode(navigation.ErrorText)}
	case navigation.LoaderID == "":
		return actionOutput{}
	}
	landed := func() bool {
		if _, now := r.s.page.navigationCounters(); now > blocked {
			return true
		}
		current := r.s.page.currentLoader()
		return r.s.page.loaderLoaded(navigation.LoaderID) || (current != previous && current != navigation.LoaderID && r.s.page.isLoaded())
	}
	if !r.waitUntil(defaultActionTimeout, landed) {
		return actionOutput{failure: failureActionTimeout, status: r.s.page.statusFor(navigation.LoaderID)}
	}
	status := r.s.page.statusFor(r.s.page.currentLoader())
	if status == 0 {
		status = r.s.page.statusFor(navigation.LoaderID)
	}
	return actionOutput{status: status}
}

func (r *actionRun) waitFor() string {
	action := r.op.Action
	timeout := defaultWaitTimeout
	if action.TimeoutMS > 0 {
		timeout = time.Duration(action.TimeoutMS) * time.Millisecond
	}
	var condition func() bool
	switch {
	case action.Text != nil:
		text := *action.Text
		condition = func() bool {
			var present bool
			return r.s.evaluate(r.ctx, textPresentFunction, &present, text) == nil && present
		}
	case action.Ref != "":
		r.s.mu.Lock()
		_, known := r.s.refs[action.Ref]
		r.s.mu.Unlock()
		if !known {
			return failureElementNotFound
		}
		condition = func() bool {
			found, ok := r.lookup(action.Ref)
			return ok && found.probe.Visible
		}
	case action.LoadState == "networkidle":
		clock := r.s.manager.cfg.Clock
		condition = func() bool { return r.s.page.idle(clock.Now()) }
	default:
		condition = r.s.page.isLoaded
	}
	if !r.waitUntil(timeout, condition) {
		return failureActionTimeout
	}
	return ""
}
