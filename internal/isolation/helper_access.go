package isolation

import (
	"fmt"
	"os"
	"syscall"
)

func (o DockerOwnership) VerifyHelperExecutable() error {
	exe, err := o.helperExecutable()
	if err != nil {
		return err
	}
	return JobUserCanExecute(exe, o.Mapping)
}

func JobUserCanExecute(path string, mapping UserMapping) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("the runner helper %s cannot be checked: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("the runner helper %s is not a regular file", path)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("the runner helper %s has no owner information", path)
	}
	perm := info.Mode().Perm()
	execute := perm & 0o001
	switch {
	case int64(stat.Uid) == int64(mapping.HostUID):
		execute = perm & 0o100
	case int64(stat.Gid) == int64(mapping.HostGID):
		execute = perm & 0o010
	}
	if execute == 0 {
		return fmt.Errorf(
			"the runner helper %s (mode %04o, owner %d:%d) cannot be run by the job user %s (host %d:%d); make it executable by others, for example chmod 0755 %s",
			path, perm, stat.Uid, stat.Gid, mapping.User(), mapping.HostUID, mapping.HostGID, path,
		)
	}
	return nil
}
