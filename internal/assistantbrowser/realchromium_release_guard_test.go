package assistantbrowser

import (
	"bufio"
	"bytes"
	"go/build/constraint"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const realChromiumBuildTag = "meltora_realchromium"

const maxConstraintTags = 16

var realChromiumTaggedFiles = []string{
	"internal/assistantbrowser/realchromium_seam.go",
	"internal/assistantbrowser/realchromium_seam_test.go",
	"internal/daemon/assistant_browser_real_seam_test.go",
}

var allowedRealChromiumTagLines = map[string][]string{
	"scripts/check.sh": {"go vet -tags meltora_realchromium ./..."},
}

func buildConstraint(content []byte) (constraint.Expr, bool) {
	for line := range strings.SplitSeq(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "package ") {
			return nil, false
		}
		if !constraint.IsGoBuild(trimmed) {
			continue
		}
		expr, err := constraint.Parse(trimmed)
		if err != nil {
			return nil, false
		}
		return expr, true
	}
	return nil, false
}

func constraintTags(expr constraint.Expr) []string {
	seen := map[string]bool{}
	var walk func(constraint.Expr)
	walk = func(e constraint.Expr) {
		switch e := e.(type) {
		case *constraint.TagExpr:
			seen[e.Tag] = true
		case *constraint.NotExpr:
			walk(e.X)
		case *constraint.AndExpr:
			walk(e.X)
			walk(e.Y)
		case *constraint.OrExpr:
			walk(e.X)
			walk(e.Y)
		}
	}
	walk(expr)
	return slices.Sorted(maps.Keys(seen))
}

func falseWheneverTagIs(expr constraint.Expr, tag string, value bool) bool {
	var others []string
	for _, name := range constraintTags(expr) {
		if name != tag {
			others = append(others, name)
		}
	}
	if len(others) > maxConstraintTags {
		return false
	}
	for mask := 0; mask < 1<<len(others); mask++ {
		assignment := map[string]bool{tag: value}
		for i, name := range others {
			assignment[name] = mask&(1<<i) != 0
		}
		if expr.Eval(func(name string) bool { return assignment[name] }) {
			return false
		}
	}
	return true
}

func requiresRealChromiumTag(content []byte) bool {
	expr, ok := buildConstraint(content)
	if !ok || !falseWheneverTagIs(expr, realChromiumBuildTag, false) {
		return false
	}
	return !falseWheneverTagIs(expr, realChromiumBuildTag, true)
}

func excludedByRealChromiumTag(content []byte) bool {
	expr, ok := buildConstraint(content)
	return ok && falseWheneverTagIs(expr, realChromiumBuildTag, true)
}

func TestRequiresRealChromiumTagProvesTheConstraintFalseWithoutTheTag(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    bool
	}{
		{"plain tag", "//go:build meltora_realchromium\n\npackage x\n", true},
		{"linux and tag", "//go:build linux && meltora_realchromium\n\npackage x\n", true},
		{"tag and negated race", "//go:build meltora_realchromium && !race\n\npackage x\n", true},
		{"after a comment", "// Header\n\n//go:build meltora_realchromium\n\npackage x\n", true},
		{"or linux", "//go:build meltora_realchromium || linux\n\npackage x\n", false},
		{"or not race", "//go:build meltora_realchromium || !race\n\npackage x\n", false},
		{"or not cgo", "//go:build meltora_realchromium || !cgo\n\npackage x\n", false},
		{"negated other tag", "//go:build !meltora_noseam\n\npackage x\n", false},
		{"negated tag", "//go:build !meltora_realchromium\n\npackage x\n", false},
		{"tag or not tag", "//go:build meltora_realchromium || !meltora_realchromium\n\npackage x\n", false},
		{"tag and not tag", "//go:build meltora_realchromium && !meltora_realchromium\n\npackage x\n", false},
		{"no constraint", "package x\n", false},
		{"constraint after package", "package x\n\n//go:build meltora_realchromium\n", false},
		{"empty file", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := requiresRealChromiumTag([]byte(tc.content)); got != tc.want {
				t.Fatalf("requiresRealChromiumTag(%q) = %v, want %v", tc.content, got, tc.want)
			}
		})
	}
}

func TestExcludedByRealChromiumTag(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    bool
	}{
		{"linux and not tag", "//go:build linux && !meltora_realchromium\n\npackage x\n", true},
		{"not tag", "//go:build !meltora_realchromium\n\npackage x\n", true},
		{"not tag or race", "//go:build !meltora_realchromium || race\n\npackage x\n", false},
		{"tag", "//go:build meltora_realchromium\n\npackage x\n", false},
		{"no constraint", "package x\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := excludedByRealChromiumTag([]byte(tc.content)); got != tc.want {
				t.Fatalf("excludedByRealChromiumTag(%q) = %v, want %v", tc.content, got, tc.want)
			}
		})
	}
}

func TestFalseWheneverTagIsRefusesTooManyTags(t *testing.T) {
	terms := []string{realChromiumBuildTag}
	for i := 0; i <= maxConstraintTags; i++ {
		terms = append(terms, "t"+string(rune('a'+i)))
	}
	expr, err := constraint.Parse("//go:build " + strings.Join(terms, " && "))
	if err != nil {
		t.Fatal(err)
	}
	if falseWheneverTagIs(expr, realChromiumBuildTag, false) {
		t.Fatal("a constraint with too many tags was accepted")
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("no repository root at %s", root)
	}
	return root
}

func TestTheRealChromiumSeamOnlyBuildsWithItsTag(t *testing.T) {
	root := repositoryRoot(t)
	for _, rel := range realChromiumTaggedFiles {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if !requiresRealChromiumTag(content) {
			t.Errorf("%s builds without the %s tag", rel, realChromiumBuildTag)
		}
	}
}

func TestEveryFileThatNamesTheRealChromiumTagRequiresOrExcludesIt(t *testing.T) {
	root := repositoryRoot(t)
	found := map[string]bool{}
	walkErr := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(file, ".go") {
			return nil
		}
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		expr, ok := buildConstraint(content)
		if !ok || !slices.Contains(constraintTags(expr), realChromiumBuildTag) {
			return nil
		}
		rel, _ := filepath.Rel(root, file)
		rel = filepath.ToSlash(rel)
		switch {
		case requiresRealChromiumTag(content):
			found[rel] = true
			if !slices.Contains(realChromiumTaggedFiles, rel) {
				t.Errorf("%s requires the %s tag but is not listed in realChromiumTaggedFiles", rel, realChromiumBuildTag)
			}
		case !excludedByRealChromiumTag(content):
			t.Errorf("%s names the %s tag but neither requires nor excludes it", rel, realChromiumBuildTag)
		}
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
	for _, rel := range realChromiumTaggedFiles {
		if !found[rel] {
			t.Errorf("%s was not found with a constraint that requires the %s tag", rel, realChromiumBuildTag)
		}
	}
}

func TestNoReleaseOrPackagingPathPassesTheRealChromiumTag(t *testing.T) {
	root := repositoryRoot(t)
	var checked int
	for _, entry := range []string{".goreleaser.yml", ".goreleaser.yaml", "Makefile", ".github", "scripts", "packaging"} {
		path := filepath.Join(root, entry)
		if _, err := os.Lstat(path); err != nil {
			continue
		}
		walkErr := filepath.WalkDir(path, func(file string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			checked++
			rel, _ := filepath.Rel(root, file)
			rel = filepath.ToSlash(rel)
			for number, text := range tagLines(t, file) {
				if slices.Contains(allowedRealChromiumTagLines[rel], text) {
					continue
				}
				t.Errorf("%s:%d passes the %s tag: %s", rel, number, realChromiumBuildTag, text)
			}
			return nil
		})
		if walkErr != nil {
			t.Fatal(walkErr)
		}
	}
	if checked == 0 {
		t.Fatal("no release or packaging file was checked")
	}
}

func TestTheVetCheckCompilesTheRealChromiumBuild(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(repositoryRoot(t), "scripts", "check.sh"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := bytes.Cut(content, []byte("check_vet() {\n"))
	if !ok {
		t.Fatal("scripts/check.sh has no check_vet function")
	}
	body, _, _ := bytes.Cut(rest, []byte("\n}"))
	var lines []string
	for line := range strings.SplitSeq(string(body), "\n") {
		lines = append(lines, strings.TrimSpace(line))
	}
	if !slices.Contains(lines, "go vet -tags "+realChromiumBuildTag+" ./...") {
		t.Fatal("check_vet does not vet the " + realChromiumBuildTag + " build")
	}
}

func tagLines(t *testing.T, file string) map[int]string {
	t.Helper()
	handle, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = handle.Close() }()
	found := map[int]string{}
	scanner := bufio.NewScanner(handle)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for number := 1; scanner.Scan(); number++ {
		if strings.Contains(scanner.Text(), realChromiumBuildTag) {
			found[number] = strings.TrimSpace(scanner.Text())
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return found
}
