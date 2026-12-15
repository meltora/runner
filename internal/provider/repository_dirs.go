package provider

import (
	"fmt"
	"path/filepath"
	"strings"
)

func (p StartParams) additionalRepositoryDirs() ([]string, error) {
	dirs := make([]string, 0, len(p.RepositoryDirs))
	for _, dir := range p.RepositoryDirs {
		if dir == "" || !filepath.IsAbs(dir) || strings.ContainsAny(dir, "\x00\r\n") {
			return nil, fmt.Errorf("repository checkout paths must be absolute and free of control characters")
		}
		clean := filepath.Clean(dir)
		if clean == filepath.Clean(p.WorkDir) {
			continue
		}
		dirs = append(dirs, clean)
	}
	return dirs, nil
}

func addDirArgs(dirs []string) []string {
	args := make([]string, 0, 2*len(dirs))
	for _, dir := range dirs {
		args = append(args, "--add-dir", dir)
	}
	return args
}

func claudeReadAllowRules(packDir string, dirs []string) []string {
	rules := make([]string, 0, len(dirs)+1)
	if packDir != "" {
		rules = append(rules, "Read(/"+filepath.Clean(packDir)+"/**)")
	}
	for _, dir := range dirs {
		rules = append(rules, "Read(/"+dir+"/**)")
	}
	return rules
}
