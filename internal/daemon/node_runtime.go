package daemon

import (
	"strings"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/noderuntime"
)

const focusedTestsPrompt = "Run only the tests for the files you changed; the project's own CI runs the full tests. When the project has no CI, say plainly in your test results that the full tests were not run. "

func (jr *jobRunner) resolveNodeRuntime(repoDir string) {
	if jr.d.cfg.Isolation != "docker" {
		return
	}
	choice := noderuntime.Resolve(repoDir)
	jr.nodeRuntime = &choice
	notices := []string{choice.Message()}
	if warning := noderuntime.PackageManagerWarning(repoDir); warning != "" {
		notices = append(notices, warning)
	}
	jr.startNotices = notices
	jr.logger.Info("job Node.js version chosen",
		"requested", choice.Requested, "source", choice.Source, "used_major", choice.Major,
		"satisfied", choice.Satisfied, "unreadable", choice.Unreadable)
	for _, notice := range notices {
		jr.logger.Info(notice)
	}
}

func (jr *jobRunner) nodeBinDir() string {
	if jr.nodeRuntime == nil {
		return ""
	}
	return jr.nodeRuntime.BinDir()
}

func (jr *jobRunner) nodeRuntimePrompt() string {
	var b strings.Builder
	for _, notice := range jr.startNotices {
		b.WriteString(notice)
		b.WriteString(" ")
	}
	if jr.job.Kind == v1.JobKindBuild {
		b.WriteString(focusedTestsPrompt)
	}
	return b.String()
}

func (jr *jobRunner) publishStartNotices() {
	for _, notice := range jr.startNotices {
		jr.publishRunnerStatus(notice, "")
	}
}
