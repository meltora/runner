package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/example/app-runner/internal/assistantbrowser"
)

func (d *Daemon) refreshAssistantBrowserReadiness(ctx context.Context) {
	if d.assistantBrowser == nil {
		d.assistantBrowserReady.Store(false)
		return
	}
	err := d.probeAssistantBrowser(ctx)
	d.assistantBrowserReady.Store(err == nil)
	if err != nil {
		d.logger.Warn("assistant browser probe failed; the browser is not offered to the app", "step", assistantBrowserProbeStep(err))
		return
	}
	d.logger.Info("assistant browser probe succeeded; the browser is offered to the app")
}

func (d *Daemon) probeAssistantBrowser(ctx context.Context) error {
	if d.assistantBrowserProbe != nil {
		return d.assistantBrowserProbe(ctx)
	}
	_, err := assistantbrowser.Probe(ctx, assistantbrowser.ProbeConfig{
		ChromiumPath: d.cfg.AssistantBrowser.ChromiumPath,
		ProfileRoot:  filepath.Join(d.cfg.StateDir, assistantbrowser.ProfileRootName),
		TempRoot:     os.TempDir(),
	})
	return err
}

func assistantBrowserProbeStep(err error) string {
	var probeErr *assistantbrowser.ProbeError
	if errors.As(err, &probeErr) {
		return probeErr.Step
	}
	return "unknown"
}
