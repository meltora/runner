package capability

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/example/app-runner/internal/hostcapacity"
)

var hostMemoryReader = hostcapacity.SystemReader

func TotalMemory() uint64 {
	return totalMemory()
}

func totalMemory() uint64 {
	if runtime.GOOS == "darwin" {
		return darwinTotalMemory()
	}
	memory, err := hostMemoryReader().ReadMemory()
	if err != nil || memory.TotalBytes <= 0 {
		return 0
	}
	return uint64(memory.TotalBytes)
}

func darwinTotalMemory() uint64 {
	out, err := exec.Command("sysctl", "-n", "hw.memsize").Output()
	if err != nil {
		return 0
	}
	var mem uint64
	if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%d", &mem); err != nil {
		return 0
	}
	return mem
}
