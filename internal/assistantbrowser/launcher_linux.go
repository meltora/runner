//go:build linux

package assistantbrowser

import (
	"context"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"github.com/example/app-runner/internal/cdp"
	"golang.org/x/sys/unix"
)

type chromiumProcess struct {
	cmd      *exec.Cmd
	conn     *cdp.Conn
	exited   chan struct{}
	killOnce sync.Once
	mu       sync.Mutex
	reaped   bool
}

func runnerControls(path string, info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int64(stat.Uid) == int64(os.Geteuid()) {
		return true
	}
	return unix.Faccessat(unix.AT_FDCWD, path, unix.W_OK, unix.AT_EACCESS) == nil
}

func LaunchChromium(spec LaunchSpec, onEvent func(cdp.Event)) (BrowserProcess, error) {
	if err := ValidateChromiumPath(spec.ChromiumPath); err != nil {
		return nil, ErrUnsupportedHost
	}
	childRead, parentWrite, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	parentRead, childWrite, err := os.Pipe()
	if err != nil {
		_ = childRead.Close()
		_ = parentWrite.Close()
		return nil, err
	}
	cmd := &exec.Cmd{Path: spec.ChromiumPath, Args: append([]string{spec.ChromiumPath}, launchArgs(spec)...)}
	cmd.Env = launchEnv(spec.Profile)
	cmd.Dir = spec.Profile.Dir
	cmd.ExtraFiles = []*os.File{childRead, childWrite}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	startErr := cmd.Start()
	_ = childRead.Close()
	_ = childWrite.Close()
	if startErr != nil {
		_ = parentRead.Close()
		_ = parentWrite.Close()
		return nil, startErr
	}
	process := &chromiumProcess{cmd: cmd, exited: make(chan struct{})}
	process.conn = cdp.NewConn(parentRead, parentWrite, onEvent)
	go func() {
		_ = cmd.Wait()
		process.mu.Lock()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		process.reaped = true
		process.mu.Unlock()
		close(process.exited)
		_ = process.conn.Close()
	}()
	go func() {
		select {
		case <-process.conn.Done():
			process.Kill()
		case <-process.exited:
		}
	}()
	return process, nil
}

func (p *chromiumProcess) Call(ctx context.Context, sessionID, method string, params, result any) error {
	return p.conn.Call(ctx, sessionID, method, params, result)
}

func (p *chromiumProcess) Exited() <-chan struct{} {
	return p.exited
}

func (p *chromiumProcess) Kill() {
	p.killOnce.Do(func() {
		p.mu.Lock()
		if !p.reaped {
			_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
		}
		p.mu.Unlock()
		_ = p.conn.Close()
	})
}
