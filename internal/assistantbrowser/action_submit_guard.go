package assistantbrowser

import (
	"context"
	"time"
)

const (
	submitGuardCleanupWait = 2 * time.Second

	submitGuardInstallFunction = `function(){` +
		`const w=this.ownerDocument.defaultView;if(!w)return false;` +
		`const k=Symbol.for("meltora.submit_guard");` +
		`if(w[k])w[k].remove();` +
		`const state={blocked:false,form:null};` +
		`const h=(ev)=>{if(ev.defaultPrevented)return;const f=ev.target;` +
		`if(!f||f.localName!=="form")return;` +
		`const s=ev.submitter;` +
		`const m=String(s&&s.hasAttribute&&s.hasAttribute("formmethod")?s.formMethod:f.method).toLowerCase();` +
		`if(m!=="get")return;` +
		`const filled=Array.from(f.elements).some(x=>x.localName==="input"&&x.type==="password"&&x.value!=="");` +
		`if(!filled)return;ev.preventDefault();state.blocked=true;state.form=f};` +
		`w.addEventListener("submit",h);` +
		`w[k]={state:state,remove:()=>{w.removeEventListener("submit",h);delete w[k]}};` +
		`return true}`

	submitGuardResultFunction = `function(){` +
		`const w=this.ownerDocument.defaultView;const k=Symbol.for("meltora.submit_guard");` +
		`const g=w&&w[k];if(!g)return"missing";g.remove();` +
		`if(!g.state.blocked)return"passed";` +
		`for(const x of Array.from(g.state.form.elements)){` +
		`if(x.localName==="input"&&x.type==="password"&&x.value!==""){x.value="";x.dispatchEvent(new Event("input",{bubbles:true}))}}` +
		`return"blocked"}`
)

func (r *actionRun) installSubmitGuard(objectID string) bool {
	var installed bool
	return r.callOn(objectID, submitGuardInstallFunction, &installed) == nil && installed
}

func (r *actionRun) submitGuardBlocked(objectID string) bool {
	ctx, cancel := context.WithTimeout(r.s.ctx, submitGuardCleanupWait)
	defer cancel()
	var remote remoteResult
	params := map[string]any{"functionDeclaration": submitGuardResultFunction, "objectId": objectID, "arguments": callArguments(nil), "returnByValue": true}
	if (&Page{s: r.s}).Call(ctx, "Runtime.callFunctionOn", params, &remote) != nil {
		return false
	}
	var verdict string
	if decodeRemote(remote, &verdict) != nil {
		return false
	}
	return verdict == "blocked"
}

func (r *actionRun) guardedSubmit(objectID string, trigger func() bool) string {
	if !r.installSubmitGuard(objectID) {
		return failureElementNotInteractable
	}
	before := r.s.page.mark()
	triggered := trigger()
	if r.submitGuardBlocked(objectID) {
		r.s.manager.cfg.Logger.Warn("assistant browser submit cancelled", "browser_session_id", r.s.id, "action_id", r.op.ActionID, "action_kind", r.op.Action.Kind, "reason", "form would submit as a plain GET with a password")
		return failureElementNotInteractable
	}
	if !triggered {
		return failureElementNotInteractable
	}
	return r.settle(before)
}
