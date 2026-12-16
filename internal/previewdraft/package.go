package previewdraft

import (
	"errors"
	"path"
	"strings"

	"github.com/example/app-runner/internal/validation"
)

type lockfile struct {
	name    string
	manager string
	install string
}

var lockfiles = []lockfile{
	{"pnpm-lock.yaml", "pnpm", "pnpm install --frozen-lockfile"},
	{"yarn.lock", "yarn", "yarn install --frozen-lockfile"},
	{"bun.lockb", "bun", "bun install --frozen-lockfile"},
	{"package-lock.json", "npm", "npm ci"},
}

var scriptCandidates = []struct {
	field      string
	candidates []string
}{
	{"build", []string{"build"}},
	{"migrate", []string{"db:migrate:deploy", "migrate:deploy", "prisma:migrate:deploy", "db:deploy", "db:migrate", "migrate", "prisma:migrate", "db:push"}},
	{"seed", []string{"db:seed", "seed", "prisma:seed"}},
	{"start", []string{"start"}},
}

func (b *draftBuilder) detectPackage(repo repository) (string, error) {
	packages := map[string]map[string]any{}
	for filePath, content := range repo.files {
		if path.Base(filePath) != "package.json" {
			continue
		}
		value, err := decodeJSON(content)
		if errors.Is(err, ErrLimit) {
			return "", err
		}
		if object, ok := value.(map[string]any); ok && err == nil {
			packages[filePath] = object
		}
	}
	chosen, tie := choosePackage(packages)
	if tie {
		b.add("/app/working_directory", findingNeedsHuman, "")
		return "", nil
	}
	if chosen == "" {
		return "", nil
	}
	b.appDetected = true
	directory := strings.TrimSuffix(strings.TrimSuffix(chosen, "package.json"), "/")
	b.detectWorkingDirectory(directory, chosen)
	manager, lockPath := packageManager(repo, directory)
	if lockPath == "" {
		lockPath = chosen
	}
	b.app.Install = []string{manager.install}
	b.add("/app/install", findingDetected, lockPath)
	scripts, _ := packages[chosen]["scripts"].(map[string]any)
	for _, slot := range scriptCandidates {
		name := firstScript(scripts, slot.candidates)
		if name == "" {
			continue
		}
		command := manager.manager + " run " + name
		switch slot.field {
		case "build":
			b.app.Build = []string{command}
		case "migrate":
			b.app.Migrate = []string{command}
		case "seed":
			b.app.Seed = []string{command}
		case "start":
			b.app.Start = command
		}
		b.add("/app/"+slot.field, findingDetected, chosen)
	}
	return directory, nil
}

func (b *draftBuilder) detectWorkingDirectory(directory, source string) {
	workingDirectory := directory
	if workingDirectory == "" {
		workingDirectory = "."
	}
	if validation.PreviewBlueprintDraftWorkingDirectory(workingDirectory) != nil {
		b.add("/app/working_directory", findingNeedsHuman, "")
		return
	}
	b.app.WorkingDirectory = workingDirectory
	b.add("/app/working_directory", findingDetected, source)
}

func choosePackage(packages map[string]map[string]any) (string, bool) {
	if _, ok := packages["package.json"]; ok {
		return "package.json", false
	}
	chosen, depth, count := "", -1, 0
	for filePath := range packages {
		current := strings.Count(filePath, "/")
		switch {
		case depth == -1 || current < depth:
			chosen, depth, count = filePath, current, 1
		case current == depth:
			count++
		}
	}
	return chosen, count > 1
}

func packageManager(repo repository, directory string) (lockfile, string) {
	for {
		for _, candidate := range lockfiles {
			if lockPath := joinPath(directory, candidate.name); repo.has(lockPath) {
				return candidate, lockPath
			}
		}
		if directory == "" {
			return lockfiles[len(lockfiles)-1], ""
		}
		if index := strings.LastIndex(directory, "/"); index >= 0 {
			directory = directory[:index]
		} else {
			directory = ""
		}
	}
}

func firstScript(scripts map[string]any, candidates []string) string {
	for _, candidate := range candidates {
		if _, ok := scripts[candidate].(string); ok {
			return candidate
		}
	}
	return ""
}
