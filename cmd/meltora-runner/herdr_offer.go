package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/example/app-runner/internal/herdrservice"
	"github.com/example/app-runner/internal/identity"
	"github.com/example/app-runner/internal/remoteconfig"
)

type herdrHost struct {
	goos         string
	lookPath     func(string) (string, error)
	evalSymlinks func(string) (string, error)
	inspect      herdrservice.Inspector
	groupExists  func(string) bool
	addGroup     func(string) error
	writeFile    func(path string, data []byte) error
	removeFile   func(path string) error
	enrolled     func() bool
	usesAPIKey   func() bool
}

func systemHerdrHost() herdrHost {
	return herdrHost{
		goos:         runtime.GOOS,
		lookPath:     exec.LookPath,
		evalSymlinks: filepath.EvalSymlinks,
		inspect:      herdrservice.SystemInspector,
		groupExists: func(name string) bool {
			_, err := user.LookupGroup(name)
			return err == nil
		},
		addGroup: func(name string) error {
			out, err := exec.Command("groupadd", "--system", name).CombinedOutput() // #nosec G204 -- fixed groupadd program, name is the viewers group constant, no shell
			if err != nil {
				return fmt.Errorf("groupadd --system %s: %w: %s", name, err, strings.TrimSpace(string(out)))
			}
			return nil
		},
		writeFile:  writeSystemdFile,
		removeFile: removeSystemdFile,
		enrolled:   func() bool { return identity.NewStore(packagedStateDir).EnrolledReadOnly() },
		usesAPIKey: func() bool {
			local, err := remoteconfig.LoadLocal(packagedStateDir)
			return err == nil && len(local.ProviderAPIKeys) > 0
		},
	}
}

var herdrFiles = []string{herdrservice.UnitPath, herdrservice.DropInPath, herdrservice.ConfigPath}

const herdrViewerWarning = "Anyone in the meltora-runner-viewers group can type into a job's terminal, not only watch it. That is the same as running commands as the meltora-runner user, which can start Docker containers. Add only people you would give that access."

func herdrConfigureStep(args []string, install packagedInstall, deps packagedRootDependencies) ([]string, error) {
	opts, err := parseConfigureFlags(args)
	if err != nil {
		return nil, err
	}
	host := deps.herdr
	if host.goos != "linux" {
		return nil, nil
	}
	if opts.removeHerdr && opts.stateDirSet && !packagedStateDirInUse(opts) {
		return nil, fmt.Errorf("--remove-herdr removes the herdr service of the packaged runner in %s and cannot be used with --state-dir %s; nothing was changed. Run sudo meltora-runner configure --remove-herdr without --state-dir", packagedStateDir, opts.stateDir)
	}
	if opts.stateDirSet && !opts.removeHerdr {
		return nil, nil
	}
	if opts.removeHerdr {
		return nil, removeHerdrService(host, deps)
	}
	if opts.nonInteractive || opts.noHerdr || opts.supervisor != "" || !deps.terminal || !host.enrolled() {
		return nil, nil
	}
	if herdrServiceInstalled(host) {
		fmt.Fprintf(deps.output, "herdr is set up for this runner (%s). To remove it, run: sudo meltora-runner configure --remove-herdr\n", herdrservice.UnitName)
		return nil, nil
	}
	if host.usesAPIKey() {
		fmt.Fprintln(deps.output, "Watching jobs live with herdr is not offered: this runner uses a provider API key, which needs the direct supervisor.")
		return nil, nil
	}
	fmt.Fprintln(deps.output, "herdr can run the job terminals so people on this computer can watch jobs live.")
	fmt.Fprintln(deps.output, herdrViewerWarning)
	fmt.Fprint(deps.output, "Watch jobs live with herdr? [y/N] ")
	answer, err := readAnswerLine(deps.input)
	fmt.Fprintln(deps.output)
	if err != nil || !acceptsAnswer(answer) {
		fmt.Fprintln(deps.output, "herdr was not set up.")
		return nil, nil
	}
	return installHerdrService(host, install, deps)
}

func acceptsAnswer(answer string) bool {
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}

func readAnswerLine(input io.Reader) (string, error) {
	if input == nil {
		return "", io.EOF
	}
	var line []byte
	buffer := make([]byte, 1)
	for len(line) < 256 {
		n, err := input.Read(buffer)
		if n == 1 {
			if buffer[0] == '\n' {
				return string(line), nil
			}
			line = append(line, buffer[0])
			continue
		}
		if err != nil {
			if len(line) > 0 && errors.Is(err, io.EOF) {
				return string(line), nil
			}
			return "", err
		}
	}
	return string(line), nil
}

func herdrServiceInstalled(host herdrHost) bool {
	_, err := host.inspect(herdrservice.UnitPath)
	return err == nil
}

func installHerdrService(host herdrHost, install packagedInstall, deps packagedRootDependencies) ([]string, error) {
	found, err := host.lookPath("herdr")
	if err != nil {
		return nil, errors.New("herdr was not found on the PATH that sudo uses; install herdr as root, for example in /usr/local/bin, then run sudo meltora-runner configure again; nothing was changed")
	}
	if !filepath.IsAbs(found) {
		return nil, fmt.Errorf("herdr was found at %s, which is not an absolute path; nothing was changed", found)
	}
	binary, err := host.evalSymlinks(found)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w; nothing was changed", found, err)
	}
	if err := herdrservice.CheckBinary(binary, host.inspect); err != nil {
		return nil, fmt.Errorf("%w; nothing was changed", err)
	}
	unit, err := herdrservice.Unit(binary, install.account.uid)
	if err != nil {
		return nil, fmt.Errorf("%w; nothing was changed", err)
	}
	if !host.groupExists(herdrservice.ViewersGroup) {
		if err := host.addGroup(herdrservice.ViewersGroup); err != nil {
			return nil, fmt.Errorf("create the %s group: %w", herdrservice.ViewersGroup, err)
		}
		fmt.Fprintf(deps.output, "Created the %s group.\n", herdrservice.ViewersGroup)
	}
	if err := writeHerdrUnits(host, deps, unit); err != nil {
		return nil, err
	}
	printHerdrInstructions(deps.output, binary)
	return []string{"--supervisor", "herdr"}, nil
}

func writeHerdrUnits(host herdrHost, deps packagedRootDependencies, unit string) error {
	rollback := func(cause error) error {
		_, _ = deps.systemctl("disable", "--now", herdrservice.UnitName)
		for _, path := range herdrFiles {
			_ = host.removeFile(path)
		}
		_, _ = deps.systemctl("daemon-reload")
		return cause
	}
	for _, file := range []struct{ path, data string }{
		{herdrservice.UnitPath, unit},
		{herdrservice.DropInPath, herdrservice.DropIn()},
		{herdrservice.ConfigPath, herdrservice.Config()},
	} {
		if err := host.writeFile(file.path, []byte(file.data)); err != nil {
			return rollback(fmt.Errorf("write %s: %w", file.path, err))
		}
	}
	if _, err := deps.systemctl("daemon-reload"); err != nil {
		return rollback(fmt.Errorf("systemctl daemon-reload: %w", err))
	}
	if _, err := deps.systemctl("enable", "--now", herdrservice.UnitName); err != nil {
		return rollback(fmt.Errorf("start %s: %w; see: sudo journalctl -u %s -n 50; the herdr files were removed again", herdrservice.UnitName, err, herdrservice.UnitName))
	}
	return nil
}

func printHerdrInstructions(output io.Writer, binary string) {
	fmt.Fprintf(output, "herdr runs as %s from %s.\n", herdrservice.UnitName, binary)
	fmt.Fprintf(output, "After configure finishes, restart the runner so it uses herdr: sudo systemctl restart %s (or start it with sudo meltora-runner start).\n", packagedServiceUnit)
	fmt.Fprintf(output, "Let a person watch jobs: sudo usermod -aG %s <user> (they sign in again for it to apply).\n", herdrservice.ViewersGroup)
	fmt.Fprintf(output, "Watch jobs: HERDR_SOCKET_PATH=%s herdr\n", herdrservice.SocketPath)
	fmt.Fprintln(output, "Use the classic herdr client; herdr-app cannot attach to this server.")
	fmt.Fprintln(output, herdrViewerWarning)
}

func removeHerdrService(host herdrHost, deps packagedRootDependencies) error {
	present := false
	for _, path := range herdrFiles {
		if _, err := host.inspect(path); err == nil {
			present = true
		}
	}
	if !present {
		fmt.Fprintln(deps.output, "herdr is not set up as a service on this computer; nothing to remove.")
		return nil
	}
	if herdrServiceInstalled(host) {
		if _, err := deps.systemctl("disable", "--now", herdrservice.UnitName); err != nil {
			return fmt.Errorf("stop %s: %w", herdrservice.UnitName, err)
		}
	}
	for _, path := range herdrFiles {
		if err := host.removeFile(path); err != nil {
			return fmt.Errorf("remove %s: %w", path, err)
		}
	}
	if _, err := deps.systemctl("daemon-reload"); err != nil {
		return fmt.Errorf("systemctl daemon-reload: %w", err)
	}
	fmt.Fprintf(deps.output, "Removed %s and its drop-in for %s.\n", herdrservice.UnitName, packagedServiceUnit)
	fmt.Fprintf(deps.output, "The %s group is kept because it may still hold people; remove it with sudo groupdel %s when nobody needs it.\n", herdrservice.ViewersGroup, herdrservice.ViewersGroup)
	fmt.Fprintf(deps.output, "After configure finishes, restart the runner: sudo systemctl restart %s\n", packagedServiceUnit)
	return nil
}

func writeSystemdFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- systemd unit and drop-in folders under /etc are root-owned and must stay world-readable
		return err
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s exists and is not a regular file", path)
	}
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(0o644); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func removeSystemdFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
