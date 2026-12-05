package main

import (
	"bufio"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	packagedServiceUser   = "meltora-runner"
	packagedInstallRoot   = "/opt/meltora-runner/"
	packagedSystemBinary  = "/usr/bin/meltora-runner"
	packagedHome          = "/var/lib/meltora-runner"
	packagedStateDir      = "/var/lib/meltora-runner/state"
	packagedConfigFile    = "/etc/meltora-runner/config.yaml"
	packagedServiceUnit   = "meltora-runner.service"
	packagedDockerDropIn  = "/etc/systemd/system/meltora-runner.service.d/docker-host.conf"
	packagedServicePath   = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	packagedLocalFileName = "runner.local.yaml"
)

var serviceUserCommands = map[string]bool{
	"enroll": true, "configure": true, "doctor": true, "status": true,
	"pause": true, "resume": true, "support-bundle": true, "register-repository": true,
}

type serviceAccount struct {
	uid    int
	gid    int
	groups []int
}

type packagedHost struct {
	geteuid    func() int
	executable func() (string, error)
	lookup     func(string) (serviceAccount, error)
	stat       func(string) (fs.FileInfo, error)
	readFile   func(string) ([]byte, error)
	getenv     func(string) string
}

func systemPackagedHost() packagedHost {
	return packagedHost{
		geteuid: os.Geteuid,
		executable: func() (string, error) {
			exe, err := os.Executable()
			if err != nil {
				return "", err
			}
			return filepath.EvalSymlinks(exe)
		},
		lookup:   lookupServiceAccount,
		stat:     os.Stat,
		readFile: os.ReadFile,
		getenv:   os.Getenv,
	}
}

func lookupServiceAccount(name string) (serviceAccount, error) {
	account, err := user.Lookup(name)
	if err != nil {
		return serviceAccount{}, err
	}
	uid, err := parseAccountID(account.Uid)
	if err != nil {
		return serviceAccount{}, err
	}
	gid, err := parseAccountID(account.Gid)
	if err != nil {
		return serviceAccount{}, err
	}
	ids, err := account.GroupIds()
	if err != nil {
		return serviceAccount{}, err
	}
	groups := make([]int, 0, len(ids))
	for _, id := range ids {
		value, err := parseAccountID(id)
		if err != nil {
			return serviceAccount{}, err
		}
		groups = append(groups, value)
	}
	return serviceAccount{uid: uid, gid: gid, groups: groups}, nil
}

func parseAccountID(value string) (int, error) {
	id, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, err
	}
	return int(id), nil
}

type packagedInstall struct {
	executable string
	account    serviceAccount
}

func detectPackagedInstall(host packagedHost) (packagedInstall, bool) {
	if host.geteuid() != 0 {
		return packagedInstall{}, false
	}
	exe, err := host.executable()
	if err != nil || (!strings.HasPrefix(exe, packagedInstallRoot) && exe != packagedSystemBinary) {
		return packagedInstall{}, false
	}
	info, err := host.stat(packagedStateDir)
	if err != nil || !info.IsDir() {
		return packagedInstall{}, false
	}
	account, err := host.lookup(packagedServiceUser)
	if err != nil || account.uid == 0 {
		return packagedInstall{}, false
	}
	return packagedInstall{executable: exe, account: account}, true
}

func dashboardConfigured(host packagedHost) bool {
	info, err := host.stat(filepath.Join(packagedStateDir, packagedLocalFileName))
	return err == nil && info.Mode().IsRegular()
}

func hasAnyFlag(args []string, names ...string) bool {
	for _, arg := range args {
		for _, name := range names {
			if arg == name || strings.HasPrefix(arg, name+"=") {
				return true
			}
		}
	}
	return false
}

func serviceUserArguments(command string, args []string, configured bool) []string {
	out := append([]string{command}, args...)
	switch command {
	case "doctor":
		if hasAnyFlag(args, "--state-dir", "--config") {
			return out
		}
		if hasAnyFlag(args, "--url") || configured {
			return append(out, "--state-dir", packagedStateDir)
		}
		return append(out, "--config", packagedConfigFile)
	case "register-repository", "support-bundle", "status", "pause", "resume", "enroll", "configure":
		if hasAnyFlag(args, "--state-dir") {
			return out
		}
		return append(out, "--state-dir", packagedStateDir)
	}
	return out
}

func dockerDropInEnvironment(raw []byte) []string {
	var env []string
	scanner := bufio.NewScanner(strings.NewReader(string(raw)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		value, ok := strings.CutPrefix(line, "Environment=")
		if !ok {
			continue
		}
		name, _, ok := strings.Cut(value, "=")
		if ok && (name == "XDG_RUNTIME_DIR" || name == "DOCKER_HOST") {
			env = append(env, value)
		}
	}
	return env
}

func serviceUserEnvironment(host packagedHost) []string {
	env := []string{
		"PATH=" + packagedServicePath,
		"HOME=" + packagedHome,
		"USER=" + packagedServiceUser,
		"LOGNAME=" + packagedServiceUser,
	}
	for _, name := range []string{"TERM", "LANG", "LC_ALL", "NO_COLOR"} {
		if value := host.getenv(name); value != "" {
			env = append(env, name+"="+value)
		}
	}
	if raw, err := host.readFile(packagedDockerDropIn); err == nil {
		env = append(env, dockerDropInEnvironment(raw)...)
	}
	return env
}
