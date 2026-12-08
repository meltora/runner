package assistantbrowser

import (
	"slices"
	"sync"
	"time"
)

const (
	networkIdleWindow  = 500 * time.Millisecond
	maxTrackedRequests = 1024
	maxTrackedLoaders  = 16
)

type loaderStatus struct {
	loader string
	status int
}

type trackedRequest struct {
	method   string
	url      string
	document bool
}

type navigationMark struct {
	documents int
	blocked   int
	loader    string
}

type pageState struct {
	mu           sync.Mutex
	mainFrame    string
	mainLoader   string
	loaded       []string
	statuses     []loaderStatus
	contexts     map[string]int
	requests     map[string]trackedRequest
	untracked    int
	lastActivity time.Time
	documents    int
	blocked      int
}

func (p *pageState) navigated(frameID, loaderID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if frameID != "" {
		p.mainFrame = frameID
	}
	p.mainLoader = loaderID
}

func (p *pageState) lifecycle(frameID, loaderID, name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if name != "load" || loaderID == "" || (p.mainFrame != "" && frameID != p.mainFrame) {
		return
	}
	p.loaded = appendBounded(p.loaded, loaderID)
}

func (p *pageState) isLoaded() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mainLoader != "" && slices.Contains(p.loaded, p.mainLoader)
}

func (p *pageState) loaderLoaded(loaderID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Contains(p.loaded, loaderID)
}

func (p *pageState) currentLoader() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mainLoader
}

func (p *pageState) contextCreated(id int, frameID string, isDefault bool) {
	if !isDefault || frameID == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.contexts == nil {
		p.contexts = map[string]int{}
	}
	p.contexts[frameID] = id
}

func (p *pageState) contextDestroyed(id int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for frame, known := range p.contexts {
		if known == id {
			delete(p.contexts, frame)
		}
	}
}

func (p *pageState) contextsCleared() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.contexts = nil
}

func (p *pageState) mainContext() (int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	id, ok := p.contexts[p.mainFrame]
	return id, ok && p.mainFrame != ""
}

func (p *pageState) isMainFrame(frameID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return frameID == "" || frameID == p.mainFrame
}

func (p *pageState) documentBlocked(frameID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if frameID == "" || p.mainFrame == "" || frameID == p.mainFrame {
		p.blocked++
	}
}

func (p *pageState) requestStarted(id string, request trackedRequest, document bool, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lastActivity = now
	request.document = document
	if document {
		p.documents++
	}
	if p.requests == nil {
		p.requests = map[string]trackedRequest{}
	}
	if _, known := p.requests[id]; !known && len(p.requests) >= maxTrackedRequests {
		p.untracked++
		return
	}
	p.requests[id] = request
}

func (p *pageState) request(id string) (trackedRequest, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	request, ok := p.requests[id]
	return request, ok
}

func (p *pageState) documentResponse(loaderID string, status int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.statuses = append(p.statuses, loaderStatus{loader: loaderID, status: status})
	if len(p.statuses) > maxTrackedLoaders {
		p.statuses = slices.Clone(p.statuses[len(p.statuses)-maxTrackedLoaders:])
	}
}

func (p *pageState) statusFor(loaderID string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	for index := len(p.statuses) - 1; index >= 0; index-- {
		if p.statuses[index].loader == loaderID {
			return p.statuses[index].status
		}
	}
	return 0
}

func (p *pageState) requestEnded(id string, now time.Time) (trackedRequest, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lastActivity = now
	request, ok := p.requests[id]
	if ok {
		delete(p.requests, id)
	} else if p.untracked > 0 {
		p.untracked--
	}
	return request, ok
}

func (p *pageState) idle(now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.requests) == 0 && p.untracked == 0 && now.Sub(p.lastActivity) >= networkIdleWindow
}

func (p *pageState) mark() navigationMark {
	p.mu.Lock()
	defer p.mu.Unlock()
	return navigationMark{documents: p.documents, blocked: p.blocked, loader: p.mainLoader}
}

func (p *pageState) navigationSettled(before navigationMark) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.blocked > before.blocked {
		return true
	}
	if p.mainLoader != before.loader {
		return slices.Contains(p.loaded, p.mainLoader)
	}
	for _, request := range p.requests {
		if request.document {
			return false
		}
	}
	return true
}

func (p *pageState) navigationCounters() (int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.documents, p.blocked
}

func appendBounded(values []string, value string) []string {
	values = append(values, value)
	if len(values) > maxTrackedLoaders {
		return slices.Clone(values[len(values)-maxTrackedLoaders:])
	}
	return values
}
