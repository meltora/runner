package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/herdrservice"
)

type fakeHerdrHost struct {
	path       string
	resolved   string
	files      map[string]herdrservice.FileStatus
	written    map[string]string
	removed    []string
	groups     map[string]bool
	groupAdds  int
	apiKey     bool
	enrolled   bool
	goos       string
	writeErr   error
	lookPathOK bool
}

func newFakeHerdrHost() *fakeHerdrHost {
	return &fakeHerdrHost{
		path:     "/usr/local/bin/herdr",
		resolved: "/usr/local/bin/herdr",
		files: map[string]herdrservice.FileStatus{
			"/":                    {Mode: fs.ModeDir | 0o755},
			"/usr":                 {Mode: fs.ModeDir | 0o755},
			"/usr/local":           {Mode: fs.ModeDir | 0o755},
			"/usr/local/bin":       {Mode: fs.ModeDir | 0o755},
			"/usr/local/bin/herdr": {Mode: 0o755},
		},
		written:    map[string]string{},
		groups:     map[string]bool{},
		enrolled:   true,
		goos:       "linux",
		lookPathOK: true,
	}
}

func (h *fakeHerdrHost) host() herdrHost {
	return herdrHost{
		goos: h.goos,
		lookPath: func(name string) (string, error) {
			if name != "herdr" || !h.lookPathOK {
				return "", errors.New("executable file not found in $PATH")
			}
			return h.path, nil
		},
		evalSymlinks: func(string) (string, error) { return h.resolved, nil },
		inspect: func(path string) (herdrservice.FileStatus, error) {
			if status, ok := h.files[path]; ok {
				return status, nil
			}
			if _, ok := h.written[path]; ok {
				return herdrservice.FileStatus{Mode: 0o644}, nil
			}
			return herdrservice.FileStatus{}, fs.ErrNotExist
		},
		groupExists: func(name string) bool { return h.groups[name] },
		addGroup: func(name string) error {
			h.groupAdds++
			h.groups[name] = true
			return nil
		},
		writeFile: func(path string, data []byte) error {
			if h.writeErr != nil {
				return h.writeErr
			}
			h.written[path] = string(data)
			return nil
		},
		removeFile: func(path string) error {
			h.removed = append(h.removed, path)
			delete(h.written, path)
			return nil
		},
		enrolled:   func() bool { return h.enrolled },
		usesAPIKey: func() bool { return h.apiKey },
	}
}

func runConfigureWithHerdr(t *testing.T, f *packagedFixture, h *fakeHerdrHost, input string, terminal bool, args ...string) error {
	t.Helper()
	deps := f.deps()
	deps.herdr = h.host()
	deps.input = strings.NewReader(input)
	deps.terminal = terminal
	handled, err := runPackagedRootCommand(append([]string{"configure"}, args...), deps)
	if !handled {
		t.Fatal("configure was not handled as a packaged root command")
	}
	return err
}

func systemctlCalls(f *packagedFixture) []string {
	var calls []string
	for _, call := range f.systemctl {
		calls = append(calls, strings.Join(call, " "))
	}
	return calls
}

func TestHerdrOfferYesInstallsTheServiceAndSelectsHerdr(t *testing.T) {
	f, h := newPackagedFixture(), newFakeHerdrHost()
	if err := runConfigureWithHerdr(t, f, h, "y\n", true); err != nil {
		t.Fatal(err)
	}
	unit, err := herdrservice.Unit("/usr/local/bin/herdr", 995)
	if err != nil {
		t.Fatal(err)
	}
	if h.written[herdrservice.UnitPath] != unit || h.written[herdrservice.DropInPath] != herdrservice.DropIn() || h.written[herdrservice.ConfigPath] != herdrservice.Config() {
		t.Fatalf("written = %v", h.written)
	}
	if h.groupAdds != 1 || !h.groups[herdrservice.ViewersGroup] {
		t.Fatalf("group adds = %d", h.groupAdds)
	}
	if want := []string{"daemon-reload", "enable --now " + herdrservice.UnitName}; !reflect.DeepEqual(systemctlCalls(f), want) {
		t.Fatalf("systemctl = %v", systemctlCalls(f))
	}
	want := []string{f.exe, "configure", "--state-dir", packagedStateDir, "--supervisor", "herdr"}
	if !reflect.DeepEqual(f.execArgv, want) {
		t.Fatalf("argv = %v", f.execArgv)
	}
	out := f.output.String()
	for _, text := range []string{
		"Watch jobs live with herdr? [y/N]",
		"sudo usermod -aG meltora-runner-viewers <user>",
		"HERDR_SOCKET_PATH=/run/meltora-runner-herdr/herdr.sock herdr",
		"type into a job's terminal",
		"same as running commands as the meltora-runner user",
		"herdr-app",
		"sudo systemctl restart meltora-runner.service",
	} {
		if !strings.Contains(out, text) {
			t.Fatalf("output lacks %q:\n%s", text, out)
		}
	}
}

func TestHerdrOfferKeepsAnExistingGroupAndReinstallsIdempotently(t *testing.T) {
	f, h := newPackagedFixture(), newFakeHerdrHost()
	h.groups[herdrservice.ViewersGroup] = true
	if _, err := installHerdrService(h.host(), packagedInstall{account: serviceAccount{uid: 995}}, f.deps()); err != nil {
		t.Fatal(err)
	}
	first := map[string]string{}
	for path, data := range h.written {
		first[path] = data
	}
	if _, err := installHerdrService(h.host(), packagedInstall{account: serviceAccount{uid: 995}}, f.deps()); err != nil {
		t.Fatal(err)
	}
	if h.groupAdds != 0 || !reflect.DeepEqual(first, h.written) {
		t.Fatalf("group adds = %d, written changed: %v", h.groupAdds, h.written)
	}
}

func TestHerdrOfferDoesNotAskAgainOnceInstalled(t *testing.T) {
	f, h := newPackagedFixture(), newFakeHerdrHost()
	h.written[herdrservice.UnitPath] = "installed"
	if err := runConfigureWithHerdr(t, f, h, "", true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.output.String(), "[y/N]") || !strings.Contains(f.output.String(), "--remove-herdr") {
		t.Fatalf("output = %s", f.output.String())
	}
	if len(f.systemctl) != 0 || h.groupAdds != 0 || f.execArgv[len(f.execArgv)-1] == "herdr" {
		t.Fatalf("changed: systemctl=%v argv=%v", f.systemctl, f.execArgv)
	}
}

func TestHerdrOfferChangesNothingWhenDeclinedOrSkipped(t *testing.T) {
	for name, test := range map[string]struct {
		input    string
		terminal bool
		args     []string
		change   func(*fakeHerdrHost)
		asked    bool
	}{
		"no":                {input: "n\n", terminal: true, asked: true},
		"empty answer":      {input: "\n", terminal: true, asked: true},
		"end of input":      {input: "", terminal: true, asked: true},
		"non-interactive":   {terminal: true, args: []string{"--non-interactive"}},
		"no-herdr":          {input: "y\n", terminal: true, args: []string{"--no-herdr"}},
		"supervisor chosen": {input: "y\n", terminal: true, args: []string{"--supervisor", "tmux"}},
		"no terminal":       {input: "y\n"},
		"other state dir":   {input: "y\n", terminal: true, args: []string{"--state-dir", "/srv/runner"}},
		"not enrolled":      {input: "y\n", terminal: true, change: func(h *fakeHerdrHost) { h.enrolled = false }},
		"not linux":         {input: "y\n", terminal: true, change: func(h *fakeHerdrHost) { h.goos = "darwin" }},
		"api key":           {input: "y\n", terminal: true, change: func(h *fakeHerdrHost) { h.apiKey = true }},
	} {
		t.Run(name, func(t *testing.T) {
			f, h := newPackagedFixture(), newFakeHerdrHost()
			if test.change != nil {
				test.change(h)
			}
			if err := runConfigureWithHerdr(t, f, h, test.input, test.terminal, test.args...); err != nil {
				t.Fatal(err)
			}
			if len(h.written) != 0 || h.groupAdds != 0 || len(f.systemctl) != 0 {
				t.Fatalf("changed: written=%v groups=%d systemctl=%v", h.written, h.groupAdds, f.systemctl)
			}
			if strings.Contains(strings.Join(f.execArgv, " "), "--supervisor herdr") {
				t.Fatalf("argv = %v", f.execArgv)
			}
			if asked := strings.Contains(f.output.String(), "[y/N]"); asked != test.asked {
				t.Fatalf("asked = %v, output = %s", asked, f.output.String())
			}
		})
	}
}

func TestHerdrOfferExplainsWhyAnAPIKeyRunnerIsNotOffered(t *testing.T) {
	f, h := newPackagedFixture(), newFakeHerdrHost()
	h.apiKey = true
	if err := runConfigureWithHerdr(t, f, h, "", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.output.String(), "API key") {
		t.Fatalf("output = %s", f.output.String())
	}
}

func TestHerdrOfferRefusesAMissingOrUnsafeBinaryAndChangesNothing(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*fakeHerdrHost)
		detail string
	}{
		"missing": {func(h *fakeHerdrHost) { h.lookPathOK = false }, "herdr was not found"},
		"user owned": {func(h *fakeHerdrHost) {
			h.files["/usr/local/bin/herdr"] = herdrservice.FileStatus{Mode: 0o755, UID: 1000}
		}, "owned by root"},
		"world writable": {func(h *fakeHerdrHost) { h.files["/usr/local/bin/herdr"] = herdrservice.FileStatus{Mode: 0o757} }, "writable"},
		"group writable": {func(h *fakeHerdrHost) { h.files["/usr/local/bin/herdr"] = herdrservice.FileStatus{Mode: 0o775} }, "writable"},
		"home folder": {func(h *fakeHerdrHost) {
			h.resolved = "/home/omar/.local/bin/herdr"
			h.files["/home"] = herdrservice.FileStatus{Mode: fs.ModeDir | 0o755}
			h.files["/home/omar"] = herdrservice.FileStatus{Mode: fs.ModeDir | 0o750, UID: 1000}
			h.files["/home/omar/.local"] = herdrservice.FileStatus{Mode: fs.ModeDir | 0o755, UID: 1000}
			h.files["/home/omar/.local/bin"] = herdrservice.FileStatus{Mode: fs.ModeDir | 0o755, UID: 1000}
			h.files["/home/omar/.local/bin/herdr"] = herdrservice.FileStatus{Mode: 0o755, UID: 1000}
		}, "hides"},
		"root-owned home folder": {func(h *fakeHerdrHost) {
			h.resolved = "/home/shared/herdr"
			h.files["/home"] = herdrservice.FileStatus{Mode: fs.ModeDir | 0o755}
			h.files["/home/shared"] = herdrservice.FileStatus{Mode: fs.ModeDir | 0o755}
			h.files["/home/shared/herdr"] = herdrservice.FileStatus{Mode: 0o755}
		}, "hides"},
		"root home":           {func(h *fakeHerdrHost) { h.resolved = "/root/.local/bin/herdr" }, "hides"},
		"user runtime folder": {func(h *fakeHerdrHost) { h.resolved = "/run/user/0/herdr" }, "hides"},
	} {
		t.Run(name, func(t *testing.T) {
			f, h := newPackagedFixture(), newFakeHerdrHost()
			test.change(h)
			err := runConfigureWithHerdr(t, f, h, "yes\n", true)
			if err == nil || !strings.Contains(err.Error(), test.detail) || !strings.Contains(err.Error(), "nothing was changed") {
				t.Fatalf("err = %v", err)
			}
			if len(h.written) != 0 || h.groupAdds != 0 || len(f.systemctl) != 0 || f.execArgv != nil {
				t.Fatalf("changed: written=%v groups=%d systemctl=%v argv=%v", h.written, h.groupAdds, f.systemctl, f.execArgv)
			}
		})
	}
}

func TestHerdrOfferRollsBackWhenTheServiceDoesNotStart(t *testing.T) {
	f, h := newPackagedFixture(), newFakeHerdrHost()
	f.enableErr = errors.New("exit status 1")
	err := runConfigureWithHerdr(t, f, h, "y\n", true)
	if err == nil || !strings.Contains(err.Error(), "journalctl -u "+herdrservice.UnitName) {
		t.Fatalf("err = %v", err)
	}
	if len(h.written) != 0 || f.execArgv != nil {
		t.Fatalf("left behind: written=%v argv=%v", h.written, f.execArgv)
	}
	want := []string{"daemon-reload", "enable --now " + herdrservice.UnitName, "disable --now " + herdrservice.UnitName, "daemon-reload"}
	if calls := systemctlCalls(f); !reflect.DeepEqual(calls, want) {
		t.Fatalf("systemctl = %v", calls)
	}
	if want := []string{herdrservice.UnitPath, herdrservice.DropInPath, herdrservice.ConfigPath}; !reflect.DeepEqual(h.removed, want) {
		t.Fatalf("removed = %v", h.removed)
	}
	if !h.groups[herdrservice.ViewersGroup] {
		t.Fatal("the rollback removed the viewers group")
	}
}

func TestHerdrOfferRollsBackWhenAFileCannotBeWritten(t *testing.T) {
	f, h := newPackagedFixture(), newFakeHerdrHost()
	h.writeErr = errors.New("read-only file system")
	err := runConfigureWithHerdr(t, f, h, "y\n", true)
	if err == nil || !strings.Contains(err.Error(), "read-only file system") || f.execArgv != nil {
		t.Fatalf("err = %v argv = %v", err, f.execArgv)
	}
	want := []string{"disable --now " + herdrservice.UnitName, "daemon-reload"}
	if calls := systemctlCalls(f); !reflect.DeepEqual(calls, want) {
		t.Fatalf("systemctl = %v", calls)
	}
}

func TestHerdrStepChecksTheConfigureFlagsBeforeChangingAnything(t *testing.T) {
	for name, test := range map[string]struct {
		args      []string
		installed bool
	}{
		"remove and select": {[]string{"--remove-herdr", "--supervisor", "herdr"}, true},
		"remove and skip":   {[]string{"--remove-herdr", "--no-herdr"}, true},
		"typo":              {[]string{"--tpyo"}, false},
		"bad supervisor":    {[]string{"--supervisor", "screen"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			f, h := newPackagedFixture(), newFakeHerdrHost()
			if test.installed {
				h.written[herdrservice.UnitPath] = "unit"
				h.written[herdrservice.DropInPath] = "drop-in"
			}
			before := len(h.written)
			if err := runConfigureWithHerdr(t, f, h, "y\n", true, test.args...); err == nil {
				t.Fatal("flags were accepted")
			}
			if len(f.systemctl) != 0 || len(h.removed) != 0 || h.groupAdds != 0 || f.execArgv != nil || strings.Contains(f.output.String(), "[y/N]") {
				t.Fatalf("changed: systemctl=%v removed=%v groups=%d argv=%v output=%s", f.systemctl, h.removed, h.groupAdds, f.execArgv, f.output.String())
			}
			if len(h.written) != before {
				t.Fatalf("written = %v", h.written)
			}
		})
	}
}

func TestRemoveHerdrRefusesAnotherStateDirectory(t *testing.T) {
	f, h := newPackagedFixture(), newFakeHerdrHost()
	h.written[herdrservice.UnitPath] = "unit"
	h.written[herdrservice.DropInPath] = "drop-in"
	h.written[herdrservice.ConfigPath] = "config"
	other := filepath.Join(t.TempDir(), "state")
	err := runConfigureWithHerdr(t, f, h, "", false, "--non-interactive", "--remove-herdr", "--state-dir", other)
	if err == nil || !strings.Contains(err.Error(), "--remove-herdr") || !strings.Contains(err.Error(), other) {
		t.Fatalf("err = %v", err)
	}
	if len(f.systemctl) != 0 || len(h.removed) != 0 || len(h.written) != 3 || f.execArgv != nil {
		t.Fatalf("changed: systemctl=%v removed=%v written=%v argv=%v", f.systemctl, h.removed, h.written, f.execArgv)
	}
}

func TestRemoveHerdrAcceptsThePackagedStateDirectory(t *testing.T) {
	f, h := newPackagedFixture(), newFakeHerdrHost()
	h.written[herdrservice.UnitPath] = "unit"
	if err := runConfigureWithHerdr(t, f, h, "", false, "--non-interactive", "--remove-herdr", "--state-dir", packagedStateDir); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.removed, herdrFiles) {
		t.Fatalf("removed = %v", h.removed)
	}
}

func TestHerdrOfferReadsOnlyTheAnswerLine(t *testing.T) {
	input := strings.NewReader("n\nrest for configure\n")
	answer, err := readAnswerLine(input)
	if err != nil || answer != "n" {
		t.Fatalf("answer = %q, %v", answer, err)
	}
	rest, _ := io.ReadAll(input)
	if string(rest) != "rest for configure\n" {
		t.Fatalf("rest = %q", rest)
	}
}

func TestRemoveHerdrDisablesTheServiceRemovesTheFilesAndKeepsTheGroup(t *testing.T) {
	f, h := newPackagedFixture(), newFakeHerdrHost()
	h.groups[herdrservice.ViewersGroup] = true
	h.written[herdrservice.UnitPath] = "unit"
	h.written[herdrservice.DropInPath] = "drop-in"
	h.written[herdrservice.ConfigPath] = "config"
	if err := runConfigureWithHerdr(t, f, h, "", false, "--non-interactive", "--remove-herdr"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"disable --now " + herdrservice.UnitName, "daemon-reload"}; !reflect.DeepEqual(systemctlCalls(f), want) {
		t.Fatalf("systemctl = %v", systemctlCalls(f))
	}
	if want := []string{herdrservice.UnitPath, herdrservice.DropInPath, herdrservice.ConfigPath}; !reflect.DeepEqual(h.removed, want) {
		t.Fatalf("removed = %v", h.removed)
	}
	if !h.groups[herdrservice.ViewersGroup] {
		t.Fatal("the viewers group was removed")
	}
	if !strings.Contains(f.output.String(), "groupdel "+herdrservice.ViewersGroup) {
		t.Fatalf("output = %s", f.output.String())
	}
	want := []string{f.exe, "configure", "--non-interactive", "--remove-herdr", "--state-dir", packagedStateDir}
	if !reflect.DeepEqual(f.execArgv, want) {
		t.Fatalf("argv = %v", f.execArgv)
	}
}

func TestWriteSystemdFileIsAtomicReadableAndRefusesSymlinks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "meltora-runner.service.d", "herdr.conf")
	if err := writeSystemdFile(path, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := writeSystemdFile(path, []byte("two")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	data, _ := os.ReadFile(path)
	if err != nil || info.Mode().Perm() != 0o644 || string(data) != "two" {
		t.Fatalf("file = %v %v %q", info, err, data)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("left temporary files: %v", entries)
	}
	link := filepath.Join(dir, "link.service")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := writeSystemdFile(link, []byte("x")); err == nil {
		t.Fatal("wrote through a symlink")
	}
	if err := removeSystemdFile(path); err != nil {
		t.Fatal(err)
	}
	if err := removeSystemdFile(path); err != nil {
		t.Fatalf("removing a missing file failed: %v", err)
	}
}

func TestRemoveHerdrWithoutTheServiceOnlyResetsTheSupervisor(t *testing.T) {
	f, h := newPackagedFixture(), newFakeHerdrHost()
	if err := runConfigureWithHerdr(t, f, h, "", false, "--non-interactive", "--remove-herdr"); err != nil {
		t.Fatal(err)
	}
	if len(f.systemctl) != 0 || len(h.removed) != 0 || f.execArgv == nil {
		t.Fatalf("systemctl=%v removed=%v argv=%v", f.systemctl, h.removed, f.execArgv)
	}
}
