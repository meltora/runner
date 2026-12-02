package main

import (
	"fmt"
	"io"
	"path/filepath"
)

const (
	commandName       = "meltora-runner"
	legacyCommandName = "our-runner"
)

var commandsSpawnedInsideJobs = map[string]bool{
	"mcp-serve":             true,
	"hook-event":            true,
	"plan-command-guard":    true,
	"claude-login-exchange": true,
	"claude-login-refresh":  true,
	"claude-setup-token":    true,
}

func warnLegacyCommandName(invokedAs string, args []string, warnings io.Writer) {
	if filepath.Base(invokedAs) != legacyCommandName {
		return
	}
	if len(args) > 0 && commandsSpawnedInsideJobs[args[0]] {
		return
	}
	fmt.Fprintf(warnings, "%s is now %s; the %s name will be removed in the next minor release\n", legacyCommandName, commandName, legacyCommandName)
}

func runEntry(argv []string, warnings io.Writer) int {
	if len(argv) == 0 {
		return runCLI(nil)
	}
	warnLegacyCommandName(argv[0], argv[1:], warnings)
	return runCLI(argv[1:])
}
