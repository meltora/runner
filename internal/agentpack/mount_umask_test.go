//go:build linux

package agentpack

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func requireReadOnlyView(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := os.Lstat(name)
		if err != nil {
			return err
		}
		want := fs.FileMode(0o444)
		if info.IsDir() {
			want = 0o555
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s mode=%o, want %o", name, info.Mode().Perm(), want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMountAuthenticatedArchiveKeepsViewModesUnderRestrictiveUmask(t *testing.T) {
	archive := mountableArchive(t, "claude-code")
	destination := filepath.Join(t.TempDir(), "job-view")
	writableCleanup(t, destination)
	previous := syscall.Umask(0o077)
	_, err := MountAuthenticatedArchiveWithPolicy(bytes.NewReader(archive), destination, MountPolicy{})
	syscall.Umask(previous)
	if err != nil {
		t.Fatal(err)
	}
	requireReadOnlyView(t, destination)
}

func TestVerifyAndMountKeepsViewModesUnderRestrictiveUmask(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	archive, digest := makePack(t, key)
	destination := t.TempDir()
	writableCleanup(t, destination)
	previous := syscall.Umask(0o077)
	_, err := VerifyAndMount(bytes.NewReader(archive), digest, &key.PublicKey, destination)
	syscall.Umask(previous)
	if err != nil {
		t.Fatal(err)
	}
	requireReadOnlyView(t, destination)
}
