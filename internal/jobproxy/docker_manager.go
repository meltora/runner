package jobproxy

import (
	"context"
	"path/filepath"

	"github.com/example/app-runner/internal/previewhost"
)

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
