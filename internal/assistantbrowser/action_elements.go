package assistantbrowser

import "strings"

type elementProbe struct {
	Found    bool    `json:"found"`
	Tag      string  `json:"tag"`
	Visible  bool    `json:"visible"`
	Disabled bool    `json:"disabled"`
	Editable bool    `json:"editable"`
	ReadOnly bool    `json:"readOnly"`
	Covered  bool    `json:"covered"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

type element struct {
	backendNodeID int
	objectID      string
	probe         elementProbe
}

func (r *actionRun) snapshot() actionOutput {
	var tree struct {
		Nodes []axNode `json:"nodes"`
	}
	if err := r.call("Accessibility.getFullAXTree", map[string]any{}, &tree); err != nil {
		return actionOutput{failure: failurePageCrashed}
	}
	r.s.mu.Lock()
	lastRef := r.s.lastRef
	r.s.mu.Unlock()
	text, refs, lastRef := renderSnapshot(tree.Nodes, r.s.limits.maxSnapshotBytes+captureMargin, r.isPasswordField, lastRef)
	r.s.mu.Lock()
	r.s.refs = refs
	r.s.lastRef = lastRef
	r.s.mu.Unlock()
	return actionOutput{snapshot: &text}
}

func (r *actionRun) isPasswordField(backendNodeID int) bool {
	if backendNodeID <= 0 {
		return true
	}
	var described struct {
		Node struct {
			NodeName   string   `json:"nodeName"`
			Attributes []string `json:"attributes"`
		} `json:"node"`
	}
	if r.call("DOM.describeNode", map[string]any{"backendNodeId": backendNodeID}, &described) != nil {
		return true
	}
	if !strings.EqualFold(described.Node.NodeName, "input") {
		return false
	}
	for index := 0; index+1 < len(described.Node.Attributes); index += 2 {
		if strings.EqualFold(described.Node.Attributes[index], "type") && strings.EqualFold(strings.TrimSpace(described.Node.Attributes[index+1]), "password") {
			return true
		}
	}
	return false
}

func (r *actionRun) lookup(ref string) (element, bool) {
	r.s.mu.Lock()
	backendNodeID, known := r.s.refs[ref]
	r.s.mu.Unlock()
	if !known {
		return element{}, false
	}
	var resolved struct {
		Object struct {
			ObjectID string `json:"objectId"`
		} `json:"object"`
	}
	if r.call("DOM.resolveNode", map[string]any{"backendNodeId": backendNodeID}, &resolved) != nil || resolved.Object.ObjectID == "" {
		return element{}, false
	}
	found := element{backendNodeID: backendNodeID, objectID: resolved.Object.ObjectID}
	if r.callOn(found.objectID, probeFunction, &found.probe) != nil || !found.probe.Found {
		return element{}, false
	}
	return found, true
}

func (r *actionRun) interactable(ref string) (element, string) {
	found, ok := r.lookup(ref)
	if !ok {
		return element{}, failureElementNotFound
	}
	_ = r.call("DOM.scrollIntoViewIfNeeded", map[string]any{"backendNodeId": found.backendNodeID}, nil)
	found.probe = elementProbe{}
	if r.callOn(found.objectID, probeFunction, &found.probe) != nil || !found.probe.Found {
		return element{}, failureElementNotFound
	}
	if !found.probe.Visible || found.probe.Disabled || found.probe.Covered {
		return element{}, failureElementNotInteractable
	}
	return found, ""
}

func (r *actionRun) click() string {
	target, failure := r.interactable(r.op.Action.Ref)
	if failure != "" {
		return failure
	}
	before := r.s.page.mark()
	for _, kind := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		params := map[string]any{"type": kind, "x": target.probe.X, "y": target.probe.Y, "button": "left", "clickCount": 1}
		if kind == "mouseMoved" {
			params = map[string]any{"type": kind, "x": target.probe.X, "y": target.probe.Y}
		}
		if err := r.call("Input.dispatchMouseEvent", params, nil); err != nil {
			return failureElementNotInteractable
		}
	}
	return r.settle(before)
}

func (r *actionRun) typeText() string {
	target, failure := r.interactable(r.op.Action.Ref)
	if failure != "" {
		return failure
	}
	if !target.probe.Editable || target.probe.ReadOnly {
		return failureElementNotInteractable
	}
	if r.call("DOM.focus", map[string]any{"backendNodeId": target.backendNodeID}, nil) != nil || r.callOn(target.objectID, clearFunction, nil) != nil {
		return failureElementNotInteractable
	}
	if text := r.op.Action.Text; text != nil && *text != "" {
		if r.call("Input.insertText", map[string]any{"text": *text}, nil) != nil {
			return failureElementNotInteractable
		}
	}
	if submit := r.op.Action.Submit; submit == nil || !*submit {
		return ""
	}
	before := r.s.page.mark()
	for _, kind := range []string{"keyDown", "keyUp"} {
		params := map[string]any{"type": kind, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "nativeVirtualKeyCode": 13}
		if kind == "keyDown" {
			params["text"] = "\r"
			params["unmodifiedText"] = "\r"
		}
		if r.call("Input.dispatchKeyEvent", params, nil) != nil {
			return failureElementNotInteractable
		}
	}
	return r.settle(before)
}

func (r *actionRun) selectValues() string {
	target, failure := r.interactable(r.op.Action.Ref)
	if failure != "" {
		return failure
	}
	if target.probe.Tag != "select" {
		return failureElementNotInteractable
	}
	var outcome string
	if r.callOn(target.objectID, selectFunction, &outcome, r.op.Action.Values) != nil {
		return failureElementNotInteractable
	}
	switch outcome {
	case "ok":
		return ""
	case "missing":
		return failureElementNotFound
	}
	return failureElementNotInteractable
}
