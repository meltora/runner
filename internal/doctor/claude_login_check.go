package doctor

import (
	"fmt"
	"strings"
	"time"

	"github.com/example/app-runner/internal/isolation"
)

const (
	defaultSignInHint       = "sudo meltora-runner configure --sign-in"
	longLivedRenewalWarning = 30 * 24 * time.Hour
)

func usesClaude(opts Options) bool {
	return opts.Provider == "claude" || (opts.WorkIntakeProposalEnabled && opts.WorkIntakeProposalAdapter == "claude")
}

func signInHint(opts Options) string {
	if opts.SignInHint == "" {
		return defaultSignInHint
	}
	return opts.SignInHint
}

func doctorNow(deps Dependencies) time.Time {
	if deps.Now != nil {
		return deps.Now()
	}
	return time.Now()
}

func claudeLoginChecks(opts Options, deps Dependencies) []Check {
	if !usesClaude(opts) || deps.ClaudeLogin == nil {
		return nil
	}
	var environment []string
	if opts.ClaudeConfigDir != "" {
		environment = []string{"CLAUDE_CONFIG_DIR=" + opts.ClaudeConfigDir}
	}
	status, err := deps.ClaudeLogin(environment)
	checks := []Check{claudeLoginSyncCheck(opts, status, err, doctorNow(deps))}
	if err == nil && status.Source == isolation.ClaudeLoginFile && !opts.ClaudeAPIKey {
		checks = append(checks, claudeWorkIntakeCheck(opts))
	}
	return checks
}

func claudeWorkIntakeCheck(opts Options) Check {
	if opts.WorkIntakeProposalEnabled && opts.WorkIntakeProposalAdapter == "claude" {
		return Check{Name: "claude-work-intake", Status: Warn, Detail: "work intake runs Claude with --bare, which needs an API key; the subscription login is not used for it"}
	}
	return Check{Name: "claude-work-intake", Status: Skip, Detail: "work intake is off; work intake with Claude needs an API key, because the subscription login is not used for it"}
}

func claudeLoginSyncCheck(opts Options, status isolation.ClaudeLoginStatus, err error, now time.Time) Check {
	check := Check{Name: "claude-login-sync", Status: Warn}
	switch {
	case opts.ClaudeAPIKey && (err != nil || status.Source != isolation.ClaudeLoginFile):
		check.Status, check.Detail = Skip, "API key sign-in and no Claude file login; there is no login to sync"
		return check
	case err != nil:
		check.Detail = err.Error()
		return check
	case status.Source == isolation.ClaudeLoginKeychain:
		check.Detail = "keychain login; not synced, so a refresh inside a job can end the host login; use a file login with CLAUDE_CONFIG_DIR"
		return check
	case status.Source != isolation.ClaudeLoginFile:
		check.Detail = "no Claude file login found; sign the runner in with: " + signInHint(opts)
		return check
	case !status.HasRefresh:
		return longLivedLoginCheck(opts, status, now)
	case opts.Isolation != "docker":
		check.Detail = "file login; not synced: the sync needs docker isolation" + switchToLongLivedLine(opts)
		return check
	}
	parts := []string{"file login", "sync applies"}
	if opts.JobNetwork == "provider_proxy" || (opts.JobNetwork == "restricted" && opts.JobNetworkName != "") {
		check.Status = OK
		parts = append(parts, "scheduled refresh available")
	} else {
		parts = append(parts, "scheduled refresh unavailable: it needs job_network provider_proxy or restricted")
	}
	if status.AccountKnown {
		parts = append(parts, "account check available")
	} else {
		parts = append(parts, "account check unavailable: the login carries no account ids")
	}
	minutes := int(status.ExpiresAt.Sub(now).Round(time.Minute) / time.Minute)
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("access token expires in %d minutes", minutes))
	} else {
		parts = append(parts, fmt.Sprintf("access token expired %d minutes ago", -minutes))
	}
	check.Detail = strings.Join(parts, "; ") + switchToLongLivedLine(opts)
	return check
}

func switchToLongLivedLine(opts Options) string {
	return "\na long-lived login avoids refresh problems and allows parallel jobs; switch with: " + signInHint(opts)
}

func longLivedLoginCheck(opts Options, status isolation.ClaudeLoginStatus, now time.Time) Check {
	check := Check{Name: "claude-login-sync", Status: Fail}
	date := status.ExpiresAt.UTC().Format(time.DateOnly)
	renew := "; renew it with: " + signInHint(opts)
	remaining := status.ExpiresAt.Sub(now)
	switch {
	case !status.HasInferenceScope:
		check.Detail = "long-lived login lacks the user:inference scope" + renew
	case remaining <= 0:
		check.Detail = "long-lived login expired on " + date + renew
	case remaining <= longLivedRenewalWarning:
		check.Status = Warn
		check.Detail = fmt.Sprintf("long-lived login; expires on %s (in %d days)%s", date, int(remaining/(24*time.Hour)), renew)
	default:
		check.Status = OK
		check.Detail = fmt.Sprintf("long-lived login; expires on %s (in %d days)", date, int(remaining/(24*time.Hour)))
	}
	return check
}
