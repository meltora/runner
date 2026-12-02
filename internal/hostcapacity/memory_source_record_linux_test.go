//go:build linux

package hostcapacity

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestRecordedMemorySourceRefusesAFIFOWithoutBlocking(t *testing.T) {
	stateDir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(stateDir, MemorySourceFileName), 0o600); err != nil {
		t.Fatal(err)
	}
	type result struct {
		source MemorySource
		err    error
	}
	done := make(chan result, 1)
	go func() {
		source, err := ReadRecordedMemorySource(stateDir)
		done <- result{source, err}
	}()
	select {
	case got := <-done:
		if got.err == nil || errors.Is(got.err, os.ErrNotExist) {
			t.Fatalf("FIFO record read as %q, err %v", got.source, got.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reading a FIFO record blocked")
	}
}
