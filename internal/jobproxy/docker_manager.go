package jobproxy

import (
	"context"
	"path/filepath"

	"github.com/example/app-runner/internal/previewhost"
)

func NewInstallDockerManager(stateDir, runnerID, attemptID string, hosts []string) *Manager {
	manager := NewDockerManager(stateDir, runnerID, "")
	manager.AllowHosts = append([]string{}, hosts...)
	manager.Names = InstallNamesFor(runnerID, attemptID)
	return manager
}

func NewDockerManager(stateDir, runnerID, provider string) *Manager {
	engine := previewhost.DockerCLI{TempDir: filepath.Join(stateDir, "job-proxy-tmp")}
	return &Manager{
		Engine: engine, RunnerID: runnerID, Provider: provider,
		EnsureImage: func(ctx context.Context) (string, error) {
			executable, err := previewhost.SelfExecutable()
			if err != nil {
				return "", err
			}
			return previewhost.EnsureGatewayImage(ctx, engine, executable)
		},
	}
}
