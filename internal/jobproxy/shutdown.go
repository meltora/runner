package jobproxy

import (
	"context"
	"errors"
	"fmt"

	"github.com/example/app-runner/internal/previewhost"
)

func (m *Manager) Shutdown(ctx context.Context) error {
	if m.RunnerID == "" || m.Engine == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.endpoint = Endpoint{}
	names := NamesFor(m.RunnerID)
	if err := m.Engine.Remove(ctx, previewhost.Objects{Containers: []string{names.Container, names.Probe}}); err != nil {
		return fmt.Errorf("remove the provider proxy: %w", err)
	}
	var errs []error
	for _, network := range []string{names.Internal, names.Edge} {
		if err := m.Engine.RemoveNetwork(ctx, network); err != nil {
			errs = append(errs, fmt.Errorf("remove provider proxy network %s: %w", network, err))
		}
	}
	return errors.Join(errs...)
}
