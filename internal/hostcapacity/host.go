package hostcapacity

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const maxControlFileBytes = 64 << 10

type Host struct {
	MemTotalBytes     int64
	MemAvailableBytes int64
	CPUs              int
	MemorySource      MemorySource
}

type Reader struct {
	ProcRoot   string
	CgroupRoot string
	NumCPU     func() int
	Sysinfo    func() (SysinfoMemory, error)
}

func SystemReader() Reader {
	return Reader{ProcRoot: "/proc", CgroupRoot: "/sys/fs/cgroup", NumCPU: runtime.NumCPU, Sysinfo: readSystemSysinfo}
}

func (r Reader) ReadHost() (Host, error) {
	memory, _ := r.ReadMemory()
	host := Host{MemTotalBytes: memory.TotalBytes, MemAvailableBytes: memory.AvailableBytes, CPUs: r.numCPU(), MemorySource: memory.Source}
	dir, err := r.processCgroupDir("self")
	if err != nil {
		return host, nil
	}
	if limit, ok := readLimit(filepath.Join(dir, "memory.max")); ok {
		if current, err := readInt(filepath.Join(dir, "memory.current")); err == nil {
			host.MemAvailableBytes = min(host.MemAvailableBytes, max(0, limit-current))
		}
	}
	if quota, ok := readCPUQuota(filepath.Join(dir, "cpu.max")); ok {
		host.CPUs = max(1, min(host.CPUs, quota))
	}
	return host, nil
}

func (r Reader) numCPU() int {
	if r.NumCPU == nil {
		return max(1, runtime.NumCPU())
	}
	return max(1, r.NumCPU())
}

func (r Reader) readMeminfo() (int64, int64, error) {
	raw, err := readControlFile(filepath.Join(r.ProcRoot, "meminfo"))
	if err != nil {
		return 0, 0, fmt.Errorf("read meminfo: %w", err)
	}
	values := map[string]int64{}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		key, rest, ok := strings.Cut(scanner.Text(), ":")
		if !ok || (key != "MemTotal" && key != "MemAvailable") {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) != 2 || fields[1] != "kB" {
			return 0, 0, fmt.Errorf("meminfo %s is malformed", key)
		}
		kib, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || kib < 0 || kib > (1<<53)/1024 {
			return 0, 0, fmt.Errorf("meminfo %s is malformed", key)
		}
		values[key] = kib * 1024
	}
	total, haveTotal := values["MemTotal"]
	available, haveAvailable := values["MemAvailable"]
	if !haveTotal || !haveAvailable {
		return 0, 0, errors.New("meminfo has no MemTotal or MemAvailable")
	}
	return total, available, nil
}

func (r Reader) processCgroupDir(process string) (string, error) {
	raw, err := readControlFile(filepath.Join(r.ProcRoot, process, "cgroup"))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		path, ok := strings.CutPrefix(line, "0::")
		if !ok {
			continue
		}
		if !strings.HasPrefix(path, "/") {
			return "", errors.New("cgroup path is not absolute")
		}
		cleaned := filepath.Clean(path)
		if cleaned != path && cleaned+"/" != path {
			return "", errors.New("cgroup path is not clean")
		}
		return filepath.Join(r.CgroupRoot, cleaned), nil
	}
	return "", errors.New("process is not in a cgroup v2 hierarchy")
}

func readControlFile(path string) ([]byte, error) {
	file, err := os.Open(path) // #nosec G304 -- callers join the fixed proc or cgroup root with names they build and check
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxControlFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxControlFileBytes {
		return nil, fmt.Errorf("%s is too large", filepath.Base(path))
	}
	return raw, nil
}

func readInt(path string) (int64, error) {
	raw, err := readControlFile(path)
	if err != nil {
		return 0, err
	}
	value, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("%s is malformed", filepath.Base(path))
	}
	return value, nil
}

func readLimit(path string) (int64, bool) {
	raw, err := readControlFile(path)
	if err != nil || strings.TrimSpace(string(raw)) == "max" {
		return 0, false
	}
	value, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	return value, err == nil && value >= 0
}

func readCPUQuota(path string) (int, bool) {
	raw, err := readControlFile(path)
	if err != nil {
		return 0, false
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 2 || fields[0] == "max" {
		return 0, false
	}
	quota, quotaErr := strconv.ParseInt(fields[0], 10, 64)
	period, periodErr := strconv.ParseInt(fields[1], 10, 64)
	if quotaErr != nil || periodErr != nil || quota <= 0 || period <= 0 {
		return 0, false
	}
	return int(min(quota/period, 1<<20)), true
}
