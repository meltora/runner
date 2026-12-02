package pty

import (
	"bytes"
	"io"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestOpenRunsAProcessOnTheTerminalWithTheGivenSize(t *testing.T) {
	master, slave, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = master.Close() }()
	if err := SetSize(master, 30, 100); err != nil {
		t.Fatal(err)
	}
	rows, cols, err := Size(slave)
	if err != nil || rows != 30 || cols != 100 {
		t.Fatalf("Size = %d %d %v", rows, cols, err)
	}
	cmd := exec.Command("sh", "-c", "stty size; test -t 0 && printf 'tty-ok'")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = slave.Close()
	var out bytes.Buffer
	_, _ = io.Copy(&out, master)
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait: %v, output %q", err, out.String())
	}
	if !strings.Contains(out.String(), "30 100") || !strings.Contains(out.String(), "tty-ok") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestMakeRawAndRestore(t *testing.T) {
	master, slave, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = master.Close(); _ = slave.Close() }()
	before, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	if before.Lflag&(unix.ECHO|unix.ICANON) == 0 {
		t.Fatal("a new terminal is already raw")
	}
	restore, err := MakeRaw(slave)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	if raw.Lflag&(unix.ECHO|unix.ICANON|unix.ISIG) != 0 || raw.Oflag&unix.OPOST != 0 {
		t.Fatalf("termios after MakeRaw = %+v", raw)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	after, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	if *after != *before {
		t.Fatalf("restore left %+v, want %+v", after, before)
	}
	if _, _, err := Size(master); err != nil {
		t.Fatal(err)
	}
}
