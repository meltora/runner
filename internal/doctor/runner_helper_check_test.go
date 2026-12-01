package doctor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/isolation"
)

func withDoctorRunnerHelper(t *testing.T, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "our-runner")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	original := runnerHelperExecutable
	runnerHelperExecutable = func() (string, error) { return path, nil }
	t.Cleanup(func() { runnerHelperExecutable = original })
	return path
}

func TestRunnerHelperCheckFailsWhenTheJobUserCannotRunTheHelper(t *testing.T) {
	docker := Options{Isolation: "docker", JobImage: "registry/job@sha256:test", StateDir: t.TempDir()}
	identity := isolation.UserMapping{Mode: isolation.UserMappingIdentity, ContainerUID: 1000, ContainerGID: 1000, HostUID: 1000, HostGID: 1000}
	for name, test := range map[string]struct {
		mode       os.FileMode
		opts       Options
		mapping    isolation.UserMapping
		mappingErr error
		status     Status
		detail     string
	}{
		"installed 0755":      {0o755, docker, testRootlessMapping, nil, OK, "the job user can run the runner helper"},
		"scratch 0700":        {0o700, docker, testRootlessMapping, nil, Fail, "cannot be run by the job user"},
		"group only 0750":     {0o750, docker, testRootlessMapping, nil, Fail, "chmod 0755"},
		"not executable 0644": {0o644, docker, testRootlessMapping, nil, Fail, "cannot be run by the job user"},
		"identity mapping":    {0o700, docker, identity, nil, Skip, "rootless"},
		"mapping failed":      {0o755, docker, isolation.UserMapping{}, errors.New("no map"), Fail, "job user mapping: no map"},
		"direct isolation":    {0o700, Options{Isolation: "direct", JobImage: "x", StateDir: docker.StateDir}, isolation.UserMapping{}, nil, Warn, "direct isolation"},
		"not configured":      {0o700, Options{}, isolation.UserMapping{}, nil, Warn, "doctor --config"},
	} {
		t.Run(name, func(t *testing.T) {
			path := withDoctorRunnerHelper(t, test.mode)
			c := checkRunnerHelper(test.opts, test.mapping, test.mappingErr)
			if c.Name != "job-runner-helper" || c.Status != test.status || !strings.Contains(c.Detail, test.detail) {
				t.Fatalf("check = %+v", c)
			}
			if test.status == Fail && test.mappingErr == nil && !strings.Contains(c.Detail, path) {
				t.Fatalf("detail does not name the helper: %s", c.Detail)
			}
		})
	}
}
