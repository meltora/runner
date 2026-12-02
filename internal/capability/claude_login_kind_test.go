package capability

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/apikey"
)

const fakeCapabilityLoginToken = "sk-ant-oat01-FAKEcapability0123456789abcdefghijklmnop"

func writeCapabilityLogin(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func loginDetector(claudeDir string) *Detector {
	detector := fakeDetector().WithProviderEnvironment(map[string]map[string]string{"claude": {"CLAUDE_CONFIG_DIR": claudeDir}})
	detector.LookPath = func(binary string) (string, error) { return "/usr/bin/" + binary, nil }
	return detector
}

func TestCollectReportsTheClaudeLoginKindAndExpiry(t *testing.T) {
	expires := time.Date(2027, 12, 2, 11, 59, 59, 987_000_000, time.UTC)
	longLived := `{"claudeAiOauth":{"accessToken":"` + fakeCapabilityLoginToken + `","expiresAt":` + strconv.FormatInt(expires.UnixMilli(), 10) + `,"scopes":["user:inference"]}}`
	refreshing := `{"claudeAiOauth":{"accessToken":"fake-access","refreshToken":"fake-refresh-value","expiresAt":` + strconv.FormatInt(expires.UnixMilli(), 10) + `}}`

	manifest := loginDetector(writeCapabilityLogin(t, longLived)).Collect(context.Background())
	for _, name := range []string{"claude", "claude-code"} {
		agent := providerCapability(t, manifest, name)
		if agent.AuthLoginKind != "long_lived" || agent.AuthExpiresAt != "2027-12-02T11:59:59Z" {
			t.Fatalf("%s = %+v", name, agent)
		}
	}
	for _, name := range []string{"codex", "opencode"} {
		if agent := providerCapability(t, manifest, name); agent.AuthLoginKind != "" || agent.AuthExpiresAt != "" {
			t.Fatalf("%s carries a Claude login: %+v", name, agent)
		}
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"subscription_configured":true,"auth_login_kind":"long_lived","auth_expires_at":"2027-12-02T11:59:59Z"}`) {
		t.Fatalf("signing order: %s", raw)
	}
	if strings.Contains(string(raw), "sk-ant-") || strings.Contains(string(raw), "FAKEcapability") {
		t.Fatalf("the manifest leaked the token: %s", raw)
	}

	agent := providerCapability(t, loginDetector(writeCapabilityLogin(t, refreshing)).Collect(context.Background()), "claude")
	if agent.AuthLoginKind != "refreshing" || agent.AuthExpiresAt != "" {
		t.Fatalf("refreshing login = %+v", agent)
	}
}

func TestCollectOmitsTheClaudeLoginKindWithoutASubscriptionFileLogin(t *testing.T) {
	longLived := `{"claudeAiOauth":{"accessToken":"` + fakeCapabilityLoginToken + `","expiresAt":1893456000000,"scopes":["user:inference"]}}`
	keyFile := filepath.Join(t.TempDir(), "anthropic.key")
	if err := os.WriteFile(keyFile, []byte(capabilityTestKey), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, detector := range map[string]*Detector{
		"api key mode":        loginDetector(writeCapabilityLogin(t, longLived)).WithProviderAPIKeys(map[string]apikey.Source{"claude": {File: keyFile}}),
		"no login file":       loginDetector(t.TempDir()),
		"unparsable login":    loginDetector(writeCapabilityLogin(t, `{"claudeAiOauth":`)),
		"no config dir":       fakeDetector(),
		"only a .claude.json": loginDetectorWithStateFile(t),
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(detector.Collect(context.Background()))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "auth_login_kind") || strings.Contains(string(raw), "auth_expires_at") {
				t.Fatalf("manifest = %s", raw)
			}
		})
	}
}

func loginDetectorWithStateFile(t *testing.T) *Detector {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return loginDetector(dir)
}
