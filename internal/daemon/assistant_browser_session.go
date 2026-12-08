package daemon

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/assistantbrowser"
	"github.com/example/app-runner/internal/config"
)

type assistantBrowserSessions interface {
	Open(messageID string, op v1.AssistantBrowserSessionOpenOperation) error
	Reopen(messageID string, op v1.AssistantBrowserSessionOpenOperation)
	Close(sessionID string)
	Action(op v1.AssistantBrowserActionOperation) error
	Shutdown()
}

func assistantBrowserManagerConfig(cfg config.Config, tempRoot string, logger *slog.Logger, emit func(any)) assistantbrowser.Config {
	return assistantbrowser.Config{
		ChromiumPath:  cfg.AssistantBrowser.ChromiumPath,
		MaxSessions:   cfg.AssistantBrowser.MaxSessions,
		ProfileRoot:   filepath.Join(cfg.StateDir, assistantbrowser.ProfileRootName),
		TempRoot:      tempRoot,
		Emit:          emit,
		Logger:        logger,
		ExecuteAction: assistantbrowser.ExecuteAction,
	}
}

func newAssistantBrowserSessions(cfg config.Config, tempRoot string, logger *slog.Logger, emit func(any)) assistantBrowserSessions {
	if !cfg.AssistantBrowser.Enabled {
		return nil
	}
	mc := assistantBrowserManagerConfig(cfg, tempRoot, logger, emit)
	removed, err := assistantbrowser.SweepProfiles(mc.ProfileRoot, tempRoot)
	if err != nil {
		logger.Warn("assistant browser disabled: profile root is unsafe", "err", err)
		return nil
	}
	if removed > 0 {
		logger.Info("assistant browser removed leftover profiles", "count", removed)
	}
	return assistantbrowser.NewManager(mc)
}

func (d *Daemon) emitAssistantBrowserEvent(event any) {
	if err := d.sendEvent(context.Background(), event); err != nil {
		d.logger.Warn("assistant browser event was not queued", "err", err)
	}
}

func (d *Daemon) assistantBrowserAdmission() error {
	if d.Paused() {
		return rejectCommand(v1.CommandAckReasonRunnerPaused, nil)
	}
	d.jobMu.Lock()
	draining := d.updateDrain != nil
	d.jobMu.Unlock()
	if draining {
		return rejectCommand(v1.CommandAckReasonRunnerDraining, nil)
	}
	return nil
}

func (d *Daemon) executeAssistantBrowserCommand(messageID string, cmd v1.CommandPayload) error {
	if d.assistantBrowser == nil {
		return rejectCommand(v1.CommandAckReasonUnsupportedCommand, nil)
	}
	switch {
	case cmd.AssistantBrowserSessionClose != nil:
		d.assistantBrowser.Close(cmd.AssistantBrowserSessionClose.BrowserSessionID)
		return nil
	case cmd.AssistantBrowserSessionOpen != nil:
		if !d.assistantBrowserReady.Load() {
			return rejectCommand(v1.CommandAckReasonUnsupportedCommand, nil)
		}
		if err := d.assistantBrowserAdmission(); err != nil {
			return err
		}
		return assistantBrowserAck(d.assistantBrowser.Open(messageID, *cmd.AssistantBrowserSessionOpen))
	case cmd.AssistantBrowserAction != nil:
		if err := d.assistantBrowserAdmission(); err != nil {
			return err
		}
		return assistantBrowserAck(d.assistantBrowser.Action(*cmd.AssistantBrowserAction))
	}
	return rejectCommand(v1.CommandAckReasonInvalidCommand, nil)
}

func assistantBrowserAck(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, assistantbrowser.ErrSessionLimit), errors.Is(err, assistantbrowser.ErrSessionBusy):
		return rejectCommand(v1.CommandAckReasonRunnerBusy, nil)
	case errors.Is(err, assistantbrowser.ErrStopped):
		return rejectCommand(v1.CommandAckReasonRunnerDraining, nil)
	case errors.Is(err, assistantbrowser.ErrActionsUnsupported):
		return rejectCommand(v1.CommandAckReasonUnsupportedCommand, nil)
	}
	return rejectCommand(v1.CommandAckReasonInvalidCommand, nil)
}

func (d *Daemon) reopenAssistantBrowserSession(env v1.Envelope) {
	if d.assistantBrowser == nil {
		return
	}
	cmd, err := decodeCommandPayload(env.Payload)
	if err != nil || cmd.Command != v1.CmdAssistantBrowserSessionOpen || cmd.AssistantBrowserSessionOpen == nil {
		return
	}
	d.assistantBrowser.Reopen(env.ID, *cmd.AssistantBrowserSessionOpen)
}

func (d *Daemon) shutdownAssistantBrowser() {
	if d.assistantBrowser != nil {
		d.assistantBrowser.Shutdown()
	}
}
