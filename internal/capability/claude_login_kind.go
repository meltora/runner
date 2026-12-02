package capability

import (
	"time"

	"github.com/example/app-runner/internal/claudelogin"
)

func (d *Detector) claudeLoginKind(provider, authMode string) (string, string) {
	if provider != "claude" || authMode != AuthModeSubscription {
		return "", ""
	}
	dir := d.providerEnvironmentValue(provider, "CLAUDE_CONFIG_DIR")
	if dir == "" {
		return "", ""
	}
	_, login, err := claudelogin.ReadLogin(dir)
	if err != nil {
		return "", ""
	}
	kind := claudelogin.Kind(login)
	if kind != claudelogin.LoginKindLongLived {
		return string(kind), ""
	}
	return string(kind), time.UnixMilli(login.ExpiresAt).UTC().Truncate(time.Second).Format(time.RFC3339)
}
