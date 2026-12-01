package main

import "github.com/example/app-runner/internal/agentpack/trustroot"

func checkRenamedEnvironment() error {
	_, err := trustroot.OverridePath()
	return err
}
