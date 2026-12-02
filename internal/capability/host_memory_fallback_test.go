package capability

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/example/app-runner/internal/hostcapacity"
)

func hiddenMeminfoReader(t *testing.T, sysinfo func() (hostcapacity.SysinfoMemory, error)) func() hostcapacity.Reader {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "proc"), 0o700); err != nil {
		t.Fatal(err)
	}
	return func() hostcapacity.Reader {
		return hostcapacity.Reader{ProcRoot: filepath.Join(root, "proc"), CgroupRoot: filepath.Join(root, "cgroup"), Sysinfo: sysinfo}
	}
}

func TestManifestMemoryUsesTheSysinfoFallbackWhenMeminfoIsHidden(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the sysinfo fallback is linux only")
	}
	original := hostMemoryReader
	t.Cleanup(func() { hostMemoryReader = original })
	hostMemoryReader = hiddenMeminfoReader(t, func() (hostcapacity.SysinfoMemory, error) {
		return hostcapacity.SysinfoMemory{TotalRAM: 2 << 20, FreeRAM: 1 << 20, Unit: 4096}, nil
	})
	if got := totalMemory(); got != 8<<30 {
		t.Fatalf("totalMemory() = %d", got)
	}
	if got := fakeDetector().Collect(context.Background()).MemoryBytes; got != 8<<30 {
		t.Fatalf("manifest memory = %d", got)
	}
	hostMemoryReader = hiddenMeminfoReader(t, func() (hostcapacity.SysinfoMemory, error) {
		return hostcapacity.SysinfoMemory{}, errors.New("sysinfo failed")
	})
	if got := totalMemory(); got != 0 {
		t.Fatalf("unreadable totalMemory() = %d", got)
	}
}
