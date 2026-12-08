package assistantbrowser

import (
	"context"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/browsermask"
)

type runningAction struct {
	id     string
	cancel context.CancelFunc
}

type storedAction struct {
	id     string
	index  int
	result v1.AssistantBrowserActionResultEvent
}

type Page struct {
	s *session
}

func (p *Page) Call(ctx context.Context, method string, params, result any) error {
	p.s.mu.Lock()
	process, sessionID := p.s.process, p.s.pageSession
	p.s.mu.Unlock()
	return process.Call(ctx, sessionID, method, params, result)
}

func (p *Page) Origin() string { return p.s.origin }

func (p *Page) Policy() Policy { return p.s.policy }

func (p *Page) CurrentURL() string {
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	return p.s.currentURL
}

func (p *Page) ReportedPath(raw string) string { return p.s.reportedPath(raw) }

func (p *Page) Masker() *browsermask.Masker {
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	return p.s.masker
}

func (p *Page) ConsoleEntries() ([]v1.AssistantBrowserConsoleEntry, bool) {
	return p.s.observations.consoleEntries(), p.s.observations.consoleTruncated()
}

func (p *Page) NetworkErrors() ([]v1.AssistantBrowserNetworkError, bool) {
	return p.s.observations.networkErrors(), p.s.observations.networkTruncated()
}

func (s *session) startAction(op v1.AssistantBrowserActionOperation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.state == stateClosing:
		return ErrUnknownSession
	case s.state != stateOpened:
		return ErrSessionBusy
	case s.running != nil && s.running.id == op.ActionID:
		return nil
	case s.running != nil:
		return ErrSessionBusy
	case s.last != nil && s.last.id == op.ActionID:
		s.manager.cfg.Emit(s.last.result)
		return nil
	case s.last != nil && op.ActionIndex <= s.last.index:
		return nil
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.running = &runningAction{id: op.ActionID, cancel: cancel}
	go s.runAction(ctx, cancel, op)
	return nil
}

func (s *session) runAction(ctx context.Context, cancel context.CancelFunc, op v1.AssistantBrowserActionOperation) {
	defer cancel()
	result := s.manager.cfg.ExecuteAction(ctx, &Page{s: s}, op)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running = nil
	if s.state != stateOpened || ctx.Err() != nil {
		return
	}
	s.sequence++
	result.Kind = v1.AssistantBrowserActionResultEventKind
	result.SchemaVersion = v1.AssistantBrowserSchemaVersion
	result.BrowserSessionID = s.id
	result.ActionID = op.ActionID
	result.Sequence = s.sequence
	s.last = &storedAction{id: op.ActionID, index: op.ActionIndex, result: result}
	s.manager.cfg.Emit(result)
	s.manager.cfg.Logger.Info("assistant browser action finished", "browser_session_id", s.id, "action_id", op.ActionID, "outcome", result.Outcome)
}
