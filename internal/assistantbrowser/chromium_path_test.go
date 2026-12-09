package assistantbrowser

import (
	"errors"
	"os"
	"testing"
)

type fakePathNode struct {
	kind        pathKind
	executable  bool
	runnerOwned bool
	writable    bool
	link        string
}

type fakePathTree map[string]fakePathNode

func (tree fakePathTree) host() chromiumPathHost {
	return chromiumPathHost{
		inspect: func(path string) (pathEntry, error) {
			node, ok := tree[path]
			if !ok {
				return pathEntry{}, os.ErrNotExist
			}
			return pathEntry{kind: node.kind, executable: node.executable, runnerControls: node.runnerOwned || node.writable}, nil
		},
		readlink: func(path string) (string, error) {
			node, ok := tree[path]
			if !ok || node.kind != pathSymlink {
				return "", errors.New("not a link")
			}
			return node.link, nil
		},
	}
}

func rootDir() fakePathNode                { return fakePathNode{kind: pathDirectory} }
func rootBinary() fakePathNode             { return fakePathNode{kind: pathRegular, executable: true} }
func symlinkTo(target string) fakePathNode { return fakePathNode{kind: pathSymlink, link: target} }

func safeChromiumTree() fakePathTree {
	return fakePathTree{
		"/":                      rootDir(),
		"/usr":                   rootDir(),
		"/usr/bin":               rootDir(),
		"/usr/bin/chromium":      rootBinary(),
		"/opt":                   rootDir(),
		"/opt/google":            rootDir(),
		"/opt/google/chrome":     rootDir(),
		"/opt/google/chrome/gc":  rootBinary(),
		"/etc":                   rootDir(),
		"/etc/alternatives":      rootDir(),
		"/etc/alternatives/gc":   symlinkTo("/opt/google/chrome/gc"),
		"/usr/bin/google-chrome": symlinkTo("../../etc/alternatives/gc"),
		"/home":                  rootDir(),
		"/home/runner":           {kind: pathDirectory, runnerOwned: true, writable: true},
	}
}

func (tree fakePathTree) with(path string, node fakePathNode) fakePathTree {
	next := make(fakePathTree, len(tree)+1)
	for key, value := range tree {
		next[key] = value
	}
	next[path] = node
	return next
}

func TestChromiumPathAcceptsARootOwnedBinaryInRootOwnedDirectories(t *testing.T) {
	for path, want := range map[string]string{
		"/usr/bin/chromium":        "/usr/bin/chromium",
		"/usr/bin/google-chrome":   "/opt/google/chrome/gc",
		"/usr/bin/../bin/chromium": "/usr/bin/chromium",
	} {
		resolved, err := resolveChromiumPath(path, safeChromiumTree().host())
		if err != nil || resolved != want {
			t.Fatalf("%s: resolved %q err %v", path, resolved, err)
		}
	}
}

func TestChromiumPathRefusesABinaryOwnedByTheRunner(t *testing.T) {
	tree := safeChromiumTree().with("/usr/bin/chromium", fakePathNode{kind: pathRegular, executable: true, runnerOwned: true})
	if _, err := resolveChromiumPath("/usr/bin/chromium", tree.host()); !errors.Is(err, errChromiumPath) {
		t.Fatalf("a runner-owned 0500 binary was accepted: %v", err)
	}
}

func TestChromiumPathRefusesABinaryTheRunnerCanWrite(t *testing.T) {
	tree := safeChromiumTree().with("/usr/bin/chromium", fakePathNode{kind: pathRegular, executable: true, writable: true})
	if _, err := resolveChromiumPath("/usr/bin/chromium", tree.host()); !errors.Is(err, errChromiumPath) {
		t.Fatalf("a writable binary was accepted: %v", err)
	}
}

func TestChromiumPathRefusesABinaryInADirectoryTheRunnerControls(t *testing.T) {
	cases := map[string]fakePathTree{
		"writable parent":       safeChromiumTree().with("/usr/bin", fakePathNode{kind: pathDirectory, writable: true}),
		"runner-owned parent":   safeChromiumTree().with("/usr/bin", fakePathNode{kind: pathDirectory, runnerOwned: true}),
		"writable grandparent":  safeChromiumTree().with("/usr", fakePathNode{kind: pathDirectory, writable: true}),
		"runner-owned ancestor": safeChromiumTree().with("/usr", fakePathNode{kind: pathDirectory, runnerOwned: true}),
		"writable root":         safeChromiumTree().with("/", fakePathNode{kind: pathDirectory, writable: true}),
	}
	for name, tree := range cases {
		if _, err := resolveChromiumPath("/usr/bin/chromium", tree.host()); !errors.Is(err, errChromiumPath) {
			t.Fatalf("%s: accepted: %v", name, err)
		}
	}
}

func TestChromiumPathChecksEveryDirectoryALinkPassesThrough(t *testing.T) {
	cases := map[string]fakePathTree{
		"link target in a writable directory":       safeChromiumTree().with("/opt/google/chrome", fakePathNode{kind: pathDirectory, writable: true}),
		"link target ancestor runner-owned":         safeChromiumTree().with("/opt", fakePathNode{kind: pathDirectory, runnerOwned: true}),
		"intermediate link in a writable directory": safeChromiumTree().with("/etc/alternatives", fakePathNode{kind: pathDirectory, writable: true}),
		"link target owned by the runner":           safeChromiumTree().with("/opt/google/chrome/gc", fakePathNode{kind: pathRegular, executable: true, runnerOwned: true}),
		"link into the runner home": safeChromiumTree().
			with("/etc/alternatives/gc", symlinkTo("/home/runner/chrome")).
			with("/home/runner/chrome", rootBinary()),
	}
	for name, tree := range cases {
		if _, err := resolveChromiumPath("/usr/bin/google-chrome", tree.host()); !errors.Is(err, errChromiumPath) {
			t.Fatalf("%s: accepted: %v", name, err)
		}
	}
	linkInRunnerHome := safeChromiumTree().with("/home/runner/chromium", symlinkTo("/usr/bin/chromium"))
	if _, err := resolveChromiumPath("/home/runner/chromium", linkInRunnerHome.host()); !errors.Is(err, errChromiumPath) {
		t.Fatalf("a link the runner can replace was accepted: %v", err)
	}
}

func systemExecutable(t *testing.T) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("the runner must not run as root")
	}
	for _, path := range []string{"/usr/bin/true", "/bin/true", "/usr/bin/env", "/bin/sh"} {
		if ValidateChromiumPath(path) == nil {
			return path
		}
	}
	t.Skip("no root-owned executable in root-owned directories on this host")
	return ""
}

func TestChromiumPathRefusesMalformedTargets(t *testing.T) {
	tree := safeChromiumTree().
		with("/usr/bin/plain", fakePathNode{kind: pathRegular}).
		with("/usr/bin/loop-a", symlinkTo("loop-b")).
		with("/usr/bin/loop-b", symlinkTo("loop-a")).
		with("/usr/bin/device", fakePathNode{kind: pathOther, executable: true}).
		with("/usr/bin/dangling", symlinkTo("/usr/bin/absent"))
	for _, path := range []string{
		"", "usr/bin/chromium", "/usr/bin", "/usr/bin/", "/usr/bin/absent", "/usr/bin/plain",
		"/usr/bin/loop-a", "/usr/bin/device", "/usr/bin/dangling", "/usr/bin/chromium/x",
	} {
		if _, err := resolveChromiumPath(path, tree.host()); !errors.Is(err, errChromiumPath) {
			t.Fatalf("%q accepted: %v", path, err)
		}
	}
}
