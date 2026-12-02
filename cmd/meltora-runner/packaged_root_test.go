package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakeFileInfo struct {
	fs.FileInfo
	dir bool
}

func (f fakeFileInfo) IsDir() bool { return f.dir }
func (f fakeFileInfo) Mode() fs.FileMode {
	if f.dir {
		return fs.ModeDir
	}
	return 0
}

type packagedFixture struct {
	euid       int
	exe        string
	files      map[string]bool
	dropIn     string
	execArgv   []string
	execEnv    []string
	runArgv    [][]string
	runErr     error
	systemctl  [][]string
	states     []string
	enableErr  error
	output     bytes.Buffer
	sleepCalls int
}

func newPackagedFixture() *packagedFixture {
	return &packagedFixture{
		euid:   0,
		exe:    "/opt/meltora-runner/versions/0.5.1/meltora-runner",
		files:  map[string]bool{packagedStateDir: true},
		dropIn: "[Service]\nEnvironment=XDG_RUNTIME_DIR=/run/user/995\nEnvironment=DOCKER_HOST=unix:///run/user/995/docker.sock\nEnvironment=OTHER=x\n",
	}
}

func (f *packagedFixture) deps() packagedRootDependencies {
	return packagedRootDependencies{
		host: packagedHost{
			geteuid:    func() int { return f.euid },
			executable: func() (string, error) { return f.exe, nil },
			lookup: func(name string) (serviceAccount, error) {
				if name != packagedServiceUser {
					return serviceAccount{}, errors.New("unknown user")
				}
				return serviceAccount{uid: 995, gid: 991, groups: []int{991}}, nil
			},
			stat: func(path string) (fs.FileInfo, error) {
				dir, ok := f.files[path]
				if !ok {
					return nil, os.ErrNotExist
				}
				return fakeFileInfo{dir: dir}, nil
			},
			readFile: func(path string) ([]byte, error) {
				if path == packagedDockerDropIn && f.dropIn != "" {
					return []byte(f.dropIn), nil
				}
				return nil, os.ErrNotExist
			},
			getenv: func(name string) string {
				if name == "TERM" {
					return "xterm"
				}
				return ""
			},
		},
		execAs: func(_ packagedInstall, argv, env []string) error {
			f.execArgv, f.execEnv = argv, env
			return nil
		},
		runAs: func(_ packagedInstall, argv, _ []string) error {
			f.runArgv = append(f.runArgv, argv)
			return f.runErr
		},
		systemctl: func(args ...string) (string, error) {
			f.systemctl = append(f.systemctl, args)
			if args[0] == "is-active" {
				if len(f.states) == 0 {
					return "inactive", errors.New("exit status 3")
				}
				state := f.states[0]
				f.states = f.states[1:]
				return state, nil
			}
			if args[0] == "enable" && len(args) > 2 {
				return "", f.enableErr
			}
			return "", nil
		},
		sleep:         func(time.Duration) { f.sleepCalls++ },
		output:        &f.output,
		startDeadline: 5 * time.Second,
	}
}

func TestPackagedRootCommandSkipsWhenNotRoot(t *testing.T) {
	f := newPackagedFixture()
	f.euid = 1000
	handled, err := runPackagedRootCommand([]string{"enroll"}, f.deps())
	if handled || err != nil || f.execArgv != nil {
		t.Fatalf("handled=%v err=%v argv=%v", handled, err, f.execArgv)
	}
}

func TestPackagedRootCommandSkipsOutsideThePackagedInstall(t *testing.T) {
	for name, mutate := range map[string]func(*packagedFixture){
		"binary elsewhere": func(f *packagedFixture) { f.exe = "/home/dev/bin/meltora-runner" },
		"no state dir":     func(f *packagedFixture) { delete(f.files, packagedStateDir) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newPackagedFixture()
			mutate(f)
			handled, err := runPackagedRootCommand([]string{"configure"}, f.deps())
			if handled || err != nil {
				t.Fatalf("handled=%v err=%v", handled, err)
			}
		})
	}
}

func TestPackagedRootCommandRecognisesTheSystemPackageBinary(t *testing.T) {
	f := newPackagedFixture()
	f.exe = "/usr/bin/meltora-runner"
	handled, err := runPackagedRootCommand([]string{"configure"}, f.deps())
	if !handled || err != nil {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
	if len(f.execArgv) == 0 || f.execArgv[0] != "/usr/bin/meltora-runner" {
		t.Fatalf("exec argv = %v", f.execArgv)
	}
}

func TestPackagedRootCommandIgnoresOtherCommands(t *testing.T) {
	f := newPackagedFixture()
	for _, command := range []string{"version", "help", "auto-update", "mcp-serve"} {
		if handled, _ := runPackagedRootCommand([]string{command}, f.deps()); handled {
			t.Fatalf("%s was handled", command)
		}
	}
}

func TestPackagedRootEnrollRunsAsTheServiceUserWithThePackagedStateDir(t *testing.T) {
	f := newPackagedFixture()
	handled, err := runPackagedRootCommand([]string{"enroll"}, f.deps())
	if !handled || err != nil {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
	want := []string{f.exe, "enroll", "--state-dir", packagedStateDir}
	if !reflect.DeepEqual(f.execArgv, want) {
		t.Fatalf("argv = %v, want %v", f.execArgv, want)
	}
	wantEnv := []string{
		"PATH=" + packagedServicePath, "HOME=" + packagedHome, "USER=meltora-runner", "LOGNAME=meltora-runner",
		"TERM=xterm", "XDG_RUNTIME_DIR=/run/user/995", "DOCKER_HOST=unix:///run/user/995/docker.sock",
	}
	if !reflect.DeepEqual(f.execEnv, wantEnv) {
		t.Fatalf("env = %v, want %v", f.execEnv, wantEnv)
	}
}

func TestPackagedRootCommandKeepsAnExplicitStateDir(t *testing.T) {
	f := newPackagedFixture()
	if _, err := runPackagedRootCommand([]string{"configure", "--state-dir", "/srv/runner"}, f.deps()); err != nil {
		t.Fatal(err)
	}
	want := []string{f.exe, "configure", "--state-dir", "/srv/runner"}
	if !reflect.DeepEqual(f.execArgv, want) {
		t.Fatalf("argv = %v, want %v", f.execArgv, want)
	}
}

func TestPackagedRootDoctorFollowsTheServiceUnit(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		configured bool
		want       []string
	}{
		{"before configure", nil, false, []string{"doctor", "--config", packagedConfigFile}},
		{"after configure", nil, true, []string{"doctor", "--state-dir", packagedStateDir}},
		{"with url", []string{"--url", "https://meltora.dev"}, false, []string{"doctor", "--url", "https://meltora.dev", "--state-dir", packagedStateDir}},
		{"explicit config", []string{"--config", "/etc/x.yaml"}, true, []string{"doctor", "--config", "/etc/x.yaml"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newPackagedFixture()
			if tc.configured {
				f.files[packagedStateDir+"/runner.local.yaml"] = false
			}
			if _, err := runPackagedRootCommand(append([]string{"doctor"}, tc.args...), f.deps()); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(f.execArgv[1:], tc.want) {
				t.Fatalf("argv = %v, want %v", f.execArgv[1:], tc.want)
			}
		})
	}
}

func TestPackagedRootStartRunsDoctorThenStartsTheService(t *testing.T) {
	f := newPackagedFixture()
	f.files[packagedStateDir+"/runner.local.yaml"] = false
	f.states = []string{"inactive", "activating", "active"}
	handled, err := runPackagedRootCommand([]string{"start"}, f.deps())
	if !handled || err != nil {
		t.Fatalf("handled=%v err=%v output=%s", handled, err, f.output.String())
	}
	if want := [][]string{{f.exe, "doctor", "--state-dir", packagedStateDir}}; !reflect.DeepEqual(f.runArgv, want) {
		t.Fatalf("doctor argv = %v", f.runArgv)
	}
	if !containsCall(f.systemctl, "enable", "--now", packagedServiceUnit) {
		t.Fatalf("systemctl calls = %v", f.systemctl)
	}
	if !strings.Contains(f.output.String(), "The runner is running") {
		t.Fatalf("output = %s", f.output.String())
	}
}

func TestPackagedRootStartStopsWhenDoctorFails(t *testing.T) {
	f := newPackagedFixture()
	f.runErr = errors.New("exit status 1")
	_, err := runPackagedRootCommand([]string{"start"}, f.deps())
	if !errors.Is(err, errPackagedStartChecks) {
		t.Fatalf("err = %v", err)
	}
	if len(f.systemctl) != 0 {
		t.Fatalf("systemctl ran after a failed doctor: %v", f.systemctl)
	}
	out := f.output.String()
	if !strings.Contains(out, "sudo meltora-runner start") || !strings.Contains(out, "sudo meltora-runner enroll") {
		t.Fatalf("output = %s", out)
	}
}

func TestPackagedRootStartReportsAServiceThatFails(t *testing.T) {
	f := newPackagedFixture()
	f.states = []string{"inactive", "activating", "failed"}
	_, err := runPackagedRootCommand([]string{"start"}, f.deps())
	if err == nil || !strings.Contains(err.Error(), "journalctl -u meltora-runner.service") {
		t.Fatalf("err = %v", err)
	}
}

func TestPackagedRootStartTimesOut(t *testing.T) {
	f := newPackagedFixture()
	f.states = []string{"inactive", "activating", "activating", "activating", "activating", "activating", "activating"}
	_, err := runPackagedRootCommand([]string{"start"}, f.deps())
	if err == nil || !strings.Contains(err.Error(), "still starting") {
		t.Fatalf("err = %v", err)
	}
}

func TestPackagedRootStartLeavesARunningServiceAlone(t *testing.T) {
	f := newPackagedFixture()
	f.states = []string{"active"}
	if _, err := runPackagedRootCommand([]string{"start"}, f.deps()); err != nil {
		t.Fatal(err)
	}
	if containsCall(f.systemctl, "enable", "--now", packagedServiceUnit) {
		t.Fatalf("restarted a running service: %v", f.systemctl)
	}
	if !strings.Contains(f.output.String(), "already running") {
		t.Fatalf("output = %s", f.output.String())
	}
}

func TestPackagedRootStartRejectsFlags(t *testing.T) {
	f := newPackagedFixture()
	handled, err := runPackagedRootCommand([]string{"start", "--config", "/etc/meltora-runner/config.yaml"}, f.deps())
	if !handled || err == nil || f.runArgv != nil {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
}

func TestDockerDropInEnvironmentKeepsOnlyTheDockerVariables(t *testing.T) {
	got := dockerDropInEnvironment([]byte("[Service]\nEnvironment=DOCKER_HOST=unix:///x\nEnvironment=SECRET=y\nBindPaths=-/run/user/1\n"))
	if !reflect.DeepEqual(got, []string{"DOCKER_HOST=unix:///x"}) {
		t.Fatalf("got %v", got)
	}
}

func containsCall(calls [][]string, want ...string) bool {
	for _, call := range calls {
		if reflect.DeepEqual(call, want) {
			return true
		}
	}
	return false
}
