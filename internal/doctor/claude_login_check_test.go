package doctor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/isolation"
)

func claudeLoginDependencies(status isolation.ClaudeLoginStatus, err error, seen *[]string) Dependencies {
	deps := setupDependencies()
	deps.Now = func() time.Time { return time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC) }
	deps.ClaudeLogin = func(environment []string) (isolation.ClaudeLoginStatus, error) {
		if seen != nil {
			*seen = environment
		}
		return status, err
	}
	return deps
}

func TestClaudeLoginSyncCheck(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	file := isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginFile, HasRefresh: true, AccountKnown: true, ExpiresAt: now.Add(42*time.Minute + 20*time.Second)}
	restricted := Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", JobNetwork: "restricted", JobNetworkName: "our-runner-jobs"}
	for name, test := range map[string]struct {
		opts    Options
		status  isolation.ClaudeLoginStatus
		err     error
		want    Status
		details []string
	}{
		"synced file login": {
			opts: restricted, status: file, want: OK,
			details: []string{"file login", "sync applies", "scheduled refresh available", "account check available", "expires in 42 minutes"},
		},
		"no account ids and expired": {
			opts: restricted, status: isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginFile, HasRefresh: true, ExpiresAt: now.Add(-3 * time.Minute)},
			want: OK, details: []string{"account check unavailable", "expired 3 minutes ago"},
		},
		"no restricted network": {
			opts: Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", JobNetwork: "none"}, status: file,
			want: Warn, details: []string{"sync applies", "scheduled refresh unavailable: it needs job_network provider_proxy or restricted"},
		},
		"provider proxy network": {
			opts: Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", JobNetwork: "provider_proxy"}, status: file,
			want: OK, details: []string{"sync applies", "scheduled refresh available"},
		},
		"direct isolation": {
			opts: Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "direct"}, status: file,
			want: Warn, details: []string{"not synced", "docker isolation"},
		},
		"no refresh token and no inference scope": {
			opts: restricted, status: isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginFile, ExpiresAt: now.Add(time.Hour)},
			want: Fail, details: []string{"long-lived login lacks the user:inference scope", "renew it with: sudo meltora-runner configure --sign-in"},
		},
		"keychain":   {opts: restricted, status: isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginKeychain}, want: Warn, details: []string{"keychain login", "not synced"}},
		"no login":   {opts: restricted, status: isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginNone}, want: Warn, details: []string{"no Claude file login", "sudo meltora-runner configure --sign-in"}},
		"unreadable": {opts: restricted, err: errors.New("the Claude login in .credentials.json is unparsable"), want: Warn, details: []string{"unparsable"}},
		"api key only": {
			opts: Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", ClaudeAPIKey: true}, status: isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginNone},
			want: Skip, details: []string{"API key"},
		},
		"api key and a file login": {
			opts: Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", JobNetwork: "restricted", JobNetworkName: "jobs", ClaudeAPIKey: true}, status: file,
			want: OK, details: []string{"sync applies"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check := findCheck(t, RunWithDependencies(context.Background(), test.opts, claudeLoginDependencies(test.status, test.err, nil)), "claude-login-sync")
			if check.Status != test.want {
				t.Fatalf("status = %v, want %v: %s", check.Status, test.want, check.Detail)
			}
			for _, detail := range test.details {
				if !strings.Contains(check.Detail, detail) {
					t.Fatalf("detail %q lacks %q", check.Detail, detail)
				}
			}
		})
	}
}

func longLivedStatus(expiresAt time.Time) isolation.ClaudeLoginStatus {
	return isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginFile, HasInferenceScope: true, ExpiresAt: expiresAt}
}

func TestClaudeLoginCheckForALongLivedLogin(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	restricted := Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", JobNetwork: "restricted", JobNetworkName: "jobs"}
	direct := Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "direct"}
	packaged := restricted
	packaged.SignInHint = "sudo meltora-runner configure --sign-in"
	custom := restricted
	custom.SignInHint = "meltora-runner configure --sign-in --state-dir '/srv/runner state'"
	for name, test := range map[string]struct {
		opts    Options
		status  isolation.ClaudeLoginStatus
		want    Status
		details []string
		absent  []string
	}{
		"one year left": {
			opts: restricted, status: longLivedStatus(now.Add(365 * 24 * time.Hour)), want: OK,
			details: []string{"long-lived login; expires on 2027-11-26 (in 365 days)"}, absent: []string{"renew", "sync", "refresh"},
		},
		"31 days left": {
			opts: restricted, status: longLivedStatus(now.Add(31 * 24 * time.Hour)), want: OK,
			details: []string{"expires on 2026-12-27 (in 31 days)"}, absent: []string{"renew"},
		},
		"direct isolation needs no sync": {
			opts: direct, status: longLivedStatus(now.Add(200 * 24 * time.Hour)), want: OK,
			details: []string{"long-lived login; expires on"},
		},
		"30 days left": {
			opts: packaged, status: longLivedStatus(now.Add(30 * 24 * time.Hour)), want: Warn,
			details: []string{"long-lived login; expires on 2026-12-26 (in 30 days); renew it with: sudo meltora-runner configure --sign-in"},
		},
		"one second left": {
			opts: custom, status: longLivedStatus(now.Add(time.Second)), want: Warn,
			details: []string{"expires on 2026-11-26 (in 0 days)", "renew it with: meltora-runner configure --sign-in --state-dir '/srv/runner state'"},
		},
		"expires exactly now": {
			opts: custom, status: longLivedStatus(now), want: Fail,
			details: []string{"long-lived login expired on 2026-11-26", "renew it with: meltora-runner configure --sign-in --state-dir '/srv/runner state'"},
		},
		"expired": {
			opts: packaged, status: longLivedStatus(now.Add(-48 * time.Hour)), want: Fail,
			details: []string{"long-lived login expired on 2026-11-24; renew it with: sudo meltora-runner configure --sign-in"},
		},
		"no inference scope": {
			opts: packaged, status: isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginFile, ExpiresAt: now.Add(300 * 24 * time.Hour)}, want: Fail,
			details: []string{"long-lived login lacks the user:inference scope; renew it with: sudo meltora-runner configure --sign-in"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check := findCheck(t, RunWithDependencies(context.Background(), test.opts, claudeLoginDependencies(test.status, nil, nil)), "claude-login-sync")
			if check.Status != test.want {
				t.Fatalf("status = %v, want %v: %s", check.Status, test.want, check.Detail)
			}
			for _, detail := range test.details {
				if !strings.Contains(check.Detail, detail) {
					t.Fatalf("detail %q lacks %q", check.Detail, detail)
				}
			}
			for _, detail := range test.absent {
				if strings.Contains(check.Detail, detail) {
					t.Fatalf("detail %q has %q", check.Detail, detail)
				}
			}
		})
	}
}

func TestClaudeLoginCheckRecommendsTheSwitchForARefreshingLogin(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	status := isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginFile, HasRefresh: true, AccountKnown: true, ExpiresAt: now.Add(42 * time.Minute)}
	opts := Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", JobNetwork: "provider_proxy", SignInHint: "sudo meltora-runner configure --sign-in"}
	check := findCheck(t, RunWithDependencies(context.Background(), opts, claudeLoginDependencies(status, nil, nil)), "claude-login-sync")
	want := "file login; sync applies; scheduled refresh available; account check available; access token expires in 42 minutes\n" +
		"a long-lived login avoids refresh problems and allows parallel jobs; switch with: sudo meltora-runner configure --sign-in"
	if check.Status != OK || check.Detail != want {
		t.Fatalf("check = %v %q", check.Status, check.Detail)
	}
	opts.SignInHint = ""
	check = findCheck(t, RunWithDependencies(context.Background(), opts, claudeLoginDependencies(status, nil, nil)), "claude-login-sync")
	if !strings.HasSuffix(check.Detail, "switch with: sudo meltora-runner configure --sign-in") {
		t.Fatalf("detail without a hint option = %q", check.Detail)
	}
	none := findCheck(t, RunWithDependencies(context.Background(), Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", SignInHint: "meltora-runner configure --sign-in --state-dir '/srv/x'"}, claudeLoginDependencies(isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginNone}, nil, nil)), "claude-login-sync")
	if !strings.Contains(none.Detail, "sign the runner in with: meltora-runner configure --sign-in --state-dir '/srv/x'") {
		t.Fatalf("no-login detail = %q", none.Detail)
	}
}

func TestClaudeWorkIntakeCheckNamesTheLoginIntakeUses(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	longLived := longLivedStatus(now.Add(200 * 24 * time.Hour))
	refreshing := isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginFile, HasRefresh: true, HasInferenceScope: true, AccountKnown: true, ExpiresAt: now.Add(42 * time.Minute)}
	intake := Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", WorkIntakeProposalEnabled: true, WorkIntakeProposalAdapter: "claude"}
	custom := intake
	custom.SignInHint = "meltora-runner configure --sign-in --state-dir '/srv/runner state'"
	withKey := intake
	withKey.ClaudeAPIKey = true
	off := intake
	off.WorkIntakeProposalEnabled = false
	codexIntake := intake
	codexIntake.WorkIntakeProposalAdapter = "codex"
	const packagedHint = "sudo meltora-runner configure --sign-in"
	const customHint = "meltora-runner configure --sign-in --state-dir '/srv/runner state'"
	for name, test := range map[string]struct {
		opts   Options
		status isolation.ClaudeLoginStatus
		want   Status
		detail string
	}{
		"intake off":                  {off, longLived, Skip, "work intake with Claude is off"},
		"intake adapter is codex":     {codexIntake, longLived, Skip, "work intake with Claude is off"},
		"long-lived and ready":        {intake, longLived, OK, "work intake uses the long-lived Claude login"},
		"long-lived one second left":  {intake, longLivedStatus(now.Add(time.Second)), OK, "work intake uses the long-lived Claude login"},
		"long-lived with an API key":  {withKey, longLived, OK, "work intake uses the long-lived Claude login"},
		"long-lived expires now":      {custom, longLivedStatus(now), Fail, "work intake cannot sign in: the long-lived Claude login has ended or lacks user:inference; renew it with: " + customHint},
		"long-lived expired":          {intake, longLivedStatus(now.Add(-time.Hour)), Fail, "work intake cannot sign in: the long-lived Claude login has ended or lacks user:inference; renew it with: " + packagedHint},
		"long-lived without scope":    {intake, isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginFile, ExpiresAt: now.Add(300 * 24 * time.Hour)}, Fail, "work intake cannot sign in: the long-lived Claude login has ended or lacks user:inference; renew it with: " + packagedHint},
		"refreshing login":            {intake, refreshing, Warn, "work intake does not use a refreshing Claude login; switch to a long-lived login with: " + packagedHint},
		"refreshing login custom":     {custom, refreshing, Warn, "work intake does not use a refreshing Claude login; switch to a long-lived login with: " + customHint},
		"no login":                    {intake, isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginNone}, Warn, "work intake with Claude needs a long-lived Claude login; an API key is not passed to work intake; sign in with: " + packagedHint},
		"no login with an API key":    {withKey, isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginNone}, Warn, "work intake with Claude needs a long-lived Claude login; an API key is not passed to work intake; sign in with: " + packagedHint},
		"keychain login":              {custom, isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginKeychain}, Warn, "work intake with Claude needs a long-lived Claude login; an API key is not passed to work intake; sign in with: " + customHint},
		"keychain login with API key": {withKey, isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginKeychain}, Warn, "work intake with Claude needs a long-lived Claude login; an API key is not passed to work intake; sign in with: " + packagedHint},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			report := RunWithDependencies(context.Background(), test.opts, claudeLoginDependencies(test.status, nil, nil))
			check := findCheck(t, report, "claude-work-intake")
			if check.Status != test.want || check.Detail != test.detail {
				t.Fatalf("check = %v %q, want %v %q", check.Status, check.Detail, test.want, test.detail)
			}
			for _, each := range report.Checks {
				if strings.Contains(each.Detail, "--bare") || strings.Contains(each.Detail, "needs an API key") {
					t.Fatalf("%s carries an old text: %q", each.Name, each.Detail)
				}
			}
		})
	}
}

func TestClaudeWorkIntakeCheckLeavesTheSyncRowUnchanged(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	for name, status := range map[string]isolation.ClaudeLoginStatus{
		"long-lived": longLivedStatus(now.Add(200 * 24 * time.Hour)),
		"refreshing": {Source: isolation.ClaudeLoginFile, HasRefresh: true, AccountKnown: true, ExpiresAt: now.Add(42 * time.Minute)},
		"none":       {Source: isolation.ClaudeLoginNone},
	} {
		base := Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", JobNetwork: "restricted", JobNetworkName: "jobs"}
		withIntake := base
		withIntake.WorkIntakeProposalEnabled = true
		withIntake.WorkIntakeProposalAdapter = "claude"
		without := findCheck(t, RunWithDependencies(context.Background(), base, claudeLoginDependencies(status, nil, nil)), "claude-login-sync")
		with := findCheck(t, RunWithDependencies(context.Background(), withIntake, claudeLoginDependencies(status, nil, nil)), "claude-login-sync")
		if without != with {
			t.Fatalf("%s: sync row changed with intake: %+v vs %+v", name, without, with)
		}
	}
}

func TestClaudeWorkIntakeCheckAbsentWithoutAReadableStatusOrClaude(t *testing.T) {
	t.Parallel()
	intake := Options{ConfigurationLoaded: true, Provider: "claude", Isolation: "docker", WorkIntakeProposalEnabled: true, WorkIntakeProposalAdapter: "claude"}
	codex := Options{ConfigurationLoaded: true, Provider: "codex", Isolation: "docker", WorkIntakeProposalEnabled: true, WorkIntakeProposalAdapter: "codex"}
	for name, run := range map[string]struct {
		opts Options
		err  error
	}{
		"status read error":           {intake, errors.New("the Claude login in .credentials.json is unparsable")},
		"codex runner without claude": {codex, nil},
	} {
		for _, check := range RunWithDependencies(context.Background(), run.opts, claudeLoginDependencies(isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginNone}, run.err, nil)).Checks {
			if check.Name == "claude-work-intake" {
				t.Fatalf("%s: unexpected %v %q", name, check.Status, check.Detail)
			}
		}
	}
}

func TestClaudeLoginSyncCheckOnlyForClaude(t *testing.T) {
	t.Parallel()
	report := RunWithDependencies(context.Background(), Options{ConfigurationLoaded: true, Provider: "codex"}, claudeLoginDependencies(isolation.ClaudeLoginStatus{}, nil, nil))
	for _, check := range report.Checks {
		if check.Name == "claude-login-sync" {
			t.Fatal("a Claude login check for a codex runner")
		}
	}
	var seen []string
	opts := Options{ConfigurationLoaded: true, Provider: "codex", WorkIntakeProposalEnabled: true, WorkIntakeProposalAdapter: "claude", ClaudeConfigDir: "/srv/claude"}
	findCheck(t, RunWithDependencies(context.Background(), opts, claudeLoginDependencies(isolation.ClaudeLoginStatus{Source: isolation.ClaudeLoginNone}, nil, &seen)), "claude-login-sync")
	if !slices.Equal(seen, []string{"CLAUDE_CONFIG_DIR=/srv/claude"}) {
		t.Fatalf("environment = %v", seen)
	}
}
