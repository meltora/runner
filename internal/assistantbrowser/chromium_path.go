package assistantbrowser

import (
	"os"
	"path/filepath"
	"strings"
)

const maxChromiumPathLinks = 40

type pathKind int

const (
	pathOther pathKind = iota
	pathRegular
	pathDirectory
	pathSymlink
)

type pathEntry struct {
	kind           pathKind
	executable     bool
	runnerControls bool
}

type chromiumPathHost struct {
	inspect  func(path string) (pathEntry, error)
	readlink func(path string) (string, error)
}

var systemChromiumPathHost = chromiumPathHost{inspect: inspectSystemPath, readlink: os.Readlink}

func inspectSystemPath(path string) (pathEntry, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return pathEntry{}, err
	}
	mode := info.Mode()
	entry := pathEntry{executable: mode.Perm()&0o111 != 0}
	switch {
	case mode&os.ModeSymlink != 0:
		entry.kind = pathSymlink
		return entry, nil
	case mode.IsDir():
		entry.kind = pathDirectory
	case mode.IsRegular():
		entry.kind = pathRegular
	}
	entry.runnerControls = runnerControls(path, info)
	return entry, nil
}

func splitPathComponents(path string) []string {
	return strings.Split(path, "/")
}

func resolveChromiumPath(path string, host chromiumPathHost) (string, error) {
	if path == "" || !filepath.IsAbs(path) {
		return "", errChromiumPath
	}
	root, err := host.inspect("/")
	if err != nil || root.kind != pathDirectory || root.runnerControls {
		return "", errChromiumPath
	}
	resolved := "/"
	pending := splitPathComponents(path)
	links := 0
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		switch name {
		case "", ".":
			continue
		case "..":
			resolved = filepath.Dir(resolved)
			continue
		}
		next := filepath.Join(resolved, name)
		entry, err := host.inspect(next)
		if err != nil {
			return "", errChromiumPath
		}
		switch entry.kind {
		case pathSymlink:
			links++
			target, err := host.readlink(next)
			if err != nil || target == "" || links > maxChromiumPathLinks {
				return "", errChromiumPath
			}
			if filepath.IsAbs(target) {
				resolved = "/"
			}
			pending = append(splitPathComponents(target), pending...)
		case pathDirectory:
			if entry.runnerControls {
				return "", errChromiumPath
			}
			resolved = next
		case pathRegular:
			if len(pending) != 0 || !entry.executable || entry.runnerControls {
				return "", errChromiumPath
			}
			return next, nil
		default:
			return "", errChromiumPath
		}
	}
	return "", errChromiumPath
}
