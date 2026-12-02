package isolation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

const (
	JobImagePullTimeout    = 30 * time.Minute
	jobImageInspectTimeout = 30 * time.Second
)

type JobImagePuller struct {
	Run      func(context.Context, []string) error
	Progress func(string)
	Timeout  time.Duration
}

func EnsureJobImage(ctx context.Context, image string, progress func(string)) (bool, error) {
	return JobImagePuller{Progress: progress}.Ensure(ctx, image)
}

func (p JobImagePuller) Ensure(ctx context.Context, image string) (bool, error) {
	if err := validateContainerImage(image); err != nil {
		return false, err
	}
	run := p.Run
	if run == nil {
		run = runDockerImageCommand
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = JobImagePullTimeout
	}
	report := p.Progress
	if report == nil {
		report = func(string) {}
	}
	inspectCtx, cancelInspect := context.WithTimeout(ctx, jobImageInspectTimeout)
	inspectErr := run(inspectCtx, []string{"image", "inspect", "--format", "{{.Id}}", "--", image})
	cancelInspect()
	if inspectErr == nil {
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	report(fmt.Sprintf("pulling the job image %s; it is not on this host yet, and a first pull can take several minutes (at most %s)", image, timeout))
	started := time.Now()
	pullCtx, cancelPull := context.WithTimeout(ctx, timeout)
	defer cancelPull()
	if err := run(pullCtx, []string{"pull", "--quiet", "--", image}); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return false, fmt.Errorf("pull the job image %s: stopped before it finished (layers already downloaded are kept): %w", image, ctxErr)
		}
		if errors.Is(pullCtx.Err(), context.DeadlineExceeded) {
			return false, fmt.Errorf("pull the job image %s: the pull did not finish within %s; check the registry connection, then try again (layers already downloaded are kept): %w", image, timeout, err)
		}
		return false, fmt.Errorf("pull the job image %s: %w", image, err)
	}
	report(fmt.Sprintf("pulled the job image %s in %s", image, time.Since(started).Round(time.Second)))
	return true, nil
}

func runDockerImageCommand(ctx context.Context, args []string) error {
	// #nosec G204 -- executable is Docker, subcommands and flags are fixed, and the image is a validated argv item after "--".
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Env = dockerEnvironment()
	cmd.Stdout = io.Discard
	var stderr cappedProbeBuffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return fmt.Errorf("%w: %s", err, detail)
		}
		return err
	}
	return nil
}
