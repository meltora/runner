package daemon

import "context"

type previewHostStart struct {
	cancel    context.CancelFunc
	settled   chan struct{}
	cancelled bool
}

func (d *Daemon) registerPreviewHostStartLocked(idempotencyKey string, cancel context.CancelFunc) *previewHostStart {
	if d.previewHostStarts == nil {
		d.previewHostStarts = make(map[string]*previewHostStart)
	}
	start := &previewHostStart{cancel: cancel, settled: make(chan struct{})}
	d.previewHostStarts[idempotencyKey] = start
	d.publishPreviewHostStartingLocked()
	return start
}

func (d *Daemon) releasePreviewHostStartLocked(idempotencyKey string, start *previewHostStart) bool {
	if d.previewHostStarts[idempotencyKey] == start {
		delete(d.previewHostStarts, idempotencyKey)
		d.publishPreviewHostStartingLocked()
	}
	return start.cancelled
}

func (d *Daemon) cancelPreviewHostStartLocked(idempotencyKey string) *previewHostStart {
	start, starting := d.previewHostStarts[idempotencyKey]
	if !starting {
		return nil
	}
	start.cancelled = true
	start.cancel()
	return start
}

func (d *Daemon) previewHostStartingLocked(idempotencyKey string) bool {
	start, starting := d.previewHostStarts[idempotencyKey]
	return starting && !start.cancelled
}

func (d *Daemon) awaitPreviewHostStart(ctx context.Context, idempotencyKey string) error {
	d.previewHostMu.Lock()
	start := d.previewHostStarts[idempotencyKey]
	d.previewHostMu.Unlock()
	if start == nil {
		return nil
	}
	select {
	case <-start.settled:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
