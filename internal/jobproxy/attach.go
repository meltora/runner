package jobproxy

import (
	"context"
	"errors"
	"fmt"
)

func (m *Manager) Attach(ctx context.Context) (Endpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.RunnerID == "" || m.Engine == nil || m.EnsureImage == nil {
		return Endpoint{}, errors.New("provider proxy needs a runner ID, a container engine and a gateway image")
	}
	names := NamesFor(m.RunnerID)
	for _, network := range []struct {
		name, role string
		internal   bool
	}{{names.Internal, roleInternal, true}, {names.Edge, roleEdge, false}} {
		if err := m.requireNetwork(ctx, network.name, network.role, network.internal); err != nil {
			return Endpoint{}, err
		}
	}
	running, err := m.Engine.Running(ctx, names.Container)
	if err != nil {
		return Endpoint{}, fmt.Errorf("inspect the provider proxy: %w", err)
	}
	if !running {
		return Endpoint{}, errors.New("the provider proxy container is not running")
	}
	address, err := m.Engine.ContainerAddress(ctx, names.Container, names.Internal)
	if err != nil {
		return Endpoint{}, fmt.Errorf("read the provider proxy address: %w", err)
	}
	image, err := m.EnsureImage(ctx)
	if err != nil {
		return Endpoint{}, fmt.Errorf("prepare the provider proxy image: %w", err)
	}
	m.image = image
	m.endpoint = Endpoint{InternalNetwork: names.Internal, Container: names.Container, IP: address}
	return m.endpoint, nil
}

func (m *Manager) requireNetwork(ctx context.Context, name, role string, internal bool) error {
	existing, err := m.Engine.ListNetworks(ctx, networkLabels(m.RunnerID, role))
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
		if isInternal != internal {
			return fmt.Errorf("provider proxy network %s has the wrong internal setting", name)
		}
		return nil
	}
	return fmt.Errorf("provider proxy network %s does not exist", name)
}
