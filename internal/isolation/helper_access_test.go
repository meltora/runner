package isolation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeHelper(t *testing.T, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "meltora-runner")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestJobUserCanExecuteFollowsTheOwnerGroupOtherClass(t *testing.T) {
	ownerMapping := UserMapping{Mode: UserMappingRootless, ContainerUID: JobUserID, ContainerGID: JobGroupID, HostUID: os.Getuid(), HostGID: 110000}
	groupMapping := UserMapping{Mode: UserMappingRootless, ContainerUID: JobUserID, ContainerGID: JobGroupID, HostUID: 110000, HostGID: os.Getgid()}
	for name, test := range map[string]struct {
		mode    os.FileMode
		mapping UserMapping
		ok      bool
	}{
		"installed 0755":              {0o755, testRootlessMapping, true},
		"others execute only 0711":    {0o711, testRootlessMapping, true},
		"owner only 0700":             {0o700, testRootlessMapping, false},
		"owner and group 0750":        {0o750, testRootlessMapping, false},
		"others read only 0744":       {0o744, testRootlessMapping, false},
		"no execute 0644":             {0o644, testRootlessMapping, false},
		"job user owns 0700":          {0o700, ownerMapping, true},
		"job user owns without x":     {0o077, ownerMapping, false},
		"job group 0750":              {0o750, groupMapping, true},
		"job group without group x":   {0o705, groupMapping, false},
		"setuid bit does not matter":  {os.ModeSetuid | 0o755, testRootlessMapping, true},
		"sticky owner only 0700 fail": {os.ModeSticky | 0o700, testRootlessMapping, false},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeHelper(t, test.mode)
			err := JobUserCanExecute(path, test.mapping)
			if test.ok && err != nil {
				t.Fatalf("err = %v", err)
			}
			if !test.ok {
				if err == nil {
					t.Fatal("the job user was allowed to run a helper it cannot execute")
				}
				for _, want := range []string{path, "cannot be run by the job user", "chmod 0755"} {
					if !strings.Contains(err.Error(), want) {
						t.Fatalf("err = %v, want %q", err, want)
					}
				}
			}
		})
	}
}

func TestJobUserCanExecuteRefusesAMissingOrNonRegularHelper(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"missing":   filepath.Join(dir, "absent"),
		"directory": dir,
	} {
		t.Run(name, func(t *testing.T) {
			if err := JobUserCanExecute(path, testRootlessMapping); err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestVerifyHelperExecutableChecksTheMountedRunnerExecutable(t *testing.T) {
	blocked := writeHelper(t, 0o700)
	o := DockerOwnership{Mapping: testRootlessMapping, Executable: func() (string, error) { return blocked, nil }}
	if err := o.VerifyHelperExecutable(); err == nil || !strings.Contains(err.Error(), blocked) {
		t.Fatalf("err = %v", err)
	}
	allowed := writeHelper(t, 0o755)
	o.Executable = func() (string, error) { return allowed, nil }
	if err := o.VerifyHelperExecutable(); err != nil {
		t.Fatal(err)
	}
	o.Executable = func() (string, error) { return "relative/meltora-runner", nil }
	if err := o.VerifyHelperExecutable(); err == nil || !strings.Contains(err.Error(), "cannot be mounted") {
		t.Fatalf("err = %v", err)
	}
}
