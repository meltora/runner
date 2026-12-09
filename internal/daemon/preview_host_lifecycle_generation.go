package daemon

func (d *Daemon) bumpPreviewHostLifecycleGenerationLocked(idempotencyKey string) {
	if d.previewHostLifecycleGenerations == nil {
		d.previewHostLifecycleGenerations = make(map[string]uint64)
	}
	d.previewHostLifecycleSeq++
	d.previewHostLifecycleGenerations[idempotencyKey] = d.previewHostLifecycleSeq
}

func (d *Daemon) previewHostLifecycleGenerationLocked(idempotencyKey string) uint64 {
	return d.previewHostLifecycleGenerations[idempotencyKey]
}
