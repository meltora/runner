package herdrservice

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
)

func fakeInspector(entries map[string]FileStatus) Inspector {
	return func(path string) (FileStatus, error) {
		status, ok := entries[path]
		if !ok {
			return FileStatus{}, fs.ErrNotExist
		}
		return status, nil
	}
}

func safeTree() map[string]FileStatus {
	return map[string]FileStatus{
		"/":                    {Mode: fs.ModeDir | 0o755},
		"/usr":                 {Mode: fs.ModeDir | 0o755},
		"/usr/local":           {Mode: fs.ModeDir | 0o755},
		"/usr/local/bin":       {Mode: fs.ModeDir | 0o755},
		"/usr/local/bin/herdr": {Mode: 0o755},
	}
}

func TestCheckBinaryAcceptsARootOwnedExecutable(t *testing.T) {
	if err := CheckBinary("/usr/local/bin/herdr", fakeInspector(safeTree())); err != nil {
		t.Fatal(err)
	}
}

func TestCheckBinaryRefusesUnsafeFiles(t *testing.T) {
	for name, test := range map[string]struct {
		path   string
		change func(map[string]FileStatus)
		detail string
	}{
		"missing":             {"/usr/local/bin/herdr", func(m map[string]FileStatus) { delete(m, "/usr/local/bin/herdr") }, "not found"},
		"relative":            {"herdr", nil, "absolute"},
		"unsafe characters":   {"/usr/local/bin/her dr", nil, "characters"},
		"not root owned":      {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local/bin/herdr"] = FileStatus{Mode: 0o755, UID: 1000} }, "owned by root"},
		"group writable":      {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local/bin/herdr"] = FileStatus{Mode: 0o775} }, "writable"},
		"world writable":      {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local/bin/herdr"] = FileStatus{Mode: 0o757} }, "writable"},
		"not executable":      {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local/bin/herdr"] = FileStatus{Mode: 0o644} }, "executable"},
		"owner only":          {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local/bin/herdr"] = FileStatus{Mode: 0o750} }, "every user"},
		"parent closed":       {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local"] = FileStatus{Mode: fs.ModeDir | 0o750} }, "every user"},
		"directory":           {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local/bin/herdr"] = FileStatus{Mode: fs.ModeDir | 0o755} }, "regular file"},
		"symlink":             {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local/bin/herdr"] = FileStatus{Mode: fs.ModeSymlink | 0o777} }, "regular file"},
		"parent user owned":   {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local/bin"] = FileStatus{Mode: fs.ModeDir | 0o755, UID: 1000} }, "/usr/local/bin"},
		"parent world write":  {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local"] = FileStatus{Mode: fs.ModeDir | 0o777} }, "/usr/local"},
		"parent group write":  {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr"] = FileStatus{Mode: fs.ModeDir | 0o775} }, "/usr"},
		"parent missing":      {"/usr/local/bin/herdr", func(m map[string]FileStatus) { delete(m, "/usr/local") }, "/usr/local"},
		"parent not a folder": {"/usr/local/bin/herdr", func(m map[string]FileStatus) { m["/usr/local"] = FileStatus{Mode: 0o755} }, "/usr/local"},
	} {
		t.Run(name, func(t *testing.T) {
			tree := safeTree()
			if test.change != nil {
				test.change(tree)
			}
			err := CheckBinary(test.path, fakeInspector(tree))
			if err == nil || !strings.Contains(err.Error(), test.detail) {
				t.Fatalf("error = %v, want %q", err, test.detail)
			}
		})
	}
}

func rootOwnedTree(binary string) map[string]FileStatus {
	tree := map[string]FileStatus{binary: {Mode: 0o755}}
	for dir := path.Dir(binary); ; dir = path.Dir(dir) {
		tree[dir] = FileStatus{Mode: fs.ModeDir | 0o755}
		if dir == "/" {
			return tree
		}
	}
}

func TestCheckBinaryRefusesFoldersTheServiceCannotSee(t *testing.T) {
	for _, binary := range []string{"/home/shared/herdr", "/home/herdr", "/root/bin/herdr", "/run/user/0/herdr", "/run/user/1000/bin/herdr"} {
		t.Run(binary, func(t *testing.T) {
			err := CheckBinary(binary, fakeInspector(rootOwnedTree(binary)))
			if err == nil || !strings.Contains(err.Error(), "hides") {
				t.Fatalf("error = %v", err)
			}
		})
	}
	for _, binary := range []string{"/homebrew/bin/herdr", "/opt/root/herdr", "/run/herdr/herdr", "/usr/local/bin/herdr"} {
		t.Run(binary, func(t *testing.T) {
			if err := CheckBinary(binary, fakeInspector(rootOwnedTree(binary))); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCheckBinaryReportsInspectionErrors(t *testing.T) {
	failing := func(string) (FileStatus, error) { return FileStatus{}, errors.New("permission denied") }
	if err := CheckBinary("/usr/local/bin/herdr", failing); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("error = %v", err)
	}
}

func TestSystemInspectorReadsOwnerAndMode(t *testing.T) {
	status, err := SystemInspector("/")
	if err != nil {
		t.Fatal(err)
	}
	if !status.Mode.IsDir() || status.UID != 0 {
		t.Fatalf("/ = %+v", status)
	}
	file := t.TempDir() + "/f"
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	status, err = SystemInspector(file)
	if err != nil || status.UID != os.Geteuid() || status.Mode.Perm() != 0o600 {
		t.Fatalf("file = %+v, %v", status, err)
	}
}
