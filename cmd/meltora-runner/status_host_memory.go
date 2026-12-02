package main

import (
	"runtime"

	"github.com/example/app-runner/internal/hostcapacity"
)

func hostMemoryStatus(stateDir string) []string {
	source, err := hostcapacity.ReadRecordedMemorySource(stateDir)
	if err != nil {
		return nil
	}
	if problem := hostcapacity.MemorySourceProblem(source, runtime.GOOS); problem != "" {
		return []string{"host memory: " + problem}
	}
	return nil
}
