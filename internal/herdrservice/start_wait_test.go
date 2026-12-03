package herdrservice

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func startWaitScript(t *testing.T, socketDir string) string {
	t.Helper()
	const prefix = "ExecStartPost=/bin/sh -c '"
	for _, line := range strings.Split(unitTemplate, "\n") {
		if strings.HasPrefix(line, prefix) && strings.HasSuffix(line, "'") {
			script := strings.TrimSuffix(strings.TrimPrefix(line, prefix), "'")
			if strings.Contains(script, "'") {
				t.Fatalf("the start wait holds a nested quote: %s", script)
			}
			script = strings.ReplaceAll(strings.ReplaceAll(script, "$$", "$"), "%%", "%")
			return strings.ReplaceAll(script, SocketDir, socketDir)
		}
	}
	t.Fatal("the unit has no ExecStartPost start wait")
	return ""
}

func shortSocketDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "herdr-wait-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func listenWithMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	chmodSocket(t, path, mode)
}

func chmodSocket(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func expectStillWaiting(t *testing.T, done chan error, reason string) {
	t.Helper()
	time.Sleep(300 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("the start wait ended %s: %v", reason, err)
	default:
	}
}

func runStartWait(t *testing.T, dir string, mainPID int) (*exec.Cmd, chan error) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the start wait runs under systemd with GNU stat")
	}
	cmd := exec.Command("/bin/sh", "-c", startWaitScript(t, dir))
	cmd.Env = append(os.Environ(), "MAINPID="+strconv.Itoa(mainPID))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	return cmd, done
}

func TestStartWaitWaitsForBothSocketsAndOpensThemToTheGroup(t *testing.T) {
	dir := shortSocketDir(t)
	_, done := runStartWait(t, dir, os.Getpid())
	expectStillWaiting(t, done, "before herdr made its sockets")
	sockets := []string{filepath.Join(dir, "herdr.sock"), filepath.Join(dir, "herdr-client.sock")}
	for _, socket := range sockets {
		listenWithMode(t, socket, 0o770)
	}
	expectStillWaiting(t, done, "before herdr set its own socket mode")
	chmodSocket(t, sockets[0], 0o600)
	expectStillWaiting(t, done, "before herdr set the client socket mode")
	chmodSocket(t, sockets[1], 0o600)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("start wait failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the start wait did not finish once both sockets existed")
	}
	for _, name := range []string{"herdr.sock", "herdr-client.sock"} {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o660 {
			t.Fatalf("%s mode = %04o", name, info.Mode().Perm())
		}
	}
}

func TestStartWaitFailsWhenHerdrExits(t *testing.T) {
	dir := shortSocketDir(t)
	gone := exec.Command("/bin/true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	listenWithMode(t, filepath.Join(dir, "herdr.sock"), 0o600)
	_, done := runStartWait(t, dir, gone.Process.Pid)
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("the start wait succeeded although herdr had exited")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the start wait kept waiting for a herdr that had exited")
	}
}

func TestStartWaitIsBounded(t *testing.T) {
	script := startWaitScript(t, SocketDir)
	if !strings.Contains(script, `[ "$i" -le 100 ] || exit 1`) || !strings.Contains(script, "sleep 0.1") {
		t.Fatalf("the start wait has no bound: %s", script)
	}
}
