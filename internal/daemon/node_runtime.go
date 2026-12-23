package daemon

import (
	"context"
	"strings"
	"sync"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/isolation"
	"github.com/example/app-runner/internal/noderuntime"
)

const focusedTestsPrompt = "Run only the tests for the files you changed; the project's own CI runs the full tests. When the project has no CI, say plainly in your test results that the full tests were not run. "

type nodeImageCache struct {
	mu     sync.Mutex
	images map[string]noderuntime.Image
}

func (d *Daemon) jobNodeImage(ctx context.Context) noderuntime.Image {
	ref := d.cfg.JobImage
	if ref == "" {
		ref = isolation.DefaultJobImage
	}
	d.nodeImages.mu.Lock()
	cached, ok := d.nodeImages.images[ref]
	d.nodeImages.mu.Unlock()
	if ok {
		return cached
	}
	inspectCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	labels, err := isolation.ImageLabels(inspectCtx, ref)
	if err != nil {
		d.logger.Warn("job image labels could not be read; the image's own Node.js is used", "err", err)
		return noderuntime.Image{}
	}
	img := noderuntime.ImageFromLabels(labels)
	d.nodeImages.mu.Lock()
	if d.nodeImages.images == nil {
		d.nodeImages.images = map[string]noderuntime.Image{}
	}
	d.nodeImages.images[ref] = img
	d.nodeImages.mu.Unlock()
	return img
}

func (jr *jobRunner) resolveNodeRuntime(ctx context.Context, repoDir string) {
	if jr.d.cfg.Isolation != "docker" {
		return
	}
	img := jr.d.jobNodeImage(ctx)
	choice := noderuntime.Resolve(repoDir, img)
	jr.nodeRuntime = &choice
	var notices []string
	if message := choice.Message(); message != "" {
		notices = append(notices, message)
	}
	if warning := noderuntime.PackageManagerWarning(repoDir, img); warning != "" {
		notices = append(notices, warning)
	}
	jr.startNotices = notices
	jr.logger.Info("job Node.js version chosen",
		"requested", choice.Requested, "source", choice.Source, "used_major", choice.Major,
		"satisfied", choice.Satisfied, "unreadable", choice.Unreadable, "image_states_versions", img.StatesNode())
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
