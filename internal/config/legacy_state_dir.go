package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

const (
	StateDirName       = "meltora-runner"
	LegacyStateDirName = "our-runner"
)

type StateDirChoice struct {
	Path      string
	Preferred string
	Legacy    bool
}

func ResolveDefaultStateDir(userConfigDir func() (string, error)) StateDirChoice {
	base, err := userConfigDir()
	if err != nil {
		path := filepath.Join(os.TempDir(), StateDirName)
		return StateDirChoice{Path: path, Preferred: path}
	}
	preferred := filepath.Join(base, StateDirName)
	if _, err := os.Lstat(preferred); err == nil {
		return StateDirChoice{Path: preferred, Preferred: preferred}
	}
	legacy := filepath.Join(base, LegacyStateDirName)
	if info, err := os.Lstat(legacy); err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		return StateDirChoice{Path: legacy, Preferred: preferred, Legacy: true}
	}
	return StateDirChoice{Path: preferred, Preferred: preferred}
}

func defaultStateDir() string {
	return ResolveDefaultStateDir(os.UserConfigDir).Path
}

func LegacyStateDirInUse(stateDir string) bool {
	choice := ResolveDefaultStateDir(os.UserConfigDir)
	return choice.Legacy && filepath.Clean(stateDir) == choice.Path
}

func LegacyStateDirMessage(stateDir string) string {
	choice := ResolveDefaultStateDir(os.UserConfigDir)
	return fmt.Sprintf("using legacy state directory %s; stop the runner and rename it to %s", stateDir, choice.Preferred)
}

var legacyStateDirWarning = struct {
	mu     sync.Mutex
	output io.Writer
	warned bool
}{output: os.Stderr}

func WarnIfLegacyDefaultStateDir(stateDir string) {
	if !LegacyStateDirInUse(stateDir) {
		return
	}
	legacyStateDirWarning.mu.Lock()
	defer legacyStateDirWarning.mu.Unlock()
	if legacyStateDirWarning.warned {
		return
	}
	legacyStateDirWarning.warned = true
	fmt.Fprintln(legacyStateDirWarning.output, LegacyStateDirMessage(stateDir))
}
