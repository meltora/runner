//go:build linux

package updater

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestExtractArchiveKeepsBinariesExecutableUnderRestrictiveUmask(t *testing.T) {
	dir := t.TempDir()
	archive := makeArchive(t, map[string][]byte{"meltora-runner": []byte("r"), "meltora-runner-updater": []byte("u")})
	c := newTestCoordinator(t, dir, fakeCatalog{}, fakeArtifacts{}, &fakeService{}, &fakeClock{now: time.Now()})
	src := filepath.Join(dir, "archive.tgz")
	if err := os.WriteFile(src, archive, 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "extract")
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	old := syscall.Umask(0o077)
	err := c.extractArchive(src, dst)
	syscall.Umask(old)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"meltora-runner", "meltora-runner-updater"} {
		info, err := os.Stat(filepath.Join(dst, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o755 {
			t.Fatalf("%s mode=%o, want 755", name, got)
		}
	}
}
