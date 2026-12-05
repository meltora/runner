package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/example/app-runner/internal/claudelogin"
	"github.com/example/app-runner/internal/isolation"
)

const providerLoginMount = "/login"

type providerSignInSpec struct {
	variable     string
	command      []string
	account      string
	runnerHelper bool
}

var providerSignIns = map[string]providerSignInSpec{
	"claude": {
		variable:     "CLAUDE_CONFIG_DIR",
		command:      []string{"claude-setup-token"},
		account:      "Claude",
		runnerHelper: true,
	},
	"codex": {
		variable: "CODEX_HOME",
		command:  []string{"codex", "login", "--device-auth"},
		account:  "ChatGPT",
	},
}

type providerSignInRequest struct {
	provider string
	image    string
	loginDir string
	stdin    io.Reader
	stdout   io.Writer
	stderr   io.Writer
}

func providerLoginDir(stateDir, provider string) string {
	return filepath.Join(stateDir, "providers", provider)
}

func providerLoginReady(provider, dir string) bool {
	if dir == "" {
		return false
	}
	switch provider {
	case "claude":
		_, login, err := claudelogin.ReadLogin(dir)
		return err == nil && (login.HasRefresh || claudelogin.LongLivedReady(login, time.Now()))
	case "codex":
		info, err := os.Stat(filepath.Join(dir, "auth.json"))
		return err == nil && info.Mode().IsRegular() && info.Size() > 0
	}
	return false
}

func claudeLoginRefreshing(dir string) bool {
	_, login, err := claudelogin.ReadLogin(dir)
	return err == nil && claudelogin.Kind(login) == claudelogin.LoginKindRefreshing
}

func claudeLoginLongLived(dir string) bool {
	_, login, err := claudelogin.ReadLogin(dir)
	return err == nil && claudelogin.Kind(login) == claudelogin.LoginKindLongLived && claudelogin.LongLivedReady(login, time.Now())
}

func providerSignInArguments(spec providerSignInSpec, image, loginDir, containerUser, runnerExecutable string) []string {
	args := []string{
		"run", "--rm", "-it",
		"--network", "bridge",
		"--user", containerUser,
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--read-only",
		"--tmpfs", "/tmp:rw,nosuid,nodev,size=64m",
		"--pids-limit", "256",
		"--memory", "1g",
	}
	if spec.runnerHelper {
		args = append(args,
			"--log-driver", "none",
			"--env", "HOME=/tmp",
			"--volume", loginDir+":"+providerLoginMount,
			"--volume", runnerExecutable+":"+isolation.RunnerHelperBinary+":ro",
			"--entrypoint", isolation.RunnerHelperBinary,
			image,
		)
		return append(args, spec.command...)
	}
	args = append(args,
		"--env", "HOME=/tmp",
		"--env", spec.variable+"="+providerLoginMount,
		"--volume", loginDir+":"+providerLoginMount,
		"--entrypoint", spec.command[0],
		image,
	)
	return append(args, spec.command[1:]...)
}

func dockerSignInUser(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", "info", "--format", "{{json .SecurityOptions}}").Output()
	if err != nil {
		return "", fmt.Errorf("docker is not reachable for this user; run sudo meltora-runner doctor to see why")
	}
	if strings.Contains(string(out), "name=rootless") {
		return "0:0", nil
	}
	return strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid()), nil
}

func runProviderSignInContainer(ctx context.Context, request providerSignInRequest) error {
	spec, ok := providerSignIns[request.provider]
	if !ok {
		return fmt.Errorf("sign-in is not available for %s", providerDisplayName(request.provider))
	}
	if request.image == "" {
		return fmt.Errorf("the dashboard has not delivered a job image, so the sign-in cannot run")
	}
	runnerExecutable := ""
	if spec.runnerHelper {
		exe, err := isolation.MountableRunnerExecutable(nil)
		if err != nil {
			return fmt.Errorf("the %s sign-in cannot start: %w", providerDisplayName(request.provider), err)
		}
		runnerExecutable = exe
	}
	if err := os.MkdirAll(request.loginDir, 0o700); err != nil {
		return fmt.Errorf("create the login folder: %w", err)
	}
	if err := os.Chmod(request.loginDir, 0o700); err != nil { // #nosec G302 -- a directory needs the owner execute bit; 0700 is owner-only
		return fmt.Errorf("protect the login folder: %w", err)
	}
	containerUser, err := dockerSignInUser(ctx)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "docker", providerSignInArguments(spec, request.image, request.loginDir, containerUser, runnerExecutable)...) // #nosec G204 -- fixed docker program with internally built arguments and no shell
	cmd.Stdin, cmd.Stdout, cmd.Stderr = request.stdin, request.stdout, request.stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the %s sign-in did not finish: %w", providerDisplayName(request.provider), err)
	}
	return nil
}

func systemProviderSignIn(request providerSignInRequest) error {
	return runProviderSignInContainer(context.Background(), request)
}
