package daemon

import (
	"context"
	"time"

	"github.com/example/app-runner/internal/journal"
)

const previewReserveReadTimeout = 2 * time.Second

func (d *Daemon) previewHostReservedBytes() int64 {
	budget := int64(d.previewHostMemoryBudgetMB()) << 20
	if d.journal == nil {
		return budget
	}
	ctx, cancel := context.WithTimeout(context.Background(), previewReserveReadTimeout)
	defer cancel()
	hosts, err := d.journal.PreviewHostsInStates(ctx, previewHostOccupiedStates...)
	if err != nil {
		d.logger.Debug("read hosted previews for job admission; reserving the whole preview budget", "err", err)
		return budget
	}
	starting := d.previewHostStartingKeys()
	var reservedMB int64
	for _, host := range hosts {
		if host.RunState == journal.PreviewHostStopped {
			if _, isStarting := starting[host.IdempotencyKey]; !isStarting {
				continue
			}
		}
		reservedMB += int64(max(host.MemoryMB, 0))
	}
	return reservedMB << 20
}

func (d *Daemon) previewHostStartingKeys() map[string]struct{} {
	if keys := d.previewHostStartingSnapshot.Load(); keys != nil {
		return *keys
	}
	return nil
}

func (d *Daemon) publishPreviewHostStartingLocked() {
	keys := make(map[string]struct{}, len(d.previewHostStarts))
	for key := range d.previewHostStarts {
		keys[key] = struct{}{}
	}
	d.previewHostStartingSnapshot.Store(&keys)
}
