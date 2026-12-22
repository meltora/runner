package daemon

import (
	"strings"
)

const agentHarnessState = ".claude/.cc-writes"

func agentHarnessStatePath(rel string) bool {
	if strings.ContainsAny(rel, "\n\r") {
		return false
	}
	return rel == agentHarnessState || strings.HasSuffix(rel, "/"+agentHarnessState)
}

func (c *candidateCopy) skipped(child string) (bool, error) {
	if c.skip[child] {
		return true, nil
	}
	if !agentHarnessStatePath(child) {
		return false, nil
	}
	if skip, seen := c.harness[child]; seen {
		return skip, nil
	}
	tracked, err := c.trusted.trackedPaths(c.ctx, c.start, []string{child})
	if err != nil {
		return false, err
	}
	if c.harness == nil {
		c.harness = map[string]bool{}
	}
	c.harness[child] = !tracked[child]
	return c.harness[child], nil
}
