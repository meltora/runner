package isolation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const RunnerHelperBinary = loginExchangeHelperBinary

var errRunnerExecutableNotMountable = errors.New("the runner executable path cannot be mounted into a helper container")

func runningExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

func mountableExecutablePath(exe string) bool {
	return filepath.IsAbs(exe) && filepath.Clean(exe) == exe && !strings.ContainsAny(exe, ":,\x00\r\n")
}

func MountableRunnerExecutable(lookup func() (string, error)) (string, error) {
	if lookup == nil {
		lookup = runningExecutable
	}
	exe, err := lookup()
	if err != nil {
		return "", fmt.Errorf("find the runner executable: %w", err)
	}
	if !mountableExecutablePath(exe) {
		return "", errRunnerExecutableNotMountable
	}
	return exe, nil
}
