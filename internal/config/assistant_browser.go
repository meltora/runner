package config

import (
	"fmt"
	"path/filepath"
	"strings"
)

const (
	DefaultAssistantBrowserMaxSessions = 1
	MaxAssistantBrowserSessions        = 4
)

type AssistantBrowserConfig struct {
	Enabled      bool   `yaml:"enabled,omitempty"`
	ChromiumPath string `yaml:"chromium_path,omitempty"`
	MaxSessions  int    `yaml:"max_sessions,omitempty"`
}

func normalizeAssistantBrowser(in AssistantBrowserConfig) AssistantBrowserConfig {
	out := in
	if out.MaxSessions == 0 {
		out.MaxSessions = DefaultAssistantBrowserMaxSessions
	}
	return out
}

func validateAssistantBrowser(c AssistantBrowserConfig) error {
	if c.ChromiumPath != "" && (!filepath.IsAbs(c.ChromiumPath) || filepath.Clean(c.ChromiumPath) != c.ChromiumPath || strings.ContainsRune(c.ChromiumPath, '\x00')) {
		return fmt.Errorf("assistant_browser.chromium_path must be a clean absolute path")
	}
	if c.Enabled && c.ChromiumPath == "" {
		return fmt.Errorf("assistant_browser.chromium_path is required when assistant_browser is enabled")
	}
	if c.MaxSessions < 0 || c.MaxSessions > MaxAssistantBrowserSessions {
		return fmt.Errorf("assistant_browser.max_sessions must be between 1 and %d", MaxAssistantBrowserSessions)
	}
	return nil
}
