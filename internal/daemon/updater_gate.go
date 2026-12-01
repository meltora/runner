package daemon

import (
	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/updaterconfig"
)

type updaterConfigSource struct {
	path         string
	requireRoot  bool
	buildChannel string
}

func (d *Daemon) updaterConfigSource() updaterConfigSource {
	if d.updaterConfig.path == "" {
		return updaterConfigSource{path: updaterconfig.DefaultPath, requireRoot: true, buildChannel: Channel}
	}
	return d.updaterConfig
}

func (d *Daemon) admitUpdate() error {
	source := d.updaterConfigSource()
	raw, _, err := updaterconfig.ReadRaw(source.path, source.requireRoot)
	if err != nil {
		d.logger.Warn("update rejected: updater configuration is not installed", "path", source.path, "err", err)
		return rejectCommand(v1.CommandAckReasonUpdaterNotInstalled, err)
	}
	cfg, err := updaterconfig.Parse(raw)
	if err != nil {
		d.logger.Warn("update rejected: updater configuration is invalid", "path", source.path, "err", err)
		return rejectCommand(v1.CommandAckReasonUpdaterConfigInvalid, err)
	}
	if !cfg.Enabled {
		d.logger.Info("update rejected: automatic updates are turned off", "path", source.path)
		return rejectCommand(v1.CommandAckReasonAutoUpdateDisabled, nil)
	}
	if err := updaterconfig.Validate(cfg, source.buildChannel); err != nil {
		d.logger.Warn("update rejected: updater configuration is invalid", "path", source.path, "err", err)
		return rejectCommand(v1.CommandAckReasonUpdaterConfigInvalid, err)
	}
	return nil
}
