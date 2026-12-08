package assistantbrowser

import (
	"context"
	"time"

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
	if err := checkPageMethod(method); err != nil {
		return err
	}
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
	case s.actions >= s.limits.maxActions || op.ActionIndex > s.limits.maxActions:
		return ErrInvalidOperation
	}
	s.actions++
	ctx, cancel := context.WithCancel(s.ctx)
	s.running = &runningAction{id: op.ActionID, cancel: cancel}
	go s.runAction(ctx, cancel, op)
	return nil
}

func (s *session) runAction(ctx context.Context, cancel context.CancelFunc, op v1.AssistantBrowserActionOperation) {
	defer cancel()
	result := s.executeGuarded(ctx, op)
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
	if v1.ValidateAssistantBrowserActionResultEvent(result) != nil {
		result = fallbackActionResult(result)
	}
	s.last = &storedAction{id: op.ActionID, index: op.ActionIndex, result: result}
	s.manager.cfg.Emit(result)
	s.manager.cfg.Logger.Info("assistant browser action finished", "browser_session_id", s.id, "action_id", op.ActionID, "outcome", result.Outcome)
}

func (s *session) executeGuarded(ctx context.Context, op v1.AssistantBrowserActionOperation) (result v1.AssistantBrowserActionResultEvent) {
	started := s.manager.cfg.Clock.Now()
	defer func() {
		if recover() == nil {
			return
		}
		s.manager.cfg.Logger.Error("assistant browser action panicked", "browser_session_id", s.id, "action_id", op.ActionID)
		result = v1.AssistantBrowserActionResultEvent{
			Outcome:     v1.AssistantBrowserActionFailed,
			DurationMS:  durationMS(s.manager.cfg.Clock.Now().Sub(started)),
			FailureCode: failurePageCrashed,
		}
	}()
	return s.manager.cfg.ExecuteAction(ctx, &Page{s: s}, op)
}

func fallbackActionResult(result v1.AssistantBrowserActionResultEvent) v1.AssistantBrowserActionResultEvent {
	return v1.AssistantBrowserActionResultEvent{
		Kind: result.Kind, SchemaVersion: result.SchemaVersion, BrowserSessionID: result.BrowserSessionID,
		ActionID: result.ActionID, Sequence: result.Sequence, Outcome: v1.AssistantBrowserActionFailed,
		DurationMS: durationMS(time.Duration(result.DurationMS) * time.Millisecond), FailureCode: failurePageCrashed,
	}
}
