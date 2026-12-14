package doctor

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const runnerServiceUnit = "meltora-runner.service"

var browserSandboxNamespaces = []string{"user", "pid", "net"}

func systemRunnerServiceNamespaces() (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "show", "--property=LoadState,RestrictNamespaces", runnerServiceUnit).Output() // #nosec G204 -- fixed systemctl program, fixed unit name and properties, no shell
	if err != nil {
		return "", false
	}
	var loadState, namespaces string
	for _, line := range strings.Split(string(out), "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch key {
		case "LoadState":
			loadState = value
		case "RestrictNamespaces":
			namespaces = value
		}
	}
	return namespaces, loadState == "loaded"
}

func runnerServiceAllowsBrowserSandbox(namespaces string) bool {
	switch namespaces {
	case "no":
		return true
	case "yes":
		return false
	}
	allowed := strings.Fields(namespaces)
	for _, required := range browserSandboxNamespaces {
		if !slices.Contains(allowed, required) {
			return false
		}
	}
	return true
}
