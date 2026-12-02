package doctor

import (
	"errors"
	"io/fs"

	"github.com/example/app-runner/internal/hostcapacity"
)

func hostMemoryCheck(stateDir string, probe func() (hostcapacity.Memory, error), goos string) Check {
	subject := "the running runner"
	source, err := hostcapacity.ReadRecordedMemorySource(stateDir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return Check{Name: "host-memory", Status: Warn, Detail: "the recorded host memory source could not be read safely: " + err.Error()}
		}
		subject = "this command"
		memory, _ := probe()
		source = memory.Source
	}
	if problem := hostcapacity.MemorySourceProblem(source, goos); problem != "" {
		return Check{Name: "host-memory", Status: Warn, Detail: subject + ": " + problem}
	}
	return Check{Name: "host-memory", Status: OK, Detail: subject + " reads memory from /proc/meminfo"}
}
