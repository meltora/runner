package herdrservice

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
	"syscall"
)

type FileStatus struct {
	Mode fs.FileMode
	UID  int
	GID  int
}

type Inspector func(path string) (FileStatus, error)

func SystemInspector(name string) (FileStatus, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return FileStatus{}, err
	}
	status := FileStatus{Mode: info.Mode(), UID: -1, GID: -1}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		status.UID, status.GID = int(stat.Uid), int(stat.Gid)
	}
	return status, nil
}

func CheckBinary(binary string, inspect Inspector) error {
	if err := validateBinaryPath(binary); err != nil {
		return err
	}
	for _, hidden := range []string{"/home", "/root", "/run/user"} {
		if binary == hidden || strings.HasPrefix(binary, hidden+"/") {
			return fmt.Errorf("herdr resolves to %s, under %s, which the %s unit hides from the service; install herdr as root in a system folder such as /usr/local/bin", binary, hidden, UnitName)
		}
	}
	status, err := inspect(binary)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("herdr was not found at %s", binary)
	}
	if err != nil {
		return fmt.Errorf("inspect herdr at %s: %w", binary, err)
	}
	if !status.Mode.IsRegular() {
		return fmt.Errorf("herdr at %s is not a regular file", binary)
	}
	if status.Mode.Perm()&0o111 == 0 {
		return fmt.Errorf("herdr at %s is not executable", binary)
	}
	if err := requireRootOwned(binary, status); err != nil {
		return err
	}
	if status.Mode.Perm()&0o001 == 0 {
		return fmt.Errorf("herdr at %s must be runnable by every user so the meltora-runner service can start it; run sudo chmod 0755 %s", binary, binary)
	}
	for dir := path.Dir(binary); ; dir = path.Dir(dir) {
		status, err := inspect(dir)
		if err != nil {
			return fmt.Errorf("inspect the folder %s that holds herdr: %w", dir, err)
		}
		if !status.Mode.IsDir() {
			return fmt.Errorf("%s, which holds herdr, is not a plain folder", dir)
		}
		if err := requireRootOwned(dir, status); err != nil {
			return err
		}
		if status.Mode.Perm()&0o001 == 0 {
			return fmt.Errorf("%s, which holds herdr, must be open to every user so the meltora-runner service can reach herdr", dir)
		}
		if dir == "/" {
			return nil
		}
	}
}

func requireRootOwned(name string, status FileStatus) error {
	if status.UID != 0 {
		return fmt.Errorf("%s must be owned by root so only root can replace the herdr server; install herdr with sudo", name)
	}
	if status.Mode.Perm()&0o022 != 0 {
		return fmt.Errorf("%s is writable by a group or by everyone (mode %04o); run sudo chmod go-w %s", name, status.Mode.Perm(), name)
	}
	return nil
}
