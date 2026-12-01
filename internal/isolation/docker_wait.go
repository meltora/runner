package isolation

import (
	"context"
	"time"
)

const DockerStartupWindow = 60 * time.Second

const (
	dockerWaitFirstDelay = 500 * time.Millisecond
	dockerWaitMaxDelay   = 8 * time.Second
)

type DockerWaiter struct {
	Probe   func(context.Context) DockerInfo
	Now     func() time.Time
	Sleep   func(context.Context, time.Duration) error
	OnRetry func(time.Duration)
}

func WaitForDocker(ctx context.Context, onRetry func(time.Duration)) DockerInfo {
	return DockerWaiter{OnRetry: onRetry}.Wait(ctx)
}

func (w DockerWaiter) Wait(ctx context.Context) DockerInfo {
	probe, now, sleep := w.Probe, w.Now, w.Sleep
	if probe == nil {
		probe = ProbeDocker
	}
	if now == nil {
		now = time.Now
	}
	if sleep == nil {
		sleep = sleepContext
	}
	deadline := now().Add(DockerStartupWindow)
	delay := dockerWaitFirstDelay
	for {
		info := probe(ctx)
		if info.Available || ctx.Err() != nil {
			return info
		}
		remaining := deadline.Sub(now())
		if remaining <= 0 {
			return info
		}
		delay = min(delay, remaining)
		if w.OnRetry != nil {
			w.OnRetry(delay)
		}
		if sleep(ctx, delay) != nil {
			return info
		}
		delay = min(delay*2, dockerWaitMaxDelay)
	}
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
