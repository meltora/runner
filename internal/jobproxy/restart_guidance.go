package jobproxy

const RestartCommand = "sudo systemctl restart meltora-runner"

const DeadProxyJobFailure = "the runner's provider proxy is not running, so the agent cannot reach its provider; restart the runner with: " + RestartCommand

func NotWorkingDetail(reason string) string {
	return "the runner's provider proxy is not working (" + reason + "); restart the runner with: " + RestartCommand
}
