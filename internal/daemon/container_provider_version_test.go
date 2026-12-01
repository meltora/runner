package daemon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContainerProviderVersionNeverPullsTheJobImage(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
case " $* " in
  *" --pull=never "*) echo "codex-cli 1.2.3" ;;
  *) echo "Unable to find image locally" >&2; exit 125 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	output, err := runContainerProviderVersion(context.Background(), "registry.example.test/job@sha256:abc", "codex")
	if err != nil || !strings.Contains(output, "codex-cli 1.2.3") {
		t.Fatalf("output=%q err=%v", output, err)
	}
}
