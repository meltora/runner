package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/example/app-runner/internal/isolation"
)

func TestDockerDaemonRefusalNamesTheUnsupportedMode(t *testing.T) {
	for name, test := range map[string]struct {
		info isolation.DockerInfo
		goos string
		want string
	}{
		"unavailable":          {isolation.DockerInfo{}, "linux", "requires an available rootless Docker daemon"},
		"rootful linux":        {isolation.DockerInfo{Available: true}, "linux", "requires an available rootless Docker daemon"},
		"userns-remap":         {isolation.DockerInfo{Available: true, UsernsRemap: true}, "linux", "userns-remap Docker daemons are not supported yet"},
		"rootless":             {isolation.DockerInfo{Available: true, Rootless: true}, "linux", ""},
		"docker desktop macOS": {isolation.DockerInfo{Available: true}, "darwin", ""},
	} {
		t.Run(name, func(t *testing.T) {
			err := dockerDaemonRefusal(test.info, test.goos)
			if test.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("err = %v, want %q", err, test.want)
			}
		})
	}
}

func TestResolveDockerJobUserBuildsOwnershipOnlyForRootless(t *testing.T) {
	stateDir := t.TempDir()
	cfg := enrolledRestrictedDockerConfig(t)
	cfg.StateDir = stateDir
	var gotImage, gotRunner string
	resolveDockerUserMapping = func(_ context.Context, image, runnerID string) (isolation.UserMapping, error) {
		gotImage, gotRunner = image, runnerID
		return testRootlessMapping, nil
	}
	t.Cleanup(func() { resolveDockerUserMapping = isolation.ResolveUserMapping })
	mapping, ownership, err := resolveDockerJobUser(cfg, "runner-1")
	if err != nil {
		t.Fatal(err)
	}
	docker, ok := ownership.(isolation.DockerOwnership)
	if mapping != testRootlessMapping || !ok || docker.Mapping != testRootlessMapping || docker.Image != cfg.JobImage || docker.StateDir != stateDir {
		t.Fatalf("mapping=%+v ownership=%+v", mapping, ownership)
	}
	if gotImage != cfg.JobImage || gotRunner != "runner-1" {
		t.Fatalf("resolved with image %q runner %q", gotImage, gotRunner)
	}
	resolveDockerUserMapping = func(context.Context, string, string) (isolation.UserMapping, error) {
		return testIdentityMapping, nil
	}
	mapping, ownership, err = resolveDockerJobUser(cfg, "runner-1")
	if err != nil || mapping != testIdentityMapping || ownership != nil {
		t.Fatalf("identity mapping=%+v ownership=%+v err=%v", mapping, ownership, err)
	}
}

func withRunnerHelper(t *testing.T, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "meltora-runner")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	runnerHelperExecutable = func() (string, error) { return path, nil }
	t.Cleanup(func() { runnerHelperExecutable = nil })
	return path
}

func TestResolveDockerJobUserRefusesAHelperTheJobUserCannotRun(t *testing.T) {
	cfg := enrolledRestrictedDockerConfig(t)
	resolveDockerUserMapping = func(context.Context, string, string) (isolation.UserMapping, error) {
		return testRootlessMapping, nil
	}
	t.Cleanup(func() { resolveDockerUserMapping = isolation.ResolveUserMapping })
	for _, mode := range []os.FileMode{0o700, 0o750, 0o644} {
		path := withRunnerHelper(t, mode)
		_, _, err := resolveDockerJobUser(cfg, "runner-1")
		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "cannot be run by the job user") {
			t.Fatalf("mode %04o: err = %v", mode, err)
		}
	}
	withRunnerHelper(t, 0o755)
	if _, ownership, err := resolveDockerJobUser(cfg, "runner-1"); err != nil || ownership == nil {
		t.Fatalf("ownership=%v err=%v", ownership, err)
	}
	resolveDockerUserMapping = func(context.Context, string, string) (isolation.UserMapping, error) {
		return testIdentityMapping, nil
	}
	withRunnerHelper(t, 0o700)
	if _, _, err := resolveDockerJobUser(cfg, "runner-1"); err != nil {
		t.Fatalf("identity mapping refused an unused helper: %v", err)
	}
}

func TestNewRefusesAHelperTheJobUserCannotRun(t *testing.T) {
	installMappingDocker(t, rootlessMapOutput())
	path := withRunnerHelper(t, 0o700)
	_, err := New(enrolledRestrictedDockerConfig(t), nil)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "chmod 0755") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveDockerJobUserRefusesWithTheReason(t *testing.T) {
	cfg := enrolledRestrictedDockerConfig(t)
	for _, reason := range []error{isolation.ErrHostRoot, errors.New("the daemon's subordinate id range does not map the job user 10001")} {
		resolveDockerUserMapping = func(context.Context, string, string) (isolation.UserMapping, error) {
			return isolation.UserMapping{}, reason
		}
		_, _, err := resolveDockerJobUser(cfg, "runner-1")
		if err == nil || !strings.Contains(err.Error(), reason.Error()) {
			t.Fatalf("err = %v, want reason %q", err, reason)
		}
	}
	resolveDockerUserMapping = isolation.ResolveUserMapping
}

func installMappingDocker(t *testing.T, mapOutput string) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls")
	script := `#!/bin/sh
set -eu
echo "$1" >> '` + logPath + `'
case "$1" in
  info)
    if [ "$(grep -cx info '` + logPath + `')" -le "${FAKE_DOCKER_INFO_FAILURES:-0}" ]; then
      echo 'Cannot connect to the Docker daemon' >&2
      exit 1
    fi
    echo '{"ServerVersion":"test","Driver":"overlay2","SecurityOptions":["name=rootless"]}' ;;
  network) echo '` + restrictedNetworkJSON("bridge", "local", "true", "local-dev-egress-not-enforced") + `' ;;
  ps) exit 0 ;;
  rm) exit 0 ;;
  image)
    if [ -e '` + logPath + `.image-missing' ] && ! grep -qx pull '` + logPath + `'; then
      echo 'No such image' >&2
      exit 1
    fi ;;
  pull)
    if [ -e '` + logPath + `.pull-hangs' ]; then
      exec sleep 60
    fi ;;
  run)
    case " $* " in
      *" --pull=never "*) ;;
      *) echo 'Unable to find image locally; pulling inside a probe' >&2; exit 125 ;;
    esac
    printf '%b' "` + mapOutput + `" ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	return logPath
}

func rootlessMapOutput() string {
	return `         0 ` + strconv.Itoa(os.Getuid()) + `          1\n         1     100000      65536\n--\n         0 ` + strconv.Itoa(os.Getgid()) + `          1\n         1     100000      65536\n--\n10001\n10001\n`
}

func TestNewResolvesTheRootlessJobUserAfterContainerCleanupAndReclaimsLeftovers(t *testing.T) {
	logPath := installMappingDocker(t, rootlessMapOutput())
	cfg := enrolledRestrictedDockerConfig(t)
	leftover := filepath.Join(cfg.StateDir, "check-homes", "home-1")
	if err := os.MkdirAll(leftover, 0o700); err != nil {
		t.Fatal(err)
	}
	d, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeConstructedDaemon(d)
	if d.userMapping.Mode != isolation.UserMappingRootless || d.userMapping.User() != "10001:10001" || d.ownership == nil {
		t.Fatalf("mapping=%+v ownership=%v", d.userMapping, d.ownership)
	}
	calls, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(strings.Fields(string(calls)), " "); got != "info network ps image run run" {
		t.Fatalf("docker calls = %q", got)
	}
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Fatalf("leftover check home survived start: %v", err)
	}
}

func TestNewPullsAMissingJobImageExplicitlyBeforeTheProbes(t *testing.T) {
	logPath := installMappingDocker(t, rootlessMapOutput())
	if err := os.WriteFile(logPath+".image-missing", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := New(enrolledRestrictedDockerConfig(t), nil)
	if err != nil {
		t.Fatalf("start refused a job image that was not pulled yet: %v", err)
	}
	defer closeConstructedDaemon(d)
	calls, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(strings.Fields(string(calls)), " "); got != "info network ps image pull run" {
		t.Fatalf("docker calls = %q", got)
	}
}

func TestNewRefusesWithTheReasonWhenTheJobImagePullFails(t *testing.T) {
	installMappingDocker(t, rootlessMapOutput())
	ensureJobImage = func(context.Context, string, func(string)) (bool, error) {
		return false, errors.New("pull the job image x: denied")
	}
	t.Cleanup(func() { ensureJobImage = isolation.EnsureJobImage })
	_, err := New(enrolledRestrictedDockerConfig(t), nil)
	if err == nil || !strings.Contains(err.Error(), "prepare the job image") || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewWaitsForARootlessDockerDaemonThatIsStillStarting(t *testing.T) {
	logPath := installMappingDocker(t, rootlessMapOutput())
	t.Setenv("FAKE_DOCKER_INFO_FAILURES", "2")
	d, err := New(enrolledRestrictedDockerConfig(t), nil)
	if err != nil {
		t.Fatalf("start refused while the Docker API was still starting: %v", err)
	}
	defer closeConstructedDaemon(d)
	calls, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(calls), "info\n"); got != 3 {
		t.Fatalf("docker info ran %d times, want 3: %q", got, calls)
	}
}

func TestNewRefusesAnUnsupportedJobUserMapping(t *testing.T) {
	installMappingDocker(t, `         0     100000      65536\n--\n         0     100000      65536\n--\n10001\n10001\n`)
	_, err := New(enrolledRestrictedDockerConfig(t), nil)
	if err == nil || !strings.Contains(err.Error(), "userns-remap daemons are not supported yet") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewContextStopsWaitingForDockerWhenTheStartIsCancelled(t *testing.T) {
	logPath := installMappingDocker(t, rootlessMapOutput())
	t.Setenv("FAKE_DOCKER_INFO_FAILURES", "1000")
	assertCancelledStartReturnsPromptly(t, logPath, "info")
}

func TestNewContextKillsTheJobImagePullWhenTheStartIsCancelled(t *testing.T) {
	logPath := installMappingDocker(t, rootlessMapOutput())
	for _, marker := range []string{".image-missing", ".pull-hangs"} {
		if err := os.WriteFile(logPath+marker, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	assertCancelledStartReturnsPromptly(t, logPath, "pull")
}

func assertCancelledStartReturnsPromptly(t *testing.T, logPath, cancelAfter string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reached := make(chan bool, 1)
	go func() {
		reached <- waitForDockerCall(logPath, cancelAfter)
		cancel()
	}()
	started := time.Now()
	_, err := NewContext(ctx, enrolledRestrictedDockerConfig(t), nil)
	elapsed := time.Since(started)
	if !<-reached {
		t.Fatalf("docker %s never ran; err = %v", cancelAfter, err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the start cancellation", err)
	}
	if elapsed > 15*time.Second {
		t.Fatalf("start returned %s after it began, not promptly after the cancellation", elapsed)
	}
	calls, readErr := os.ReadFile(logPath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if slices.Contains(strings.Fields(string(calls)), "run") {
		t.Fatalf("a probe container ran after the start was cancelled: %q", calls)
	}
}

func waitForDockerCall(logPath, call string) bool {
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if calls, err := os.ReadFile(logPath); err == nil && slices.Contains(strings.Fields(string(calls)), call) {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}
