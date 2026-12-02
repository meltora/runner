package supportbundle

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

const fakeLongLivedToken = "sk-ant-oat01-FAKEbundle0123456789abcdefghijklmnopq"

func TestCreateLeavesTheProviderLoginOut(t *testing.T) {
	dir := t.TempDir()
	loginDir := filepath.Join(dir, "providers", "claude")
	if err := os.MkdirAll(loginDir, 0o700); err != nil {
		t.Fatal(err)
	}
	login := `{"claudeAiOauth":{"accessToken":"` + fakeLongLivedToken + `","expiresAt":1893456000000,"scopes":["user:inference"]}}`
	if err := os.WriteFile(filepath.Join(loginDir, ".credentials.json"), []byte(login), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "runner-id"), []byte("runner-1"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := Create(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(out) }()
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("runner-1")) {
		t.Fatal("the bundle lost the runner id")
	}
	if bytes.Contains(raw, []byte("sk-ant-")) || bytes.Contains(raw, []byte("FAKEbundle")) || bytes.Contains(raw, []byte(".credentials.json")) {
		t.Fatal("the bundle carries the provider login")
	}
}
