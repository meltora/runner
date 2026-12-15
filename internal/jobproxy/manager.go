package jobproxy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"

	"github.com/example/app-runner/internal/jobnetwork"
	"github.com/example/app-runner/internal/previewhost"
)

const (
	probeBlockedHost   = "registry.npmjs.org"
	probeOutputLimit   = 300
	probeSubcommand    = "job-proxy-probe"
	disableIPv6Option  = "com.docker.network.enable_ipv6"
	proxyListenAddress = ":3128"
)

type Endpoint struct {
	InternalNetwork string
	Container       string
	IP              netip.Addr
}

func (e Endpoint) Address() string {
	return net.JoinHostPort(e.IP.String(), strconv.Itoa(previewhost.GatewayEgressPort))
}

func (e Endpoint) ProxyURL() string {
	return "http://" + e.Address()
}

type Manager struct {
	Engine      Engine
	RunnerID    string
	Provider    string
	EnsureImage func(ctx context.Context) (string, error)
	AllowHosts  []string
	Names       Names

	mu       sync.Mutex
	image    string
	endpoint Endpoint
}

func (m *Manager) Ensure(ctx context.Context) (Endpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hosts := m.allowHosts()
	if len(hosts) == 0 {
		return Endpoint{}, fmt.Errorf("provider %s has no provider proxy allowlist", m.Provider)
	}
	if m.RunnerID == "" || m.Engine == nil || m.EnsureImage == nil {
		return Endpoint{}, errors.New("provider proxy needs a runner ID, a container engine and a gateway image")
	}
	names := m.names()
	if err := m.Engine.Remove(ctx, previewhost.Objects{Containers: []string{names.Container, names.Probe}}); err != nil {
		return Endpoint{}, fmt.Errorf("remove the old provider proxy: %w", err)
	}
	if err := m.ensureNetwork(ctx, names.Internal, roleInternal, true); err != nil {
		return Endpoint{}, err
	}
	if err := m.ensureNetwork(ctx, names.Edge, roleEdge, false); err != nil {
		return Endpoint{}, err
	}
	subnets, err := m.Engine.NetworkSubnets(ctx, names.Internal)
	if err != nil {
		return Endpoint{}, fmt.Errorf("read the provider proxy job network subnet: %w", err)
	}
	if len(subnets) == 0 {
		return Endpoint{}, errors.New("the provider proxy job network has no subnet")
	}
	image, err := m.EnsureImage(ctx)
	if err != nil {
		return Endpoint{}, fmt.Errorf("prepare the provider proxy image: %w", err)
	}
	if err := m.Engine.RunDetached(ctx, m.proxySpec(names, image, hosts, subnets)); err != nil {
		return Endpoint{}, fmt.Errorf("start the provider proxy: %w", err)
	}
	if err := m.Engine.ConnectNetwork(ctx, names.Internal, names.Container, ProxyAlias); err != nil {
		return Endpoint{}, fmt.Errorf("attach the provider proxy to the job network: %w", err)
	}
	address, err := m.Engine.ContainerAddress(ctx, names.Container, names.Internal)
	if err != nil {
		return Endpoint{}, fmt.Errorf("read the provider proxy address: %w", err)
	}
	m.image = image
	m.endpoint = Endpoint{InternalNetwork: names.Internal, Container: names.Container, IP: address}
	return m.endpoint, nil
}

func (m *Manager) allowHosts() []string {
	if m.AllowHosts != nil {
		return m.AllowHosts
	}
	return jobnetwork.ProviderHosts(m.Provider)
}

func (m *Manager) names() Names {
	if m.Names.Container != "" {
		return m.Names
	}
	return NamesFor(m.RunnerID)
}

func (m *Manager) ensureNetwork(ctx context.Context, name, role string, internal bool) error {
	labels := networkLabels(m.RunnerID, role)
	existing, err := m.Engine.ListNetworks(ctx, labels)
	if err != nil {
		return fmt.Errorf("list provider proxy networks: %w", err)
	}
	for _, network := range existing {
		if network.Name != name {
			continue
		}
		isInternal, err := m.Engine.NetworkInternal(ctx, name)
		if err != nil {
			return fmt.Errorf("inspect provider proxy network %s: %w", name, err)
		}
		if isInternal == internal {
			return nil
		}
		if err := m.Engine.RemoveNetwork(ctx, name); err != nil {
			return fmt.Errorf("replace provider proxy network %s: %w", name, err)
		}
	}
	spec := previewhost.NetworkSpec{Name: name, Labels: labels, Internal: internal, Options: map[string]string{disableIPv6Option: "false"}}
	if err := m.Engine.CreateNetwork(ctx, spec); err != nil {
		return fmt.Errorf("create provider proxy network %s: %w", name, err)
	}
	return nil
}

func (m *Manager) proxySpec(names Names, image string, hosts []string, subnets []netip.Prefix) previewhost.ContainerSpec {
	command := []string{"--egress-listen", proxyListenAddress, "--connect-only"}
	for _, host := range hosts {
		command = append(command, "--allow", host)
	}
	for _, subnet := range subnets {
		command = append(command, "--egress-source", subnet.Masked().String())
	}
	return previewhost.ContainerSpec{
		Name: names.Container, Image: image, Network: names.Edge, Labels: containerLabels(m.RunnerID),
		User: previewhost.GatewayUser, ReadOnly: true, MemoryMB: previewhost.GatewayMemoryMB, CPUs: previewhost.GatewayCPUs,
		PidsLimit: previewhost.GatewayPidsLimit, Command: command,
		Env: map[string]string{"GOMEMLIMIT": previewhost.GatewayMemoryLimit},
	}
}

func (m *Manager) Healthy(ctx context.Context) error {
	m.mu.Lock()
	endpoint := m.endpoint
	m.mu.Unlock()
	if endpoint.Container == "" {
		return errors.New("the provider proxy was never started")
	}
	running, err := m.Engine.Running(ctx, endpoint.Container)
	if err != nil {
		return fmt.Errorf("inspect the provider proxy: %w", err)
	}
	if !running {
		return errors.New("the provider proxy container is not running")
	}
	address, err := m.Engine.ContainerAddress(ctx, endpoint.Container, endpoint.InternalNetwork)
	if err != nil {
		return fmt.Errorf("read the provider proxy address: %w", err)
	}
	if address != endpoint.IP {
		return errors.New("the provider proxy address changed since the runner started")
	}
	return nil
}

func (m *Manager) Endpoint() Endpoint {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.endpoint
}

func (m *Manager) Verify(ctx context.Context) error {
	if err := m.Healthy(ctx); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	names := NamesFor(m.RunnerID)
	spec := previewhost.ContainerSpec{
		Name: names.Probe, Image: m.image, Network: m.endpoint.InternalNetwork, Labels: containerLabels(m.RunnerID),
		User: previewhost.GatewayUser, ReadOnly: true, MemoryMB: previewhost.GatewayMemoryMB, CPUs: previewhost.GatewayCPUs,
		PidsLimit: previewhost.GatewayPidsLimit, Entrypoint: previewhost.GatewayEntrypoint,
		Command: []string{
			probeSubcommand, "--proxy", m.endpoint.Address(),
			"--allowed", jobnetwork.ProviderAPIHost(m.Provider), "--blocked", probeBlockedHost,
		},
		Env: map[string]string{"GOMEMLIMIT": previewhost.GatewayMemoryLimit},
	}
	output, err := m.Engine.RunOnce(ctx, spec)
	if err != nil {
		return fmt.Errorf("provider proxy check failed: %w: %s", err, boundedOutput(output))
	}
	return nil
}

func boundedOutput(output string) string {
	output = strings.TrimSpace(output)
	if len(output) > probeOutputLimit {
		output = output[len(output)-probeOutputLimit:]
	}
	return output
}
