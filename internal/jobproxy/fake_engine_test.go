package jobproxy

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/netip"
	"sync"

	"github.com/example/app-runner/internal/previewhost"
)

type fakeNetwork struct {
	spec    previewhost.NetworkSpec
	subnets []netip.Prefix
}

type fakeEngine struct {
	mu          sync.Mutex
	networks    map[string]fakeNetwork
	running     map[string]bool
	addresses   map[string]netip.Addr
	images      map[string]bool
	started     []previewhost.ContainerSpec
	probes      []previewhost.ContainerSpec
	connected   []string
	removed     []previewhost.Objects
	removedNets []string
	probeErr    error
	startErr    error
	nextSubnet  int
}

func newFakeEngine() *fakeEngine {
	return &fakeEngine{
		networks: map[string]fakeNetwork{}, running: map[string]bool{}, addresses: map[string]netip.Addr{}, images: map[string]bool{},
	}
}

func (f *fakeEngine) ImagePresent(_ context.Context, image string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.images[image], nil
}

func (f *fakeEngine) ImportImage(_ context.Context, tag string, tar io.Reader, _ []string) error {
	if _, err := io.Copy(io.Discard, tar); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.images[tag] = true
	return nil
}

func (f *fakeEngine) CreateNetwork(_ context.Context, spec previewhost.NetworkSpec) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.networks[spec.Name]; exists {
		return errors.New("network already exists")
	}
	f.nextSubnet++
	subnet := netip.PrefixFrom(netip.AddrFrom4([4]byte{10, 9, byte(f.nextSubnet), 0}), 24)
	f.networks[spec.Name] = fakeNetwork{spec: spec, subnets: []netip.Prefix{subnet}}
	return nil
}

func (f *fakeEngine) ListNetworks(_ context.Context, labels map[string]string) ([]previewhost.NetworkSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []previewhost.NetworkSummary
	for name, network := range f.networks {
		match := true
		for key, value := range labels {
			if network.spec.Labels[key] != value {
				match = false
			}
		}
		if match {
			found = append(found, previewhost.NetworkSummary{Name: name, Labels: maps.Clone(network.spec.Labels)})
		}
	}
	return found, nil
}

func (f *fakeEngine) NetworkInternal(_ context.Context, name string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	network, ok := f.networks[name]
	if !ok {
		return false, errors.New("no such network")
	}
	return network.spec.Internal, nil
}

func (f *fakeEngine) NetworkSubnets(_ context.Context, name string) ([]netip.Prefix, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	network, ok := f.networks[name]
	if !ok {
		return nil, errors.New("no such network")
	}
	return network.subnets, nil
}

func (f *fakeEngine) RemoveNetwork(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.networks, name)
	f.removedNets = append(f.removedNets, name)
	return nil
}

func (f *fakeEngine) RunDetached(_ context.Context, spec previewhost.ContainerSpec) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return f.startErr
	}
	f.started = append(f.started, spec)
	f.running[spec.Name] = true
	return nil
}

func (f *fakeEngine) RunOnce(_ context.Context, spec previewhost.ContainerSpec) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.probes = append(f.probes, spec)
	if f.probeErr != nil {
		return "probe output", f.probeErr
	}
	return "ok", nil
}

func (f *fakeEngine) ConnectNetwork(_ context.Context, network, container, alias string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connected = append(f.connected, network+" "+container+" "+alias)
	subnet := f.networks[network].subnets[0]
	f.addresses[container+"@"+network] = subnet.Addr().Next().Next()
	return nil
}

func (f *fakeEngine) Running(_ context.Context, container string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running[container], nil
}

func (f *fakeEngine) ContainerAddress(_ context.Context, container, network string) (netip.Addr, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	address, ok := f.addresses[container+"@"+network]
	if !ok {
		return netip.Addr{}, errors.New("no address")
	}
	return address, nil
}

func (f *fakeEngine) Remove(_ context.Context, objects previewhost.Objects) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, objects)
	for _, name := range objects.Containers {
		delete(f.running, name)
	}
	return nil
}

func (f *fakeEngine) stop(container string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running[container] = false
}
