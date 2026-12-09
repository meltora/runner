//go:build linux

package assistantbrowser

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRunnerControlsARunnerOwnedFileItCannotWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chromium")
	writeFile(t, path, 0o500)
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !runnerControls(path, info) {
		t.Fatal("a runner-owned 0500 file is not treated as runner-controlled")
	}
	dir := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	dirInfo, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !runnerControls(dir, dirInfo) {
		t.Fatal("a runner-owned 0555 directory is not treated as runner-controlled")
	}
}

func TestRunnerControlsUsesTheEffectiveWriteCheckForAnotherOwner(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root controls every file")
	}
	cases := []struct {
		path string
		want bool
	}{
		{"/dev/null", true},
		{"/", false},
	}
	for _, tc := range cases {
		info, err := os.Lstat(tc.path)
		if err != nil || !rootOwned(info) {
			t.Skipf("%s is missing or not owned by root", tc.path)
		}
		if got := runnerControls(tc.path, info); got != tc.want {
			t.Fatalf("runnerControls(%s) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestValidateChromiumPathRefusesARunnerOwnedReadOnlyBinary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chromium")
	writeFile(t, path, 0o500)
	if err := ValidateChromiumPath(path); err == nil {
		t.Fatal("a runner-owned 0500 binary was accepted")
	}
}

func TestValidateChromiumPathRefusesALinkInARunnerWritableDirectory(t *testing.T) {
	target := systemExecutable(t)
	link := filepath.Join(t.TempDir(), "chromium")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := ValidateChromiumPath(target); err != nil {
		t.Fatalf("the system target itself was refused: %v", err)
	}
	if err := ValidateChromiumPath(link); err == nil {
		t.Fatal("a link the runner can replace was accepted")
	}
}

func TestValidateChromiumPathAcceptsARootOwnedBrowserInRootOwnedDirectories(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the runner must not run as root")
	}
	for _, path := range []string{"/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser"} {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			continue
		}
		info, err := os.Stat(resolved)
		if err != nil || !rootOwned(info) {
			continue
		}
		if err := ValidateChromiumPath(path); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return
	}
	t.Skip("no root-owned Chromium or Google Chrome binary on this host")
}

func rootOwned(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == 0
}
