package assistantbrowser

import (
	"encoding/json"
	"net/url"

	"github.com/example/app-runner/internal/cdp"
)

const minimumReportedHTTPStatus = 400

func (s *session) onPageEvent(event cdp.Event) {
	if event.SessionID == "" || event.SessionID != s.pageSessionID() {
		return
	}
	switch event.Method {
	case "Page.lifecycleEvent":
		var params struct {
			FrameID  string `json:"frameId"`
			LoaderID string `json:"loaderId"`
			Name     string `json:"name"`
		}
		if json.Unmarshal(event.Params, &params) == nil {
			s.page.lifecycle(params.FrameID, params.LoaderID, params.Name)
		}
	case "Runtime.executionContextCreated":
		var params struct {
			Context struct {
				ID      int `json:"id"`
				AuxData struct {
					IsDefault bool   `json:"isDefault"`
					FrameID   string `json:"frameId"`
				} `json:"auxData"`
			} `json:"context"`
		}
		if json.Unmarshal(event.Params, &params) == nil {
			s.page.contextCreated(params.Context.ID, params.Context.AuxData.FrameID, params.Context.AuxData.IsDefault)
		}
	case "Runtime.executionContextDestroyed":
		var params struct {
			ID int `json:"executionContextId"`
		}
		if json.Unmarshal(event.Params, &params) == nil {
			s.page.contextDestroyed(params.ID)
		}
	case "Runtime.executionContextsCleared":
		s.page.contextsCleared()
	case "Runtime.exceptionThrown":
		s.onExceptionThrown(event)
	default:
		s.onNetworkEvent(event)
	}
}

func (s *session) onExceptionThrown(event cdp.Event) {
	var params struct {
		Details struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if json.Unmarshal(event.Params, &params) != nil {
		return
	}
	text := params.Details.Exception.Description
	if text == "" {
		text = params.Details.Text
	}
	s.observations.addConsole(consoleEntry("error", text, s.currentPath()))
}

func (s *session) onNetworkEvent(event cdp.Event) {
	var params struct {
		RequestID     string `json:"requestId"`
		LoaderID      string `json:"loaderId"`
		FrameID       string `json:"frameId"`
		Type          string `json:"type"`
		ErrorText     string `json:"errorText"`
		BlockedReason string `json:"blockedReason"`
		Request       struct {
			URL    string `json:"url"`
			Method string `json:"method"`
		} `json:"request"`
		Response struct {
			URL    string `json:"url"`
			Status int    `json:"status"`
		} `json:"response"`
	}
	switch event.Method {
	case "Network.requestWillBeSent", "Network.responseReceived", "Network.loadingFinished", "Network.loadingFailed":
	default:
		return
	}
	if json.Unmarshal(event.Params, &params) != nil || params.RequestID == "" {
		return
	}
	now := s.manager.cfg.Clock.Now()
	switch event.Method {
	case "Network.requestWillBeSent":
		document := params.Type == "Document" && s.page.isMainFrame(params.FrameID)
		s.page.requestStarted(params.RequestID, trackedRequest{method: params.Request.Method, url: params.Request.URL}, document, now)
	case "Network.responseReceived":
		if params.Type == "Document" && s.page.isMainFrame(params.FrameID) {
			s.page.documentResponse(params.LoaderID, params.Response.Status)
		}
		if params.Response.Status >= minimumReportedHTTPStatus {
			request, _ := s.page.request(params.RequestID)
			s.recordNetworkError(request.method, params.Response.URL, params.Response.Status, "")
		}
	case "Network.loadingFinished":
		s.page.requestEnded(params.RequestID, now)
	case "Network.loadingFailed":
		request, known := s.page.requestEnded(params.RequestID, now)
		code := networkErrorCode(params.ErrorText)
		if known && code != "" && params.BlockedReason != inspectorBlockedReason {
			s.recordNetworkError(request.method, request.url, 0, code)
		}
	}
}

func (s *session) recordNetworkError(method, raw string, status int, code string) {
	s.observations.addNetworkError(networkEntry(method, hostOf(raw), s.reportedPath(raw), status, code))
}

func hostOf(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}
