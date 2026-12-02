package daemon

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/example/app-runner/internal/claudelogin"
	"github.com/example/app-runner/internal/isolation"
)

const longLivedDaemonLogin = `{"claudeAiOauth":{"accessToken":"sk-ant-oat01-FAKEdaemon0123456789abcdefghijklmno","expiresAt":1800000060000,"scopes":["user:inference"]}}`

func TestClaudeLoginSyncLeavesThreeLongLivedJobsAlone(t *testing.T) {
	f := newLoginSyncFixture(t, fakeOAuth("r0", 100, ""))
	writeTestFile(t, filepath.Join(f.hostDir, ".credentials.json"), longLivedDaemonLogin)
	for _, attempt := range []string{"a1", "a2", "a3"} {
		if job := f.sync.register(attempt, isolation.JobHome{Path: t.TempDir()}, nil); job != nil {
			t.Fatalf("%s registered a sync entry for a long-lived login", attempt)
		}
	}
	if len(f.sync.jobs) != 0 {
		t.Fatalf("sync jobs = %d, want 0", len(f.sync.jobs))
	}
	_, host, err := claudelogin.ReadLogin(f.hostDir)
	if err != nil {
		t.Fatal(err)
	}
	if f.sync.refreshDue(&claudeLoginRefreshState{}, host) {
		t.Fatal("a long-lived login near its expiry was due for a refresh")
	}
	f.now = f.now.Add(claudeLoginExchangeInterval)
	f.sync.tick(context.Background())
	if f.calls.Load() != 0 {
		t.Fatal("a long-lived login was exchanged")
	}
	f.assertNoTokenLogged()
}
