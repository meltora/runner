package previewdraft

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

const testOID = "0123456789abcdef0123456789abcdef01234567"

func treeRecord(mode, kind, size, path string) string {
	oid := testOID
	if kind == "commit" {
		size = "-"
	}
	return mode + " " + kind + " " + oid + " " + strings.Repeat(" ", 7-len(size)) + size + "\t" + path + "\x00"
}

func TestSelectTreeKeepsOnlyAllowlistedEntriesInsideTheWalk(t *testing.T) {
	tree := strings.Join([]string{
		treeRecord("100644", "blob", "20", "package.json"),
		treeRecord("100755", "blob", "20", "apps/web/package.json"),
		treeRecord("100644", "blob", "20", "a/b/c/Dockerfile"),
		treeRecord("100644", "blob", "20", "a/b/c/d/package.json"),
		treeRecord("100644", "blob", "20", "node_modules/x/package.json"),
		treeRecord("100644", "blob", "20", "apps/dist/package.json"),
		treeRecord("100644", "blob", "20", "README.md"),
		treeRecord("100644", "blob", "20", ".env"),
		treeRecord("100644", "blob", "20", "bun.lockb"),
		treeRecord("120000", "blob", "11", "compose.yml"),
		treeRecord("120000", "blob", "2", "apps/linked"),
		treeRecord("160000", "commit", "-", "libs/sub"),
		treeRecord("100644", "blob", "262145", "big/package.json"),
		treeRecord("100644", "blob", "262144", "edge/package.json"),
		treeRecord("100644", "blob", "20", "bad\x01dir/package.json"),
		treeRecord("100644", "blob", "20", `win\dir/package.json`),
	}, "")
	selection, err := SelectTree([]byte(tree))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, entry := range selection.Read {
		paths = append(paths, entry.Path)
	}
	if got := strings.Join(paths, ","); got != "package.json,apps/web/package.json,a/b/c/Dockerfile,edge/package.json" {
		t.Fatalf("read = %s", got)
	}
	if strings.Join(selection.Present, ",") != "bun.lockb" {
		t.Fatalf("present = %v", selection.Present)
	}
	if selection.SymlinksSkipped != 2 || selection.FilesSkipped != 4 {
		t.Fatalf("symlinks %d files %d", selection.SymlinksSkipped, selection.FilesSkipped)
	}
}

func TestSelectTreeRefusesMoreThanTheReadLimits(t *testing.T) {
	var files strings.Builder
	for index := range 201 {
		files.WriteString(treeRecord("100644", "blob", "1", "d"+strconv.Itoa(index)+"/package.json"))
	}
	if _, err := SelectTree([]byte(files.String())); !errors.Is(err, ErrLimit) {
		t.Fatalf("201 files err = %v", err)
	}
	var bytes strings.Builder
	for index := range 16 {
		bytes.WriteString(treeRecord("100644", "blob", "262144", "d"+strconv.Itoa(index)+"/package.json"))
	}
	bytes.WriteString(treeRecord("100644", "blob", "1", "package.json"))
	if _, err := SelectTree([]byte(bytes.String())); !errors.Is(err, ErrLimit) {
		t.Fatalf("4 MiB + 1 err = %v", err)
	}
}

func TestSelectTreeRefusesMalformedRecords(t *testing.T) {
	for _, tree := range []string{
		"100644 blob " + testOID + " 1\tpackage.json",
		"100644 blob nothex 1\tpackage.json\x00",
		"100644 blob " + testOID + " x\tpackage.json\x00",
		"100644 blob " + testOID + " 1 package.json\x00",
	} {
		if _, err := SelectTree([]byte(tree)); err == nil {
			t.Fatalf("accepted %q", tree)
		}
	}
	if _, err := SelectTree(make([]byte, MaxTreeBytes+1)); !errors.Is(err, ErrLimit) {
		t.Fatal("oversize tree accepted")
	}
}
