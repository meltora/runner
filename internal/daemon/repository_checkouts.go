package daemon

import (
	"fmt"
	"net/url"
	"strings"
)

type repositoryCheckout struct {
	RepositoryID string `json:"repository_id"`
	Repository   string `json:"repository"`
	Path         string `json:"path"`
	Primary      bool   `json:"primary"`
	Branch       string `json:"branch,omitempty"`
}

func repositoryDisplayName(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Host + strings.TrimSuffix(parsed.Path, ".git")
}

func (jr *jobRunner) repositoryCheckouts() []repositoryCheckout {
	checkouts := make([]repositoryCheckout, 0, len(jr.repositories))
	for _, repository := range jr.repositories {
		checkouts = append(checkouts, repositoryCheckout{
			RepositoryID: repository.ID,
			Repository:   repositoryDisplayName(repository.URL),
			Path:         repository.WorkDir,
			Primary:      repository.Primary,
			Branch:       repository.Branch,
		})
	}
	return checkouts
}

func (jr *jobRunner) secondaryRepositoryDirs() []string {
	dirs := make([]string, 0, len(jr.repositories))
	for _, repository := range jr.repositories {
		if !repository.Primary {
			dirs = append(dirs, repository.WorkDir)
		}
	}
	return dirs
}

func (jr *jobRunner) repositoryCheckoutsPrompt() string {
	checkouts := jr.repositoryCheckouts()
	if len(checkouts) < 2 {
		return ""
	}
	var b strings.Builder
	b.WriteString("This job has several repository checkouts. Your working directory is the primary one; read every checkout that the ticket may concern before deciding where the change belongs:\n")
	for _, checkout := range checkouts {
		role := "secondary"
		if checkout.Primary {
			role = "primary"
		}
		name := checkout.Repository
		if name == "" {
			name = "repository " + checkout.RepositoryID
		}
		fmt.Fprintf(&b, "- %s (%s, repository_id %s): %s\n", name, role, checkout.RepositoryID, checkout.Path)
	}
	b.WriteString("\n")
	return b.String()
}
