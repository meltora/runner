package hostcapacity

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordedMemorySourceRoundTrips(t *testing.T) {
	stateDir := t.TempDir()
	if _, err := ReadRecordedMemorySource(stateDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing record err = %v", err)
	}
	for _, source := range []MemorySource{MemoryFromSysinfo, MemoryUnreadable, MemoryFromMeminfo} {
		if err := RecordMemorySource(stateDir, source); err != nil {
			t.Fatal(err)
		}
		got, err := ReadRecordedMemorySource(stateDir)
		if err != nil || got != source {
			t.Fatalf("recorded %q, read %q, err %v", source, got, err)
		}
	}
	info, err := os.Stat(filepath.Join(stateDir, MemorySourceFileName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("record mode = %v, err = %v", info, err)
	}
}

func TestRecordedMemorySourceRefusesUnknownValues(t *testing.T) {
	stateDir := t.TempDir()
	if err := RecordMemorySource(stateDir, "swap"); err == nil {
		t.Fatal("an unknown source must not be recorded")
	}
	if err := RecordMemorySource(stateDir, ""); err == nil {
		t.Fatal("an empty source must not be recorded")
	}
	writeFile(t, filepath.Join(stateDir, MemorySourceFileName), "meminfo; rm -rf /\n")
	if _, err := ReadRecordedMemorySource(stateDir); err == nil {
		t.Fatal("an unknown recorded value must be refused")
	}
	writeFile(t, filepath.Join(stateDir, MemorySourceFileName), "meminfo"+strings.Repeat(" ", maxMemorySourceRecordBytes))
	if _, err := ReadRecordedMemorySource(stateDir); err == nil {
		t.Fatal("an oversized record must be refused")
	}
}

func TestRecordedMemorySourceRefusesASymlinkedRecord(t *testing.T) {
	stateDir := t.TempDir()
	target := filepath.Join(t.TempDir(), "elsewhere")
	writeFile(t, target, "sysinfo\n")
	if err := os.Symlink(target, filepath.Join(stateDir, MemorySourceFileName)); err != nil {
		t.Fatal(err)
	}
	if source, err := ReadRecordedMemorySource(stateDir); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("symlinked record read as %q, err %v", source, err)
	}
}

func TestRecordedMemorySourceRefusesAGroupOrWorldWritableRecord(t *testing.T) {
	for _, mode := range []os.FileMode{0o620, 0o602, 0o640, 0o604} {
		stateDir := t.TempDir()
		path := filepath.Join(stateDir, MemorySourceFileName)
		writeFile(t, path, "meminfo\n")
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if source, err := ReadRecordedMemorySource(stateDir); err == nil {
			t.Fatalf("record with mode %v read as %q", mode, source)
		}
	}
}

func TestRecordedMemorySourceReadsAValidOwnerOnlyRecord(t *testing.T) {
	stateDir := t.TempDir()
	writeFile(t, filepath.Join(stateDir, MemorySourceFileName), "sysinfo\n")
	if source, err := ReadRecordedMemorySource(stateDir); err != nil || source != MemoryFromSysinfo {
		t.Fatalf("valid record read as %q, err %v", source, err)
	}
}

func TestMemorySourceProblemNamesTheCauseAndTheFix(t *testing.T) {
	if got := MemorySourceProblem(MemoryFromMeminfo, "linux"); got != "" {
		t.Fatalf("meminfo problem = %q", got)
	}
	if got := MemorySourceProblem("", "linux"); got != "" {
		t.Fatalf("unknown source problem = %q", got)
	}
	fallback := MemorySourceProblem(MemoryFromSysinfo, "linux")
	for _, want := range []string{"memory read via fallback (sysinfo)", "/proc/meminfo is hidden", "ProcSubset=pid in the service unit?", "install.sh", "remove ProcSubset=pid"} {
		if !strings.Contains(fallback, want) {
			t.Fatalf("fallback problem %q lacks %q", fallback, want)
		}
	}
	unreadable := MemorySourceProblem(MemoryUnreadable, "linux")
	for _, want := range []string{"memory unreadable; the runner admits one job at a time", "install.sh", "remove ProcSubset=pid"} {
		if !strings.Contains(unreadable, want) {
			t.Fatalf("unreadable problem %q lacks %q", unreadable, want)
		}
	}
	darwin := MemorySourceProblem(MemoryUnreadable, "darwin")
	if !strings.Contains(darwin, "memory unreadable; the runner admits one job at a time") || strings.Contains(darwin, "ProcSubset") {
		t.Fatalf("darwin problem = %q", darwin)
	}
}
