package doctor

import (
	"context"
	"time"

	"github.com/example/app-runner/internal/jobnetwork"
	"github.com/example/app-runner/internal/jobproxy"
)

const jobNetworkProxyCheckTimeout = 2 * time.Minute

type jobProxyVerifier interface {
	Verify(ctx context.Context) error
}

var attachJobProxy = func(ctx context.Context, stateDir, runnerID, provider string) (jobProxyVerifier, error) {
	manager := jobproxy.NewDockerManager(stateDir, runnerID, provider)
	if _, err := manager.Attach(ctx); err != nil {
		return nil, err
	}
	return manager, nil
}

func checkJobNetwork(ctx context.Context, opts Options) Check {
	if opts.JobNetwork == jobnetwork.ModeProviderProxy {
		return checkJobNetworkProxy(ctx, opts)
	}
	return checkRestrictedNetwork(ctx, opts)
}

func checkJobNetworkProxy(ctx context.Context, opts Options) Check {
	c := Check{Name: "job-network-proxy", Status: Fail}
	if opts.Isolation != "docker" {
		c.Detail = "job_network provider_proxy needs docker isolation"
		return c
	}
	if opts.RunnerID == "" {
		c.Detail = "the runner is not enrolled, so it has no provider proxy yet"
		return c
	}
	ctx, cancel := context.WithTimeout(ctx, jobNetworkProxyCheckTimeout)
	defer cancel()
	proxy, err := attachJobProxy(ctx, opts.StateDir, opts.RunnerID, opts.Provider)
	if err == nil {
		err = proxy.Verify(ctx)
	}
	if err != nil {
		c.Detail = jobproxy.NotWorkingDetail(err.Error())
		return c
	}
	c.Status, c.Detail = OK, jobnetwork.ReachabilitySummary(opts.Provider)
	return c
}
