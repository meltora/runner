package previewdraft

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	v1 "github.com/example/app-runner/api/runner/v1"
)

const (
	maxDraftServices  = 8
	maxServiceNameLen = 32
)

var composeFileNames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}

func (b *draftBuilder) detectDockerfile(repo repository, appDirectory string) {
	dockerfile, content := "", []byte(nil)
	for _, candidate := range []string{joinPath(appDirectory, "Dockerfile"), "Dockerfile", joinPath(appDirectory, "docker/Dockerfile"), "docker/Dockerfile"} {
		if found, ok := repo.files[candidate]; ok && dockerfile == "" {
			dockerfile, content = candidate, found
		}
	}
	if dockerfile == "" {
		return
	}
	image, port := parseDockerfile(content)
	if image != "" {
		b.appDetected = true
		var finding v1.PreviewBlueprintDraftFinding
		b.app.Image, finding = imageFinding(image, "/app/image", dockerfile)
		b.findings = append(b.findings, finding)
	}
	if port != 0 {
		b.appDetected = true
		b.app.Port = port
		b.add("/app/port", findingDetected, dockerfile)
	}
}

func (b *draftBuilder) detectCompose(repo repository, appDirectory string) error {
	composePath := ""
	for _, directory := range []string{"", appDirectory} {
		for _, name := range composeFileNames {
			if candidate := joinPath(directory, name); composePath == "" && repo.files[candidate] != nil {
				composePath = candidate
			}
		}
	}
	if composePath == "" {
		return nil
	}
	services, err := parseCompose(repo.files[composePath])
	if errors.Is(err, ErrLimit) {
		return err
	}
	var names []string
	for _, service := range services {
		if service.Build && (service.Image == "" || serviceRole(service.Image) == "other") {
			b.appDetected = true
			if b.app.Port == 0 && len(service.Ports) > 0 {
				b.app.Port = service.Ports[0]
				b.add("/app/port", findingDetected, composePath)
			}
			continue
		}
		if service.Image == "" || len(b.services) == maxDraftServices {
			continue
		}
		pointer := "/services/" + strconv.Itoa(len(b.services))
		name := serviceName(service.Name, names)
		names = append(names, name)
		image, finding := imageFinding(service.Image, pointer+"/image", composePath)
		b.services = append(b.services, v1.PreviewBlueprintDraftService{Name: name, Role: serviceRole(service.Image), Image: image})
		b.add(pointer, findingDetected, composePath)
		b.findings = append(b.findings, finding)
	}
	return nil
}

func serviceRole(image string) string {
	name, _, _ := strings.Cut(image, "@")
	name = name[strings.LastIndex(name, "/")+1:]
	name, _, _ = strings.Cut(name, ":")
	name = strings.ToLower(name)
	for _, role := range serviceRoleKeywords {
		if slices.ContainsFunc(role.keywords, func(keyword string) bool { return strings.Contains(name, keyword) }) {
			return role.role
		}
	}
	return "other"
}

var serviceRoleKeywords = []struct {
	role     string
	keywords []string
}{
	{"database", []string{"postgres", "pgvector", "mysql", "mariadb"}},
	{"cache", []string{"redis", "valkey"}},
	{"mail_sink", []string{"mailpit", "mailhog"}},
}

func serviceName(raw string, used []string) string {
	var builder strings.Builder
	for _, character := range strings.ToLower(raw) {
		switch {
		case character >= 'a' && character <= 'z', character >= '0' && character <= '9':
			builder.WriteRune(character)
		case !strings.HasSuffix(builder.String(), "-"):
			builder.WriteByte('-')
		}
	}
	name := strings.TrimLeft(builder.String(), "0123456789-")
	name = strings.TrimRight(truncate(name, maxServiceNameLen), "-")
	if name == "" {
		name = "service"
	}
	unique := name
	for suffix := 2; slices.Contains(used, unique); suffix++ {
		tail := "-" + strconv.Itoa(suffix)
		unique = strings.TrimRight(truncate(name, maxServiceNameLen-len(tail)), "-") + tail
	}
	return unique
}

func truncate(value string, length int) string {
	if len(value) > length {
		return value[:length]
	}
	return value
}
