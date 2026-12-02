package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/example/app-runner/internal/config"
	"github.com/example/app-runner/internal/jobnetwork"
	"github.com/example/app-runner/internal/jobproxy"
)

const jobProxyStartTimeout = 3 * time.Minute

type jobProxy interface {
	Healthy(ctx context.Context) error
	Verify(ctx context.Context) error
	Endpoint() jobproxy.Endpoint
	Shutdown(ctx context.Context) error
}

const jobProxyStopTimeout = 30 * time.Second

func (d *Daemon) stopJobProxy() {
	if d.jobProxy == nil {
		return
	}
	d.jobNetworkVerified.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), jobProxyStopTimeout)
	defer cancel()
	if err := d.jobProxy.Shutdown(ctx); err != nil && d.logger != nil {
		d.logger.Warn("could not remove the provider proxy", "err", err)
	}
}

var startJobProxy = func(ctx context.Context, cfg config.Config, runnerID string) (jobProxy, error) {
	manager := jobproxy.NewDockerManager(cfg.StateDir, runnerID, cfg.Provider)
	if _, err := manager.Ensure(ctx); err != nil {
		return nil, err
	}
	return manager, nil
}

func setUpJobProxy(ctx context.Context, cfg config.Config, runnerID string, logger *slog.Logger) (jobProxy, bool, error) {
	if cfg.Isolation != "docker" || cfg.JobNetwork != jobnetwork.ModeProviderProxy {
		return nil, false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, jobProxyStartTimeout)
	defer cancel()
	proxy, err := startJobProxy(ctx, cfg, runnerID)
	if err != nil {
		return nil, false, fmt.Errorf("start the provider proxy: %w", err)
	}
	if err := proxy.Verify(ctx); err != nil {
		logger.Warn("the provider proxy check failed; jobs may not reach the provider", "err", err)
		return proxy, false, nil
	}
	return proxy, true, nil
}

type agentJobNetwork struct {
	None     bool
	Name     string
	ProxyURL string
}

func (d *Daemon) agentJobNetwork(ctx context.Context) (agentJobNetwork, error) {
	switch d.cfg.JobNetwork {
	case jobnetwork.ModeNone:
		return agentJobNetwork{None: true}, nil
	case jobnetwork.ModeProviderProxy:
		endpoint, err := d.providerProxyEndpoint(ctx)
		if err != nil {
			return agentJobNetwork{}, err
		}
		return agentJobNetwork{Name: endpoint.InternalNetwork, ProxyURL: endpoint.ProxyURL()}, nil
	default:
		return agentJobNetwork{Name: d.cfg.JobNetworkName}, nil
	}
}

func (d *Daemon) providerProxyEndpoint(ctx context.Context) (jobproxy.Endpoint, error) {
	if d.jobProxy == nil {
		d.jobNetworkVerified.Store(false)
		return jobproxy.Endpoint{}, errors.New(jobproxy.DeadProxyJobFailure)
	}
	if err := d.jobProxy.Healthy(ctx); err != nil {
		d.jobNetworkVerified.Store(false)
		if d.logger != nil {
			d.logger.Error("the provider proxy is not healthy", "err", err)
		}
		return jobproxy.Endpoint{}, errors.New(jobproxy.DeadProxyJobFailure)
	}
	return d.jobProxy.Endpoint(), nil
}
