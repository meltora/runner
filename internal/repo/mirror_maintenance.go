package repo

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	mirrorLooseObjectLimit = 6700
	mirrorPackLimit        = 50
)

var noAutoMaintenanceGitOptions = []string{
	"-c", "gc.auto=0",
	"-c", "maintenance.auto=false",
}

func (m *Manager) maintainLockedMirror(ctx context.Context, mirror string) {
	if !m.mirrorNeedsGC(ctx, mirror) {
		return
	}
	_, _ = m.runGitProcess(ctx, mirror, false, true, "gc", "--quiet")
}

func (m *Manager) mirrorNeedsGC(ctx context.Context, mirror string) bool {
	out, err := m.runGitWithProtocols(ctx, mirror, false, "count-objects", "-v")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		count, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			continue
		}
		switch strings.TrimSpace(key) {
		case "count":
			if count > mirrorLooseObjectLimit {
				return true
			}
		case "packs":
			if count > mirrorPackLimit {
				return true
			}
		}
	}
	return false
}

func (m *Manager) cloneFromLockedMirror(ctx context.Context, dest string, args ...string) error {
	_, err := m.runGitWithProtocols(ctx, "", true, args...)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if removeErr := os.RemoveAll(dest); removeErr != nil {
		return err
	}
	if _, retryErr := m.runGitWithProtocols(ctx, "", true, args...); retryErr != nil {
		return fmt.Errorf("clone from repository mirror failed twice: %w; first attempt: %v", retryErr, err)
	}
	return nil
}
