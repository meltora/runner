package v1

import (
	"math"
	"slices"
)

const (
	CmdAssistantBrowserSessionOpen  = "assistant_browser_session_open"
	CmdAssistantBrowserAction       = "assistant_browser_action"
	CmdAssistantBrowserSessionClose = "assistant_browser_session_close"

	AssistantBrowserSessionStateEventKind = "assistant_browser_session_state"
	AssistantBrowserActionResultEventKind = "assistant_browser_action_result"

	AssistantBrowserSchemaVersion    = 1
	AssistantBrowserTransportVersion = 1
	AssistantBrowserEngineChromium   = "chromium"
	AssistantBrowserProfileEphemeral = "ephemeral"
	AssistantBrowserAuthPath         = "/__meltora/auth"
	AssistantBrowserMaxSessions      = 4

	AssistantBrowserViewportWidth            = 1280
	AssistantBrowserViewportHeight           = 800
	AssistantBrowserMaxActions               = 200
	AssistantBrowserMaxPathBytes             = 2048
	AssistantBrowserMaxSnapshotBytes         = 65536
	AssistantBrowserMaxLogEntries            = 200
	AssistantBrowserMaxLogEntryBytes         = 1024
	AssistantBrowserMaxLogBytes              = 32768
	AssistantBrowserMaxScreenshotBytes       = 1048576
	AssistantBrowserMaxFullPageHeight        = 8192
	AssistantBrowserMaxTypeTextCharacters    = 2000
	AssistantBrowserMaxSelectValues          = 20
	AssistantBrowserMaxSelectValueCharacters = 200
	AssistantBrowserMaxWaitTextCharacters    = 200
	AssistantBrowserMinWaitTimeoutMS         = 100
	AssistantBrowserMaxWaitTimeoutMS         = 30000
	AssistantBrowserMaxTitleBytes            = 1024
	AssistantBrowserMaxSubresourceHosts      = 32
	AssistantBrowserMaxHostLength            = 253
	AssistantBrowserMaxActionDurationMS      = 600000
	AssistantBrowserMaxSequence              = 2147483647
	AssistantBrowserMaxEngineVersionLength   = 64
	AssistantBrowserMaxAccessTokenCharacters = 4096
	AssistantBrowserMaxEgressHostCharacters  = 255
	AssistantBrowserMinUsernameCharacters    = 3
	AssistantBrowserMaxUsernameCharacters    = 254
	AssistantBrowserMinPasswordCharacters    = 8
	AssistantBrowserMaxPasswordCharacters    = 256
)

var (
	AssistantBrowserMaxActionResultBytes = int(math.Floor(1.9 * 1024 * 1024))
	assistantBrowserMaxScreenshotBase64  = (AssistantBrowserMaxScreenshotBytes + 2) / 3 * 4
)

const (
	AssistantBrowserSessionOpened = "opened"
	AssistantBrowserSessionClosed = "closed"
	AssistantBrowserSessionFailed = "failed"

	AssistantBrowserActionCompleted = "completed"
	AssistantBrowserActionFailed    = "failed"
	AssistantBrowserActionCancelled = "cancelled"

	AssistantBrowserFailureSignInFieldInvalid = "sign_in_field_invalid"
)

var (
	assistantBrowserActionKinds    = []string{"open", "click", "type", "select", "wait_for", "snapshot", "screenshot", "console", "network_errors", "sign_in"}
	assistantBrowserCloseReasons   = []string{"closed_by_assistant", "turn_completed", "turn_failed", "turn_cancelled", "budget_paused", "session_ended", "emergency_stop", "lease_lost", "limit_reached", "runner_lost", "permission_lost", "policy_violation"}
	assistantBrowserFailureCodes   = []string{"browser_unsupported", "browser_launch_failed", "navigation_failed", "navigation_blocked", "preview_unreachable", "element_not_found", "element_not_interactable", "action_timeout", "page_crashed", AssistantBrowserFailureSignInFieldInvalid}
	assistantBrowserNetworkCodes   = []string{"blocked_by_policy", "dns", "connection", "tls", "timeout", "aborted"}
	assistantBrowserConsoleLevels  = []string{"error", "warning", "info", "log"}
	assistantBrowserLoadStates     = []string{"load", "networkidle"}
	assistantBrowserSessionStates  = []string{AssistantBrowserSessionOpened, AssistantBrowserSessionClosed, AssistantBrowserSessionFailed}
	assistantBrowserActionOutcomes = []string{AssistantBrowserActionCompleted, AssistantBrowserActionFailed, AssistantBrowserActionCancelled}
	assistantBrowserCommands       = []string{CmdAssistantBrowserSessionOpen, CmdAssistantBrowserAction, CmdAssistantBrowserSessionClose}
)

func IsAssistantBrowserCommand(command string) bool {
	return slices.Contains(assistantBrowserCommands, command)
}

func AssistantBrowserActionKinds() []string { return slices.Clone(assistantBrowserActionKinds) }

func AssistantBrowserCloseReasons() []string { return slices.Clone(assistantBrowserCloseReasons) }

func AssistantBrowserRunnerFailureCodes() []string { return slices.Clone(assistantBrowserFailureCodes) }

func AssistantBrowserNetworkErrorCodes() []string { return slices.Clone(assistantBrowserNetworkCodes) }

func assistantBrowserSessionFailureCodes() []string {
	return slices.DeleteFunc(slices.Clone(assistantBrowserFailureCodes), func(code string) bool {
		return code == AssistantBrowserFailureSignInFieldInvalid
	})
}
