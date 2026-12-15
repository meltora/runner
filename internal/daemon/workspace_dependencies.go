package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/jobproxy"
	"github.com/example/app-runner/internal/safeio"
)

const (
	workspaceInstallTimeout       = 15 * time.Minute
	workspaceInstallProxyTimeout  = 3 * time.Minute
	workspaceInstallOutputLimit   = 64 << 10
	workspaceInstallMessageLimit  = 2 << 10
	workspaceLockfileByteLimit    = 64 << 20
	workspacePackageJSONByteLimit = 1 << 20
	workspaceStoreSuffix          = ".pnpm-store"
	pnpmLockfileName              = "pnpm-lock.yaml"
)

type workspaceInstallProxy interface {
	Ensure(ctx context.Context) (jobproxy.Endpoint, error)
	Shutdown(ctx context.Context) error
}

var startWorkspaceInstallProxy = func(stateDir, runnerID, attemptID string, hosts []string) workspaceInstallProxy {
	return jobproxy.NewInstallDockerManager(stateDir, runnerID, attemptID, hosts)
}

type workspaceInstallTarget struct {
	dir   string
	hosts []string
}

func (jr *jobRunner) installWorkspaceDependencies(ctx context.Context, workDir string) {
	if jr.d.cfg.Isolation != "docker" || jr.job.Kind != v1.JobKindBuild {
		return
	}
	targets, hosts := jr.workspaceInstallTargets(append([]string{workDir}, jr.secondaryRepositoryDirs()...))
	if len(targets) == 0 {
		return
	}
	jr.publishProgress(ctx, "provisioning", "installing dependencies", "")
	proxy := startWorkspaceInstallProxy(jr.d.cfg.StateDir, jr.d.runnerID, jr.job.AttemptID, hosts)
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), jobProxyStopTimeout)
		defer cancel()
		if err := proxy.Shutdown(shutdownCtx); err != nil {
			jr.logger.Warn("could not remove the dependency install proxy", "err", err)
		}
	}()
	proxyCtx, cancel := context.WithTimeout(ctx, workspaceInstallProxyTimeout)
	endpoint, err := proxy.Ensure(proxyCtx)
	cancel()
	if err != nil {
		jr.logger.Warn("dependency install proxy did not start; the agent starts without installed dependencies", "err", err)
		return
	}
	store := trustedResultsRoot(jr.d.cfg.StateDir, jr.workDir) + workspaceStoreSuffix
	defer func() {
		if err := removeRunnerTree(store); err != nil {
			jr.logger.Warn("could not remove the dependency install store", "err", err)
		}
	}()
	for _, target := range targets {
		jr.installWorkspaceTarget(ctx, target, endpoint, store)
	}
}

func (jr *jobRunner) workspaceInstallTargets(dirs []string) ([]workspaceInstallTarget, []string) {
	targets := []workspaceInstallTarget{}
	hosts := []string{}
	for _, dir := range dirs {
		target, ok, err := readWorkspaceInstallTarget(dir)
		if err != nil {
			jr.logger.Warn("dependencies are not installed for this repository", "directory", filepath.Base(dir), "reason", err.Error())
			continue
		}
		if !ok {
			continue
		}
		targets = append(targets, target)
		for _, host := range target.hosts {
			if !slices.Contains(hosts, host) {
				hosts = append(hosts, host)
			}
		}
	}
	if len(hosts) > pnpmMaxRegistryHosts {
		jr.logger.Warn("dependencies are not installed: the repositories need too many registry hosts", "hosts", len(hosts))
		return nil, nil
	}
	slices.Sort(hosts)
	return targets, hosts
}

func readWorkspaceInstallTarget(dir string) (workspaceInstallTarget, bool, error) {
	lockfile, err := safeio.ReadRegularFile(filepath.Join(dir, pnpmLockfileName), workspaceLockfileByteLimit, 0)
	if errors.Is(err, os.ErrNotExist) {
		return workspaceInstallTarget{}, false, nil
	}
	if err != nil {
		return workspaceInstallTarget{}, false, fmt.Errorf("%s could not be read safely", pnpmLockfileName)
	}
	manifest, err := safeio.ReadRegularFile(filepath.Join(dir, "package.json"), workspacePackageJSONByteLimit, 0)
	if err != nil {
		return workspaceInstallTarget{}, false, errors.New("package.json could not be read safely")
	}
	var parsed struct {
		PackageManager *string `json:"packageManager"`
	}
	if err := json.Unmarshal(manifest, &parsed); err != nil {
		return workspaceInstallTarget{}, false, errors.New("package.json is not valid JSON")
	}
	if parsed.PackageManager != nil && !pnpmPackageManager.MatchString(*parsed.PackageManager) {
		return workspaceInstallTarget{}, false, errors.New("package.json packageManager is not a pinned pnpm version")
	}
	if _, err := os.Lstat(filepath.Join(dir, "node_modules")); err == nil {
		return workspaceInstallTarget{}, false, errors.New("node_modules already exists in the checkout")
	}
	hosts, err := pnpmRegistryHosts(lockfile)
	if err != nil {
		return workspaceInstallTarget{}, false, err
	}
	if len(hosts) == 0 {
		return workspaceInstallTarget{}, false, nil
	}
	return workspaceInstallTarget{dir: dir, hosts: hosts}, true, nil
}

func pnpmInstallArgs(store string) []string {
	return []string{
		"install", "--frozen-lockfile", "--ignore-scripts", "--ignore-pnpmfile",
		"--reporter=append-only", "--package-import-method=copy", "--store-dir", filepath.Join(store, "store"),
		"--config.manage-package-manager-versions=false",
	}
}

func (jr *jobRunner) installWorkspaceTarget(ctx context.Context, target workspaceInstallTarget, endpoint jobproxy.Endpoint, store string) {
	if err := prepareNPMCache(store, 0); err != nil {
		jr.logger.Warn("could not prepare the dependency install store", "err", err)
		return
	}
	installCtx, cancel := context.WithTimeout(ctx, workspaceInstallTimeout)
	defer cancel()
	started := time.Now()
	out, _, err := jr.runWorkspaceTask(installCtx, workspaceTask{
		purpose: "workspace-install-" + filepath.Base(target.dir), ownershipPurpose: "install",
		root: jr.workDir, dir: target.dir, command: "pnpm", args: pnpmInstallArgs(store),
		configuredNetwork: true, outputLimit: workspaceInstallOutputLimit, npmCache: store,
		networkName: endpoint.InternalNetwork, proxyURL: endpoint.ProxyURL(),
	})
	duration := time.Since(started).Round(time.Second)
	if err != nil {
		jr.logger.Warn("dependency install failed; the agent starts without installed dependencies",
			"directory", filepath.Base(target.dir), "duration", duration, "err", err, "output", jr.workspaceInstallTail(out, store))
		return
	}
	jr.logger.Info("dependencies installed", "directory", filepath.Base(target.dir), "duration", duration, "registries", strings.Join(target.hosts, ","))
	if err := jr.refreshWorkspaceFingerprint(ctx, target.dir); err != nil {
		jr.logger.Warn("could not record the workspace after the dependency install", "directory", filepath.Base(target.dir), "err", err)
	}
}

func (jr *jobRunner) workspaceInstallTail(out, store string) string {
	cleaned := strings.ReplaceAll(out, jr.workDir, checkWorkspacePlaceholder)
	cleaned = strings.ReplaceAll(cleaned, store, npmCachePlaceholder)
	cleaned = redactCheckOutput(cleaned)
	if len(cleaned) > workspaceInstallMessageLimit {
		cleaned = cleaned[len(cleaned)-workspaceInstallMessageLimit:]
	}
	return cleaned
}
