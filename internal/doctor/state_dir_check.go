package doctor

import "github.com/example/app-runner/internal/config"

func checkLegacyStateDir(stateDir string) (Check, bool) {
	if stateDir == "" || !config.LegacyStateDirInUse(stateDir) {
		return Check{}, false
	}
	return Check{Name: "state-dir", Status: Warn, Detail: config.LegacyStateDirMessage(stateDir)}, true
}
