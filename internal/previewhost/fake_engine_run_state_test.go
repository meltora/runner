package previewhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
)

func fakeContainerID(name string) string {
	digest := sha256.Sum256([]byte(name))
	return hex.EncodeToString(digest[:])
}

func (engine *fakeEngine) InspectContainer(ctx context.Context, name string) (ContainerState, error) {
	if err := ctx.Err(); err != nil {
		return ContainerState{}, err
	}
	engine.mu.Lock()
	engine.record("inspect " + name)
	hook := engine.inspectFn
	engine.mu.Unlock()
	if hook != nil {
		if err := hook(ctx, name); err != nil {
			return ContainerState{}, err
		}
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if engine.inspectErr != nil {
		return ContainerState{}, engine.inspectErr
	}
	if err := engine.inspectErrs[name]; err != nil {
		return ContainerState{}, err
	}
	spec, exists := engine.containers[name]
	if !exists {
		return ContainerState{}, ErrContainerMissing
	}
	return ContainerState{ID: fakeContainerID(name), Labels: maps.Clone(spec.Labels), Running: !engine.stopped[name]}, nil
}

func (engine *fakeEngine) StopContainer(ctx context.Context, id string) error {
	return engine.changeRunState(ctx, "stop", id, true)
}

func (engine *fakeEngine) StartContainer(ctx context.Context, id string) error {
	return engine.changeRunState(ctx, "start", id, false)
}

func (engine *fakeEngine) changeRunState(ctx context.Context, verb, id string, stopped bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	engine.mu.Lock()
	name := engine.containerNameByID(id)
	event := verb + " " + name
	engine.record(event)
	hook := engine.runStateFn
	engine.mu.Unlock()
	if hook != nil {
		if err := hook(ctx, event); err != nil {
			return err
		}
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if _, exists := engine.containers[name]; !exists {
		return ErrContainerMissing
	}
	engine.stopped[name] = stopped
	return nil
}

func (engine *fakeEngine) containerNameByID(id string) string {
	for name := range engine.containers {
		if fakeContainerID(name) == id {
			return name
		}
	}
	return "unknown-" + id
}
