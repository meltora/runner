package hostcapacity

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/example/app-runner/internal/safeio"
)

const MemorySourceFileName = "host-memory-source"

const maxMemorySourceRecordBytes = 64

const memoryFixHint = "fix: reinstall the service unit with install.sh, or remove ProcSubset=pid from /etc/systemd/system/meltora-runner.service, then run systemctl daemon-reload and systemctl restart meltora-runner"

func validMemorySource(source MemorySource) bool {
	return source == MemoryFromMeminfo || source == MemoryFromSysinfo || source == MemoryUnreadable
}

func RecordMemorySource(stateDir string, source MemorySource) error {
	if !validMemorySource(source) {
		return fmt.Errorf("memory source %q is unknown", source)
	}
	return safeio.AtomicWriteFile(stateDir, MemorySourceFileName, []byte(string(source)+"\n"), 0o600)
}

func ReadRecordedMemorySource(stateDir string) (MemorySource, error) {
	raw, err := safeio.ReadRegularFile(filepath.Join(stateDir, MemorySourceFileName), maxMemorySourceRecordBytes, 0o077)
	if err != nil {
		return "", err
	}
	source := MemorySource(strings.TrimSpace(string(raw)))
	if !validMemorySource(source) {
		return "", fmt.Errorf("%s holds an unknown memory source", MemorySourceFileName)
	}
	return source, nil
}

func MemorySourceProblem(source MemorySource, goos string) string {
	switch {
	case source == MemoryFromSysinfo:
		return "memory read via fallback (sysinfo); /proc/meminfo is hidden, ProcSubset=pid in the service unit?; " + memoryFixHint
	case source == MemoryUnreadable && goos == "linux":
		return "memory unreadable; the runner admits one job at a time; /proc/meminfo is hidden and sysinfo failed; " + memoryFixHint
	case source == MemoryUnreadable:
		return "memory unreadable; the runner admits one job at a time; live memory admission needs Linux"
	}
	return ""
}
