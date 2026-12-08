package assistantbrowser

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/browsermask"
)

const (
	failureBrowserUnsupported   = "browser_unsupported"
	failureBrowserLaunchFailed  = "browser_launch_failed"
	failurePreviewUnreachable   = "preview_unreachable"
	failureNavigationFailed     = "navigation_failed"
	failurePageCrashed          = "page_crashed"
	defaultOpenTimeout          = 20 * time.Second
	defaultCloseGrace           = time.Second
	defaultCloseLimit           = 2 * time.Second
	protocolTimestampLayout     = "2006-01-02T15:04:05Z"
	browserCallTimeout          = 10 * time.Second
	defaultMaxConcurrentSession = 1
)

var (
	ErrSessionLimit       = errors.New("assistant browser: session limit reached")
	ErrSessionExists      = errors.New("assistant browser: session already exists")
	ErrUnknownSession     = errors.New("assistant browser: unknown session")
	ErrSessionBusy        = errors.New("assistant browser: session is busy")
	ErrActionsUnsupported = errors.New("assistant browser: actions are not supported")
	ErrInvalidOperation   = errors.New("assistant browser: invalid operation")
	ErrStopped            = errors.New("assistant browser: manager stopped")
)

type ActionExecutor func(ctx context.Context, page *Page, op v1.AssistantBrowserActionOperation) v1.AssistantBrowserActionResultEvent

type Config struct {
	ChromiumPath       string
	MaxSessions        int
	ProfileRoot        string
	TempRoot           string
	Clock              Clock
	Emit               func(event any)
	Logger             *slog.Logger
	ExecuteAction      ActionExecutor
	OpenTimeout        time.Duration
	CloseGrace         time.Duration
	CloseLimit         time.Duration
	launch             Launcher
	network            proxyNetwork
	testCertificatePin string
}

type Manager struct {
	cfg      Config
	mu       sync.Mutex
	sessions map[string]*session
	stopped  bool
	wg       sync.WaitGroup
}

func NewManager(cfg Config) *Manager {
	if cfg.launch == nil {
		cfg.launch = LaunchChromium
	}
	if cfg.Clock == nil {
		cfg.Clock = systemClock{}
	}
	if cfg.TempRoot == "" {
		cfg.TempRoot = os.TempDir()
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	if cfg.Emit == nil {
		cfg.Emit = func(any) {}
	}
	if cfg.MaxSessions <= 0 {
		cfg.MaxSessions = defaultMaxConcurrentSession
	}
	if cfg.OpenTimeout <= 0 {
		cfg.OpenTimeout = defaultOpenTimeout
	}
	if cfg.CloseGrace <= 0 {
		cfg.CloseGrace = defaultCloseGrace
	}
	if cfg.CloseLimit <= cfg.CloseGrace {
		cfg.CloseLimit = max(defaultCloseLimit, 2*cfg.CloseGrace)
	}
	return &Manager{cfg: cfg, sessions: map[string]*session{}}
}

func (cfg Config) launchSpec(profile Profile, proxyAddr string) LaunchSpec {
	return LaunchSpec{ChromiumPath: cfg.ChromiumPath, Profile: profile, ProxyAddr: proxyAddr, testCertificatePin: cfg.testCertificatePin}
}

func (m *Manager) Active() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

func (m *Manager) session(id string) *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

func (m *Manager) Open(messageID string, op v1.AssistantBrowserSessionOpenOperation) error {
	plan, err := planSession(messageID, op)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return ErrStopped
	}
	if _, exists := m.sessions[op.BrowserSessionID]; exists {
		return ErrSessionExists
	}
	if len(m.sessions) >= m.cfg.MaxSessions {
		return ErrSessionLimit
	}
	s := newSession(m, plan)
	m.sessions[plan.id] = s
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		s.run()
	}()
	m.cfg.Logger.Info("assistant browser session starting", "browser_session_id", plan.id, "message_id", messageID)
	return nil
}

func (m *Manager) Reopen(messageID string, op v1.AssistantBrowserSessionOpenOperation) {
	s := m.session(op.BrowserSessionID)
	if s == nil || s.messageID != messageID {
		return
	}
	expiresAt, err := time.Parse(protocolTimestampLayout, op.Access.ExpiresAt)
	if err != nil || op.Access.Token == "" {
		return
	}
	s.reopen(op.Access.Token, expiresAt)
}

func (m *Manager) Close(sessionID string) {
	if s := m.session(sessionID); s != nil {
		s.requestClose()
	}
}

func (m *Manager) Action(op v1.AssistantBrowserActionOperation) error {
	s := m.session(op.BrowserSessionID)
	if s == nil {
		return ErrUnknownSession
	}
	if m.cfg.ExecuteAction == nil {
		return ErrActionsUnsupported
	}
	return s.startAction(op)
}

func (m *Manager) Shutdown() {
	m.mu.Lock()
	m.stopped = true
	sessions := make([]*session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.mu.Unlock()
	for _, s := range sessions {
		s.requestClose()
	}
	m.wg.Wait()
}

func (m *Manager) remove(s *session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sessions[s.id] == s {
		delete(m.sessions, s.id)
	}
}

type sessionPlan struct {
	id        string
	messageID string
	origin    string
	authPath  string
	token     string
	expiresAt time.Time
	deadline  time.Time
	policy    Policy
	masker    *browsermask.Masker
	limits    sessionLimits
}

func planSession(messageID string, op v1.AssistantBrowserSessionOpenOperation) (sessionPlan, error) {
	policy, err := NewPolicy(op.Preview.Origin, op.Egress.SubresourceHosts)
	if err != nil {
		return sessionPlan{}, ErrInvalidOperation
	}
	expiresAt, expiresErr := time.Parse(protocolTimestampLayout, op.Access.ExpiresAt)
	deadline, deadlineErr := time.Parse(protocolTimestampLayout, op.Limits.DeadlineAt)
	if expiresErr != nil || deadlineErr != nil || op.Access.Token == "" || op.BrowserSessionID == "" || !strings.HasPrefix(op.Preview.AuthPath, "/") {
		return sessionPlan{}, ErrInvalidOperation
	}
	masker, err := browsermask.NewMasker(op.Access.Token)
	if err != nil {
		return sessionPlan{}, ErrInvalidOperation
	}
	return sessionPlan{
		id: op.BrowserSessionID, messageID: messageID,
		origin: op.Preview.Origin, authPath: op.Preview.AuthPath,
		token: op.Access.Token, expiresAt: expiresAt, deadline: deadline,
		policy: policy, masker: masker, limits: newSessionLimits(op.Limits),
	}, nil
}
