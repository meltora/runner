package assistantbrowser

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/example/app-runner/internal/cdp"
)

const (
	ProbeStepChromiumPath = "chromium_path"
	ProbeStepProfile      = "profile"
	ProbeStepProxy        = "proxy"
	ProbeStepLaunch       = "launch"
	ProbeStepVersion      = "version"
	ProbeStepClose        = "close"
)

type ProbeConfig struct {
	ChromiumPath string
	ProfileRoot  string
	TempRoot     string
	CloseLimit   time.Duration
	launch       Launcher
}

type ProbeError struct {
	Step string
}

func (e *ProbeError) Error() string {
	return "assistant browser probe failed at step " + e.Step
}

func probeFailed(step string) error {
	return &ProbeError{Step: step}
}

func (cfg ProbeConfig) withDefaults() ProbeConfig {
	if cfg.launch == nil {
		cfg.launch = LaunchChromium
	}
	if cfg.TempRoot == "" {
		cfg.TempRoot = os.TempDir()
	}
	if cfg.CloseLimit <= 0 {
		cfg.CloseLimit = defaultCloseLimit
	}
	return cfg
}

func Probe(ctx context.Context, cfg ProbeConfig) (string, error) {
	cfg = cfg.withDefaults()
	if err := ValidateChromiumPath(cfg.ChromiumPath); err != nil {
		return "", probeFailed(ProbeStepChromiumPath)
	}
	profile, err := CreateProfile(cfg.ProfileRoot, cfg.TempRoot)
	if err != nil {
		return "", probeFailed(ProbeStepProfile)
	}
	defer func() { _ = profile.Remove() }()
	proxy, err := startProxy(Policy{}, proxyNetwork{}, nil)
	if err != nil {
		return "", probeFailed(ProbeStepProxy)
	}
	defer func() { _ = proxy.Close() }()
	process, err := cfg.launch(LaunchSpec{ChromiumPath: cfg.ChromiumPath, Profile: profile, ProxyAddr: proxy.Addr()}, func(cdp.Event) {})
	if err != nil {
		return "", probeFailed(ProbeStepLaunch)
	}
	version, versionErr := probeVersion(ctx, process)
	closed := probeClose(process, cfg.CloseLimit)
	if versionErr != nil {
		return "", probeFailed(ProbeStepVersion)
	}
	if !closed {
		return "", probeFailed(ProbeStepClose)
	}
	return version, nil
}

func probeVersion(parent context.Context, process BrowserProcess) (string, error) {
	ctx, cancel := context.WithTimeout(parent, browserCallTimeout)
	defer cancel()
	var result struct {
		Product string `json:"product"`
	}
	if err := process.Call(ctx, "", "Browser.getVersion", nil, &result); err != nil {
		return "", err
	}
	version := engineVersion(result.Product)
	if version == "" {
		return "", errors.New("assistant browser: empty engine version")
	}
	return version, nil
}

func probeClose(process BrowserProcess, limit time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	go func() { _ = process.Call(ctx, "", "Browser.close", nil, nil) }()
	select {
	case <-process.Exited():
		return true
	case <-ctx.Done():
	}
	process.Kill()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case <-process.Exited():
	case <-timer.C:
	}
	return false
}
