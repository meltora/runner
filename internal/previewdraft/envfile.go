package previewdraft

import (
	"regexp"
	"slices"
	"strings"
)

var envKeyPattern = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,127}$`)

type envKey struct {
	Name     string
	HasValue bool
}

func parseEnvFile(raw []byte) []envKey {
	var keys []envKey
	for line := range strings.SplitSeq(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		trimmed = strings.TrimPrefix(trimmed, "export ")
		name, value, ok := strings.Cut(trimmed, "=")
		name = strings.TrimSpace(name)
		if !ok || !envKeyPattern.MatchString(name) {
			continue
		}
		value = strings.TrimSpace(value)
		hasValue := value != "" && value != `""` && value != `''`
		index := slices.IndexFunc(keys, func(key envKey) bool { return key.Name == name })
		if index >= 0 {
			keys[index].HasValue = keys[index].HasValue || hasValue
			continue
		}
		keys = append(keys, envKey{Name: name, HasValue: hasValue})
	}
	return keys
}
