package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/example/app-runner/internal/daemon"
	"github.com/example/app-runner/internal/updateipc"
	"github.com/example/app-runner/internal/updaterconfig"
)

const (
	updaterServiceUnit   = "meltora-runner-updater.service"
	autoUpdateUsage      = "usage: meltora-runner auto-update status|on|off"
	autoUpdateNoInstall  = "automatic updates need the Linux system service install; upgrade by rerunning the installer"
	autoUpdateSystemctl  = "/usr/bin/systemctl"
	autoUpdateCallBudget = 2 * time.Minute
)

type autoUpdateHost struct {
	ConfigPath   string
	TrustPath    string
	BuildChannel string
	Geteuid      func() int
	Systemctl    func(context.Context, ...string) error
	Inspect      func(context.Context) (updateipc.Response, error)
	Now          func() time.Time
	Stdout       io.Writer
	RootOwned    func(os.FileInfo) bool
}

func cmdAutoUpdate(args []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), autoUpdateCallBudget)
	defer cancel()
	return runAutoUpdate(ctx, systemAutoUpdateHost(), args)
}

func systemAutoUpdateHost() autoUpdateHost {
	return autoUpdateHost{
		ConfigPath:   updaterconfig.DefaultPath,
		TrustPath:    updaterconfig.TrustFile,
		BuildChannel: daemon.Channel,
		Geteuid:      os.Geteuid,
		Systemctl:    systemctlCommand,
		Inspect:      inspectUpdater,
		Now:          time.Now,
		Stdout:       os.Stdout,
		RootOwned:    updaterconfig.RootOwned,
	}
}

func systemctlCommand(ctx context.Context, args ...string) error {
	full := append([]string{"--no-ask-password", "--no-pager"}, args...)
	// #nosec G204 -- fixed systemctl path; arguments are constant verbs and the fixed updater unit.
	command := exec.CommandContext(ctx, autoUpdateSystemctl, full...)
	command.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	return command.Run()
}

func inspectUpdater(ctx context.Context) (updateipc.Response, error) {
	client := updateipc.NewClient(updateipc.DefaultSocketPath)
	client.ExpectedServerUID = 0
	return client.Inspect(ctx, autoUpdateRequestID())
}

func autoUpdateRequestID() string {
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return "auto-update-cli"
	}
	return "auto-update-" + hex.EncodeToString(raw)
}

func runAutoUpdate(ctx context.Context, host autoUpdateHost, args []string) error {
	if len(args) != 1 || (args[0] != "status" && args[0] != "on" && args[0] != "off") {
		return &commandExitError{code: 2, message: autoUpdateUsage}
	}
	if _, err := os.Lstat(host.ConfigPath); errors.Is(err, fs.ErrNotExist) {
		return &commandExitError{code: 1, message: autoUpdateNoInstall}
	}
	if args[0] != "status" && host.Geteuid() != 0 {
		return &commandExitError{code: 1, message: fmt.Sprintf("auto-update %s changes %s; run with sudo", args[0], host.ConfigPath)}
	}
	raw, info, err := updaterconfig.ReadRaw(host.ConfigPath, false)
	if errors.Is(err, fs.ErrPermission) {
		return &commandExitError{code: 1, message: fmt.Sprintf("cannot read %s; run with sudo", host.ConfigPath)}
	}
	if err != nil {
		return &commandExitError{code: 1, message: fmt.Sprintf("cannot read %s: %v", host.ConfigPath, err)}
	}
	cfg, err := updaterconfig.Parse(raw)
	if err != nil {
		return &commandExitError{code: 1, message: fmt.Sprintf("%s is invalid: %v", host.ConfigPath, err)}
	}
	switch args[0] {
	case "on":
		return turnAutoUpdateOn(ctx, host, raw, info, cfg)
	case "off":
		return turnAutoUpdateOff(ctx, host, raw, info, cfg)
	default:
		writeAutoUpdateStatus(ctx, host, cfg)
		return nil
	}
}

func turnAutoUpdateOn(ctx context.Context, host autoUpdateHost, raw []byte, info os.FileInfo, cfg updaterconfig.Config) error {
	if cfg.Enabled {
		fmt.Fprintln(host.Stdout, "automatic updates are already on")
		return nil
	}
	if host.RootOwned == nil || !host.RootOwned(info) {
		return &commandExitError{code: 1, message: fmt.Sprintf("cannot turn automatic updates on: %s must be owned by root; rerun the installer", host.ConfigPath)}
	}
	updated, _, err := updaterconfig.SetEnabled(raw, true)
	if err != nil {
		return &commandExitError{code: 1, message: fmt.Sprintf("cannot turn automatic updates on: %v", err)}
	}
	next, err := updaterconfig.Parse(updated)
	if err == nil {
		err = updaterconfig.Validate(next, host.BuildChannel)
	}
	if err != nil {
		return &commandExitError{code: 1, message: fmt.Sprintf("cannot turn automatic updates on: %v", err)}
	}
	if _, err := updaterconfig.CheckTrustFile(host.TrustPath, host.Now().UTC()); err != nil {
		return &commandExitError{code: 1, message: fmt.Sprintf("cannot turn automatic updates on: %s: %v", host.TrustPath, err)}
	}
	if err := replaceConfigAtomically(host.ConfigPath, updated, info); err != nil {
		return &commandExitError{code: 1, message: fmt.Sprintf("cannot turn automatic updates on: %v", err)}
	}
	if err := host.Systemctl(ctx, "restart", updaterServiceUnit); err != nil {
		return &commandExitError{code: 1, message: fmt.Sprintf("automatic updates are on in %s, but systemctl could not restart the updater: %v", host.ConfigPath, err)}
	}
	fmt.Fprintf(host.Stdout, "automatic updates turned on (%s)\n", next.Channel)
	return nil
}

func turnAutoUpdateOff(ctx context.Context, host autoUpdateHost, raw []byte, info os.FileInfo, cfg updaterconfig.Config) error {
	if !cfg.Enabled {
		fmt.Fprintln(host.Stdout, "automatic updates are already off")
		return nil
	}
	response, err := host.Inspect(ctx)
	switch {
	case err == nil && response.Phase != "" && response.Phase != "idle":
		return &commandExitError{code: 1, message: fmt.Sprintf("an update is in progress (phase %s); try again when it finishes", response.Phase)}
	case err != nil && host.Systemctl(ctx, "is-active", "--quiet", updaterServiceUnit) == nil:
		return &commandExitError{code: 1, message: "the updater is busy and did not answer; try again when it finishes"}
	}
	updated, _, err := updaterconfig.SetEnabled(raw, false)
	if err != nil {
		return &commandExitError{code: 1, message: fmt.Sprintf("cannot turn automatic updates off: %v", err)}
	}
	if err := replaceConfigAtomically(host.ConfigPath, updated, info); err != nil {
		return &commandExitError{code: 1, message: fmt.Sprintf("cannot turn automatic updates off: %v", err)}
	}
	if err := host.Systemctl(ctx, "stop", updaterServiceUnit); err != nil {
		return &commandExitError{code: 1, message: fmt.Sprintf("automatic updates are off in %s, but systemctl could not stop the updater: %v", host.ConfigPath, err)}
	}
	fmt.Fprintln(host.Stdout, "automatic updates turned off; turn on again with: sudo meltora-runner auto-update on")
	return nil
}

func writeAutoUpdateStatus(ctx context.Context, host autoUpdateHost, cfg updaterconfig.Config) {
	state := "off"
	if cfg.Enabled {
		state = "on"
	}
	fmt.Fprintln(host.Stdout, "automatic updates:", state)
	channel := cfg.Channel
	if channel == "" {
		channel = host.BuildChannel
	}
	if channel != "" {
		fmt.Fprintln(host.Stdout, "channel:", channel)
	}
	if cfg.ManifestURL != "" {
		fmt.Fprintln(host.Stdout, "manifest:", cfg.ManifestURL)
	}
	if !cfg.Enabled {
		return
	}
	response, err := host.Inspect(ctx)
	if err != nil || !response.OK {
		fmt.Fprintln(host.Stdout, "updater: not answering")
		return
	}
	line := "updater: " + response.Phase
	if response.Version != "" {
		line += ", installed version " + response.Version
	}
	fmt.Fprintln(host.Stdout, line)
	if response.FailedReleaseID == "" && response.FailedVersion == "" {
		return
	}
	failed := "last failed release:"
	if response.FailedVersion != "" {
		failed += " v" + response.FailedVersion
	}
	if response.FailedReleaseID != "" {
		failed += " (" + response.FailedReleaseID + ")"
	}
	if response.FailedAt != "" {
		failed += " at " + response.FailedAt
	}
	if response.FailedReason != "" {
		failed += ": " + response.FailedReason
	}
	fmt.Fprintln(host.Stdout, failed)
}

func replaceConfigAtomically(path string, content []byte, info os.FileInfo) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tempPath)
		}
	}()
	if err := writeSyncedConfig(temp, content, info); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	committed = true
	// #nosec G304 -- dir is the parent of the fixed updater config path.
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func writeSyncedConfig(temp *os.File, content []byte, info os.FileInfo) error {
	if err := temp.Chmod(info.Mode().Perm()); err != nil {
		_ = temp.Close()
		return err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		if err := temp.Chown(int(st.Uid), int(st.Gid)); err != nil {
			_ = temp.Close()
			return err
		}
	}
	if _, err := temp.Write(content); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	return temp.Close()
}
