package assistantbrowser

import (
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const (
	signInPageReadyWait = 10 * time.Second
	signInSubmitWait    = 15 * time.Second
	signInRetryPause    = 750 * time.Millisecond
	signInCleanupWait   = 2 * time.Second

	signInDocumentReadyFunction = `function(){return !!this.isConnected&&this.ownerDocument.readyState==="complete"}`

	signInGuardInstallFunction = `function(){` +
		`const w=this.ownerDocument.defaultView;if(!w)return false;` +
		`const k=Symbol.for("meltora.sign_in_guard");` +
		`if(w[k])w[k].remove();` +
		`const state={blocked:false};` +
		`const h=(ev)=>{if(ev.defaultPrevented)return;const f=ev.target;` +
		`if(!f||f.localName!=="form")return;` +
		`const s=ev.submitter;` +
		`const m=String(s&&s.hasAttribute&&s.hasAttribute("formmethod")?s.formMethod:f.method).toLowerCase();` +
		`if(m!=="get")return;` +
		`const filled=Array.from(f.elements).some(x=>x.localName==="input"&&x.type==="password"&&x.value!=="");` +
		`if(!filled)return;ev.preventDefault();state.blocked=true};` +
		`w.addEventListener("submit",h);` +
		`w[k]={state:state,remove:()=>{w.removeEventListener("submit",h);delete w[k]}};` +
		`return true}`

	signInGuardResultFunction = `function(){` +
		`const w=this.ownerDocument.defaultView;const k=Symbol.for("meltora.sign_in_guard");` +
		`const g=w&&w[k];if(!g)return"missing";g.remove();` +
		`return g.state.blocked?"blocked":"passed"}`
)

func (r *actionRun) submitSignIn(targets []*signInTarget) string {
	password := targets[len(targets)-1].found.objectID
	started := r.s.manager.cfg.Clock.Now()
	for {
		if !r.installSignInGuard(password) {
			return r.refuseSignIn(targets, "submit guard could not be installed")
		}
		before := r.s.page.mark()
		if !r.pressEnter() {
			r.signInGuardBlocked(password)
			r.clearSignInFields(targets)
			return v1.AssistantBrowserFailureSignInFieldInvalid
		}
		if !r.signInGuardBlocked(password) {
			return r.settle(before)
		}
		r.clearSignInFields(targets)
		if r.ctx.Err() != nil {
			return r.refuseSignIn(targets, "action ended during submit")
		}
		if r.s.manager.cfg.Clock.Now().Sub(started) >= signInSubmitWait {
			return r.refuseSignIn(targets, "form would submit as a plain GET with a password after the page wait")
		}
		r.waitUntil(signInRetryPause, func() bool { return false })
		if r.ctx.Err() != nil {
			return r.refuseSignIn(targets, "action ended while waiting for the page scripts")
		}
		for _, target := range targets {
			if !r.fillSignInField(target) {
				return r.refuseSignIn(targets, "sign-in field could not be filled again")
			}
		}
	}
}

func (r *actionRun) refuseSignIn(targets []*signInTarget, reason string) string {
	r.clearSignInFields(targets)
	r.s.manager.cfg.Logger.Warn("assistant browser sign-in not submitted", "browser_session_id", r.s.id, "action_id", r.op.ActionID, "reason", reason)
	return failureElementNotInteractable
}

func (r *actionRun) waitForSignInPage(objectID string) bool {
	return r.waitUntil(signInPageReadyWait, func() bool {
		var ready bool
		return r.callOn(objectID, signInDocumentReadyFunction, &ready) == nil && ready
	})
}

func (r *actionRun) installSignInGuard(objectID string) bool {
	var installed bool
	return r.callOn(objectID, signInGuardInstallFunction, &installed) == nil && installed
}

func (r *actionRun) signInGuardBlocked(objectID string) bool {
	var verdict string
	if r.callOn(objectID, signInGuardResultFunction, &verdict) != nil {
		return r.ctx.Err() != nil
	}
	return verdict == "blocked"
}
