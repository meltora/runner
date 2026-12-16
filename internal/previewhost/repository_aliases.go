package previewhost

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var repositoryAliasSegment = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$`)

type repositoryCheckout struct {
	id  string
	url string
}

func repositoryAliasPaths(rawURL string) []string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	trimmed := strings.Trim(strings.TrimSuffix(strings.TrimSuffix(parsed.Path, "/"), ".git"), "/")
	segments := strings.Split(trimmed, "/")
	if len(segments) == 0 {
		return nil
	}
	for _, segment := range segments {
		if !repositoryAliasSegment.MatchString(segment) {
			return nil
		}
	}
	aliases := []string{segments[len(segments)-1]}
	if len(segments) > 1 {
		aliases = append(aliases, strings.Join(segments, "/"))
	}
	return aliases
}

func linkRepositoryAliases(workspace string, checkouts []repositoryCheckout) error {
	counts := map[string]int{}
	ids := map[string]bool{}
	for _, checkout := range checkouts {
		ids[checkout.id] = true
		for _, alias := range repositoryAliasPaths(checkout.url) {
			counts[alias]++
		}
	}
	for _, checkout := range checkouts {
		for _, alias := range repositoryAliasPaths(checkout.url) {
			if counts[alias] != 1 || ids[strings.Split(alias, "/")[0]] {
				continue
			}
			if err := linkRepositoryAlias(workspace, alias, checkout.id); err != nil {
				return err
			}
		}
	}
	return nil
}

func linkRepositoryAlias(workspace, alias, id string) error {
	link := filepath.Join(workspace, filepath.FromSlash(alias))
	if _, err := os.Lstat(link); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	parent := filepath.Dir(link)
	if parent != workspace {
		if info, err := os.Lstat(parent); err == nil && !info.IsDir() {
			return nil
		}
		if err := os.MkdirAll(parent, 0o700); err != nil {
			return err
		}
	}
	target, err := filepath.Rel(parent, filepath.Join(workspace, id))
	if err != nil {
		return err
	}
	return os.Symlink(target, link)
}
