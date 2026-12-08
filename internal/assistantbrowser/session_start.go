package assistantbrowser

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
)

type browserCall struct {
	method string
	params any
}

func (s *session) start(deadline Timer) (string, bool) {
	ctx, cancel := context.WithCancel(s.ctx)
	var expired atomic.Bool
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		select {
		case <-s.closeSignal:
			cancel()
		case <-deadline.C():
			expired.Store(true)
			cancel()
		case <-ctx.Done():
		}
	}()
	code := s.launch(ctx)
	cancel()
	<-watched
	return code, expired.Load()
}

func (s *session) launch(ctx context.Context) string {
	cfg := s.manager.cfg
	profile, err := CreateProfile(cfg.ProfileRoot, cfg.TempRoot)
	if err != nil {
		return failureBrowserLaunchFailed
	}
	s.mu.Lock()
	s.profile = profile
	s.mu.Unlock()
	proxy, err := startProxy(s.policy, cfg.network, s.onProxyRefusal)
	if err != nil {
		return failureBrowserLaunchFailed
	}
	s.mu.Lock()
	s.proxy = proxy
	s.mu.Unlock()
	if ctx.Err() != nil {
		return failureBrowserLaunchFailed
	}
	process, err := cfg.launch(cfg.launchSpec(profile, proxy.Addr()), s.onEvent)
	if errors.Is(err, ErrUnsupportedHost) {
		return failureBrowserUnsupported
	}
	if err != nil {
		return failureBrowserLaunchFailed
	}
	s.mu.Lock()
	s.process = process
	s.mu.Unlock()
	if err := s.configureBrowser(ctx); err != nil {
		return failureBrowserLaunchFailed
	}
	return ""
}

func (s *session) configureBrowser(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, browserCallTimeout)
	defer cancel()
	var version struct {
		Product string `json:"product"`
	}
	if err := s.process.Call(ctx, "", "Browser.getVersion", nil, &version); err != nil {
		return err
	}
	s.engineVersion = engineVersion(version.Product)
	if err := s.callAll(ctx, "", []browserCall{
		{"Target.setDiscoverTargets", map[string]any{"discover": true}},
		{"Browser.setDownloadBehavior", map[string]any{"behavior": "deny"}},
		{"Browser.resetPermissions", nil},
	}); err != nil {
		return err
	}
	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := s.process.Call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &created); err != nil {
		return err
	}
	s.adoptPageTarget(created.TargetID)
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := s.process.Call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": created.TargetID, "flatten": true}, &attached); err != nil {
		return err
	}
	s.mu.Lock()
	s.pageSession = attached.SessionID
	s.mu.Unlock()
	return s.callAll(ctx, attached.SessionID, []browserCall{
		{"Fetch.enable", map[string]any{"patterns": []map[string]string{{"urlPattern": "*"}}}},
		{"Page.enable", nil},
		{"Page.setLifecycleEventsEnabled", map[string]any{"enabled": true}},
		{"Runtime.enable", nil},
		{"Network.enable", nil},
		{"Log.enable", nil},
		{"Emulation.setDeviceMetricsOverride", map[string]any{"width": v1.AssistantBrowserViewportWidth, "height": v1.AssistantBrowserViewportHeight, "deviceScaleFactor": 1, "mobile": false}},
		{"Target.setAutoAttach", map[string]any{"autoAttach": true, "waitForDebuggerOnStart": false, "flatten": true}},
	})
}

func (s *session) callAll(ctx context.Context, sessionID string, calls []browserCall) error {
	for _, call := range calls {
		if err := s.process.Call(ctx, sessionID, call.method, call.params, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) pageSessionID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pageSession
}

func (s *session) closeRequested() bool {
	select {
	case <-s.closeSignal:
		return true
	default:
		return false
	}
}

func (s *session) finish(state, code string, kill bool) {
	s.mu.Lock()
	s.state = stateClosing
	running := s.running
	s.mu.Unlock()
	if running != nil {
		running.cancel()
	}
	s.cancel()
	s.teardown(kill)
	s.emitState(state, code, "")
	s.manager.cfg.Logger.Info("assistant browser session ended", "browser_session_id", s.id, "state", state, "failure_code", code)
}

func (s *session) teardown(kill bool) {
	s.mu.Lock()
	process, proxy, profile := s.process, s.proxy, s.profile
	s.mu.Unlock()
	if process != nil {
		s.stopProcess(process, kill)
	}
	if proxy != nil {
		_ = proxy.Close()
	}
	if err := profile.Remove(); err != nil {
		s.manager.cfg.Logger.Warn("assistant browser profile removal failed", "browser_session_id", s.id)
	}
}

func (s *session) stopProcess(process BrowserProcess, kill bool) {
	cfg := s.manager.cfg
	started := time.Now()
	if !kill {
		ctx, cancel := context.WithTimeout(context.Background(), cfg.CloseGrace)
		go func() { _ = process.Call(ctx, "", "Browser.close", nil, nil) }()
		select {
		case <-process.Exited():
		case <-ctx.Done():
		}
		cancel()
	}
	select {
	case <-process.Exited():
		return
	default:
	}
	process.Kill()
	remaining := cfg.CloseLimit - time.Since(started)
	timer := time.NewTimer(max(remaining, 0))
	defer timer.Stop()
	select {
	case <-process.Exited():
	case <-timer.C:
		s.manager.cfg.Logger.Warn("assistant browser process did not exit after kill", "browser_session_id", s.id)
	}
}
