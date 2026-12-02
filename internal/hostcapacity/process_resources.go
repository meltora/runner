package hostcapacity

import (
	"bufio"
	"bytes"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

type ProcessResources struct {
	MemoryCurrentBytes int64
	MemoryPeakBytes    int64
	PeakFromKernel     bool
	CPUUsageMicros     int64
}

func (r Reader) ReadProcessResources(pid int) (ProcessResources, error) {
	if pid <= 0 {
		return ProcessResources{}, errors.New("process id must be positive")
	}
	dir, err := r.processCgroupDir(strconv.Itoa(pid))
	if err != nil {
		return ProcessResources{}, err
	}
	current, err := readInt(filepath.Join(dir, "memory.current"))
	if err != nil {
		return ProcessResources{}, err
	}
	usage := ProcessResources{MemoryCurrentBytes: current, MemoryPeakBytes: current}
	if peak, err := readInt(filepath.Join(dir, "memory.peak")); err == nil {
		usage.MemoryPeakBytes = max(peak, current)
		usage.PeakFromKernel = true
	}
	if cpu, err := readCPUUsage(filepath.Join(dir, "cpu.stat")); err == nil {
		usage.CPUUsageMicros = cpu
	}
	return usage, nil
}

func readCPUUsage(path string) (int64, error) {
	raw, err := readControlFile(path)
	if err != nil {
		return 0, err
	}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && fields[0] == "usage_usec" {
			value, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil || value < 0 {
				return 0, errors.New("cpu.stat usage_usec is malformed")
			}
			return value, nil
		}
	}
	return 0, errors.New("cpu.stat has no usage_usec")
}

type PeakTracker struct {
	mu      sync.Mutex
	samples int
	result  ProcessResources
}

func (t *PeakTracker) Observe(sample ProcessResources) {
	t.mu.Lock()
	defer t.mu.Unlock()
	peak := max(t.result.MemoryPeakBytes, sample.MemoryPeakBytes, sample.MemoryCurrentBytes)
	fromKernel := t.result.PeakFromKernel || sample.PeakFromKernel
	t.result = ProcessResources{
		MemoryCurrentBytes: sample.MemoryCurrentBytes,
		MemoryPeakBytes:    peak,
		PeakFromKernel:     fromKernel,
		CPUUsageMicros:     max(t.result.CPUUsageMicros, sample.CPUUsageMicros),
	}
	t.samples++
}

func (t *PeakTracker) Result() (ProcessResources, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.result, t.samples > 0
}
