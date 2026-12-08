package validation

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	v1 "github.com/example/app-runner/api/runner/v1"
)

var (
	previewBlueprintDraftCommandGrammar    = regexp.MustCompile(`^(?:npm|pnpm|yarn|bun) (?:ci|install(?: --frozen-lockfile)?|run [A-Za-z0-9][A-Za-z0-9:_.-]{0,63})$`)
	previewBlueprintDraftDirectorySegment  = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9._-]{0,63}$`)
	previewBlueprintDraftServiceRoles      = []string{"database", "cache", "mail_sink", "other"}
	previewBlueprintDraftGenerators        = []string{"postgres_url", "redis_url", "smtp_url", "preview_url", "random_secret"}
	previewBlueprintDraftReservedEnvKeys   = []string{"__proto__", "constructor", "prototype"}
	previewBlueprintDraftCommandListFields = []string{"install", "build", "migrate", "seed"}
	previewBlueprintDraftAppKeys           = []string{"image", "working_directory", "install", "build", "migrate", "seed", "start", "port", "health_checks", "env"}
)

var PreviewBlueprintDraftSkippedDirectories = []string{".git", "node_modules", "vendor", "dist", "build", ".next", "coverage"}

var PreviewBlueprintDraftSourceFileNames = []string{
	"package.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lockb",
	".nvmrc", ".node-version", "Dockerfile",
	"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml",
	".env.example", ".env.sample", ".env.template",
}

const PreviewBlueprintDraftMaxSourceDirectoryDepth = 3

func PreviewBlueprintDraftSourceDirectory(directories []string) bool {
	if len(directories) > PreviewBlueprintDraftMaxSourceDirectoryDepth {
		return false
	}
	for _, segment := range directories {
		if segment == "" || segment == "." || segment == ".." || slices.Contains(PreviewBlueprintDraftSkippedDirectories, segment) {
			return false
		}
	}
	return true
}

func PreviewBlueprintDraftCommandLine(value string) error {
	if err := previewBlueprintDraftPlainText(value, "command", previewBlueprintMaxCommandBytes); err != nil {
		return err
	}
	if len(value) > previewBlueprintMaxCommandBytes || !previewBlueprintDraftCommandGrammar.MatchString(value) {
		return errors.New("command is outside the preview blueprint draft grammar")
	}
	return nil
}

func PreviewBlueprintDraftWorkingDirectory(value string) error {
	if err := previewBlueprintDraftPlainText(value, "working_directory", 256); err != nil {
		return err
	}
	segments := strings.Split(value, "/")
	if strings.HasPrefix(value, "/") || strings.Contains(value, `\`) || slices.Contains(segments, "..") {
		return errors.New("working_directory must stay inside the repository")
	}
	if value == "." {
		return nil
	}
	for _, segment := range segments {
		if !previewBlueprintDraftDirectorySegment.MatchString(segment) {
			return errors.New("working_directory has a segment outside the draft grammar")
		}
	}
	if !PreviewBlueprintDraftSourceDirectory(segments) {
		return errors.New("working_directory is too deep or inside a skipped directory")
	}
	return nil
}

func ParsePreviewBlueprintDraft(raw []byte) (v1.PreviewBlueprintDraftV1, error) {
	value, err := v1.DecodePreviewBlueprintDraftJSON(raw)
	if err != nil {
		return v1.PreviewBlueprintDraftV1{}, err
	}
	return previewBlueprintDraftTree(value)
}

func PreviewBlueprintDraft(draft v1.PreviewBlueprintDraftV1) error {
	value, err := previewBlueprintDraftReencode(draft)
	if err != nil {
		return err
	}
	_, err = previewBlueprintDraftTree(value)
	return err
}

func previewBlueprintDraftTree(value any) (v1.PreviewBlueprintDraftV1, error) {
	object, err := previewBlueprintDraftObject(value, "draft", []string{"schema_version"}, "services", "app")
	if err != nil {
		return v1.PreviewBlueprintDraftV1{}, err
	}
	if version, err := previewBlueprintDraftInteger(object["schema_version"], "schema_version", 1, 1); err != nil || version != 1 {
		return v1.PreviewBlueprintDraftV1{}, errors.New("draft schema_version must be 1")
	}
	draft := v1.PreviewBlueprintDraftV1{SchemaVersion: 1}
	if services, present := object["services"]; present {
		if draft.Services, err = previewBlueprintDraftServicesTree(services); err != nil {
			return v1.PreviewBlueprintDraftV1{}, err
		}
	}
	if app, present := object["app"]; present {
		parsed, err := previewBlueprintDraftAppTree(app)
		if err != nil {
			return v1.PreviewBlueprintDraftV1{}, err
		}
		draft.App = &parsed
	}
	if err := previewBlueprintDraftStructure(draft); err != nil {
		return v1.PreviewBlueprintDraftV1{}, err
	}
	if err := previewBlueprintDraftSweep(value); err != nil {
		return v1.PreviewBlueprintDraftV1{}, err
	}
	length, err := v1.PreviewBlueprintDraftJSONByteLength(value)
	if err != nil {
		return v1.PreviewBlueprintDraftV1{}, err
	}
	if length > v1.PreviewBlueprintDraftMaxDraftBytes {
		return v1.PreviewBlueprintDraftV1{}, fmt.Errorf("draft must be at most %d bytes of canonical JSON", v1.PreviewBlueprintDraftMaxDraftBytes)
	}
	return draft, nil
}

func previewBlueprintDraftServicesTree(value any) ([]v1.PreviewBlueprintDraftService, error) {
	items, err := previewBlueprintDraftArray(value, "services", 8)
	if err != nil {
		return nil, err
	}
	services := make([]v1.PreviewBlueprintDraftService, 0, len(items))
	for _, item := range items {
		object, err := previewBlueprintDraftObject(item, "service", []string{"name", "role"}, "image", "env")
		if err != nil {
			return nil, err
		}
		var service v1.PreviewBlueprintDraftService
		if service.Name, err = previewBlueprintDraftString(object["name"], "service name"); err != nil {
			return nil, err
		}
		if !previewBlueprintServiceName.MatchString(service.Name) {
			return nil, errors.New("invalid service name")
		}
		if service.Role, err = previewBlueprintDraftString(object["role"], "service role"); err != nil {
			return nil, err
		}
		if !slices.Contains(previewBlueprintDraftServiceRoles, service.Role) {
			return nil, errors.New("invalid service role")
		}
		if image, present := object["image"]; present {
			if service.Image, err = previewBlueprintDraftPinnedImage(image); err != nil {
				return nil, err
			}
		}
		if env, present := object["env"]; present {
			if service.Env, err = previewBlueprintDraftEnvTree(env); err != nil {
				return nil, err
			}
		}
		services = append(services, service)
	}
	return services, nil
}

func previewBlueprintDraftAppTree(value any) (v1.PreviewBlueprintDraftApp, error) {
	object, err := previewBlueprintDraftObject(value, "app", nil, previewBlueprintDraftAppKeys...)
	if err != nil {
		return v1.PreviewBlueprintDraftApp{}, err
	}
	var app v1.PreviewBlueprintDraftApp
	if image, present := object["image"]; present {
		if app.Image, err = previewBlueprintDraftPinnedImage(image); err != nil {
			return v1.PreviewBlueprintDraftApp{}, err
		}
	}
	if directory, present := object["working_directory"]; present {
		if app.WorkingDirectory, err = previewBlueprintDraftString(directory, "working_directory"); err != nil {
			return v1.PreviewBlueprintDraftApp{}, err
		}
		if err := PreviewBlueprintDraftWorkingDirectory(app.WorkingDirectory); err != nil {
			return v1.PreviewBlueprintDraftApp{}, err
		}
	}
	lists := map[string]*[]string{"install": &app.Install, "build": &app.Build, "migrate": &app.Migrate, "seed": &app.Seed}
	for _, field := range previewBlueprintDraftCommandListFields {
		if list, present := object[field]; present {
			if *lists[field], err = previewBlueprintDraftCommandList(list, field); err != nil {
				return v1.PreviewBlueprintDraftApp{}, err
			}
		}
	}
	if start, present := object["start"]; present {
		if app.Start, err = previewBlueprintDraftString(start, "start"); err != nil {
			return v1.PreviewBlueprintDraftApp{}, err
		}
		if err := PreviewBlueprintDraftCommandLine(app.Start); err != nil {
			return v1.PreviewBlueprintDraftApp{}, err
		}
	}
	if port, present := object["port"]; present {
		parsed, err := previewBlueprintDraftInteger(port, "port", 1024, 65535)
		if err != nil {
			return v1.PreviewBlueprintDraftApp{}, err
		}
		app.Port = int(parsed)
	}
	if checks, present := object["health_checks"]; present {
		if app.HealthChecks, err = previewBlueprintDraftHealthChecksTree(checks); err != nil {
			return v1.PreviewBlueprintDraftApp{}, err
		}
	}
	if env, present := object["env"]; present {
		if app.Env, err = previewBlueprintDraftEnvTree(env); err != nil {
			return v1.PreviewBlueprintDraftApp{}, err
		}
	}
	return app, nil
}

func previewBlueprintDraftCommandList(value any, field string) ([]string, error) {
	items, err := previewBlueprintDraftArray(value, field, 8)
	if err != nil {
		return nil, err
	}
	commands := make([]string, 0, len(items))
	for _, item := range items {
		command, err := previewBlueprintDraftString(item, field)
		if err != nil {
			return nil, err
		}
		if err := PreviewBlueprintDraftCommandLine(command); err != nil {
			return nil, err
		}
		commands = append(commands, command)
	}
	return commands, nil
}

func previewBlueprintDraftHealthChecksTree(value any) ([]v1.PreviewBlueprintHealthCheckV1, error) {
	items, err := previewBlueprintDraftArray(value, "health_checks", 16)
	if err != nil {
		return nil, err
	}
	checks := make([]v1.PreviewBlueprintHealthCheckV1, 0, len(items))
	for _, item := range items {
		object, err := previewBlueprintDraftObject(item, "health check", []string{"id", "path", "expected_status"})
		if err != nil {
			return nil, err
		}
		var check v1.PreviewBlueprintHealthCheckV1
		if check.ID, err = previewBlueprintDraftString(object["id"], "health check id"); err != nil {
			return nil, err
		}
		if !previewBlueprintHealthCheckID.MatchString(check.ID) {
			return nil, errors.New("invalid health check id")
		}
		if check.Path, err = previewBlueprintDraftString(object["path"], "health check path"); err != nil {
			return nil, err
		}
		if previewBlueprintDraftUTF16Length(check.Path) > 512 {
			return nil, errors.New("health check path is too long")
		}
		if err := previewBlueprintDraftChecked(func(checker *previewBlueprintChecker) { checker.healthPath(nil, check.Path) }); err != nil {
			return nil, err
		}
		status, err := previewBlueprintDraftInteger(object["expected_status"], "expected_status", 100, 599)
		if err != nil {
			return nil, err
		}
		check.ExpectedStatus = int(status)
		checks = append(checks, check)
	}
	return checks, nil
}

func PreviewBlueprintDraftPinnedImage(image string) error {
	if LooksLikePreviewBlueprintLiveCredential(image) {
		return errPreviewBlueprintDraftCredential
	}
	_, err := previewBlueprintDraftPinnedImage(image)
	return err
}

func previewBlueprintDraftPinnedImage(value any) (string, error) {
	image, err := previewBlueprintDraftString(value, "image")
	if err != nil {
		return "", err
	}
	if previewBlueprintDraftUTF16Length(image) > 512 {
		return "", errors.New("image is too long")
	}
	return image, previewBlueprintDraftChecked(func(checker *previewBlueprintChecker) { checker.pinnedImage(nil, image) })
}

func previewBlueprintDraftEnvTree(value any) (map[string]v1.PreviewBlueprintDraftEnvValue, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("env must be an object")
	}
	for _, key := range previewBlueprintDraftReservedEnvKeys {
		if _, present := object[key]; present {
			return nil, errors.New("invalid environment key")
		}
	}
	if len(object) > 128 {
		return nil, errors.New("at most 128 environment keys are allowed")
	}
	env := make(map[string]v1.PreviewBlueprintDraftEnvValue, len(object))
	for key, item := range object {
		if !previewBlueprintEnvKey.MatchString(key) {
			return nil, errors.New("invalid environment key")
		}
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("env value must be an object")
		}
		switch entry["kind"] {
		case "generated":
			if _, err := previewBlueprintDraftObject(item, "env value", []string{"kind", "generator"}); err != nil {
				return nil, err
			}
			generator, err := previewBlueprintDraftString(entry["generator"], "generator")
			if err != nil {
				return nil, err
			}
			if !slices.Contains(previewBlueprintDraftGenerators, generator) {
				return nil, errors.New("invalid generator")
			}
			env[key] = v1.PreviewBlueprintDraftEnvValue{Kind: "generated", Generator: generator}
		case "secret", "disabled":
			if _, err := previewBlueprintDraftObject(item, "env value", []string{"kind"}); err != nil {
				return nil, err
			}
			env[key] = v1.PreviewBlueprintDraftEnvValue{Kind: entry["kind"].(string)}
		default:
			return nil, errors.New("invalid env kind")
		}
	}
	return env, nil
}

func previewBlueprintDraftStructure(draft v1.PreviewBlueprintDraftV1) error {
	names := map[string]bool{}
	roles := map[string]bool{}
	for _, service := range draft.Services {
		if names[service.Name] {
			return errors.New("service names must be unique")
		}
		names[service.Name] = true
		roles[service.Role] = true
	}
	envs := make([]map[string]v1.PreviewBlueprintDraftEnvValue, 0, len(draft.Services)+1)
	if draft.App != nil {
		ids := map[string]bool{}
		for _, check := range draft.App.HealthChecks {
			if ids[check.ID] {
				return errors.New("health check ids must be unique")
			}
			ids[check.ID] = true
		}
		envs = append(envs, draft.App.Env)
	}
	for _, service := range draft.Services {
		envs = append(envs, service.Env)
	}
	for _, env := range envs {
		for _, entry := range env {
			if role, required := previewBlueprintGeneratorRequiredFor[entry.Generator]; required && entry.Kind == "generated" && !roles[role] {
				return fmt.Errorf("generator %s needs a %s service", entry.Generator, role)
			}
		}
	}
	return nil
}
