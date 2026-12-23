package noderuntime

import (
	"fmt"
	"strings"
)

var imagePackageManagers = map[string]string{
	"npm":  "12.0.2",
	"pnpm": "10.29.3",
}

func PackageManagerWarning(repoDir string) string {
	data, ok := readProjectFile(repoDir, "package.json")
	if !ok {
		return ""
	}
	parsed, ok := parsePackageJSON(data)
	if !ok {
		return ""
	}
	field := strings.TrimSpace(parsed.PackageManager)
	if field == "" {
		return ""
	}
	name, rest, found := strings.Cut(field, "@")
	if !found || name == "" {
		return fmt.Sprintf("Warning: package.json packageManager %q could not be read.", shown(field))
	}
	wanted, _, _ := strings.Cut(rest, "+")
	have, known := imagePackageManagers[name]
	if !known {
		return fmt.Sprintf("Warning: the project asks for %s %s in package.json packageManager, which this job does not include. Commands that need it may fail.", shown(name), shown(wanted))
	}
	if majorOf(wanted) == majorOf(have) {
		return ""
	}
	return fmt.Sprintf("Warning: the project asks for %s %s in package.json packageManager, but this job has %s %s. Results may differ from the project's own setup.", shown(name), shown(wanted), name, have)
}

func majorOf(version string) string {
	major, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(version), "v"), ".")
	return major
}
