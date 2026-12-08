package assistantbrowser

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const testLandingURL = "https://edge.preview.test/"

type fakeElement struct {
	backendID int
	name      string
	password  bool
	probe     elementProbe
	selected  string
}

type fakePage struct {
	mu            sync.Mutex
	browser       *fakeBrowser
	title         string
	bodyText      string
	nodes         []map[string]any
	elements      map[int]*fakeElement
	contentHeight float64
	scrollX       float64
	scrollY       float64
	pngPadding    int
	screenshotErr error
	cleared       []int
	inserted      []string
}

type actionHarness struct {
	*harness
	page    *fakePage
	browser *fakeBrowser
	index   int
}

func newActionHarness(t *testing.T, adjust func(*v1.AssistantBrowserSessionOpenOperation)) *actionHarness {
	t.Helper()
	return newConfiguredActionHarness(t, nil, adjust)
}

func newConfiguredActionHarness(t *testing.T, configure func(*Config), adjust func(*v1.AssistantBrowserSessionOpenOperation)) *actionHarness {
	t.Helper()
	h := newHarness(t, func(cfg *Config) {
		cfg.ExecuteAction = ExecuteAction
		if configure != nil {
			configure(cfg)
		}
	})
	operation := openOperation(testSessionID, testToken)
	if adjust != nil {
		adjust(&operation)
	}
	if err := h.manager.Open("msg-"+testSessionID, operation); err != nil {
		t.Fatalf("open: %v", err)
	}
	browser := h.engine.waitLaunch(t)
	if states := h.events.states(t, 1); states[0].State != v1.AssistantBrowserSessionOpened {
		t.Fatalf("state %+v", states[0])
	}
	page := &fakePage{browser: browser, title: "Home", elements: map[int]*fakeElement{}, contentHeight: 800}
	page.install()
	ah := &actionHarness{harness: h, page: page, browser: browser}
	ah.land("L1", testLandingURL)
	return ah
}

func (h *actionHarness) land(loaderID, target string) {
	h.browser.emit("S1", "Page.frameNavigated", map[string]any{"frame": map[string]any{"id": "MAIN", "loaderId": loaderID, "url": target}})
	h.browser.emit("S1", "Runtime.executionContextCreated", map[string]any{"context": map[string]any{"id": 7, "auxData": map[string]any{"isDefault": true, "frameId": "MAIN"}}})
	h.browser.emit("S1", "Page.lifecycleEvent", map[string]any{"frameId": "MAIN", "loaderId": loaderID, "name": "load"})
	session := h.manager.session(testSessionID)
	waitFor(h.t, "landing", func() bool {
		_, ok := session.page.mainContext()
		return ok && session.page.loaderLoaded(loaderID) && session.page.currentLoader() == loaderID
	})
}

func (h *actionHarness) act(action v1.AssistantBrowserAction) v1.AssistantBrowserActionResultEvent {
	h.t.Helper()
	h.index++
	op := actionOperation(testSessionID, actionIDFor(h.index), h.index)
	op.DeadlineAt = testStart.Add(time.Hour).Format(protocolTimestampLayout)
	op.Action = action
	return h.run(op)
}

func (h *actionHarness) run(op v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent {
	h.t.Helper()
	before := len(actionResults(h.events.all()))
	if err := h.manager.Action(op); err != nil {
		h.t.Fatalf("action: %v", err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		if results := actionResults(h.events.all()); len(results) > before {
			result := results[len(results)-1]
			if err := v1.ValidateAssistantBrowserActionResultEvent(result); err != nil {
				h.t.Fatalf("invalid result %+v: %v", result, err)
			}
			if result.ActionID != op.ActionID {
				h.t.Fatalf("result for %s, want %s", result.ActionID, op.ActionID)
			}
			return result
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("no result for %s", op.Action.Kind)
		}
		h.clock.Advance(10 * time.Millisecond)
		time.Sleep(time.Millisecond)
	}
}

func actionIDFor(index int) string {
	suffix := strings.Repeat("0", 32)
	digits := []byte(suffix)
	for position, value := len(digits)-1, index; value > 0 && position >= 0; position, value = position-1, value/16 {
		digits[position] = "0123456789abcdef"[value%16]
	}
	return "assistant_browser_action_" + string(digits)
}

func (p *fakePage) addElement(element *fakeElement) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if element.probe == (elementProbe{}) {
		element.probe = elementProbe{Found: true, Tag: "button", Visible: true, X: 10, Y: 20}
	}
	p.elements[element.backendID] = element
}

func (p *fakePage) setTree(nodes ...map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.nodes = nodes
}

func axTreeNode(id string, parent string, role, name string, backendID int, children ...string) map[string]any {
	node := map[string]any{"nodeId": id, "role": map[string]any{"value": role}, "childIds": children, "backendDOMNodeId": backendID}
	if parent != "" {
		node["parentId"] = parent
	}
	if name != "" {
		node["name"] = map[string]any{"value": name}
	}
	return node
}

func (p *fakePage) install() {
	b := p.browser
	b.handle("Runtime.callFunctionOn", p.callFunction)
	b.handle("Accessibility.getFullAXTree", func(json.RawMessage) (any, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		return map[string]any{"nodes": p.nodes}, nil
	})
	b.handle("DOM.describeNode", func(raw json.RawMessage) (any, error) {
		element := p.element(raw, "backendNodeId")
		if element == nil {
			return nil, errors.New("no node")
		}
		attributes := []string{}
		name := "BUTTON"
		if element.password {
			name, attributes = "INPUT", []string{"type", "password"}
		}
		return map[string]any{"node": map[string]any{"nodeName": name, "attributes": attributes}}, nil
	})
	b.handle("DOM.resolveNode", func(raw json.RawMessage) (any, error) {
		element := p.element(raw, "backendNodeId")
		if element == nil {
			return nil, errors.New("no node")
		}
		return map[string]any{"object": map[string]any{"objectId": objectIDFor(element.backendID)}}, nil
	})
	b.handle("Page.getLayoutMetrics", func(json.RawMessage) (any, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		return map[string]any{
			"cssContentSize":    map[string]any{"width": 1280, "height": p.contentHeight},
			"cssVisualViewport": map[string]any{"pageX": p.scrollX, "pageY": p.scrollY, "clientWidth": 1280, "clientHeight": 800},
		}, nil
	})
	b.handle("Page.captureScreenshot", p.captureScreenshot)
}

func objectIDFor(backendID int) string {
	return "obj-" + strings.Repeat("x", backendID)
}

func (p *fakePage) element(raw json.RawMessage, key string) *fakeElement {
	var params map[string]any
	_ = json.Unmarshal(raw, &params)
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, ok := params[key].(float64); ok {
		return p.elements[int(id)]
	}
	if object, ok := params["objectId"].(string); ok {
		return p.elements[len(strings.TrimPrefix(object, "obj-"))]
	}
	return nil
}

func (p *fakePage) callFunction(raw json.RawMessage) (any, error) {
	var params struct {
		Function  string `json:"functionDeclaration"`
		Arguments []struct {
			Value any `json:"value"`
		} `json:"arguments"`
	}
	_ = json.Unmarshal(raw, &params)
	value := func(result any) (any, error) {
		return map[string]any{"result": map[string]any{"value": result}}, nil
	}
	switch params.Function {
	case titleFunction:
		p.mu.Lock()
		defer p.mu.Unlock()
		return value(p.title)
	case textPresentFunction:
		p.mu.Lock()
		defer p.mu.Unlock()
		text, _ := params.Arguments[0].Value.(string)
		return value(strings.Contains(p.bodyText, text))
	}
	element := p.element(raw, "")
	if element == nil {
		return value(map[string]any{"found": false})
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	switch params.Function {
	case probeFunction:
		return value(element.probe)
	case clearFunction:
		p.cleared = append(p.cleared, element.backendID)
		return value(nil)
	case selectFunction:
		wanted, _ := params.Arguments[0].Value.([]any)
		for _, item := range wanted {
			if item == "missing" {
				return value("missing")
			}
		}
		if len(wanted) > 0 {
			element.selected, _ = wanted[0].(string)
		}
		return value("ok")
	}
	return nil, errors.New("unexpected function")
}

func (p *fakePage) captureScreenshot(raw json.RawMessage) (any, error) {
	var params struct {
		Clip struct {
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
			Scale  float64 `json:"scale"`
		} `json:"clip"`
	}
	_ = json.Unmarshal(raw, &params)
	p.mu.Lock()
	padding, failure := p.pngPadding, p.screenshotErr
	p.mu.Unlock()
	if failure != nil {
		return nil, failure
	}
	width := int(math.Round(params.Clip.Width * params.Clip.Scale))
	height := int(math.Round(params.Clip.Height * params.Clip.Scale))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		return nil, err
	}
	data := encoded.Bytes()
	if padding > 0 {
		data = append(data, bytes.Repeat([]byte{0}, padding*width*height/(1280*800))...)
	}
	return map[string]any{"data": base64.StdEncoding.EncodeToString(data)}, nil
}
