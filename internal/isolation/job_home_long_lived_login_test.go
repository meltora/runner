package isolation

import (
	"path/filepath"
	"testing"
)

const longLivedHostLogin = `{"claudeAiOauth":{"accessToken":"sk-ant-oat01-FAKElonglived0123456789abcdefghijk","expiresAt":1893456000000,"scopes":["user:inference"],"subscriptionType":null}}`

func TestPrepareHomeWithLoginDoesNotSyncALongLivedLoginForParallelJobs(t *testing.T) {
	installHostClaudeLogin(t)
	configDir := filepath.Join(t.TempDir(), "claude-login")
	writePrivateTestFile(t, filepath.Join(configDir, ".credentials.json"), longLivedHostLogin, 0o600)
	for _, attempt := range []string{"a1", "a2", "a3"} {
		jobHome, err := PrepareHomeWithLogin(t.TempDir(), "j-"+attempt, attempt, "claude", []string{"CLAUDE_CONFIG_DIR=" + configDir})
		if err != nil {
			t.Fatal(err)
		}
		if jobHome.SyncsLogin || jobHome.ClaudeConfigDir != "" {
			t.Fatalf("%s: long-lived login marked for sync: %+v", attempt, jobHome)
		}
		_ = CleanupHome(jobHome.Path)
	}
}
