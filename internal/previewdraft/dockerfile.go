package previewdraft

import (
	"slices"
	"strconv"
	"strings"
)

const (
	minAppPort = 1024
	maxAppPort = 65535
)

func parseDockerfile(raw []byte) (string, int) {
	var stages []string
	image, port, staged := "", 0, false
	for _, line := range dockerfileInstructions(string(raw)) {
		fields := strings.Fields(line)
		switch strings.ToUpper(fields[0]) {
		case "FROM":
			image, port, staged = dockerfileStage(fields[1:], stages), 0, true
			if alias := dockerfileStageAlias(fields[1:]); alias != "" {
				stages = append(stages, alias)
			}
		case "EXPOSE":
			if staged && port == 0 {
				port = dockerfileExposedPort(fields[1:])
			}
		}
	}
	return image, port
}

func dockerfileInstructions(content string) []string {
	var instructions []string
	var current strings.Builder
	for line := range strings.SplitSeq(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if current.Len() == 0 && (trimmed == "" || strings.HasPrefix(trimmed, "#")) {
			continue
		}
		if continued, ok := strings.CutSuffix(trimmed, `\`); ok {
			current.WriteString(continued + " ")
			continue
		}
		current.WriteString(trimmed)
		if strings.TrimSpace(current.String()) != "" {
			instructions = append(instructions, strings.TrimSpace(current.String()))
		}
		current.Reset()
	}
	if strings.TrimSpace(current.String()) != "" {
		instructions = append(instructions, strings.TrimSpace(current.String()))
	}
	return instructions
}

func dockerfileStageArguments(arguments []string) []string {
	for len(arguments) > 0 && strings.HasPrefix(arguments[0], "--") {
		arguments = arguments[1:]
	}
	return arguments
}

func dockerfileStage(arguments []string, stages []string) string {
	arguments = dockerfileStageArguments(arguments)
	if len(arguments) == 0 {
		return ""
	}
	image := arguments[0]
	if strings.EqualFold(image, "scratch") || slices.Contains(stages, strings.ToLower(image)) {
		return ""
	}
	return image
}

func dockerfileStageAlias(arguments []string) string {
	arguments = dockerfileStageArguments(arguments)
	if len(arguments) == 3 && strings.EqualFold(arguments[1], "AS") {
		return strings.ToLower(arguments[2])
	}
	return ""
}

func dockerfileExposedPort(arguments []string) int {
	for _, argument := range arguments {
		value, protocol, _ := strings.Cut(argument, "/")
		if protocol != "" && !strings.EqualFold(protocol, "tcp") {
			continue
		}
		if port := appPort(value); port != 0 {
			return port
		}
	}
	return 0
}

func appPort(value string) int {
	port, err := strconv.Atoi(value)
	if err != nil || port < minAppPort || port > maxAppPort || strconv.Itoa(port) != value {
		return 0
	}
	return port
}
