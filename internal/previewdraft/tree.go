package previewdraft

import (
	"bytes"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	v1 "github.com/example/app-runner/api/runner/v1"
	"github.com/example/app-runner/internal/validation"
)

const (
	MaxTreeBytes      = 16 << 20
	maxSourcePathSize = 256
)

var presenceOnlyNames = []string{"bun.lockb", "pnpm-lock.yaml", "yarn.lock", "package-lock.json"}

var (
	ErrLimit           = errors.New("preview blueprint draft limit exceeded")
	ErrMalformedTree   = errors.New("preview blueprint draft tree listing is malformed")
	ErrNothingDetected = errors.New("preview blueprint draft detected nothing")
)

type TreeEntry struct {
	Path string
	OID  string
	Size int64
}

type Selection struct {
	Read            []TreeEntry
	Present         []string
	SymlinksSkipped int
	FilesSkipped    int
}

func SelectTree(tree []byte) (Selection, error) {
	if len(tree) > MaxTreeBytes {
		return Selection{}, ErrLimit
	}
	limits := v1.PreviewBlueprintDraftLimitsV1()
	var selection Selection
	var total int64
	for len(tree) > 0 {
		end := bytes.IndexByte(tree, 0)
		if end < 0 {
			return Selection{}, ErrMalformedTree
		}
		record := string(tree[:end])
		tree = tree[end+1:]
		mode, kind, oid, size, path, err := parseTreeRecord(record)
		if err != nil {
			return Selection{}, err
		}
		segments := strings.Split(path, "/")
		directories, name := segments[:len(segments)-1], segments[len(segments)-1]
		if outsideWalk(directories) {
			continue
		}
		allowlisted := slices.Contains(validation.PreviewBlueprintDraftSourceFileNames, name)
		switch {
		case mode == "120000":
			selection.SymlinksSkipped++
			continue
		case kind != "blob" || (mode != "100644" && mode != "100755"):
			selection.FilesSkipped++
			continue
		case !allowlisted:
			continue
		case !validSourcePath(path, directories):
			selection.FilesSkipped++
			continue
		case slices.Contains(presenceOnlyNames, name):
			selection.Present = append(selection.Present, path)
			continue
		case size > int64(limits.MaxFileBytes):
			selection.FilesSkipped++
			continue
		}
		total += size
		if len(selection.Read) == limits.MaxFiles || total > int64(limits.MaxTotalBytes) {
			return Selection{}, ErrLimit
		}
		selection.Read = append(selection.Read, TreeEntry{Path: path, OID: oid, Size: size})
	}
	return selection, nil
}

func parseTreeRecord(record string) (string, string, string, int64, string, error) {
	header, path, ok := strings.Cut(record, "\t")
	fields := strings.Fields(header)
	if !ok || len(fields) != 4 || path == "" {
		return "", "", "", 0, "", ErrMalformedTree
	}
	mode, kind, oid := fields[0], fields[1], fields[2]
	if (len(oid) != 40 && len(oid) != 64) || strings.ToLower(oid) != oid {
		return "", "", "", 0, "", ErrMalformedTree
	}
	if _, err := hex.DecodeString(oid); err != nil {
		return "", "", "", 0, "", ErrMalformedTree
	}
	if fields[3] == "-" && kind != "blob" {
		return mode, kind, oid, 0, path, nil
	}
	size, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil || size < 0 {
		return "", "", "", 0, "", ErrMalformedTree
	}
	return mode, kind, oid, size, path, nil
}

func outsideWalk(directories []string) bool {
	if len(directories) > validation.PreviewBlueprintDraftMaxSourceDirectoryDepth {
		return true
	}
	for _, directory := range directories {
		if slices.Contains(validation.PreviewBlueprintDraftSkippedDirectories, directory) {
			return true
		}
	}
	return false
}

func validSourcePath(path string, directories []string) bool {
	if len(path) > maxSourcePathSize || !utf8.ValidString(path) || strings.ContainsRune(path, '\\') {
		return false
	}
	for _, character := range path {
		if character < 0x20 || character == 0x7f {
			return false
		}
	}
	return validation.PreviewBlueprintDraftSourceDirectory(directories)
}
