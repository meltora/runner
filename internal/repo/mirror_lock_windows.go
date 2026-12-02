//go:build windows

package repo

import "context"

func (m *Manager) lockMirror(ctx context.Context, mirror string) (func(), error) {
	return func() {}, nil
}
