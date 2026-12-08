package assistantbrowser

import (
	"context"
	"errors"
	"sync"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/browsermask"
)

type sessionState int

const (
	stateStarting sessionState = iota
	stateOpened
	stateClosing
)

type reopenRequest struct {
	token     string
	expiresAt time.Time
}

type navigationResult struct {
	generation int
	errorText  string
	failed     bool
}

type session struct {
	manager   *Manager
	id        string
	messageID string
	origin    string
	authPath  string
	policy    Policy
	deadline  time.Time
	limits    sessionLimits

	ctx    context.Context
	cancel context.CancelFunc

	reopens     chan reopenRequest
	closeOnce   sync.Once
	closeSignal chan struct{}
	crashOnce   sync.Once
	crashSignal chan struct{}
	landSignal  chan struct{}
	navResults  chan navigationResult

	observations  observations
	page          pageState
	engineVersion string

	mu           sync.Mutex
	masker       *browsermask.Masker
	token        string
	expiresAt    time.Time
	state        sessionState
	sequence     int
	process      BrowserProcess
	proxy        *Proxy
	profile      Profile
	pageTarget   string
	pageSession  string
	strayTargets []string
	currentURL   string
	running      *runningAction
	last         *storedAction
	actions      int
	refs         map[string]int
	lastRef      int
}

func newSession(manager *Manager, plan sessionPlan) *session {
	ctx, cancel := context.WithCancel(context.Background())
	return &session{
		manager: manager, id: plan.id, messageID: plan.messageID,
		origin: plan.origin, authPath: plan.authPath, policy: plan.policy, deadline: plan.deadline,
		limits: plan.limits, observations: observations{maxEntries: plan.limits.maxLogEntries},
		ctx: ctx, cancel: cancel,
		reopens:     make(chan reopenRequest, 1),
		closeSignal: make(chan struct{}),
		crashSignal: make(chan struct{}),
		landSignal:  make(chan struct{}, 1),
		navResults:  make(chan navigationResult, 4),
		masker:      plan.masker, token: plan.token, expiresAt: plan.expiresAt,
	}
}

func (s *session) reportedPath(raw string) string {
	return reportedPath(raw, s.authPath)
}

func (s *session) reopen(token string, expiresAt time.Time) {
	s.mu.Lock()
	if s.state != stateStarting {
		s.mu.Unlock()
		return
	}
	if masker, err := s.masker.With(token); err == nil {
		s.masker = masker
	}
	s.mu.Unlock()
	request := reopenRequest{token: token, expiresAt: expiresAt}
	for {
		select {
		case s.reopens <- request:
			return
		default:
		}
		select {
		case <-s.reopens:
		default:
		}
	}
}

func (s *session) requestClose() {
	s.closeOnce.Do(func() { close(s.closeSignal) })
}

func (s *session) signalCrash() {
	s.crashOnce.Do(func() { close(s.crashSignal) })
}

func (s *session) signalLanding() {
	select {
	case s.landSignal <- struct{}{}:
	default:
	}
}

func (s *session) run() {
	defer s.manager.remove(s)
	defer s.cancel()
	clock := s.manager.cfg.Clock
	deadline := clock.NewTimer(s.deadline.Sub(clock.Now()))
	defer deadline.Stop()
	code, expired := s.start(deadline)
	if code != "" {
		if expired || s.closeRequested() {
			s.finish(v1.AssistantBrowserSessionClosed, "", true)
			return
		}
		s.finish(v1.AssistantBrowserSessionFailed, code, true)
		return
	}
	if expired {
		s.finish(v1.AssistantBrowserSessionClosed, "", false)
		return
	}
	state, code := s.awaitLanding(deadline)
	if state == v1.AssistantBrowserSessionOpened {
		s.emitState(v1.AssistantBrowserSessionOpened, "", s.engineVersion)
		s.manager.cfg.Logger.Info("assistant browser session opened", "browser_session_id", s.id)
		state, code = s.serve(deadline)
	}
	s.finish(state, code, code == failurePageCrashed)
}

func (s *session) awaitLanding(deadline Timer) (string, string) {
	clock := s.manager.cfg.Clock
	generation := 1
	s.navigate(generation, s.currentToken())
	wait := clock.NewTimer(s.landingWait())
	defer func() { wait.Stop() }()
	for {
		select {
		case <-s.landSignal:
			if state, code, done := s.judgeLanding(); done {
				return state, code
			}
		case result := <-s.navResults:
			if result.generation == generation && (result.failed || result.errorText != "") {
				if result.errorText != "" {
					return v1.AssistantBrowserSessionFailed, navigationErrorCode(result.errorText)
				}
				return v1.AssistantBrowserSessionFailed, failureNavigationFailed
			}
		case request := <-s.reopens:
			s.mu.Lock()
			s.token = request.token
			s.expiresAt = request.expiresAt
			s.mu.Unlock()
			generation++
			wait.Stop()
			wait = clock.NewTimer(s.landingWait())
			s.navigate(generation, request.token)
		case <-wait.C():
			return v1.AssistantBrowserSessionFailed, failurePreviewUnreachable
		case <-deadline.C():
			return v1.AssistantBrowserSessionClosed, ""
		case <-s.closeSignal:
			return v1.AssistantBrowserSessionClosed, ""
		case <-s.crashSignal:
			return v1.AssistantBrowserSessionFailed, failurePageCrashed
		case <-s.process.Exited():
			return v1.AssistantBrowserSessionFailed, failurePageCrashed
		}
	}
}

func (s *session) serve(deadline Timer) (string, string) {
	select {
	case <-deadline.C():
		return v1.AssistantBrowserSessionClosed, ""
	case <-s.closeSignal:
		return v1.AssistantBrowserSessionClosed, ""
	case <-s.crashSignal:
		return v1.AssistantBrowserSessionFailed, failurePageCrashed
	case <-s.process.Exited():
		return v1.AssistantBrowserSessionFailed, failurePageCrashed
	}
}

func (s *session) currentToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token
}

func (s *session) landingWait() time.Duration {
	s.mu.Lock()
	expiresAt := s.expiresAt
	s.mu.Unlock()
	return min(s.manager.cfg.OpenTimeout, expiresAt.Sub(s.manager.cfg.Clock.Now()))
}

func (s *session) navigate(generation int, token string) {
	target := s.origin + s.authPath + "?t=" + token + "&r=/"
	go func() {
		var result struct {
			ErrorText string `json:"errorText"`
		}
		ctx, cancel := context.WithTimeout(s.ctx, s.manager.cfg.OpenTimeout)
		defer cancel()
		err := s.process.Call(ctx, s.pageSessionID(), "Page.navigate", map[string]string{"url": target}, &result)
		outcome := navigationResult{generation: generation, errorText: result.ErrorText, failed: err != nil && !errors.Is(err, context.Canceled)}
		select {
		case s.navResults <- outcome:
		case <-s.ctx.Done():
		}
	}()
}

func (s *session) judgeLanding() (string, string, bool) {
	s.mu.Lock()
	landed := s.currentURL
	s.mu.Unlock()
	if s.policy.DocumentAllowed(landed) {
		if pathOnly(landed) == s.authPath {
			return v1.AssistantBrowserSessionFailed, failurePreviewUnreachable, true
		}
		s.mu.Lock()
		s.state = stateOpened
		s.mu.Unlock()
		return v1.AssistantBrowserSessionOpened, "", true
	}
	if isBrowserInternalURL(landed) {
		return "", "", false
	}
	return v1.AssistantBrowserSessionFailed, failureNavigationFailed, true
}

func (s *session) emitState(state, code, version string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sequence++
	event := v1.AssistantBrowserSessionStateEvent{
		Kind: v1.AssistantBrowserSessionStateEventKind, SchemaVersion: v1.AssistantBrowserSchemaVersion,
		BrowserSessionID: s.id, Sequence: s.sequence, State: state, FailureCode: code,
	}
	if state == v1.AssistantBrowserSessionOpened {
		event.EngineVersion = version
		event.ProfileFresh = true
	}
	s.manager.cfg.Emit(event)
}
