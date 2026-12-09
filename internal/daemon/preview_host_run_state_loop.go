package daemon

import (
	"context"
	"time"
)

func (d *Daemon) startPreviewHostLoops(ctx context.Context) {
	if d.previewHostController == nil {
		return
	}
	startupDone := make(chan struct{})
	d.previewHostLoops.Add(2)
	go func() {
		defer d.previewHostLoops.Done()
		d.previewHostExpiryLoop(ctx, startupDone)
	}()
	go func() {
		defer d.previewHostLoops.Done()
		d.previewHostRunStateLoop(ctx, startupDone)
	}()
}

func (d *Daemon) previewHostRunStateLoop(ctx context.Context, startupDone <-chan struct{}) {
	select {
	case <-ctx.Done():
		return
	case <-startupDone:
	}
	tick := d.previewHostRunStateTick
	if tick == nil {
		ticker := time.NewTicker(previewHostRunStateInterval)
		defer ticker.Stop()
		tick = ticker.C
	}
	for {
		if err := d.reconcilePreviewHostRunStates(ctx); err != nil && ctx.Err() == nil {
			d.logger.Warn("reconcile hosted preview run state", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}
