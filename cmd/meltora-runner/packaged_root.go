package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

type packagedRootDependencies struct {
	host          packagedHost
	execAs        func(install packagedInstall, argv, env []string) error
	runAs         func(install packagedInstall, argv, env []string) error
	systemctl     func(args ...string) (string, error)
	sleep         func(time.Duration)
	output        io.Writer
	startDeadline time.Duration
}

func systemPackagedRootDependencies() packagedRootDependencies {
	return packagedRootDependencies{
		host:          systemPackagedHost(),
		execAs:        execAsServiceUser,
		runAs:         runAsServiceUser,
		systemctl:     runSystemctl,
		sleep:         time.Sleep,
		output:        os.Stderr,
		startDeadline: 150 * time.Second,
	}
}

func runPackagedRootCommand(args []string, deps packagedRootDependencies) (bool, error) {
	if len(args) == 0 {
		return false, nil
	}
	command := args[0]
	if command != "start" && !serviceUserCommands[command] {
		return false, nil
	}
	install, ok := detectPackagedInstall(deps.host)
	if !ok {
		return false, nil
	}
	configured := dashboardConfigured(deps.host)
	env := serviceUserEnvironment(deps.host)
	if command == "start" {
		if len(args) > 1 {
			return true, fmt.Errorf("sudo meltora-runner start takes no flags; it checks this host and starts %s (run start --config or --state-dir as the %s user to run the daemon in the foreground)", packagedServiceUnit, packagedServiceUser)
		}
		return true, startPackagedService(install, configured, env, deps)
	}
	argv := append([]string{install.executable}, serviceUserArguments(command, args[1:], configured)...)
	return true, deps.execAs(install, argv, env)
}

var errPackagedStartChecks = errors.New("the runner was not started because a check failed")

func startPackagedService(install packagedInstall, configured bool, env []string, deps packagedRootDependencies) error {
	fmt.Fprintf(deps.output, "Checking this host as the %s user…\n", packagedServiceUser)
	doctorArgv := append([]string{install.executable}, serviceUserArguments("doctor", nil, configured)...)
	if err := deps.runAs(install, doctorArgv, env); err != nil {
		fmt.Fprintln(deps.output, "Fix the failed checks above, then run: sudo meltora-runner start")
		if !configured {
			fmt.Fprintln(deps.output, "If this runner is not set up yet, run sudo meltora-runner enroll and then sudo meltora-runner configure first.")
		}
		return errPackagedStartChecks
	}
	state, _ := deps.systemctl("is-active", packagedServiceUnit)
	if state == "active" {
		if _, err := deps.systemctl("enable", packagedServiceUnit); err != nil {
			return fmt.Errorf("enable %s: %w", packagedServiceUnit, err)
		}
		fmt.Fprintf(deps.output, "The runner is already running. It picks up dashboard changes by itself; to restart it, run: sudo systemctl restart %s\n", packagedServiceUnit)
		return nil
	}
	if _, err := deps.systemctl("enable", "--now", packagedServiceUnit); err != nil {
		return fmt.Errorf("start %s: %w; see: sudo journalctl -u %s -n 50", packagedServiceUnit, err, packagedServiceUnit)
	}
	fmt.Fprintln(deps.output, "Starting the runner…")
	return waitForPackagedService(deps)
}

func waitForPackagedService(deps packagedRootDependencies) error {
	const step = time.Second
	for waited := time.Duration(0); waited < deps.startDeadline; waited += step {
		state, _ := deps.systemctl("is-active", packagedServiceUnit)
		switch state {
		case "active":
			fmt.Fprintf(deps.output, "The runner is running and starts again after a reboot. Follow it with: sudo journalctl -u %s -f\n", packagedServiceUnit)
			return nil
		case "failed", "inactive":
			return fmt.Errorf("%s did not start (%s); see: sudo journalctl -u %s -n 50", packagedServiceUnit, state, packagedServiceUnit)
		}
		deps.sleep(step)
	}
	return fmt.Errorf("%s is still starting after %s; see: sudo journalctl -u %s -n 50", packagedServiceUnit, deps.startDeadline, packagedServiceUnit)
}

func runSystemctl(args ...string) (string, error) {
	out, err := exec.Command("systemctl", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func serviceCredential(account serviceAccount) *syscall.Credential {
	groups := make([]uint32, 0, len(account.groups))
	for _, group := range account.groups {
		groups = append(groups, uint32(group))
	}
	return &syscall.Credential{Uid: uint32(account.uid), Gid: uint32(account.gid), Groups: groups}
}

func runAsServiceUser(install packagedInstall, argv, env []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = env
	cmd.Dir = packagedHome
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: serviceCredential(install.account)}
	return cmd.Run()
}

func execAsServiceUser(install packagedInstall, argv, env []string) error {
	if err := os.Chdir(packagedHome); err != nil {
		return fmt.Errorf("enter %s: %w", packagedHome, err)
	}
	if err := syscall.Setgroups(install.account.groups); err != nil {
		return fmt.Errorf("switch to the %s user: %w", packagedServiceUser, err)
	}
	if err := syscall.Setgid(install.account.gid); err != nil {
		return fmt.Errorf("switch to the %s user: %w", packagedServiceUser, err)
	}
	if err := syscall.Setuid(install.account.uid); err != nil {
		return fmt.Errorf("switch to the %s user: %w", packagedServiceUser, err)
	}
	return syscall.Exec(argv[0], argv, env)
}
