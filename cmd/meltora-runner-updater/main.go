// meltora-runner-updater is the root-owned, capability-poor update service.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/example/app-runner/internal/updater"
	"github.com/example/app-runner/internal/updaterconfig"
)

var version = "0.1.0"
var channel = ""
var getEUID = os.Geteuid
var serveCommand = serve
var loadConfigCommand = loadConfig
var lookupUserCommand = user.Lookup
var loadTrustCommand = updater.LoadTrustFile
var newCoordinatorCommand = updater.New
var activationListenerCommand = activationListener
var runUpdaterServer = productionRunServer

type fileConfig = updaterconfig.Config

const legacyUpdaterName = "our-runner-updater"

func main() { os.Exit(runEntry(os.Args, os.Stderr)) }

func runEntry(argv []string, warnings io.Writer) int {
	if len(argv) > 0 && filepath.Base(argv[0]) == legacyUpdaterName {
		fmt.Fprintf(warnings, "%s is now %s; the %s name will be removed in the next minor release\n", legacyUpdaterName, updater.UpdaterBinary, legacyUpdaterName)
	}
	if len(argv) == 0 {
		return run(nil)
	}
	return run(argv[1:])
}

func run(args []string) int {
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		fmt.Println(updater.UpdaterBinary, version)
		return 0
	}
	if len(args) != 3 || args[0] != "serve" || args[1] != "--config" || args[2] == "" {
		fmt.Fprintln(os.Stderr, "usage: meltora-runner-updater serve --config /etc/meltora-runner/updater.yaml")
		return 2
	}
	if getEUID() != 0 {
		fmt.Fprintln(os.Stderr, "error: updater must run as root")
		return 1
	}
	if err := serveCommand(args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func serve(configPath string) error {
	cfg, err := loadConfigCommand(configPath, true, channel)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return nil
	}
	runnerUser, err := lookupUserCommand(cfg.ExpectedRunnerUser)
	if err != nil {
		return fmt.Errorf("resolve runner user: %w", err)
	}
	uid, err := strconv.Atoi(runnerUser.Uid)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(runnerUser.Gid)
	if err != nil {
		return err
	}
	trust, err := loadTrustCommand(cfg.TrustFile, true)
	if err != nil {
		return fmt.Errorf("load update trust: %w", err)
	}
	clock := structClock{}
	catalog := &updater.VerifiedCatalog{ManifestURL: cfg.ManifestURL, AllowedOrigins: cfg.AllowedOrigins, Trust: trust, Clock: clock}
	artifacts := &updater.HTTPArtifactFetcher{AllowedOrigins: cfg.AllowedOrigins, MaxSize: cfg.MaxArchiveBytes}
	service := &updater.SystemdController{Timeout: cfg.ServiceTimeout.Duration}
	core, err := newCoordinatorCommand(updater.Config{Channel: cfg.Channel, RunnerVersion: version, UpdaterVersion: version, VersionsDir: updater.DefaultVersionsDir, StateDir: updater.DefaultStateDir, CurrentLink: updater.DefaultCurrentLink, PreviousLink: updater.DefaultPreviousLink, UpdaterCurrentLink: updater.DefaultUpdaterCurrentLink, RunnerService: updater.DefaultRunnerService, PrepareTimeout: cfg.PrepareTimeout.Duration, HealthTimeout: cfg.HealthTimeout.Duration, MaxArchiveBytes: cfg.MaxArchiveBytes, MaxFileBytes: cfg.MaxFileBytes, RetainVersions: cfg.RetainVersions, RequireRootOwnership: true}, updater.Dependencies{Catalog: catalog, Artifacts: artifacts, Service: service, Preflight: &updater.CommandPreflight{Timeout: cfg.PreflightTimeout.Duration, RunnerUID: uid, RunnerGID: gid}, Clock: clock})
	if err != nil {
		return err
	}
	ln, activated, err := activationListenerCommand(os.Getenv, os.Getpid(), func(fd uintptr, name string) *os.File { return os.NewFile(fd, name) })
	if err != nil {
		return err
	}
	if !activated {
		if err := os.MkdirAll(filepath.Dir(updater.DefaultSocketPath), 0o750); err != nil {
			return err
		}
		ln, err = updater.ListenUnix(updater.DefaultSocketPath, 0o660)
		if err != nil {
			return err
		}
		if err := os.Chown(updater.DefaultSocketPath, 0, gid); err != nil {
			return errors.Join(err, ln.Close())
		}
		defer os.Remove(updater.DefaultSocketPath)
	} else if ln.Addr().Network() != "unix" || ln.Addr().String() != updater.DefaultSocketPath {
		return errors.Join(fmt.Errorf("activated socket must be %s", updater.DefaultSocketPath), ln.Close())
	}
	defer func() { _ = ln.Close() }()
	return runUpdaterServer(core, ln, uid, service)
}
func productionRunServer(core *updater.Coordinator, ln net.Listener, uid int, service *updater.SystemdController) error {
	auth := &updater.RunnerAuthorizer{ExpectedUID: uid, MainPID: func(ctx context.Context) (int, error) { return service.MainPID(ctx, updater.DefaultRunnerService) }}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return (&updater.Server{Coordinator: core, Peers: updater.OSPeerProvider{}, Authorizer: auth, Report: func(event, message string) { slog.Error("updater operation failed", "event", event, "error", message) }}).Serve(ctx, ln)
}

type structClock struct{}

func (structClock) Now() time.Time { return time.Now() }

func loadConfig(path string, requireRoot bool, buildChannel string) (fileConfig, error) {
	return updaterconfig.Load(path, updaterconfig.LoadOptions{RequireRoot: requireRoot, BuildChannel: buildChannel})
}

func validateConfig(c fileConfig, buildChannel string) error {
	return updaterconfig.Validate(c, buildChannel)
}

func activationListener(getenv func(string) string, pid int, fileAt func(uintptr, string) *os.File) (net.Listener, bool, error) {
	pidText, fdsText := getenv("LISTEN_PID"), getenv("LISTEN_FDS")
	if pidText == "" && fdsText == "" {
		return nil, false, nil
	}
	if pidText == "" || fdsText == "" {
		return nil, false, fmt.Errorf("incomplete systemd socket activation environment")
	}
	listenPID, err := strconv.Atoi(pidText)
	if err != nil || listenPID != pid {
		return nil, false, fmt.Errorf("invalid LISTEN_PID")
	}
	fds, err := strconv.Atoi(fdsText)
	if err != nil || fds != 1 {
		return nil, false, fmt.Errorf("exactly one activated socket is required")
	}
	file := fileAt(3, "meltora-runner-updater.socket")
	if file == nil {
		return nil, false, fmt.Errorf("activated socket fd 3 is unavailable")
	}
	defer file.Close()
	listener, err := net.FileListener(file)
	if err != nil {
		return nil, false, fmt.Errorf("activated fd is not a listener: %w", err)
	}
	if _, ok := listener.(*net.UnixListener); !ok {
		return nil, false, errors.Join(fmt.Errorf("activated listener is not Unix"), listener.Close())
	}
	return listener, true, nil
}
