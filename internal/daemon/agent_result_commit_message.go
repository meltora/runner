package daemon

import "fmt"

func (jr *jobRunner) agentResultCommitMessage() string {
	ticket := fmt.Sprintf("%s %s", jr.job.Ticket.Key, jr.job.Ticket.Summary)
	continuation := jr.reviewFeedbackContinuation
	if continuation == nil {
		return "agent: implement " + ticket
	}
	action := "address review feedback"
	if continuation.IsHumanChangeRequest() {
		action = "apply requested changes"
	}
	if jr.job.ContinuationCount > 0 {
		return fmt.Sprintf("agent: %s (round %d) %s", action, jr.job.ContinuationCount, ticket)
	}
	return fmt.Sprintf("agent: %s %s", action, ticket)
}
