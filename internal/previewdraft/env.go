package previewdraft

import (
	"slices"
	"strings"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const maxDraftEnvKeys = 128

var envFileNames = []string{".env.example", ".env.sample", ".env.template"}

func (b *draftBuilder) detectEnv(repo repository, appDirectory string) {
	keys, sourcesByKey := envKeys(repo, appDirectory)
	if len(keys) == 0 && appDirectory != "" {
		keys, sourcesByKey = envKeys(repo, "")
	}
	if len(keys) == 0 {
		return
	}
	b.appDetected = true
	roles := make([]string, 0, len(b.services))
	for _, service := range b.services {
		roles = append(roles, service.Role)
	}
	b.app.Env = make(map[string]v1.PreviewBlueprintDraftEnvValue, len(keys))
	for _, key := range keys {
		value := envValue(key.Name, roles)
		b.app.Env[key.Name] = value
		field := "/app/env/" + key.Name
		b.findings = append(b.findings, v1.PreviewBlueprintDraftFinding{Field: field, Kind: findingDetected, SourcePath: sourcesByKey[key.Name], Generator: value.Generator})
		if key.HasValue {
			b.add(field, findingSecretValue, sourcesByKey[key.Name])
		}
	}
}

func envKeys(repo repository, directory string) ([]envKey, map[string]string) {
	var keys []envKey
	sourcesByKey := map[string]string{}
	for _, name := range envFileNames {
		source := joinPath(directory, name)
		content, ok := repo.files[source]
		if !ok {
			continue
		}
		for _, key := range parseEnvFile(content) {
			if index := slices.IndexFunc(keys, func(existing envKey) bool { return existing.Name == key.Name }); index >= 0 {
				keys[index].HasValue = keys[index].HasValue || key.HasValue
				continue
			}
			if len(keys) < maxDraftEnvKeys {
				keys = append(keys, key)
				sourcesByKey[key.Name] = source
			}
		}
	}
	return keys, sourcesByKey
}

var sensitiveEnvTokens = []string{"SECRET", "SECRETS", "PASSWORD", "PASSWD", "PASS", "PWD", "TOKEN", "TOKENS", "KEY", "KEYS", "PRIVATE", "CREDENTIAL", "CREDENTIALS", "AUTH", "DSN", "SALT", "PEPPER", "CERT", "SIGNING", "SESSION", "COOKIE", "WEBHOOK"}

func sensitiveEnvName(name string) bool {
	for _, token := range strings.Split(name, "_") {
		if slices.Contains(sensitiveEnvTokens, token) {
			return true
		}
	}
	return strings.HasSuffix(name, "_URL") || strings.HasSuffix(name, "_URI")
}

func envValue(name string, roles []string) v1.PreviewBlueprintDraftEnvValue {
	generated := func(generator string) v1.PreviewBlueprintDraftEnvValue {
		return v1.PreviewBlueprintDraftEnvValue{Kind: "generated", Generator: generator}
	}
	switch {
	case strings.HasPrefix(name, "TEST_") || strings.HasPrefix(name, "CI_"):
		return v1.PreviewBlueprintDraftEnvValue{Kind: "disabled"}
	case (strings.HasSuffix(name, "DATABASE_URL") || name == "POSTGRES_URL") && slices.Contains(roles, "database"):
		return generated("postgres_url")
	case strings.HasSuffix(name, "REDIS_URL") && slices.Contains(roles, "cache"):
		return generated("redis_url")
	case name == "SMTP_URL" && slices.Contains(roles, "mail_sink"):
		return generated("smtp_url")
	case name == "APP_URL" || name == "PUBLIC_URL" || name == "NEXT_PUBLIC_APP_URL":
		return generated("preview_url")
	case strings.HasSuffix(name, "_SECRET") || strings.HasSuffix(name, "_PASSWORD") || name == "SECRET_KEY_BASE":
		return generated("random_secret")
	case sensitiveEnvName(name):
		return v1.PreviewBlueprintDraftEnvValue{Kind: "secret"}
	}
	return v1.PreviewBlueprintDraftEnvValue{Kind: "disabled"}
}
