package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/example/app-runner/internal/claudelogin"
	"github.com/example/app-runner/internal/pty"
)

const (
	claudeSetupTokenDeadline   = 15 * time.Minute
	claudeSetupTokenStopWait   = 5 * time.Second
	claudeSetupTokenDrainWait  = 2 * time.Second
	claudeSetupTokenLoginDir   = "/login"
	claudeSetupTokenScratchDir = "/tmp"
	claudeSetupTokenFileName   = ".credentials.json"
	claudeSetupTokenSuccess    = "Long-lived Claude login saved. It is valid for one year."
	claudeSetupTokenClosing    = "Closing the sign-in container. This can take a few seconds, please wait…"
	claudeSetupTokenWait       = "Token received. Closing Claude Code and saving the login; this takes a few seconds, please wait…"
)

var claudeSetupTokenCommand = []string{"claude", "setup-token"}

type setupTokenDependencies struct {
	command    []string
	loginDir   string
	scratchDir string
	stdin      io.Reader
	stdout     io.Writer
	stderr     io.Writer
	now        func() time.Time
	deadline   time.Duration
	signals    <-chan os.Signal
}

type setupTokenOutcome struct {
	token string
	err   error
}

func claudeSetupTokenFailure(stderr io.Writer, reason string) int {
	fmt.Fprintln(stderr, "claude sign-in failed: "+reason)
	return 1
}

func runClaudeSetupToken(args []string, deps setupTokenDependencies) int {
	if len(args) != 0 {
		return claudeSetupTokenFailure(deps.stderr, "the command takes no arguments")
	}
	master, slave, err := pty.Open()
	if err != nil {
		return claudeSetupTokenFailure(deps.stderr, "no terminal could be opened for the sign-in")
	}
	defer func() { _ = master.Close() }()
	restore := attachSetupTokenTerminal(deps.stdin, master)
	defer restore()
	configDir := filepath.Join(deps.scratchDir, "claude-setup")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		_ = slave.Close()
		return claudeSetupTokenFailure(deps.stderr, "the sign-in could not prepare its scratch directory")
	}
	cmd := exec.Command(deps.command[0], deps.command[1:]...) // #nosec G204 -- fixed claude setup-token argv; tests inject a fake command
	cmd.Env = setupTokenEnvironment(deps.scratchDir, configDir)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		_ = slave.Close()
		return claudeSetupTokenFailure(deps.stderr, "Claude Code could not start")
	}
	_ = slave.Close()
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	go func() { _, _ = io.Copy(master, deps.stdin) }()
	terminal := &setupTokenTerminal{out: deps.stdout}
	outcome := make(chan setupTokenOutcome, 1)
	go readSetupToken(master, terminal, outcome)
	timer := time.NewTimer(deps.deadline)
	defer timer.Stop()
	var result setupTokenOutcome
	select {
	case result = <-outcome:
	case <-exited:
		select {
		case result = <-outcome:
		case <-time.After(claudeSetupTokenDrainWait):
			result = setupTokenOutcome{err: claudelogin.ErrSetupTokenNotShown}
		}
	case <-timer.C:
		stopSetupTokenProcess(cmd, exited)
		restore()
		terminal.finish()
		return claudeSetupTokenFailure(deps.stderr, "the sign-in took too long")
	case <-deps.signals:
		stopSetupTokenProcess(cmd, exited)
		restore()
		terminal.finish()
		return claudeSetupTokenFailure(deps.stderr, "the sign-in was cancelled")
	}
	if result.err == nil {
		_, _ = io.WriteString(terminal, "\x1b[0m\r\n"+claudeSetupTokenWait+"\r\n")
	}
	stopSetupTokenProcess(cmd, exited)
	restore()
	terminal.finish()
	switch {
	case errors.Is(result.err, claudelogin.ErrInvalidSetupToken):
		return claudeSetupTokenFailure(deps.stderr, "Claude Code showed a token in an unexpected form")
	case result.err != nil:
		return claudeSetupTokenFailure(deps.stderr, "the sign-in ended without a long-lived token")
	}
	credentials, err := claudelogin.LongLivedCredentials(result.token, deps.now())
	if err != nil {
		return claudeSetupTokenFailure(deps.stderr, "Claude Code showed a token in an unexpected form")
	}
	if err := claudelogin.WriteFileAtomic(deps.loginDir, claudeSetupTokenFileName, credentials, -1); err != nil {
		return claudeSetupTokenFailure(deps.stderr, "the login could not be saved")
	}
	fmt.Fprintln(deps.stdout, "\r\n"+claudeSetupTokenSuccess+"\r\n"+claudeSetupTokenClosing+"\r")
	return 0
}

type setupTokenTerminal struct {
	mu       sync.Mutex
	out      io.Writer
	finished bool
}

func (t *setupTokenTerminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.finished {
		return len(p), nil
	}
	return t.out.Write(p)
}

func (t *setupTokenTerminal) finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.finished {
		return
	}
	t.finished = true
	_, _ = io.WriteString(t.out, "\x1b[0m")
}

func readSetupToken(master io.Reader, stdout io.Writer, outcome chan<- setupTokenOutcome) {
	capture := claudelogin.NewSetupTokenCapture(stdout)
	buffer := make([]byte, 4096)
	for {
		n, err := master.Read(buffer)
		if n > 0 {
			_, _ = capture.Write(buffer[:n])
			if token, tokenErr := capture.Token(); tokenErr == nil {
				outcome <- setupTokenOutcome{token: token}
				return
			}
		}
		if err != nil {
			token, tokenErr := capture.Token()
			outcome <- setupTokenOutcome{token: token, err: tokenErr}
			return
		}
	}
}

func setupTokenEnvironment(scratchDir, configDir string) []string {
	terminal := os.Getenv("TERM")
	if terminal == "" {
		terminal = "xterm-256color"
	}
	return []string{
		"HOME=" + scratchDir,
		"CLAUDE_CONFIG_DIR=" + configDir,
		"TERM=" + terminal,
		"PATH=" + os.Getenv("PATH"),
	}
}

func attachSetupTokenTerminal(stdin io.Reader, master *os.File) func() {
	terminal, ok := stdin.(*os.File)
	if !ok {
		return func() {}
	}
	rows, cols, err := pty.Size(terminal)
	if err != nil {
		return func() {}
	}
	_ = pty.SetSize(master, rows, cols)
	resizes := make(chan os.Signal, 1)
	signal.Notify(resizes, syscall.SIGWINCH)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-resizes:
				if rows, cols, err := pty.Size(terminal); err == nil {
					_ = pty.SetSize(master, rows, cols)
				}
			}
		}
	}()
	restoreMode, err := pty.MakeRaw(terminal)
	restored := false
	return func() {
		if restored {
			return
		}
		restored = true
		signal.Stop(resizes)
		close(done)
		if err == nil {
			_ = restoreMode()
		}
	}
}

func stopSetupTokenProcess(cmd *exec.Cmd, exited <-chan struct{}) {
	select {
	case <-exited:
		return
	default:
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-exited:
	case <-time.After(claudeSetupTokenStopWait):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-exited
	}
}

func cmdClaudeSetupToken(args []string) int {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	return runClaudeSetupToken(args, setupTokenDependencies{
		command:    claudeSetupTokenCommand,
		loginDir:   claudeSetupTokenLoginDir,
		scratchDir: claudeSetupTokenScratchDir,
		stdin:      os.Stdin,
		stdout:     os.Stdout,
		stderr:     os.Stderr,
		now:        time.Now,
		deadline:   claudeSetupTokenDeadline,
		signals:    signals,
	})
}
