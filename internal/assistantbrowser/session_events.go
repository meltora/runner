package assistantbrowser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/cdp"
)

const popupBlockedText = "popup blocked"

type targetInfo struct {
	TargetID string `json:"targetId"`
	Type     string `json:"type"`
	OpenerID string `json:"openerId"`
}

func (s *session) onEvent(event cdp.Event) {
	switch event.Method {
	case "Fetch.requestPaused":
		s.onRequestPaused(event)
	case "Network.webSocketCreated":
		var params struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(event.Params, &params) == nil && !s.policy.SubresourceAllowed(params.URL) {
			s.recordBlocked("GET", params.URL)
		}
	case "Target.targetCreated":
		var params struct {
			TargetInfo targetInfo `json:"targetInfo"`
		}
		if json.Unmarshal(event.Params, &params) == nil {
			s.onTargetCreated(params.TargetInfo)
		}
	case "Target.targetCrashed", "Target.targetDestroyed", "Target.detachedFromTarget":
		var params struct {
			TargetID string `json:"targetId"`
		}
		if json.Unmarshal(event.Params, &params) == nil && params.TargetID != "" && params.TargetID == s.pageTargetID() {
			s.signalCrash()
		}
	case "Target.attachedToTarget":
		s.onAttached(event)
	case "Page.javascriptDialogOpening":
		s.call(event.SessionID, "Page.handleJavaScriptDialog", map[string]any{"accept": false})
	case "Page.frameNavigated":
		s.onFrameNavigated(event)
	case "Runtime.consoleAPICalled":
		s.onConsoleAPICalled(event)
	case "Log.entryAdded":
		s.onLogEntry(event)
	default:
		s.onPageEvent(event)
	}
}

func (s *session) call(sessionID, method string, params any) {
	s.mu.Lock()
	process := s.process
	s.mu.Unlock()
	if process == nil {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, browserCallTimeout)
	defer cancel()
	_ = process.Call(ctx, sessionID, method, params, nil)
}

func (s *session) pageTargetID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pageTarget
}

func (s *session) adoptPageTarget(targetID string) {
	s.mu.Lock()
	s.pageTarget = targetID
	strays := s.strayTargets
	s.strayTargets = nil
	s.mu.Unlock()
	for _, stray := range strays {
		if stray != targetID {
			s.call("", "Target.closeTarget", map[string]any{"targetId": stray})
		}
	}
}

func (s *session) onTargetCreated(info targetInfo) {
	if info.Type != "page" || info.TargetID == "" {
		return
	}
	s.mu.Lock()
	page := s.pageTarget
	current := s.currentURL
	if page == "" && info.OpenerID == "" {
		s.strayTargets = append(s.strayTargets, info.TargetID)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	if info.TargetID == page {
		return
	}
	s.call("", "Target.closeTarget", map[string]any{"targetId": info.TargetID})
	if info.OpenerID != "" {
		s.observations.addConsole(consoleEntry("warning", popupBlockedText, s.reportedPath(current)))
	}
}

func (s *session) onAttached(event cdp.Event) {
	var params struct {
		SessionID  string     `json:"sessionId"`
		TargetInfo targetInfo `json:"targetInfo"`
	}
	if json.Unmarshal(event.Params, &params) != nil || params.SessionID == "" {
		return
	}
	switch params.TargetInfo.Type {
	case "iframe", "worker", "shared_worker", "service_worker":
		s.call(params.SessionID, "Fetch.enable", map[string]any{"patterns": []map[string]string{{"urlPattern": "*"}}})
	}
}

func (s *session) onRequestPaused(event cdp.Event) {
	var params struct {
		RequestID    string `json:"requestId"`
		ResourceType string `json:"resourceType"`
		FrameID      string `json:"frameId"`
		Request      struct {
			URL    string `json:"url"`
			Method string `json:"method"`
		} `json:"request"`
	}
	if json.Unmarshal(event.Params, &params) != nil || params.RequestID == "" {
		return
	}
	allowed := s.policy.SubresourceAllowed(params.Request.URL)
	if params.ResourceType == "Document" {
		allowed = s.policy.DocumentAllowed(params.Request.URL)
	}
	if allowed {
		s.call(event.SessionID, "Fetch.continueRequest", map[string]any{"requestId": params.RequestID})
		return
	}
	if params.ResourceType == "Document" && event.SessionID == s.pageSessionID() {
		s.page.documentBlocked(params.FrameID)
	}
	s.recordBlocked(params.Request.Method, params.Request.URL)
	s.call(event.SessionID, "Fetch.failRequest", map[string]any{"requestId": params.RequestID, "errorReason": "BlockedByClient"})
}

func (s *session) recordBlocked(method, raw string) {
	s.observations.addNetworkError(networkEntry(method, hostOf(raw), s.reportedPath(raw), 0, networkCodeBlocked))
}

func (s *session) onProxyRefusal(v1.AssistantBrowserNetworkError) {
	s.manager.cfg.Logger.Debug("assistant browser proxy refused a connection", "browser_session_id", s.id)
}

func (s *session) onFrameNavigated(event cdp.Event) {
	var params struct {
		Frame struct {
			ID       string `json:"id"`
			LoaderID string `json:"loaderId"`
			ParentID string `json:"parentId"`
			URL      string `json:"url"`
		} `json:"frame"`
	}
	if json.Unmarshal(event.Params, &params) != nil || params.Frame.ParentID != "" {
		return
	}
	s.mu.Lock()
	if event.SessionID != s.pageSession {
		s.mu.Unlock()
		return
	}
	s.currentURL = params.Frame.URL
	s.mu.Unlock()
	s.page.navigated(params.Frame.ID, params.Frame.LoaderID)
	s.signalLanding()
}

var consoleLevels = map[string]string{
	"error": "error", "assert": "error",
	"warning": "warning", "warn": "warning",
	"info": "info",
}

func consoleLevel(kind string) string {
	if level, ok := consoleLevels[kind]; ok {
		return level
	}
	return "log"
}

func (s *session) onConsoleAPICalled(event cdp.Event) {
	var params struct {
		Type string `json:"type"`
		Args []struct {
			Value       json.RawMessage `json:"value"`
			Description string          `json:"description"`
		} `json:"args"`
	}
	if json.Unmarshal(event.Params, &params) != nil {
		return
	}
	parts := make([]string, 0, len(params.Args))
	for _, arg := range params.Args {
		parts = append(parts, consoleArgText(arg.Value, arg.Description))
	}
	s.observations.addConsole(consoleEntry(consoleLevel(params.Type), strings.Join(parts, " "), s.currentPath()))
}

func consoleArgText(value json.RawMessage, description string) string {
	if len(value) == 0 {
		return description
	}
	var text string
	if json.Unmarshal(value, &text) == nil {
		return text
	}
	var decoded any
	if json.Unmarshal(value, &decoded) == nil {
		return fmt.Sprint(decoded)
	}
	return description
}

func (s *session) onLogEntry(event cdp.Event) {
	var params struct {
		Entry struct {
			Level string `json:"level"`
			Text  string `json:"text"`
		} `json:"entry"`
	}
	if json.Unmarshal(event.Params, &params) != nil {
		return
	}
	s.observations.addConsole(consoleEntry(consoleLevel(params.Entry.Level), params.Entry.Text, s.currentPath()))
}

func (s *session) currentPath() string {
	s.mu.Lock()
	current := s.currentURL
	s.mu.Unlock()
	return s.reportedPath(current)
}

func pathOnly(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if parsed.EscapedPath() == "" {
		return "/"
	}
	return parsed.EscapedPath()
}

func isBrowserInternalURL(raw string) bool {
	return raw == "" || raw == "about:blank" || strings.HasPrefix(raw, "chrome-error:")
}
