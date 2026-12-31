package assistantbrowser

import (
	"context"
	"unicode/utf8"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const (
	signInFieldUsername = "username"
	signInFieldPassword = "password"
)

type signInTarget struct {
	ref   string
	kind  string
	value []byte
	found element
}

func (r *actionRun) signIn() string {
	credential := r.op.Action.Credential
	r.op.Action.Credential = nil
	if credential == nil {
		return v1.AssistantBrowserFailureSignInFieldInvalid
	}
	username := []byte(credential.Username)
	password := []byte(credential.Password)
	defer clear(username)
	defer clear(password)
	if !r.s.addSecrets(username, password) {
		return v1.AssistantBrowserFailureSignInFieldInvalid
	}
	targets := []*signInTarget{{ref: r.op.Action.PasswordRef, kind: signInFieldPassword, value: password}}
	if r.op.Action.UsernameRef != "" {
		if r.op.Action.UsernameRef == r.op.Action.PasswordRef {
			return v1.AssistantBrowserFailureSignInFieldInvalid
		}
		targets = []*signInTarget{{ref: r.op.Action.UsernameRef, kind: signInFieldUsername, value: username}, targets[0]}
	}
	if !r.s.policy.DocumentAllowed(r.currentURL()) {
		return v1.AssistantBrowserFailureSignInFieldInvalid
	}
	for _, target := range targets {
		if !r.checkSignInField(target) {
			return v1.AssistantBrowserFailureSignInFieldInvalid
		}
	}
	submit := r.op.Action.Submit != nil && *r.op.Action.Submit
	if submit && !r.waitForSignInPage(targets[len(targets)-1].found.objectID) {
		return r.refuseSignIn(nil, "page did not finish loading")
	}
	for index, target := range targets {
		if !r.fillSignInField(target) {
			r.clearSignInFields(targets[:index+1])
			return v1.AssistantBrowserFailureSignInFieldInvalid
		}
	}
	if !submit {
		return ""
	}
	return r.submitSignIn(targets)
}

func (r *actionRun) currentURL() string {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	return r.s.currentURL
}

func (s *session) addSecrets(values ...[]byte) bool {
	for _, value := range values {
		if !utf8.Valid(value) {
			return false
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	masker, err := s.masker.WithBytes(values...)
	if err != nil {
		return false
	}
	s.masker = masker
	return true
}

func (r *actionRun) checkSignInField(target *signInTarget) bool {
	found, ok := r.lookup(target.ref)
	if !ok {
		return false
	}
	_ = r.call("DOM.scrollIntoViewIfNeeded", map[string]any{"backendNodeId": found.backendNodeID}, nil)
	var verdict string
	if r.callOn(found.objectID, signInFieldFunction, &verdict, target.kind, r.s.origin) != nil || verdict != "ok" {
		return false
	}
	target.found = found
	return true
}

func (r *actionRun) fillSignInField(target *signInTarget) bool {
	objectID := target.found.objectID
	if r.call("DOM.focus", map[string]any{"backendNodeId": target.found.backendNodeID}, nil) != nil {
		return false
	}
	if !r.focused(objectID) {
		return false
	}
	if r.callOn(objectID, clearFunction, nil) != nil {
		return false
	}
	if !r.focused(objectID) {
		return false
	}
	return r.call("Input.insertText", map[string]any{"text": secretText(target.value)}, nil) == nil
}

func (r *actionRun) focused(objectID string) bool {
	var focused bool
	return r.callOn(objectID, activeElementFunction, &focused) == nil && focused
}

func (r *actionRun) clearSignInFields(filled []*signInTarget) {
	ctx, cancel := context.WithTimeout(r.s.ctx, signInCleanupWait)
	defer cancel()
	page := &Page{s: r.s}
	for _, target := range filled {
		params := map[string]any{"functionDeclaration": clearFunction, "objectId": target.found.objectID, "arguments": callArguments(nil), "returnByValue": true}
		_ = page.Call(ctx, "Runtime.callFunctionOn", params, nil)
	}
}

func (r *actionRun) pressEnter() bool {
	for _, kind := range []string{"keyDown", "keyUp"} {
		params := map[string]any{"type": kind, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "nativeVirtualKeyCode": 13}
		if kind == "keyDown" {
			params["text"] = "\r"
			params["unmodifiedText"] = "\r"
		}
		if r.call("Input.dispatchKeyEvent", params, nil) != nil {
			return false
		}
	}
	return true
}
