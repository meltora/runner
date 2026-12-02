package isolation

import (
	"errors"
	"strings"
	"testing"
)

func TestMountableRunnerExecutable(t *testing.T) {
	t.Parallel()
	for path, ok := range map[string]bool{
		"/usr/bin/meltora-runner":       true,
		"relative/meltora-runner":       false,
		"/usr/bin/../bin/meltora":       false,
		"/opt/a:b/meltora-runner":       false,
		"/opt/a,b/meltora-runner":       false,
		"/opt/line\nbreak/runner":       false,
		"/opt/carriage\rreturn/runner":  false,
		"/opt/nul\x00byte/meltora-ruin": false,
	} {
		got, err := MountableRunnerExecutable(func() (string, error) { return path, nil })
		if ok && (err != nil || got != path) {
			t.Fatalf("%q: %q, %v", path, got, err)
		}
		if !ok && (err == nil || got != "") {
			t.Fatalf("%q was accepted", path)
		}
	}
	if _, err := MountableRunnerExecutable(func() (string, error) { return "", errors.New("gone") }); err == nil || !strings.Contains(err.Error(), "find the runner executable") {
		t.Fatalf("err = %v", err)
	}
	if RunnerHelperBinary != "/opt/our-runner-helper/our-runner" {
		t.Fatalf("RunnerHelperBinary = %q", RunnerHelperBinary)
	}
}
