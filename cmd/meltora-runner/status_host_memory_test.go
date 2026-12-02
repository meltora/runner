package main

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/hostcapacity"
)

func TestStatusShowsAHostMemoryLineOnlyWhenTheRunnerCannotReadMeminfo(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the ProcSubset hint is linux only")
	}
	cases := []struct {
		recorded hostcapacity.MemorySource
		want     []string
	}{
		{hostcapacity.MemoryFromSysinfo, []string{"memory read via fallback (sysinfo); /proc/meminfo is hidden, ProcSubset=pid in the service unit?", "install.sh", "remove ProcSubset=pid"}},
		{hostcapacity.MemoryUnreadable, []string{"memory unreadable; the runner admits one job at a time", "install.sh", "remove ProcSubset=pid"}},
	}
	for _, tc := range cases {
		t.Run(string(tc.recorded), func(t *testing.T) {
			stateDir := t.TempDir()
			if err := hostcapacity.RecordMemorySource(stateDir, tc.recorded); err != nil {
				t.Fatal(err)
			}
			lines, err := statusReport(stateDir, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			index := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "host memory: ") })
			if index < 0 {
				t.Fatalf("lines = %q", lines)
			}
			for _, want := range tc.want {
				if !strings.Contains(lines[index], want) {
					t.Fatalf("line %q lacks %q", lines[index], want)
				}
			}
		})
	}
	for name, write := range map[string]func(string) error{
		"meminfo":   func(dir string) error { return hostcapacity.RecordMemorySource(dir, hostcapacity.MemoryFromMeminfo) },
		"no record": func(string) error { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			stateDir := t.TempDir()
			if err := write(stateDir); err != nil {
				t.Fatal(err)
			}
			lines, err := statusReport(stateDir, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(line, "host memory") }) {
				t.Fatalf("lines = %q", lines)
			}
		})
	}
}
